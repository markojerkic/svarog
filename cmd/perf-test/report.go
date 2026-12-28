package main

import (
	"encoding/csv"
	"errors"
	"log"
	"os"
	"slices"
	"strconv"
	"time"
)

func decimal(n float64) string { return strconv.FormatFloat(n, 'f', 3, 64) }

func (c *canary) report(id string, s scenario, start time.Time, elapsed time.Duration, ok bool) error {
	slices.Sort(c.latencies)
	n := len(c.latencies)
	percentile := func(p int) string {
		if n == 0 {
			return ""
		}
		return decimal(float64(c.latencies[(p*n+99)/100-1]) / float64(time.Millisecond))
	}
	accepted := len(c.sent) - c.measuredFrom
	log.Printf("completed=%t accepted=%d rejected=%d seen=%d unseen=%d duplicates=%d WS P95=%sms",
		ok, accepted, c.rejected, n, accepted-n, c.duplicates, percentile(95))
	f, err := os.OpenFile("live.csv", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	rows := [][]string{
		{"run_id", "start_utc", "completed", "target_per_s", "warmup_s", "elapsed_s", "accepted", "rejected",
			"ws_unique", "ws_unseen", "ws_duplicates", "ws_p50_ms", "ws_p95_ms", "ws_p99_ms"},
		{id, start.UTC().Format(time.RFC3339Nano), strconv.FormatBool(ok), strconv.Itoa(s.rate),
			decimal(s.warmup.Seconds()), decimal(elapsed.Seconds()), strconv.Itoa(accepted), strconv.Itoa(c.rejected),
			strconv.Itoa(n), strconv.Itoa(accepted - n), strconv.Itoa(c.duplicates), percentile(50), percentile(95), percentile(99)},
	}
	if info.Size() != 0 {
		rows = rows[1:]
	}
	return errors.Join(csv.NewWriter(f).WriteAll(rows), f.Close())
}
