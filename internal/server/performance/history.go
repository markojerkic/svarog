package performance

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/markojerkic/svarog/internal/persistence/postgres/sqlc"
)

const DefaultRange = "15m"

var ErrInvalidRange = errors.New("invalid performance range")

type Range struct {
	Preset   string
	From, To time.Time
}

type Reader interface {
	Retention() time.Duration
	History(ctx context.Context, from, until time.Time, step time.Duration) (History, error)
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

// IntervalEnd clips the last chart interval to the requested end time.
func (h *History) IntervalEnd(i int) time.Time {
	return h.From.Add(min(time.Duration(i+1)*h.Step, h.Until.Sub(h.From)))
}

func (m *Monitor) Retention() time.Duration {
	return time.Duration(m.retentionDays) * 24 * time.Hour
}

// ReadRange keeps the dashboard and MCP on the same time windows and resolution.
func ReadRange(ctx context.Context, reader Reader, r Range) (History, error) {
	now := time.Now().UTC()
	from, until := r.From.UTC(), r.To.UTC()
	if from.IsZero() && until.IsZero() {
		var span time.Duration
		switch r.Preset {
		case "5m":
			span = 5 * time.Minute
		case "", DefaultRange:
			span = 15 * time.Minute
		case "1h":
			span = time.Hour
		case "24h":
			span = 24 * time.Hour
		case "7d":
			span = 7 * 24 * time.Hour
		default:
			return History{}, fmt.Errorf("%w: use 5m, 15m, 1h, 24h or 7d", ErrInvalidRange)
		}
		until = now.Truncate(Interval)
		from = until.Add(-span)
	} else if r.Preset != "" || from.IsZero() || until.IsZero() || !from.Before(until) {
		return History{}, fmt.Errorf("%w: supply both from and to, with from earlier than to, and omit range", ErrInvalidRange)
	}
	span := until.Sub(from)
	retention := reader.Retention()
	if from.Before(now.Truncate(Interval).Add(-retention)) || until.After(now) || span > min(retention, 7*24*time.Hour) {
		return History{}, fmt.Errorf("%w: choose up to 7 days within retained history (retention: %d hours), ending no later than now", ErrInvalidRange, retention/time.Hour)
	}
	step := Interval
	switch {
	case span > 24*time.Hour:
		step = 30 * time.Minute
	case span > 6*time.Hour:
		step = 5 * time.Minute
	case span > time.Hour:
		step = time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return reader.History(ctx, from, until, step)
}

// History combines histogram counts before computing percentiles. Replicas
// process disjoint batches, but sample the same consumer backlog. For each
// chart interval use its highest observed backlog and count wall time once.
// A sample represents a complete 10-second measurement ending in (from, until].
func (m *Monitor) History(ctx context.Context, from, until time.Time, step time.Duration) (History, error) {
	span := until.Sub(from)
	if step < Interval || step%Interval != 0 || span <= 0 || span > m.Retention() || (span-1)/step >= 360 {
		return History{}, ErrInvalidRange
	}
	h := History{From: from, Until: until, Step: step, Points: make([]Point, 1+(span-1)/step)}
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
