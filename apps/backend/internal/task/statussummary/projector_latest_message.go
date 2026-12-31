package statussummary

import (
	"context"
	"errors"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/events"
)

var errIncompleteLatestMessage = errors.New("latest message needs a session, a message, a time, and a preview")

// LatestMessageLoader returns the newest previewable agent message of every
// session of one task. A session without one is absent.
type LatestMessageLoader func(ctx context.Context, taskID string) (map[string]LatestMessageSummary, error)

// restoreLatestMessages reads every session's newest message after a cold
// start or a rejected write. A failed read keeps the stored preview.
func (p *Projector) restoreLatestMessages(ctx context.Context, taskID string, state *projectionState) {
	state.latestMessages = nil
	state.latestObserved = false
	if p.loadLatestMessages == nil {
		return
	}
	loaded, err := p.loadLatestMessages(ctx, taskID)
	if err != nil {
		p.logger.Warn("failed to load latest messages for task status summary",
			zap.String("task_id", taskID),
			zap.Error(err))
		return
	}
	state.latestMessages = make(map[string]LatestMessageSummary, len(loaded))
	for sessionID, message := range loaded {
		state.latestMessages[sessionID] = message
	}
	state.latestObserved = true
}

// refreshLatestMessagesBeforeEventLocked performs the reads an event needs
// before its synchronous fold: all sessions while they are unobserved, and
// again when the message that is shown stops being one, because only the
// database knows the message before it.
func (p *Projector) refreshLatestMessagesBeforeEventLocked(
	ctx context.Context,
	taskID string,
	state *projectionState,
	eventType string,
	data map[string]interface{},
) {
	if p.loadLatestMessages == nil || !isLatestMessageEvent(eventType) {
		return
	}
	if state.latestObserved {
		if !latestMessageWithdrawn(state, eventType, data) {
			return
		}
		// Forget it first, so a failed read cannot bring the text back.
		delete(state.latestMessages, stringField(data, "session_id"))
	}
	state.latestBaseline = deriveLatestMessage(state)
	p.restoreLatestMessages(ctx, taskID, state)
}

func isLatestMessageEvent(eventType string) bool {
	switch eventType {
	case events.MessageAdded, events.MessageUpdated, events.MessageDeleted, events.SessionRemoved:
		return true
	default:
		return false
	}
}

func latestMessageWithdrawn(state *projectionState, eventType string, data map[string]interface{}) bool {
	current, tracked := state.latestMessages[stringField(data, "session_id")]
	if !tracked || current.MessageID != stringField(data, "message_id") {
		return false
	}
	return eventType == events.MessageDeleted ||
		(eventType == events.MessageUpdated && latestMessageFromEvent(data) == nil)
}

func latestMessageFromEvent(data map[string]interface{}) *LatestMessageSummary {
	metadata, _ := data["metadata"].(map[string]interface{})
	return LatestMessageFromSource(
		stringField(data, "session_id"), stringField(data, "message_id"), stringField(data, "author_type"),
		stringField(data, "type"), stringField(data, "content"), metadata, timeValue(data["created_at"]),
	)
}

// applyLatestMessageEventLocked folds one event into the per-session messages.
// It only moves a session forward or rewrites the message it already holds, so
// replaying it after a rejected write is idempotent.
func applyLatestMessageEventLocked(state *projectionState, eventType string, data map[string]interface{}) {
	if !state.latestObserved {
		return
	}
	switch eventType {
	case events.MessageAdded, events.MessageUpdated:
		message := latestMessageFromEvent(data)
		if message == nil {
			return
		}
		current, tracked := state.latestMessages[message.SessionID]
		if !tracked || current.MessageID == message.MessageID || message.rank().After(current.rank()) {
			state.latestMessages[message.SessionID] = *message
		}
	case events.SessionRemoved:
		delete(state.latestMessages, firstString(data, "session_id", "id"))
	}
}

// deriveLatestMessage uses the per-session messages once they were read, and
// the stored preview until then.
func deriveLatestMessage(state *projectionState) *LatestMessageSummary {
	if !state.latestObserved {
		return cloneLatestMessage(state.latestBaseline)
	}
	return SelectLatestMessage(state.latestMessages, state.pending)
}

func latestMessageDiffersFromCurrent(state *projectionState) bool {
	var current *LatestMessageSummary
	if state.current != nil {
		current = state.current.LatestMessage
	}
	return !EqualLatestMessage(current, deriveLatestMessage(state))
}

// deferrableChangeOnly reports whether the derived summary differs from the
// stored one only by changes that may wait for the hold: newly unread sessions
// and a latest message that moved forward or grew. An agent streams its text in
// many small updates, so holding them turns a long answer into one write per
// hold instead of one per update. A message that disappears is never held.
func deferrableChangeOnly(current *TaskStatusSummary, next TaskStatusSummary) bool {
	if current == nil {
		return false
	}
	if latestMessageAdvanced(current.LatestMessage, next.LatestMessage) {
		next.LatestMessage = current.LatestMessage
		if current.SemanticEqual(next) {
			return true
		}
	}
	return unreadRiseOnly(current, next)
}

func latestMessageAdvanced(current, next *LatestMessageSummary) bool {
	if next == nil {
		return false
	}
	return current == nil || current.MessageID == next.MessageID || next.rank().After(current.rank())
}
