package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	runtimekind "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/automation"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	taskdto "github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/recoveryoperation"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	recoveryActionRepairWorkspaceInventory = "repair_workspace_inventory"
	recoveryActionResume                   = "resume"
	recoveryActionResumeNewBranch          = models.RecoveryActionResumeNewBranch
	recoveryActionFreshStart               = executor.RecoveryActionFreshStart
	recoveryActionRuntimeRetry             = "runtime_retry"
	recoveryActionContinueHistory          = "continue_from_history"
	historyContinuationOutcome             = "context_continued"
)

// sessionTerminalErrText mirrors lifecycle.ErrSessionTerminal's message. It is
// duplicated as a string rather than imported so this higher-level orchestrator
// file does not take a direct dependency on internal/agent/runtime/lifecycle
// (ARCH-RUNTIME-IMPORT): the launch failures reach here only as wrapped-error
// strings or a stringified persisted session error, so a string match is both
// sufficient and required (see IsBenignLaunchTeardownErr).
const sessionTerminalErrText = "session is terminal"

const sessionRecoveryActionContinueFromHistory = "continue_from_history"

// SessionIntent represents the type of session operation requested.
type SessionIntent string

const (
	IntentPrepare          SessionIntent = "prepare"           // Create session, optionally launch workspace, NO agent
	IntentStart            SessionIntent = "start"             // Create session + launch agent (new session)
	IntentStartCreated     SessionIntent = "start_created"     // Start agent on existing CREATED session
	IntentResume           SessionIntent = "resume"            // Restart stopped session with resume token
	IntentWorkflowStep     SessionIntent = "workflow_step"     // Start session with workflow step prompt config
	IntentRestoreWorkspace SessionIntent = "restore_workspace" // Restore workspace access for terminal-state session
)

type LaunchActivationSource string

const (
	LaunchActivationSourceUserAction   LaunchActivationSource = "user_action"
	LaunchActivationSourceSessionOpen  LaunchActivationSource = "session_open"
	LaunchActivationSourceSessionFocus LaunchActivationSource = "session_focus"
	// LaunchActivationDispositionQueued reports that launch admission was deferred.
	LaunchActivationDispositionQueued = "queued"

	activationDispositionSuppressed = "suppressed"
	activationDispositionQueued     = LaunchActivationDispositionQueued
)

type sessionOpenRecoveryContextKey struct{}

// sessionOpenRecoveryBlockedError carries a guarded ownership decision back to
// LaunchSession. Passive inspection treats that decision as a successful
// waiting response so the browser does not enter workspace recovery.
type sessionOpenRecoveryBlockedError struct {
	reason string
}

func (e *sessionOpenRecoveryBlockedError) Error() string {
	return "session_open recovery blocked: " + e.reason
}

func withSessionOpenRecoveryContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, sessionOpenRecoveryContextKey{}, true)
}

func isSessionOpenRecoveryContext(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	active, _ := ctx.Value(sessionOpenRecoveryContextKey{}).(bool)
	return active
}

// sessionContinuityStore is optional so lightweight test repositories and
// older remote repository adapters can keep the existing launch contract. The
// production SQL repository implements the complete persistence boundary.
type sessionContinuityStore interface {
	CreateHarnessSessionGeneration(context.Context, *models.HarnessSessionGeneration) error
	GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error)
	CommitHarnessSessionGeneration(context.Context, *models.HarnessSessionGeneration, int64) (bool, error)
	CreateRestoreAttempt(context.Context, *models.RestoreAttempt) error
	CompleteRestoreAttempt(context.Context, string, string, time.Time) error
	CreateContinuationSnapshot(context.Context, *models.ContinuationSnapshot) error
	CompleteContinuationSnapshot(context.Context, string, string, time.Time) error
}

type sessionRecoveryBlockStore interface {
	UpsertSessionRecoveryBlock(context.Context, *models.SessionRecoveryBlock) error
	GetOpenSessionRecoveryBlock(context.Context, string, string, int64) (*models.SessionRecoveryBlock, error)
	ResolveSessionRecoveryBlock(context.Context, string, string, time.Time) (bool, error)
}

type sessionRecoveryBlockLookup interface {
	GetSessionRecoveryBlock(context.Context, string) (*models.SessionRecoveryBlock, error)
}

type recoveryRequiredSignal interface {
	RecoveryReason() string
}

// ErrSessionRecoveryRequired prevents ordinary and autonomous launch callers
// from dispatching work while the native harness outcome is unsettled.
var ErrSessionRecoveryRequired = errors.New("session recovery required")

type sessionRecoveryRequiredError struct {
	Block                 *models.SessionRecoveryBlock
	DeliveryRefusalReason string
	internalCause         error
}

func (e *sessionRecoveryRequiredError) Error() string {
	if e == nil || e.Block == nil {
		return ErrSessionRecoveryRequired.Error()
	}
	return fmt.Sprintf("%s: %s", ErrSessionRecoveryRequired, e.Block.Reason)
}

func (e *sessionRecoveryRequiredError) Unwrap() error { return ErrSessionRecoveryRequired }

// RecoveryReason exposes the persisted classification to autonomous callers
// that must park their own work instead of entering a generic retry loop.
func (e *sessionRecoveryRequiredError) RecoveryReason() string {
	if e == nil || e.Block == nil || e.Block.Reason == "" {
		return "unknown_failure"
	}
	return e.Block.Reason
}

// RecoveryGeneration identifies the generation the operator is settling. It
// is optional browser context and is omitted when no persisted block carries
// one.
func (e *sessionRecoveryRequiredError) RecoveryGeneration() int64 {
	if e == nil || e.Block == nil {
		return 0
	}
	return e.Block.ExpectedGeneration
}

func (e *sessionRecoveryRequiredError) RecoveryBlockID() string {
	if e == nil || e.Block == nil {
		return ""
	}
	return e.Block.ID
}

func (e *sessionRecoveryRequiredError) RecoveryIncarnationID() string {
	if e == nil || e.Block == nil {
		return ""
	}
	return e.Block.IncarnationID
}

// DispatchDeferred leaves an automation run admitted but open until the
// operator resolves the persisted recovery block. The method satisfies the
// automation package's generic deferred-dispatch contract without coupling
// that package to orchestrator error types.
func (e *sessionRecoveryRequiredError) DispatchDeferred() string {
	return e.RecoveryReason()
}

type continuationCheckpoint struct {
	store               historyContinuationStore
	taskID              string
	attemptID           string
	snapshotID          string
	submissionID        string
	sessionID           string
	incarnationID       string
	expectedGen         int64
	workspace           string
	nativeID            string
	predecessorNativeID string
	// The candidate execution is deliberately tracked separately from the
	// committed harness generation. A candidate must be torn down, and the
	// pre-recovery session state restored, if the generation CAS loses after
	// candidate initialization.
	candidateExecutionID string
	previousState        models.TaskSessionState
	previousErrorMessage string
}

// LaunchSessionRequest is the unified request for session.launch.
type LaunchSessionRequest struct {
	AdHoc             bool   `json:"ad_hoc,omitempty"`
	StartupOpenIntent string `json:"startup_open_intent,omitempty"`
	// reusePreparedPrimary is reserved for the recorded dependency launch consumer.
	reusePreparedPrimary   bool
	transientLaunchFailure *transientLaunchFailureIdentity
	TaskID                 string                        `json:"task_id"`
	Intent                 SessionIntent                 `json:"intent,omitempty"`
	SessionID              string                        `json:"session_id,omitempty"`
	SessionSettingsPolicy  executor.ResumeSettingsPolicy `json:"-"`
	// journalReplacement is set only by an explicit recovery of a damaged
	// delivery journal.
	journalReplacement journalReplacement
	AgentProfileID     string `json:"agent_profile_id,omitempty"`
	// Explicit MCP spawn intent also sets ProfileExplicit, even for an empty
	// profile. Workflow session-target routing is bypassed; normal empty-profile
	// defaults still apply.
	//
	// ProfileExplicit marks a non-empty profile selected through an explicit
	// selector-backed choice. It bypasses workflow-step profile resolution for
	// IntentStart only; IntentStartCreated keeps its existing profile resolution
	// behavior.
	ProfileExplicit   bool   `json:"profile_explicit,omitempty"`
	ExecutorID        string `json:"executor_id,omitempty"`
	ExecutorProfileID string `json:"executor_profile_id,omitempty"`
	Prompt            string `json:"prompt,omitempty"`
	PlanMode          bool   `json:"plan_mode,omitempty"`
	WorkflowStepID    string `json:"workflow_step_id,omitempty"`
	Priority          string `json:"priority,omitempty"`
	LaunchWorkspace   bool   `json:"launch_workspace,omitempty"`
	SkipMessageRecord bool   `json:"skip_message_record,omitempty"`
	AutoStart         bool   `json:"auto_start,omitempty"`
	// Origin is server-owned launch provenance. It is excluded from the wire
	// request so clients cannot request an automatic capacity policy.
	Origin string `json:"-"`
	// AgentRequested distinguishes an explicit MCP task-start request from a
	// workflow-triggered auto-start. Capacity admission remains automatic; the
	// flag only controls workflow auto-start eligibility during replay.
	AgentRequested bool     `json:"-"`
	MCPServerIDs   []string `json:"mcp_server_ids,omitempty"`
	// NoAgentLaunch marks a prepare request that must NEVER be upgraded into an
	// agent launch, even for passthrough profiles (whose prepare would normally
	// be eagerly upgraded so the PTY exists). It backs the session.ensure
	// auto_start=false override used by the prevent-auto-start-on-open
	// preference: the session is created workspace-only (CREATED) and the
	// Start agent button launches it later. It is an internal server-side flag
	// set from EnsureSessionOptions, kept off the wire protocol (`json:"-"`).
	NoAgentLaunch bool `json:"-"`
	// NoInitialPrompt starts an explicitly replaced utility session without
	// composing configuration instructions into an otherwise empty first turn.
	NoInitialPrompt bool `json:"-"`
	// QuickChatInitialStart identifies the deferred startup launched after a
	// newly accepted Quick Chat response. Launch errors preserve the retained
	// session's existing recovery state.
	QuickChatInitialStart        bool   `json:"-"`
	QuickChatStartAttemptID      string `json:"-"`
	QuickChatStartAgentAttemptID string `json:"-"`
	// DeferredStart marks a prepare whose caller will follow up with an explicit
	// IntentStartCreated that carries the prompt (the two-phase create flow:
	// cheap sync prepare + async start). It suppresses the passthrough
	// launchPrepare→launchStart upgrade so the eager launch doesn't spawn a
	// promptless PTY and pre-empt the prompt-bearing start. It is an internal
	// server-side coordination flag set by the deferred-start handlers, so it is
	// kept off the wire protocol (`json:"-"`) — a client must not be able to
	// suppress the upgrade and strand a passthrough session without a PTY.
	DeferredStart bool `json:"-"`
	// InitialCreatePrompt marks the one eligible, prompt-bearing explicit-step
	// create flow. It is server-side provenance, so clients cannot turn the
	// generic launch path into a workflow turn-start admission.
	InitialCreatePrompt bool `json:"-"`
	// PromptIsTaskDescription marks Prompt as an internal task-description
	// transport rather than an explicit launch instruction. Task-creation
	// producers set it so workflow step templates keep their existing
	// replacement behavior. It is server-side provenance, kept off the wire
	// protocol so a client cannot opt an explicit brief out of preservation.
	PromptIsTaskDescription bool `json:"-"`
	// InitialPromptPreview is supplied only by task creation after attachment claim.
	InitialPromptPreview *models.InitialPromptPreview `json:"-"`
	// InitialPromptSubmission is persisted during task-session preparation and
	// is only set by the server for the explicit fresh-start replay path.
	InitialPromptSubmission *models.InitialPromptSubmission `json:"-"`
	// InitialPromptOverride replaces the description fallback for an eligible
	// text-only fresh-start recovery. It is composed by the server before
	// provider identity is cleared and is never accepted from a client.
	InitialPromptOverride *string `json:"-"`
	// InitialPromptRecovery carries the current workflow composition for an
	// owned receipt replay. The raw receipt remains the transcript source.
	initialPromptRecovery *initialRecoveryPrompt
	Attachments           []v1.MessageAttachment `json:"attachments,omitempty"`
	// SpawnOrigin identifies the agent session that requested this launch via
	// spawn_session_kandev, so the new session's first turn can carry spawner
	// attribution and reply instructions. Like DeferredStart it is kept off the
	// wire protocol (`json:"-"`): the launch site turns it into a *trusted*
	// <kandev-system> block that survives first-turn canonicalization, so a WS
	// client must not be able to forge one and fabricate server authority.
	SpawnOrigin *SpawnOrigin `json:"-"`
	// PreserveWorkflowSourceBinding marks a spawn_session_kandev launch: the
	// helper session must not become the recorded recipient of the workflow
	// step it was spawned from. It is server-only intent, independent of the
	// optional SpawnOrigin attribution, and is kept off the wire protocol so a
	// client cannot suppress source-binding writes.
	PreserveWorkflowSourceBinding bool `json:"-"`
	// AllowBranchReplacement is set only by RecoverSession for the explicit
	// resume_new_branch action. Clients cannot grant this permission directly.
	AllowBranchReplacement           bool   `json:"-"`
	RepairWorkspaceInventory         bool   `json:"-"`
	WorkspaceInventoryIdempotencyKey string `json:"-"`
	// ForceContextContinuation is set only by RecoverSession for the explicit
	// continue_from_history action. Clients cannot bypass native resume through
	// the general session.launch request.
	ForceContextContinuation bool   `json:"-"`
	ContinuationPrompt       string `json:"-"`
	// RecoveryAction authorizes one explicit settlement of an existing
	// recovery block. It is populated only by RecoverSession and is consumed
	// after a successful launch, so a failed recovery remains blocked.
	RecoveryAction string `json:"-"`
	// DeferRecoveryResolution keeps the existing recovery block and parked
	// work in place until explicit continuation admission or native-resume
	// journal acknowledgement succeeds. It is set only by RecoverSession.
	DeferRecoveryResolution bool `json:"-"`
	// AllowCompletedSessionResume is set only by explicit recovery or a pinned
	// follow-up dispatcher. It is intentionally not part of the wire request:
	// ordinary launch, ensure, and startup recovery paths must keep completed
	// sessions terminal.
	AllowCompletedSessionResume bool `json:"-"`
	// RequireIdleSuspensionProvenance is granted only by the explicit focus
	// activation source and is never accepted as a client field.
	RequireIdleSuspensionProvenance bool `json:"-"`
	// ActivationSource distinguishes passive task opening from an explicit
	// launch action. An omitted value preserves the existing behavior.
	ActivationSource LaunchActivationSource `json:"activation_source,omitempty"`
	// ReturnOnAccept makes IntentStart respond once the session is accepted,
	// before environment preparation and agent startup. Later failures are
	// recorded on the session.
	ReturnOnAccept bool `json:"return_on_accept,omitempty"`
	// onStartAccepted is called once, immediately before runtime launch.
	onStartAccepted func(sessionID, agentProfileID string) error
}

// SpawnOrigin describes the agent session that spawned a new sibling session.
// The identifiers are resolved server-side by the MCP layer from the calling
// agent's own session, never read from the tool arguments.
type SpawnOrigin struct {
	TaskID      string
	SessionID   string
	SessionName string
}

// LaunchSessionResponse is the unified response for session.launch.
type LaunchSessionResponse struct {
	Success                           bool                                      `json:"success"`
	InProgress                        bool                                      `json:"in_progress,omitempty"`
	TaskID                            string                                    `json:"task_id"`
	SessionID                         string                                    `json:"session_id,omitempty"`
	AgentExecutionID                  string                                    `json:"agent_execution_id,omitempty"`
	AgentProfileID                    string                                    `json:"agent_profile_id,omitempty"`
	State                             string                                    `json:"state"`
	WorktreePath                      *string                                   `json:"worktree_path,omitempty"`
	WorktreeBranch                    *string                                   `json:"worktree_branch,omitempty"`
	WorkspaceInventoryRecoveryReceipt *models.WorkspaceInventoryRecoveryReceipt `json:"workspace_inventory_recovery_receipt,omitempty"`
	WorkspaceRecovery                 *taskdto.WorkspaceRecoveryDTO             `json:"workspace_recovery,omitempty"`
	ActivationDisposition             string                                    `json:"activation_disposition,omitempty"`
	ActivationReason                  string                                    `json:"activation_reason,omitempty"`
}

type SessionDeliveryRecoveryOutcome string

const (
	SessionDeliveryRecoveryContinued   SessionDeliveryRecoveryOutcome = "continued"
	SessionDeliveryRecoveryAttached    SessionDeliveryRecoveryOutcome = "attached"
	SessionDeliveryRecoverySettled     SessionDeliveryRecoveryOutcome = "settled"
	SessionDeliveryRecoveryUncertain   SessionDeliveryRecoveryOutcome = "uncertain"
	SessionDeliveryRecoveryBlocked     SessionDeliveryRecoveryOutcome = "blocked"
	SessionDeliveryRecoveryUnavailable SessionDeliveryRecoveryOutcome = "unavailable"
)

type SessionDeliveryRecoveryIdentity struct {
	SubmissionID      string `json:"submission_id"`
	StreamID          string `json:"stream_id"`
	IncarnationID     string `json:"incarnation_id"`
	HarnessGeneration int64  `json:"harness_generation"`
	PromptGeneration  uint64 `json:"prompt_generation"`
}

// SessionDeliveryRecoveryResponse is the bounded result of a state-only
// recovery request. It contains no provider output or runtime paths.
type SessionDeliveryRecoveryResponse struct {
	TaskID           string                           `json:"task_id"`
	SessionID        string                           `json:"session_id"`
	Outcome          SessionDeliveryRecoveryOutcome   `json:"outcome"`
	Reason           string                           `json:"reason,omitempty"`
	RecoveryRevision int64                            `json:"recovery_revision"`
	RecoveryIdentity *SessionDeliveryRecoveryIdentity `json:"recovery_identity,omitempty"`
}

type sessionDeliveryRecoveryAttempt struct {
	outcome           SessionDeliveryRecoveryOutcome
	reason            string
	processTerminated bool
}

// ResolveIntent infers the session intent from request fields when Intent is empty.
func ResolveIntent(req *LaunchSessionRequest) SessionIntent {
	if req.Intent != "" {
		return req.Intent
	}
	if req.SessionID != "" && req.WorkflowStepID != "" {
		return IntentWorkflowStep
	}
	if req.SessionID != "" && req.Prompt == "" && req.AgentProfileID == "" {
		return IntentResume
	}
	if req.SessionID != "" {
		return IntentStartCreated
	}
	if req.LaunchWorkspace && req.Prompt == "" {
		return IntentPrepare
	}
	return IntentStart
}

// IsBenignLaunchTeardownErr reports whether a session-launch failure is an
// expected graceful-shutdown teardown race rather than a genuine fault. During
// shutdown the root context is cancelled and terminal sessions reject launches,
// so an in-flight session.launch fails predictably; those should log WARN
// without a stack trace, not ERROR.
//
// Two shapes reach the launch handler on shutdown:
//   - restore_workspace wraps lifecycle.ErrSessionTerminal with %w and the
//     cancelled root context surfaces context.Canceled, so errors.Is matches
//     the context sentinel.
//   - resume stringifies a persisted session error (task_operations.go uses %s
//     on sess.ErrorMessage), destroying any sentinel, so a bounded string
//     fallback for "context canceled"/"session is terminal" is required. The
//     terminal-session text is matched as a string (not errors.Is) to avoid a
//     higher-level import of the runtime/lifecycle seam.
func IsBenignLaunchTeardownErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return true
	}
	// A launch that lost its session to a concurrent workflow switch is an
	// expected handover, not a fault.
	if executor.IsSessionStateSwitched(err) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, context.Canceled.Error()) ||
		strings.Contains(msg, sessionTerminalErrText)
}

// IsWorkflowSwitchLaunchSuperseded reports whether a launch yielded ownership
// to a workflow profile switch. Launch consumers should treat this as a
// neutral handoff, not as a failed task start.
func IsWorkflowSwitchLaunchSuperseded(err error) bool {
	return executor.IsSessionStateSwitched(err)
}

var ErrInvalidAdHocLaunch = errors.New("ad_hoc requires a user start or prepare without session, workflow or recovery options")

var ErrAdHocOfficeSessionUnsupported = errors.New("ad hoc sessions are not supported for Office tasks; start or wake the task through Office")

func (req *LaunchSessionRequest) ValidateAdHoc() error {
	if !req.AdHoc {
		return nil
	}
	intent := ResolveIntent(req)
	if (intent != IntentStart && intent != IntentPrepare) || req.SessionID != "" || req.WorkflowStepID != "" ||
		req.AutoStart || req.RecoveryAction != "" || (req.ActivationSource != "" && req.ActivationSource != LaunchActivationSourceUserAction) {
		return ErrInvalidAdHocLaunch
	}
	return nil
}

// holdAuthorizedTask runs the access check of a request and keeps the task in
// the workspace it was checked in until the returned release. A move during the
// check refuses the request before it has changed anything.
func (s *Service) holdAuthorizedTask(
	ctx context.Context, taskID string, authorize func() error,
) (context.Context, func(), error) {
	if s.repo == nil || taskID == "" {
		return ctx, func() {}, authorize()
	}
	task, readErr := s.repo.GetTask(ctx, taskID)
	if err := authorize(); err != nil {
		return nil, nil, err
	}
	if errors.Is(readErr, taskrepo.ErrTaskNotFound) {
		return ctx, func() {}, nil
	}
	if readErr != nil {
		return nil, nil, fmt.Errorf("read task before its launch: %w", readErr)
	}
	return s.executor.HoldTask(ctx, task)
}

func (s *Service) prepareLaunchRequest(
	ctx context.Context,
	req *LaunchSessionRequest,
) (context.Context, SessionIntent, error) {
	if req == nil {
		return nil, "", errors.New("launch request is required")
	}
	ctx = worktree.WithRecoveryLifecycleContext(ctx, s.recoveryLifecycleContext())
	req.Prompt = strings.TrimSpace(req.Prompt)
	if err := req.ValidateAdHoc(); err != nil {
		return nil, "", err
	}
	if err := validateLaunchActivationSource(req.ActivationSource); err != nil {
		return nil, "", err
	}
	if req.ActivationSource == LaunchActivationSourceSessionOpen && req.Prompt != "" {
		return nil, "", errors.New("session_open activation cannot include a prompt")
	}
	intent := ResolveIntent(req)
	if intent == IntentRestoreWorkspace && req.Prompt != "" {
		return nil, "", errors.New("restore_workspace cannot include a prompt")
	}
	if err := validateFocusActivationIntent(req); err != nil {
		return nil, "", err
	}
	if intent != IntentRestoreWorkspace {
		if err := s.authorizeTaskPrompt(ctx, req.TaskID); err != nil {
			return nil, "", err
		}
	}
	if err := s.authorizeTaskSessionPair(ctx, req.TaskID, req.SessionID); err != nil {
		return nil, "", err
	}
	if req.AdHoc || req.PreserveWorkflowSourceBinding {
		isOfficeTask, err := s.lookupOfficeTask(ctx, req.TaskID)
		if err != nil {
			return nil, "", fmt.Errorf("check Office ownership for ad hoc launch: %w", err)
		}
		if isOfficeTask {
			return nil, "", ErrAdHocOfficeSessionUnsupported
		}
	}
	return ctx, intent, nil
}

// LaunchSession is the unified entry point for all session operations.
func (s *Service) LaunchSession(ctx context.Context, req *LaunchSessionRequest) (launchResponse *LaunchSessionResponse, launchErr error) {
	if req != nil && req.transientLaunchFailure != nil {
		ctx = withTransientLaunchRetryContext(ctx, *req.transientLaunchFailure)
	}
	if req == nil {
		return nil, errors.New("launch request is required")
	}
	var intent SessionIntent
	preparedCtx := ctx
	// The launch keeps its own context: work that outlives this call derives from it.
	_, releaseTask, err := s.holdAuthorizedTask(ctx, req.TaskID, func() (err error) {
		preparedCtx, intent, err = s.prepareLaunchRequest(ctx, req)
		return err
	})
	if err != nil {
		return nil, err
	}
	defer releaseTask()
	ctx = preparedCtx
	if intent == IntentResume && req.ActivationSource == LaunchActivationSourceSessionOpen && req.StartupOpenIntent != "" &&
		req.RecoveryAction == "" && req.InitialPromptSubmission == nil && req.InitialPromptOverride == nil &&
		!req.ForceContextContinuation && !req.RequireIdleSuspensionProvenance {
		request := *req
		resp, err := s.startRecoveryRound(ctx, req.TaskID, req.SessionID, req.StartupOpenIntent, false, func(runCtx context.Context) (*LaunchSessionResponse, error) {
			return s.LaunchSession(runCtx, &request)
		})
		if err != nil || resp != nil {
			return resp, err
		}
	}
	if intent == IntentResume && req.RecoveryAction == "" && startupRoundFromContext(ctx) == nil {
		if round := s.startupRound(req.SessionID); round != nil && round.taskID == req.TaskID {
			return round.response(), nil
		}
	}
	if req.SessionID != "" {
		admittedCtx, releaseAdmission, admitErr := s.acquireSessionLaunchAdmission(ctx, req.SessionID)
		if admitErr != nil {
			return nil, admitErr
		}
		defer releaseAdmission()
		ctx = admittedCtx
	}
	if req.QuickChatInitialStart {
		releaseLifecycleLock, handleStartFailure, err := s.beginQuickChatStartFailureOwnership(ctx, req)
		if err != nil {
			return nil, err
		}
		defer releaseLifecycleLock()
		defer func() {
			if launchErr != nil {
				launchErr = handleStartFailure(launchErr)
			}
		}()
	}
	return s.launchIntent(ctx, req, intent)
}

func (s *Service) launchIntent(
	ctx context.Context,
	req *LaunchSessionRequest,
	intent SessionIntent,
) (*LaunchSessionResponse, error) {
	if response, err := s.prepareLaunchIntent(ctx, req, intent); err != nil || response != nil {
		return response, err
	}
	response, err := s.dispatchLaunchIntent(ctx, req, intent)
	return s.finishLaunchIntent(ctx, req, intent, response, err)
}

func (s *Service) prepareLaunchIntent(
	ctx context.Context,
	req *LaunchSessionRequest,
	intent SessionIntent,
) (*LaunchSessionResponse, error) {
	if response, err := s.prioritizeRestartRestore(ctx, req, intent); err != nil || response != nil {
		return response, err
	}
	if response := s.passiveLaunchResponse(ctx, req, intent); response != nil {
		return response, nil
	}
	if response, err := s.prepareForegroundRecoveryLaunch(ctx, req, intent); response != nil || err != nil {
		return response, err
	}
	if intent != IntentRestoreWorkspace && req.RecoveryAction == "" {
		if err := s.checkSessionRecoveryBlock(ctx, req.SessionID); err != nil {
			return nil, err
		}
	}
	if err := s.claimLaunchAttachments(ctx, req); err != nil {
		return nil, fmt.Errorf("claim launch attachments: %w", err)
	}
	return nil, nil
}

func (s *Service) dispatchLaunchIntent(
	ctx context.Context,
	req *LaunchSessionRequest,
	intent SessionIntent,
) (*LaunchSessionResponse, error) {
	if req.ActivationSource == LaunchActivationSourceSessionOpen || req.ActivationSource == LaunchActivationSourceSessionFocus {
		ctx = runtimekind.WithPassiveSandboxAccess(ctx)
	}
	var response *LaunchSessionResponse
	var err error
	switch intent {
	case IntentPrepare:
		response, err = s.launchPrepare(ctx, req)
	case IntentStart:
		if req.ReturnOnAccept {
			response, err = s.launchStartUntilAccepted(ctx, req)
		} else {
			response, err = s.launchStart(ctx, req)
		}
	case IntentStartCreated:
		response, err = s.launchStartCreated(ctx, req)
	case IntentResume:
		response, err = s.launchResume(ctx, req)
	case IntentWorkflowStep:
		response, err = s.launchWorkflowStep(ctx, req)
	case IntentRestoreWorkspace:
		response, err = s.launchRestoreWorkspace(ctx, req)
	default:
		err = fmt.Errorf("unknown intent: %s", intent)
	}
	return response, err
}

func (s *Service) finishLaunchIntent(
	ctx context.Context,
	req *LaunchSessionRequest,
	intent SessionIntent,
	response *LaunchSessionResponse,
	err error,
) (*LaunchSessionResponse, error) {
	if err != nil {
		if req.RecoveryAction == "" && startupRoundFromContext(ctx) == nil {
			if blockErr := s.recordRecoveryBlockForError(ctx, req, err); blockErr != nil {
				err = errors.Join(err, blockErr)
			}
		}
		return nil, err
	}
	if intent != IntentRestoreWorkspace && req.RecoveryAction != "" && !req.DeferRecoveryResolution {
		if err := s.resolveSessionRecoveryBlock(ctx, req.SessionID, req.RecoveryAction); err != nil {
			return nil, err
		}
	}
	return response, nil
}

func (s *Service) checkSessionRecoveryBlock(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return nil
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return err
	}
	block, err := store.GetOpenSessionRecoveryBlock(ctx, sessionID, incarnationID, generation)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check session recovery block: %w", err)
	}
	resolved, finishErr := s.finishLoadedNativeDeliveryBlock(ctx, block)
	if resolved {
		return nil
	}
	required := &sessionRecoveryRequiredError{Block: block}
	if finishErr != nil {
		required.DeliveryRefusalReason = deliveryRecoveryRefusalReason(finishErr)
		required.internalCause = finishErr
	}
	if isBootDeliveryReadinessContext(ctx) {
		s.logBootDeliveryRecoveryRefusal(ctx, sessionID, required, block)
	} else {
		s.logDeliveryRecoveryRefusal(ctx, sessionID, required, block)
	}
	return required
}

// GetOpenSessionRecoveryBlock returns the canonical block for an autonomous
// consumer that needs to retain its own pending work reference. A missing
// block is represented by (nil, nil), matching the ordinary admission check.
func (s *Service) GetOpenSessionRecoveryBlock(ctx context.Context, sessionID string) (*models.SessionRecoveryBlock, error) {
	if sessionID == "" {
		return nil, nil
	}
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return nil, nil
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	block, err := store.GetOpenSessionRecoveryBlock(ctx, sessionID, incarnationID, generation)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load session recovery block: %w", err)
	}
	return block, nil
}

// GetSessionRecoveryBlock returns a block by identity for autonomous owners
// that release parked work only after the canonical action is resolved.
func (s *Service) GetSessionRecoveryBlock(ctx context.Context, blockID string) (*models.SessionRecoveryBlock, error) {
	if blockID == "" {
		return nil, nil
	}
	lookup, ok := s.repo.(sessionRecoveryBlockLookup)
	if !ok {
		return nil, nil
	}
	block, err := lookup.GetSessionRecoveryBlock(ctx, blockID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load session recovery block %s: %w", blockID, err)
	}
	return block, nil
}

func (s *Service) resolveSessionRecoveryBlock(ctx context.Context, sessionID, action string) error {
	if sessionID == "" || action == "" {
		return nil
	}
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return nil
	}
	if action == sessionRecoveryActionContinueFromHistory {
		blocks, err := s.listHistoryContinuationBlocks(ctx, sessionID)
		if err != nil {
			return err
		}
		return s.resolveHistoryContinuationBlocks(ctx, sessionID, blocks)
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return err
	}
	block, err := store.GetOpenSessionRecoveryBlock(ctx, sessionID, incarnationID, generation)
	if errors.Is(err, sql.ErrNoRows) {
		if action == recoveryActionResume {
			return s.finishSessionRecovery(ctx, sessionID)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("load session recovery block for resolution: %w", err)
	}
	completedAt := time.Now().UTC()
	resolved, handled := false, false
	if action == recoveryActionResume {
		resolved, handled, err = s.resolveNativeDeliveryBlock(ctx, block, completedAt)
	}
	if !handled {
		resolved, err = store.ResolveSessionRecoveryBlock(ctx, block.ID, action, completedAt)
	}
	if err != nil {
		return fmt.Errorf("resolve session recovery block: %w", err)
	}
	if !resolved {
		if action == recoveryActionResume {
			return sessionRecoveryBlockResolutionGuidance(ctx, store, sessionID, incarnationID, generation, block, handled)
		}
		return fmt.Errorf("resolve session recovery block: block changed or recovery evidence is incomplete")
	}
	return s.finishSessionRecovery(ctx, sessionID)
}

func (s *Service) resolveHistoryContinuationBlocks(
	ctx context.Context,
	sessionID string,
	blocks []*models.SessionRecoveryBlock,
) error {
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return fmt.Errorf("resolve session recovery blocks: repository does not support block resolution")
	}
	completedAt := time.Now().UTC()
	resolvedAny := false
	for _, block := range blocks {
		if block == nil || !supportsHistoryContinuationReason(block.Reason) {
			continue
		}
		resolved, err := store.ResolveSessionRecoveryBlock(
			ctx, block.ID, sessionRecoveryActionContinueFromHistory, completedAt,
		)
		if err != nil {
			return fmt.Errorf("resolve session recovery block: %w", err)
		}
		if !resolved {
			return fmt.Errorf("resolve session recovery block: block changed or recovery evidence is incomplete")
		}
		resolvedAny = true
	}
	if !resolvedAny {
		return nil
	}
	return s.finishSessionRecovery(ctx, sessionID)
}

func (s *Service) listHistoryContinuationBlocks(
	ctx context.Context,
	sessionID string,
) ([]*models.SessionRecoveryBlock, error) {
	blockLister, ok := s.repo.(taskrepo.SessionRecoveryBlockListRepository)
	if !ok {
		return nil, fmt.Errorf("list session recovery blocks for resolution: repository does not support block listing")
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	blocks, err := blockLister.ListOpenSessionRecoveryBlocks(ctx, sessionID, incarnationID, generation)
	if err != nil {
		return nil, fmt.Errorf("load session recovery blocks for resolution: %w", err)
	}
	return blocks, nil
}

func (s *Service) hasUnsupportedOpenSessionRecoveryBlock(ctx context.Context, sessionID string) (bool, error) {
	blockLister, ok := s.repo.(taskrepo.SessionRecoveryBlockListRepository)
	if !ok {
		return true, nil
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return false, err
	}
	blocks, err := blockLister.ListOpenSessionRecoveryBlocks(ctx, sessionID, incarnationID, generation)
	if err != nil {
		return false, fmt.Errorf("load open session recovery blocks before releasing Send Now claims: %w", err)
	}
	for _, block := range blocks {
		if block != nil && !supportsHistoryContinuationReason(block.Reason) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) finishSessionRecovery(ctx context.Context, sessionID string) error {
	s.publishAgentDeliveryRecoveryState(ctx, sessionID)
	if err := s.restorePendingQueueDispatchesForRecovery(ctx, sessionID); err != nil {
		return fmt.Errorf("release parked queue work after session recovery: %w", err)
	}
	if err := s.publishPendingRecoveryNotice(ctx, sessionID); err != nil {
		return fmt.Errorf("persist session recovery notice: %w", err)
	}
	return nil
}

func (s *Service) recoverySessionIdentity(ctx context.Context, sessionID string) (string, int64, error) {
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return "", 0, fmt.Errorf("load session recovery identity: %w", err)
	}
	if session == nil {
		return "", 0, models.ErrTaskSessionNotFound
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	generation := int64(0)
	if continuity, ok := s.repo.(sessionContinuityStore); ok {
		current, generationErr := continuity.GetCurrentHarnessSessionGeneration(ctx, session.ID, incarnationID)
		switch {
		case generationErr == nil && current != nil:
			generation = current.Generation
		case generationErr == nil:
		case errors.Is(generationErr, models.ErrTaskSessionNotFound), errors.Is(generationErr, sql.ErrNoRows):
		default:
			return "", 0, fmt.Errorf("load current harness generation: %w", generationErr)
		}
	}
	return incarnationID, generation, nil
}

func (s *Service) recordRecoveryBlockForError(ctx context.Context, req *LaunchSessionRequest, launchErr error) error {
	if req == nil || req.SessionID == "" || launchErr == nil {
		return nil
	}
	consumer := "interactive"
	if req.AutoStart {
		consumer = "queue"
	}
	return s.recordSessionRecoveryBlock(ctx, req.SessionID, consumer, launchErr)
}

func (s *Service) recordSessionRecoveryBlock(
	ctx context.Context, sessionID, consumer string, launchErr error,
) error {
	if sessionID == "" || launchErr == nil {
		return nil
	}
	var signal recoveryRequiredSignal
	if !errors.As(launchErr, &signal) {
		return nil
	}
	store, ok := s.repo.(sessionRecoveryBlockStore)
	if !ok {
		return nil
	}
	incarnationID, generation, err := s.recoverySessionIdentity(ctx, sessionID)
	if err != nil {
		return err
	}
	reason := signal.RecoveryReason()
	if reason == "" {
		reason = "unknown_failure"
	}
	if consumer == "" {
		consumer = "interactive"
	}
	block := &models.SessionRecoveryBlock{}
	var detailed *sessionRecoveryRequiredError
	if errors.As(launchErr, &detailed) && detailed.Block != nil {
		block = detailed.Block
	}
	block.SessionID = sessionID
	block.IncarnationID = incarnationID
	block.ExpectedGeneration = generation
	block.Reason = reason
	block.State = models.RecoveryBlockOpen
	if block.ConsumerReference == "" {
		block.ConsumerReference = consumer
		if consumer == "interactive" && reason == durableDeliveryUnresolvedReason {
			block.ConsumerReference = agentDeliveryConsumer
		}
	}
	if block.CreatedAt.IsZero() {
		block.CreatedAt = time.Now().UTC()
	}
	block.UpdatedAt = time.Now().UTC()
	if err := s.bindSessionRecoverySubmission(ctx, block, sessionID, incarnationID, generation); err != nil {
		return err
	}
	if err := store.UpsertSessionRecoveryBlock(ctx, block); err != nil {
		return fmt.Errorf("persist session recovery block: %w", err)
	}
	s.publishAgentDeliveryRecoveryState(ctx, sessionID)
	agentruntime.RecordRecoveryRequired(consumer, reason)
	return nil
}

func (s *Service) bindSessionRecoverySubmission(
	ctx context.Context,
	block *models.SessionRecoveryBlock,
	sessionID, incarnationID string,
	generation int64,
) error {
	if block.DeliverySubmissionID == "" {
		return nil
	}
	submissions, supported := s.repo.(taskrepo.AgentDeliveryRepository)
	if !supported {
		clearSessionRecoveryDeliveryBinding(block)
		return nil
	}
	submission, err := submissions.GetAgentDeliverySubmission(ctx, block.DeliverySubmissionID)
	if err != nil && !errors.Is(err, taskrepo.ErrAgentDeliverySubmissionNotFound) {
		return fmt.Errorf("validate delivery recovery submission: %w", err)
	}
	if err != nil || submission.SessionID != sessionID || submission.IncarnationID != incarnationID ||
		submission.HarnessGeneration != generation {
		clearSessionRecoveryDeliveryBinding(block)
	}
	return nil
}

func clearSessionRecoveryDeliveryBinding(block *models.SessionRecoveryBlock) {
	block.DeliverySubmissionID = ""
	block.DeliveryStreamID = ""
	block.DeliverySequence = 0
	block.DeliveryTurnID = ""
	block.DeliveryOutcome = ""
}

func validateLaunchActivationSource(source LaunchActivationSource) error {
	if source != "" && source != LaunchActivationSourceUserAction &&
		source != LaunchActivationSourceSessionOpen && source != LaunchActivationSourceSessionFocus {
		return fmt.Errorf("unknown launch activation source %q", source)
	}
	return nil
}

func validateFocusActivationIntent(req *LaunchSessionRequest) error {
	if req == nil || req.ActivationSource != LaunchActivationSourceSessionFocus {
		return nil
	}
	if ResolveIntent(req) != IntentResume || strings.TrimSpace(req.Prompt) != "" {
		return errors.New("session_focus activation requires a promptless resume intent")
	}
	return nil
}

// passiveLaunchResponse is the server-side guard for browser inspection. The
// status endpoint is the normal fast path, but a launch request must repeat
// the ownership check because the status can be stale by the time the browser
// sends it. It returns a successful no-execution disposition so callers do not
// fall back to a fresh session or restore attempt.
func (s *Service) passiveLaunchResponse(
	ctx context.Context, req *LaunchSessionRequest, intent SessionIntent,
) *LaunchSessionResponse {
	if req == nil || s.repo == nil {
		return nil
	}
	if req.ActivationSource != LaunchActivationSourceSessionOpen && req.ActivationSource != LaunchActivationSourceSessionFocus {
		return nil
	}
	switch intent {
	case IntentPrepare, IntentWorkflowStep:
		return nil
	}
	if req.SessionID == "" && intent == IntentRestoreWorkspace {
		return nil
	}
	if req.SessionID == "" {
		return s.deferredLaunchResponseIfPresent(ctx, req, "")
	}

	task, taskErr := s.repo.GetTask(ctx, req.TaskID)
	session, sessionErr := s.repo.GetTaskSession(ctx, req.SessionID)
	if taskErr != nil || sessionErr != nil || task == nil || session == nil || session.TaskID != req.TaskID {
		return &LaunchSessionResponse{
			Success:               true,
			TaskID:                req.TaskID,
			SessionID:             req.SessionID,
			State:                 sessionStateOrEmpty(session),
			AgentProfileID:        sessionProfileOrEmpty(session),
			ActivationDisposition: activationDispositionSuppressed,
			ActivationReason:      "ownership_unavailable",
		}
	}
	allowed, reason := s.autoResumeEligibility(ctx, task, session)
	if req.ActivationSource == LaunchActivationSourceSessionFocus && reason != autoResumeBlockedStoppedSandbox {
		return nil
	}
	if allowed || (intent == IntentRestoreWorkspace && reason != autoResumeBlockedStoppedSandbox) {
		return nil
	}
	disposition := activationDispositionSuppressed
	if reason == autoResumeBlockedLaunchQueued {
		disposition = activationDispositionQueued
	}
	return &LaunchSessionResponse{
		Success:               true,
		TaskID:                req.TaskID,
		SessionID:             session.ID,
		State:                 string(session.State),
		AgentProfileID:        session.AgentProfileID,
		ActivationDisposition: disposition,
		ActivationReason:      reason,
	}
}

func sessionStateOrEmpty(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	return string(session.State)
}

func sessionProfileOrEmpty(session *models.TaskSession) string {
	if session == nil {
		return ""
	}
	return session.AgentProfileID
}

func (s *Service) claimLaunchAttachments(ctx context.Context, req *LaunchSessionRequest) error {
	hasDescriptor := false
	for _, attachment := range req.Attachments {
		if attachment.AttachmentID != "" {
			hasDescriptor = true
			break
		}
	}
	if !hasDescriptor {
		return nil
	}
	if s.launchAttachmentClaimer == nil {
		return errors.New("launch attachment claimer is not configured")
	}
	return s.launchAttachmentClaimer.ClaimMessageAttachments(
		ctx,
		req.TaskID,
		req.SessionID,
		req.Attachments,
	)
}

// launchPrepare creates a session entry without launching the agent.
// Passthrough profiles can't be "prepared" without a running PTY — the terminal
// has nothing to attach to until the agent process exists. Upgrade those calls
// to a full start so the PTY is ready by the time the user sees the terminal.
//
// AutoStart=true means we arrived here from launchStart's blocked-auto-start
// downgrade path; skipping the upgrade in that case avoids a launchStart ↔
// launchPrepare bounce.
//
// DeferredStart=true means a prompt-bearing IntentStartCreated will follow this
// prepare (the two-phase create flow); skipping the upgrade there leaves the
// session CREATED so that follow-up start launches the passthrough agent WITH
// the prompt — eagerly launching here would spawn a promptless PTY and the
// later start would be rejected against the now-running session.
func (s *Service) launchPrepare(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	manualTaskID := ""
	if launchOriginForActivation(req) == launchOriginManual && retryLaunchInContext(ctx) == nil {
		manualTaskID = req.TaskID
	}
	ctx = models.WithExplicitManualCreation(ctx, manualTaskID)
	prepareCtx := withInitialPromptPreview(ctx, req.InitialPromptPreview)
	prepareCtx = withInitialPromptSubmission(prepareCtx, req.InitialPromptSubmission)
	if req.AdHoc {
		prepareCtx = context.WithValue(prepareCtx, adHocPrepareKey{}, true)
	}
	if !req.AdHoc && s.shouldUpgradePassthroughPrepare(ctx, req) {
		return s.launchStart(prepareCtx, req)
	}
	sessionID, err := s.PrepareTaskSession(
		prepareCtx, req.TaskID, req.AgentProfileID, req.ExecutorID,
		req.ExecutorProfileID, req.WorkflowStepID, req.LaunchWorkspace,
	)
	if err != nil {
		return nil, err
	}
	if err := s.applyMCPServerSelections(ctx, req.TaskID, sessionID, req.MCPServerIDs); err != nil {
		return nil, err
	}
	return &LaunchSessionResponse{
		Success:   true,
		TaskID:    req.TaskID,
		SessionID: sessionID,
		State:     string(models.TaskSessionStateCreated),
	}, nil
}

// shouldUpgradePassthroughPrepare reports whether a prepare request for a
// passthrough profile should be eagerly upgraded to a full launch so a PTY
// exists for the terminal to attach to. It is the single decision point for the
// upgrade documented on launchPrepare: only genuine prepare-only callers (no
// imminent prompt-bearing start) get the eager launch. See launchPrepare for
// why AutoStart and DeferredStart each suppress it.
func (s *Service) shouldUpgradePassthroughPrepare(ctx context.Context, req *LaunchSessionRequest) bool {
	if req.NoAgentLaunch || req.ActivationSource == LaunchActivationSourceSessionOpen {
		return false
	}
	return !req.AutoStart && !req.DeferredStart && s.isPassthroughProfile(ctx, req.AgentProfileID)
}

// isPassthroughProfile reports whether the agent profile is a CLI
// passthrough provider.
func (s *Service) isPassthroughProfile(ctx context.Context, profileID string) bool {
	if profileID == "" || s.agentManager == nil {
		return false
	}
	info, err := s.agentManager.ResolveAgentProfile(ctx, profileID)
	if err != nil || info == nil {
		return false
	}
	return info.CLIPassthrough
}

// blocksAutoStartLaunch reports whether an auto-start request must be
// downgraded to a prepare, either because the task's current step does not
// allow it or because it has an unresolved dependency. The dependency gate's
// launch-token restore concern does not apply here: this path owns no
// lifecycle token to restore.
func (s *Service) blocksAutoStartLaunch(ctx context.Context, req *LaunchSessionRequest) bool {
	if s.shouldBlockAutoStart(ctx, req) {
		return true
	}
	blocked, _ := s.dependencyBlocksAutoStart(ctx, req.TaskID, "session.launch")
	return blocked
}

// launchStart creates a new session and launches the agent.
// If the request is an auto-start and the task's current workflow step does not
// have auto_start_agent, or the task has unresolved dependencies, the request
// is downgraded to a prepare (workspace-only, no agent) to prevent unwanted
// auto-starts from the frontend's useAutoStartSession hook.
func (s *Service) launchStart(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	autoStart := req.AutoStart || req.ActivationSource == LaunchActivationSourceSessionOpen
	if autoStart && s.blocksAutoStartLaunch(ctx, req) {
		req.LaunchWorkspace = true
		return s.launchPrepare(ctx, req)
	}

	execution, err := s.startTask(
		ctx, req.TaskID, req.AgentProfileID, req.ExecutorID,
		req.ExecutorProfileID, req.Priority, req.Prompt,
		req.WorkflowStepID, req.PlanMode, autoStart, req.Attachments,
		startTaskOptions{
			AdHoc:                         req.AdHoc,
			ProfileExplicit:               req.ProfileExplicit,
			SpawnOrigin:                   req.SpawnOrigin,
			Origin:                        agentLaunchOrigin(req),
			AgentRequested:                req.AgentRequested,
			PreserveWorkflowSourceBinding: req.PreserveWorkflowSourceBinding,
			MCPServerIDs:                  req.MCPServerIDs,
			reusePreparedPrimary:          req.reusePreparedPrimary,
			onAccepted:                    req.onStartAccepted,
		},
	)
	if errors.Is(err, ErrCeilingLaunchDeferred) {
		return s.deferredLaunchResponse(ctx, req, "")
	}
	if err != nil {
		return nil, err
	}
	if execution == nil {
		if response := s.deferredLaunchResponseIfPresent(ctx, req, ""); response != nil {
			return response, nil
		}
		// The automatic terminal-PR gate intentionally skips session creation.
		// Return a successful no-op response so session.ensure and WS callers do
		// not dereference a nil execution while the task-owned error card remains
		// the recovery surface.
		return &LaunchSessionResponse{
			Success: true,
			TaskID:  req.TaskID,
		}, nil
	}
	return executionToLaunchResponse(req.TaskID, execution), nil
}

// shouldBlockAutoStart checks whether the task's workflow step allows auto-starting
// the agent. Returns true when the step exists but does not have auto_start_agent
// in its on_enter events. Tasks without a workflow step are never blocked.
func (s *Service) shouldBlockAutoStart(ctx context.Context, req *LaunchSessionRequest) bool {
	if s.workflowStepGetter == nil {
		return false
	}

	task, err := s.repo.GetTask(ctx, req.TaskID)
	if err != nil || task.WorkflowStepID == "" {
		return false
	}

	step, err := s.workflowStepGetter.GetStep(ctx, task.WorkflowStepID)
	if err != nil || step == nil {
		return false
	}

	if step.HasOnEnterAction(wfmodels.OnEnterAutoStartAgent) {
		return false
	}

	s.logger.Info("auto-start downgraded to prepare: step lacks auto_start_agent",
		zap.String("task_id", req.TaskID),
		zap.String("workflow_step_id", task.WorkflowStepID),
		zap.String("step_name", step.Name))

	return true
}

// launchStartCreated starts agent execution on an existing CREATED session.
func (s *Service) launchStartCreated(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	if req.InitialCreatePrompt {
		return s.launchInitialCreatePrompt(ctx, req)
	}
	autoStart := req.AutoStart || req.ActivationSource == LaunchActivationSourceSessionOpen
	parkingStamp := s.captureWorkflowParkingStamp(ctx, req.SessionID)
	options := startCreatedSessionOptions{lifecycleLockHeld: req.QuickChatInitialStart, origin: agentLaunchOrigin(req)}
	if req.Prompt != "" && !req.PromptIsTaskDescription {
		// The launching caller supplied an explicit instruction, not the
		// task-description transport used by internals. Select the existing
		// preserving composer before seam 2 can serialize this request.
		options.preserveDirectPrompt = true
	}
	if req.QuickChatInitialStart {
		options.onQuickChatStartAttemptClaimed = func(attemptID string) {
			req.QuickChatStartAgentAttemptID = attemptID
		}
	}
	if !req.NoInitialPrompt {
		beforeAdmission, accepted, callbackErr := s.initialSubmissionDispatchCallbacks(
			ctx, req.TaskID, req.SessionID, req.Prompt, req.PlanMode, req.Attachments,
		)
		if callbackErr != nil {
			return nil, callbackErr
		}
		options.beforeProviderAdmission = beforeAdmission
		options.onInitialPromptAccepted = accepted
		if options.preserveDirectPrompt && beforeAdmission != nil {
			// A matching pending receipt can outlive a failed launch and drive
			// fresh-start recovery. Persist the explicit origin next to the
			// receipt so recovery uses the same preserving composer.
			if err := s.repo.SetSessionMetadataKey(
				ctx, req.SessionID, models.SessionMetaKeyInitialPromptExplicitLaunch, true,
			); err != nil {
				return nil, fmt.Errorf("record explicit initial prompt origin: %w", err)
			}
		}
	}
	if req.NoInitialPrompt {
		options.skipTaskDescriptionFallback = true
		options.promptAlreadyComposed = true
		options.noInitialTurn = true
	}
	if err := s.applyMCPServerSelections(ctx, req.TaskID, req.SessionID, req.MCPServerIDs); err != nil {
		return nil, err
	}
	execution, err := s.startCreatedSession(
		ctx, req.TaskID, req.SessionID, req.AgentProfileID,
		req.Prompt, req.SkipMessageRecord, req.PlanMode, autoStart, req.Attachments, nil, "", options,
	)
	if err != nil {
		return nil, err
	}
	if execution == nil {
		if response := s.deferredLaunchResponseIfPresent(ctx, req, req.SessionID); response != nil {
			return response, nil
		}
	}
	if execution != nil {
		s.clearWorkflowParkingForSession(ctx, req.SessionID, parkingStamp)
	}
	return executionToLaunchResponse(req.TaskID, execution), nil
}

// launchResume resumes a stopped session.
func (s *Service) launchResume(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	if req.ActivationSource == LaunchActivationSourceSessionFocus {
		execution, session, resumed, err := s.focusTaskSession(ctx, req.TaskID, req.SessionID)
		if err != nil {
			return nil, err
		}
		if !resumed {
			return &LaunchSessionResponse{
				Success:               true,
				TaskID:                req.TaskID,
				SessionID:             req.SessionID,
				State:                 sessionStateOrEmpty(session),
				AgentProfileID:        sessionProfileOrEmpty(session),
				ActivationDisposition: activationDispositionSuppressed,
				ActivationReason:      "idle_suspension_not_current",
			}, nil
		}
		return executionToLaunchResponse(req.TaskID, execution), nil
	}
	parkingStamp := s.captureWorkflowParkingStamp(ctx, req.SessionID)
	resumeCtx := ctx
	if req.ActivationSource == LaunchActivationSourceSessionOpen {
		resumeCtx = withSessionOpenRecoveryContext(ctx)
	}
	resumeOptions := executor.ResumeOptions{
		AllowBranchReplacement:           req.AllowBranchReplacement,
		RepairWorkspaceInventory:         req.RepairWorkspaceInventory,
		WorkspaceInventoryIdempotencyKey: req.WorkspaceInventoryIdempotencyKey,
		AllowCompletedSessionResume:      req.AllowCompletedSessionResume,
		Origin:                           string(launchOriginForActivation(req)),
		RequireIdleSuspensionProvenance:  req.RequireIdleSuspensionProvenance,
		SettingsPolicy:                   req.SessionSettingsPolicy,
		ForceContextContinuation:         req.ForceContextContinuation,
		ContinuationPrompt:               req.ContinuationPrompt,
		DeferInitialPrompt:               req.DeferRecoveryResolution,
		RecoveryAction:                   req.RecoveryAction,
		InitialPromptOverride:            req.InitialPromptOverride,
		StartAgentSynchronously: req.transientLaunchFailure != nil ||
			(req.DeferRecoveryResolution && (req.ForceContextContinuation || req.RecoveryAction == recoveryActionResume)),
	}
	round := startupRoundFromContext(resumeCtx)
	if round != nil {
		resumeOptions.RequiredNativeConversationID = round.nativeID
		resumeOptions.NoInitialPrompt = true
		resumeOptions.SuppressInitialMessageBackfill = true
	}

	if req.transientLaunchFailure != nil {
		resumeOptions.TransientRetryAttemptID = req.transientLaunchFailure.attemptID
		resumeOptions.TransientRetryErrorStamp = req.transientLaunchFailure.errorStamp
		resumeOptions.TransientRetryUpdatedAt = req.transientLaunchFailure.updatedAt
	}
	req.journalReplacement.apply(&resumeOptions)
	if resumeOptions.InitialPromptOverride != nil {
		s.installLegacyRecoveryPromptGuard(ctx, req.TaskID, &resumeOptions)
	}
	var execution *executor.TaskExecution
	var err error
	if req.InitialPromptSubmission != nil {
		resumeOptions.NoInitialPrompt = true
		resumeOptions.HoldForInitialPrompt = true
		resumeOptions.InitialPromptSubmission = req.InitialPromptSubmission
		execution, err = s.resumeTaskSessionWithContinuation(
			resumeCtx, req.TaskID, req.SessionID, resumeOptions,
			func(promptCtx context.Context, attempt *resumeAttempt, _ *executor.TaskExecution) error {
				return s.replayInitialPromptSubmission(
					promptCtx, req.TaskID, req.SessionID, req.InitialPromptSubmission,
					req.initialPromptRecovery, attempt,
				)
			},
		)
	} else {
		execution, err = s.ResumeTaskSessionWithOptions(resumeCtx, req.TaskID, req.SessionID, resumeOptions)
	}
	if err != nil && round != nil {
		return nil, err
	}
	if err != nil {
		if req.InitialPromptSubmission != nil {
			// The owned continuation has released its lifecycle lock and initial
			// prompt hold. Give queued work a fresh admission attempt after replay
			// reaches a terminal failure.
			drainCtx, cancelDrain := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			s.drainQueuedMessageForPromptableSession(drainCtx, req.SessionID)
			cancelDrain()
		}
		var blocked *sessionOpenRecoveryBlockedError
		if errors.As(err, &blocked) {
			if req.RecoveryAction != "" {
				// An explicit recovery must not report success when no runtime
				// was launched: its caller would acknowledge delivery or commit
				// a continuation against an execution that does not exist.
				return nil, err
			}
			return s.sessionOpenRecoveryWaitingResponse(ctx, req, blocked.reason), nil
		}
		if req.ActivationSource == LaunchActivationSourceSessionOpen && errors.Is(err, ErrCeilingLaunchConflict) {
			return s.sessionOpenRecoveryWaitingResponse(ctx, req, "session_capacity"), nil
		}
		return nil, err
	}
	if execution == nil {
		if response := s.deferredLaunchResponseIfPresent(ctx, req, req.SessionID); response != nil {
			return response, nil
		}
	}
	if execution != nil {
		s.clearWorkflowParkingForSession(ctx, req.SessionID, parkingStamp)
	}
	return executionToLaunchResponse(req.TaskID, execution), nil
}

// installLegacyRecoveryPromptGuard binds a text-only fresh-start launch to the
// workflow entry captured before reset. The resume dispatch fence remains held
// until the executor reports prompt acceptance or failure.
func (s *Service) installLegacyRecoveryPromptGuard(
	ctx context.Context,
	taskID string,
	options *executor.ResumeOptions,
) {
	binding := ceilingEntryBindingFromContext(ctx)
	if binding == nil {
		return
	}
	options.BeforeInitialPromptDispatch = func(dispatchCtx context.Context) error {
		guardCtx := withCeilingEntryBinding(dispatchCtx, binding)
		guardCtx = withCeilingEntryKind(guardCtx, models.CeilingLaunchResume)
		return s.validateClaimedCeilingBinding(guardCtx, taskID, binding)
	}
}

func (s *Service) sessionOpenRecoveryWaitingResponse(
	ctx context.Context,
	req *LaunchSessionRequest,
	reason string,
) *LaunchSessionResponse {
	var session *models.TaskSession
	if s != nil && s.repo != nil && req != nil {
		session, _ = s.repo.GetTaskSession(ctx, req.SessionID)
	}
	disposition := activationDispositionSuppressed
	if reason == autoResumeBlockedLaunchQueued {
		disposition = activationDispositionQueued
	}
	return &LaunchSessionResponse{
		Success:               true,
		TaskID:                req.TaskID,
		SessionID:             req.SessionID,
		State:                 sessionStateOrEmpty(session),
		AgentProfileID:        sessionProfileOrEmpty(session),
		ActivationDisposition: disposition,
		ActivationReason:      reason,
	}
}

func launchOriginForActivation(req *LaunchSessionRequest) launchOrigin {
	if req != nil && req.Origin == string(launchOriginAutomatic) {
		return launchOriginAutomatic
	}
	if req != nil && req.ActivationSource == LaunchActivationSourceSessionOpen {
		return launchOriginAutomatic
	}
	return originFromAutoStart(req != nil && req.AutoStart)
}

// agentLaunchOrigin is the admission origin a server-owned automatic launch
// (for example an agent's MCP start_agent) carries into startTask or
// startCreatedSession. Empty keeps their autoStart-derived origin.
func agentLaunchOrigin(req *LaunchSessionRequest) launchOrigin {
	if req != nil && req.Origin == string(launchOriginAutomatic) {
		return launchOriginAutomatic
	}
	return ""
}

func (s *Service) deferredLaunchResponse(
	ctx context.Context,
	req *LaunchSessionRequest,
	sessionID string,
) (*LaunchSessionResponse, error) {
	response := s.deferredLaunchResponseIfPresent(ctx, req, sessionID)
	if response == nil {
		return nil, ErrCeilingLaunchDeferred
	}
	return response, nil
}

func (s *Service) deferredLaunchResponseIfPresent(
	ctx context.Context,
	req *LaunchSessionRequest,
	sessionID string,
) *LaunchSessionResponse {
	if req == nil {
		return nil
	}
	task, err := s.repo.GetTask(ctx, req.TaskID)
	if err != nil || task == nil {
		return deferredLaunchSuppressedForInspection(req, sessionID, autoResumeBlockedOwnershipUnavailable)
	}
	if !models.HasCeilingDeferredIntent(task) {
		return nil
	}
	record, _ := task.Metadata[models.MetaKeyDeferredLaunch].(map[string]interface{})
	deferral, err := models.ReadCeilingDeferral(record)
	if err != nil {
		return deferredLaunchOwnershipUnavailableResponse(req, sessionID)
	}
	return s.deferredLaunchResponseForDeferral(req, task, deferral, sessionID)
}

func (s *Service) deferredLaunchResponseForDeferral(
	req *LaunchSessionRequest,
	task *models.Task,
	deferral models.CeilingDeferral,
	sessionID string,
) *LaunchSessionResponse {
	// Seam-1 workflow starts do not have a session id in their payload. Resolve
	// that destination from the task-owned route so opening the task reports the
	// exact queued session instead of falling back to the request's empty id.
	deferredSessionID := models.CeilingDeferralSessionID(task, deferral)
	if sessionID != "" && deferredSessionID != "" && sessionID != deferredSessionID {
		return deferredLaunchSuppressedForInspection(req, sessionID, autoResumeBlockedOwnershipUnavailable)
	}
	_, bindingPresent, bindingErr := models.ReadCeilingWorkflowEntryBinding(deferral.Payload)
	workflowOrigin := deferredLaunchIsWorkflowOrigin(task, deferral, bindingPresent)
	if req.ActivationSource == LaunchActivationSourceSessionOpen &&
		(bindingErr != nil || (workflowOrigin && (deferredSessionID == "" ||
			(bindingPresent && !models.CeilingDeferralTargetsSession(task, deferral, deferredSessionID))))) {
		return deferredLaunchSuppressedForInspection(req, sessionID, autoResumeBlockedOwnershipUnavailable)
	}
	if sessionID == "" {
		sessionID = deferredSessionID
		if sessionID == "" {
			sessionID = req.SessionID
		}
	}
	agentProfileID := req.AgentProfileID
	if agentProfileID == "" {
		agentProfileID = stringField(deferral.Payload, metaKeyAgentProfileID)
	}
	return &LaunchSessionResponse{
		Success:               true,
		TaskID:                req.TaskID,
		SessionID:             sessionID,
		AgentProfileID:        agentProfileID,
		State:                 string(models.TaskSessionStateCreated),
		ActivationDisposition: activationDispositionQueued,
		ActivationReason:      "session_capacity",
	}
}

func deferredLaunchSuppressedForInspection(
	req *LaunchSessionRequest,
	sessionID, reason string,
) *LaunchSessionResponse {
	if req == nil || req.ActivationSource != LaunchActivationSourceSessionOpen {
		return nil
	}
	return &LaunchSessionResponse{
		Success:               true,
		TaskID:                req.TaskID,
		SessionID:             sessionID,
		ActivationDisposition: activationDispositionSuppressed,
		ActivationReason:      reason,
	}
}

func deferredLaunchOwnershipUnavailableResponse(
	req *LaunchSessionRequest,
	sessionID string,
) *LaunchSessionResponse {
	return &LaunchSessionResponse{
		Success:               true,
		TaskID:                req.TaskID,
		SessionID:             sessionID,
		ActivationDisposition: activationDispositionSuppressed,
		ActivationReason:      "ownership_unavailable",
	}
}

func deferredLaunchIsWorkflowOrigin(
	task *models.Task,
	deferral models.CeilingDeferral,
	bindingPresent bool,
) bool {
	workflowOrigin := bindingPresent || stringField(deferral.Payload, metaKeyWorkflowStepID) != "" ||
		int64Field(deferral.Payload, "workflow_entry_id") > 0
	if deferral.Kind != models.CeilingLaunchStart {
		return workflowOrigin
	}
	_, routePresent := models.LoadWorkflowSessionRoute(task.Metadata)
	return workflowOrigin || routePresent
}

func (s *Service) captureWorkflowParkingStamp(ctx context.Context, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil {
		return ""
	}
	parking, ok := models.LoadWorkflowParking(session.Metadata)
	if !ok {
		return ""
	}
	return parking.Stamp
}

// clearWorkflowParkingForSession removes only the stamped parking marker that
// was authorized before the launch. A later park writes a new stamp and is
// therefore preserved when an older launch completes.
func (s *Service) clearWorkflowParkingForSession(ctx context.Context, sessionID, authorizedStamp string) {
	if sessionID == "" || strings.TrimSpace(authorizedStamp) == "" {
		return
	}
	remover, ok := s.repo.(workflowProfileSwitchStopIntentRemover)
	if !ok {
		return
	}
	if _, err := remover.RemoveSessionMetadataKeyIfStamp(
		ctx, sessionID, models.SessionMetaKeyWorkflowParking, authorizedStamp,
	); err != nil {
		s.logger.Warn("failed to clear workflow parking marker after launch",
			zap.String("session_id", sessionID), zap.Error(err))
	}
}

// launchWorkflowStep starts a session with workflow step prompt configuration.
func (s *Service) launchWorkflowStep(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	err := s.StartSessionForWorkflowStep(ctx, req.TaskID, req.SessionID, req.WorkflowStepID)
	if err != nil {
		return nil, err
	}
	return &LaunchSessionResponse{
		Success:   true,
		TaskID:    req.TaskID,
		SessionID: req.SessionID,
		State:     string(v1.TaskSessionStateRunning),
	}, nil
}

// launchRestoreWorkspace restores workspace access for a terminal-state session (COMPLETED, FAILED, CANCELLED).
// It creates a lightweight agentctl execution so the frontend can browse files, open terminals, and view git status.
func (s *Service) launchRestoreWorkspace(ctx context.Context, req *LaunchSessionRequest) (*LaunchSessionResponse, error) {
	if req.SessionID == "" {
		return nil, fmt.Errorf("session_id is required for workspace restore")
	}

	session, err := s.repo.GetTaskSession(ctx, req.SessionID)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}
	if session.TaskID != req.TaskID {
		return nil, fmt.Errorf("session does not belong to task")
	}
	if err := s.ensureTaskNotArchived(ctx, req.TaskID); err != nil {
		return nil, err
	}

	if err := s.retireStartupRecovery(ctx, req.TaskID, req.SessionID); err != nil {
		return nil, err
	}
	agentExecutionID, err := s.ensureRestoreWorkspaceExecutionReady(ctx, req.TaskID, req.SessionID)
	if err != nil {
		return nil, err
	}

	resp := &LaunchSessionResponse{
		Success:          true,
		TaskID:           req.TaskID,
		SessionID:        req.SessionID,
		AgentExecutionID: agentExecutionID,
		State:            string(session.State),
	}
	if len(session.Worktrees) > 0 {
		wt := session.Worktrees[0]
		if wt.WorktreePath != "" {
			resp.WorktreePath = &wt.WorktreePath
		}
		if wt.WorktreeBranch != "" {
			resp.WorktreeBranch = &wt.WorktreeBranch
		}
	}
	return resp, nil
}

func (s *Service) ensureRestoreWorkspaceExecutionReady(
	ctx context.Context,
	taskID, sessionID string,
) (string, error) {
	readyCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	retry := time.NewTicker(100 * time.Millisecond)
	defer retry.Stop()

	for {
		if err := s.ensureWorkspaceExecutionForRestore(readyCtx, taskID, sessionID); err != nil {
			return "", err
		}

		// An environment may already have an execution owned by another session.
		// Restoration succeeds only after this session has its own ready binding.
		executionID, err := s.agentManager.GetExecutionIDForSession(readyCtx, sessionID)
		if err != nil || strings.TrimSpace(executionID) == "" {
			if err := waitForRestoreWorkspaceRetry(readyCtx, retry.C); err != nil {
				return "", fmt.Errorf("workspace execution is not bound to the requested session: %w", err)
			}
			continue
		}
		if err := s.agentManager.WaitForAgentctlReady(readyCtx, sessionID); err != nil {
			if !errors.Is(err, executor.ErrAgentctlClientUnavailable) {
				return "", fmt.Errorf("workspace execution is not ready: %w", err)
			}
			if err := waitForRestoreWorkspaceRetry(readyCtx, retry.C); err != nil {
				return "", fmt.Errorf("workspace execution is not ready: %w", err)
			}
			continue
		}

		currentExecutionID, err := s.agentManager.GetExecutionIDForSession(readyCtx, sessionID)
		if err != nil || currentExecutionID != executionID {
			if err := waitForRestoreWorkspaceRetry(readyCtx, retry.C); err != nil {
				return "", fmt.Errorf("workspace execution binding did not stabilize: %w", err)
			}
			continue
		}
		return executionID, nil
	}
}

func (s *Service) ensureWorkspaceExecutionForRestore(ctx context.Context, taskID, sessionID string) error {
	err := s.agentManager.EnsureWorkspaceExecutionForSession(ctx, taskID, sessionID)
	if err == nil {
		return nil
	}
	if errors.Is(err, executor.ErrTaskCleanupActive) {
		return executor.ErrTaskArchived
	}
	var projectionErr *agentruntime.WorkspaceRecoveryProjectionError
	if errors.As(err, &projectionErr) {
		if projectionErr.PersistFailed {
			return errors.New("workspace recovery state could not be saved")
		}
		return &ManagedCloneRelocationRecoveryError{Stamp: projectionErr.Stamp, Stale: projectionErr.Stale}
	}
	return fmt.Errorf("failed to restore workspace: %w", err)
}

func waitForRestoreWorkspaceRetry(ctx context.Context, retry <-chan time.Time) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-retry:
		return nil
	}
}

// RecoverSessionOptions carries action-specific recovery authority.
type RecoverSessionOptions struct {
	IdempotencyKey string
	SettingsPolicy executor.ResumeSettingsPolicy
	ErrorStamp     string
	Origin         string
	// ManualAttempt marks a user's own recovery action, which may start one
	// turn during a provider wait.
	ManualAttempt          bool
	transientLaunchFailure *transientLaunchFailureIdentity
}

// RecoverSession handles user-initiated recovery after an agent CLI failure.
// action may request native resume, bounded context continuation, or explicit
// recovery from a managed-clone relocation requirement.
func (s *Service) RecoverSession(ctx context.Context, taskID, sessionID, action string, errorStamps ...string) (*LaunchSessionResponse, error) {
	return s.RecoverSessionWithSettingsPolicy(
		ctx, taskID, sessionID, action, executor.ResumeSettingsPolicyStrict, errorStamps...,
	)
}

// RecoverSessionWithSettingsPolicy admits a settings policy for one recovery attempt.
func (s *Service) RecoverSessionWithSettingsPolicy(
	ctx context.Context,
	taskID, sessionID, action string,
	settingsPolicy executor.ResumeSettingsPolicy,
	errorStamps ...string,
) (*LaunchSessionResponse, error) {
	options := RecoverSessionOptions{SettingsPolicy: settingsPolicy}
	if len(errorStamps) > 0 {
		options.ErrorStamp = errorStamps[0]
	}
	return s.RecoverSessionWithOptions(ctx, taskID, sessionID, action, options)
}

func (s *Service) RecoverSessionWithOptions(
	ctx context.Context,
	taskID, sessionID, action string,
	options RecoverSessionOptions,
) (_ *LaunchSessionResponse, recoverErr error) {
	undoAttempt := func() {}
	defer func() {
		if recoverErr != nil {
			undoAttempt()
		}
	}()
	if err := validateSessionRecoverySettingsPolicyAction(action, options.SettingsPolicy); err != nil {
		return nil, err
	}
	var session *models.TaskSession
	_, releaseTask, err := s.holdAuthorizedTask(ctx, taskID, func() (err error) {
		session, err = s.loadSessionForRecovery(ctx, taskID, sessionID, options.SettingsPolicy)
		return err
	})
	if err != nil {
		return nil, err
	}
	defer releaseTask()
	if options.transientLaunchFailure != nil {
		ctx = withTransientLaunchRetryContext(ctx, *options.transientLaunchFailure)
		if err := s.validateTransientLaunchFailure(ctx, taskID, sessionID, *options.transientLaunchFailure); err != nil {
			return nil, err
		}
	}
	if s.automationOwnsRetrySession(ctx, taskID, sessionID) {
		return nil, automation.ErrRetryLaunchUncertain
	}
	action, err = normalizeSessionRecoveryAction(ctx, sessionID, action, s.wasResumeAttempt)
	if err != nil {
		return nil, err
	}

	if action == recoveryActionResume || action == recoveryActionRuntimeRetry {
		response, handled, err := s.foregroundRemoteRecoveryLaunchResponse(ctx, taskID, session)
		if err != nil || handled {
			return response, err
		}
	}
	if action == recoveryActionResume {
		if response, handled, err := s.resumePrunedDelivery(ctx, session); handled || err != nil {
			if err != nil {
				s.logDeliveryRecoveryRefusal(ctx, sessionID, err, nil)
			}
			return response, err
		}
		if err := s.checkNativeResumeDeliveryBlock(ctx, taskID, sessionID); err != nil {
			s.logDeliveryRecoveryRefusal(ctx, sessionID, err, nil)
			return nil, err
		}
	}
	if action == recoveryActionRepairWorkspaceInventory && strings.TrimSpace(options.IdempotencyKey) == "" {
		return nil, models.ErrWorkspaceInventoryRecoveryInvalid
	}
	if response, statusErr := s.liveWorkspaceRecoveryResponse(ctx, taskID, sessionID, session); statusErr != nil {
		return nil, statusErr
	} else if response != nil {
		return response, nil
	}
	if action == recoveryActionResume && options.ManualAttempt && options.SettingsPolicy == "" &&
		startupRoundFromContext(ctx) == nil {
		resp, err := s.startRecoveryRound(ctx, taskID, sessionID, "", true, func(runCtx context.Context) (*LaunchSessionResponse, error) {
			return s.RecoverSessionWithOptions(runCtx, taskID, sessionID, action, options)
		})
		if err != nil || resp != nil {
			return resp, err
		}
	}
	if err := s.retireStartupRecovery(ctx, taskID, sessionID); err != nil {
		return nil, err
	}
	recoveryObservation, launchCtx, err := s.prepareSessionRecoveryLaunchContext(ctx, session, action, options.ErrorStamp)
	if err != nil {
		return nil, err
	}
	// Office owns autonomous run admission. An operator recovery action must
	// settle the canonical block and let the Office scheduler perform the next
	// launch, so budget, provenance, approval, checkout, and agent-status gates
	// remain authoritative. Calling ResumeTaskSessionWithOptions here would
	// bypass those gates and would also create a direct chat-style launch for a
	// run whose identity belongs to the scheduler.
	if action == "resume" || action == sessionRecoveryActionContinueFromHistory || action == "fresh_start" {
		isOfficeTask, officeErr := s.lookupOfficeTask(ctx, taskID)
		if officeErr != nil {
			return nil, fmt.Errorf("failed to determine office task status: %w", officeErr)
		}
		if isOfficeTask {
			return s.recoverOfficeSessionThroughScheduler(ctx, taskID, sessionID, action)
		}
		if options.ManualAttempt {
			undoAttempt = s.grantRecoveryAttempt(ctx, session)
		}
	}
	resumeOptions := executor.ResumeOptions{}
	resumeOptions.Origin = options.Origin
	var replacement journalReplacement
	if action == recoveryActionResume && options.ManualAttempt {
		replacement, err = s.damagedJournalReplacement(ctx, sessionID)
		if err != nil {
			return nil, err
		}
	}
	if options.transientLaunchFailure != nil {
		resumeOptions.TransientRetryAttemptID = options.transientLaunchFailure.attemptID
		resumeOptions.TransientRetryErrorStamp = options.transientLaunchFailure.errorStamp
		resumeOptions.TransientRetryUpdatedAt = options.transientLaunchFailure.updatedAt
	}
	var checkpoint *continuationCheckpoint
	var continuation executor.ContextContinuation
	var continuationBlocks []*models.SessionRecoveryBlock
	if action == recoveryActionContinueHistory {
		if _, active := s.historyContinuationInFlight.LoadOrStore(sessionID, struct{}{}); active {
			return nil, fmt.Errorf("%w: history continuation already in progress", ErrSessionRecoveryRequired)
		}
		defer s.historyContinuationInFlight.Delete(sessionID)
		session, err = s.loadSessionForRecovery(ctx, taskID, sessionID, options.SettingsPolicy)
		if err != nil {
			return nil, err
		}
		if response, err := s.recoverCommittedHistoryContinuation(ctx, session); err != nil || response != nil {
			return response, err
		}
		continuationBlocks, err = s.listHistoryContinuationBlocks(ctx, sessionID)
		if err != nil {
			return nil, err
		}
		if err := validateHistoryContinuationBlocks(continuationBlocks); err != nil {
			return nil, err
		}
		continuation, err = s.buildContextContinuationPrompt(ctx, taskID, sessionID)
		if err != nil {
			return nil, fmt.Errorf("failed to build context continuation: %w", err)
		}
		checkpoint, err = s.persistContinuationCheckpoint(ctx, taskID, sessionID, continuation, continuationBlocks)
		if err != nil {
			return nil, fmt.Errorf("failed to persist context continuation: %w", err)
		}
		resumeOptions = executor.ResumeOptions{
			ForceContextContinuation: true,
			ContinuationPrompt:       continuation.Prompt,
			DeferInitialPrompt:       true,
			RecoveryAction:           action,
			StartAgentSynchronously:  true,
		}
	}

	recoveryAdmission, releaseReplacement, err := s.preflightSessionRecovery(launchCtx, taskID, session, action)
	if releaseReplacement != nil {
		defer s.releaseRecoveryReplacement(context.WithoutCancel(ctx), releaseReplacement, taskID, sessionID)
	}
	if err != nil {
		if checkpoint != nil {
			if settleErr := s.finishContinuationCheckpoint(context.WithoutCancel(ctx), checkpoint, models.ContinuitySnapshotUncertain); settleErr != nil {
				err = errors.Join(err, settleErr)
			}
		}
		if errors.Is(err, recoveryoperation.ErrInProgress) {
			response, statusErr := s.liveWorkspaceRecoveryResponse(ctx, taskID, sessionID, session)
			if statusErr != nil {
				return nil, statusErr
			}
			if response != nil {
				return response, nil
			}
		}
		branchError := s.branchRecoveryError(launchCtx, taskID, sessionID, err)
		return nil, s.managedCloneRelocationPreflightError(ctx, session, action, recoveryObservation, branchError)
	}
	if recoveryAdmission != nil {
		defer func() { _ = recoveryAdmission.Release(context.WithoutCancel(ctx)) }()
		launchCtx = worktree.WithRecoveryAdmission(launchCtx, recoveryAdmission)
	}
	var initialSubmission *models.InitialPromptSubmission
	var initialRecoveryPlan *initialRecoveryPromptPlan
	if action == recoveryActionFreshStart {
		initialSubmission, err = s.initialSubmissionForFreshStart(launchCtx, taskID, session)
		if err != nil {
			return nil, err
		}
		initialRecoveryPlan, err = s.prepareInitialRecoveryPrompt(launchCtx, taskID, session, initialSubmission)
		if err != nil {
			return nil, err
		}
	}
	var initialPromptRecovery *initialRecoveryPrompt
	var initialPromptOverride *string
	if initialRecoveryPlan != nil {
		initialPromptRecovery = initialRecoveryPlan.receipt
		initialPromptOverride = initialRecoveryPlan.legacyOverride
		if initialRecoveryPlan.binding != nil {
			launchCtx = withCeilingEntryBinding(launchCtx, initialRecoveryPlan.binding)
			launchCtx = withCeilingEntryKind(launchCtx, models.CeilingLaunchResume)
			if err := s.validateClaimedCeilingBinding(launchCtx, taskID, initialRecoveryPlan.binding); err != nil {
				return nil, err
			}
		}
	}

	if err := s.applyRecoveryActionWithSettlement(launchCtx, recoveryAdmission, taskID, sessionID, action); err != nil {
		if checkpoint != nil {
			if settleErr := s.finishContinuationCheckpoint(context.WithoutCancel(ctx), checkpoint, models.ContinuitySnapshotUncertain); settleErr != nil {
				err = errors.Join(err, settleErr)
			}
		}
		return nil, normalizeRecoverSessionError(err)
	}

	continuationSucceeded := false
	if checkpoint != nil {
		claimed, claimErr := s.claimContextContinuationRoute(launchCtx, session)
		if claimErr != nil {
			settleErr := s.finishContinuationCheckpoint(context.WithoutCancel(ctx), checkpoint, models.ContinuitySnapshotUncertain)
			return nil, errors.Join(claimErr, settleErr)
		}
		if claimed || s.retainedContextContinuationRoute(launchCtx, session) {
			defer s.releaseAbandonedContextContinuationRoute(ctx, sessionID, session.RouteGeneration, &continuationSucceeded)
		}
	}

	launchRequest := &LaunchSessionRequest{
		TaskID:                           taskID,
		SessionID:                        sessionID,
		Intent:                           IntentResume,
		AllowBranchReplacement:           action == recoveryActionResumeNewBranch,
		AllowCompletedSessionResume:      action == recoveryActionResume,
		RepairWorkspaceInventory:         action == recoveryActionRepairWorkspaceInventory,
		WorkspaceInventoryIdempotencyKey: strings.TrimSpace(options.IdempotencyKey),
		SessionSettingsPolicy:            options.SettingsPolicy,
		Origin:                           options.Origin,
		transientLaunchFailure:           options.transientLaunchFailure,
		journalReplacement:               replacement,
		ForceContextContinuation:         resumeOptions.ForceContextContinuation,
		ContinuationPrompt:               resumeOptions.ContinuationPrompt,
		RecoveryAction:                   action,
		DeferRecoveryResolution:          checkpoint != nil || action == recoveryActionResume,
		InitialPromptSubmission:          initialSubmission,
		InitialPromptOverride:            initialPromptOverride,
		initialPromptRecovery:            initialPromptRecovery,
	}
	replacesDamaged := action == recoveryActionResume && options.ManualAttempt
	firstCtx := launchCtx
	if replacesDamaged && launchRequest.journalReplacement.recoveryID == "" {
		firstCtx = executor.WithDamagedJournalRetry(launchCtx)
	}
	resp, err := s.LaunchSession(firstCtx, launchRequest)
	if err != nil && replacesDamaged {
		resp, err = s.launchReplacingDamagedJournal(launchCtx, launchRequest, err)
	}
	if err == nil && action == recoveryActionResume {
		err = s.acknowledgeNativeResumeDelivery(launchCtx, sessionID)
	}
	if err != nil {
		if action == recoveryActionResume {
			s.logDeliveryRecoveryRefusal(launchCtx, sessionID, err, nil)
		}
		if recoveryAdmission != nil {
			if persistErr := recoveryAdmission.CompleteRecoveryResume(launchCtx, false, "resume_failed"); persistErr != nil {
				err = errors.Join(err, persistErr)
			}
		}
		return s.handleContinuationLaunchError(ctx, checkpoint, err)
	}
	if err := completeRecoveryResumeAfterLaunch(launchCtx, recoveryAdmission, resp); err != nil {
		if action == recoveryActionResume {
			s.logDeliveryRecoveryRefusal(launchCtx, sessionID, err, nil)
		}
		return nil, err
	}
	if checkpoint == nil {
		if action == recoveryActionResume {
			if err := s.resolveSessionRecoveryBlock(ctx, sessionID, action); err != nil {
				s.logDeliveryRecoveryRefusal(ctx, sessionID, err, nil)
				return nil, normalizeRecoverSessionError(err)
			}
		}
		return resp, nil
	}
	if resp == nil || !resp.Success || resp.AgentExecutionID == "" {
		return s.handleContinuationLaunchError(context.WithoutCancel(ctx), checkpoint, errors.New("history continuation has no replacement execution"))
	}
	checkpoint.candidateExecutionID = resp.AgentExecutionID
	if err := s.commitContinuationGeneration(ctx, checkpoint); err != nil {
		rollbackErr := s.rollbackContinuationCandidate(ctx, checkpoint)
		settleErr := s.finishContinuationCheckpoint(context.WithoutCancel(ctx), checkpoint, models.ContinuitySnapshotUncertain)
		if rollbackErr != nil {
			err = errors.Join(err, rollbackErr)
		}
		if settleErr != nil {
			err = errors.Join(err, settleErr)
		}
		return nil, normalizeRecoverSessionError(err)
	}
	for _, block := range continuationBlocks {
		block.ExpectedGeneration = checkpoint.expectedGen + 1
	}
	if err := s.dispatchHistoryContinuation(ctx, checkpoint, continuation.Prompt, continuationBlocks); err != nil {
		return nil, normalizeRecoverSessionError(err)
	}
	continuationSucceeded = true
	return resp, nil
}

func (s *Service) prepareSessionRecoveryLaunchContext(
	ctx context.Context,
	session *models.TaskSession,
	action, errorStamp string,
) (models.WorkspaceRecoveryErrorObservation, context.Context, error) {
	observation, err := s.captureWorkspaceRecoveryErrorObservation(ctx, session)
	if err != nil {
		return models.WorkspaceRecoveryErrorObservation{}, nil, err
	}
	launchCtx, err := s.prepareManagedCloneRelocationRecovery(ctx, session, action, []string{errorStamp})
	if err != nil {
		return models.WorkspaceRecoveryErrorObservation{}, nil, err
	}
	launchCtx = worktree.WithRecoveryLifecycleContext(launchCtx, s.recoveryLifecycleContext())
	launchCtx, _ = worktree.WithRecoveryInspectionWait(launchCtx, worktree.RecoveryInspectionWaitBudget)
	return observation, launchCtx, nil
}

func (s *Service) liveWorkspaceRecoveryResponse(
	ctx context.Context,
	taskID, sessionID string,
	session *models.TaskSession,
) (*LaunchSessionResponse, error) {
	if session == nil || session.TaskEnvironmentID == "" || s.workspaceRecoveryStatusReader == nil {
		return nil, nil
	}
	operation, runnerLive, err := s.workspaceRecoveryStatusReader.WorkspaceRecoveryProjection(ctx, session.TaskEnvironmentID)
	if err != nil {
		return nil, err
	}
	if !runnerLive {
		return nil, nil
	}
	return workspaceRecoveryInProgressResponse(taskID, sessionID, operation), nil
}

func completeRecoveryResumeAfterLaunch(
	ctx context.Context,
	admission *worktree.RecoveryAdmission,
	response *LaunchSessionResponse,
) error {
	if admission == nil {
		return nil
	}
	ready := response != nil && response.Success && response.State != ""
	reason := "resume_not_ready"
	if ready {
		reason = ""
	}
	return admission.CompleteRecoveryResume(ctx, ready, reason)
}

func (s *Service) applyRecoveryActionWithSettlement(
	ctx context.Context,
	admission *worktree.RecoveryAdmission,
	taskID, sessionID, action string,
) error {
	if identity, ok := transientLaunchFailureFromContext(ctx); ok {
		release := s.acquireSessionLifecycleLock(sessionID)
		defer release()
		if err := s.validateTransientLaunchFailure(ctx, taskID, sessionID, identity); err != nil {
			return err
		}
	}
	if err := s.applySessionRecoveryAction(ctx, sessionID, action); err != nil {
		if admission != nil {
			if persistErr := admission.CompleteRecoveryResume(ctx, false, "resume_action_failed"); persistErr != nil {
				return persistErr
			}
		}
		return err
	}
	return nil
}

func workspaceRecoveryInProgressResponse(
	taskID, sessionID string,
	operation *models.TaskEnvironmentRecoveryOperation,
) *LaunchSessionResponse {
	return &LaunchSessionResponse{
		Success: true, InProgress: true, TaskID: taskID, SessionID: sessionID,
		State:             "recovering",
		WorkspaceRecovery: taskdto.WorkspaceRecoveryFromOperation(operation, true),
	}
}

func (s *Service) preflightSessionRecovery(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
	action string,
) (*worktree.RecoveryAdmission, func(context.Context) error, error) {
	// Inventory repair must attest the original checkout before any filesystem
	// recovery can modify it. Its executor path validates inventory first.
	if action == recoveryActionRepairWorkspaceInventory {
		return nil, nil, nil
	}
	return s.executor.PreflightSessionWorktreeRecovery(
		ctx, taskID, session, action == recoveryActionResumeNewBranch,
	)
}

func (s *Service) releaseRecoveryReplacement(ctx context.Context, release func(context.Context) error, taskID, sessionID string) {
	if err := release(ctx); err != nil {
		s.logger.Warn("failed to release unused recovery replacement",
			zap.String("task_id", taskID), zap.String("session_id", sessionID), zap.Error(err))
	}
}

func (s *Service) loadSessionForRecovery(
	ctx context.Context,
	taskID, sessionID string,
	settingsPolicy executor.ResumeSettingsPolicy,
) (*models.TaskSession, error) {
	// Guard before the switch: "fresh_start" clears the resume token, so an
	// unauthorized call would mutate the session even if the launch failed.
	// Recovering a session resumes an agent turn: session.prompt.
	if err := s.authorizeSessionPrompt(ctx, sessionID); err != nil {
		return nil, err
	}
	if err := s.authorizeTask(ctx, taskID); err != nil {
		return nil, err
	}
	if err := s.ensureTaskNotArchived(ctx, taskID); err != nil {
		return nil, err
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session for recovery: %w", err)
	}
	if session == nil || session.TaskID != taskID {
		return nil, fmt.Errorf("session not found")
	}
	if settingsPolicy == executor.ResumeSettingsPolicyProviderRestored {
		if err := s.validateProviderRestoredRecoveryEligibility(ctx, taskID, session); err != nil {
			return nil, err
		}
	}
	return session, nil
}

func validateSessionRecoverySettingsPolicyAction(action string, policy executor.ResumeSettingsPolicy) error {
	switch policy {
	case executor.ResumeSettingsPolicyStrict:
		return nil
	case executor.ResumeSettingsPolicyProviderRestored:
		if action != recoveryActionResume {
			return fmt.Errorf("provider-restored settings policy requires the explicit resume action")
		}
		return nil
	default:
		return fmt.Errorf("unsupported session recovery settings policy: %q", policy)
	}
}

func (s *Service) validateProviderRestoredRecoveryEligibility(
	ctx context.Context,
	taskID string,
	session *models.TaskSession,
) error {
	if err := validateProviderRestoredSession(session, taskID); err != nil {
		return err
	}
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return fmt.Errorf("load task for provider-restored recovery: %w", err)
	}
	if task == nil || task.IsFromOffice {
		return fmt.Errorf("provider-restored recovery is only available for task sessions")
	}
	profileID, err := s.resolveProviderRestoredAuggieProfile(ctx, session)
	if err != nil {
		return err
	}
	return s.validateProviderRestoredSessionIdentity(ctx, session, profileID)
}

func validateProviderRestoredSession(session *models.TaskSession, taskID string) error {
	if session == nil || session.TaskID != taskID {
		return fmt.Errorf("session not found")
	}
	if session.State != models.TaskSessionStateFailed {
		return fmt.Errorf("provider-restored recovery requires a failed session")
	}
	if session.IsPassthrough {
		return fmt.Errorf("provider-restored recovery is not available for passthrough sessions")
	}
	return nil
}

func (s *Service) resolveProviderRestoredAuggieProfile(
	ctx context.Context,
	session *models.TaskSession,
) (string, error) {
	profileID := session.ExecutionProfileID
	if profileID == "" {
		profileID = session.AgentProfileID
	}
	if profileID == "" || s.agentManager == nil {
		return "", fmt.Errorf("provider-restored recovery requires a resolved Auggie profile")
	}
	profile, err := s.agentManager.ResolveAgentProfile(ctx, profileID)
	if err != nil {
		return "", fmt.Errorf("resolve profile for provider-restored recovery: %w", err)
	}
	if profile == nil || !strings.EqualFold(strings.TrimSpace(profile.AgentName), "auggie") ||
		profile.CLIPassthrough || !profile.NativeSessionResume {
		return "", fmt.Errorf("provider-restored recovery is only available for native Auggie ACP sessions")
	}
	return profileID, nil
}

func (s *Service) validateProviderRestoredSessionIdentity(
	ctx context.Context,
	session *models.TaskSession,
	profileID string,
) error {
	if sessionHasProviderSessionToken(session) {
		return nil
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, session.ID)
	if err != nil && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return fmt.Errorf("load provider session identity: %w", err)
	}
	if running != nil && running.ResumeToken != "" &&
		(running.ExecutionProfileID == "" || running.ExecutionProfileID == profileID) {
		return nil
	}
	return fmt.Errorf("provider-restored recovery requires an existing provider session identity")
}

func sessionHasProviderSessionToken(session *models.TaskSession) bool {
	if session == nil {
		return false
	}
	if strings.TrimSpace(session.DownstreamACPSessionID) != "" {
		return true
	}
	if session.Metadata == nil {
		return false
	}
	acp, ok := session.Metadata["acp"]
	if !ok {
		return false
	}
	switch value := acp.(type) {
	case map[string]interface{}:
		token, _ := value["session_id"].(string)
		return strings.TrimSpace(token) != ""
	case map[string]string:
		return strings.TrimSpace(value["session_id"]) != ""
	default:
		return false
	}
}

func normalizeSessionRecoveryAction(
	ctx context.Context,
	sessionID, action string,
	wasResumeAttempt func(context.Context, string) bool,
) (string, error) {
	if action == recoveryActionRuntimeRetry {
		if wasResumeAttempt(ctx, sessionID) {
			action = recoveryActionResume
		} else {
			action = recoveryActionFreshStart
		}
	}
	if action != recoveryActionResume && action != recoveryActionResumeNewBranch &&
		action != recoveryActionFreshStart && action != models.RecoveryActionRelocateAndResume &&
		action != recoveryActionRepairWorkspaceInventory && action != recoveryActionContinueHistory {
		return "", fmt.Errorf("invalid recovery action: %s", action)
	}
	return action, nil
}

func (s *Service) prepareManagedCloneRelocationRecovery(
	ctx context.Context,
	session *models.TaskSession,
	action string,
	errorStamps []string,
) (context.Context, error) {
	if action != models.RecoveryActionRelocateAndResume {
		return ctx, nil
	}
	stamp := ""
	if len(errorStamps) > 0 {
		stamp = errorStamps[0]
	}
	if !isManagedCloneRelocationAuthorized(session, session.TaskID, stamp) {
		return nil, &ManagedCloneRelocationRecoveryError{Stale: true}
	}
	ctx = worktree.WithManagedCloneRelocationErrorStamp(ctx, stamp)
	ctx = worktree.WithDirtyCloneRelocation(ctx)
	return worktree.WithManagedCloneRelocationAuthorization(ctx, func(checkCtx context.Context) error {
		current, err := s.repo.GetTaskSession(checkCtx, session.ID)
		if err != nil || !isManagedCloneRelocationAuthorized(current, session.TaskID, stamp) {
			return worktree.ErrManagedCloneRelocationAuthorizationStale
		}
		return nil
	}), nil
}

func isManagedCloneRelocationAuthorized(session *models.TaskSession, taskID, stamp string) bool {
	if session == nil || session.ID == "" || session.TaskID != taskID || stamp == "" ||
		(session.State != models.TaskSessionStateCancelled && session.State != models.TaskSessionStateFailed &&
			session.State != models.TaskSessionStateWaitingForInput) {
		return false
	}
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	return ok && !lastError.IsDismissed() &&
		lastError.Code == models.LaunchErrorCategoryManagedCloneRelocationRequired && lastError.MatchesStamp(stamp)
}

func (s *Service) managedCloneRelocationPreflightError(
	ctx context.Context,
	session *models.TaskSession,
	action string,
	observation models.WorkspaceRecoveryErrorObservation,
	preflightErr error,
) error {
	if errors.Is(preflightErr, worktree.ErrManagedCloneRelocationAuthorizationStale) {
		return &ManagedCloneRelocationRecoveryError{Stale: true}
	}
	var relocationRequired *worktree.ManagedCloneRelocationRequiredError
	if !errors.As(preflightErr, &relocationRequired) {
		return preflightErr
	}
	if action == models.RecoveryActionRelocateAndResume {
		return currentManagedCloneRelocationError(session)
	}
	if s.workspaceRecoveryErrorReporter == nil {
		return &ManagedCloneRelocationRecoveryError{Stale: true}
	}
	stamp, err := s.workspaceRecoveryErrorReporter.ReportManagedCloneRelocationRequired(ctx, observation)
	if err != nil {
		return errors.New("workspace recovery state could not be saved")
	}
	if stamp == "" {
		return &ManagedCloneRelocationRecoveryError{Stale: true}
	}
	return &ManagedCloneRelocationRecoveryError{Stamp: stamp}
}

func currentManagedCloneRelocationError(session *models.TaskSession) error {
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	if ok && !lastError.IsDismissed() && lastError.Code == models.LaunchErrorCategoryManagedCloneRelocationRequired {
		return &ManagedCloneRelocationRecoveryError{Stamp: lastError.Stamp()}
	}
	return &ManagedCloneRelocationRecoveryError{Stale: true}
}

func (s *Service) applySessionRecoveryAction(ctx context.Context, sessionID, action string) error {
	if action != recoveryActionFreshStart {
		return nil
	}
	if err := s.clearResumeToken(ctx, sessionID); err != nil {
		return fmt.Errorf("failed to clear resume token for fresh start: %w", err)
	}
	return nil
}

func (s *Service) captureWorkspaceRecoveryErrorObservation(
	ctx context.Context,
	session *models.TaskSession,
) (models.WorkspaceRecoveryErrorObservation, error) {
	if session == nil || session.ID == "" {
		return models.WorkspaceRecoveryErrorObservation{}, nil
	}
	observation := models.WorkspaceRecoveryErrorObservation{
		TaskID: session.TaskID, SessionID: session.ID, SessionState: session.State,
	}
	if current, ok := models.LoadLastAgentError(session.Metadata); ok {
		observation.ExpectedErrorStamp = current.Stamp()
	}
	environment, err := s.workspaceRecoveryObservationEnvironment(ctx, session)
	if err != nil {
		return models.WorkspaceRecoveryErrorObservation{}, err
	}
	if environment == nil {
		return observation, nil
	}
	observation.TaskEnvironmentID = environment.ID
	observation.EnvironmentOwnerTaskID = environment.TaskID
	observation.OwnershipGeneration = environment.OwnershipGeneration
	observation.SelectionSnapshot, err = s.workspaceRecoverySelectionSnapshot(ctx, session, environment)
	if err != nil {
		return models.WorkspaceRecoveryErrorObservation{}, err
	}
	observation.AgentExecutionID, err = s.workspaceRecoveryExecutionID(ctx, session.ID)
	if err != nil {
		return models.WorkspaceRecoveryErrorObservation{}, err
	}
	return observation, nil
}

func (s *Service) workspaceRecoveryObservationEnvironment(
	ctx context.Context,
	session *models.TaskSession,
) (*models.TaskEnvironment, error) {
	var environment *models.TaskEnvironment
	var err error
	if session.TaskEnvironmentID != "" {
		environment, err = s.repo.GetTaskEnvironment(ctx, session.TaskEnvironmentID)
	} else {
		environment, err = s.repo.GetTaskEnvironmentByTaskID(ctx, session.TaskID)
	}
	if err != nil {
		if errors.Is(err, taskrepo.ErrTaskEnvironmentNotFound) {
			return nil, nil
		}
		return nil, errors.New("workspace recovery state could not be read")
	}
	return environment, nil
}

func (s *Service) workspaceRecoverySelectionSnapshot(
	ctx context.Context,
	session *models.TaskSession,
	environment *models.TaskEnvironment,
) (models.WorkspaceRecoverySelectionSnapshot, error) {
	if environment.ExecutorType != string(models.ExecutorTypeWorktree) {
		return models.WorkspaceRecoverySelectionSnapshot{}, nil
	}
	repositoryReader, ok := s.repo.(interface {
		GetRepository(context.Context, string) (*models.Repository, error)
	})
	var readRepository func(string) (*models.Repository, error)
	if ok {
		readRepository = func(repositoryID string) (*models.Repository, error) {
			return repositoryReader.GetRepository(ctx, repositoryID)
		}
	}
	snapshot, err := models.CaptureWorkspaceRecoverySelectionSnapshot(session, environment, readRepository)
	if err != nil {
		return models.WorkspaceRecoverySelectionSnapshot{}, errors.New("workspace recovery repository inventory could not be read")
	}
	return snapshot, nil
}

func (s *Service) workspaceRecoveryExecutionID(ctx context.Context, sessionID string) (string, error) {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, sessionID)
	if errors.Is(err, models.ErrExecutorRunningNotFound) {
		return "", nil
	}
	if err != nil {
		return "", errors.New("workspace recovery state could not be read")
	}
	if running == nil {
		return "", nil
	}
	return running.AgentExecutionID, nil
}

func (s *Service) handleContinuationLaunchError(
	ctx context.Context,
	checkpoint *continuationCheckpoint,
	err error,
) (*LaunchSessionResponse, error) {
	if checkpoint == nil {
		return nil, normalizeRecoverSessionError(err)
	}
	settleErr := s.finishContinuationCheckpoint(ctx, checkpoint, models.ContinuitySnapshotUncertain)
	if settleErr != nil {
		err = errors.Join(err, settleErr)
	}
	return nil, normalizeRecoverSessionError(err)
}

// recoverOfficeSessionThroughScheduler resolves an operator-owned recovery
// block without launching the session in the chat/orchestrator path. The
// resolved block is observed by Office's next scheduler tick, which releases
// the original run and repeats its normal admission gates before calling the
// Office task starter. Missing blocks remain an error: a scheduler-owned
// session must never be turned into an untracked manual launch.
func (s *Service) recoverOfficeSessionThroughScheduler(
	ctx context.Context,
	taskID, sessionID, action string,
) (*LaunchSessionResponse, error) {
	// Validate the task/session binding before mutating the recovery block. A
	// scheduler handoff must never authorize a block and then fail while
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load Office session for recovery authorization: %w", err)
	}
	if session == nil || session.TaskID != taskID {
		return nil, ErrTaskSessionPairMismatch
	}
	if err := s.checkSessionRecoveryBlock(ctx, sessionID); err == nil {
		return nil, errOfficeTaskResumeRequiresScheduler
	} else {
		var required *sessionRecoveryRequiredError
		if !errors.As(err, &required) {
			return nil, err
		}
	}
	if action == "fresh_start" {
		if err := s.clearResumeToken(ctx, sessionID); err != nil {
			return nil, fmt.Errorf("failed to clear resume token for Office fresh start: %w", err)
		}
	}
	if err := s.resolveSessionRecoveryBlock(ctx, sessionID, action); err != nil {
		return nil, normalizeRecoverSessionError(err)
	}
	return &LaunchSessionResponse{
		Success:   true,
		TaskID:    taskID,
		SessionID: sessionID,
		State:     string(session.State),
	}, nil
}

// buildContextContinuationPrompt composes canonical Kandev data for the
// explicit recovery path that starts a new native conversation. Native resume
// remains the default; this prompt is only created after the operator selects
// continue_from_history.
func (s *Service) buildContextContinuationPrompt(ctx context.Context, taskID, sessionID string) (executor.ContextContinuation, error) {
	task, err := s.repo.GetTask(ctx, taskID)
	if err != nil {
		return executor.ContextContinuation{}, fmt.Errorf("load task: %w", err)
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return executor.ContextContinuation{}, fmt.Errorf("load session: %w", err)
	}
	if session == nil || session.TaskID != taskID {
		return executor.ContextContinuation{}, ErrTaskSessionPairMismatch
	}
	messages, err := s.repo.ListMessages(ctx, sessionID)
	if err != nil {
		return executor.ContextContinuation{}, fmt.Errorf("load session history: %w", err)
	}
	plan, err := s.repo.GetTaskPlan(ctx, taskID)
	if err != nil {
		return executor.ContextContinuation{}, fmt.Errorf("load task plan: %w", err)
	}
	planText := ""
	if plan != nil {
		planText = strings.TrimSpace(strings.Join([]string{plan.Title, plan.Content}, "\n"))
	}
	return executor.BuildContextContinuation(
		task.Description,
		planText,
		session.WorkspacePath,
		messages,
	), nil
}

func (s *Service) persistContinuationCheckpoint(
	ctx context.Context,
	taskID, sessionID string,
	continuation executor.ContextContinuation,
	blocks []*models.SessionRecoveryBlock,
) (*continuationCheckpoint, error) {
	store, ok := s.repo.(historyContinuationStore)
	if !ok {
		return nil, errors.New("continuation checkpoint store is unavailable")
	}
	session, err := s.repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("load session for checkpoint: %w", err)
	}
	if session == nil || session.TaskID != taskID {
		return nil, ErrTaskSessionPairMismatch
	}
	incarnationID := session.QueueIncarnationID
	if incarnationID == "" {
		incarnationID = session.ID
	}
	var expectedGeneration int64
	var predecessorNativeID string
	current, err := store.GetCurrentHarnessSessionGeneration(ctx, session.ID, incarnationID)
	if err == nil && current != nil {
		expectedGeneration = current.Generation
		predecessorNativeID = current.NativeSessionID
	} else if err != nil && !errors.Is(err, models.ErrTaskSessionNotFound) {
		return nil, fmt.Errorf("load current harness generation: %w", err)
	}
	now := time.Now().UTC()
	attemptID := uuid.NewString()
	if err := store.CreateRestoreAttempt(ctx, &models.RestoreAttempt{
		ID:                 attemptID,
		SessionID:          session.ID,
		IncarnationID:      incarnationID,
		ExpectedGeneration: expectedGeneration,
		Action:             sessionRecoveryActionContinueFromHistory,
		Outcome:            "blocked",
		Reason:             "native_state_missing",
		TargetWorkspace:    session.WorkspacePath,
		Authorized:         true,
		CreatedAt:          now,
	}); err != nil {
		return nil, err
	}
	snapshotID := uuid.NewString()
	submissionID := normalizeDeliverySubmissionID(uuid.NewString())
	if err := store.CreateContinuationSnapshot(ctx, &models.ContinuationSnapshot{
		ID:               snapshotID,
		AttemptID:        attemptID,
		SessionID:        session.ID,
		TargetGeneration: expectedGeneration + 1,
		SubmissionID:     submissionID,
		SourceMessageID:  continuation.SourceMessageID,
		Content:          continuation.Prompt,
		ByteCount:        continuation.ByteCount,
		OmittedMessages:  continuation.OmittedMessages,
		Truncated:        continuation.Truncated,
		ContentHash:      continuation.ContentHash,
		Status:           models.ContinuitySnapshotPrepared,
		CreatedAt:        now,
		AuthorizedBlocks: append([]*models.SessionRecoveryBlock{}, blocks...),
	}); err != nil {
		return nil, err
	}
	if continuation.Truncated {
		agentruntime.RecordRestoreContextTruncated(session.AgentProfileID)
	}
	return &continuationCheckpoint{
		store:                store,
		taskID:               taskID,
		attemptID:            attemptID,
		snapshotID:           snapshotID,
		submissionID:         submissionID,
		sessionID:            session.ID,
		incarnationID:        incarnationID,
		expectedGen:          expectedGeneration,
		predecessorNativeID:  predecessorNativeID,
		workspace:            session.WorkspacePath,
		previousState:        session.State,
		previousErrorMessage: session.ErrorMessage,
	}, nil
}

// rollbackContinuationCandidate releases the promptless replacement created
// while preparing an explicit context continuation. The candidate execution
// is not yet a committed harness generation, so a failed generation CAS must
// not leave it live or overwrite a concurrent successor's state.
func (s *Service) rollbackContinuationCandidate(ctx context.Context, checkpoint *continuationCheckpoint) error {
	if checkpoint == nil || checkpoint.candidateExecutionID == "" {
		return nil
	}
	running, err := s.loadContinuationCandidate(ctx, checkpoint)
	if err != nil {
		return err
	}
	if running == nil || running.AgentExecutionID != checkpoint.candidateExecutionID {
		// A different execution already owns the session. Never clean it up or
		// roll its state back while settling a stale continuation candidate.
		return nil
	}
	if err := s.cleanupContinuationCandidate(ctx, checkpoint, running); err != nil {
		return err
	}
	return s.restoreContinuationSessionState(ctx, checkpoint)
}

func (s *Service) loadContinuationCandidate(ctx context.Context, checkpoint *continuationCheckpoint) (*models.ExecutorRunning, error) {
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, checkpoint.sessionID)
	if err != nil && !errors.Is(err, models.ErrExecutorRunningNotFound) {
		return nil, fmt.Errorf("load continuation candidate execution: %w", err)
	}
	return running, nil
}

func (s *Service) cleanupContinuationCandidate(ctx context.Context, checkpoint *continuationCheckpoint, running *models.ExecutorRunning) error {
	if cleaner, ok := s.agentManager.(executionIdentityCleaner); ok {
		if err := cleaner.CleanupStaleExecutionBySessionIDIfCurrent(
			ctx,
			checkpoint.sessionID,
			checkpoint.candidateExecutionID,
			running.UpdatedAt,
		); err != nil {
			return fmt.Errorf("cleanup continuation candidate: %w", err)
		}
	} else if err := s.agentManager.CleanupStaleExecutionBySessionID(ctx, checkpoint.sessionID); err != nil {
		return fmt.Errorf("cleanup continuation candidate: %w", err)
	}
	return nil
}

func (s *Service) restoreContinuationSessionState(ctx context.Context, checkpoint *continuationCheckpoint) error {
	// Cleanup is identity-fenced above. Re-read before restoring state so a
	// successor that won the session after cleanup is never overwritten.
	currentRunning, runningErr := s.repo.GetExecutorRunningBySessionID(ctx, checkpoint.sessionID)
	if runningErr == nil && currentRunning != nil && currentRunning.AgentExecutionID != checkpoint.candidateExecutionID {
		return nil
	}
	if runningErr != nil && !errors.Is(runningErr, models.ErrExecutorRunningNotFound) {
		return fmt.Errorf("re-read continuation execution after cleanup: %w", runningErr)
	}
	currentSession, err := s.repo.GetTaskSession(ctx, checkpoint.sessionID)
	if err != nil {
		return fmt.Errorf("load session after continuation cleanup: %w", err)
	}
	if currentSession == nil || isTerminalSessionState(currentSession.State) {
		return nil
	}
	if currentSession.State == checkpoint.previousState {
		return nil
	}
	changed, _, err := s.repo.UpdateTaskSessionStateIfCurrent(
		ctx,
		checkpoint.sessionID,
		currentSession.State,
		checkpoint.previousState,
		checkpoint.previousErrorMessage,
	)
	if err != nil {
		return fmt.Errorf("restore session state after continuation cleanup: %w", err)
	}
	if !changed {
		return nil
	}
	return nil
}

func (s *Service) commitContinuationGeneration(ctx context.Context, checkpoint *continuationCheckpoint) error {
	if checkpoint == nil || checkpoint.store == nil {
		return nil
	}
	now := time.Now().UTC()
	acpSessionID := s.currentACPSessionID(checkpoint.sessionID)
	if acpSessionID == "" || acpSessionID == checkpoint.predecessorNativeID {
		return errors.New("continuation candidate has no replacement native session identity")
	}
	running, err := s.repo.GetExecutorRunningBySessionID(ctx, checkpoint.sessionID)
	if err != nil {
		return err
	}
	if running == nil || running.TaskID != checkpoint.taskID || running.AgentExecutionID != checkpoint.candidateExecutionID ||
		(running.ResumeToken != "" && running.ResumeToken != acpSessionID) {
		return errors.New("continuation candidate execution changed")
	}
	committed, err := checkpoint.store.CommitHarnessSessionGenerationForExecution(ctx, &models.HarnessSessionGeneration{
		SessionID:                     checkpoint.sessionID,
		IncarnationID:                 checkpoint.incarnationID,
		Generation:                    checkpoint.expectedGen + 1,
		PredecessorGeneration:         checkpoint.expectedGen,
		NativeSessionID:               acpSessionID,
		OriginalWorkspace:             checkpoint.workspace,
		CurrentWorkspace:              checkpoint.workspace,
		HistoryContinuationSnapshotID: checkpoint.snapshotID,
		CreationReason:                historyContinuationOutcome,
		CreatedAt:                     now,
		CommittedAt:                   now,
	}, checkpoint.expectedGen, checkpoint.taskID, checkpoint.candidateExecutionID)
	if err != nil || !committed {
		if err != nil {
			return fmt.Errorf("commit continuation generation: %w", err)
		}
		return errors.New("commit continuation generation: stale generation")
	}
	checkpoint.nativeID = acpSessionID
	return nil
}

func (s *Service) finishContinuationCheckpoint(ctx context.Context, checkpoint *continuationCheckpoint, status string) error {
	if checkpoint == nil || checkpoint.store == nil {
		return nil
	}
	now := time.Now().UTC()
	var resultErr error
	if err := checkpoint.store.CompleteContinuationSnapshot(ctx, checkpoint.snapshotID, status, now); err != nil {
		resultErr = errors.Join(resultErr, fmt.Errorf("settle continuation snapshot: %w", err))
	}
	attemptOutcome := "blocked"
	metricOutcome := "blocked"
	if status == models.ContinuitySnapshotConsumed {
		attemptOutcome = historyContinuationOutcome
		metricOutcome = historyContinuationOutcome
	}
	if err := checkpoint.store.CompleteRestoreAttempt(ctx, checkpoint.attemptID, attemptOutcome, now); err != nil {
		resultErr = errors.Join(resultErr, fmt.Errorf("settle restore attempt: %w", err))
	}
	if resultErr == nil {
		agentruntime.RecordRestoreAttempt(metricOutcome, "native_state_missing", "")
	}
	return resultErr
}

// normalizeRecoverSessionError maps a missing-profile resume failure to a
// user-actionable message.
func normalizeRecoverSessionError(err error) error {
	if err == nil {
		return nil
	}
	if isMissingProfileResumeError(err) {
		return fmt.Errorf("the agent profile used by this session was deleted; start a new session and choose an available agent profile: %w", err)
	}
	return err
}

// isMissingProfileResumeError reports whether the error indicates the
// session's agent profile no longer exists.
func isMissingProfileResumeError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "failed to resolve agent profile") ||
		strings.Contains(msg, "agent profile not found")
}

// executionToLaunchResponse converts a TaskExecution to a LaunchSessionResponse.
func executionToLaunchResponse(taskID string, exec *executor.TaskExecution) *LaunchSessionResponse {
	if exec == nil {
		return &LaunchSessionResponse{
			Success: true,
			TaskID:  taskID,
		}
	}
	resp := &LaunchSessionResponse{
		Success:                           true,
		TaskID:                            taskID,
		SessionID:                         exec.SessionID,
		AgentExecutionID:                  exec.AgentExecutionID,
		AgentProfileID:                    exec.AgentProfileID,
		State:                             string(exec.SessionState),
		WorkspaceInventoryRecoveryReceipt: exec.WorkspaceInventoryRecoveryReceipt,
	}
	if exec.WorktreePath != "" {
		resp.WorktreePath = &exec.WorktreePath
	}
	if exec.WorktreeBranch != "" {
		resp.WorktreeBranch = &exec.WorktreeBranch
	}
	return resp
}
