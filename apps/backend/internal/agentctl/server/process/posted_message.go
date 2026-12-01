package process

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/types"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const (
	defaultPostedMessageClaimTimeout = 2 * time.Second
	maxPendingPostedMessageCalls     = 16
	postedMessageAckPollInterval     = 10 * time.Millisecond
	kandevMCPServerName              = "kandev"
)

// postedMessageCursor is a committed post's delivery stream and sequence.
type postedMessageCursor struct {
	streamID string
	sequence uint64
}

var (
	errPostedMessageStreamStopped = errors.New("agent output stream stopped before the message was published")
	errPostedMessageNotDurable    = errors.New("posted messages require durable agent output delivery")
)

// postedMessageBarrier pairs post_message_kandev MCP calls with the tool_call
// events the agent reported for them, within the current prompt generation.
// forwardUpdates records each committed event, so once a call is claimed every
// earlier agent event is already in the delivery journal.
type postedMessageBarrier struct {
	mu         sync.Mutex
	generation uint64
	pending    []adapter.AgentEvent
	seen       map[string]struct{}
	// orphans counts posts published without a tool call; that many later
	// post tool calls in the generation belong to them and are not claimable.
	orphans    int
	publishing int
	// committed locates the latest committed post in the delivery journal.
	committed postedMessageCursor
	wake      chan struct{}
	last      adapter.AgentEvent
}

func (b *postedMessageBarrier) observe(event adapter.AgentEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.last = event
	if event.PromptGeneration > b.generation {
		b.resetLocked(event.PromptGeneration)
	}
	switch {
	case event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError:
		b.resetLocked(b.generation)
	case isPostMessageToolCall(event):
		b.recordCallLocked(event)
	case event.Type == streams.EventTypeToolUpdate && terminalToolStatus(event.ToolStatus):
		b.discardLocked(event.ToolCallID)
	}
}

func (b *postedMessageBarrier) recordCallLocked(event adapter.AgentEvent) {
	if b.seen == nil {
		b.seen = make(map[string]struct{})
	}
	if event.ToolCallID != "" {
		if _, duplicate := b.seen[event.ToolCallID]; duplicate {
			return
		}
		b.seen[event.ToolCallID] = struct{}{}
	}
	if terminalToolStatus(event.ToolStatus) {
		return
	}
	if b.orphans > 0 {
		b.orphans--
		return
	}
	b.pending = append(b.pending, event)
	if len(b.pending) > maxPendingPostedMessageCalls {
		b.pending = b.pending[len(b.pending)-maxPendingPostedMessageCalls:]
	}
	b.signalLocked()
}

// resetLocked retires every unclaimed call when a turn ends or a new prompt
// generation starts; such calls can no longer pair with a post.
func (b *postedMessageBarrier) resetLocked(generation uint64) {
	b.generation = generation
	b.pending = nil
	b.seen = nil
	b.orphans = 0
	b.signalLocked()
}

// claim returns the oldest unclaimed post tool call. confirmed is false when
// none arrives before the timeout; fallback then carries the latest committed
// event for turn attribution.
func (b *postedMessageBarrier) claim(ctx context.Context, timeout time.Duration) (call adapter.AgentEvent, confirmed bool, err error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		b.mu.Lock()
		if len(b.pending) > 0 {
			call = b.pending[0]
			b.pending = b.pending[1:]
			b.publishing++
			b.mu.Unlock()
			return call, true, nil
		}
		wake := b.waitChLocked()
		b.mu.Unlock()
		select {
		case <-wake:
		case <-timer.C:
			b.mu.Lock()
			defer b.mu.Unlock()
			b.orphans++
			return b.last, false, nil
		case <-ctx.Done():
			return adapter.AgentEvent{}, false, ctx.Err()
		}
	}
}

// published releases a call returned by a confirmed claim and records where
// the post was committed; a zero cursor means it was not committed.
func (b *postedMessageBarrier) published(cursor postedMessageCursor) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.publishing--
	b.recordCommittedLocked(cursor)
}

func (b *postedMessageBarrier) recordCommitted(cursor postedMessageCursor) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.recordCommittedLocked(cursor)
}

func (b *postedMessageBarrier) recordCommittedLocked(cursor postedMessageCursor) {
	if cursor.sequence > 0 {
		b.committed = cursor
	}
	b.signalLocked()
}

// settle waits until every observed post call has been committed or retired,
// or until the deadline passes, and returns the latest committed post.
func (b *postedMessageBarrier) settle(ctx context.Context, deadline time.Time) postedMessageCursor {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		b.mu.Lock()
		if len(b.pending) == 0 && b.publishing == 0 {
			committed := b.committed
			b.mu.Unlock()
			return committed
		}
		wake := b.waitChLocked()
		committed := b.committed
		b.mu.Unlock()
		select {
		case <-wake:
		case <-timer.C:
			return committed
		case <-ctx.Done():
			return committed
		}
	}
}

func (b *postedMessageBarrier) discardLocked(toolCallID string) {
	if toolCallID == "" {
		return
	}
	for index, call := range b.pending {
		if call.ToolCallID == toolCallID {
			b.pending = append(b.pending[:index], b.pending[index+1:]...)
			b.signalLocked()
			return
		}
	}
}

func (b *postedMessageBarrier) waitChLocked() chan struct{} {
	if b.wake == nil {
		b.wake = make(chan struct{})
	}
	return b.wake
}

func (b *postedMessageBarrier) signalLocked() {
	if b.wake != nil {
		close(b.wake)
	}
	b.wake = make(chan struct{})
}

// isPostMessageToolCall reports whether a top-level tool_call event invokes the
// Kandev post_message_kandev tool, by its bare or Kandev-qualified name.
func isPostMessageToolCall(event adapter.AgentEvent) bool {
	if event.Type != streams.EventTypeToolCall || event.ParentToolCallID != "" {
		return false
	}
	names := []string{event.ToolName, event.ToolTitle}
	if event.NormalizedPayload != nil && event.NormalizedPayload.Generic() != nil {
		names = append(names, event.NormalizedPayload.Generic().Name)
	}
	for _, name := range names {
		if name == streams.PostMessageToolName {
			return true
		}
		if server, tool, ok := types.ParseQualifiedMCPToolName(name); ok &&
			server == kandevMCPServerName && tool == streams.PostMessageToolName {
			return true
		}
	}
	return false
}

// PostedMessagesAvailable reports whether posts can be committed to durable
// agent output, the only path that preserves their identity and tags.
func (m *Manager) PostedMessagesAvailable() bool {
	return m.deliveryJournalAvailable()
}

// PublishPostedMessage injects verbatim agent Markdown into the ordered agent
// output stream after the matching post_message_kandev tool call, and returns
// the message ID once the event is committed.
func (m *Manager) PublishPostedMessage(ctx context.Context, content string) (string, error) {
	if !m.PostedMessagesAvailable() {
		return "", errPostedMessageNotDurable
	}
	timeout := m.postedMessageTimeout()
	// Claim before validating: every post, even a rejected one, has its own
	// tool call, and that call must not pair with a later post.
	call, confirmed, err := m.postedMessages.claim(ctx, timeout)
	if err != nil {
		return "", err
	}
	var committed postedMessageCursor
	if confirmed {
		defer func() { m.postedMessages.published(committed) }()
	}
	if err := streams.ValidatePostedMessageContent(content); err != nil {
		return "", err
	}
	ordering := streams.PostedOrderingConfirmed
	if !confirmed {
		ordering = streams.PostedOrderingUnconfirmed
		m.logger.Warn("post_message_kandev tool call not observed before publishing",
			zap.Duration("timeout", timeout))
	}
	messageID := uuid.NewString()
	event := streams.NewPostedMessageEvent(messageID, content, ordering)
	event.SessionID = call.SessionID
	if event.SessionID == "" && m.cfg != nil {
		event.SessionID = m.cfg.SessionID
	}
	event.PromptGeneration = call.PromptGeneration
	event.DeliverySubmissionID = call.DeliverySubmissionID
	event.DeliverySubmissionID = m.deliverySubmissionIDForEvent(event)
	persisted, err := m.persistDeliveryEventContext(ctx, event)
	if err != nil {
		return "", err
	}
	if !m.sendUpdateBlockingRecorded(persisted) {
		return "", errPostedMessageStreamStopped
	}
	committed = postedMessageCursor{streamID: persisted.DeliveryStreamID, sequence: persisted.DeliverySequence}
	if !confirmed {
		m.postedMessages.recordCommitted(committed)
	}
	m.logger.Debug("published posted message",
		zap.String("message_id", messageID),
		zap.Int("content_bytes", len(content)),
		zap.String("ordering", ordering))
	return messageID, nil
}

// SettlePostedMessages blocks until every post_message_kandev call the agent
// already issued is committed and the backend has acknowledged projecting it,
// so a question created next sorts after the explanation even when the agent
// issued both tool calls in one batch. The wait is bounded.
func (m *Manager) SettlePostedMessages(ctx context.Context) {
	deadline := time.Now().Add(m.postedMessageTimeout())
	committed := m.postedMessages.settle(ctx, deadline)
	if committed.sequence == 0 {
		return
	}
	if !m.waitForDeliveryAck(ctx, committed, deadline) {
		m.logger.Warn("posted message not acknowledged before the question was created",
			zap.Uint64("delivery_sequence", committed.sequence))
	}
}

// waitForDeliveryAck reports whether the backend acknowledged projecting the
// cursor before the deadline. A missing journal or stream ends the wait.
func (m *Manager) waitForDeliveryAck(ctx context.Context, cursor postedMessageCursor, deadline time.Time) bool {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return true
	}
	ticker := time.NewTicker(postedMessageAckPollInterval)
	defer ticker.Stop()
	for {
		stream, err := deliveryJournal.GetStream(ctx, cursor.streamID)
		if err != nil || stream.Acknowledged >= cursor.sequence {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return false
		}
	}
}

func (m *Manager) postedMessageTimeout() time.Duration {
	if m.postedMessageClaimTimeout > 0 {
		return m.postedMessageClaimTimeout
	}
	return defaultPostedMessageClaimTimeout
}
