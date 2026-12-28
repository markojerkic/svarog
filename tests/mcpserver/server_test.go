package mcpserver_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/markojerkic/svarog/internal/lib/auth"
	"github.com/markojerkic/svarog/internal/lib/oauth"
	"github.com/markojerkic/svarog/internal/server/mcpserver"
)

type accessStub struct {
	user      auth.User
	projectID uuid.UUID
}

func (s accessStub) VerifyAccessToken(context.Context, string) (oauth.AccessToken, error) {
	return oauth.AccessToken{UserID: s.user.ID, Scopes: []string{oauth.ScopeLogsRead}, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (s accessStub) GetUserByID(context.Context, string) (auth.User, error) {
	return s.user, nil
}

func (s accessStub) UserHasAccessToProject(_ context.Context, userID, projectID string) (bool, error) {
	return userID == s.user.ID.String() && projectID == s.projectID.String(), nil
}

func toolCaller(t *testing.T, name string, options mcpserver.Options) func(map[string]any) *mcp.CallToolResult {
	t.Helper()
	handler := mcpserver.NewHandler(options)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer test")
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: server.URL, DisableStandaloneSSE: true}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { session.Close() })
	return func(args map[string]any) *mcp.CallToolResult {
		t.Helper()
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
		require.NoError(t, err)
		return result
	}
}
