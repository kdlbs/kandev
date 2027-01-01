package acpv2

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func pngData(t *testing.T, shade uint8, size int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: shade, A: 255})
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, img))
	padding := make([]byte, max(0, size-encoded.Len()))
	return base64.StdEncoding.EncodeToString(append(encoded.Bytes(), padding...))
}

func imageContent(data string) map[string]any {
	return map[string]any{"type": "content", "content": map[string]any{
		"type": "image", "data": data, "mimeType": "image/png", "uri": "/executor/image.png",
	}}
}

func toolImageUpdate(id, status string, content ...any) map[string]any {
	update := map[string]any{
		"sessionUpdate": "tool_call_update", "toolCallId": id, "title": "Image generation", "kind": "other", "status": status,
	}
	if len(content) > 0 {
		update["content"] = content
	}
	return update
}

func startImageTurn(t *testing.T) *wireFixture {
	t.Helper()
	return beginImageTurn(newWireFixtureWithTimeout(t, 30*time.Second))
}

func beginImageTurn(fixture *wireFixture) *wireFixture {
	fixture.t.Helper()
	fixture.initialize()
	fixture.newSession(fixtureSession)
	_, request := fixture.prompt()
	fixture.reply(request, map[string]any{"messageId": "user-message"})
	fixture.state("running", "")
	return fixture
}

func requireImage(t *testing.T, event streams.AgentEvent, data string) {
	t.Helper()
	require.Empty(t, event.Text)
	require.NotEmpty(t, event.ProtocolMessageID)
	require.Equal(t, []streams.ContentBlock{{Type: "image", Data: data, MimeType: "image/png"}}, event.ContentBlocks)
}

func TestToolImagesEmitOnceOutsideToolPayload(t *testing.T) {
	// Both copies of the full image traverse the JSON decoder under race
	// instrumentation. Leave half the remaining test budget for cleanup and
	// other tests, and bound the wait even when go test has no deadline.
	timeout := 30 * time.Second
	if deadline, ok := t.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline)/2)
	}
	fixture := beginImageTurn(newWireFixtureWithTimeout(t, timeout))
	data := pngData(t, 1, 1374464)
	fixture.update(fixtureSession, toolImageUpdate("generate", "in_progress"))
	fixture.event(streams.EventTypeToolCall)

	completed := toolImageUpdate("generate", "completed", imageContent(data))
	completed["rawOutput"] = map[string]any{"status": "completed", "result": data}
	fixture.update(fixtureSession, completed)
	tool := fixture.event(streams.EventTypeToolUpdate)
	encoded, err := json.Marshal(tool)
	require.NoError(t, err)
	require.NotContains(t, string(encoded), data[:64])
	require.Less(t, len(encoded), 8<<10)
	message := fixture.event(streams.EventTypeMessageChunk)
	requireImage(t, message, data)
	require.Equal(t, uint64(27), message.PromptGeneration)
	require.Equal(t, "prompt:stable", message.DeliverySubmissionID)

	// Retained content is replayed on every later patch without a new image.
	fixture.update(fixtureSession, toolImageUpdate("generate", "completed"))
	require.Empty(t, fixture.event(streams.EventTypeToolUpdate).ToolCallContents)
	fixture.chunk(fixtureSession, "answer", "done")
	require.Equal(t, "done", fixture.event(streams.EventTypeMessageChunk).Text)
}

func TestToolImagesFromContentChunks(t *testing.T) {
	fixture := startImageTurn(t)
	fixture.update(fixtureSession, toolImageUpdate("generate", "in_progress"))
	fixture.event(streams.EventTypeToolCall)
	seen := map[string]bool{}
	for shade := uint8(1); shade <= 2; shade++ {
		data := pngData(t, shade, 0)
		fixture.update(fixtureSession, map[string]any{
			"sessionUpdate": "tool_call_content_chunk", "toolCallId": "generate", "content": imageContent(data),
		})
		fixture.event(streams.EventTypeToolUpdate)
		message := fixture.event(streams.EventTypeMessageChunk)
		requireImage(t, message, data)
		seen[message.ProtocolMessageID] = true
	}
	require.Len(t, seen, 2)
}

func TestToolImagesKeepOriginalTurnWhenLate(t *testing.T) {
	fixture := startImageTurn(t)
	fixture.update(fixtureSession, toolImageUpdate("generate", "in_progress"))
	fixture.event(streams.EventTypeToolCall)
	fixture.state("idle", "end_turn")
	for fixture.nextEvent().Type != streams.EventTypeComplete {
	}
	data := pngData(t, 1, 0)
	fixture.update(fixtureSession, toolImageUpdate("generate", "completed", imageContent(data)))
	var message streams.AgentEvent
	for message.Type != streams.EventTypeMessageChunk {
		message = fixture.nextEvent()
	}
	requireImage(t, message, data)
	require.Equal(t, uint64(27), message.PromptGeneration)
	require.Equal(t, "prompt:stable", message.DeliverySubmissionID)
}

func TestToolImagesReusedIDIsNewOccurrence(t *testing.T) {
	for name, test := range map[string]struct {
		generation   uint64
		clearContent bool
	}{
		"later prompt, content omitted": {generation: 28},
		"later prompt, content cleared": {generation: 28, clearContent: true},
		"same prompt, content omitted":  {generation: 27},
		"same prompt, content cleared":  {generation: 27, clearContent: true},
	} {
		t.Run(name, func(t *testing.T) {
			fixture := startImageTurn(t)
			data := pngData(t, 1, 0)
			completed := func() map[string]any {
				update := toolImageUpdate("generate", "completed", imageContent(data))
				update["rawOutput"] = map[string]any{"result": data}
				return update
			}
			fixture.update(fixtureSession, completed())
			fixture.event(streams.EventTypeToolCall)
			first := fixture.event(streams.EventTypeMessageChunk)
			fixture.adapter.mu.Lock()
			fixture.adapter.turn.generation = test.generation
			fixture.adapter.mu.Unlock()

			restarted := toolImageUpdate("generate", "in_progress")
			if test.clearContent {
				restarted["content"] = nil
			}
			fixture.update(fixtureSession, restarted)
			encoded, err := json.Marshal(fixture.event(streams.EventTypeToolUpdate))
			require.NoError(t, err)
			require.NotContains(t, string(encoded), data[:64])

			// A repeated completion delivers the new occurrence only once.
			fixture.update(fixtureSession, completed())
			fixture.event(streams.EventTypeToolUpdate)
			second := fixture.event(streams.EventTypeMessageChunk)
			requireImage(t, second, data)
			require.Equal(t, test.generation, second.PromptGeneration)
			require.NotEqual(t, first.ProtocolMessageID, second.ProtocolMessageID)
			fixture.update(fixtureSession, completed())
			fixture.event(streams.EventTypeToolUpdate)
			fixture.chunk(fixtureSession, "answer", "done")
			require.Equal(t, "done", fixture.event(streams.EventTypeMessageChunk).Text)
		})
	}
}

func TestToolImagesInvalidSiblingIsExplicit(t *testing.T) {
	fixture := startImageTurn(t)
	data := pngData(t, 1, 0)
	fixture.update(fixtureSession, toolImageUpdate("generate", "completed",
		imageContent(data), imageContent("invalid"), map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "kept"}}))
	tool := fixture.event(streams.EventTypeToolCall)
	require.Len(t, tool.ToolCallContents, 1)
	require.Equal(t, "kept", tool.ToolCallContents[0].Content.Text)
	requireImage(t, fixture.event(streams.EventTypeMessageChunk), data)
	require.Equal(t, []streams.ContentBlock{{Type: "image"}}, fixture.event(streams.EventTypeMessageChunk).ContentBlocks)
}

func TestAgentMessageImages(t *testing.T) {
	fixture := startImageTurn(t)
	first, second := pngData(t, 1, 0), pngData(t, 2, 0)
	block := func(data string) map[string]any { return imageContent(data)["content"].(map[string]any) }
	fixture.chunk(fixtureSession, "answer", "look")
	fixture.event(streams.EventTypeMessageChunk)
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": "answer", "content": block(first)})
	requireImage(t, fixture.event(streams.EventTypeMessageChunk), first)
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "agent_message", "messageId": "answer", "content": []any{
		map[string]any{"type": "text", "text": "look here"}, block(first), block(second),
	}})
	text := fixture.event(streams.EventTypeMessageChunk)
	require.Equal(t, " here", strings.TrimSuffix(text.Text, "\n"))
	require.Empty(t, text.ContentBlocks)
	requireImage(t, fixture.event(streams.EventTypeMessageChunk), second)
}
