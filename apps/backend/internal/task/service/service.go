package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agent/mcpconfig"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/fsdiagnostics"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/repoclone"
	"github.com/kandev/kandev/internal/secrets"
	"github.com/kandev/kandev/internal/task/changes"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/worktree"
	v1 "github.com/kandev/kandev/pkg/api/v1"

	"go.uber.org/zap"
)

// WorktreeCleanup provides worktree cleanup on task deletion.
type WorktreeCleanup interface {
	// OnTaskDeleted is called when a task is deleted to clean up its worktree.
	OnTaskDeleted(ctx context.Context, taskID string) error
}

// CanvasCleanup removes plugin-backed canvas authority owned by a task or
// workspace. It is optional so focused task-service users do not need the
// canvas subsystem. Both cleanup methods run before their owning task or
// workspace delete commits, so release-artifact cleanup ownership is recorded
// before any canvas authority can become orphaned.
type CanvasCleanup interface {
	CleanupTaskCanvases(ctx context.Context, taskID string) error
	CleanupWorkspaceCanvases(ctx context.Context, workspaceID string) error
}

// WorkspaceSecretDeleter removes secrets owned by a workspace. It is optional
// for isolated task-service users.
type WorkspaceSecretDeleter interface {
	DeleteWorkspaceSecrets(ctx context.Context, workspaceID string) error
}

type WorkspaceRepositoryRecentUseDeleter interface {
	DeleteRepositoryRecentUseByWorkspace(ctx context.Context, workspaceID string) error
}

// MCPSelectionWriter persists task-scope MCP additions after the task row has
// been created and validated by the task service.
type MCPSelectionWriter interface {
	Replace(context.Context, mcpconfig.SelectionScope, string, string, []string) error
}

type transactionalWorkspaceCascade interface {
	DeleteWorkspaceCascadeWithSecretCleanup(
		ctx context.Context,
		id string,
		cleanup func(context.Context, *sqlx.Tx) error,
	) ([]*models.Task, []*models.Workflow, error)
	DeleteWorkspaceCascadeWithNameAndSecretCleanup(
		ctx context.Context,
		id, name string,
		cleanup func(context.Context, *sqlx.Tx) error,
	) ([]*models.Task, []*models.Workflow, error)
}

// WorktreeProvider extends WorktreeCleanup with query capabilities.
// Implementations that support this can be type-asserted from WorktreeCleanup.
type WorktreeProvider interface {
	WorktreeCleanup
	// GetAllByTaskID returns all worktrees associated with a task.
	GetAllByTaskID(ctx context.Context, taskID string) ([]*worktree.Worktree, error)
}

// WorktreeCleanupIdentityProvider captures immutable checkout identities before
// a durable cleanup snapshot is stored. Implementations that do not provide it
// remain compatible with legacy cleanup wiring, which uses the older live-state
// fallback in the worktree manager.
type WorktreeCleanupIdentityProvider interface {
	CaptureCleanupHeadOIDs(ctx context.Context, worktrees []*worktree.Worktree) (map[string]string, error)
}

// WorktreeArchiveSourceManifestProvider captures the archive-time source
// evidence required before an owned checkout can be removed.
type WorktreeArchiveSourceManifestProvider interface {
	CaptureArchiveSourceManifests(ctx context.Context, worktrees []*worktree.Worktree) (map[string]worktree.ArchiveSourceManifest, error)
}

// WorktreeDirtyInspector reports local changes before a destructive worktree
// operation. The delete preflight uses it before task mutation, and archive
// cleanup uses it before branch-preserving cleanup.
type WorktreeDirtyInspector interface {
	InspectDirtyWorktrees(ctx context.Context, worktrees []*worktree.Worktree) ([]worktree.DirtyWorktree, error)
}

// WorktreeBatchCleaner extends WorktreeProvider with batch cleanup.
type WorktreeBatchCleaner interface {
	WorktreeProvider
	// CleanupWorktrees removes multiple worktrees in a single operation.
	CleanupWorktrees(ctx context.Context, worktrees []*worktree.Worktree) error
}

// WorktreeBatchCleanerWithOptions is the consent-aware cleanup extension. The
// legacy batch method remains available for archive and non-consented cleanup.
type WorktreeBatchCleanerWithOptions interface {
	WorktreeBatchCleaner
	CleanupWorktreesWithOptions(
		ctx context.Context,
		worktrees []*worktree.Worktree,
		options worktree.WorktreeCleanupOptions,
	) error
}

// DeleteTaskOptions controls destructive task deletion behavior.
type DeleteTaskOptions struct {
	AllowUnverifiedWorkspaceChanges bool
	WorkspaceCleanup                models.WorkspaceCleanupMode
	DiscardWorktreeChanges          bool
}

// WorktreeArchiveBatchCleaner removes archived task worktrees without deleting
// the local branches required for later recovery.
type WorktreeArchiveBatchCleaner interface {
	WorktreeBatchCleaner
	CleanupWorktreesPreservingBranches(ctx context.Context, worktrees []*worktree.Worktree) error
}

type worktreeReferenceGuard interface {
	CountActiveWorktreeReferences(ctx context.Context, worktreeID string, excludeSessionIDs []string) (int, error)
	ReleaseWorktreeReference(ctx context.Context, wt *worktree.Worktree) error
}

// TaskExecutionStopper stops active task execution (agent session + instance).
type TaskExecutionStopper interface {
	StopTask(ctx context.Context, taskID, reason string, force bool) error
	StopSession(ctx context.Context, sessionID, reason string, force bool) error
	StopExecution(ctx context.Context, executionID, reason string, force bool) error
	// RegisterExecutionStopOwner records exact teardown ownership before a
	// terminal session mutation. It never replaces the explicit stop call.
	RegisterExecutionStopOwner(sessionID, executionID string, force bool)
}

// SessionExecutionRegistry reports which sessions of a task currently have a
// live in-memory execution registered by the agent runtime's execution store.
// The session reconciliation sweep uses it to tell an active session whose
// backing actor is alive from one whose actor is gone (e.g. after a backend
// restart), independent of the persisted session state.
type SessionExecutionRegistry interface {
	// LiveSessionIDsForTask returns the session IDs under taskID that have a
	// registered in-memory execution. The snapshot is read-only.
	LiveSessionIDsForTask(taskID string) []string
}

// synchronousTaskExecutionStopper is an optional cleanup-only extension. The
// normal StopSession contract schedules process teardown asynchronously, but
// destructive resource cleanup must wait until the process exits.
type synchronousTaskExecutionStopper interface {
	StopSessionSynchronously(ctx context.Context, sessionID, reason string, force bool) error
}

// TerminalClarificationCanceller expires durable input requests after a task
// service-owned terminal transition, such as archive cancellation.
type TerminalClarificationCanceller interface {
	ExpireSessionAndNotify(ctx context.Context, sessionID string) (int, error)
}

// ParkedProjectionCanceller clears the orchestrator's in-memory
// parked_on_background_work projection (spec: docs/specs/disambiguate-waiting)
// for a session terminated through a task service-owned bulk path — archive's
// batch session cancellation and delete's cascaded session removal — neither
// of which goes through the orchestrator's own per-session state-transition
// chokepoint. newState mirrors the D8 session-state term: pass the session's
// new terminal state (e.g. CANCELLED) for archive, or "" for delete, matching
// the same convention the orchestrator uses for its own session-deleted path.
type ParkedProjectionCanceller interface {
	ClearParkedProjectionOnSessionTerminated(ctx context.Context, taskID, sessionID string, newState models.TaskSessionState)
}

// SessionCeilingReleaser releases the orchestrator's session-ceiling
// reservation for a session cancelled through a task service-owned bulk path
// (archive's batch session cancellation, delete's cascaded session removal),
// neither of which passes through the orchestrator's own persistence
// funnels. Releasing a session that held no reservation is a defined no-op.
type SessionCeilingReleaser interface {
	ReleaseCeilingReservation(sessionID string)
}

// TaskRowLivenessProber classifies an executors_running row's backing-process
// liveness in a runtime-aware way (a local process check is never applied to a
// remote/SSH row). It is optional and satisfied by the lifecycle adapter. When
// unwired, cleanup treats every row as Unknown so a not-found stop is never
// mistaken for an absent runtime.
type TaskRowLivenessProber interface {
	RowLiveness(row *models.ExecutorRunning) models.ProcessLiveness
}

// TaskExecutionLivenessChecker reports whether a task session still has a
// live agent execution backing it in the agent runtime's in-memory store.
// Implementers must distinguish agent-owned executions from workspace-only
// infrastructure and must answer from the store only — never lazily
// (re)create an execution the way the GetOrEnsureExecution recovery
// chokepoint does.
type TaskExecutionLivenessChecker interface {
	HasLiveExecution(sessionID string) bool
}

// TaskResourceCleanupActivityGate serializes durable cleanup with install-wide maintenance.
type TaskResourceCleanupActivityGate interface {
	AcquireTaskResourceCleanup(context.Context) (TaskResourceCleanupActivityLease, error)
}

type TaskResourceCleanupActivityLease interface {
	Release()
}

// ProviderDefaultBranchProber resolves a provider repo's default branch
// (e.g. "main" / "master") without requiring a local clone. Used by
// AddBranchToTask to satisfy the worktree-create precondition synchronously,
// since add_branch does not trigger the executor-side backfillRepoDefaultBranch
// path. Default implementation (cmd/kandev) shells out to
// `git ls-remote --symref`; tests inject a stub via SetProviderDefaultBranchProber.
//
// Implementations MUST honour ctx cancellation so a slow / hung remote does not
// stall the calling MCP tool. Returns ("", error) on probe failure — callers
// fall through to the explicit "cannot resolve base_branch" rejection rather
// than persisting an empty-default row.
type ProviderDefaultBranchProber interface {
	ProbeDefaultBranch(ctx context.Context, provider, owner, name string) (string, error)
}

// BranchMaterializer creates a worktree on disk and persists the
// task_environment_repos row for a newly added task_repository row, without
// restarting the agent. Used by AddBranchToTask so MCP-driven "add a branch
// to this task" actually surfaces the new worktree in the UI on the next
// poll, rather than waiting for a session relaunch.
//
// The implementation lives in cmd/kandev (it needs worktree.Manager, the
// session/env repos, and the repository entity layer) — the service layer
// only knows the abstract capability.
// AgentBaseBranchPusher pushes an updated per-repo base-branch map to the
// agentctl instance(s) of any running execution for a task. Used by
// UpdateRepositoryBaseBranch so the changes-panel "Compare against" picker
// updates BaseCommit / Ahead / Behind live, not just at next session start.
// Implementations must be no-op-safe when the task has no running execution.
type AgentBaseBranchPusher interface {
	PushBaseBranchesForTask(ctx context.Context, taskID string, branches map[string]string)
}

// AgentComparisonTargetPusher pushes the durable provider-qualified comparison
// target map to every running agentctl execution for a task. Implementations
// must replace the complete projection, including an empty map, so a cleared
// target cannot remain cached in a live workspace.
type AgentComparisonTargetPusher interface {
	PushComparisonTargetsForTask(ctx context.Context, taskID string, targets map[string]models.ComparisonTarget)
}

type BranchMaterializer interface {
	// MaterializeBranch creates the worktree for a freshly inserted
	// task_repositories row. Best-effort: when no active session exists yet
	// the implementation may choose to no-op and let the next session launch
	// create the worktree via the standard multi-repo prepare path.
	MaterializeBranch(
		ctx context.Context,
		taskID, taskRepositoryID string,
		target BranchMaterializationTarget,
	) (*BranchMaterializationResult, error)
}

// BranchMaterializationTarget pins the live session/environment identity
// selected by the task service so the materializer can reject a racing rebind.
type BranchMaterializationTarget struct {
	SessionID         string
	TaskEnvironmentID string
}

// BranchMaterializationResult describes the live worktree created for a
// branch attachment. A nil result with a nil error means materialization was
// intentionally deferred until the next session launch; callers must check
// for a nil result rather than empty path fields.
type BranchMaterializationResult struct {
	WorktreePath      string
	TaskWorkspacePath string
}

// GitArchiveCapture captures git state (commits, cumulative diff) when a task is archived.
// This allows preserving the final git state of a session for historical purposes.
type GitArchiveCapture interface {
	// CaptureArchiveSnapshot captures the git state for a session before archiving.
	// Returns nil if capture is not possible (e.g., agent not running).
	CaptureArchiveSnapshot(ctx context.Context, sessionID string) error
}

// WorkflowStepCreator creates workflow steps from a template for a workflow.
type WorkflowStepCreator interface {
	CreateStepsFromTemplate(ctx context.Context, workflowID, templateID string) error
}

// ExecutorSaveObserver is notified after an executor create or update
// commits, with before the pre-update snapshot (nil on create) and after the
// saved executor. CreateExecutor and UpdateExecutor are the only call sites
// that can form this before/after comparison — before must be captured prior
// to any in-place mutation of the loaded executor. Implementations decide for
// themselves whether the save is worth acting on (e.g. only SSH executors
// whose connection configuration changed).
type ExecutorSaveObserver interface {
	OnExecutorSaved(ctx context.Context, before, after *models.Executor)
}

// WorkspaceBootstrapper owns the atomic persistence of a standard Kanban
// workspace and its initial workflow state.
type WorkspaceBootstrapper interface {
	CreateWorkspaceWithKanban(ctx context.Context, workspace *models.Workspace) (*models.Workflow, error)
}

// WorkspaceDefaultsInitializer persists integration defaults after a
// workspace row exists and before its creation event is published.
type WorkspaceDefaultsInitializer interface {
	InitializeWorkspaceDefaults(ctx context.Context, workspaceID string) error
}

// WorkflowStepGetter retrieves workflow step information.
type WorkflowStepGetter interface {
	GetStep(ctx context.Context, stepID string) (*wfmodels.WorkflowStep, error)
	// GetNextStepByPosition returns the next step after the given position for a workflow.
	// Returns nil if there is no next step (i.e., current step is the last one).
	GetNextStepByPosition(ctx context.Context, workflowID string, currentPosition int) (*wfmodels.WorkflowStep, error)
}

// AgentProfileReader provides the create-time eligibility check for a
// task-local replacement profile without coupling task service to the full
// settings repository contract.
type AgentProfileReader interface {
	GetAgentProfile(ctx context.Context, id string) (*settingsmodels.AgentProfile, error)
}

// AgentProfileExecutorValidator checks that a replacement profile can run on
// the task's effective executor. It is injected by backend composition so the
// task service does not depend on agent registry or runtime packages.
type AgentProfileExecutorValidator interface {
	ValidateAgentProfileForExecutor(
		ctx context.Context,
		profile *settingsmodels.AgentProfile,
		executor *models.Executor,
		executorProfile *models.ExecutorProfile,
	) error
}

// WorkflowMovePreflight validates the destination lifecycle before a task
// move is committed. The orchestrator owns the credential and session-target
// checks, while the task service owns the move transaction.
type WorkflowMovePreflight interface {
	PreflightWorkflowStepMove(ctx context.Context, taskID string, currentSession *models.TaskSession, targetStep *wfmodels.WorkflowStep) error
}

// WorkflowChangeMovePreflight accepts the candidate task projection so
// destination routing checks see the draft override map before it is persisted.
type WorkflowChangeMovePreflight interface {
	PreflightWorkflowStepChange(ctx context.Context, candidate *models.Task, currentSession *models.TaskSession, targetStep *wfmodels.WorkflowStep) error
}

// workflowStepLister is an optional extension used to find WIP steps that
// pull work from a feeder when new work arrives in that feeder.
type workflowStepLister interface {
	ListStepsByWorkflow(ctx context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error)
}

// PRTaskResolver resolves which tasks are associated with a GitHub PR number.
// Implemented by the github service; injected so the task service can surface a
// task by its PR number in search without coupling to the github schema.
type PRTaskResolver interface {
	FindTaskIDsByPRNumber(ctx context.Context, workspaceID string, prNumber int) ([]string, error)
}

// StartStepResolver resolves the starting step for a workflow.
type StartStepResolver interface {
	ResolveStartStep(ctx context.Context, workflowID string) (string, error)
	ResolveFirstStep(ctx context.Context, workflowID string) (string, error)
	ResolveAutoStartStep(ctx context.Context, workflowID string) (string, error)
}

// StepHistoryRecorder persists an ADR 0015 session-step transition audit
// row. Optional — when unset, MoveTaskWithOptions records nothing. Errors
// are logged and swallowed by the caller: the audit trail must never fail
// the move it is recording.
type StepHistoryRecorder interface {
	CreateStepTransition(ctx context.Context, sessionID, fromStepID, toStepID string, trigger wfmodels.StepTransitionTrigger, actorID *string, metadata map[string]interface{}) error
}

type asyncStepHistoryRecorder interface {
	EnqueueStepTransition(sessionID, fromStepID, toStepID string, trigger wfmodels.StepTransitionTrigger, actorID *string, metadata map[string]interface{}) bool
}

// ContributionDestinationPreparer is an internal creation-time hook for a
// server-owned publication route. It runs after request/workflow validation
// and external-ID deduplication, but before the task row is inserted.
type ContributionDestinationPreparer interface {
	PrepareContributionDestination(
		ctx context.Context,
		req *CreateTaskRequest,
		workflow *models.Workflow,
		repositories []*models.Repository,
	) error
}

var (
	ErrActiveTaskSessions        = errors.New("active agent sessions exist")
	ErrWIPLimitExceeded          = wfmodels.ErrWIPLimitExceeded
	ErrInvalidRepositorySettings = errors.New("invalid repository settings")
	ErrRepositoryReadOnly        = errors.New("repository workspace is read-only")
	ErrInvalidExecutorConfig     = errors.New("invalid executor config")
	ErrExecutorProfileInUse      = errors.New("executor profile is referenced by a retained environment")
	// ErrExecutorProfileProxyUpstreamForbidden gates the reserved proxy
	// upstream key at profile save. Only server routes may select an upstream.
	ErrExecutorProfileProxyUpstreamForbidden = errors.New("profile proxy upstream overrides are prohibited; only server routes may select an upstream")
	// Workspace-source sentinels are the service boundary consumed by the HTTP
	// and MCP adapters. Keep categories stable rather than making callers parse
	// a validation or runtime error string.
	ErrInvalidWorkspaceSource         = errors.New("invalid workspace source")
	ErrWorkspaceFolderManagedTaskRoot = fmt.Errorf("%w: folder is inside a Kandev-managed task workspace", ErrInvalidWorkspaceSource)
	ErrWorkspaceSourceConflict        = errors.New("workspace source conflict")
	ErrWorkspaceSourceActive          = errors.New("workspace source task is active")
	ErrUnsupportedWorkspaceSource     = errors.New("unsupported workspace source")
	ErrWorkspaceSourceMaterialize     = errors.New("workspace source materialization failed")
	ErrWorkspaceIdleTimeoutInvalid    = errors.New("workspace ACP idle timeout must be a positive number of minutes")
)

const WorkspaceFolderManagedTaskRootErrorCode = "workspace_folder_managed_task_root"

func validateExecutorConfig(config map[string]string) error {
	if config == nil {
		return nil
	}
	policy := strings.TrimSpace(config["mcp_policy"])
	if policy == "" {
		return nil
	}
	var decoded any
	if err := json.Unmarshal([]byte(policy), &decoded); err != nil {
		return fmt.Errorf("%w: mcp_policy must be valid JSON", ErrInvalidExecutorConfig)
	}
	if _, ok := decoded.(map[string]any); !ok {
		return fmt.Errorf("%w: mcp_policy must be a JSON object", ErrInvalidExecutorConfig)
	}
	return nil
}

// Repos holds the repository sub-interfaces used by the task service.
type Repos struct {
	Workspaces                    repository.WorkspaceRepository
	Tasks                         repository.TaskRepository
	TaskRepos                     repository.TaskRepoRepository
	WorkspaceFolders              repository.TaskWorkspaceFolderRepository
	Workflows                     repository.WorkflowRepository
	Messages                      repository.MessageRepository
	Attachments                   repository.AttachmentRepository
	Turns                         repository.TurnRepository
	TurnChanges                   repository.TurnChangesRepository
	Sessions                      repository.SessionRepository
	GitSnapshots                  repository.GitSnapshotRepository
	RepoEntities                  repository.RepositoryEntityRepository
	DiscoveryRoots                repository.DesktopDiscoveryRootRepository
	RepositorySets                repository.RepositorySetRepository
	BranchPolicies                repository.RepositoryBranchPolicyRepository
	RepositoryCleanup             repository.RepositoryCleanupRepository
	Executors                     repository.ExecutorRepository
	Environments                  repository.EnvironmentRepository
	TaskEnvironments              repository.TaskEnvironmentRepository
	Reviews                       repository.ReviewRepository
	ResourceCleanups              repository.TaskResourceCleanupRepository
	StatusSummaries               repository.TaskStatusSummaryRepository
	TaskActivity                  repository.TaskActivityRepository
	SubagentContexts              repository.SubagentContextRepository
	Usage                         repository.UsageRepository
	BackgroundWork                repository.BackgroundWorkRepository
	RecoveryOperations            repository.TaskEnvironmentRecoveryOperationRepository
	AgentProfiles                 AgentProfileReader
	AgentProfileExecutorValidator AgentProfileExecutorValidator
}

// Service provides task business logic
type Service struct {
	timelineSubscriptions                   sync.Map // session ID -> *timelineSubscription
	remoteMetricsMu                         sync.RWMutex
	remoteMetricsReader                     remoteExecutionMetricsReader
	projectTurnCompletedObserver            func(context.Context, string, string)
	projectWorkerChatAdmitter               func(context.Context, string, string, string) error
	projectPendingInputChecker              func(context.Context, string) (bool, error)
	workspaceCollaboration                  WorkspaceCollaborationBoundary
	workspaceCollaborationStore             WorkspaceCollaborationStore
	executorIdentityResolver                func(context.Context, string) (authn.Identity, bool)
	workspaces                              repository.WorkspaceRepository
	userDirectory                           UserDirectory
	unitPlacer                              UnitPlacer
	unitReach                               UnitReachResolver
	userOrgs                                func(ctx context.Context, userID string) (string, error)
	tasks                                   repository.TaskRepository
	sidebarGroupingResolver                 sidebarGroupingResolver
	taskRepos                               repository.TaskRepoRepository
	workspaceFolders                        repository.TaskWorkspaceFolderRepository
	workflows                               repository.WorkflowRepository
	messages                                repository.MessageRepository
	attachments                             repository.AttachmentRepository
	turns                                   repository.TurnRepository
	turnChanges                             repository.TurnChangesRepository
	turnChangeContent                       *changes.ContentService
	turnChangePreservationRetrier           TurnChangePreservationRetrier
	turnHistoryCleanup                      TurnHistoryCleanup
	sessions                                repository.SessionRepository
	gitSnapshots                            repository.GitSnapshotRepository
	repoEntities                            repository.RepositoryEntityRepository
	desktopRootStore                        repository.DesktopDiscoveryRootRepository
	repositorySets                          repository.RepositorySetRepository
	branchPolicies                          repository.RepositoryBranchPolicyRepository
	repositoryCleanup                       repository.RepositoryCleanupRepository
	executors                               repository.ExecutorRepository
	executorProviderCatalog                 models.ExecutorProviderCatalog
	executorProviderCatalogMu               sync.Mutex
	llmProxyRouteValidator                  LLMProxyRouteValidator
	llmProxyHandleValidator                 LLMProxyHandleValidator
	environments                            repository.EnvironmentRepository
	taskEnvironments                        repository.TaskEnvironmentRepository
	reviews                                 repository.ReviewRepository
	resourceCleanups                        repository.TaskResourceCleanupRepository
	sshWorkspaceRepository                  SSHWorkspaceRepository
	statusSummaries                         repository.TaskStatusSummaryRepository
	taskActivity                            repository.TaskActivityRepository
	subagentContexts                        repository.SubagentContextRepository
	selectedWorkflowUsage                   SelectedUsageReader
	usage                                   repository.UsageRepository
	backgroundWork                          repository.BackgroundWorkRepository
	recoveryOperations                      repository.TaskEnvironmentRecoveryOperationRepository
	recoveryOperationRunnerID               string
	recoveryOperationMu                     sync.Mutex
	recoveryOperationRunners                map[string]*workspaceRecoveryRunner
	agentProfiles                           AgentProfileReader
	agentProfileExecutorValidator           AgentProfileExecutorValidator
	workspacePolicyAttacher                 WorkspacePolicyAttacher
	projectRepositorySourceReader           ProjectRepositorySourceReader
	projectWorkspaceReader                  ProjectWorkspaceReader
	autoArchiveCoordinator                  AutoArchiveCoordinator
	workflowTaskArchiveCoordinator          WorkflowTaskArchiveCoordinator
	taskLifecycleCoordinator                TaskLifecycleCoordinator
	attachmentSvc                           *AttachmentService
	statusSummaryPRs                        TaskStatusSummaryPRReader
	statusSummaryLaunchQueue                TaskStatusSummaryLaunchQueueReader
	statusSummaryProjector                  TaskStatusSummaryEventProjector
	queuedPromptCounter                     QueuedPromptCounter
	eventBus                                bus.EventBus
	logger                                  *logger.Logger
	discoveryConfig                         RepositoryDiscoveryConfig
	discoveryCacheMu                        sync.Mutex
	discoveryRootMutationMu                 sync.Mutex
	discoveryCache                          map[string]discoveryCacheEntry
	discoveryRootCache                      map[string]discoveryRootCacheEntry
	discoveryFlights                        map[string]*discoveryFlight
	discoveryNow                            func() time.Time
	discoveryScanRoot                       func(context.Context, string, int) (repositoryDiscoveryScanResult, error)
	filesystemWarnings                      *fsdiagnostics.WarningLimiter
	worktreeCleanup                         WorktreeCleanup
	canvasCleanup                           CanvasCleanup
	executionStopper                        TaskExecutionStopper
	clarificationCanceller                  TerminalClarificationCanceller
	parkedProjectionCanceller               ParkedProjectionCanceller
	sessionCeilingReleaser                  SessionCeilingReleaser
	deferredLaunchDiscard                   DeferredLaunchDiscardSettler
	rowLivenessProber                       TaskRowLivenessProber
	executionLivenessChecker                TaskExecutionLivenessChecker
	pendingRemoteRecoveryChecker            func(sessionID, executionID string) bool
	contextWindowResetter                   func(context.Context, string) error
	cleanupActivity                         TaskResourceCleanupActivityGate
	branchMaterializer                      BranchMaterializer
	workspaceSourceMaterializer             WorkspaceSourceMaterializer
	workspaceSourceRescanner                WorkspaceSourceRescanner
	nestedWorkspaceExclusioner              NestedWorkspaceExclusioner
	worktreeObservationMu                   sync.Mutex
	worktreeObservations                    *worktreeObservationWorker
	workspaceSourceLocksMu                  sync.Mutex
	workspaceSourceLocks                    map[string]*sync.Mutex
	taskDeletePreviewMu                     sync.Mutex
	taskDeletePreviews                      map[string]taskDeletePreview
	managementClaimLocks                    parentMutex
	agentProjectContextPathResolver         func(string) (string, error)
	agentProjectPrimaryRepositoryIDResolver func(context.Context, string, string) (string, error)
	providerProber                          ProviderDefaultBranchProber
	gitArchiveCapture                       GitArchiveCapture
	workflowStepCreator                     WorkflowStepCreator
	executorSaveObserver                    ExecutorSaveObserver
	workspaceBootstrapper                   WorkspaceBootstrapper
	workspaceCloner                         WorkspaceClonePersistence
	workflowStepGetter                      WorkflowStepGetter
	workflowMovePreflight                   WorkflowMovePreflight
	startStepResolver                       StartStepResolver
	stepHistoryRecorder                     StepHistoryRecorder
	contributionDestinationPreparer         ContributionDestinationPreparer
	prTaskResolver                          PRTaskResolver
	quickChatDir                            string // Directory for quick-chat workspaces (e.g., ~/.kandev/quick-chat)
	branchFetcher                           *branchFetcher
	envDestroyer                            EnvironmentDestroyer
	wsGroupMembership                       WorkspaceGroupMembershipReader
	executorCapabilityProber                ExecutorCapabilityProber
	checkoutCredentialPolicy                func(context.Context, string) (bool, error)
	automationCredentialRunAccess           AutomationCredentialRunAccessChecker
	automationCredentialRunUse              AutomationCredentialRunAccessChecker
	automationCredentialRunCreator          AutomationCredentialRunCreatorLookup
	sharedSecretUse                         SharedSecretUseChecker
	sshTaskDirReclaimer                     SSHTaskDirReclaimer
	// orphanReapHostSnapshotter and orphanReapVerifier back the reap phase's
	// host process detection. Nil selects the real platform implementation
	// (resource_cleanup_orphan_reap_host_*.go); tests override them
	// directly since they are unexported and this is a whitebox package.
	orphanReapHostSnapshotter orphanReapHostSnapshotter
	orphanReapVerifier        orphanReapVerifier
	orphanReapSignaler        orphanReapSignaler
	sessionRunningChecker     SessionRunningChecker
	sessionExecutionRegistry  SessionExecutionRegistry
	stallDetectionThreshold   time.Duration
	// stallNotifiedSessions dedupes task.stalled events per stall episode:
	// task ID -> session IDs already reported. A session is reported at most
	// once per episode; an episode ends when the session leaves the stalled
	// set (terminal, healed, or a live execution reappeared), which clears
	// its entry so a later stall on the same session reports again. Accessed
	// only from the reconciliation sweep's single goroutine.
	stallNotifiedSessions               map[string]map[string]struct{}
	remoteBranchLister                  RemoteBranchLister
	remoteOriginBranchLister            RemoteOriginBranchLister
	repositorySelectionResolver         RepositorySelectionResolver
	pluginInsecureHTTPPolicy            func(string) bool
	gitLabRepositoryOriginVerifier      GitLabRepositoryOriginVerifier
	gitHubRepositoryOriginVerifier      GitHubRepositoryOriginVerifier
	repoCloneLocation                   RepoCloneLocation
	blockers                            BlockerRepository
	relations                           RelationRepository
	comments                            CommentRepository
	taskStateActivity                   TaskStateActivityLogger
	secretStore                         secrets.SecretStore
	orgSecrets                          OrgSecretAuthority
	profileSlotSecrets                  workspaceSlotSecretAuthority
	taskSecretUse                       TaskSecretUseChecker
	workspaceSecretDeleter              WorkspaceSecretDeleter
	workspaceRepositoryRecentUseDeleter WorkspaceRepositoryRecentUseDeleter
	baseBranchPusher                    AgentBaseBranchPusher
	comparisonTargetPusher              AgentComparisonTargetPusher
	backgroundWorkActionDispatcher      BackgroundWorkActionDispatcher
	wakeupHoldActionDispatcher          WakeupHoldActionDispatcher
	runtimeOverridesMu                  sync.Mutex
	mcpSelectionWriter                  MCPSelectionWriter
	builtinCreationWriter               BuiltinCreationWriter

	workspaceSourceProviderRefresher WorkspaceSourceProviderRefresher
	agentProjectsEnabled             bool
	agentProjectTaskAuthorizer       func(context.Context, *CreateTaskRequest) error
	agentProjectActionAuthorizer     func(context.Context, string, string) error

	workspaceDefaultsInitializer WorkspaceDefaultsInitializer
	// foregroundActivity resolves the live fine-grained busy substate of a RUNNING
	// session (satisfied by the orchestrator). Used to compute the task-level
	// MOST-ACTIVE-WINS activity aggregate carried on task.updated events. Optional.
	foregroundActivity ForegroundActivityProvider
	// taskParkedProvider resolves the task-level parked_on_background_work
	// OR-aggregate and its own monotonic revision (satisfied by the
	// orchestrator; spec: docs/specs/disambiguate-waiting/spec.md). Carried on
	// task.updated events. Optional — unset omits the field's live update path
	// and task.updated payloads read false/0/0, matching D9's defaults.
	taskParkedProvider TaskParkedProvider
	// approverNameResolver adds display names when a completion policy refuses
	// a human action. Policy enforcement remains in the repository transaction.
	approverNameResolver ApproverNameResolver
	// taskActivityMu guards lastTaskActivity, the last task-level activity aggregate
	// emitted per task. It bounds live-propagation task.updated emissions to an
	// actual change of the aggregated three-state value.
	taskActivityMu        sync.Mutex
	lastTaskActivity      map[string]v1.ForegroundActivity
	lastTaskSubagentCount map[string]int
	// taskPublicationMu guards the per-task FIFO dispatchers. It is held only
	// while enqueueing/dequeueing; repository reads and synchronous EventBus
	// delivery always happen after it is released.
	taskPublicationMu sync.Mutex
	taskPublications  map[string]*taskPublicationQueue
	// cleanupDoneForTest lets unit tests wait for async cleanup; nil in production.
	cleanupDoneForTest chan struct{}
	// bulkMoveAfterTaskForTest is a test-only hook invoked synchronously after
	// each task's MoveTask call inside BulkMoveSelectedTasks's and
	// BulkMoveTasks's dispatch loops, while their arrival locks are still
	// held. Lets a test prove the lock spans the whole loop by blocking a
	// concurrent arrival attempt from inside this hook. Nil in production.
	bulkMoveAfterTaskForTest func()
	// bulkMoveAfterLockForTest is a test-only hook invoked synchronously
	// after BulkMoveSelectedTasks/BulkMoveTasks acquire their step lock set,
	// before the dispatch loop starts. Lets a test force a concurrent
	// opposite-direction MoveTask into the acquisition window and prove the
	// two do not deadlock. Nil in production.
	bulkMoveAfterLockForTest func()
	// bulkMoveBeforeLockForTest is a test-only hook invoked synchronously
	// once, before BulkMoveSelectedTasks/BulkMoveTasks make their first
	// LockStepArrivalsForBatch attempt. Lets a test move one of the batch's
	// tasks to a different source step in that window and prove the lock
	// acquisition re-reads and corrects for it instead of locking a step the
	// task has already left. Nil in production.
	bulkMoveBeforeLockForTest             func()
	cleanupWorkerLifecycleMu              sync.Mutex
	cleanupWorkerMu                       sync.Mutex
	archiveReclaimBackfillMu              sync.Mutex
	archiveReclaimBackfillAfterWorktreeID string
	archiveReclaimWakeCutoff              time.Time
	archiveReclaimWakeAfterID             string
	archiveReclaimWakeDone                bool
	cleanupWorkerCancel                   context.CancelFunc
	cleanupWorkerWG                       sync.WaitGroup
	cleanupWorkerWake                     chan struct{}
	cleanupRunsMu                         sync.Mutex
	cleanupRuns                           map[*taskResourceCleanupRun]struct{}
	// repoResolveMu serializes the check-then-create sections of
	// FindOrCreateRepository and FindOrCreateRepositoryByLocalPath so two
	// resolvers racing to register the same not-yet-known repository (by
	// provider identity or by canonical local_path) converge on a single row
	// instead of each inserting a duplicate. Covers concurrent requests
	// within this backend process only — this backend is single-process per
	// SQLite database, so that is the complete threat model today.
	repoResolveMu sync.Mutex
	// pendingActionProjectionMu guards the durable-generation logical clock
	// shared by REST snapshots and semantic message events. Revisions are
	// reserved before each repository read so delayed results stay ordered.
	pendingActionProjectionMu       sync.Mutex
	pendingActionProjectionEpoch    string
	pendingActionProjectionSequence uint64
	pendingActionProjectionObserved map[string]pendingActionProjectionState
	pendingActionSnapshotValues     map[string]pendingActionProjectionState
	lastPendingActionProjections    map[string]pendingActionProjectionState
}

// WorkspacePolicyAttacher persists the workspace-group relationship that is
// required before a newly created child can be returned or launched.
type WorkspacePolicyAttacher interface {
	AttachWorkspacePolicy(ctx context.Context, taskID, parentID string, policy WorkspacePolicy) error
}

// SetAgentProjectsEnabled gates project task creation from the typed runtime
// flag configured during backend startup.
func (s *Service) SetAgentProjectsEnabled(enabled bool) {
	s.agentProjectsEnabled = enabled
}

// SetAgentProjectTaskAuthorizer installs the project-domain check used by the
// workflow-free task creation path.
func (s *Service) SetAgentProjectTaskAuthorizer(authorizer func(context.Context, *CreateTaskRequest) error) {
	s.agentProjectTaskAuthorizer = authorizer
}

// SetAgentProjectActionAuthorizer installs the membership check used by
// project-level archive and delete operations.
func (s *Service) SetAgentProjectActionAuthorizer(authorizer func(context.Context, string, string) error) {
	s.agentProjectActionAuthorizer = authorizer
}

// SetProjectTurnCompletedObserver installs the project worker lifecycle hook
// invoked after a turn completion commits.
func (s *Service) SetProjectTurnCompletedObserver(observer func(context.Context, string, string)) {
	s.projectTurnCompletedObserver = observer
}

// ClearProjectCoordinatorNativeSession clears provider resume identities before
// an enforced delegation mode change starts a fresh native session.
// SetProjectWorkerChatAdmitter wires the project review guard consulted for
// operator chat input to direct project workers.
func (s *Service) SetProjectWorkerChatAdmitter(admitter func(context.Context, string, string, string) error) {
	s.projectWorkerChatAdmitter = admitter
}

// SetProjectPendingInputChecker installs the queue-level pending-input probe
// used by project worker review and coordinator mode-change guards.
func (s *Service) SetProjectPendingInputChecker(checker func(context.Context, string) (bool, error)) {
	s.projectPendingInputChecker = checker
}

// ProjectWorkerHasPendingInput reports durable clarification questions or
// queued input that block acceptance and coordinator mode changes.
func (s *Service) ProjectWorkerHasPendingInput(ctx context.Context, taskID string) (bool, error) {
	if s == nil || taskID == "" || s.messages == nil || s.projectPendingInputChecker == nil {
		return false, errors.New("project input inventory is unavailable")
	}
	sessions, err := s.ListTaskSessions(ctx, taskID)
	if err != nil {
		return false, err
	}
	ids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		if session == nil || session.ID == "" {
			return false, errors.New("project session identity is incomplete")
		}
		ids = append(ids, session.ID)
	}
	pending, err := s.GetPendingActionsForSessions(ctx, ids)
	if err != nil || len(pending) > 0 {
		return len(pending) > 0, err
	}
	return s.projectPendingInputChecker(ctx, taskID)
}

// AdmitProjectWorkerChat serially advances a project worker generation on chat
// admission and rejects cleanup-blocked input before side effects.
func (s *Service) AdmitProjectWorkerChat(ctx context.Context, taskID string) error {
	if s.projectWorkerChatAdmitter == nil || s.tasks == nil {
		return nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil || task == nil || task.AgentProjectID == "" || task.ParentID == "" || task.AgentProjectTier == models.AgentProjectTierCoordinator {
		return nil
	}
	return s.projectWorkerChatAdmitter(ctx, task.WorkspaceID, task.AgentProjectID, task.ID)
}

func (s *Service) ClearProjectCoordinatorNativeSession(ctx context.Context, sessionID string) error {
	if s.sessions == nil {
		return nil
	}
	for _, key := range []string{
		"acp_session_id", "downstream_acp_session_id", "native_session_id", "provider_session_id",
		"kandev_project_delegation_enforced", "kandev.project_delegation",
	} {
		if err := s.sessions.SetSessionMetadataKey(ctx, sessionID, key, nil); err != nil {
			return err
		}
	}
	session, err := s.sessions.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.DownstreamACPSessionID == "" {
		return nil
	}
	session.DownstreamACPSessionID = ""
	return s.sessions.UpdateTaskSession(ctx, session)
}

func (s *Service) SetAgentProjectContextPathResolver(resolver func(string) (string, error)) {
	s.agentProjectContextPathResolver = resolver
}

func (s *Service) SetAgentProjectPrimaryRepositoryIDResolver(
	resolver func(context.Context, string, string) (string, error),
) {
	s.agentProjectPrimaryRepositoryIDResolver = resolver
}

// AutoArchiveCoordinator owns the full lifecycle transition for automatic
// archive candidates, including workspace-group membership release and
// resource cleanup.
type AutoArchiveCoordinator interface {
	ArchiveAutoTask(ctx context.Context, candidate *models.Task) (*CascadeOutcome, error)
}

// WorkflowTaskArchiveCoordinator routes workflow deletion through the same
// lifecycle path as user archive requests.
type WorkflowTaskArchiveCoordinator interface {
	ArchiveTaskTree(ctx context.Context, rootID string, cascade bool) (*CascadeOutcome, error)
}

// TaskLifecycleCoordinator owns destructive task lifecycle transitions that
// must release workspace-group state before or alongside deleting the task.
type TaskLifecycleCoordinator interface {
	DeleteTaskTree(ctx context.Context, rootID string, cascade bool) (*CascadeOutcome, error)
}

type taskLifecycleCoordinatorWithReason interface {
	DeleteTaskTreeWithReason(ctx context.Context, rootID string, cascade bool, reason string) (*CascadeOutcome, error)
}

// WorkspacePolicyMembershipReleaser removes a task's workspace-group
// membership after a post-create rollback. It is an optional companion to
// WorkspacePolicyAttacher because lightweight task-service test harnesses may
// not persist workspace groups.
type WorkspacePolicyMembershipReleaser interface {
	ReleaseWorkspacePolicy(ctx context.Context, taskID, reason string) error
}

// SetAttachmentService wires the file-backed prompt attachment owner into the
// task service. It is optional for focused unit-test harnesses that never send
// file-backed descriptors.
func (s *Service) SetAttachmentService(attachments *AttachmentService) {
	s.attachmentSvc = attachments
}

// AttachmentService returns the optional file-backed attachment owner wired
// into this task service. It lets route and maintenance composition reuse the
// same storage boundary instead of creating competing service instances.
func (s *Service) AttachmentService() *AttachmentService {
	return s.attachmentSvc
}

// AttachmentRepository returns the attachment registry repository used by the
// task service. It is exposed for composition of the storage maintenance hook.
func (s *Service) AttachmentRepository() repository.AttachmentRepository {
	return s.attachments
}

// SetSecretStore wires metadata-only validation for shared executor profiles.
// Workspace-scoped secret references are rejected before a profile is saved.
func (s *Service) SetSecretStore(secretStore secrets.SecretStore) {
	s.secretStore = secretStore
}

// SetExecutorProviderCatalog wires the plugin-owned remote executor catalog.
// The narrow model interface keeps task orchestration independent of plugins.
func (s *Service) SetExecutorProviderCatalog(catalog models.ExecutorProviderCatalog) {
	s.executorProviderCatalog = catalog
}

// SetWorkspaceSecretDeleter wires workspace-secret cleanup to workspace
// deletion. The callback runs only after the repository cascade succeeds.
func (s *Service) SetWorkspaceSecretDeleter(deleter WorkspaceSecretDeleter) {
	s.workspaceSecretDeleter = deleter
}

func (s *Service) SetWorkspaceRepositoryRecentUseDeleter(deleter WorkspaceRepositoryRecentUseDeleter) {
	s.workspaceRepositoryRecentUseDeleter = deleter
}

// SetWorkspacePolicyAttacher installs the canonical child-workspace
// coordinator used by every CreateTask caller.
func (s *Service) SetWorkspacePolicyAttacher(attacher WorkspacePolicyAttacher) {
	s.workspacePolicyAttacher = attacher
}

// SetProjectRepositorySourceReader wires the Office-owned project source
// lookup used when a root task omits its repository selection.
func (s *Service) SetProjectRepositorySourceReader(reader ProjectRepositorySourceReader) {
	s.projectRepositorySourceReader = reader
}

// SetProjectWorkspaceReader wires Office project membership validation for
// task creation paths that explicitly select a project.
func (s *Service) SetProjectWorkspaceReader(reader ProjectWorkspaceReader) {
	s.projectWorkspaceReader = reader
}

// SetTaskLifecycleCoordinator installs the canonical destructive task
// transition used by automatic cleanup callers.
func (s *Service) SetTaskLifecycleCoordinator(coordinator TaskLifecycleCoordinator) {
	s.taskLifecycleCoordinator = coordinator
}

// DeleteTaskWithLifecycle deletes a task through the canonical coordinator
// when one is wired, preserving the legacy service path for isolated callers.
func (s *Service) DeleteTaskWithLifecycle(ctx context.Context, id string) error {
	if s.taskLifecycleCoordinator == nil {
		return s.DeleteTask(ctx, id)
	}
	_, err := s.taskLifecycleCoordinator.DeleteTaskTree(ctx, id, false)
	var postCommitErr *CascadePostCommitError
	if errors.As(err, &postCommitErr) {
		return nil
	}
	return err
}

// DeleteCreatedTask compensates a failed creation. It deletes the task only
// while the task is still in the workspace it was created in.
func (s *Service) DeleteCreatedTask(ctx context.Context, id, workspaceID string) error {
	coordinator, ok := s.taskLifecycleCoordinator.(workspaceFencedDeleter)
	if !ok {
		if s.taskLeftWorkspace(ctx, id, workspaceID) {
			return fmt.Errorf("%w: %s", repository.ErrTaskNotFound, id)
		}
		return s.DeleteTaskWithLifecycle(ctx, id)
	}
	_, err := coordinator.DeleteTaskTreeWithOptionsForExternalManagement(ctx, id, false, DeleteTaskOptions{},
		func(_ context.Context, taskID, currentWorkspaceID string) error {
			if taskID == id && currentWorkspaceID != workspaceID {
				return fmt.Errorf("%w: %s", repository.ErrTaskNotFound, id)
			}
			return nil
		})
	var postCommitErr *CascadePostCommitError
	if errors.As(err, &postCommitErr) {
		return nil
	}
	return err
}

type workspaceFencedDeleter interface {
	DeleteTaskTreeWithOptionsForExternalManagement(
		ctx context.Context, rootID string, cascade bool, options DeleteTaskOptions, authorize ExternalTaskLifecycleAuthorizer,
	) (*CascadeOutcome, error)
}

// ReserveTaskPlacement holds a task in its workspace until the returned
// release. Work that changes the task's repositories outside a runtime takes it
// before its first external effect and uses the returned context.
func (s *Service) ReserveTaskPlacement(ctx context.Context, taskID, workspaceID string) (context.Context, func(), error) {
	reserver, ok := s.tasks.(interface {
		ReserveTaskPlacement(ctx context.Context, taskID, expectedWorkspaceID string) (context.Context, func(context.Context) error, error)
	})
	if !ok {
		return ctx, func() {}, nil
	}
	held, release, err := reserver.ReserveTaskPlacement(ctx, taskID, workspaceID)
	if err != nil {
		return nil, nil, err
	}
	return held, func() {
		if err := release(context.WithoutCancel(ctx)); err != nil {
			s.logger.Warn("failed to release task placement; it expires on its own",
				zap.String("task_id", taskID), zap.Error(err))
		}
	}, nil
}

// holdTaskRepositories reserves the task in the workspace its caller was
// authorized for. A task that has left it is reported as missing. The workspace
// is empty for a caller that is not limited to one; it gets the current one.
func (s *Service) holdTaskRepositories(
	ctx context.Context, taskID, authorizedWorkspaceID string,
) (context.Context, func(), error) {
	if authorizedWorkspaceID == "" && s.tasks != nil {
		if task, err := s.tasks.GetTask(ctx, taskID); err == nil && task != nil {
			authorizedWorkspaceID = task.WorkspaceID
		}
	}
	held, release, err := s.ReserveTaskPlacement(ctx, taskID, authorizedWorkspaceID)
	if errors.Is(err, repoerrors.ErrTaskRepositoryPlacementChanged) {
		return nil, nil, fmt.Errorf("%w: %w", repository.ErrTaskNotFound, err)
	}
	return held, release, err
}

// holdTaskWhilePossible is holdTaskRepositories for a change of the task's own
// rows, which nothing would repeat later. It continues without a reservation
// that cannot be stored.
func (s *Service) holdTaskWhilePossible(
	ctx context.Context, taskID, authorizedWorkspaceID string,
) (context.Context, func(), error) {
	held, release, err := s.holdTaskRepositories(ctx, taskID, authorizedWorkspaceID)
	if repoerrors.ReservationUnavailable(ctx, err) {
		s.logger.Warn("task changes without being held",
			zap.String("task_id", taskID), zap.Error(err))
		return ctx, func() {}, nil
	}
	return held, release, err
}

// DeleteTaskWithLifecycleAndReason preserves deletion attribution when the
// configured coordinator supports reason-aware task-deleted events.
func (s *Service) DeleteTaskWithLifecycleAndReason(ctx context.Context, id, reason string) error {
	if s.taskLifecycleCoordinator == nil {
		return s.DeleteTaskWithReason(ctx, id, reason)
	}
	if coordinator, ok := s.taskLifecycleCoordinator.(taskLifecycleCoordinatorWithReason); ok {
		_, err := coordinator.DeleteTaskTreeWithReason(ctx, id, false, reason)
		var postCommitErr *CascadePostCommitError
		if errors.As(err, &postCommitErr) {
			return nil
		}
		return err
	}
	return s.DeleteTaskWithLifecycle(ctx, id)
}

// SetAutoArchiveCoordinator installs the lifecycle coordinator used by the
// automatic archive loop.
func (s *Service) SetAutoArchiveCoordinator(coordinator AutoArchiveCoordinator) {
	s.autoArchiveCoordinator = coordinator
}

// SetWorkflowTaskArchiveCoordinator installs the shared archive lifecycle used
// when deleting a workflow.
func (s *Service) SetWorkflowTaskArchiveCoordinator(coordinator WorkflowTaskArchiveCoordinator) {
	s.workflowTaskArchiveCoordinator = coordinator
}

// SetMCPSelectionWriter wires task-scope MCP persistence. It is optional so
// focused task-service users can keep the existing task contract.
func (s *Service) SetMCPSelectionWriter(writer MCPSelectionWriter) {
	s.mcpSelectionWriter = writer
}

// NewService creates a new task service
func NewService(repos Repos, eventBus bus.EventBus, log *logger.Logger, discoveryConfig RepositoryDiscoveryConfig) *Service {
	svc := &Service{
		workspaces:                    repos.Workspaces,
		tasks:                         repos.Tasks,
		taskRepos:                     repos.TaskRepos,
		workspaceFolders:              repos.WorkspaceFolders,
		workflows:                     repos.Workflows,
		messages:                      repos.Messages,
		attachments:                   repos.Attachments,
		turns:                         repos.Turns,
		turnChanges:                   repos.TurnChanges,
		sessions:                      repos.Sessions,
		gitSnapshots:                  repos.GitSnapshots,
		repoEntities:                  repos.RepoEntities,
		desktopRootStore:              repos.DiscoveryRoots,
		repositorySets:                repos.RepositorySets,
		branchPolicies:                repos.BranchPolicies,
		repositoryCleanup:             repos.RepositoryCleanup,
		executors:                     repos.Executors,
		environments:                  repos.Environments,
		taskEnvironments:              repos.TaskEnvironments,
		reviews:                       repos.Reviews,
		resourceCleanups:              repos.ResourceCleanups,
		statusSummaries:               repos.StatusSummaries,
		taskActivity:                  repos.TaskActivity,
		subagentContexts:              repos.SubagentContexts,
		usage:                         repos.Usage,
		backgroundWork:                repos.BackgroundWork,
		recoveryOperations:            repos.RecoveryOperations,
		agentProfiles:                 repos.AgentProfiles,
		agentProfileExecutorValidator: repos.AgentProfileExecutorValidator,
		eventBus:                      eventBus,
		logger:                        log,
		discoveryConfig:               discoveryConfig,
		discoveryCache:                make(map[string]discoveryCacheEntry),
		discoveryRootCache:            make(map[string]discoveryRootCacheEntry),
		discoveryFlights:              make(map[string]*discoveryFlight),
		discoveryNow:                  time.Now,
		filesystemWarnings:            fsdiagnostics.NewWarningLimiter(0),
		branchFetcher:                 newBranchFetcher(log.Zap()),
		lastTaskActivity:              make(map[string]v1.ForegroundActivity),
		lastTaskSubagentCount:         make(map[string]int),
		stallNotifiedSessions:         make(map[string]map[string]struct{}),
		taskDeletePreviews:            make(map[string]taskDeletePreview),
		managementClaimLocks:          parentMutex{locks: make(map[string]*sync.Mutex)},
		// Focused service tests do not run backend composition. Production
		// replaces this fallback with a database-allocated generation.
		pendingActionProjectionEpoch:    "1",
		pendingActionProjectionObserved: make(map[string]pendingActionProjectionState),
		pendingActionSnapshotValues:     make(map[string]pendingActionProjectionState),
		lastPendingActionProjections:    make(map[string]pendingActionProjectionState),
	}
	svc.recoveryOperationRunnerID = uuid.NewString()
	svc.recoveryOperationRunners = make(map[string]*workspaceRecoveryRunner)
	return svc
}

// SetWorktreeCleanup sets the worktree cleanup handler for task deletion.
func (s *Service) SetWorktreeCleanup(cleanup WorktreeCleanup) {
	s.worktreeCleanup = cleanup
}

// SetCanvasCleanup wires lifecycle cleanup for plugin-backed canvases.
func (s *Service) SetCanvasCleanup(cleanup CanvasCleanup) {
	s.canvasCleanup = cleanup
}

func (s *Service) setCleanupDoneForTestHook(ch chan struct{}) {
	s.cleanupDoneForTest = ch
}

// SetBranchMaterializer wires the mid-session worktree materializer for
// AddBranchToTask. It may be unset for pre-launch tasks, whose worktrees are
// created on the next session launch; live tasks require the materializer.
func (s *Service) SetBranchMaterializer(m BranchMaterializer) {
	s.branchMaterializer = m
}

func (s *Service) SetWorkspaceSourceMaterializer(m WorkspaceSourceMaterializer) {
	s.workspaceSourceMaterializer = m
}

// SetWorkspaceSourceRescanner wires live tracker updates for adoption and
// detach. Optional — without it, attachment rows persist and the next session
// launch builds the tracker graph from the inventory.
func (s *Service) SetWorkspaceSourceRescanner(r WorkspaceSourceRescanner) {
	s.workspaceSourceRescanner = r
}

// SetNestedWorkspaceExclusioner wires the managed Git exclude used when a
// task root is nested inside another attached checkout.
func (s *Service) SetNestedWorkspaceExclusioner(e NestedWorkspaceExclusioner) {
	s.nestedWorkspaceExclusioner = e
}

// SetWorkspaceSourceProviderRefresher wires the best-effort live MCP provider
// reconciliation used after workspace-source and legacy branch attachments.
func (s *Service) SetWorkspaceSourceProviderRefresher(r WorkspaceSourceProviderRefresher) {
	s.workspaceSourceProviderRefresher = r
}

// SetAgentBaseBranchPusher wires the live-update push for
// UpdateRepositoryBaseBranch. Optional — when unset, the persisted DB value
// is the source of truth and the new base branch takes effect at next
// session launch.
func (s *Service) SetAgentBaseBranchPusher(p AgentBaseBranchPusher) {
	s.baseBranchPusher = p
}

// SetAgentComparisonTargetPusher wires the live-update push for provider PR
// and MR reconciliation. Optional: when unset, the persisted attachment
// metadata remains authoritative and is hydrated at the next launch.
func (s *Service) SetAgentComparisonTargetPusher(p AgentComparisonTargetPusher) {
	s.comparisonTargetPusher = p
}

// SetProviderDefaultBranchProber wires the synchronous default-branch probe
// used by AddBranchToTask's GitHub-URL resolution. Optional — when unset,
// add_branch with a provider URL and no base_branch falls through to the
// "cannot resolve base_branch" rejection instead of persisting an empty row.
func (s *Service) SetProviderDefaultBranchProber(p ProviderDefaultBranchProber) {
	s.providerProber = p
}

// SetExecutionStopper wires the task execution stopper (orchestrator).
func (s *Service) SetExecutionStopper(stopper TaskExecutionStopper) {
	s.executionStopper = stopper
}

// SetSessionExecutionRegistry wires the live-execution reader (agent runtime
// lifecycle manager) used by the session reconciliation sweep to distinguish
// an active session whose backing actor is still registered in this process
// from one whose actor is gone. Optional: without it the sweep's active-task
// pass (stall detection and orphaned-session healing) is skipped rather than
// guessing, because "no live execution" cannot be verified.
func (s *Service) SetSessionExecutionRegistry(registry SessionExecutionRegistry) {
	s.sessionExecutionRegistry = registry
}

// SetStallDetectionThreshold configures the event-silence window after which
// the session reconciliation sweep classifies an execution-less active
// session as stalled (tasks.stallDetectionThreshold, default 2h). Non-positive
// values keep the default. The orphaned-session healing grace window is
// derived from this threshold (twice its value).
func (s *Service) SetStallDetectionThreshold(threshold time.Duration) {
	if threshold <= 0 {
		return
	}
	s.stallDetectionThreshold = threshold
}

// SetClarificationCanceller wires terminal clarification cleanup for session
// transitions owned by the task service.
func (s *Service) SetClarificationCanceller(canceller TerminalClarificationCanceller) {
	s.clarificationCanceller = canceller
}

// SetParkedProjectionCanceller wires parked-projection cleanup (orchestrator)
// for session terminations driven by the task service's own bulk paths —
// archive cancellation and delete cascade — which never pass through the
// orchestrator's per-session state-transition chokepoint.
func (s *Service) SetParkedProjectionCanceller(canceller ParkedProjectionCanceller) {
	s.parkedProjectionCanceller = canceller
}

// SetSessionCeilingReleaser wires session-ceiling release (orchestrator) for
// the same task service-owned bulk paths SetParkedProjectionCanceller covers.
func (s *Service) SetSessionCeilingReleaser(releaser SessionCeilingReleaser) {
	s.sessionCeilingReleaser = releaser
}

// SetRowLivenessProber wires the runtime-aware executors_running liveness probe
// (satisfied by the lifecycle adapter). It is optional; when unwired, cleanup
// treats every row as Unknown.
func (s *Service) SetRowLivenessProber(prober TaskRowLivenessProber) {
	s.rowLivenessProber = prober
}

// SetExecutionLivenessChecker wires the in-memory execution-store lookup
// (satisfied by the lifecycle adapter) used by the orphan-session
// reconciliation sweep. It is optional; when unwired the sweep is inert,
// because absent-from-store is its only local dead signal. Production also
// wires SetPendingRemoteRecoveryChecker so a remote owner absent from this
// process's execution store is not mistaken for a dead session.
func (s *Service) SetExecutionLivenessChecker(checker TaskExecutionLivenessChecker) {
	s.executionLivenessChecker = checker
}

// SetPendingRemoteRecoveryChecker wires the exact remote owner lookup used by
// reconciliation to avoid settling a session whose remote execution is still
// awaiting authenticated recovery. The callback receives the persisted
// executor identity observed for the session; it must not perform recovery.
func (s *Service) SetPendingRemoteRecoveryChecker(checker func(sessionID, executionID string) bool) {
	s.pendingRemoteRecoveryChecker = checker
}

// SetContextWindowResetter wires the guarded context-window reset callback
// owned by the orchestrator. It is optional for isolated task-service users;
// those callers fall back to clearing the session metadata directly.
func (s *Service) SetContextWindowResetter(resetter func(context.Context, string) error) {
	s.contextWindowResetter = resetter
}

func (s *Service) resetContextWindow(ctx context.Context, sessionID string) error {
	if s.contextWindowResetter != nil {
		return s.contextWindowResetter(ctx, sessionID)
	}
	return s.sessions.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyContextWindow, nil)
}

func (s *Service) SetTaskResourceCleanupActivityGate(gate TaskResourceCleanupActivityGate) {
	s.cleanupActivity = gate
}

// SetGitArchiveCapture wires the git archive capture handler.
func (s *Service) SetGitArchiveCapture(capture GitArchiveCapture) {
	s.gitArchiveCapture = capture
}

// SetWorkflowStepCreator wires the workflow step creator for workflow creation.
func (s *Service) SetWorkflowStepCreator(creator WorkflowStepCreator) {
	s.workflowStepCreator = creator
}

// SetExecutorSaveObserver wires the observer notified after every executor
// create/update commits. Optional — a Service with no observer wired saves
// executors exactly as before.
func (s *Service) SetExecutorSaveObserver(observer ExecutorSaveObserver) {
	s.executorSaveObserver = observer
}

func (s *Service) SetWorkspaceBootstrapper(bootstrapper WorkspaceBootstrapper) {
	s.workspaceBootstrapper = bootstrapper
}

// SetWorkspaceDefaultsInitializer wires the integration initializer used by
// workspace creation. It is optional so the task service remains usable in
// deployments without GitHub.
func (s *Service) SetWorkspaceDefaultsInitializer(initializer WorkspaceDefaultsInitializer) {
	s.workspaceDefaultsInitializer = initializer
}

// SetWorkflowStepGetter wires the workflow step getter for MoveTask.
func (s *Service) SetWorkflowStepGetter(getter WorkflowStepGetter) {
	s.workflowStepGetter = getter
}

// SetWorkflowMovePreflight wires the orchestrator's synchronous destination
// lifecycle validation for task moves. It is optional for standalone task
// service users and tests.
func (s *Service) SetWorkflowMovePreflight(preflight WorkflowMovePreflight) {
	s.workflowMovePreflight = preflight
}

// SetStartStepResolver wires the start step resolver for CreateTask.
func (s *Service) SetStartStepResolver(resolver StartStepResolver) {
	s.startStepResolver = resolver
}

// SetStepHistoryRecorder wires the ADR 0015 audit-trail writer for manual
// step transitions (MoveTaskWithOptions). Optional.
func (s *Service) SetStepHistoryRecorder(recorder StepHistoryRecorder) {
	s.stepHistoryRecorder = recorder
}

// SetContributionDestinationPreparer wires the optional server-side
// publication-route preparation used by managed Improve Kandev tasks.
func (s *Service) SetContributionDestinationPreparer(preparer ContributionDestinationPreparer) {
	s.contributionDestinationPreparer = preparer
}

// SetPRTaskResolver wires the GitHub PR→task resolver for PR-number search.
// Optional — when unset, search by PR number is a no-op.
// SetTurnChangeContentService installs the source-aware historical reader so
// Git-backed turns and legacy SQL rows share one read path.
func (s *Service) SetTurnChangeContentService(content *changes.ContentService) {
	s.turnChangeContent = content
}

// TurnChangePreservationRetrier owns bounded retries of pending terminal
// preservation without extending the agent-running indicator.
type TurnChangePreservationRetrier interface {
	RetryPending(context.Context) (changes.PreservationRetryResult, error)
}

func (s *Service) SetTurnChangePreservationRetrier(retrier TurnChangePreservationRetrier) {
	s.turnChangePreservationRetrier = retrier
}

// TurnHistoryCleanup drains task/session deletion ref receipts without policy.
type TurnHistoryCleanup interface {
	CleanupDeletionIntents(context.Context) (int64, error)
}

func (s *Service) SetTurnHistoryCleanup(cleanup TurnHistoryCleanup) {
	s.turnHistoryCleanup = cleanup
}

func (s *Service) SetPRTaskResolver(resolver PRTaskResolver) {
	s.prTaskResolver = resolver
}

// SetQuickChatDir sets the directory for quick-chat workspaces.
// When set, task cleanup deletes the session directory under this path for all tasks.
func (s *Service) SetQuickChatDir(dir string) {
	s.quickChatDir = dir
}

// RemoteBranchSource is the host-verified identity of a provider-backed
// workspace repository. Callers must derive it from persisted repository data.
type RemoteBranchSource struct {
	WorkspaceID          string
	Provider             string
	ProviderHost         string
	ProviderScope        string
	ProviderRepositoryID string
	Owner                string
	Name                 string
	RemoteURL            string
	DefaultBranch        string
}

// RemoteBranchLister fetches branches from a provider's remote API without
// needing a local clone. Used by ListBranches so a repo that is
// registered as remote ("Remote" badge in the UI) can serve branches before
// or even without the orchestrator finishing its clone.
type RemoteBranchLister interface {
	ListRepoBranches(ctx context.Context, source RemoteBranchSource) ([]Branch, error)
}

// SetRemoteBranchLister wires the provider-neutral remote branch source.
func (s *Service) SetRemoteBranchLister(lister RemoteBranchLister) {
	s.remoteBranchLister = lister
}

// RemoteOriginBranchLister lists heads from a host checkout's configured
// origin using the workspace-scoped Git credential boundary.
type RemoteOriginBranchLister interface {
	ListLocalOriginBranches(
		ctx context.Context,
		repositoryPath string,
		request repoclone.GitCredentialRequest,
	) ([]string, error)
}

// SetRemoteOriginBranchLister wires authenticated origin inspection for local
// repositories selected by clone-capable executors.
func (s *Service) SetRemoteOriginBranchLister(lister RemoteOriginBranchLister) {
	s.remoteOriginBranchLister = lister
}

// SetRepositorySelectionResolver wires server-side inspection for first-use
// plugin repository selections. The resolver is optional for focused callers;
// plugin selections fail closed when it is not wired.
func (s *Service) SetRepositorySelectionResolver(resolver RepositorySelectionResolver) {
	s.repositorySelectionResolver = resolver
}

// SetPluginInsecureHTTPPolicy wires the live, read-only per-provider opt-in
// policy owned by the plugin service. A nil policy means HTTPS-only.
func (s *Service) SetPluginInsecureHTTPPolicy(policy func(string) bool) {
	s.pluginInsecureHTTPPolicy = policy
}

func (s *Service) allowsInsecureHTTPForProvider(providerID string) bool {
	if s.pluginInsecureHTTPPolicy == nil {
		return false
	}
	return s.pluginInsecureHTTPPolicy(providerID)
}

// RepoCloneLocation reports the base path the orchestrator clones repos into
// (e.g. ~/.kandev/repos or KANDEV_REPOCLONE_BASEPATH). Listing local branches
// for a cloned repo requires that path to be allow-listed by
// discoveryRoots(); without this hook clones to a custom basepath silently
// fall outside the allow-list and branch listing returns no results.
type RepoCloneLocation interface {
	ExpandedBasePath() (string, error)
}

// SetRepoCloneLocation wires the cloner so its base path is treated as an
// implicit discovery root.
func (s *Service) SetRepoCloneLocation(loc RepoCloneLocation) {
	s.repoCloneLocation = loc
}
