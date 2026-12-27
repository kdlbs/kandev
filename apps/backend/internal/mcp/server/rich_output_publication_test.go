package mcp

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

type testRichPublisher struct {
	PostedMessagePublisher
	card *streams.RichOutput
}

func (*testRichPublisher) PostedMessagesAvailable() bool              { return true }
func (*testRichPublisher) RichOutputEnabled() bool                    { return true }
func (*testRichPublisher) RichOutputBinding() (uint64, string, error) { return 1, "submission", nil }
func (p *testRichPublisher) PublishRichOutput(_ context.Context, _ uint64, _ string, card *streams.RichOutput) (string, error) {
	p.card = card
	return "published-id", nil
}

func TestRichOutputPublicationReceipt(t *testing.T) {
	for _, mode := range []string{ModeTask, ModeOffice} {
		backend := &testBackend{}
		p := &testRichPublisher{}
		s := New(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, mode)
		s.postedMessagePublisher = p
		require.True(t, callTool(t, s, richOutputToolName, map[string]any{"invalid": true}).IsError)
		require.Nil(t, p.card)
		require.True(t, callTool(t, s, richOutputToolName, validRichOutputArgs()).IsError)
		require.NotNil(t, p.card)
		require.Equal(t, ws.ActionMCPRichOutputReceipt, backend.lastAction)
		backend.response = map[string]any{"published": true}
		require.False(t, callTool(t, s, richOutputToolName, validRichOutputArgs()).IsError)
		require.NotNil(t, p.card.Result)
	}
}

func TestRichOutputPublicationCSV(t *testing.T) {
	content := "service,cost\nAPI,42\n"
	backend := &testBackend{response: map[string]any{"content": content, "size": len(content), "published": true}}
	p := &testRichPublisher{}
	s := New(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, ModeOffice)
	s.postedMessagePublisher = p
	require.False(t, callTool(t, s, richOutputToolName, tableArgs(t)).IsError)
	require.Equal(t, ws.ActionMCPRichOutputReceipt, backend.lastAction)
	raw, err := json.Marshal(p.card.Result)
	require.NoError(t, err)
	require.Contains(t, string(raw), "API")
	require.Contains(t, string(raw), "42")
}
