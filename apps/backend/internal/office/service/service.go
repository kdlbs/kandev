// Package service provides business logic for the office domain.
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/office/configloader"
	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/shared"
	runsservice "github.com/kandev/kandev/internal/runs/service"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"

	"go.uber.org/zap"
)

func isValidPathComponent(s string) bool {
	return s != "" && !strings.Contains(s, "/") && !strings.Contains(s, "\\") && !strings.Contains(s, "..")
}

// TaskStarter launches agent sessions on behalf of the office scheduler.
// Implemented by the orchestrator service; the office package depends only
// on this interface to avoid a direct import of the orchestrator package.
type TaskStarter interface {
	// StartTask starts agent execution for a task, creating a new session.
	StartTask(ctx context.Context, taskID string, agentProfileID string, executorID string,
		executorProfileID string, priority string, prompt string, workflowStepID string,
		planMode bool, attachments []v1.MessageAttachment) error
}

// TaskStarterWithEnv optionally carries launch-scoped env vars to the agent runtime.
type TaskStarterWithEnv interface {
	StartTaskWithEnv(ctx context.Context, taskID string, agentProfileID string, executorID string,
		executorProfileID string, priority string, prompt string, workflowStepID string,
		planMode bool, attachments []v1.MessageAttachment, env map[string]string) error
}

// TaskStarterWithLaunchContext optionally carries the complete Office launch
// context into the agent runtime, including per-run skill additions.
type TaskStarterWithLaunchContext interface {
	StartTaskWithLaunchContext(ctx context.Context, taskID string, agentProfileID string, launch LaunchContext) error
}

// TaskStarterWithSession optionally returns the id of the agent session
// a direct (non-routed) launch created, so the caller can persist it on
// the run row (AC-OFFICE-LOOP-LIVENESS-002.7). A starter that does not
// implement this leaves the run's session id empty, counted as a
// without-session launch.
type TaskStarterWithSession interface {
	StartTaskWithEnvReturningSession(ctx context.Context, taskID string, agentProfileID string, executorID string,
		executorProfileID string, priority string, prompt string, workflowStepID string,
		planMode bool, attachments []v1.MessageAttachment, env map[string]string) (sessionID string, err error)
}

// TaskStarterWithLaunchContextSession combines TaskStarterWithLaunchContext
// and TaskStarterWithSession: a starter satisfying this carries the full
// launch context (skills included) AND returns the launched session id in
// the same call, so neither capability has to be dropped for the other.
// AC-OFFICE-LOOP-LIVENESS-002.7 requires the session id unconditionally, on
// every direct launch, regardless of whether that launch also carries
// per-run skill additions — the production adapter must satisfy this
// rather than TaskStarterWithLaunchContext alone.
type TaskStarterWithLaunchContextSession interface {
	StartTaskWithLaunchContextReturningSession(ctx context.Context, taskID string, agentProfileID string,
		launch LaunchContext) (sessionID string, err error)
}

// RunSessionLaunch is the durable identity returned by a run-owned runtime
// launch. SessionID is the Office run-session ID, not a task_sessions row.
type RunSessionLaunch struct {
	SessionID          string
	ExecutionID        string
	ExecutionProfileID string
	Adapter            string
	Model              string
	ACPSessionID       string
}

// RunSessionLauncher starts a run-owned execution without creating a task or
// task session. A route is optional; when present it is the concrete provider
// selection chosen by the routing dispatcher.
type RunSessionLauncher interface {
	StartRunSession(ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance,
		launch LaunchContext, route *RouteOverride) (RunSessionLaunch, error)
}

type RunSessionReconciler interface {
	ReconcileRunSessions(ctx context.Context) error
}

// ReconcileRunSessions delegates startup recovery to the backend runtime
// composition when taskless sessions are enabled.
func (s *Service) ReconcileRunSessions(ctx context.Context) error {
	reconciler, ok := s.runSessionLauncher.(RunSessionReconciler)
	if !ok {
		return nil
	}
	return reconciler.ReconcileRunSessions(ctx)
}

// SessionRecoveryBlockReader exposes the task-owned recovery record to Office
// after an autonomous launch fails. Office keeps only a durable run reference;
// the task repository remains authoritative for block identity and settlement.
type SessionRecoveryBlockReader interface {
	GetOpenSessionRecoveryBlock(context.Context, string) (*taskmodels.SessionRecoveryBlock, error)
}

// SessionRecoveryBlockLookup reads a block by stable identity so the Office
// scheduler can distinguish an unresolved block from an explicitly settled
// one after a restart.
type SessionRecoveryBlockLookup interface {
	GetSessionRecoveryBlock(context.Context, string) (*taskmodels.SessionRecoveryBlock, error)
}

// RunClaimSessionEvidence describes a task session that may belong to the
// current run claim. A turn started after the claim is durable launch evidence.
type RunClaimSessionEvidence struct {
	SessionID             string
	TurnStartedAfterClaim bool
}

// RunClaimSessionProbe finds task sessions relevant to a claimed run and checks
// runtime liveness without hiding probe errors. Recovery treats errors as
// uncertain and leaves the claim alone.
type RunClaimSessionProbe interface {
	FindTaskSessionsForClaim(
		ctx context.Context, taskID, agentProfileID, persistedSessionID string, claimedAt time.Time,
	) ([]RunClaimSessionEvidence, error)
	ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error)
}

// LaunchContext mirrors scheduler.LaunchContext so the office.service
// package can carry the Office-built launch context (prompt, env,
// workflow step, attachments, plan-mode, profile) into the routing
// dispatcher without importing the scheduler package directly.
//
// The scheduler.RoutingDispatcher implementation translates this to
// the scheduler-side LaunchContext when calling StartTaskWithRoute.
type LaunchContext struct {
	ExecutorID        string
	ExecutorProfileID string
	Priority          string
	// CausingRunID is the immutable Office run that initiated this task-owned
	// execution. It is carried through lifecycle events for transition records.
	CausingRunID string
	// SessionPrepared binds the Office run to the prepared task session before
	// the orchestrator can send its first prompt. It is optional for legacy
	// launchers that do not expose a prepared-session boundary.
	SessionPrepared      func(context.Context, string) error
	Prompt               string
	WorkflowStepID       string
	PlanMode             bool
	Attachments          []v1.MessageAttachment
	Env                  map[string]string
	ProfileID            string
	AdditionalSkillSlugs []string
	// TargetSessionID pins this wake to the exact session the sender admitted.
	// Empty keeps the normal task/agent session selection.
	TargetSessionID string
}

// RouteOverride carries the provider-specific execution selection into either
// the task starter or the run-session launcher.
type RouteOverride struct {
	ExecutionProfileID string
	ProviderID         string
	Model              string
	Tier               string
	Mode               string
	Flags              []string
	Env                map[string]string
}

// RoutingDispatcher is the seam the office scheduler integration uses to
// hand a run off to the provider-routing dispatcher. Implemented by the
// scheduler.SchedulerService when routing is wired. A nil dispatcher
// keeps the legacy concrete-profile path identical to today.
type RoutingDispatcher interface {
	// DispatchWithRouting attempts the configured providers in order.
	// Returns launched=true when a real launch succeeded; launched=false
	// with err=nil means routing is disabled (caller falls through to
	// the legacy launch path) OR the run was parked (caller treats as
	// handled — no failure escalation).
	DispatchWithRouting(ctx context.Context, run *runsmodels.Run,
		agent *models.AgentInstance, launch LaunchContext) (launched bool, parked bool, err error)
	// HandlePostStartFailure classifies a streaming/tool failure for a
	// run that was launched via routing. Returns handled=true when the
	// routing path requeued the run (caller should NOT escalate).
	HandlePostStartFailure(ctx context.Context, run *runsmodels.Run,
		agent *models.AgentInstance, errorMessage string,
		providerError *streams.ProviderError) (handled bool, err error)
	// MarkRunSuccessHealth flips a successful run's resolved provider /
	// model / tier scopes back to healthy.
	MarkRunSuccessHealth(ctx context.Context, run *runsmodels.Run,
		agent *models.AgentInstance)
}

// AgentTokenMinter creates per-run agent API tokens for Office runtime calls.
type AgentTokenMinter interface {
	MintRuntimeJWT(agentInstanceID, taskID, workspaceID, runID, sessionID, capabilities string) (string, error)
}

// TaskCanceller stops active agent execution for a task.
type TaskCanceller interface {
	CancelTaskExecution(ctx context.Context, taskID string, reason string, force bool) error
}

// RunExecutionStopper stops a run-owned shared-runtime execution by its
// durable execution identity. Workspace deletion uses this exact identity
// before removing the Office rows that make the process attributable.
type RunExecutionStopper interface {
	Stop(ctx context.Context, executionID string, reason string) error
}

// TaskWorkspaceService owns workspace/task rows outside the office schema.
type TaskWorkspaceService interface {
	GetWorkspace(ctx context.Context, id string) (*taskmodels.Workspace, error)
	ListWorkspaces(ctx context.Context) ([]*taskmodels.Workspace, error)
	DeleteWorkspace(ctx context.Context, id string) error
	ListTasksByWorkspace(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig bool) ([]*taskmodels.Task, int, error)
	DeleteTask(ctx context.Context, id string) error
	GetLastAgentMessage(ctx context.Context, sessionID string) (string, error)
	GetLastAgentMessageForTurn(ctx context.Context, turnID string) (string, error)
}

// TaskTreeDeleter removes one task through the task lifecycle coordinator.
// The callback is invoked with cascade=false because DeleteWorkspace enumerates
// every task and must not delete a sibling twice through a parent cascade.
type TaskTreeDeleter func(ctx context.Context, taskID string) error

// WorkspaceGroupCleaner removes Kandev-owned materialized task workspaces
// before the office repository deletes the rows holding their cleanup handles.
type WorkspaceGroupCleaner interface {
	CleanupWorkspaceGroups(ctx context.Context, workspaceID string) error
}

// ConfigSyncCleaner removes config sync's ownership rows for a workspace
// before DeleteWorkspace wipes the office repository (which owns every
// entity config sync manages). office_config_sync_configs and
// office_config_sync_manifest carry no FK/cascade onto the workspace row —
// see the "Workspace deletion side tables" convention — so without this a
// deleted workspace's poller keeps running and can resurrect entities into
// it. This is not the release-semantics unlink path: the entities themselves
// are being deleted by this same workspace teardown, so there is nothing to
// release them back to. PurgeForWorkspaceDeletion returns the per-workspace
// lock still held, via the returned unlock func: the caller must defer it
// until the rest of this workspace's data has been deleted, so an in-flight
// sync run queued behind the lock cannot write config sync rows back in
// after teardown completes. A non-nil error returns a nil unlock func with
// the lock already released. Implemented by *configsync.Service; declared
// locally so this package stays configsync-free.
type ConfigSyncCleaner interface {
	PurgeForWorkspaceDeletion(ctx context.Context, workspaceID string) (unlock func(), err error)
}

// TaskStarterFunc adapts a function to the TaskStarter interface.
// Useful for wrapping callers whose StartTask returns additional values.
type TaskStarterFunc func(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment) error

// StartTask implements TaskStarter.
func (f TaskStarterFunc) StartTask(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment) error {
	return f(ctx, taskID, agentProfileID, executorID, executorProfileID,
		priority, prompt, workflowStepID, planMode, attachments)
}

// TaskStarterWithEnvFunc adapts a function to TaskStarterWithEnv.
type TaskStarterWithEnvFunc func(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string) error

// StartTask implements TaskStarter.
func (f TaskStarterWithEnvFunc) StartTask(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment) error {
	return f(ctx, taskID, agentProfileID, executorID, executorProfileID,
		priority, prompt, workflowStepID, planMode, attachments, nil)
}

// StartTaskWithEnv implements TaskStarterWithEnv.
func (f TaskStarterWithEnvFunc) StartTaskWithEnv(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string) error {
	return f(ctx, taskID, agentProfileID, executorID, executorProfileID,
		priority, prompt, workflowStepID, planMode, attachments, env)
}

// TaskStarterWithLaunchContextFunc adapts a complete launch-context function
// to the TaskStarter interfaces used by the Office scheduler.
type TaskStarterWithLaunchContextFunc func(ctx context.Context, taskID, agentProfileID string, launch LaunchContext) error

// StartTask implements TaskStarter.
func (f TaskStarterWithLaunchContextFunc) StartTask(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment) error {
	return f(ctx, taskID, agentProfileID, LaunchContext{
		ExecutorID:        executorID,
		ExecutorProfileID: executorProfileID,
		Priority:          priority,
		Prompt:            prompt,
		WorkflowStepID:    workflowStepID,
		PlanMode:          planMode,
		Attachments:       attachments,
	})
}

// StartTaskWithEnv implements TaskStarterWithEnv.
func (f TaskStarterWithLaunchContextFunc) StartTaskWithEnv(ctx context.Context, taskID, agentProfileID, executorID,
	executorProfileID string, priority string, prompt, workflowStepID string,
	planMode bool, attachments []v1.MessageAttachment, env map[string]string) error {
	return f(ctx, taskID, agentProfileID, LaunchContext{
		ExecutorID:        executorID,
		ExecutorProfileID: executorProfileID,
		Priority:          priority,
		Prompt:            prompt,
		WorkflowStepID:    workflowStepID,
		PlanMode:          planMode,
		Attachments:       attachments,
		Env:               env,
	})
}

// StartTaskWithLaunchContext implements TaskStarterWithLaunchContext.
func (f TaskStarterWithLaunchContextFunc) StartTaskWithLaunchContext(ctx context.Context, taskID, agentProfileID string, launch LaunchContext) error {
	return f(ctx, taskID, agentProfileID, launch)
}

// WorkspaceCreator creates a DB workspace row for kanban compatibility.
// Implemented by the task service or its repository.
type WorkspaceCreator interface {
	CreateWorkspace(ctx context.Context, name, description string) error
	// FindWorkspaceIDByName returns the kanban workspace UUID for a given name.
	// Returns empty string if not found.
	FindWorkspaceIDByName(ctx context.Context, name string) (string, error)
}

// TaskCreator creates a task in the kanban system.
// Implemented by the task service; the office package depends only on this
// interface to avoid a direct import of the task package.
type TaskCreator interface {
	CreateOfficeTask(ctx context.Context, workspaceID, projectID, assigneeAgentID, title, description string) (taskID string, err error)
	// CreateOfficeTaskAsAgent's metadata carries the task-boundary causation
	// carrier set (AC-OFFICE-RUN-CAUSATION-001.18) when the caller resolved
	// one; nil when there is none to persist (e.g. no causing run).
	// relations carries the blocker and workspace-mode fields the runtime
	// already validated; the zero value declares nothing.
	CreateOfficeTaskAsAgent(
		ctx context.Context, workspaceID, projectID, assigneeAgentID, title, description string,
		metadata map[string]interface{}, relations shared.AgentTaskRelations,
	) (taskID string, err error)
}

// SubtaskCreator creates child tasks in the kanban system.
// Implemented by the production task adapter; optional in older tests.
//
// metadata carries the task-boundary causation carrier
// (AC-OFFICE-RUN-CAUSATION-001.5/.18) when the caller resolved one; nil
// for a caller with nothing to carry.
type SubtaskCreator interface {
	CreateOfficeSubtask(
		ctx context.Context, parentTaskID, assigneeAgentID, title, description string,
		metadata map[string]interface{}, relations shared.AgentTaskRelations,
	) (taskID string, err error)
}

// TaskPRLink is the minimal projection of a github_task_prs row needed to
// build a per-child summary. The office package keeps this typed-but-tiny
// shape rather than importing internal/github so the dep graph stays
// acyclic.
type TaskPRLink struct {
	URL    string
	Title  string
	Number int
	State  string
}

// TaskPRLister returns the PR associations for a given task id, keyed by
// task. Implemented by the github store; the office package depends only
// on this narrow interface so it can stay github-package-free.
//
// When unset on the office service, child summaries omit PRLinks — the
// engine payload simply carries empty PRLinks slices, which the engine
// dispatch path handles cleanly.
type TaskPRLister interface {
	ListTaskPRsByTaskIDs(ctx context.Context, taskIDs []string) (map[string][]TaskPRLink, error)
}

// DeferredAssignmentQueue is the scheduler-owned queue seam used when a
// deferred assignment is replayed. The scheduler owns the assignment wake
// rate gate; the office service owns the deferred row and its lifecycle.
type DeferredAssignmentQueue interface {
	QueueDeferredAssignment(ctx context.Context, assignment models.DeferredAssignment) error
}

// ServiceOptions holds all dependencies for the office Service constructor.
// Required fields: Repo and Logger. All other fields are optional and may be
// set to nil/zero to disable the corresponding feature.
type ServiceOptions struct {
	Repo                    *sqlite.Repository
	Logger                  *logger.Logger
	CfgLoader               *configloader.ConfigLoader
	CfgWriter               *configloader.FileWriter
	GitManager              *configloader.GitManager
	EventBus                bus.EventBus
	TaskStarter             TaskStarter
	TaskCanceller           TaskCanceller
	RunExecutionStopper     RunExecutionStopper
	TaskWorkspace           TaskWorkspaceService
	TaskTreeDeleter         TaskTreeDeleter
	WorkspaceGroupCleaner   WorkspaceGroupCleaner
	TaskCreator             TaskCreator
	WorkspaceCreator        WorkspaceCreator
	AgentTypeResolver       AgentTypeResolver
	ProjectSkillDirResolver ProjectSkillDirResolver
	TaskPRs                 TaskPRLister
	APIBaseURL              string
	AgentctlBinaryPath      string
}

// Service provides office business logic.
type Service struct {
	repo                    *sqlite.Repository
	cfgLoader               *configloader.ConfigLoader
	cfgWriter               *configloader.FileWriter
	gitManager              *configloader.GitManager
	logger                  *logger.Logger
	eb                      bus.EventBus
	relay                   *ChannelRelay
	agentTypeResolver       AgentTypeResolver
	projectSkillDirResolver ProjectSkillDirResolver
	taskStarter             TaskStarter
	runSessionLauncher      RunSessionLauncher
	runClaimSessionProbe    RunClaimSessionProbe
	runStopper              RunExecutionStopper
	runPermissions          RunPermissionResolver
	permissionRetryDelays   []time.Duration
	routingDispatcher       RoutingDispatcher
	taskCanceller           TaskCanceller
	taskWorkspace           TaskWorkspaceService
	taskTreeDeleter         TaskTreeDeleter
	workspaceGroupCleaner   WorkspaceGroupCleaner
	configSyncCleaner       ConfigSyncCleaner
	taskCreator             TaskCreator
	taskStateWriter         shared.TaskStateWriter
	taskStateBatchWriter    shared.TaskStateBatchWriter
	taskStateChangeEvents   shared.TaskStateChangePublisher
	workspaceCreator        WorkspaceCreator
	taskPRs                 TaskPRLister
	agentTokenMinter        AgentTokenMinter
	runsService             *runsservice.Service
	apiBaseURL              string
	agentctlBinaryPath      string
	syncHandlers            bool // when true, event handlers run synchronously (for tests)
	handoffCompletionPolicy HandoffCompletionPolicy

	// Phase 4 (ADR-0004): engine-driven run queuing. When set, the four
	// event subscribers (comment_created, blockers_resolved,
	// children_completed, approval_resolved) route through the workflow
	// engine. There is no legacy fallback path — if the engine cannot
	// evaluate the trigger (no session yet) the trigger is dropped with
	// a debug log.
	engineDispatcher shared.WorkflowEngineDispatcher

	// pricingLookup resolves per-model pricing for the cost subscriber's
	// Layer B fallback (models.dev). Optional — nil means Layer B always
	// misses and rows get cost_subcents=0 + estimated=true.
	pricingLookup shared.PricingLookup

	// budgetChecker evaluates budget policies. Wired to the
	// costs.CostService at startup; nil in tests that don't exercise
	// the budget pathways. Both CheckBudget and CheckPreExecutionBudget
	// delegate to it.
	budgetChecker BudgetEvaluator

	// routineRunSyncer closes out a heavy routine run when its linked
	// task reaches a terminal step. Wired to the routines.RoutineService
	// at startup; nil in tests that don't exercise routines.
	routineRunSyncer      RoutineRunSyncer
	routineRunStateReader RoutineRunTaskStateReader

	// pauseGate is the workspace-pause read used to block run queuing
	// (QueueRun) and finalize processing terminally (see
	// scheduler_integration.go). Optional — nil means the kill switch
	// gate is not wired (older tests, transitional deployments).
	pauseGate               shared.PauseGate
	officeGate              shared.OfficeAppGate
	deferredAssignmentQueue DeferredAssignmentQueue
	wakeupRequestDispatcher WakeupRequestDispatcher

	// workflowStepGetter resolves a task's current workflow step so
	// task_assigned wakes (queueTaskAssignedRun, the unstarted-task
	// recovery sweep) can be gated to steps that actually auto-start an
	// agent. Optional — nil fails open (see shared.IsAssignmentWakeEligible).
	workflowStepGetter shared.AssignmentStepGetter

	// agentErrorVerdict defers a task run's terminal failure until the
	// failed session's verdict is recorded. See agent_error_session_verdict.go.
	agentErrorVerdict agentErrorVerdictState

	usageRetryMu     sync.Mutex
	usageRetryTimer  *time.Timer
	usageRetryWG     sync.WaitGroup
	usageDeliveryMu  sync.Mutex
	usageRetryClosed bool
	usageRetryDelay  time.Duration
}

// RoutineRunSyncer is the surface the office service needs from the
// routines feature to close out a routine run once its linked task
// finishes. Implemented by *routines.RoutineService.SyncRunStatus —
// declared here so tests can supply fakes without pulling the routines
// package. terminalStatus is "done" or "cancelled".
type RoutineRunSyncer interface {
	SyncRunStatus(ctx context.Context, taskID, terminalStatus string) error
}

// WakeupRequestDispatcher is the claim-time merge and delivery owner for
// durable agent wakeup requests. The office service keeps only this narrow
// seam so it can replay queued blocker alerts without owning run dispatch.
type WakeupRequestDispatcher interface {
	Dispatch(ctx context.Context, requestID string) error
}

// SetWakeupRequestDispatcher wires the shared wakeup dispatcher used for
// durable blocker failure alerts and their resume/recovery replay.
func (s *Service) SetWakeupRequestDispatcher(d WakeupRequestDispatcher) {
	s.wakeupRequestDispatcher = d
}

// RoutineRunTaskStateReader reads the task's current state before a terminal
// event is allowed to close its linked routine run.
type RoutineRunTaskStateReader interface {
	GetTask(ctx context.Context, taskID string) (*taskmodels.Task, error)
}

// SetRoutineRunSyncer wires the routines.RoutineService (or a test fake)
// used to close out a heavy routine run when its linked task reaches a
// terminal step. Without this wired, a heavy routine's run stays in
// task_created until routines.activeRunMaxAge lets a later fire through.
func (s *Service) SetRoutineRunSyncer(r RoutineRunSyncer) { s.routineRunSyncer = r }

// SetRoutineRunTaskStateReader wires the task repository used to verify that
// a terminal state event still matches the task's current state.
func (s *Service) SetRoutineRunTaskStateReader(r RoutineRunTaskStateReader) {
	s.routineRunStateReader = r
}

// BudgetEvaluator is the surface the office service needs from the
// costs feature for budget evaluation. Implemented by
// *costs.CostService.EvaluateBudget — declared here so tests can supply
// fakes without pulling the costs package.
type BudgetEvaluator interface {
	CheckPreExecutionBudget(ctx context.Context, agentInstanceID, projectID, workspaceID string) (bool, string, error)
	// EvaluateBudget runs the post-event budget check (alerts, agent
	// pause). The office service discards the per-policy results; the
	// costs package is responsible for any side effects.
	EvaluateBudget(ctx context.Context, workspaceID, agentInstanceID, projectID string) error

	// EvaluatePreLaunch and EvaluateDefaultCeiling back the pre-launch
	// admission gates of REQ-OFFICE-BUDGET-001/-003/-006
	// (internal/office/service/budget_admission.go). Unlike
	// CheckPreExecutionBudget/EvaluateBudget above, neither has a
	// nil-evaluator fallback: "no evaluator wired" is its own admission gate
	// (AC-OFFICE-BUDGET-001.5/.6), decided by the caller before either method
	// is invoked, never a fail-open default inside it.
	EvaluatePreLaunch(
		ctx context.Context,
		workspaceID, agentInstanceID, projectID string,
		hasProject bool,
		provenance shared.RunProvenance,
		at time.Time,
	) (models.PreLaunchResult, error)
	EvaluateDefaultCeiling(ctx context.Context, workspaceID string, at time.Time) (models.PreLaunchPolicyResult, error)
}

// SetBudgetChecker wires the costs.CostService (or a test fake) as the
// budget evaluator. Without this wired, CheckBudget and
// CheckPreExecutionBudget treat all runs as unrestricted.
func (s *Service) SetBudgetChecker(b BudgetEvaluator) { s.budgetChecker = b }

// SetPricingLookup wires the models.dev pricing lookup.
func (s *Service) SetPricingLookup(p shared.PricingLookup) { s.pricingLookup = p }

// SetPauseGate wires the workspace-pause read used by QueueRun and run
// processing to enforce the operator kill switch. Optional — when nil,
// neither gate is enforced.
func (s *Service) SetPauseGate(g shared.PauseGate) { s.pauseGate = g }

// SetWorkflowStepGetter wires the workflow step lookup used to gate
// task_assigned wakes to steps that auto-start an agent. Left nil, the
// gate fails open (see shared.IsAssignmentWakeEligible).
func (s *Service) SetWorkflowStepGetter(g shared.AssignmentStepGetter) { s.workflowStepGetter = g }

// SetAgentTokenMinter wires the runtime token minter after feature services are constructed.
func (s *Service) SetAgentTokenMinter(minter AgentTokenMinter) {
	s.agentTokenMinter = minter
}

// SetRunSessionLauncher wires the shared-runtime adapter for taskless Office
// runs. Keeping this optional preserves isolated service tests and keeps the
// scheduler fail-closed when startup composition is incomplete.
func (s *Service) SetRunSessionLauncher(launcher RunSessionLauncher) {
	s.runSessionLauncher = launcher
}

// SetRunClaimSessionProbe wires the task-session/runtime check used by stale
// claim recovery. Leaving it nil fails closed for task-bound claims.
func (s *Service) SetRunClaimSessionProbe(probe RunClaimSessionProbe) {
	s.runClaimSessionProbe = probe
}

// RunSessionLauncherHandle returns the shared-runtime taskless launch seam so
// the provider-routing scheduler can use the same implementation.
func (s *Service) RunSessionLauncherHandle() RunSessionLauncher {
	return s.runSessionLauncher
}

// SetRoutingDispatcher wires the provider-routing dispatcher (the office
// scheduler.SchedulerService). When nil, the legacy concrete-profile
// launch path runs unchanged.
func (s *Service) SetRoutingDispatcher(rd RoutingDispatcher) {
	s.routingDispatcher = rd
}

// RoutingDispatcherHandle returns the wired routing dispatcher, if any.
// Exposed so the AgentFailed / AgentCompleted subscribers can call
// post-start hooks without a separate handle.
func (s *Service) RoutingDispatcherHandle() RoutingDispatcher {
	return s.routingDispatcher
}

// SetRunsService wires the new internal/runs/service so office.QueueRun
// can delegate the insert + publish + signal to the runs queue
// service. Optional: when nil, office.QueueRun falls back to the
// in-package implementation that writes through the office repo.
func (s *Service) SetRunsService(runs *runsservice.Service) {
	s.runsService = runs
}

// SetDeferredAssignmentQueue wires the scheduler-owned queue seam used by
// deferred assignment replay. Keeping this optional preserves isolated
// service tests and the defensive task-boundary fallback used during startup
// composition.
func (s *Service) SetDeferredAssignmentQueue(q DeferredAssignmentQueue) {
	s.deferredAssignmentQueue = q
}

// CancelTaskExecution delegates to the configured TaskCanceller (the
// orchestrator). Returns an error if no canceller is configured.
// Exposed on Service so callers (e.g. the dashboard reactivity pipeline)
// can hard-cancel tasks without holding a separate reference.
func (s *Service) CancelTaskExecution(ctx context.Context, taskID, reason string, force bool) error {
	if s.taskCanceller == nil {
		return fmt.Errorf("task canceller not configured")
	}
	return s.taskCanceller.CancelTaskExecution(ctx, taskID, reason, force)
}

// SetSyncHandlers makes event handlers run synchronously instead of in
// goroutines. Call before RegisterEventSubscribers in tests that assert
// handler effects immediately after Publish.
func (s *Service) SetSyncHandlers(sync bool) {
	s.syncHandlers = sync
}

// NewService creates a new office service. All dependencies are provided via
// ServiceOptions for compile-time completeness; only Repo and Logger are required.
func NewService(opts ServiceOptions) *Service {
	log := opts.Logger.WithFields(zap.String("component", "office-service"))
	if opts.TaskStarter == nil {
		log.Warn("office service constructed without a TaskStarter; " +
			"task-bound runs the scheduler claims will fail immediately " +
			"instead of launching an agent")
	}
	svc := &Service{
		repo:                    opts.Repo,
		logger:                  log,
		cfgLoader:               opts.CfgLoader,
		cfgWriter:               opts.CfgWriter,
		gitManager:              opts.GitManager,
		eb:                      opts.EventBus,
		taskStarter:             opts.TaskStarter,
		taskCanceller:           opts.TaskCanceller,
		runStopper:              opts.RunExecutionStopper,
		taskWorkspace:           opts.TaskWorkspace,
		taskTreeDeleter:         opts.TaskTreeDeleter,
		workspaceGroupCleaner:   opts.WorkspaceGroupCleaner,
		taskCreator:             opts.TaskCreator,
		workspaceCreator:        opts.WorkspaceCreator,
		taskPRs:                 opts.TaskPRs,
		agentTypeResolver:       opts.AgentTypeResolver,
		projectSkillDirResolver: opts.ProjectSkillDirResolver,
		apiBaseURL:              opts.APIBaseURL,
		agentctlBinaryPath:      opts.AgentctlBinaryPath,
	}
	svc.relay = NewChannelRelay(svc)
	return svc
}

// SetRunExecutionStopper wires the shared runtime stop seam used by
// workspace deletion for taskless Office sessions.
func (s *Service) SetRunExecutionStopper(stopper RunExecutionStopper) {
	s.runStopper = stopper
}

// SetWorkspaceGroupCleaner wires the handoff cleanup service after startup
// constructs the shared HandoffService instance.
func (s *Service) SetWorkspaceGroupCleaner(cleaner WorkspaceGroupCleaner) {
	s.workspaceGroupCleaner = cleaner
}

// SetTaskTreeDeleter wires the lifecycle coordinator used by permanent
// workspace deletion. Without it, the legacy task-row delete fallback remains
// available for isolated tests and older composition roots.
func (s *Service) SetTaskTreeDeleter(deleter TaskTreeDeleter) {
	s.taskTreeDeleter = deleter
}

// SetTaskStateWriter wires the task repository that owns transactional state
// changes and completion guards.
func (s *Service) SetTaskStateWriter(writer shared.TaskStateWriter) {
	s.taskStateWriter = writer
}

// SetTaskStateBatchWriter wires the task repository batch used by tree
// cancellation.
func (s *Service) SetTaskStateBatchWriter(writer shared.TaskStateBatchWriter) {
	s.taskStateBatchWriter = writer
}

// SetTaskStateChangePublisher wires canonical publication for Office tree
// state transitions.
func (s *Service) SetTaskStateChangePublisher(publisher shared.TaskStateChangePublisher) {
	s.taskStateChangeEvents = publisher
}

// SetConfigSyncCleaner wires the config sync service after startup
// constructs it, mirroring SetWorkspaceGroupCleaner.
func (s *Service) SetConfigSyncCleaner(cleaner ConfigSyncCleaner) {
	s.configSyncCleaner = cleaner
}

// SetAgentctlBinaryPath overrides the host path to the agentctl binary.
// Prefer passing AgentctlBinaryPath via ServiceOptions. This setter exists
// for cases where the path must be updated after construction (e.g. tests).
func (s *Service) SetAgentctlBinaryPath(path string) {
	s.agentctlBinaryPath = path
}

// GitManager returns the git manager (may be nil).
func (s *Service) GitManager() *configloader.GitManager {
	return s.gitManager
}

// ConfigLoader returns the filesystem config loader (may be nil).
func (s *Service) ConfigLoader() *configloader.ConfigLoader {
	return s.cfgLoader
}

// ConfigWriter returns the filesystem config writer (may be nil).
func (s *Service) ConfigWriter() *configloader.FileWriter {
	return s.cfgWriter
}

// defaultWorkspaceName is used for ConfigLoader lookups when we only have a
// DB workspace ID. Most single-user installs have one workspace named "default".
const defaultWorkspaceName = "default"

// Agent instance methods (CRUD + validation + status transitions) are in agents.go.

// -- Task creation --

// CreateOfficeTaskAsAgent checks can_create_tasks for the given caller before
// delegating to the TaskCreator. Passing callerAgentID="" skips the check
// (for internal/admin callers).
//
// causingRunID names the run this task creation happened inside (empty
// when there is none, e.g. an internal/admin caller). When set, it is
// resolved into the task-boundary causation carrier set
// (AC-OFFICE-RUN-CAUSATION-001.5/.18) and persisted on the new task's
// metadata. An unreadable causingRunID is not a task-creation failure —
// the carrier is dropped and the task is still created; a run later
// queued because of it simply finds no carrier and roots as usual
// (AC-OFFICE-RUN-CAUSATION-001.10's per-value fallback already covers an
// absent carrier).
func (s *Service) CreateOfficeTaskAsAgent(
	ctx context.Context, callerAgentID, workspaceID, projectID, assigneeAgentID, title, description string,
	causingRunID string, relations shared.AgentTaskRelations,
) (string, error) {
	if err := s.requireTaskCreatePermission(ctx, callerAgentID); err != nil {
		return "", err
	}
	if s.taskCreator == nil {
		return "", fmt.Errorf("task creator not configured")
	}
	var metadata map[string]interface{}
	if causingRunID != "" {
		if run, err := s.repo.GetRun(ctx, causingRunID); err == nil {
			metadata = carrierMetadataFromRunForAgent(run, callerAgentID)
		}
	}
	return s.taskCreator.CreateOfficeTaskAsAgent(ctx, workspaceID, projectID, assigneeAgentID, title, description, metadata, relations)
}

// CreateOfficeSubtaskAsAgent checks can_create_tasks for the caller before
// creating a child task under parentTaskID.
//
// causingRunID names the run this subtask creation happened inside (empty
// when there is none). Resolved into the task-boundary causation carrier
// set exactly like CreateOfficeTaskAsAgent's root-task path
// (AC-OFFICE-RUN-CAUSATION-001.5/.18): an agent creating a subtask through
// a runtime action is an Office trigger the same as creating a root task.
func (s *Service) CreateOfficeSubtaskAsAgent(
	ctx context.Context, callerAgentID, parentTaskID, assigneeAgentID, title, description string,
	causingRunID string, relations shared.AgentTaskRelations,
) (string, error) {
	if err := s.requireTaskCreatePermission(ctx, callerAgentID); err != nil {
		return "", err
	}
	if s.taskCreator == nil {
		return "", fmt.Errorf("task creator not configured")
	}
	creator, ok := s.taskCreator.(SubtaskCreator)
	if !ok {
		return "", fmt.Errorf("subtask creator not configured")
	}
	var metadata map[string]interface{}
	if causingRunID != "" {
		if run, err := s.repo.GetRun(ctx, causingRunID); err == nil {
			metadata = carrierMetadataFromRunForAgent(run, callerAgentID)
		}
	}
	return creator.CreateOfficeSubtask(ctx, parentTaskID, assigneeAgentID, title, description, metadata, relations)
}

// GetTaskWorkspaceID returns the workspace that owns a task for runtime scope validation.
func (s *Service) GetTaskWorkspaceID(ctx context.Context, taskID string) (string, error) {
	recipient, err := s.repo.AgentChatRecipient(ctx, taskID)
	if err != nil || recipient != "" {
		return "", err
	}
	return s.repo.GetTaskWorkspaceID(ctx, taskID)
}

// GetTaskProjectID returns the project assigned to a task for runtime scope validation.
func (s *Service) GetTaskProjectID(ctx context.Context, taskID string) (string, error) {
	return s.repo.GetTaskProjectID(ctx, taskID)
}

func (s *Service) requireTaskCreatePermission(ctx context.Context, callerAgentID string) error {
	if callerAgentID == "" {
		return nil
	}
	agent, err := s.repo.GetAgentInstance(ctx, callerAgentID)
	if err != nil {
		return fmt.Errorf("resolve caller: %w", err)
	}
	perms := shared.ResolvePermissions(shared.AgentRole(agent.Role), agent.Permissions)
	if !shared.HasPermission(perms, shared.PermCanCreateTasks) {
		return shared.ErrForbidden
	}
	return nil
}

// -- Skills --

// CreateSkill creates a new skill in the DB.
func (s *Service) CreateSkill(ctx context.Context, skill *models.Skill) error {
	if skill.SourceType == "" {
		skill.SourceType = SkillSourceTypeInline
	}
	if skill.FileInventory == "" {
		skill.FileInventory = "[]"
	}
	prepareServiceSkillPackageMetadata(skill)
	if err := s.repo.CreateSkill(ctx, skill); err != nil {
		return fmt.Errorf("create skill: %w", err)
	}
	return nil
}

// GetSkill returns a skill by ID.
func (s *Service) GetSkill(ctx context.Context, id string) (*models.Skill, error) {
	return s.GetSkillFromConfig(ctx, id)
}

// ListSkills returns all skills for a workspace.
func (s *Service) ListSkills(ctx context.Context, wsID string) ([]*models.Skill, error) {
	return s.ListSkillsFromConfig(ctx, wsID)
}

// UpdateSkill updates a skill in the DB.
func (s *Service) UpdateSkill(ctx context.Context, skill *models.Skill) error {
	prepareServiceSkillPackageMetadata(skill)
	if err := s.repo.UpdateSkill(ctx, skill); err != nil {
		return fmt.Errorf("update skill: %w", err)
	}
	return nil
}

func prepareServiceSkillPackageMetadata(skill *models.Skill) {
	if skill.Version == "" {
		skill.Version = "1"
	}
	if skill.ApprovalState == "" {
		skill.ApprovalState = "approved"
	}
	skill.ContentHash = models.SkillPackageContentHash(
		skill.Content, skill.FileInventory, skill.SourceLocator,
	)
}

// DeleteSkill deletes a skill from the DB.
func (s *Service) DeleteSkill(ctx context.Context, id string) error {
	skill, err := s.GetSkillFromConfig(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteSkill(ctx, skill.ID); err != nil {
		return fmt.Errorf("delete skill: %w", err)
	}
	return nil
}

// -- Projects --

// CreateProject validates and creates a new project in the DB.
func (s *Service) CreateProject(ctx context.Context, project *models.Project) error {
	if err := s.validateProject(project); err != nil {
		return err
	}
	if project.Status == "" {
		project.Status = models.ProjectStatusActive
	}
	if project.Repositories == "" {
		project.Repositories = "[]"
	}
	if project.ExecutorConfig == "" {
		project.ExecutorConfig = "{}"
	}
	if err := s.repo.CreateProject(ctx, project); err != nil {
		return fmt.Errorf("create project: %w", err)
	}
	s.logger.Info("project created",
		zap.String("project_id", project.ID),
		zap.String("name", project.Name))
	return nil
}

// GetProject returns a project by ID.
func (s *Service) GetProject(ctx context.Context, id string) (*models.Project, error) {
	return s.GetProjectFromConfig(ctx, id)
}

// ListProjects returns all projects for a workspace.
func (s *Service) ListProjects(ctx context.Context, wsID string) ([]*models.Project, error) {
	return s.ListProjectsFromConfig(ctx, wsID)
}

// ListProjectsWithCounts returns all projects with aggregated task counts.
func (s *Service) ListProjectsWithCounts(ctx context.Context, wsID string) ([]*models.ProjectWithCounts, error) {
	return s.ListProjectsWithCountsFromConfig(ctx, wsID)
}

// UpdateProject validates and updates a project in the DB.
func (s *Service) UpdateProject(ctx context.Context, project *models.Project) error {
	if err := s.validateProject(project); err != nil {
		return err
	}
	if err := s.repo.UpdateProject(ctx, project); err != nil {
		return fmt.Errorf("update project: %w", err)
	}
	s.logger.Info("project updated",
		zap.String("project_id", project.ID),
		zap.String("name", project.Name))
	return nil
}

// DeleteProject deletes a project from the DB.
func (s *Service) DeleteProject(ctx context.Context, id string) error {
	project, err := s.GetProjectFromConfig(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteProject(ctx, project.ID); err != nil {
		return fmt.Errorf("delete project: %w", err)
	}
	return nil
}

func (s *Service) validateProject(project *models.Project) error {
	if project.Name == "" {
		return fmt.Errorf("project name is required")
	}
	if project.WorkspaceID == "" {
		return fmt.Errorf("workspace ID is required")
	}
	if project.Status != "" && !models.ValidProjectStatuses[project.Status] {
		return fmt.Errorf("invalid project status: %s", project.Status)
	}
	return validateRepositories(project.Repositories)
}

func validateRepositories(reposJSON string) error {
	if reposJSON == "" || reposJSON == "[]" {
		return nil
	}
	var repos []string
	if err := json.Unmarshal([]byte(reposJSON), &repos); err != nil {
		return fmt.Errorf("repositories must be a JSON array of strings: %w", err)
	}
	for _, repo := range repos {
		if strings.TrimSpace(repo) == "" {
			return fmt.Errorf("repository entry must not be empty")
		}
	}
	return nil
}

// -- Costs --

// ListCostEvents returns cost events for a workspace.
func (s *Service) ListCostEvents(ctx context.Context, wsID string) ([]*models.CostEvent, error) {
	return s.repo.ListCostEvents(ctx, wsID)
}

// GetCostsByAgent returns costs grouped by agent.
func (s *Service) GetCostsByAgent(ctx context.Context, wsID string) ([]*models.CostBreakdown, error) {
	return s.repo.GetCostsByAgent(ctx, wsID)
}

// GetCostsByProject returns costs grouped by project.
func (s *Service) GetCostsByProject(ctx context.Context, wsID string) ([]*models.CostBreakdown, error) {
	return s.repo.GetCostsByProject(ctx, wsID)
}

// GetCostsByModel returns costs grouped by model.
func (s *Service) GetCostsByModel(ctx context.Context, wsID string) ([]*models.CostBreakdown, error) {
	return s.repo.GetCostsByModel(ctx, wsID)
}

// -- Budgets --

// CheckPreExecutionBudget delegates to the wired BudgetEvaluator (the
// costs.CostService). Returns (true, "", nil) when no evaluator is
// configured so tests and feature-light deployments don't block runs.
func (s *Service) CheckPreExecutionBudget(
	ctx context.Context, agentInstanceID, projectID, workspaceID string,
) (bool, string, error) {
	if s.budgetChecker == nil {
		return true, "", nil
	}
	return s.budgetChecker.CheckPreExecutionBudget(ctx, agentInstanceID, projectID, workspaceID)
}

// CheckBudget delegates to the wired BudgetEvaluator. The post-event
// subscriber path uses this to fire alerts and pause agents when a
// policy is exceeded after a cost event lands. No-op when no evaluator
// is configured.
func (s *Service) CheckBudget(ctx context.Context, workspaceID, agentInstanceID, projectID string) error {
	if s.budgetChecker == nil {
		return nil
	}
	return s.budgetChecker.EvaluateBudget(ctx, workspaceID, agentInstanceID, projectID)
}

// errBudgetEvaluatorNotConfigured is returned by EvaluatePreLaunch and
// EvaluateDefaultCeiling when no BudgetEvaluator is wired. Unlike
// CheckBudget's no-op, both calls always need a real disposition -- there
// is no zero-value PreLaunchResult/PreLaunchPolicyResult that means
// anything -- so a nil budgetChecker is a distinguishable error rather than
// a silent no-op. Safe today only because admitRun's gate 2
// (budget_admission.go) already checks budgetChecker == nil before either
// is ever called; this guard is what keeps a future caller that skips gate
// 2 from a nil-pointer dereference instead.
var errBudgetEvaluatorNotConfigured = errors.New("office: no budget evaluator configured")

// EvaluatePreLaunch delegates to the wired BudgetEvaluator for the
// pre-launch admission gates (budget_admission.go). Callers must check
// gate 2 (evaluator presence, s.budgetChecker == nil) themselves before
// calling this — see the BudgetEvaluator doc comment above.
func (s *Service) EvaluatePreLaunch(
	ctx context.Context,
	workspaceID, agentInstanceID, projectID string,
	hasProject bool,
	provenance shared.RunProvenance,
	at time.Time,
) (models.PreLaunchResult, error) {
	if s.budgetChecker == nil {
		return models.PreLaunchResult{}, errBudgetEvaluatorNotConfigured
	}
	return s.budgetChecker.EvaluatePreLaunch(ctx, workspaceID, agentInstanceID, projectID, hasProject, provenance, at)
}

// EvaluateDefaultCeiling delegates to the wired BudgetEvaluator for gate 5
// of budget_admission.go. See EvaluatePreLaunch above for the nil-evaluator
// caveat.
func (s *Service) EvaluateDefaultCeiling(
	ctx context.Context, workspaceID string, at time.Time,
) (models.PreLaunchPolicyResult, error) {
	if s.budgetChecker == nil {
		return models.PreLaunchPolicyResult{}, errBudgetEvaluatorNotConfigured
	}
	return s.budgetChecker.EvaluateDefaultCeiling(ctx, workspaceID, at)
}

// CreateBudgetPolicy creates a new budget policy.
func (s *Service) CreateBudgetPolicy(ctx context.Context, policy *models.BudgetPolicy) error {
	return s.repo.CreateBudgetPolicy(ctx, policy)
}

// ListBudgetPolicies returns all budget policies for a workspace.
func (s *Service) ListBudgetPolicies(ctx context.Context, wsID string) ([]*models.BudgetPolicy, error) {
	return s.repo.ListBudgetPolicies(ctx, wsID)
}

// GetBudgetPolicy returns a budget policy by ID.
func (s *Service) GetBudgetPolicy(ctx context.Context, id string) (*models.BudgetPolicy, error) {
	return s.repo.GetBudgetPolicy(ctx, id)
}

// UpdateBudgetPolicy updates a budget policy.
func (s *Service) UpdateBudgetPolicy(ctx context.Context, policy *models.BudgetPolicy) error {
	return s.repo.UpdateBudgetPolicy(ctx, policy)
}

// DeleteBudgetPolicy deletes a budget policy.
func (s *Service) DeleteBudgetPolicy(ctx context.Context, id string) error {
	return s.repo.DeleteBudgetPolicy(ctx, id)
}

// -- Routines --

// CreateRoutine creates a new routine in the DB.
func (s *Service) CreateRoutine(ctx context.Context, routine *models.Routine) error {
	if err := s.repo.CreateRoutine(ctx, routine); err != nil {
		return fmt.Errorf("create routine: %w", err)
	}
	return nil
}

// GetRoutine returns a routine by ID.
func (s *Service) GetRoutine(ctx context.Context, id string) (*models.Routine, error) {
	return s.GetRoutineFromConfig(ctx, id)
}

// ListRoutines returns all routines for a workspace.
func (s *Service) ListRoutines(ctx context.Context, wsID string) ([]*models.Routine, error) {
	return s.ListRoutinesFromConfig(ctx, wsID)
}

// UpdateRoutine updates a routine in the DB.
func (s *Service) UpdateRoutine(ctx context.Context, routine *models.Routine) error {
	if err := s.repo.UpdateRoutine(ctx, routine); err != nil {
		return fmt.Errorf("update routine: %w", err)
	}
	return nil
}

// DeleteRoutine deletes a routine from the DB.
func (s *Service) DeleteRoutine(ctx context.Context, id string) error {
	routine, err := s.GetRoutineFromConfig(ctx, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteRoutine(ctx, routine.ID); err != nil {
		return fmt.Errorf("delete routine: %w", err)
	}
	return nil
}

// -- Approvals --

// CreateApproval creates a new approval.
func (s *Service) CreateApproval(ctx context.Context, approval *models.Approval) error {
	return s.repo.CreateApproval(ctx, approval)
}

// ListApprovals returns all approvals for a workspace.
func (s *Service) ListApprovals(ctx context.Context, wsID string) ([]*models.Approval, error) {
	return s.repo.ListApprovals(ctx, wsID)
}

// UpdateApproval updates an approval (for deciding).
func (s *Service) UpdateApproval(ctx context.Context, approval *models.Approval) error {
	return s.repo.UpdateApproval(ctx, approval)
}

// GetApproval returns an approval by ID.
func (s *Service) GetApproval(ctx context.Context, id string) (*models.Approval, error) {
	return s.repo.GetApproval(ctx, id)
}

// -- Activity --

// ListActivity returns recent activity entries for a workspace.
func (s *Service) ListActivity(ctx context.Context, wsID string, limit int) ([]*models.ActivityEntry, error) {
	return s.repo.ListActivityEntries(ctx, wsID, limit)
}

// -- Memory --

// ListAgentMemory returns all memory entries for an agent.
func (s *Service) ListAgentMemory(ctx context.Context, agentID string) ([]*models.AgentMemory, error) {
	return s.repo.ListAgentMemory(ctx, agentID)
}

// UpsertAgentMemory creates or updates an agent memory entry.
func (s *Service) UpsertAgentMemory(ctx context.Context, mem *models.AgentMemory) error {
	return s.repo.UpsertAgentMemory(ctx, mem)
}

// DeleteAgentMemory deletes a memory entry.
func (s *Service) DeleteAgentMemory(ctx context.Context, id string) error {
	return s.repo.DeleteAgentMemory(ctx, id)
}

// -- Task Checkout --

// CheckoutTask atomically acquires an exclusive lock on a task for an agent.
func (s *Service) CheckoutTask(ctx context.Context, taskID, agentID string) (bool, error) {
	return s.repo.CheckoutTask(ctx, taskID, agentID)
}

// CheckoutTaskForRun atomically acquires a task checkout for the exact run
// that is about to launch. A same-agent successor cannot replace a live
// predecessor's checkout.
func (s *Service) CheckoutTaskForRun(ctx context.Context, taskID, agentID, runID string) (bool, error) {
	return s.repo.CheckoutTaskForRun(ctx, taskID, agentID, runID)
}

// ReleaseTaskCheckout releases the exclusive lock on a task.
func (s *Service) ReleaseTaskCheckout(ctx context.Context, taskID string) error {
	return s.repo.ReleaseTaskCheckout(ctx, taskID)
}

// -- Runs --

// ListRuns returns run requests for a workspace.
func (s *Service) ListRuns(ctx context.Context, wsID string) ([]*runsmodels.Run, error) {
	return s.repo.ListRuns(ctx, wsID)
}

// -- Task Search --

// SearchTasks searches for tasks matching the query string in a workspace.
func (s *Service) SearchTasks(ctx context.Context, wsID, query string, limit int) ([]*sqlite.TaskSearchResult, error) {
	return s.repo.SearchTasks(ctx, wsID, query, limit)
}

// CreateOfficeWorkspace writes workspace config to the filesystem and,
// if a WorkspaceCreator is configured, also creates a DB workspace row for
// kanban board compatibility.
func (s *Service) CreateOfficeWorkspace(ctx context.Context, name, description string) error {
	if !isValidPathComponent(name) {
		return fmt.Errorf("invalid workspace name")
	}

	// 1. Write kandev.yml to filesystem.
	if s.cfgWriter != nil {
		settings := &configloader.WorkspaceSettings{
			Name:        name,
			Slug:        generateSlug(name),
			Description: description,
			TaskPrefix:  "KAN",
		}
		if err := s.writeWorkspaceConfig(name, settings); err != nil {
			return err
		}
	}

	// 2. Create DB row for kanban compatibility.
	if s.workspaceCreator != nil {
		if err := s.workspaceCreator.CreateWorkspace(ctx, name, description); err != nil {
			s.logger.Warn("dual workspace DB creation failed",
				zap.String("name", name), zap.Error(err))
		}
	}
	return nil
}

var (
	slugNonAlphanumRe = regexp.MustCompile(`[^a-z0-9-]`)
	slugMultiDashRe   = regexp.MustCompile(`-+`)
)

// generateSlug creates a URL-safe slug from a workspace name.
func generateSlug(name string) string {
	slug := strings.ToLower(name)
	slug = slugNonAlphanumRe.ReplaceAllString(slug, "-")
	slug = slugMultiDashRe.ReplaceAllString(slug, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "workspace"
	}
	if len(slug) > 50 {
		slug = slug[:50]
	}
	return slug
}

// writeWorkspaceConfig marshals settings and writes them to the workspace directory.
func (s *Service) writeWorkspaceConfig(name string, settings *configloader.WorkspaceSettings) error {
	if !isValidPathComponent(name) {
		return fmt.Errorf("invalid workspace name")
	}
	data, err := configloader.MarshalSettings(*settings)
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	wsDir := filepath.Join(s.cfgLoader.BasePath(), "workspaces", name)
	if mkErr := os.MkdirAll(wsDir, 0o755); mkErr != nil {
		return fmt.Errorf("create dir: %w", mkErr)
	}
	settingsPath := filepath.Join(wsDir, "kandev.yml")
	if writeErr := os.WriteFile(settingsPath, data, 0o644); writeErr != nil {
		return fmt.Errorf("write settings: %w", writeErr)
	}
	if reloadErr := s.cfgLoader.Reload(name); reloadErr != nil {
		return fmt.Errorf("reload config: %w", reloadErr)
	}
	return nil
}
