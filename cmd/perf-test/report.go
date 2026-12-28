package main

import (
	"encoding/csv"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

func decimal(n float64) string { return strconv.FormatFloat(n, 'f', 3, 64) }

func percentiles(samples []time.Duration) []string {
	if len(samples) == 0 {
		return []string{"", "", ""}
	}
	slices.Sort(samples)
	var values []string
	for _, p := range []int{50, 95, 99} {
		values = append(values, decimal(float64(samples[(p*len(samples)+99)/100-1])/float64(time.Millisecond)))
	}
	return values
}

func (c *canary) report(id string, s scenario, start time.Time, elapsed time.Duration, ok bool) error {
	accepted := len(c.sent) - c.measuredFrom
	queue, ack := percentiles(c.queueTimes), percentiles(c.ackTimes)
	log.Printf("completed=%t accepted=%d rejected=%d confirmed=%d queue P95=%sms PubAck P95=%sms",
		ok, accepted, c.rejected, len(c.ackTimes), queue[1], ack[1])
	header := []string{"run_id", "start_utc", "completed", "target_per_s", "warmup_s", "elapsed_s", "accepted", "rejected"}
	row := []string{id, start.UTC().Format(time.RFC3339Nano), strconv.FormatBool(ok), strconv.Itoa(s.rate),
		decimal(s.warmup.Seconds()), decimal(elapsed.Seconds()), strconv.Itoa(accepted), strconv.Itoa(c.rejected)}
	publish := append(row, strconv.Itoa(s.maxPending), strconv.FormatBool(!s.publishOnly), strconv.Itoa(len(c.ackTimes)))
	publish = append(publish, queue...)
	publish = append(publish, ack...)
	err := appendReport(filepath.Join(s.outDir, "publish.csv"), append(header, "max_pending", "live", "confirmed",
		"queue_p50_ms", "queue_p95_ms", "queue_p99_ms", "ack_p50_ms", "ack_p95_ms", "ack_p99_ms"), publish)
	if s.publishOnly {
		return err
	}
	// Keep the existing live.csv format; join the two files on run_id.
	n := len(c.latencies)
	ws := percentiles(c.latencies)
	log.Printf("seen=%d unseen=%d duplicates=%d WS P95=%sms", n, accepted-n, c.duplicates, ws[1])
	live := append(row, strconv.Itoa(n), strconv.Itoa(accepted-n), strconv.Itoa(c.duplicates))
	return errors.Join(err, appendReport(filepath.Join(s.outDir, "live.csv"), append(header,
		"ws_unique", "ws_unseen", "ws_duplicates", "ws_p50_ms", "ws_p95_ms", "ws_p99_ms"), append(live, ws...)))
}

func appendReport(path string, header, row []string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	rows := [][]string{header, row}
	if info.Size() != 0 {
		rows = rows[1:]
	}
	return errors.Join(csv.NewWriter(f).WriteAll(rows), f.Close())
}
