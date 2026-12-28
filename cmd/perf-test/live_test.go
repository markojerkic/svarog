package main

import (
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/markojerkic/svarog/internal/lib/svarogclient"
)

type fullQueue struct{}

func (fullQueue) Write([]byte) (int, error) { return 0, svarogclient.ErrQueueFull }

func TestRejectedLogDoesNotAdvanceSequence(t *testing.T) {
	c := canary{rejections: make(chan error, 1)}
	c.logger = slog.New(&admissionHandler{Handler: slog.NewTextHandler(fullQueue{}, nil), rejections: c.rejections})
	err := c.send(t.Context(), "Order created", "order_id", 1)
	if !errors.Is(err, svarogclient.ErrQueueFull) || c.rejected != 1 || len(c.sent) != 0 || c.pending != 0 {
		t.Fatalf("expected an immediate rejection with no pending record: %+v, %v", c, err)
	}
}

func TestCanaryTracksOutOfOrderLiveRows(t *testing.T) {
	now := time.Now()
	c := canary{sent: []delivery{{enqueued: now}, {enqueued: now}, {enqueued: now}}, pending: 3, measuredFrom: 1}
	if err := c.observe(frame{sequence: 0, published: now, at: now.Add(time.Millisecond)}); err != nil {
		t.Fatal(err)
	}
	err := c.observe(frame{at: now.Add(time.Second), data: []byte(`<pre data-sequence="2"></pre><pre data-sequence="0"></pre><pre data-sequence="2"></pre>`)})
	if err != nil || c.pending != 2 || len(c.ackTimes) != 0 {
		t.Fatalf("the probe must be excluded and row 2 still needs a broker confirmation: %+v, %v", c, err)
	}
	err = c.observe(frame{sequence: 2, published: now.Add(50 * time.Millisecond), at: now.Add(1100 * time.Millisecond)})
	if err != nil || c.oldest != 1 || c.pending != 1 || c.duplicates != 1 || len(c.latencies) != 1 {
		t.Fatalf("probe or duplicate counted as a measured delivery: %+v, %v", c, err)
	}
	err = c.observe(frame{at: now.Add(maxLag + time.Millisecond), data: []byte(`<pre data-sequence="1"></pre>`)})
	if err == nil {
		t.Fatal("a late delivery must stop the test")
	}
}

func TestPublishOnlyConfirmsWithoutLiveRows(t *testing.T) {
	now := time.Now()
	c := canary{publishOnly: true, sent: []delivery{{enqueued: now}, {enqueued: now}}, pending: 2, measuredFrom: 1}
	for i := range c.sent {
		if err := c.observe(frame{sequence: i, published: now.Add(5 * time.Millisecond), at: now.Add(35 * time.Millisecond)}); err != nil {
			t.Fatal(err)
		}
	}
	if c.pending != 0 || len(c.latencies) != 0 || len(c.ackTimes) != 1 || c.ackTimes[0] != 30*time.Millisecond ||
		len(c.queueTimes) != 1 || c.queueTimes[0] != 5*time.Millisecond {
		t.Fatalf("expected only the measured queue and broker times: %+v", c)
	}
}
