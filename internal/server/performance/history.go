package performance

import (
	"context"
	"errors"
	"time"

	"github.com/markojerkic/svarog/internal/persistence/postgres/sqlc"
)

const DefaultRange = "15m"

var ErrInvalidRange = errors.New("range must be 5m, 15m, 1h, 24h or 7d and fit within the configured metrics retention period")

type Reader interface {
	Retention() time.Duration
	History(ctx context.Context, span, step time.Duration) (History, error)
}

type Point struct {
	Stats
	Seconds int64
	Backlog *int64
}

type History struct {
	From, Until, Latest time.Time
	Step                time.Duration
	Points              []Point
	Total               Point
}

func (m *Monitor) Retention() time.Duration {
	return time.Duration(m.retentionDays) * 24 * time.Hour
}

// ReadRange keeps the dashboard and MCP on the same time windows and resolution.
func ReadRange(ctx context.Context, reader Reader, key string) (History, error) {
	var span, step time.Duration
	switch key {
	case "5m":
		span, step = 5*time.Minute, Interval
	case "", DefaultRange:
		span, step = 15*time.Minute, Interval
	case "1h":
		span, step = time.Hour, Interval
	case "24h":
		span, step = 24*time.Hour, 5*time.Minute
	case "7d":
		span, step = 7*24*time.Hour, 30*time.Minute
	default:
		return History{}, ErrInvalidRange
	}
	if span > reader.Retention() {
		return History{}, ErrInvalidRange
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return reader.History(ctx, span, step)
}

// History combines histogram counts before computing percentiles. Replicas
// process disjoint batches, but sample the same consumer backlog. For each
// chart interval use its highest observed backlog and count wall time once.
func (m *Monitor) History(ctx context.Context, span, step time.Duration) (History, error) {
	if step < Interval || step%Interval != 0 || span < step || span%step != 0 || span/step > 360 || span > m.Retention() {
		return History{}, errors.New("invalid performance history interval")
	}
	until := time.Now().UTC().Truncate(Interval)
	h := History{From: until.Add(-span), Until: until, Step: step, Points: make([]Point, span/step)}
	// sqlc materializes each result slice. Read up to 2,160 samples per
	// replica at a time, keeping all replicas of an interval together.
	for after := h.From; after.Before(until); {
		through := after.Add(min(6*time.Hour, until.Sub(after)))
		rows, err := m.queries.ListIngestMetrics(ctx, sqlc.ListIngestMetricsParams{
			AfterAt: after, ThroughAt: through,
		})
		if err != nil {
			return History{}, err
		}
		for i := range rows {
			if err := h.addSample(&rows[i]); err != nil {
				return History{}, err
			}
		}
		after = through
	}
	for i := range h.Points {
		p := &h.Points[i]
		h.Total.add(&p.Stats)
		h.Total.Seconds += p.Seconds
		if p.Backlog != nil && (h.Total.Backlog == nil || *p.Backlog > *h.Total.Backlog) {
			h.Total.Backlog = p.Backlog
		}
	}
	return h, nil
}

func (h *History) addSample(row *sqlc.ListIngestMetricsRow) error {
	s := Stats{
		Inserted: row.Inserted, Batches: row.Batches, BatchRows: row.BatchRows,
		WriteUS: row.WriteUs, Failures: row.Failures, MaxLatencyUS: row.MaxLatencyUs,
	}
	if len(row.LatencyCounts) != len(s.Latency) {
		return errors.New("unexpected ingestion latency histogram size")
	}
	copy(s.Latency[:], row.LatencyCounts)
	point := &h.Points[(row.IntervalEnd.Sub(h.From)-1)/h.Step]
	if !row.IntervalEnd.Equal(h.Latest) {
		point.Seconds += int64(Interval / time.Second)
		h.Latest = row.IntervalEnd.UTC()
	}
	point.add(&s)
	if n := row.Backlog.Int64; row.Backlog.Valid && (point.Backlog == nil || n > *point.Backlog) {
		point.Backlog = &n
	}
	return nil
}
