package handlers

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/markojerkic/svarog/internal/server/performance"
	"github.com/markojerkic/svarog/internal/server/ui/pages/admin"
	"github.com/markojerkic/svarog/internal/server/ui/utils"
)

func RegisterPerformance(group *echo.Group, monitor *performance.Monitor) {
	group.GET("/performance", func(c *echo.Context) error {
		if monitor == nil {
			return c.NoContent(http.StatusServiceUnavailable)
		}
		key := c.QueryParam("range")
		if key == "" {
			key = "15m"
		}
		var span, step time.Duration
		switch key {
		case "5m":
			span, step = 5*time.Minute, performance.Interval
		case "15m":
			span, step = 15*time.Minute, performance.Interval
		case "1h":
			span, step = time.Hour, performance.Interval
		case "24h":
			span, step = 24*time.Hour, 5*time.Minute
		case "7d":
			span, step = 7*24*time.Hour, 30*time.Minute
		default:
			return c.NoContent(http.StatusBadRequest)
		}
		if span > monitor.Retention() {
			return c.NoContent(http.StatusBadRequest)
		}
		ctx, cancel := context.WithTimeout(c.Request().Context(), 5*time.Second)
		defer cancel()
		history, err := monitor.History(ctx, span, step)
		if err != nil {
			return err
		}
		if c.QueryParam("fragment") == "1" {
			return utils.Render(c, http.StatusOK, admin.PerformanceCharts(history))
		}
		return utils.Render(c, http.StatusOK, admin.PerformancePage(history, key, monitor.Retention()))
	})
}
