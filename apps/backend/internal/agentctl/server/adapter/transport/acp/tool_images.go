package acp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// Tool images use standalone message envelopes rather than the smaller tool display budget.
func (a *Adapter) splitToolImages(event AgentEvent) (AgentEvent, []AgentEvent) {
	if (event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate) || event.ToolCallID == "" {
		return event, nil
	}
	generation := a.toolImagePromptGeneration(event)
	var messages []AgentEvent
	contents := make([]streams.ToolCallContentItem, 0, len(event.ToolCallContents))
	seen := make(map[string]bool)
	for _, item := range event.ToolCallContents {
		if item.Content == nil || item.Content.Type != contentTypeImage {
			contents = append(contents, item)
			continue
		}
		block := *item.Content
		identityData := block.Data
		if identityData == "" {
			identityData = block.URI
		}
		digest := sha256.Sum256([]byte(block.MimeType + "\x00" + identityData))
		identity := fmt.Sprintf("%s\x00%s\x00%d\x00%x", event.SessionID, event.ToolCallID, generation, digest)
		id := fmt.Sprintf("tool-image-%x", sha256.Sum256([]byte(identity)))
		if seen[id] {
			continue
		}
		seen[id] = true
		event.NormalizedPayload = event.NormalizedPayload.Snapshot()
		if event.NormalizedPayload != nil && event.NormalizedPayload.Generic() != nil {
			output := event.NormalizedPayload.Generic().Output
			event.NormalizedPayload.Generic().Output = withoutImageBytes(output, block.Data)
		}
		if validToolImage(block) {
			block = streams.ContentBlock{Type: contentTypeImage, Data: block.Data, MimeType: block.MimeType}
		} else {
			block = streams.ContentBlock{Type: contentTypeImage}
		}
		messages = append(messages, AgentEvent{
			Type: streams.EventTypeMessageChunk, SessionID: event.SessionID,
			ProtocolMessageID: id,
			PromptGeneration:  generation, AttemptID: event.AttemptID,
			TurnID: event.TurnID, ParentToolCallID: event.ParentToolCallID,
			ContentBlocks: []streams.ContentBlock{block},
		})
	}
	if len(messages) > 0 {
		event.ToolCallContents = contents
	}
	return event, messages
}

func validToolImage(block streams.ContentBlock) bool {
	const maxEncoded = deliverylimits.MaxEventBytes - 2*deliverylimits.DeliveryEnvelopeAllowanceBytes
	if block.Data == "" || int64(len(block.Data)) > maxEncoded {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(block.Data)
	if err != nil {
		return false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 16_000_000 {
		return false
	}
	if block.MimeType != "image/"+format {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(data))
	return err == nil
}

func withoutImageBytes(value any, data string) any {
	switch v := value.(type) {
	case string:
		if len(v) > 64 && strings.HasPrefix(data, v) {
			return "[image content]"
		}
	case map[string]any:
		result := make(map[string]any, len(v))
		for key, child := range v {
			result[key] = withoutImageBytes(child, data)
		}
		return result
	case []any:
		result := make([]any, len(v))
		for index, child := range v {
			result[index] = withoutImageBytes(child, data)
		}
		return result
	}
	return value
}

// Retired tool updates keep their original image identity and turn ownership.
func (a *Adapter) toolImagePromptGeneration(event AgentEvent) uint64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	key := retiredToolCallKey{sessionID: event.SessionID, nativeGeneration: a.nativeGeneration, toolCallID: event.ToolCallID}
	if generation, known := a.retiredToolGenerations[key]; known {
		return generation
	}
	if generation, known := a.toolCallGenerations[event.ToolCallID]; known {
		return generation
	}
	return event.PromptGeneration
}
