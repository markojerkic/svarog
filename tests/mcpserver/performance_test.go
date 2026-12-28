package mcpserver_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/markojerkic/svarog/internal/lib/auth"
	"github.com/markojerkic/svarog/internal/server/mcpserver"
	"github.com/markojerkic/svarog/internal/server/performance"
)

type metricsStub struct {
	history func(from, until time.Time, step time.Duration) performance.History
}

func (metricsStub) Retention() time.Duration { return 24 * time.Hour }

func (s metricsStub) History(_ context.Context, from, until time.Time, step time.Duration) (performance.History, error) {
	return s.history(from, until, step), nil
}

func TestGetPerformance(t *testing.T) {
	access := accessStub{user: auth.User{ID: uuid.New(), Role: auth.ADMIN}}
	metrics := metricsStub{history: func(from, until time.Time, step time.Duration) performance.History {
		span := until.Sub(from)
		h := performance.History{From: from, Until: until, Step: step, Points: make([]performance.Point, 1+(span-1)/step)}
		if span == 24*time.Hour {
			return h
		}
		h.Latest = h.IntervalEnd(2)
		h.Points[0] = performance.Point{Seconds: 10, Backlog: new(int64)}
		p := &h.Points[2]
		p.Seconds, p.Batches, p.BatchRows, p.WriteUS, p.Failures = 10, 2, 4, 3000, 1
		p.Insert(5 * time.Millisecond)
		p.Insert(2 * time.Second)
		h.Total = *p
		h.Total.Seconds, h.Total.Backlog = 20, h.Points[0].Backlog
		return h
	}}
	call := toolCaller(t, "get_performance", mcpserver.Options{Tokens: access, Users: access, Metrics: metrics})
	result := call(map[string]any{})
	require.False(t, result.IsError, "%v", result.Content)
	out := result.StructuredContent.(map[string]any)
	start, err := time.Parse(time.RFC3339, out["from"].(string))
	require.NoError(t, err)
	require.Equal(t, start.Add(15*time.Minute).Format(time.RFC3339), out["until"])
	require.Equal(t, start.Add(30*time.Second).Format(time.RFC3339), out["latest_sample"])
	require.NotContains(t, out, "series")
	require.Equal(t, map[string]any{
		"observed_seconds": 20.0, "inserted": 2.0, "logs_per_second": 0.1, "batches": 2.0,
		"avg_batch_rows": 2.0, "avg_write_ms": 1.5, "failed_writes": 1.0, "peak_backlog": 0.0,
		"latency_p50_ms": 5.0, "latency_p95_ms": 2000.0, "latency_p99_ms": 2000.0, "max_latency_ms": 2000.0,
	}, out["summary"])

	from := time.Now().Add(-time.Hour).Truncate(time.Minute).In(time.FixedZone("UTC+1", 3600))
	to := from.Add(25 * time.Second)
	result = call(map[string]any{"from": from, "to": to, "include_series": true})
	require.False(t, result.IsError, "%v", result.Content)
	out = result.StructuredContent.(map[string]any)
	require.Equal(t, from.UTC().Format(time.RFC3339), out["from"])
	require.Equal(t, to.UTC().Format(time.RFC3339), out["until"])
	series := out["series"].([]any)
	require.Len(t, series, 2, "omit missing samples but keep idle intervals")
	require.NotContains(t, series[0], "latency_p95_ms")
	require.NotContains(t, series[1], "peak_backlog")
	require.Equal(t, to.UTC().Format(time.RFC3339), series[1].(map[string]any)["interval_end"])

	result = call(map[string]any{"range": "24h"})
	require.False(t, result.IsError)
	require.NotContains(t, result.StructuredContent, "summary")
}

func TestGetPerformanceRejectsBeforeReadingMetrics(t *testing.T) {
	metrics := metricsStub{history: func(time.Time, time.Time, time.Duration) performance.History {
		t.Error("denied or invalid requests must not read global metrics")
		return performance.History{}
	}}
	access := accessStub{user: auth.User{ID: uuid.New(), Role: auth.USER}, projectID: uuid.New()}
	call := toolCaller(t, "get_performance", mcpserver.Options{Tokens: access, Users: access, Metrics: metrics})
	result := call(map[string]any{})
	require.True(t, result.IsError)
	require.Contains(t, result.Content[0].(*mcp.TextContent).Text, "only to administrators")

	access.user.Role = auth.ADMIN
	call = toolCaller(t, "get_performance", mcpserver.Options{Tokens: access, Users: access, Metrics: metrics})
	now := time.Now().UTC()
	for _, args := range []map[string]any{
		{"range": "7d"}, {"range": "invalid"},
		{"from": now}, {"to": now},
		{"from": now, "to": now.Add(-time.Minute)},
		{"from": now.Add(-25 * time.Hour), "to": now.Add(-24 * time.Hour)},
		{"from": now.Add(-time.Minute), "to": now, "range": "5m"},
	} {
		require.True(t, call(args).IsError, "%v", args)
	}
}
