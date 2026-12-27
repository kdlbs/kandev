package mcp

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	mcpprofile "github.com/kandev/kandev/internal/mcp/profile"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-STEP-AUTHORITY-001.1
func TestWorkflowOwner(t *testing.T) {
	t.Run("owner-1", testWorkflowOwnerSSEEndpointCarriesInvocationToken)
}

func testWorkflowOwnerSSEEndpointCarriesInvocationToken(t *testing.T) {
	router := gin.New()
	host := httptest.NewUnstartedServer(router)
	backend := &testBackend{}
	server := NewWithProfile(
		backend,
		"session-owner",
		"task-owner",
		10005,
		newTestLogger(t),
		"",
		false,
		packageTestProfile(mcpprofile.PackageCore),
		WithSSEBaseURL("http://"+host.Listener.Addr().String()),
	)
	t.Cleanup(func() { require.NoError(t, server.Close(context.Background())) })
	token, err := server.RegisterWorkflowInvocation("turn-owner")
	require.NoError(t, err)
	server.RegisterRoutes(router)
	host.Start()
	t.Cleanup(host.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		host.URL+"/sse?workflow_invocation_token="+url.QueryEscape(token),
		nil,
	)
	require.NoError(t, err)
	stream, err := host.Client().Do(request)
	require.NoError(t, err)
	defer func() { require.NoError(t, stream.Body.Close()) }()
	reader := bufio.NewReader(stream.Body)
	_, err = reader.ReadString('\n')
	require.NoError(t, err)
	data, err := reader.ReadString('\n')
	require.NoError(t, err)
	endpoint, err := url.Parse(strings.TrimSpace(strings.TrimPrefix(data, "data: ")))
	require.NoError(t, err)
	require.Equal(t, token, endpoint.Query().Get("workflow_invocation_token"))

}
