package acp

import (
	"strings"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const openCodeChildOutputFlushBytes = 1024

func openCodeChildCapabilities() streams.WorkloadCapabilities {
	return streams.WorkloadCapabilities{
		Discovery:  "events_only",
		Output:     "stream",
		Transcript: true,
	}
}

type openCodeChildOutput struct {
	buffer           strings.Builder
	offset           int64
	hasOutput        bool
	trailingNewlines int
	needsBreak       bool
}

func (o *openCodeChildOutput) reset() {
	*o = openCodeChildOutput{}
}

func (o *openCodeChildOutput) append(child *openCodeChild, text string) (AgentEvent, bool) {
	if text == "" {
		return AgentEvent{}, false
	}
	if o.needsBreak {
		if o.hasOutput {
			switch o.trailingNewlines {
			case 0:
				o.buffer.WriteString("\n\n")
				o.trailingNewlines = 2
			case 1:
				o.buffer.WriteByte('\n')
				o.trailingNewlines = 2
			}
		}
		o.needsBreak = false
	}
	o.buffer.WriteString(text)
	o.hasOutput = true
	o.trailingNewlines = trailingNewlineCount(o.trailingNewlines, text)
	if strings.ContainsRune(text, '\n') || o.buffer.Len() >= openCodeChildOutputFlushBytes {
		return o.flush(child)
	}
	return AgentEvent{}, false
}

func (o *openCodeChildOutput) afterTool(child *openCodeChild) (AgentEvent, bool) {
	event, ok := o.flush(child)
	o.needsBreak = true
	return event, ok
}

func (o *openCodeChildOutput) flush(child *openCodeChild) (AgentEvent, bool) {
	if o.buffer.Len() == 0 {
		return AgentEvent{}, false
	}
	chunk := o.buffer.String()
	o.buffer.Reset()
	offset := o.offset
	o.offset += int64(len(chunk))
	return openCodeChildOutputEvent(child, chunk, offset), true
}

func trailingNewlineCount(prev int, text string) int {
	count := 0
	for i := len(text) - 1; i >= 0 && text[i] == '\n'; i-- {
		count++
		if count >= 2 {
			return 2
		}
	}
	if count == len(text) {
		return min(2, prev+count)
	}
	return count
}

func openCodeChildOutputEvent(child *openCodeChild, chunk string, offset int64) AgentEvent {
	return AgentEvent{
		Type:             streams.EventTypeBackgroundWorkOutput,
		SessionID:        child.rootSessionID,
		ParentToolCallID: child.cardID,
		BackgroundWorkOutput: &streams.WorkloadOutputChunk{
			SessionID: child.rootSessionID,
			WorkID:    child.workID,
			RunID:     child.workID,
			Chunk:     chunk,
			Offset:    offset,
			Stream:    "stdout",
		},
	}
}
