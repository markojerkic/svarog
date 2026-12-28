// Command perf-test measures log delivery through a running Svarog installation.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/markojerkic/svarog/internal/lib/svarogclient"
)

type scenario struct {
	rate, maxPending int
	warmup, duration time.Duration
	publishOnly      bool
	outDir           string
}

func main() {
	var s scenario
	origin := flag.String("live", "", "Svarog web origin; SVAROG_CONN_STRING selects the project and client")
	flag.BoolVar(&s.publishOnly, "publish-only", false, "measure JetStream confirmations without subscribing to the live view")
	flag.IntVar(&s.maxPending, "max-pending", svarogclient.DefaultMaxPending, "maximum publications awaiting JetStream confirmation")
	flag.StringVar(&s.outDir, "out-dir", "build/perf/results", "directory for CSV reports")
	flag.IntVar(&s.rate, "rate", 10, "target logs per second")
	flag.DurationVar(&s.warmup, "warmup", 0, "unmeasured warm-up")
	flag.DurationVar(&s.duration, "duration", 30*time.Second, "measurement window")
	flag.Parse()
	if (*origin != "") == s.publishOnly || flag.NArg() != 0 {
		log.Print("choose exactly one of -live URL or -publish-only")
		flag.Usage()
		os.Exit(2)
	}
	if s.maxPending < 1 || s.maxPending > svarogclient.MaxPendingLimit {
		log.Fatalf("expected -max-pending between 1 and %d", svarogclient.MaxPendingLimit)
	}
	if s.rate < 1 || s.rate > 5000 || s.warmup < 0 || s.warmup > time.Hour ||
		s.duration < time.Second || s.duration > time.Hour ||
		(s.warmup+s.duration)*time.Duration(s.rate) > 1_000_000*time.Second {
		log.Fatal("expected 1–5000 logs/s, duration 1s–1h, warm-up 0–1h and at most 1,000,000 logs in total")
	}
	if err := os.MkdirAll(s.outDir, 0755); err != nil {
		log.Fatalf("create report directory: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, s, *origin); err != nil {
		log.Fatal(err)
	}
}

// Schedule relative to the start, without extending the window to catch up.
func (c *canary) generate(ctx context.Context, start time.Time, duration time.Duration, rate int, message string) error {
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
		if !time.Now().Before(end) {
			return nil
		}
		if err := c.send(ctx, message, "order_id", i+1, "amount", 49.99); err != nil {
			return err
		}
	}
}
