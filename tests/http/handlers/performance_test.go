package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"

	"github.com/markojerkic/svarog/internal/server/http/handlers"
	"github.com/markojerkic/svarog/internal/server/performance"
)

type performanceReader struct {
	from, until time.Time
}

func (*performanceReader) Retention() time.Duration { return 24 * time.Hour }

func (r *performanceReader) History(_ context.Context, from, until time.Time, step time.Duration) (performance.History, error) {
	r.from, r.until = from, until
	return performance.History{From: from, Until: until, Step: step}, nil
}

func TestPerformanceRange(t *testing.T) {
	reader := &performanceReader{}
	server := echo.New()
	handlers.RegisterPerformance(server.Group("/admin"), reader)
	get := func(params url.Values) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/admin/performance?"+params.Encode(), nil))
		return response
	}

	from := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	to := from.Add(23 * time.Minute)
	for _, params := range []url.Values{
		{"from": {from.Format(time.RFC3339Nano)}, "to": {to.Format(time.RFC3339Nano)}},
		{"unit": {"ms"}, "from": {strconv.FormatInt(from.UnixMilli(), 10)}, "to": {strconv.FormatInt(to.UnixMilli(), 10)}},
	} {
		resp := get(params)
		require.Equal(t, http.StatusOK, resp.Code)
		require.Equal(t, from, reader.from)
		require.Equal(t, to, reader.until)
		require.NotContains(t, resp.Body.String(), `hx-trigger="every `)
		params.Set("range", "15m")
		require.Equal(t, http.StatusBadRequest, get(params).Code)
	}
	require.Contains(t, get(nil).Body.String(), `hx-trigger="every 10s"`)
}
