package acp

import (
	"slices"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// Tool images use standalone message envelopes rather than the smaller tool display budget.
func (a *Adapter) splitToolImages(event AgentEvent) (AgentEvent, []AgentEvent) {
	if event.Type == streams.EventTypeMessageChunk {
		return withPreparedImages(event), nil
	}
	if event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate {
		return event, nil
	}
	return shared.SplitToolImages(event, a.toolImagePromptGeneration(event), 0, nil)
}

func withPreparedImages(event AgentEvent) AgentEvent {
	blocks := slices.Clone(event.ContentBlocks)
	for i, block := range blocks {
		if block.Type == contentTypeImage && block.Data != "" {
			blocks[i] = shared.PrepareImage(block)
		}
	}
	event.ContentBlocks = blocks
	return event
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
