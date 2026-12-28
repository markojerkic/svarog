package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/markojerkic/svarog/internal/server/performance"
	"github.com/markojerkic/svarog/internal/server/ui/pages/admin"
	"github.com/markojerkic/svarog/internal/server/ui/utils"
)

func RegisterPerformance(group *echo.Group, monitor performance.Reader) {
	group.GET("/performance", func(c *echo.Context) error {
		if monitor == nil {
			return c.NoContent(http.StatusServiceUnavailable)
		}
		r, err := performanceRange(c.Request().URL.Query())
		var history performance.History
		if err == nil {
			history, err = performance.ReadRange(c.Request().Context(), monitor, r)
		}
		status := http.StatusOK
		if errors.Is(err, performance.ErrInvalidRange) {
			status = http.StatusBadRequest
			r.Preset = ""
		} else if err != nil {
			return err
		}
		if c.QueryParam("fragment") == "1" {
			return utils.Render(c, status, admin.PerformanceCharts(history, r.Preset != ""))
		}
		return utils.Render(c, status, admin.PerformancePage(history, r.Preset, monitor.Retention()))
	})
}

func performanceRange(params url.Values) (performance.Range, error) {
	key := params.Get("range")
	if !params.Has("from") && !params.Has("to") && !params.Has("unit") {
		if key == "" {
			key = performance.DefaultRange
		}
		return performance.Range{Preset: key}, nil
	}
	if key != "" || len(params["from"]) != 1 || len(params["to"]) != 1 {
		return performance.Range{}, performance.ErrInvalidRange
	}
	from, to := params.Get("from"), params.Get("to")
	if params.Has("unit") {
		bounds, err := parseUnixRange(from, to, params.Get("unit"))
		if err != nil {
			return performance.Range{}, performance.ErrInvalidRange
		}
		return performance.Range{From: bounds.From, To: bounds.To}, nil
	}
	start, startErr := time.Parse(time.RFC3339Nano, from)
	end, endErr := time.Parse(time.RFC3339Nano, to)
	if startErr != nil || endErr != nil || start.IsZero() || end.IsZero() {
		return performance.Range{}, performance.ErrInvalidRange
	}
	return performance.Range{From: start, To: end}, nil
}
