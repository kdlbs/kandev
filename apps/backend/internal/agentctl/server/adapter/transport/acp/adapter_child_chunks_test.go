package acp

import (
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestHandleACPUpdate_ChildChunksKeepParentAndMessageScope(t *testing.T) {
	a := newTestAdapter()
	t.Cleanup(func() { _ = a.Close() })

	parentMeta := func(parent string) map[string]any {
		return map[string]any{"claudeCode": map[string]any{"parentToolUseId": parent}}
	}
	updates := []struct {
		name       string
		update     acp.SessionUpdate
		wantType   string
		wantParent string
		scope      string
	}{
		{
			name: "main message",
			update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Content: acp.TextBlock("main one"),
			}},
			wantType: streams.EventTypeMessageChunk, scope: "main",
		},
		{
			name: "first child message",
			update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Meta: parentMeta("parent-a"), Content: acp.TextBlock("child one"),
			}},
			wantType: streams.EventTypeMessageChunk, wantParent: "parent-a", scope: "child-a",
		},
		{
			name: "second child message",
			update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Meta: parentMeta("parent-a"), Content: acp.TextBlock("child two"),
			}},
			wantType: streams.EventTypeMessageChunk, wantParent: "parent-a", scope: "child-a",
		},
		{
			name: "child reasoning",
			update: acp.SessionUpdate{AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{
				Meta: parentMeta("parent-a"), Content: acp.TextBlock("child thought"),
			}},
			wantType: streams.EventTypeReasoning, wantParent: "parent-a", scope: "child-a",
		},
		{
			name: "other child message",
			update: acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
				Meta: parentMeta("parent-b"), Content: acp.TextBlock("other child"),
			}},
			wantType: streams.EventTypeMessageChunk, wantParent: "parent-b", scope: "child-b",
		},
		{
			name: "user chunk",
			update: acp.SessionUpdate{UserMessageChunk: &acp.SessionUpdateUserMessageChunk{
				Meta: parentMeta("parent-a"), Content: acp.TextBlock("user input"),
			}},
			wantType: streams.EventTypeMessageChunk, scope: "user",
		},
		{
			name: "main reasoning",
			update: acp.SessionUpdate{AgentThoughtChunk: &acp.SessionUpdateAgentThoughtChunk{
				Content: acp.TextBlock("main thought"),
			}},
			wantType: streams.EventTypeReasoning, scope: "main",
		},
	}

	messageIDs := make(map[string]string)
	for _, tc := range updates {
		t.Run(tc.name, func(t *testing.T) {
			a.handleACPUpdate(makeNotification("session-child", tc.update), 0)
			event := readAdapterEvent(t, a, time.Second)
			if event.Type != tc.wantType {
				t.Fatalf("event type = %q, want %q", event.Type, tc.wantType)
			}
			if event.ParentToolCallID != tc.wantParent {
				t.Errorf("ParentToolCallID = %q, want %q", event.ParentToolCallID, tc.wantParent)
			}
			if event.ProtocolMessageID == "" {
				t.Fatal("chunk has no protocol message scope")
			}
			if previous := messageIDs[tc.scope]; previous != "" && event.ProtocolMessageID != previous {
				t.Errorf("message scope = %q, want stable scope %q", event.ProtocolMessageID, previous)
			}
			messageIDs[tc.scope] = event.ProtocolMessageID
		})
	}
	if messageIDs["main"] == messageIDs["child-a"] || messageIDs["main"] == messageIDs["child-b"] {
		t.Error("child chunks must use a message scope separate from the main agent")
	}
	if messageIDs["child-a"] == messageIDs["child-b"] {
		t.Error("different child parents must use separate message scopes")
	}
}
