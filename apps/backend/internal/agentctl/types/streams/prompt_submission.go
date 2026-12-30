package streams

import (
	"context"
	"errors"
)

type promptSubmissionKey struct{}

func WithPromptSubmissionID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, promptSubmissionKey{}, id)
}

func PromptSubmissionID(ctx context.Context) string {
	id, _ := ctx.Value(promptSubmissionKey{}).(string)
	return id
}

type promptStartedKey struct{}

// WithPromptStarted attaches a callback that an adapter runs once the agent has
// received the prompt, so that a later cancel can reach it. An adapter whose
// prompt call returns at that point does not need to run the callback.
func WithPromptStarted(ctx context.Context, started func()) context.Context {
	return context.WithValue(ctx, promptStartedKey{}, started)
}

// PromptStarted returns the callback from WithPromptStarted, or nil.
func PromptStarted(ctx context.Context) func() {
	started, _ := ctx.Value(promptStartedKey{}).(func())
	return started
}

// ReportedPromptFailure is an accepted turn failure already emitted on the
// adapter's ordered event stream.
type ReportedPromptFailure struct{ Message string }

func (e *ReportedPromptFailure) Error() string                  { return e.Message }
func (*ReportedPromptFailure) DeterministicPromptFailure() bool { return true }

// PromptRefusalDeliveryRecovering is the error-detail kind agentctl sets when
// it refuses a prompt before recording it because the delivery journal is
// reopening or draining unacknowledged output. The same prompt may be offered
// again once recovery completes.
const PromptRefusalDeliveryRecovering = "durable_delivery_recovering"

// PromptRefusalAdmissionDeferred is the error-detail kind agentctl returns
// when a live interaction scope owns prompt admission. The prompt was not sent
// to the provider and the caller must keep it queued until the scope settles.
const PromptRefusalAdmissionDeferred = "prompt_admission_deferred"

// ErrPromptAdmissionDeferred marks a prompt that was not sent because another
// interaction still owns admission. Unlike a provider rejection, this outcome
// must not settle or fail the queued prompt.
var ErrPromptAdmissionDeferred = errors.New("prompt admission deferred")
