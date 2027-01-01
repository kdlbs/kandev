package acpv2

import (
	"encoding/json"
	"slices"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const contentTypeImage = "image"

// toolImageOwner binds one tool occurrence to the prompt that opened it, and
// records which of its images were delivered. Tool content is cumulative, so
// every later patch repeats earlier images.
type toolImageOwner struct {
	origin promptIdentity
	// occurrence counts earlier uses of the same tool call ID.
	occurrence uint64
	settled    bool
	delivered  map[string]bool
}

// splitImages separates images from the event that carried them. The caller
// must hold projectMu.
func (a *Adapter) splitImages(event streams.AgentEvent) (streams.AgentEvent, []streams.AgentEvent) {
	if event.Type == streams.EventTypeMessageChunk {
		return shared.SplitMessageImages(event)
	}
	if (event.Type != streams.EventTypeToolCall && event.Type != streams.EventTypeToolUpdate) || event.ToolCallID == "" {
		return event, nil
	}
	owner := a.toolImageOwner(event)
	event, images := shared.SplitToolImages(event, owner.origin.generation, owner.occurrence, func(id string) bool {
		if owner.delivered[id] {
			return false
		}
		if owner.delivered == nil {
			owner.delivered = make(map[string]bool)
		}
		owner.delivered[id] = true
		return true
	})
	for i := range images {
		images[i].DeliverySubmissionID = owner.origin.submissionID
	}
	return event, images
}

func (a *Adapter) toolImageOwner(event streams.AgentEvent) *toolImageOwner {
	owner := a.toolImages[event.ToolCallID]
	final := isFinalToolStatus(event.ToolStatus)
	// A settled call that becomes active again is a new use of the same ID.
	restarted := owner != nil && owner.settled && !final && !event.ToolStatusMissing && event.ToolStatus != ""
	if owner == nil || restarted {
		occurrence := uint64(0)
		if restarted {
			occurrence = owner.occurrence + 1
		}
		owner = &toolImageOwner{origin: promptIdentityFromEvent(&event), occurrence: occurrence}
		if a.toolImages == nil {
			a.toolImages = make(map[string]*toolImageOwner)
		}
		a.toolImages[event.ToolCallID] = owner
	}
	owner.settled = owner.settled || final
	return owner
}

func toolRestarts(previous, patch wire.ToolCallUpdate) bool {
	status, _ := previous.Status.Get()
	return isFinalToolStatus(toolStatus(status)) && toolUpdateReportsActiveStatus(&patch)
}

// dropRetainedImages removes the images of a settled occurrence, so that a
// restarted call cannot deliver them as its own result. The raw output goes
// with them because it can repeat the same bytes.
func dropRetainedImages(tool *wire.ToolCallUpdate) {
	content, _ := tool.Content.Get()
	kept := slices.DeleteFunc(slices.Clone(content), func(item wire.ToolCallContent) bool {
		return item.Content != nil && item.Content.Type == contentTypeImage
	})
	if len(kept) == len(content) {
		return
	}
	tool.Content = acp.OptionalValue(kept)
	tool.RawOutput = acp.Optional[json.RawMessage]{}
}

// newMessageImages returns the images that a message update adds. A snapshot
// repeats the images that earlier chunks delivered.
func newMessageImages(previous, content []wire.ContentBlock, appendChunk bool) []streams.ContentBlock {
	known := make(map[string]bool)
	if !appendChunk {
		for _, block := range previous {
			if block.Type == contentTypeImage {
				known[valueOrZero(block.Data)+valueOrZero(block.URI)] = true
			}
		}
	}
	var images []streams.ContentBlock
	for i := range content {
		block := &content[i]
		if block.Type == contentTypeImage && !known[valueOrZero(block.Data)+valueOrZero(block.URI)] {
			images = append(images, *projectedContent(block))
		}
	}
	return images
}
