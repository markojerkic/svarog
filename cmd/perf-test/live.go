package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/markojerkic/svarog/internal/lib/svarogclient"
	"github.com/markojerkic/svarog/internal/lib/svarogclient/config"
)

const maxLag = 10 * time.Second

// Live mode uses only the test project's publisher and viewer. A successful
// probe must traverse the whole path before the generator starts offering load.
func runLive(ctx context.Context, s scenario, origin string) error {
	conn := os.Getenv("SVAROG_CONN_STRING")
	cfg, err := config.NewClientConfig(conn)
	if err != nil {
		return errors.New("set SVAROG_CONN_STRING to the dedicated test client's connection string")
	}
	topic := strings.Split(cfg.Topic, ".")
	if len(topic) != 3 || topic[0] != "logs" || uuid.Validate(topic[1]) != nil || uuid.Validate(topic[2]) != nil {
		return errors.New("expected a logs.<project UUID>.<client UUID> topic")
	}
	projectID, clientID := topic[1], topic[2]
	id := uuid.NewString()
	log.Printf("project=%s client=%s instance=%s", projectID, clientID, id)
	ws, logout, err := subscribe(ctx, origin, projectID, clientID, id)
	if err != nil {
		return err
	}
	defer logout()
	defer ws.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	client, err := svarogclient.New(svarogclient.Options{
		ConnectionString: conn, InstanceID: id, DropQueueCapacity: svarogclient.DefaultDropQueueCapacity,
	})
	if err != nil {
		return err
	}
	defer func() {
		cancel()
		_ = client.Shutdown(ctx)
	}()
	c := &canary{client: client, frames: make(chan frame, 16)}
	go c.read(ctx, ws)
	if err := c.send(svarogclient.Entry{Message: "PROBE " + id}); err != nil {
		return err
	}
	if err := c.drain(ctx); err != nil {
		return fmt.Errorf("preflight: %w", err)
	}
	if err := c.generate(ctx, time.Now(), s.warmup, s.rate, "WARM"); err != nil {
		return fmt.Errorf("warm-up: %w", err)
	}
	c.measuredFrom = len(c.sent)
	start := time.Now()
	err = c.generate(ctx, start, s.duration, s.rate, "INFO")
	elapsed := time.Since(start)
	if err == nil {
		err = c.drain(ctx)
	}
	if err == nil {
		flush, stop := context.WithTimeout(ctx, maxLag)
		err = client.Shutdown(flush)
		stop()
	}
	return errors.Join(err, c.report(id, s, start, elapsed, err == nil))
}

func subscribe(ctx context.Context, origin, project, client, instance string) (*websocket.Conn, func(), error) {
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, nil, errors.New("expected the Svarog web origin without a path or credentials")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(local && u.Scheme == "http") {
		return nil, nil, errors.New("use HTTPS or a local loopback HTTP URL")
	}
	username, password := os.Getenv("SVAROG_PERF_USER"), os.Getenv("SVAROG_PERF_PASSWORD")
	if username == "" || password == "" {
		return nil, nil, errors.New("set SVAROG_PERF_USER and SVAROG_PERF_PASSWORD for a viewer assigned to the test project")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, nil, err
	}
	httpClient := &http.Client{Jar: jar, Timeout: maxLag, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	base := strings.TrimSuffix(origin, "/")
	form := url.Values{"username": {username}, "password": {password}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/login", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		return nil, nil, fmt.Errorf("viewer login failed (%s)", resp.Status)
	}
	logout := func() {
		if res, err := httpClient.Get(base + "/logout"); err == nil {
			res.Body.Close()
		}
	}
	u.Scheme = "ws" + strings.TrimPrefix(u.Scheme, "http")
	u.Path = "/ws/" + project + "/" + client
	u.RawQuery = url.Values{"instance": {instance}}.Encode()
	dialer := websocket.Dialer{Jar: jar, HandshakeTimeout: maxLag}
	ws, _, err := dialer.DialContext(ctx, u.String(), nil)
	if err != nil {
		logout()
		return nil, nil, fmt.Errorf("open live view (check project access and password reset): %w", err)
	}
	return ws, logout, nil
}

type frame struct {
	at   time.Time
	data []byte
	err  error
}

type canary struct {
	client                        *svarogclient.Client
	frames                        chan frame
	sent                          []time.Time // indexed by the client's sequence, zeroed on receipt
	oldest, pending, measuredFrom int
	rejected, duplicates          int
	latencies                     []time.Duration
}

func (c *canary) read(ctx context.Context, ws *websocket.Conn) {
	ws.SetReadLimit(1 << 20)
	for {
		_, data, err := ws.ReadMessage()
		select {
		case c.frames <- frame{time.Now(), data, err}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

// Each rendered row has exactly one numeric data-sequence. The instance
// selector isolates this publisher, whose sequence starts at zero.
var sequence = regexp.MustCompile(` data-sequence="([0-9]+)"`)

func (c *canary) observe(f frame) error {
	if f.err != nil {
		return f.err
	}
	matches := sequence.FindAllSubmatch(f.data, -1)
	if len(matches) == 0 {
		return errors.New("live frame has no log sequence")
	}
	for _, match := range matches {
		i, err := strconv.Atoi(string(match[1]))
		if err != nil || i >= len(c.sent) {
			return errors.New("unexpected sequence in live view")
		}
		measured := c.measuredFrom > 0 && i >= c.measuredFrom
		if c.sent[i].IsZero() {
			if measured {
				c.duplicates++
			}
			continue
		}
		lag := f.at.Sub(c.sent[i])
		if measured {
			c.latencies = append(c.latencies, lag)
		}
		c.sent[i] = time.Time{}
		c.pending--
		if lag > maxLag {
			return errors.New("live latency exceeded 10s")
		}
	}
	for c.oldest < len(c.sent) && c.sent[c.oldest].IsZero() {
		c.oldest++
	}
	return nil
}

func (c *canary) send(entry svarogclient.Entry) error {
	for len(c.frames) > 0 {
		if err := c.observe(<-c.frames); err != nil {
			return err
		}
	}
	if c.pending >= 10_000 || (c.pending > 0 && time.Since(c.sent[c.oldest]) >= maxLag) {
		return errors.New("live view is falling behind (10,000 outstanding logs or 10s delay)")
	}
	now := time.Now()
	if err := c.client.Enqueue(entry); err != nil {
		c.rejected++
		return fmt.Errorf("live load stopped on local rejection: %w", err)
	}
	c.sent = append(c.sent, now)
	c.pending++
	return nil
}

func (c *canary) drain(ctx context.Context) error {
	for c.pending > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Until(c.sent[c.oldest].Add(maxLag))):
			return fmt.Errorf("%d log(s) not observed over WebSocket within 10s", c.pending)
		case f := <-c.frames:
			if err := c.observe(f); err != nil {
				return err
			}
		}
	}
	return nil
}
