package process

import (
	"encoding/json"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types/deliverylimits"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func prepareImageMessage(event adapter.AgentEvent, limit int64) adapter.AgentEvent {
	if event.Type != streams.EventTypeMessageChunk || len(event.ContentBlocks) == 0 {
		return event
	}
	blocks := event.ContentBlocks
	event.ContentBlocks = nil
	envelope, err := json.Marshal(event)
	if err != nil {
		event.ContentBlocks = blocks
		return event
	}
	remaining := deliverylimits.EventEnvelopeBytes(limit) - int64(len(envelope)) - 1024
	event.ContentBlocks = make([]streams.ContentBlock, 0, len(blocks))
	for _, block := range blocks {
		encoded, err := json.Marshal(block)
		if block.Type == "image" && (err != nil || int64(len(encoded)) > remaining) {
			block = streams.ContentBlock{Type: "image"}
			encoded, _ = json.Marshal(block)
		}
		remaining -= int64(len(encoded)) + 1
		event.ContentBlocks = append(event.ContentBlocks, block)
	}
	return event
}
