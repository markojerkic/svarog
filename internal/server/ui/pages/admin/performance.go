package admin

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/markojerkic/svarog/internal/server/i18n"
	"github.com/markojerkic/svarog/internal/server/performance"
)

type series struct {
	label, color string
	value        func(*performance.Point) (float64, bool)
}

func performanceNumber(ctx context.Context, n float64) string {
	s := strings.TrimSuffix(strconv.FormatFloat(n, 'f', 1, 64), ".0")
	if i18n.LanguageFrom(ctx) == i18n.Croatian {
		return strings.Replace(s, ".", ",", 1)
	}
	return s
}

func average(ctx context.Context, sum, n int64, unit string) string {
	if n == 0 {
		return "—"
	}
	return performanceNumber(ctx, float64(sum)/float64(n)) + unit
}

func throughput(p *performance.Point) (float64, bool) {
	if p.Seconds == 0 {
		return 0, false
	}
	return float64(p.Inserted) / float64(p.Seconds), true
}

func latency(p int, color string) series {
	return series{fmt.Sprintf("P%d", p), color, func(point *performance.Point) (float64, bool) {
		return point.Percentile(p)
	}}
}

func backlog(p *performance.Point) (float64, bool) {
	if p.Backlog == nil {
		return 0, false
	}
	return float64(*p.Backlog), true
}

func chartScale(points []performance.Point, lines []series) float64 {
	peak := -1.0
	for i := range points {
		for _, line := range lines {
			if n, ok := line.value(&points[i]); ok {
				peak = max(peak, n)
			}
		}
	}
	if peak < 0 {
		return 0
	}
	return max(1, math.Ceil(peak))
}

// Draw one horizontal segment per interval. Missing observations leave a gap.
func chartPath(points []performance.Point, line series, scale float64) string {
	var path strings.Builder
	connected := false
	for i := range points {
		n, ok := line.value(&points[i])
		if !ok {
			connected = false
			continue
		}
		y := 100 - n*100/scale
		if connected {
			fmt.Fprintf(&path, "V%.2f", y)
		} else {
			fmt.Fprintf(&path, "M%d %.2f", i, y)
		}
		fmt.Fprintf(&path, "H%d", i+1)
		connected = true
	}
	return path.String()
}

func tickLabel(h performance.History, i int) string {
	format := "15:04"
	if h.Until.Sub(h.From) <= 15*time.Minute {
		format = "15:04:05"
	} else if h.Until.Sub(h.From) > 24*time.Hour {
		format = "02.01. 15:04"
	}
	return h.From.Add(h.Until.Sub(h.From) * time.Duration(i) / 4).Format(format)
}
