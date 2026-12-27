package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/orchestrator/messagequeue"
	"github.com/kandev/kandev/internal/task/models"
)

// drainQueuedMessageForPromptableSessionWithHandoff is a sibling of
// drainQueuedMessageForPromptableSessionOutcome for the step-entry dispatch
// branches whose only activity is draining a queued message. It duplicates
// that function's guard/reserve tail instead of adding a splice parameter to
// the shared drain chain, which has 12 production call sites that are not
// step entries at all and must keep their existing behavior unchanged. The
// handoff is claimed only once a message is confirmed about to be
// dispatched, and is carried on a LOCAL COPY of that message's metadata —
// never onto the stored queue entry — so a skipped or paused reservation
// cannot lose or double-append it on a later drain. It rides as metadata
// rather than being spliced onto Content directly because the actual
// dispatch still runs entity-reference expansion over Content; appending the
// handoff here would let that expansion land after it, violating the
// "handoff last" rule whenever the queued message itself carries references.
func (s *Service) drainQueuedMessageForPromptableSessionWithHandoff(
	ctx context.Context, taskID, sessionID, stepID string, once *stepHandoffOnce,
) bool {
	lock, release := s.acquireCancelInFlightGuard(sessionID)
	defer release()
	lock.Lock()
	defer lock.Unlock()
	if s.isCancelInFlight(sessionID) {
		return false
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		s.logger.Warn("failed to reload session before handoff-aware drain",
			zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	if err := s.checkSessionPromptable(session.TaskID, sessionID, session.State); err != nil {
		return false
	}
	if !s.canDrainQueuedMessage(sessionID) {
		return false
	}
	identity := messagequeue.QueueSessionIdentity{
		TaskID:               session.TaskID,
		SessionID:            session.ID,
		SessionIncarnationID: session.QueueIncarnationID,
	}
	if identity.TaskID != taskID || identity.SessionIncarnationID == "" {
		return false
	}
	queuedMsg, ok, autoRun, err := s.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	if err != nil || !autoRun || !ok || queuedMsg == nil {
		return false
	}
	if queuedMsg.Content != "" || len(queuedMsg.Attachments) > 0 {
		if handoffText := s.resolveStepHandoffText(ctx, once, taskID, stepID, true); handoffText != "" {
			queuedMsg = withStepHandoffMetadata(queuedMsg, handoffText)
		}
	}
	return s.dispatchTakenQueuedMessageForSession(ctx, identity, queuedMsg, ok)
}

func (s *Service) canDrainQueuedMessage(sessionID string) bool {
	return s.messageQueue != nil &&
		!s.isQueuedDispatchInFlight(sessionID) &&
		!s.isSteerInFlight(sessionID)
}

// withStepHandoffMetadata returns a shallow copy of msg carrying handoffText
// under messagequeue.MetadataStepHandoff, leaving the original message (and
// its metadata map) untouched so a later drain of the same stored entry never
// observes a handoff it was not itself claimed for.
func withStepHandoffMetadata(msg *messagequeue.QueuedMessage, handoffText string) *messagequeue.QueuedMessage {
	spliced := *msg
	metadata := make(map[string]interface{}, len(msg.Metadata)+1)
	for k, v := range msg.Metadata {
		metadata[k] = v
	}
	metadata[messagequeue.MetadataStepHandoff] = handoffText
	spliced.Metadata = metadata
	return &spliced
}

// stepHandoffFromQueuedMetadata extracts a claimed handoff carried through a
// queued message's metadata (see withStepHandoffMetadata / queueAutoStartPrompt),
// so a deferred dispatch path can append it last, after entity-reference
// expansion, instead of losing it or racing that expansion.
func stepHandoffFromQueuedMetadata(metadata map[string]interface{}) string {
	handoff, _ := metadata[messagequeue.MetadataStepHandoff].(string)
	return handoff
}

// stepHandoffPromptHeading is the fixed heading the claimed handoff text is
// appended under, last in the composed prompt. Not localized: the same class
// as workflowInstructionsHeading, sent to the model rather than rendered to a
// user.
const stepHandoffPromptHeading = "## Context from the previous workflow step"

// setStepHandoffCarryMetadata applies the same single-slot carry semantics to
// a task snapshot before a workflow transition is persisted. Keeping the token
// on that snapshot makes admission and carry publication one database write,
// so a queued task cannot be promoted in the gap between the transition and a
// later metadata update.
func setStepHandoffCarryMetadata(task *models.Task, nextStepID string, signal *models.PendingStepCompletionSignal) {
	if task == nil || nextStepID == "" {
		return
	}
	if task.Metadata == nil {
		task.Metadata = make(map[string]interface{})
	}
	handoff := ""
	if signal != nil {
		handoff = strings.TrimSpace(signal.Handoff)
	}
	if handoff == "" {
		delete(task.Metadata, models.MetaKeyStepHandoffCarry)
		return
	}
	task.Metadata[models.MetaKeyStepHandoffCarry] = models.StepHandoffCarryToken{
		Handoff: handoff,
		StepID:  nextStepID,
		Stamp:   uuid.NewString(),
	}
}

// claimStepHandoffCarryText performs the advisory-read-then-claim for the
// step being entered, returning the claimed handoff text and whether a token
// was actually claimed. A repository lacking the capability, a missing or
// mismatched token, or a claim error all report claimed=false with no text,
// so a failed attempt never spends the step entry's one-claim budget.
func (s *Service) claimStepHandoffCarryText(ctx context.Context, taskID, stepID string) (string, bool) {
	if taskID == "" || stepID == "" || s.repo == nil {
		return "", false
	}
	taker, ok := s.repo.(taskMetadataCarryTaker)
	if !ok {
		return "", false
	}
	token, ok := s.advisoryStepHandoffCarryToken(ctx, taskID, stepID)
	if !ok {
		return "", false
	}
	claimedRaw, claimed, err := taker.TakeTaskMetadataKeyIfDestinationStep(
		ctx, taskID, models.MetaKeyStepHandoffCarry, stepID, token.Stamp,
	)
	if err != nil {
		s.logger.Debug("failed to claim step handoff carry token",
			zap.String("task_id", taskID), zap.String("step_id", stepID), zap.Error(err))
		return "", false
	}
	if !claimed {
		return "", false
	}
	var claimedToken models.StepHandoffCarryToken
	if err := json.Unmarshal(claimedRaw, &claimedToken); err != nil {
		return "", false
	}
	text := strings.TrimSpace(claimedToken.Handoff)
	if claimedToken.Review != nil {
		text = joinStepHandoffText(text, formatWorkflowReviewReference(claimedToken.Review))
	}
	return text, true
}

func formatWorkflowReviewReference(reference *models.WorkflowReviewReference) string {
	if reference == nil {
		return ""
	}
	encoded, _ := json.Marshal(reference)
	return "Workflow review reference (rediscover before acting): " + string(encoded)
}

// advisoryStepHandoffCarryToken performs the non-claiming read used to decide
// whether a claim attempt targeting stepID is worth making. This read is not
// synchronized with a concurrent claim, so the caller still must perform the
// compare-and-swap via TakeTaskMetadataKeyIfDestinationStep rather than acting
// on this result directly.
func (s *Service) advisoryStepHandoffCarryToken(ctx context.Context, taskID, stepID string) (models.StepHandoffCarryToken, bool) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil || task == nil || task.Metadata == nil {
		return models.StepHandoffCarryToken{}, false
	}
	rawValue, present := task.Metadata[models.MetaKeyStepHandoffCarry]
	if !present {
		return models.StepHandoffCarryToken{}, false
	}
	tokenBytes, err := json.Marshal(rawValue)
	if err != nil {
		return models.StepHandoffCarryToken{}, false
	}
	var token models.StepHandoffCarryToken
	if err := json.Unmarshal(tokenBytes, &token); err != nil {
		return models.StepHandoffCarryToken{}, false
	}
	if token.StepID != stepID || strings.TrimSpace(token.Stamp) == "" {
		return models.StepHandoffCarryToken{}, false
	}
	return token, true
}

// appendStepHandoffToPrompt appends the claimed handoff text under the fixed
// heading, last in the composed prompt. Called after reference expansion has
// already run over the rest of the prompt, so the handoff text is never
// itself expanded.
func appendStepHandoffToPrompt(prompt, handoffText string) string {
	if handoffText == "" {
		return prompt
	}
	section := stepHandoffPromptHeading + "\n\n" + handoffText
	if strings.TrimSpace(prompt) == "" {
		return section
	}
	return prompt + "\n\n" + section
}

// joinStepHandoffText combines raw handoff payloads for a queue entry. The
// queue adds one heading when it dispatches, so the payload stays free of
// formatting and remains safe to append after reference expansion.
func joinStepHandoffText(previous, current string) string {
	previous = strings.TrimSpace(previous)
	current = strings.TrimSpace(current)
	switch {
	case previous == "":
		return current
	case current == "":
		return previous
	default:
		return previous + "\n\n" + current
	}
}

// stepHandoffOnce memoizes one step entry's handoff claim so a replacement
// launch (after a failed or terminalized first attempt within the same step
// entry) reuses the same text instead of re-claiming: the underlying DB claim
// only ever succeeds once, so a second raw attempt would silently find
// nothing. Only a SUCCESSFUL claim is memoized — a failure (no repository
// capability, no matching token, or a claim error) is not, so a later
// replacement launch in the same entry retries it.
type stepHandoffOnce struct {
	mu      sync.Mutex
	claimed bool
	text    string
}

func newStepHandoffOnce() *stepHandoffOnce {
	return &stepHandoffOnce{}
}

type stepHandoffOnceContextKey struct{}

type scopedStepHandoffOnce struct {
	taskID string
	stepID string
	once   *stepHandoffOnce
}

// withStepHandoffOnce lets a caller that may launch the same step entry more
// than once share one handoff claim with StartSessionForWorkflowStep, so a
// launch refused after the claim does not consume the text its retry needs.
func withStepHandoffOnce(ctx context.Context, taskID, stepID string, once *stepHandoffOnce) context.Context {
	return context.WithValue(ctx, stepHandoffOnceContextKey{}, scopedStepHandoffOnce{taskID: taskID, stepID: stepID, once: once})
}

// claimStepHandoffTextForLaunch claims the step's handoff text through the
// caller's shared once when it was scoped to this task and step, and directly
// otherwise.
func (s *Service) claimStepHandoffTextForLaunch(ctx context.Context, taskID, stepID string) string {
	if scoped, ok := ctx.Value(stepHandoffOnceContextKey{}).(scopedStepHandoffOnce); ok &&
		scoped.once != nil && scoped.taskID == taskID && scoped.stepID == stepID {
		return s.resolveStepHandoffText(ctx, scoped.once, taskID, stepID, true)
	}
	text, _ := s.claimStepHandoffCarryText(ctx, taskID, stepID)
	return text
}

// resolveStepHandoffText returns the handoff text to append for this step
// entry, claiming it at most once. wouldSend reports whether the caller's own
// dispatch branch has already decided it will send the agent something over
// content that excludes the handoff text; when false, nothing is claimed, so
// a dispatch that never happens can never consume a handoff.
func (s *Service) resolveStepHandoffText(ctx context.Context, once *stepHandoffOnce, taskID, stepID string, wouldSend bool) string {
	if once == nil || !wouldSend {
		return ""
	}
	once.mu.Lock()
	defer once.mu.Unlock()
	if once.claimed {
		return once.text
	}
	text, claimed := s.claimStepHandoffCarryText(ctx, taskID, stepID)
	if claimed {
		once.claimed = true
		once.text = text
	}
	return text
}
