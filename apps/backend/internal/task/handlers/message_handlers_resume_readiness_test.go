package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// resumeRetryRepo extends sessionStateSequencer to also record every message
// the handler persists, so tests can assert whether a user-visible error
// message ("Request timed out...") was created.
type resumeRetryRepo struct {
	sessionStateSequencer
	createdMessages []*models.Message
	messages        map[string]*models.Message
}

func (r *resumeRetryRepo) CreateMessage(_ context.Context, message *models.Message) error {
	r.createdMessages = append(r.createdMessages, message)
	if r.messages != nil {
		r.messages[message.ID] = message
	}
	return nil
}

func (r *resumeRetryRepo) GetMessage(_ context.Context, messageID string) (*models.Message, error) {
	message := r.messages[messageID]
	if message == nil {
		return nil, sql.ErrNoRows
	}
	return message, nil
}

func (r *resumeRetryRepo) UpdateMessage(_ context.Context, message *models.Message) error {
	r.messages[message.ID] = message
	return nil
}

// resumeRetryOrchestrator is a minimal OrchestratorService fake that fails
// PromptTask's first call with a caller-supplied error and succeeds on every
// subsequent call, so tests can observe whether forwardMessageAsPrompt
// retries automatically after a recoverable failure. Setting retryPromptErr
// additionally fails the second (retry) call, so tests can assert that the
// retry's provider error remains authoritative.
type resumeRetryOrchestrator struct {
	promptErr        error
	retryPromptErr   error
	promptCalls      int
	resumeCalls      int
	resumeErr        error
	resumePromptErr  error
	recoveryOwned    bool
	recoveryIdentity orchestrator.SessionRecoveryIdentity
	callOrder        []string
	startErr         error
	queuePromptCalls int
	queuePromptErr   error
	queueMetadata    map[string]interface{}
}

// resumeAndPromptBarrierOrchestrator models the production compound retry at
// the exact boundary that used to be split across ResumeTaskSession,
// waitForSessionReady, and PromptTask. The test cancels after readiness but
// before provider admission; a correct implementation must reject the old
// content instead of opening a fresh prompt path.
type resumeAndPromptBarrierOrchestrator struct {
	*resumeRetryOrchestrator
	resumeReturned chan struct{}
	allowDispatch  chan struct{}
	cancelled      atomic.Bool
	accepted       atomic.Bool
}

func (o *resumeAndPromptBarrierOrchestrator) ResumeTaskSessionAndPrompt(
	context.Context,
	string,
	string,
	string,
	string,
	bool,
	[]v1.MessageAttachment,
) (*orchestrator.PromptResult, error) {
	close(o.resumeReturned)
	<-o.allowDispatch
	if o.cancelled.Load() {
		return nil, fmt.Errorf("retry dispatch lost ownership: %w", orchestrator.ErrResumeAttemptCancelled)
	}
	o.accepted.Store(true)
	return &orchestrator.PromptResult{}, nil
}

func (o *resumeRetryOrchestrator) PromptTask(
	context.Context, string, string, string, string, bool, []v1.MessageAttachment, bool,
) (*orchestrator.PromptResult, error) {
	o.promptCalls++
	o.callOrder = append(o.callOrder, fmt.Sprintf("prompt:%d", o.promptCalls))
	if o.promptCalls == 1 && o.promptErr != nil {
		return nil, o.promptErr
	}
	if o.promptCalls == 2 && o.retryPromptErr != nil {
		return nil, o.retryPromptErr
	}
	return &orchestrator.PromptResult{}, nil
}

func (o *resumeRetryOrchestrator) ResumeTaskSession(context.Context, string, string) error {
	o.resumeCalls++
	o.callOrder = append(o.callOrder, "resume")
	if o.recoveryOwned {
		return &orchestrator.SessionRecoveryFailure{Err: o.resumeErr, Identity: o.recoveryIdentity}
	}
	return o.resumeErr
}

func (o *resumeRetryOrchestrator) ResumeTaskSessionAndPrompt(
	ctx context.Context,
	taskID, sessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
) (*orchestrator.PromptResult, error) {
	if err := o.ResumeTaskSession(ctx, taskID, sessionID); err != nil {
		return nil, err
	}
	if o.resumePromptErr != nil {
		return nil, o.resumePromptErr
	}
	return o.PromptTask(ctx, taskID, sessionID, prompt, model, planMode, attachments, false)
}

func (o *resumeRetryOrchestrator) HasActiveSessionRecoveryForFailure(_ context.Context, _, _ string, failure error) bool {
	identity, ok := orchestrator.RecoveryFailureIdentity(failure)
	return o.recoveryOwned && ok && identity == o.recoveryIdentity
}

func (o *resumeRetryOrchestrator) StartCreatedSession(
	context.Context, string, string, string, string, bool, bool, bool, []v1.MessageAttachment, []v1.EntityReference,
) error {
	return o.startErr
}

func (o *resumeRetryOrchestrator) ProcessOnTurnStart(context.Context, string, string) (orchestrator.ProcessOnTurnStartResult, error) {
	return orchestrator.ProcessOnTurnStartResult{}, nil
}

func (o *resumeRetryOrchestrator) QueueUserPrompt(_ context.Context, _, _, _, _ string, _ bool, _ []v1.MessageAttachment, metadata map[string]interface{}, _ bool) error {
	o.queuePromptCalls++
	o.queueMetadata = metadata
	return o.queuePromptErr
}

func (o *resumeRetryOrchestrator) StepRequiresCompletionSignal(context.Context, string) bool {
	return false
}

func (o *resumeRetryOrchestrator) ForegroundActivity(string) v1.ForegroundActivity {
	return ""
}

// These tests cover the resume/retry path for a session that is *not*
// generating, so steering never applies. False is the interface's conservative
// default and keeps the prompt-with-resume path under test.
func (*resumeRetryOrchestrator) SteerEligible(string, models.TaskSessionState) bool {
	return false
}

func (*resumeRetryOrchestrator) SteerTask(
	context.Context, string, string, string, string, bool, []v1.MessageAttachment,
) (*orchestrator.PromptResult, error) {
	return &orchestrator.PromptResult{}, nil
}

// newTestMessageHandlersWithOrchestrator mirrors newTestMessageHandlers but
// wires a real OrchestratorService fake, which forwardMessageAsPrompt/
// handlePromptWithResume require (they early-return when h.orchestrator is
// nil, which is how the shared helper is normally used).
func newTestMessageHandlersWithOrchestrator(t *testing.T, repo *resumeRetryRepo, orch OrchestratorService) *MessageHandlers {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{
		Level:  "error",
		Format: "json",
	})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo,
	}, nil, log, service.RepositoryDiscoveryConfig{})
	return NewMessageHandlers(svc, orch, log)
}

// TestForwardMessageAsPrompt_RetriesOnceWhenAgentNotReadyAfterResume covers
// the case where ensureSessionRunning's post-resume readiness wait times out
// (orchestrator.ErrAgentNotReadyForPrompt, the exact error class behind the
// "agent not ready after resume: ... context deadline exceeded" log line).
// That failure is pre-dispatch: promptTask returns it before ever calling
// executor.PromptWithDispatchCallback, so no prompt has reached the agent
// yet and a retry cannot double-send.
//
// The backend already self-heals this condition (ensureSessionRunning reaps
// the stuck execution and a fresh resume typically succeeds in a few
// seconds), but forwardMessageAsPrompt only retried automatically for
// executor.ErrExecutionNotFound — this timeout class fell straight through
// to createPromptErrorMessage, surfacing "Request timed out. The agent may
// be processing a complex task. Please try again." to the user even though
// one more attempt would have silently succeeded.
func TestForwardMessageAsPrompt_RetriesOnceWhenAgentNotReadyAfterResume(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{promptErr: promptErr}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)
	h.waitForSessionReadyFn = func(context.Context, string) error { return nil }

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 2, orch.promptCalls, "PromptTask must be retried once after the readiness timeout")
	assert.Equal(t, 1, orch.resumeCalls, "the retry must go through ResumeTaskSession, reusing the existing reap/relaunch recovery")
	assert.Empty(t, repo.createdMessages, "a successful automatic retry must not surface a 'Request timed out' error message to the user")
}

// TestForwardMessageAsPrompt_QueuesInsteadOfSurfacingWhenResumeRetryAlsoFails
// covers a session-runtime-unavailable failure (orchestrator.
// ErrSessionRuntimeUnavailable, the class ensureSessionRunning returns when a
// workflow step move promoted a new primary session whose runtime has not
// finished launching) where the resume attempt itself also fails. Nothing
// ever reached the agent, so the message is queued for delivery once the
// runtime comes up rather than reported as failed — see
// queuePromptIfRuntimeUnavailable.
func TestForwardMessageAsPrompt_QueuesInsteadOfSurfacingWhenResumeRetryAlsoFails(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("%w: failed to ensure session is running: %w", orchestrator.ErrSessionRuntimeUnavailable, resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr: promptErr,
		resumeErr: fmt.Errorf("%w: resume: no executor record", orchestrator.ErrSessionRuntimeUnavailable),
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls, "PromptTask must not be retried when the resume itself fails")
	assert.Equal(t, 1, orch.resumeCalls)
	assert.Equal(t, 1, orch.queuePromptCalls, "a pre-dispatch runtime-unavailable failure must be queued, not dropped")
	assert.Empty(t, repo.createdMessages, "a queued message must not also surface as an error")
}

// TestForwardMessageAsPrompt_QueuesConcreteRuntimeFailureOwnedByRecovery
// covers the case where the compound retry returns a recovery-correlated
// failure that also carries ErrSessionRuntimeUnavailable. The recovery card
// owns the visible failure, but the prompt still belongs in the queue for the
// replacement runtime. Suppression must not erase the queue classification.
func TestForwardMessageAsPrompt_QueuesConcreteRuntimeFailureOwnedByRecovery(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", readinessErr)
	resumeErr := fmt.Errorf("%w: resume: no executor record", orchestrator.ErrSessionRuntimeUnavailable)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr:     promptErr,
		resumeErr:     resumeErr,
		recoveryOwned: true,
		recoveryIdentity: orchestrator.SessionRecoveryIdentity{
			AttemptID:   "attempt-1",
			ExecutionID: "execution-1",
		},
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls)
	assert.Equal(t, 1, orch.resumeCalls)
	assert.Equal(t, 1, orch.queuePromptCalls,
		"the concrete runtime-unavailable failure must still queue the prompt")
	assert.Empty(t, repo.createdMessages,
		"the matching recovery owner must suppress the duplicate error message")
}

// TestForwardMessageAsPrompt_SurfacesErrorWhenResumeRetryFailsForNonRuntimeError
// is the sibling of the queue-instead-of-drop case above: a genuinely
// unrecoverable failure that is NOT classed as ErrSessionRuntimeUnavailable
// (a plain readiness timeout, not the pre-dispatch launch-window failure)
// must still reach the user via createPromptErrorMessage when the resume
// attempt also fails.
func TestForwardMessageAsPrompt_SurfacesErrorWhenResumeRetryFailsForNonRuntimeError(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	promptErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr: promptErr,
		resumeErr: fmt.Errorf("resume: no executor record"),
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls, "PromptTask must not be retried when the resume itself fails")
	assert.Equal(t, 1, orch.resumeCalls)
	assert.Equal(t, 0, orch.queuePromptCalls, "a non-runtime-unavailable failure must not be queued")
	require.Len(t, repo.createdMessages, 1, "a genuinely unrecoverable failure must still surface an error message")
	assert.Contains(t, repo.createdMessages[0].Content, "Failed to send message to agent")
}

func TestForwardMessageAsPrompt_SuppressesGenericErrorWhenRecoveryCardOwnsResumeFailure(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("resume: %w", context.DeadlineExceeded)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", readinessErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr:     promptErr,
		resumeErr:     resumeErr,
		recoveryOwned: true,
		recoveryIdentity: orchestrator.SessionRecoveryIdentity{
			AttemptID:   "attempt-1",
			ExecutionID: "execution-1",
		},
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls)
	assert.Equal(t, 1, orch.resumeCalls)
	assert.Empty(t, repo.createdMessages, "the existing recovery card must own the resume failure")
}

func TestForwardMessageAsPrompt_KeepsFallbackDelivery(t *testing.T) {
	message := &models.Message{
		ID: "saved-prompt", TaskSessionID: "session-1", TaskID: "task-1",
		AuthorType: models.MessageAuthorUser, Content: "the saved instruction", Metadata: map[string]interface{}{"plan_mode": true},
	}
	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput}},
		messages:              map[string]*models.Message{message.ID: message},
	}
	orch := &resumeRetryOrchestrator{promptErr: orchestrator.ErrSessionRecoveryRequired}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", message.Content,
		"", false, nil, nil, false, "",
		canvasGuidanceProjection{deliverySubmissionID: message.ID},
	)

	stored, err := repo.GetMessage(context.Background(), message.ID)
	require.NoError(t, err)
	assert.Equal(t, message.Content, stored.Content)
	assert.Equal(t, models.MessageDeliveryStatusBlocked, stored.Metadata[models.MessageMetaKeyDeliveryStatus])
	assert.Equal(t, true, stored.Metadata["plan_mode"])
	assert.Empty(t, repo.createdMessages, "the recovery card owns the failure; do not add a generic agent error")
}

func TestForwardMessageAsPrompt_SuppressesCancelledResumeAttemptError(t *testing.T) {
	promptErr := fmt.Errorf("resume startup: %w", orchestrator.ErrResumeAttemptCancelled)
	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{promptErr: promptErr}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Empty(t, repo.createdMessages, "cancelled recovery must not create a generic prompt error")
}

func TestForwardMessageAsPrompt_CancelAtResumeRetryDispatchBarrierDoesNotSendOldPrompt(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	base := &resumeRetryOrchestrator{promptErr: fmt.Errorf("initial prompt: %w", readinessErr)}
	orch := &resumeAndPromptBarrierOrchestrator{
		resumeRetryOrchestrator: base,
		resumeReturned:          make(chan struct{}),
		allowDispatch:           make(chan struct{}),
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	done := make(chan struct{})
	go func() {
		h.forwardMessageAsPrompt(
			context.Background(), "task-1", "session-1", "profile-1", "old prompt",
			"", false, nil, nil, false, "",
		)
		close(done)
	}()

	select {
	case <-orch.resumeReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("resume retry did not reach the dispatch barrier")
	}
	orch.cancelled.Store(true)
	close(orch.allowDispatch)

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("forwardMessageAsPrompt did not settle after cancellation")
	}
	assert.Equal(t, 1, base.promptCalls, "the cancelled retry must not invoke a second PromptTask")
	assert.False(t, orch.accepted.Load(), "provider admission must reject the cancelled retry")
	assert.Empty(t, repo.createdMessages, "cancelled retry must not create a prompt error message")
}

// TestForwardMessageAsPrompt_RetryGoesThroughResumeBeforeReprompting locks
// down call order: the retry must resume the session (reusing the existing
// reap/relaunch recovery in ResumeTaskSession) strictly between the failing
// first PromptTask call and the successful second one. Retrying PromptTask
// directly, without going through ResumeTaskSession first, would just
// reproduce the same "not ready" failure.
func TestForwardMessageAsPrompt_RetryGoesThroughResumeBeforeReprompting(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{promptErr: promptErr}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)
	h.waitForSessionReadyFn = func(context.Context, string) error { return nil }

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, []string{"prompt:1", "resume", "prompt:2"}, orch.callOrder)
}

// TestForwardMessageAsPrompt_DoesNotRetryGenericTimeout is the negative
// counterpart: a plain timeout error that does NOT wrap
// orchestrator.ErrAgentNotReadyForPrompt or executor.ErrExecutionNotFound
// (e.g. a provider/transport timeout that struck after the prompt may
// already have reached the agent) must not trigger the automatic retry.
// The fix is intentionally scoped to the two typed, provably pre-dispatch
// sentinels handlePromptWithResume already checks — broadening it to
// isTimeoutError's substring-based check would risk double-sending a
// prompt the agent already accepted.
func TestForwardMessageAsPrompt_DoesNotRetryGenericTimeout(t *testing.T) {
	promptErr := fmt.Errorf("prompt dispatch: %w", context.DeadlineExceeded)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{promptErr: promptErr}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls, "a generic timeout unrelated to the typed sentinels must not be retried")
	assert.Equal(t, 0, orch.resumeCalls)
	require.Len(t, repo.createdMessages, 1)
	assert.Contains(t, repo.createdMessages[0].Content, "Request timed out")
}

// TestForwardMessageAsPrompt_SurfacesReadinessWaitError ensures that when the
// post-resume readiness wait itself fails, the concrete wait error reaches the
// user instead of being masked by the original pre-dispatch failure.
func TestForwardMessageAsPrompt_SurfacesReadinessWaitError(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{promptErr: promptErr}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)
	waitErr := errors.New("session failed after resume: session failed during resume")
	orch.resumePromptErr = waitErr

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 1, orch.promptCalls, "PromptTask must not be retried when the post-resume readiness wait itself fails")
	assert.Equal(t, 1, orch.resumeCalls)
	require.Len(t, repo.createdMessages, 1, "a failed readiness wait must still surface an error message")
	assert.Contains(t, repo.createdMessages[0].Content, "Failed to send message to agent",
		"the surfaced error must be the concrete readiness wait error")
}

// TestForwardMessageAsPrompt_SurfacesRetryErrorWhenRetryPromptFails ensures
// that once the retry's second PromptTask call actually runs, its error is
// authoritative and reaches createPromptErrorMessage — not the original
// pre-dispatch timeout. The retry is a real dispatch attempt, so its error
// may be post-dispatch (e.g. wrap lifecycle.ErrAgentReported, see the next
// test) and must flow through the same isAgentReportedError classification
// as any other prompt failure; silently substituting origErr would mask
// that classification and risk a misleading duplicate message.
func TestForwardMessageAsPrompt_SurfacesRetryErrorWhenRetryPromptFails(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr:      promptErr,
		retryPromptErr: errors.New("dispatch: connection refused"),
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)
	h.waitForSessionReadyFn = func(context.Context, string) error { return nil }

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 2, orch.promptCalls, "the retry must still be attempted even though it goes on to fail")
	assert.Equal(t, 1, orch.resumeCalls)
	require.Len(t, repo.createdMessages, 1, "a failed retry must still surface an error message")
	assert.Contains(t, repo.createdMessages[0].Content, "Failed to send message to agent",
		"a generic retry-dispatch failure must surface its own error, not the unrelated original readiness timeout")
}

// TestForwardMessageAsPrompt_SuppressesMessageWhenRetryIsAgentReported covers
// carlosflorencio's review comment on PR #2250: when the retry's PromptTask
// call fails with an error wrapping lifecycle.ErrAgentReported, the agent's
// own failure path (handleAgentFailed) has already surfaced the error to the
// user via agent-status. forwardMessageAsPrompt's isAgentReportedError check
// must see that sentinel and skip createPromptErrorMessage — which only
// works if handlePromptWithResume returns the retry's real error instead of
// substituting the original (non-agent-reported) readiness timeout.
func TestForwardMessageAsPrompt_SuppressesMessageWhenRetryIsAgentReported(t *testing.T) {
	readinessErr := fmt.Errorf("%w: %w", orchestrator.ErrAgentNotReadyForPrompt, context.DeadlineExceeded)
	resumeErr := fmt.Errorf("agent not ready after resume: %w", readinessErr)
	promptErr := fmt.Errorf("failed to ensure session is running: %w", resumeErr)

	repo := &resumeRetryRepo{
		sessionStateSequencer: sessionStateSequencer{
			states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
		},
	}
	orch := &resumeRetryOrchestrator{
		promptErr:      promptErr,
		retryPromptErr: fmt.Errorf("retry failed: %w", lifecycle.ErrAgentReported),
	}
	h := newTestMessageHandlersWithOrchestrator(t, repo, orch)
	h.waitForSessionReadyFn = func(context.Context, string) error { return nil }

	h.forwardMessageAsPrompt(
		context.Background(), "task-1", "session-1", "profile-1", "continue",
		"", false, nil, nil, false, "",
	)

	assert.Equal(t, 2, orch.promptCalls)
	assert.Equal(t, 1, orch.resumeCalls)
	assert.Empty(t, repo.createdMessages,
		"the retry's agent-reported error must be recognized and suppressed, not masked into a duplicate 'Request timed out' message")
}

func TestForwardMessageAsPrompt_StoppedPromptReportsNoFailure(t *testing.T) {
	for name, startCreated := range map[string]bool{"prompt": false, "created session": true} {
		t.Run(name, func(t *testing.T) {
			stopped := fmt.Errorf("prompt: %w", lifecycle.ErrPromptCancelledBeforeDispatch)
			repo := &resumeRetryRepo{
				sessionStateSequencer: sessionStateSequencer{
					states: []models.TaskSessionState{models.TaskSessionStateWaitingForInput},
				},
			}
			orch := &resumeRetryOrchestrator{promptErr: stopped, startErr: stopped}
			h := newTestMessageHandlersWithOrchestrator(t, repo, orch)

			h.forwardMessageAsPrompt(
				context.Background(), "task-1", "session-1", "profile-1", "continue",
				"", false, nil, nil, startCreated, "",
			)

			assert.Empty(t, repo.createdMessages)
		})
	}
}
