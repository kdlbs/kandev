package api

import (
	"context"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types"
	mcpserver "github.com/kandev/kandev/internal/mcp/server"
	systemmetrics "github.com/kandev/kandev/internal/system/metrics"
	"github.com/mark3labs/mcp-go/client"
	mcplib "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

type preparationProbeBackend struct{ calls atomic.Int32 }

func (b *preparationProbeBackend) RequestPayload(context.Context, string, any, any) error {
	b.calls.Add(1)
	return errors.New("preparation probe reached backend")
}

func TestProviderReplacementFailedPreparationRestoresLiveSource(t *testing.T) {
	s := newProviderReplacementServer(t)
	backend := &preparationProbeBackend{}
	host := mcpserver.NewWithProfile(backend, "session", "task", 12345, newTestLogger(), "", false, s.mcpServer.Profile())
	t.Cleanup(func() { require.NoError(t, host.Close(context.Background())) })
	s.mcpServer = host
	storage, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "full.bbolt"), DiskCapacityReader: func(context.Context, string) (systemmetrics.DiskCapacity, error) {
		return systemmetrics.DiskCapacity{TotalBytes: 1, AvailableBytes: 0}, nil
	}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, storage.Close()) })
	source, err := s.procMgr.ProviderReplacementSource()
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = s.prepareProviderReplacement(ctx, storage, types.ProviderReplacementRequest{OperationID: "failed-write", Source: source})
	require.ErrorIs(t, err, journal.ErrJournalFull)
	release, err := s.procMgr.BeginProviderOperation("")
	require.NoError(t, err, "a failed receipt cannot strand provider admission")
	release()
	router := gin.New()
	host.RegisterRoutes(router)
	server := httptest.NewServer(router)
	defer server.Close()
	c, err := client.NewStreamableHttpClient(server.URL + "/mcp")
	require.NoError(t, err)
	defer func() { _ = c.Close() }()
	require.NoError(t, c.Start(ctx))
	_, err = c.Initialize(ctx, mcplib.InitializeRequest{Params: mcplib.InitializeParams{ProtocolVersion: "2025-03-26", ClientInfo: mcplib.Implementation{Name: "preparation-test", Version: "1"}}})
	require.NoError(t, err)
	request := mcplib.CallToolRequest{}
	request.Params.Name = "get_task_plan_kandev"
	request.Params.Arguments = map[string]any{"task_id": "task"}
	_, err = c.CallTool(ctx, request)
	require.NoError(t, err)
	require.Greater(t, backend.calls.Load(), int32(0), "live tools must reopen when preparation was not persisted")
}

func TestProviderReplacementFailedRetryPreparationKeepsClosedOwner(t *testing.T) {
	s := newProviderReplacementServer(t)
	expires := time.Now().Add(time.Minute)
	require.NoError(t, s.procMgr.ReserveProviderReplacement("previous", expires))
	require.NoError(t, s.procMgr.TakeoverProviderReplacement("previous", "failed-write", expires))
	request := types.ProviderReplacementRequest{OperationID: "failed-write", PreviousOperationID: "previous"}
	require.NoError(t, s.rollbackProviderPreparation(request, false, false))
	_, err := s.procMgr.BeginProviderOperation("")
	require.Error(t, err, "a retired source must remain closed after a failed retry write")
	require.NoError(t, s.procMgr.TakeoverProviderReplacement("previous", "next-retry", expires))
	s.procMgr.ReleaseProviderReplacement("next-retry")
}
