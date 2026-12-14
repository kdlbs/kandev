package process

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/adapter"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

const (
	defaultPostedMessageClaimTimeout = 2 * time.Second
	maxPendingPostedMessageCalls     = 16
	postedMessageAckPollInterval     = 10 * time.Millisecond
	kandevMCPServerName              = "kandev"
	askUserQuestionToolName          = "ask_user_question_kandev"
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

// postedMessageBarrier pairs post_message_kandev and ask_user_question_kandev
// MCP calls with the tool_call events the agent reported for them, within the
// current prompt generation. forwardUpdates records each committed event, so
// once a call is claimed every earlier agent event is already in the delivery
// journal.
type postedMessageBarrier struct {
	mu         sync.Mutex
	generation uint64
	pending    []adapter.AgentEvent
	seen       map[string]struct{}
	// orphans counts posts published without a tool call; that many later
	// post tool calls in the generation belong to them and are not claimable.
	orphans    int
	publishing int
	// questions holds unclaimed question tool call IDs. A question settles only
	// after claiming its own call, so every post the agent issued before it in
	// the same batch has been observed.
	questions       []string
	questionOrphans int
	// committed locates the latest committed post in the delivery journal.
	committed postedMessageCursor
	wake      chan struct{}
	last      adapter.AgentEvent
}

func (b *postedMessageBarrier) observe(event adapter.AgentEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if event.PromptGeneration > b.generation {
		b.resetLocked(event.PromptGeneration)
	}
	if event.PromptGeneration != 0 && event.PromptGeneration < b.generation {
		return
	}
	b.last = event
	switch {
	case event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError:
		b.resetLocked(b.generation)
	case isKandevToolCall(event, streams.PostMessageToolName):
		b.recordCallLocked(event)
	case isKandevToolCall(event, askUserQuestionToolName):
		b.recordQuestionLocked(event)
	case event.Type == streams.EventTypeToolUpdate && terminalToolStatus(event.ToolStatus):
		b.discardLocked(event.ToolCallID)
	}
}

// firstActiveStartLocked reports whether a tool_call event is the first,
// non-terminal start of its call.
func (b *postedMessageBarrier) firstActiveStartLocked(event adapter.AgentEvent) bool {
	if b.seen == nil {
		b.seen = make(map[string]struct{})
	}
	if event.ToolCallID != "" {
		if _, duplicate := b.seen[event.ToolCallID]; duplicate {
			return false
		}
		b.seen[event.ToolCallID] = struct{}{}
	}
	return !terminalToolStatus(event.ToolStatus)
}

func (b *postedMessageBarrier) recordQuestionLocked(event adapter.AgentEvent) {
	if !b.firstActiveStartLocked(event) {
		return
	}
	if b.questionOrphans > 0 {
		b.questionOrphans--
		return
	}
	b.questions = append(b.questions, event.ToolCallID)
	if len(b.questions) > maxPendingPostedMessageCalls {
		b.questions = b.questions[len(b.questions)-maxPendingPostedMessageCalls:]
	}
	b.signalLocked()
}

func (b *postedMessageBarrier) recordCallLocked(event adapter.AgentEvent) {
	if !b.firstActiveStartLocked(event) {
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
	b.questions = nil
	b.questionOrphans = 0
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
		if call, ok := b.takePendingLocked(); ok {
			b.mu.Unlock()
			return call, true, nil
		}
		wake := b.waitChLocked()
		b.mu.Unlock()
		select {
		case <-wake:
		case <-timer.C:
			return b.expireClaim()
		case <-ctx.Done():
			b.cancelClaim()
			return adapter.AgentEvent{}, false, ctx.Err()
		}
	}
}

// cancelClaim ends a claim when its caller cancels. A call observed at the same
// moment is dropped instead of recording an orphan, so it cannot shift pairing
// for later posts in the generation.
func (b *postedMessageBarrier) cancelClaim() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.pending) > 0 {
		b.pending = b.pending[1:]
		b.signalLocked()
		return
	}
	b.orphans++
}

// expireClaim ends a claim at its timeout. A call observed at the same moment
// is still claimed; otherwise the post becomes an orphan whose late call a
// later observation consumes. Both paths hold publishing until the post commits
// or fails so SettlePostedMessages does not overtake an in-flight publish.
func (b *postedMessageBarrier) expireClaim() (adapter.AgentEvent, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if call, ok := b.takePendingLocked(); ok {
		return call, true, nil
	}
	b.orphans++
	b.publishing++
	return b.last, false, nil
}

func (b *postedMessageBarrier) takePendingLocked() (adapter.AgentEvent, bool) {
	if len(b.pending) == 0 {
		return adapter.AgentEvent{}, false
	}
	call := b.pending[0]
	b.pending = b.pending[1:]
	b.publishing++
	return call, true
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

// recordCommittedLocked keeps the latest committed post. Concurrent publishers
// can finish out of order, so a lower sequence on the same stream never
// replaces a higher one; a post on another stream follows a stream rotation
// and replaces it.
func (b *postedMessageBarrier) recordCommittedLocked(cursor postedMessageCursor) {
	if cursor.sequence > 0 && (cursor.streamID != b.committed.streamID || cursor.sequence > b.committed.sequence) {
		b.committed = cursor
	}
	b.signalLocked()
}

// settle claims the question's own tool call, then waits until every observed
// post call has been committed or retired, or until the deadline passes, and
// returns the latest committed post.
func (b *postedMessageBarrier) settle(ctx context.Context, deadline time.Time) postedMessageCursor {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	if !b.claimQuestion(ctx, timer.C) {
		return b.latestCommitted()
	}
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

// claimQuestion takes the oldest unclaimed question tool call. It reports
// false when the deadline or context ends first; the question's call is then
// an orphan that a later observation consumes.
func (b *postedMessageBarrier) claimQuestion(ctx context.Context, expired <-chan time.Time) bool {
	for {
		b.mu.Lock()
		if b.takeQuestionLocked() {
			b.mu.Unlock()
			return true
		}
		wake := b.waitChLocked()
		b.mu.Unlock()
		select {
		case <-wake:
		case <-expired:
			return b.expireQuestion()
		case <-ctx.Done():
			return b.expireQuestion()
		}
	}
}

func (b *postedMessageBarrier) takeQuestionLocked() bool {
	if len(b.questions) == 0 {
		return false
	}
	b.questions = b.questions[1:]
	return true
}

// expireQuestion claims a question call observed at the same moment, or
// records an orphan for its late call.
func (b *postedMessageBarrier) expireQuestion() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.takeQuestionLocked() {
		return true
	}
	b.questionOrphans++
	return false
}

func (b *postedMessageBarrier) latestCommitted() postedMessageCursor {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.committed
}

func (b *postedMessageBarrier) discardLocked(toolCallID string) {
	if toolCallID == "" {
		return
	}
	for index, id := range b.questions {
		if id == toolCallID {
			b.questions = append(b.questions[:index], b.questions[index+1:]...)
			b.signalLocked()
			return
		}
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

// isKandevToolCall reports whether a top-level tool_call event invokes the
// named Kandev tool, by its bare or Kandev-qualified name.
func isKandevToolCall(event adapter.AgentEvent, tool string) bool {
	if event.Type != streams.EventTypeToolCall || event.ParentToolCallID != "" {
		return false
	}
	names := []string{event.ToolName, event.ToolTitle}
	if event.NormalizedPayload != nil && event.NormalizedPayload.Generic() != nil {
		names = append(names, event.NormalizedPayload.Generic().Name)
	}
	for _, name := range names {
		if name == tool {
			return true
		}
		if server, qualified, ok := types.ParseQualifiedMCPToolName(name); ok &&
			server == kandevMCPServerName && qualified == tool {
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
	defer func() { m.postedMessages.published(committed) }()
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
	if committed.sequence == 0 || ctx.Err() != nil {
		return
	}
	if !m.waitForDeliveryAck(ctx, committed, deadline) && ctx.Err() == nil {
		m.logger.Warn("posted message not acknowledged before the question was created",
			zap.Uint64("delivery_sequence", committed.sequence))
	}
}

// waitForDeliveryAck reports whether the backend acknowledged projecting the
// cursor before the deadline. A missing journal ends the wait; a stream that
// cannot be read is polled until the deadline.
func (m *Manager) waitForDeliveryAck(ctx context.Context, cursor postedMessageCursor, deadline time.Time) bool {
	deliveryJournal, err := m.DeliveryJournal()
	if err != nil {
		return true
	}
	ticker := time.NewTicker(postedMessageAckPollInterval)
	defer ticker.Stop()
	for {
		stream, err := deliveryJournal.GetStream(ctx, cursor.streamID)
		if err == nil && stream.Acknowledged >= cursor.sequence {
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
