package mcpserver

import (
	"context"
	"errors"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	svarogauth "github.com/markojerkic/svarog/internal/lib/auth"
	"github.com/markojerkic/svarog/internal/server/performance"
)

type getPerformanceInput struct {
	Range         string    `json:"range,omitempty" jsonschema:"recent time window: 5m, 15m (default), 1h, 24h or 7d; omit when using from and to"`
	From          time.Time `json:"from,omitempty" jsonschema:"exclusive lower bound on 10-second sample end times, RFC 3339 with timezone; requires to"`
	To            time.Time `json:"to,omitempty" jsonschema:"inclusive upper bound on sample end times, RFC 3339 with timezone; choose up to 7 days within retention"`
	IncludeSeries bool      `json:"include_series,omitempty" jsonschema:"also return the individual dashboard intervals, oldest first"`
}

type getPerformanceOutput struct {
	From          string             `json:"from"`
	Until         string             `json:"until"`
	LatestSample  string             `json:"latest_sample,omitempty"`
	RetentionDays int                `json:"retention_days"`
	Summary       *performanceStats  `json:"summary,omitempty" jsonschema:"absent if there were no samples in the requested window"`
	StepSeconds   int64              `json:"step_seconds,omitempty"`
	Series        []performanceStats `json:"series,omitempty" jsonschema:"intervals with observations; gaps indicate missing samples"`
}

type performanceStats struct {
	IntervalEnd     string   `json:"interval_end,omitempty" jsonschema:"UTC end of this interval, present only in the series"`
	ObservedSeconds int64    `json:"observed_seconds"`
	Inserted        int64    `json:"inserted" jsonschema:"newly stored logs, excluding duplicates and rejections"`
	LogsPerSecond   float64  `json:"logs_per_second"`
	Batches         int64    `json:"batches"`
	AvgBatchRows    *float64 `json:"avg_batch_rows,omitempty"`
	AvgWriteMS      *float64 `json:"avg_write_ms,omitempty" jsonschema:"mean duration of a successful batch write, excluding batch fill time"`
	FailedWrites    int64    `json:"failed_writes" jsonschema:"failed write attempts, including retries"`
	LatencyP50MS    *float64 `json:"latency_p50_ms,omitempty"`
	LatencyP95MS    *float64 `json:"latency_p95_ms,omitempty"`
	LatencyP99MS    *float64 `json:"latency_p99_ms,omitempty"`
	MaxLatencyMS    *float64 `json:"max_latency_ms,omitempty"`
	PeakBacklog     *int64   `json:"peak_backlog,omitempty" jsonschema:"maximum messages awaiting delivery or acknowledgement, absent if unavailable"`
}

func (t *tools) getPerformance(ctx context.Context, request *mcp.CallToolRequest, input getPerformanceInput) (*mcp.CallToolResult, getPerformanceOutput, error) {
	user, err := t.currentUser(ctx, request)
	if err != nil {
		return nil, getPerformanceOutput{}, err
	}
	if user.Role != svarogauth.ADMIN {
		return nil, getPerformanceOutput{}, errors.New("performance metrics are available only to administrators")
	}
	if t.metrics == nil {
		return nil, getPerformanceOutput{}, errors.New("performance metrics are unavailable on this server")
	}
	h, err := performance.ReadRange(ctx, t.metrics, performance.Range{
		Preset: input.Range, From: input.From, To: input.To,
	})
	if errors.Is(err, performance.ErrInvalidRange) {
		return nil, getPerformanceOutput{}, err
	}
	if err != nil {
		return nil, getPerformanceOutput{}, toolFailure(ctx, "read ingestion metrics", err)
	}
	out := getPerformanceOutput{
		From:          h.From.Format(time.RFC3339Nano),
		Until:         h.Until.Format(time.RFC3339Nano),
		RetentionDays: int(t.metrics.Retention() / (24 * time.Hour)),
	}
	if h.Total.Seconds == 0 {
		return nil, out, nil
	}
	out.LatestSample = h.Latest.Format(time.RFC3339)
	out.Summary = new(summarizePerformance(&h.Total))
	if input.IncludeSeries {
		out.StepSeconds = int64(h.Step / time.Second)
		for i := range h.Points {
			p := &h.Points[i]
			if p.Seconds == 0 {
				continue
			}
			stats := summarizePerformance(p)
			stats.IntervalEnd = h.IntervalEnd(i).Format(time.RFC3339Nano)
			out.Series = append(out.Series, stats)
		}
	}
	return nil, out, nil
}

func summarizePerformance(p *performance.Point) performanceStats {
	stats := performanceStats{
		ObservedSeconds: p.Seconds,
		Inserted:        p.Inserted,
		LogsPerSecond:   float64(p.Inserted) / float64(p.Seconds),
		Batches:         p.Batches,
		FailedWrites:    p.Failures,
		PeakBacklog:     p.Backlog,
	}
	if p.Batches > 0 {
		stats.AvgBatchRows = new(float64(p.BatchRows) / float64(p.Batches))
		stats.AvgWriteMS = new(float64(p.WriteUS) / float64(p.Batches) / 1000)
	}
	if p50, ok := p.Percentile(50); ok {
		p95, _ := p.Percentile(95)
		p99, _ := p.Percentile(99)
		stats.LatencyP50MS, stats.LatencyP95MS, stats.LatencyP99MS = &p50, &p95, &p99
		stats.MaxLatencyMS = new(float64(p.MaxLatencyUS) / 1000)
	}
	return stats
}
