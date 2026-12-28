package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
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
	"github.com/markojerkic/svarog/internal/lib/svarogclient/config"
	"github.com/markojerkic/svarog/svaroglog"
)

const maxLag = 10 * time.Second

// The probe must traverse the selected path before the generator offers load.
func run(ctx context.Context, s scenario, origin string) (result error) {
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
	log.Printf("project=%s client=%s instance=%s max_pending=%d publish_only=%t", projectID, clientID, id, s.maxPending, s.publishOnly)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	c := &canary{publishOnly: s.publishOnly, frames: make(chan frame, s.maxPending+16)}
	if !s.publishOnly {
		ws, logout, err := subscribe(ctx, origin, projectID, clientID, id)
		if err != nil {
			return err
		}
		defer logout()
		defer ws.Close()
		go c.read(ctx, ws)
	}
	closeLogging, err := svaroglog.Setup(ctx,
		svaroglog.WithInstanceID(id),
		svaroglog.WithConsole(nil),
		svaroglog.WithMaxPending(s.maxPending),
		svaroglog.WithPublishAck(func(seq int, published, acknowledged time.Time) {
			select {
			case c.frames <- frame{at: acknowledged, published: published, sequence: seq}:
			case <-ctx.Done():
			}
		}),
	)
	if err != nil {
		return err
	}
	var start time.Time
	var elapsed time.Duration
	defer func() {
		cancel()
		result = errors.Join(result, closeLogging())
		// Setup also forwards standard log output. Restore it before reporting.
		if !start.IsZero() {
			result = errors.Join(result, c.report(id, s, start, elapsed, result == nil))
		}
	}()
	c.rejections = make(chan error, 1)
	c.logger = slog.New(&admissionHandler{Handler: slog.Default().Handler(), rejections: c.rejections})
	if err := c.send(ctx, "PROBE", "instance", id); err != nil {
		return err
	}
	if err := c.drain(ctx); err != nil {
		return fmt.Errorf("preflight: %w", err)
	}
	if err := c.generate(ctx, time.Now(), s.warmup, s.rate, "Warm-up order created"); err != nil {
		return fmt.Errorf("warm-up: %w", err)
	}
	c.measuredFrom = len(c.sent)
	start = time.Now()
	err = c.generate(ctx, start, s.duration, s.rate, "Order created")
	elapsed = time.Since(start)
	if err != nil {
		return err
	}
	return c.drain(ctx)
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
	// Set only on JetStream acknowledgements.
	published time.Time
	sequence  int
}

type delivery struct {
	enqueued    time.Time
	acked, seen bool
}

func (d delivery) complete(publishOnly bool) bool {
	return d.acked && (publishOnly || d.seen)
}

type canary struct {
	logger                        *slog.Logger
	rejections                    chan error
	publishOnly                   bool
	frames                        chan frame
	sent                          []delivery // indexed by client sequence
	oldest, pending, measuredFrom int
	rejected, duplicates          int
	latencies                     []time.Duration
	queueTimes, ackTimes          []time.Duration
}

func (c *canary) read(ctx context.Context, ws *websocket.Conn) {
	ws.SetReadLimit(1 << 20)
	for {
		_, data, err := ws.ReadMessage()
		select {
		case c.frames <- frame{at: time.Now(), data: data, err: err}:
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
	if !f.published.IsZero() {
		return c.record(f.sequence, f)
	}
	matches := sequence.FindAllSubmatch(f.data, -1)
	if len(matches) == 0 {
		return errors.New("live frame has no log sequence")
	}
	for _, match := range matches {
		i, err := strconv.Atoi(string(match[1]))
		if err != nil {
			return errors.New("unexpected sequence in live view")
		}
		if err := c.record(i, f); err != nil {
			return err
		}
	}
	return nil
}

func (c *canary) record(i int, f frame) error {
	if i < 0 || i >= len(c.sent) {
		return errors.New("unexpected delivery sequence")
	}
	d := &c.sent[i]
	measured := c.measuredFrom > 0 && i >= c.measuredFrom
	lag := f.at.Sub(d.enqueued)
	if !f.published.IsZero() {
		if d.acked {
			return errors.New("duplicate publisher confirmation")
		}
		d.acked = true
		if measured {
			c.queueTimes = append(c.queueTimes, f.published.Sub(d.enqueued))
			c.ackTimes = append(c.ackTimes, f.at.Sub(f.published))
		}
	} else {
		if d.seen {
			if measured {
				c.duplicates++
			}
			return nil
		}
		d.seen = true
		if measured {
			c.latencies = append(c.latencies, lag)
		}
	}
	if lag > maxLag {
		return errors.New("delivery latency exceeded 10s")
	}
	if d.complete(c.publishOnly) {
		c.pending--
		for c.oldest < len(c.sent) && c.sent[c.oldest].complete(c.publishOnly) {
			c.oldest++
		}
	}
	return nil
}

// slog discards handler errors. Capture the first rejection synchronously so a
// dropped record never takes a sequence number in the measurement.
type admissionHandler struct {
	slog.Handler
	rejections chan<- error
}

func (h *admissionHandler) Handle(ctx context.Context, r slog.Record) error {
	err := h.Handler.Handle(ctx, r)
	if err != nil {
		select {
		case h.rejections <- err:
		default:
		}
	}
	return err
}

func (c *canary) send(ctx context.Context, message string, args ...any) error {
	for len(c.frames) > 0 {
		if err := c.observe(<-c.frames); err != nil {
			return err
		}
	}
	if c.pending >= 10_000 || (c.pending > 0 && time.Since(c.sent[c.oldest].enqueued) >= maxLag) {
		return errors.New("delivery is falling behind (10,000 outstanding logs or 10s delay)")
	}
	now := time.Now()
	c.logger.InfoContext(ctx, message, args...)
	select {
	case err := <-c.rejections:
		c.rejected++
		return fmt.Errorf("load stopped on local rejection: %w", err)
	default:
	}
	c.sent = append(c.sent, delivery{enqueued: now})
	c.pending++
	return nil
}

func (c *canary) drain(ctx context.Context) error {
	for c.pending > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Until(c.sent[c.oldest].enqueued.Add(maxLag))):
			return fmt.Errorf("%d log(s) still awaiting delivery after 10s", c.pending)
		case f := <-c.frames:
			if err := c.observe(f); err != nil {
				return err
			}
		}
	}
	return nil
}
