package acp

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestToolImagesEmitOutsideToolBudget(t *testing.T) {
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))))
	dataBytes := append(encoded.Bytes(), make([]byte, 1401438-encoded.Len())...)
	data := base64.StdEncoding.EncodeToString(dataBytes)
	require.Len(t, data, 1868584)
	a := newTestAdapter()
	payload := streams.NewGeneric("other", nil)
	payload.Generic().Output = map[string]any{"result": data, "status": "completed"}
	event := AgentEvent{Type: streams.EventTypeToolUpdate, SessionID: "native", ToolCallID: "tool", PromptGeneration: 2, ToolStatus: "complete", NormalizedPayload: payload,
		ToolCallContents: []streams.ToolCallContentItem{{Type: "content", Content: &streams.ContentBlock{Type: "image", Data: data, MimeType: "image/png", URI: "/executor/image.png"}}}}
	a.sendUpdate(event)
	require.Len(t, a.updatesCh, 2, "tool result must also emit a standalone image message")
	tool := <-a.updatesCh
	require.Equal(t, streams.EventTypeToolUpdate, tool.Type)
	message := <-a.updatesCh
	require.Equal(t, streams.EventTypeMessageChunk, message.Type)
	require.Equal(t, uint64(2), message.PromptGeneration)
	require.Equal(t, data, message.ContentBlocks[0].Data)
	require.Empty(t, message.ContentBlocks[0].URI, "executor paths cannot be browser image sources")
	require.NotEmpty(t, message.ProtocolMessageID)
	a.mu.Lock()
	a.toolCallGenerations = map[string]uint64{"tool": 2}
	a.retireToolCallLocked("native", "tool")
	a.mu.Unlock()
	event.PromptGeneration = 0
	event.SettledToolUpdate = true
	a.sendUpdate(event)
	<-a.updatesCh
	require.Equal(t, message.ProtocolMessageID, (<-a.updatesCh).ProtocolMessageID)
	a.mu.Lock()
	a.clearRetiredToolCallLocked("native", "tool")
	a.toolCallGenerations["tool"] = 3
	a.mu.Unlock()
	event.PromptGeneration = 3
	event.SettledToolUpdate = false
	a.sendUpdate(event)
	<-a.updatesCh
	require.NotEqual(t, message.ProtocolMessageID, (<-a.updatesCh).ProtocolMessageID, "a new tool occurrence must retain its own image")

}

func TestToolImagesInvalidAndDuplicateBlocks(t *testing.T) {
	a := newTestAdapter()
	block := streams.ToolCallContentItem{Type: "content", Content: &streams.ContentBlock{Type: "image", Data: "invalid", MimeType: "image/png", URI: "/executor/missing.png"}}
	a.sendUpdate(AgentEvent{Type: streams.EventTypeToolUpdate, SessionID: "native", ToolCallID: "tool", ToolStatus: "complete", ToolCallContents: []streams.ToolCallContentItem{block, block}})
	require.Len(t, a.updatesCh, 2)
	<-a.updatesCh
	message := <-a.updatesCh
	require.Len(t, message.ContentBlocks, 1)
	require.Empty(t, message.ContentBlocks[0].Data)
	require.Empty(t, message.ContentBlocks[0].URI)
}

func TestMessageImagesUseDecodedMediaType(t *testing.T) {
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 1, 1))))
	data := base64.StdEncoding.EncodeToString(encoded.Bytes())
	a := newTestAdapter()
	a.sendUpdate(AgentEvent{Type: streams.EventTypeMessageChunk, SessionID: "native", ProtocolMessageID: "answer",
		ContentBlocks: []streams.ContentBlock{{Type: "image", Data: data, MimeType: "image/jpeg"}, {Type: "resource_link", URI: "https://example.com"}}})
	message := <-a.updatesCh
	require.Equal(t, "answer", message.ProtocolMessageID)
	require.Equal(t, []streams.ContentBlock{{Type: "image", Data: data, MimeType: "image/png"}, {Type: "resource_link", URI: "https://example.com"}}, message.ContentBlocks)
}
