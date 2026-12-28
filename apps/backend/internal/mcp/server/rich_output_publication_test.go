package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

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

type richOutputTestBackend struct {
	*testBackend
	probeErr              error
	receiptErr            error
	receiptDeadline       time.Time
	receiptDeadlineExists bool
}

func (b *richOutputTestBackend) RequestPayload(ctx context.Context, action string, payload, result interface{}) error {
	if action == ws.ActionMCPRichOutputReceipt {
		handled, err := b.handleRichOutputReceipt(ctx, payload, result)
		if handled {
			return err
		}
	}
	return b.testBackend.RequestPayload(ctx, action, payload, result)
}

func (b *richOutputTestBackend) handleRichOutputReceipt(ctx context.Context, payload, result interface{}) (bool, error) {
	request, _ := payload.(map[string]any)
	if request["capability_probe"] == true {
		if b.probeErr != nil {
			return true, b.probeErr
		}
		encoded, err := json.Marshal(map[string]bool{"supported": true})
		if err != nil {
			return true, err
		}
		return true, json.Unmarshal(encoded, result)
	}
	b.receiptDeadline, b.receiptDeadlineExists = ctx.Deadline()
	if b.receiptErr != nil {
		return true, b.receiptErr
	}
	return false, nil
}

func TestRichOutputPublicationReceipt(t *testing.T) {
	for _, mode := range []string{ModeTask, ModeOffice} {
		backend := &richOutputTestBackend{testBackend: &testBackend{}}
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
	backend := &richOutputTestBackend{testBackend: &testBackend{response: map[string]any{"content": content, "size": len(content), "published": true}}}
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

func TestRichOutputPublicationRejectsUnsupportedBackend(t *testing.T) {
	backend := &richOutputTestBackend{testBackend: &testBackend{}, probeErr: errors.New("unknown action")}
	publisher := &testRichPublisher{}
	s := New(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, ModeTask)
	s.postedMessagePublisher = publisher

	result := callTool(t, s, richOutputToolName, validRichOutputArgs())

	require.True(t, result.IsError)
	require.Nil(t, publisher.card, "the card must not be sent to a backend without receipt support")
}

func TestRichOutputPublicationReceiptIsBounded(t *testing.T) {
	backend := &richOutputTestBackend{testBackend: &testBackend{}, receiptErr: context.DeadlineExceeded}
	publisher := &testRichPublisher{}
	s := New(backend, "session-1", "task-1", 10005, newTestLogger(t), "", false, ModeTask)
	s.postedMessagePublisher = publisher

	result := callTool(t, s, richOutputToolName, validRichOutputArgs())

	require.True(t, result.IsError)
	require.NotNil(t, publisher.card)
	require.True(t, backend.receiptDeadlineExists, "receipt confirmation must have its own deadline")
	require.True(t, backend.receiptDeadline.After(time.Now()))
}
