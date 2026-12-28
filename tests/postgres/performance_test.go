package postgres_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/markojerkic/svarog/internal/persistence/postgres/sqlc"
	"github.com/markojerkic/svarog/internal/server/performance"
	"github.com/markojerkic/svarog/tests/testutils"
	"github.com/stretchr/testify/require"
)

func TestIngestionMetricsHistoryAndRetention(t *testing.T) {
	ctx := t.Context()
	pool := testutils.NewPostgresPool(t, ctx)
	monitor := performance.New(pool, 7)
	end := time.Now().Truncate(performance.Interval).Add(-time.Minute)
	var fast, slow performance.Stats
	for range 99 {
		fast.Insert(5 * time.Millisecond)
	}
	slow.Insert(2 * time.Second)
	slow.Insert(-time.Second) // Clock skew excludes latency only.
	_, err := pool.Exec(ctx, `
		INSERT INTO svarog_metrics.ingest
		VALUES ($1, gen_random_uuid(), 99, 1, 99, 5000, 0, $2, 5000, 17),
		       ($1, gen_random_uuid(), 2, 1, 2, 1000, 1, $3, 2000000, 16)`,
		end, fast.Latency[:], slow.Latency[:])
	require.NoError(t, err)
	_, err = pool.Exec(ctx, `
		INSERT INTO svarog_metrics.ingest
		SELECT now() - interval '8 days', gen_random_uuid(), 0, 0, 0, 0, 0, $1, 0, NULL
		FROM generate_series(1, 1001)`, fast.Latency[:])
	require.NoError(t, err)
	for _, want := range []int{3, 2} {
		require.NoError(t, monitor.Prune(ctx))
		var count int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM svarog_metrics.ingest`).Scan(&count))
		require.Equal(t, want, count, "pruning must be bounded and preserve current data")
	}
	h, err := performance.ReadRange(ctx, monitor, performance.Range{Preset: "15m"})
	require.NoError(t, err)
	require.EqualValues(t, 101, h.Total.Inserted)
	require.EqualValues(t, 1, h.Total.Failures)
	require.EqualValues(t, 10, h.Total.Seconds, "replicas share a wall-clock interval")
	require.NotNil(t, h.Total.Backlog)
	require.EqualValues(t, 17, *h.Total.Backlog, "the same consumer is observed twice")
	p95, ok := h.Total.Percentile(95)
	require.True(t, ok)
	require.Equal(t, 5.0, p95, "merge the underlying observations before computing percentiles")

	earlier := sqlc.InsertIngestMetricsParams{
		IntervalEnd: end.Add(-7*time.Hour - performance.Interval), Replica: uuid.New(),
		Inserted: fast.Inserted, Batches: 1, BatchRows: fast.Inserted,
		LatencyCounts: fast.Latency[:], MaxLatencyUs: fast.MaxLatencyUS,
	}
	queries := sqlc.New(pool)
	require.NoError(t, queries.InsertIngestMetrics(ctx, earlier))
	require.NoError(t, queries.InsertIngestMetrics(ctx, earlier), "an uncertain write can be retried")
	day, err := performance.ReadRange(ctx, monitor, performance.Range{Preset: "24h"})
	require.NoError(t, err)
	require.EqualValues(t, 200, day.Total.Inserted, "include older query windows exactly once")
	require.EqualValues(t, 20, day.Total.Seconds)

	// The earlier sample ends exactly at the lower bound. The two replicas
	// at the upper bound share the final, partial chart interval.
	r := performance.Range{From: earlier.IntervalEnd, To: end}
	fixed, err := performance.ReadRange(ctx, monitor, r)
	require.NoError(t, err)
	require.EqualValues(t, 101, fixed.Total.Inserted)
	require.EqualValues(t, 10, fixed.Total.Seconds)
	require.Equal(t, r.To.UTC(), fixed.IntervalEnd(len(fixed.Points)-1))
	require.EqualValues(t, 101, fixed.Points[len(fixed.Points)-1].Inserted)
}
