package handlers

import (
	"errors"
	"net/http"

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
		key := c.QueryParam("range")
		if key == "" {
			key = performance.DefaultRange
		}
		history, err := performance.ReadRange(c.Request().Context(), monitor, key)
		if errors.Is(err, performance.ErrInvalidRange) {
			return c.NoContent(http.StatusBadRequest)
		}
		if err != nil {
			return err
		}
		if c.QueryParam("fragment") == "1" {
			return utils.Render(c, http.StatusOK, admin.PerformanceCharts(history))
		}
		return utils.Render(c, http.StatusOK, admin.PerformancePage(history, key, monitor.Retention()))
	})
}
