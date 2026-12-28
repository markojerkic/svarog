package performance

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/markojerkic/svarog/internal/persistence/postgres/sqlc"
)

type Monitor struct {
	queries       *sqlc.Queries
	replica       uuid.UUID
	retentionDays int
	mu            sync.Mutex
	current       Stats
}

func New(pool *pgxpool.Pool, retentionDays int) *Monitor {
	return &Monitor{queries: sqlc.New(pool), replica: uuid.New(), retentionDays: retentionDays}
}

// Record is called once per database attempt. Only the background worker
// talks to PostgreSQL and JetStream on behalf of the monitor.
func (m *Monitor) Record(batch Stats) {
	m.mu.Lock()
	m.current.add(&batch)
	m.mu.Unlock()
}

func (m *Monitor) snapshot(end time.Time) sqlc.InsertIngestMetricsParams {
	m.mu.Lock()
	s := m.current
	m.current = Stats{}
	m.mu.Unlock()

	return sqlc.InsertIngestMetricsParams{
		IntervalEnd: end, Replica: m.replica, Inserted: s.Inserted,
		Batches: s.Batches, BatchRows: s.BatchRows, WriteUs: s.WriteUS, Failures: s.Failures,
		LatencyCounts: s.Latency[:], MaxLatencyUs: s.MaxLatencyUS,
	}
}

func (m *Monitor) Run(ctx context.Context, backlog func(context.Context) (int64, error)) {
	const buffered = 60 // Ten minutes of measurements during a DB outage.
	var pending []sqlc.InsertIngestMetricsParams
	var nextPrune time.Time
	for {
		end := time.Now().Truncate(Interval).Add(Interval)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(end)):
		}
		point := m.snapshot(end)
		probe, cancel := context.WithTimeout(ctx, time.Second)
		if n, err := backlog(probe); err == nil {
			point.Backlog = pgtype.Int8{Int64: n, Valid: true}
		}
		cancel()
		if len(pending) == buffered {
			pending = pending[1:]
		}
		pending = append(pending, point)
		write, cancel := context.WithTimeout(ctx, 3*time.Second)
		for len(pending) != 0 {
			if err := m.queries.InsertIngestMetrics(write, pending[0]); err != nil {
				if ctx.Err() == nil {
					slog.Warn("Could not save ingestion metrics", "error", err)
				}
				break
			}
			pending = pending[1:]
		}
		cancel()
		if !end.Before(nextPrune) && len(pending) == 0 {
			prune, cancel := context.WithTimeout(ctx, 2*time.Second)
			if err := m.Prune(prune); err != nil && ctx.Err() == nil {
				slog.Warn("Could not prune ingestion metrics", "error", err)
			}
			cancel()
			nextPrune = end.Add(time.Minute)
		}
	}
}

func (m *Monitor) Prune(ctx context.Context) error {
	return m.queries.PruneIngestMetrics(ctx, int32(m.retentionDays))
}
