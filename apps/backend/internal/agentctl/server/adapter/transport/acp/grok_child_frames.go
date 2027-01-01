package acp

import (
	"encoding/json"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// handleGrokChildNotification intercepts every non-root Grok session update.
// Root frames return false so the ordinary conversion and session-load rules
// remain in force. All other session IDs are consumed here.
func (a *Adapter) handleGrokChildNotification(n acp.SessionNotification, promptGeneration uint64) bool {
	if a.agentID != grokAgentID {
		return false
	}
	sessionID := string(n.SessionId)
	a.mu.Lock()
	root, known := a.grokRootSessionLocked()
	if !known || root == "" || sessionID == "" || sessionID == root {
		a.mu.Unlock()
		return false
	}
	if a.closed || a.isLoadingSession {
		a.mu.Unlock()
		return true
	}
	tracker := a.ensureGrokTrackerLocked(root)
	if n.Update.UserMessageChunk != nil {
		if taskCallID := grokTaskCallID(n.Update.UserMessageChunk.Meta); taskCallID != "" {
			result := a.bindGrokChildLocked(tracker, root, sessionID, taskCallID, promptGeneration)
			a.mu.Unlock()
			a.dispatchGrokBindResult(root, taskCallID, result)
			return true
		}
	}
	child := tracker.children[sessionID]
	if child == nil {
		firstDrop := tracker.markForeign(sessionID)
		a.mu.Unlock()
		if firstDrop {
			a.logDroppedGrokChildFrames(sessionID, 1)
		}
		return true
	}
	if child.bound {
		callID := child.callID
		a.mu.Unlock()
		a.routeGrokChildFrame(root, callID, n, promptGeneration)
		return true
	}
	logCount := a.bufferGrokUnboundFrameLocked(child, n, promptGeneration)
	a.mu.Unlock()
	if logCount > 0 {
		a.logDroppedGrokChildFrames(sessionID, logCount)
	}
	return true
}

func grokTaskCallID(meta map[string]any) string {
	if meta == nil {
		return ""
	}
	id, _ := meta[grokTaskCallIDMetaKey].(string)
	return id
}

func (a *Adapter) bindGrokChildLocked(
	tracker *grokChildTracker, root, sessionID, callID string, promptGeneration uint64,
) grokBindResult {
	child := tracker.children[sessionID]
	if child == nil {
		child = &grokChild{
			sessionID:       sessionID,
			parentSessionID: root,
			startedAt:       time.Now().UTC(),
		}
		tracker.children[sessionID] = child
	}
	if child.bound {
		return grokBindResult{}
	}
	if existing := tracker.byCall[callID]; existing != nil && existing != child {
		return grokBindResult{}
	}
	child.bound = true
	child.callID = callID
	tracker.byCall[callID] = child
	var result grokBindResult
	if card := tracker.cards[callID]; card != nil &&
		applyGrokChildMetadata(card.payload.SubagentTask(), child) {
		card.payload = card.payload.Snapshot()
		event := grokCardEvent(root, callID, card, promptGeneration, "", nil)
		result.cardEvent = &event
	}
	result.pending = child.pending
	child.pending = nil
	child.pendingBytes = 0
	if child.finish != nil && !child.finishEmitted {
		if event, ok := a.buildGrokFinishEventLocked(root, tracker, child, promptGeneration); ok {
			result.finishEvent = &event
		}
	}
	return result
}

func (a *Adapter) dispatchGrokBindResult(root, callID string, result grokBindResult) {
	if result.cardEvent != nil {
		a.sendUpdate(*result.cardEvent)
	}
	for _, frame := range result.pending {
		a.routeGrokChildFrame(root, callID, frame.notif, frame.promptGeneration)
	}
	if result.finishEvent != nil {
		a.sendUpdate(*result.finishEvent)
	}
}

func (a *Adapter) bufferGrokUnboundFrameLocked(
	child *grokChild, n acp.SessionNotification, promptGeneration uint64,
) int {
	size := encodedNotificationSize(n)
	if len(child.pending) >= maxGrokPendingChildFrames ||
		child.pendingBytes+size > maxGrokPendingChildBytes {
		child.droppedOverflow++
		if child.overflowLogged {
			return 0
		}
		child.overflowLogged = true
		return child.droppedOverflow
	}
	child.pending = append(child.pending, grokPendingFrame{
		notif:            n,
		promptGeneration: promptGeneration,
		size:             size,
	})
	child.pendingBytes += size
	return 0
}

func encodedNotificationSize(n acp.SessionNotification) int {
	encoded, err := json.Marshal(n)
	if err != nil {
		return 0
	}
	return len(encoded)
}

func (a *Adapter) routeGrokChildFrame(
	root, callID string, n acp.SessionNotification, promptGeneration uint64,
) {
	update := n.Update
	switch {
	case update.AgentMessageChunk != nil:
		event := a.convertMessageChunkWithProtocolID(
			root,
			update.AgentMessageChunk.Content,
			acpAssistantRole,
			derefStr(update.AgentMessageChunk.MessageId),
		)
		if event != nil {
			event.ParentToolCallID = callID
			a.sendUpdate(*event)
		}
	case update.AgentThoughtChunk != nil:
		text := update.AgentThoughtChunk.Content.Text
		if text == nil {
			return
		}
		a.sendUpdate(AgentEvent{
			Type:              streams.EventTypeReasoning,
			SessionID:         root,
			ParentToolCallID:  callID,
			ProtocolMessageID: derefStr(update.AgentThoughtChunk.MessageId),
			ReasoningText:     text.Text,
			PromptGeneration:  promptGeneration,
		})
	case update.ToolCall != nil:
		a.opencodeChildConversion.Store(true)
		event := a.convertToolCallUpdateForGeneration(root, update.ToolCall, promptGeneration)
		a.opencodeChildConversion.Store(false)
		a.sendGrokChildConvertedEvent(root, callID, event)
	case update.ToolCallUpdate != nil:
		a.opencodeChildConversion.Store(true)
		event := a.convertToolCallResultUpdateForGeneration(root, update.ToolCallUpdate, promptGeneration)
		a.opencodeChildConversion.Store(false)
		a.sendGrokChildConvertedEvent(root, callID, event)
	}
}

func (a *Adapter) sendGrokChildConvertedEvent(root, callID string, event *AgentEvent) {
	if event == nil {
		return
	}
	event.SessionID = root
	event.ParentToolCallID = callID
	a.trackToolCallLineage(event.ToolCallID, callID)
	a.sendUpdate(*event)
	for i := range event.TrailingEvents {
		trailing := event.TrailingEvents[i]
		trailing.SessionID = root
		if trailing.ParentToolCallID == "" {
			trailing.ParentToolCallID = callID
		}
		a.sendUpdate(trailing)
	}
}
