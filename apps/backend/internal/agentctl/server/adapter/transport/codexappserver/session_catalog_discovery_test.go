package codexappserver

import (
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/stretchr/testify/require"
)

type terminalCatalogProvider interface {
	GetSessionCatalogDiscovery() *sessioncatalog.Discovery
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryResult(t *testing.T) {
	server := newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
		switch readString(request, "method") {
		case "initialize":
			return write(resultFrame(request["id"], map[string]any{"userAgent": "Codex CLI 0.154.0"}))
		case "initialized":
			return nil
		case "model/list":
			return write(resultFrame(request["id"], map[string]any{"data": []any{}}))
		case "thread/start":
			return write(resultFrame(request["id"], map[string]any{"thread": map[string]any{"id": "native-conversation"}}))
		default:
			return write(errorFrame(request["id"], -32601, "unsupported"))
		}
	})
	defer server.close()
	adapter := NewAdapter(&shared.Config{}, logger.Default())
	defer func() { _ = adapter.Close() }()
	provider, ok := any(adapter).(terminalCatalogProvider)
	if !ok {
		t.Fatal("native handshake cannot report an explicit supported empty discovery result")
	}
	require.Nil(t, provider.GetSessionCatalogDiscovery())
	require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
	require.NoError(t, adapter.Initialize(t.Context()))
	require.Nil(t, provider.GetSessionCatalogDiscovery(), "initialize alone is not a completed conversation handshake")
	sessionID, err := adapter.NewSession(t.Context(), nil)
	require.NoError(t, err)
	require.Equal(t, "native-conversation", sessionID)
	result := provider.GetSessionCatalogDiscovery()
	require.NotNil(t, result)
	require.Equal(t, "complete", result.Outcome)
	require.True(t, result.Models.Present)
	require.True(t, result.Models.Supported)
	require.Empty(t, result.Models.Choices)
	require.False(t, result.Modes.Supported)
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryRejectsMissingModelsArray(t *testing.T) {
	for _, tc := range []struct {
		name string
		data map[string]any
	}{
		{name: "absent", data: map[string]any{}},
		{name: "null", data: map[string]any{"data": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
				switch readString(request, "method") {
				case "initialize":
					return write(resultFrame(request["id"], map[string]any{"userAgent": "Codex CLI 0.154.0"}))
				case "initialized":
					return nil
				case "model/list":
					return write(resultFrame(request["id"], tc.data))
				default:
					return write(errorFrame(request["id"], -32601, "unsupported"))
				}
			})
			defer server.close()
			adapter := NewAdapter(&shared.Config{}, logger.Default())
			defer func() { _ = adapter.Close() }()
			require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
			require.Error(t, adapter.Initialize(t.Context()))
			require.Nil(t, adapter.GetSessionCatalogDiscovery())
		})
	}
}

func modelListCursor(request map[string]json.RawMessage) string {
	var params struct {
		Cursor string `json:"cursor"`
	}
	_ = json.Unmarshal(request["params"], &params)
	return params.Cursor
}

func newPagedCatalogServer(t *testing.T, page func(cursor string) map[string]any) *protocolServer {
	t.Helper()
	return newProtocolServer(t, func(request map[string]json.RawMessage, write func(any) error) error {
		switch readString(request, "method") {
		case "initialize":
			return write(resultFrame(request["id"], map[string]any{"userAgent": "Codex CLI 0.154.0"}))
		case "initialized":
			return nil
		case "model/list":
			return write(resultFrame(request["id"], page(modelListCursor(request))))
		case "thread/resume":
			return write(resultFrame(request["id"], map[string]any{"thread": map[string]any{"id": "native-conversation"}}))
		case "thread/read":
			return write(resultFrame(request["id"], map[string]any{"thread": map[string]any{"id": "native-conversation", "turns": []any{}}}))
		case "thread/backgroundTerminals/list":
			return write(resultFrame(request["id"], map[string]any{"data": []any{}}))
		default:
			return write(errorFrame(request["id"], -32601, "unsupported"))
		}
	})
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryFollowsEveryModelPage(t *testing.T) {
	server := newPagedCatalogServer(t, func(cursor string) map[string]any {
		if cursor == "" {
			return map[string]any{"data": []any{map[string]any{"model": "first", "displayName": "First"}}, "nextCursor": "page-2"}
		}
		return map[string]any{"data": []any{map[string]any{"model": "later", "displayName": "Later"}}, "nextCursor": nil}
	})
	defer server.close()
	adapter := NewAdapter(&shared.Config{}, logger.Default())
	defer func() { _ = adapter.Close() }()
	require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
	require.NoError(t, adapter.Initialize(t.Context()))
	require.NoError(t, adapter.LoadSession(t.Context(), "native-conversation", nil))
	result := adapter.GetSessionCatalogDiscovery()
	require.NotNil(t, result)
	require.Equal(t, sessioncatalog.OutcomeComplete, result.Outcome)
	want := []sessioncatalog.Choice{{ID: "first", Name: "First"}, {ID: "later", Name: "Later"}}
	require.Equal(t, want, result.Models.Choices, "a later-page model must stay selectable after restart")
	require.Len(t, adapter.GetSessionModelState().Models, 2)
}

// @covers AC-AGENTS-SESSION-CATALOG-002.4
func TestSessionCatalogDiscoveryRejectsUnfollowablePages(t *testing.T) {
	for _, tc := range []struct {
		name string
		page func(cursor string) map[string]any
	}{
		{name: "repeated cursor", page: func(string) map[string]any {
			return map[string]any{"data": []any{}, "nextCursor": "same"}
		}},
		{name: "empty cursor", page: func(string) map[string]any {
			return map[string]any{"data": []any{}, "nextCursor": ""}
		}},
		{name: "page bound", page: func(cursor string) map[string]any {
			return map[string]any{"data": []any{}, "nextCursor": cursor + "x"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newPagedCatalogServer(t, tc.page)
			defer server.close()
			adapter := NewAdapter(&shared.Config{}, logger.Default())
			defer func() { _ = adapter.Close() }()
			require.NoError(t, adapter.Connect(server.clientWriter, server.clientReader))
			require.Error(t, adapter.Initialize(t.Context()), "an unfollowed catalogue page is never a complete catalogue")
			require.Nil(t, adapter.GetAgentInfo())
			require.Nil(t, adapter.GetSessionCatalogDiscovery())
		})
	}
}
