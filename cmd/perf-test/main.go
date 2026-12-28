// Command perf-test measures log delivery through a running Svarog installation.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/markojerkic/svarog/internal/lib/svarogclient"
)

type scenario struct {
	rate             int
	warmup, duration time.Duration
}

func main() {
	var s scenario
	origin := flag.String("live", "", "Svarog web origin; SVAROG_CONN_STRING selects the project and client")
	flag.IntVar(&s.rate, "rate", 10, "target logs per second")
	flag.DurationVar(&s.warmup, "warmup", 0, "unmeasured warm-up")
	flag.DurationVar(&s.duration, "duration", 30*time.Second, "measurement window")
	flag.Parse()
	if *origin == "" || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if s.rate < 1 || s.rate > 5000 || s.warmup < 0 || s.warmup > time.Hour ||
		s.duration < time.Second || s.duration > time.Hour ||
		(s.warmup+s.duration)*time.Duration(s.rate) > 1_000_000*time.Second {
		log.Fatal("expected 1–5000 logs/s, duration 1s–1h, warm-up 0–1h and at most 1,000,000 logs in total")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runLive(ctx, s, *origin); err != nil {
		log.Fatal(err)
	}
}

// Schedule relative to the start, without extending the window to catch up.
func (c *canary) generate(ctx context.Context, start time.Time, duration time.Duration, rate int, level string) error {
	end := start.Add(duration)
	timer := time.NewTimer(0)
	defer timer.Stop()
	for i := 0; ; i++ {
		offset := time.Duration(i) * time.Second / time.Duration(rate)
		timer.Reset(time.Until(start.Add(min(offset, duration))))
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
		now := time.Now()
		if !now.Before(end) {
			return nil
		}
		if err := c.send(svarogclient.Entry{
			Timestamp: now.UTC(),
			Message:   fmt.Sprintf("%s orders.OrderService - Order received eventId=%010d", level, i+1),
		}); err != nil {
			return err
		}
	}
}
