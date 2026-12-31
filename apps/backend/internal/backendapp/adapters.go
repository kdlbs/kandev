package backendapp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/registry"
	runtimeapi "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agent/runtime/agentctl"
	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/clarification"
	"github.com/kandev/kandev/internal/common/logger"
	githubsvc "github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/mcp/origin"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	taskhandlers "github.com/kandev/kandev/internal/task/handlers"
	"github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/worktree/copyfiles"
	"github.com/kandev/kandev/pkg/api/v1"
)

// canvasAgentCtlClient is the small agentctl surface shared by canvas
// authoring and browser-initiated canvas editing. The concrete runtime client
// stays behind this adapter so higher-level services do not couple to the
// lifecycle or agentctl implementation packages.
type canvasAgentCtlClient interface {
	CreateFile(context.Context, string, string) (*streams.FileCreateResponse, error)
	ApplyFileDiff(context.Context, string, string, string, string, *string) (*streams.FileUpdateResponse, error)
	DeleteFile(context.Context, string, string) (*streams.FileDeleteResponse, error)
	RenameFile(context.Context, string, string, string) (*streams.FileRenameResponse, error)
	StreamCanvasSource(context.Context, string) (io.ReadCloser, error)
	CopyFiles(context.Context, string, []copyfiles.Entry) (canvasCopyFilesResult, error)
}

type canvasCopyFilesResult struct {
	Warnings []string
	Present  bool
}

type canvasEditAgentCtl interface {
	CopyFiles(context.Context, string, []copyfiles.Entry) (canvasCopyFilesResult, error)
}

type canvasAgentExecution struct {
	TaskID    string
	SessionID string
	client    canvasAgentCtlClient
}

func (e *canvasAgentExecution) GetAgentCtlClient() canvasAgentCtlClient {
	if e == nil {
		return nil
	}
	return e.client
}

type canvasExecutionResolver interface {
	ResolveCanvasExecution(string) (*canvasAgentExecution, error)
}

type canvasEditExecutionResolver interface {
	ResolveAgentCtl(string) (canvasEditAgentCtl, error)
}

// lifecycleCanvasExecutionResolver is the approved low-level adapter from
// the lifecycle manager to the canvas services. Keep direct runtime imports
// here, at the boundary, instead of spreading them through feature code.
type lifecycleCanvasExecutionResolver struct {
	manager *lifecycle.Manager
}

func (r lifecycleCanvasExecutionResolver) ResolveCanvasExecution(executionID string) (*canvasAgentExecution, error) {
	if r.manager == nil || executionID == "" {
		return nil, errors.New("agent execution is unavailable")
	}
	execution, ok := r.manager.GetExecution(executionID)
	if !ok || execution == nil {
		return nil, errors.New("agent execution is unavailable")
	}
	client, release := execution.AcquireAgentCtlClient()
	if client == nil {
		release()
		return nil, errors.New("agent execution is unavailable")
	}
	release()
	return &canvasAgentExecution{
		TaskID: execution.TaskID, SessionID: execution.SessionID,
		client: canvasAgentCtlAdapter{acquire: execution.AcquireAgentCtlClient},
	}, nil
}

func (r lifecycleCanvasExecutionResolver) ResolveAgentCtl(executionID string) (canvasEditAgentCtl, error) {
	execution, err := r.ResolveCanvasExecution(executionID)
	if err != nil {
		return nil, err
	}
	return execution.GetAgentCtlClient(), nil
}

type canvasAgentCtlAdapter struct {
	client  *client.Client
	acquire func() (*client.Client, func())
}

func (a canvasAgentCtlAdapter) acquireClient() (*client.Client, func(), error) {
	if a.acquire != nil {
		client, release := a.acquire()
		if client == nil {
			release()
			return nil, func() {}, errors.New("agentctl client is unavailable")
		}
		return client, release, nil
	}
	if a.client == nil {
		return nil, func() {}, errors.New("agentctl client is unavailable")
	}
	return a.client, func() {}, nil
}

func (a canvasAgentCtlAdapter) CreateFile(ctx context.Context, path, repo string) (*streams.FileCreateResponse, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return nil, err
	}
	defer release()
	return client.CreateFile(ctx, path, repo)
}

func (a canvasAgentCtlAdapter) ApplyFileDiff(ctx context.Context, path, diff, originalHash, repo string, desiredContent *string) (*streams.FileUpdateResponse, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return nil, err
	}
	defer release()
	return client.ApplyFileDiff(ctx, path, diff, originalHash, repo, desiredContent)
}

func (a canvasAgentCtlAdapter) DeleteFile(ctx context.Context, path, repo string) (*streams.FileDeleteResponse, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return nil, err
	}
	defer release()
	return client.DeleteFile(ctx, path, repo)
}

func (a canvasAgentCtlAdapter) RenameFile(ctx context.Context, oldPath, newPath, repo string) (*streams.FileRenameResponse, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return nil, err
	}
	defer release()
	return client.RenameFile(ctx, oldPath, newPath, repo)
}

func (a canvasAgentCtlAdapter) StreamCanvasSource(ctx context.Context, root string) (io.ReadCloser, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return nil, err
	}
	stream, err := client.StreamCanvasSource(ctx, root)
	if err != nil {
		release()
		return nil, err
	}
	if stream == nil {
		release()
		return nil, errors.New("agentctl returned an empty source stream")
	}
	return &canvasSourceReadCloser{ReadCloser: stream, release: release}, nil
}

func (a canvasAgentCtlAdapter) CopyFiles(ctx context.Context, repo string, entries []copyfiles.Entry) (canvasCopyFilesResult, error) {
	client, release, err := a.acquireClient()
	if err != nil {
		return canvasCopyFilesResult{}, err
	}
	defer release()
	response, err := client.CopyFiles(ctx, repo, entries)
	if response == nil {
		return canvasCopyFilesResult{}, err
	}
	return canvasCopyFilesResult{Warnings: append([]string(nil), response.Warnings...), Present: true}, err
}

type canvasSourceReadCloser struct {
	io.ReadCloser
	release func()
	once    sync.Once
}

func (r *canvasSourceReadCloser) releaseClient() {
	r.once.Do(r.release)
}

func (r *canvasSourceReadCloser) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if err != nil {
		r.releaseClient()
	}
	return n, err
}

func (r *canvasSourceReadCloser) Close() error {
	err := r.ReadCloser.Close()
	r.releaseClient()
	return err
}

// taskGetterRepo is the minimal interface needed by the scheduler adapter.
type taskGetterRepo interface {
	GetTask(ctx context.Context, id string) (*models.Task, error)
}

// taskRepositoryAdapter adapts the task repository for the orchestrator's scheduler
type taskRepositoryAdapter struct {
	repo taskGetterRepo
	svc  *taskservice.Service
}

// GetTask retrieves a task by ID and converts it to API type
func (a *taskRepositoryAdapter) GetTask(ctx context.Context, taskID string) (*v1.Task, error) {
	task, err := a.repo.GetTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	return task.ToAPI(), nil
}

// UpdateTaskState updates task state via the service
func (a *taskRepositoryAdapter) UpdateTaskState(ctx context.Context, taskID string, state v1.TaskState) error {
	_, err := a.svc.UpdateTaskState(ctx, taskID, state)
	return err
}

// UpdateTaskStateIfCurrentIn transitions task state via the service when the
// current state is in allowed.
func (a *taskRepositoryAdapter) UpdateTaskStateIfCurrentIn(
	ctx context.Context, taskID string, state v1.TaskState, allowed []v1.TaskState,
) (bool, error) {
	return a.svc.UpdateTaskStateIfCurrentIn(ctx, taskID, state, allowed)
}

// UpdateTaskStateIfNotArchived is UpdateTaskStateIfCurrentIn without the
// prior-state constraint (see scheduler.TaskRepository doc).
func (a *taskRepositoryAdapter) UpdateTaskStateIfNotArchived(
	ctx context.Context, taskID string, state v1.TaskState,
) (bool, error) {
	return a.svc.UpdateTaskStateIfNotArchived(ctx, taskID, state)
}

func (a *taskRepositoryAdapter) UpdateTaskStateIfSessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
) (bool, error) {
	return a.svc.UpdateTaskStateIfSessionState(ctx, taskID, sessionID, expectedSessionState, state)
}

func (a *taskRepositoryAdapter) UpdateTaskStateIfPrimarySessionState(
	ctx context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
) (bool, error) {
	return a.svc.UpdateTaskStateIfPrimarySessionState(
		ctx, taskID, sessionID, expectedSessionState, state,
	)
}

// lifecycleAdapter adapts the lifecycle manager as an AgentManagerClient
type lifecycleAdapter struct {
	mgr      *lifecycle.Manager
	registry *registry.Registry
	logger   *logger.Logger
}

// orchestrator.Service.currentACPSessionID selects the generation-safety seam
// for resetAgentContext by asserting the agent manager to this unexported
// interface; that assertion fails silently at runtime if this method is
// missing or its signature drifts, leaving storeResumeToken's stale-event
// guard and the reset-failure reconcile permanently inert against a defunct
// or dead-wrong ACP session id. Pin the exact shape here so drift is a build
// error, not a silently-dead production guard.
//
// OwnsPromptActivity and GetPromptActivityForSession are pinned for the same
// reason: the stuck-signal watchdog (internal/orchestrator/stuck_signal_watchdog.go)
// and handleAgentStalled (internal/orchestrator/event_handlers_stall.go) both
// select their activity guards by asserting the agent manager to narrow
// unexported interfaces shaped like these two methods. Before this pin
// existed, lifecycleAdapter forwarded neither method, so both assertions
// failed silently in production: the watchdog's inactivity gate never
// engaged (WO-38 review), and handleAgentStalled's ActivityEpoch check
// always bailed out whenever a payload carried a nonzero epoch.
// SetWakeupHold is pinned because orchestrator.publishWakeupHold also uses a
// narrow optional interface; without this forwarder, persisted holds never
// reach the production lifecycle manager.
var _ interface {
	EnsureAgentStartedTurnResumed(context.Context, string) error
	SetWakeupHold(string, *models.WakeupHold)
	OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool
	GetPromptGenerationForSession(ctx context.Context, sessionID string) (uint64, error)
	AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool
	BlockBackgroundRequestsBySessionID(ctx context.Context, sessionID string) error
	GetACPSessionIDForSession(sessionID string) (string, bool)
	OwnsPromptActivity(sessionID, executionID string, generation, activityEpoch uint64) bool
	GetPromptActivityForSession(ctx context.Context, sessionID string) (executionID string, generation, activityEpoch uint64, lastActivityAt time.Time, err error)
	SuspendIdle(ctx context.Context, identity runtimeapi.IdleSuspensionIdentity) error
	CancelIdleSuspension(ctx context.Context, sessionID, executionID string) error
	ConfirmTerminalRuntimeUnavailable(ctx context.Context, expected *models.ExecutorRunning) bool
	CancelAgentForPrompt(ctx context.Context, sessionID, executionID string, generation, activityEpoch uint64) error
	PreparePassthroughRunning(sessionID string) (func(), error)
	RegisterInitialPromptDispatchCallbacks(executionID string, onDispatched, onFailure func()) error
} = (*lifecycleAdapter)(nil)
var _ runtimeapi.DurableDeliveryCapabilityReader = (*lifecycleAdapter)(nil)
var _ interface {
	InspectDeliveryRecordEvidence(context.Context, runtimeapi.DeliveryRecordEvidenceRequest) (*runtimeapi.DeliveryRecordEvidence, error)
	ReadDeliveryRecordSubmission(context.Context, runtimeapi.DeliveryRecordSubmissionRequest) (*runtimeapi.DeliveryRecordSubmission, error)
} = (*lifecycleAdapter)(nil)
var _ interface {
	RuntimeStorageObservation(string) (runtimeapi.RuntimeStorageObservation, bool)
} = (*lifecycleAdapter)(nil)

// newLifecycleAdapter creates a new lifecycle adapter
func newLifecycleAdapter(mgr *lifecycle.Manager, reg *registry.Registry, log *logger.Logger) *lifecycleAdapter {
	return &lifecycleAdapter{
		mgr:      mgr,
		registry: reg,
		logger:   log.WithFields(zap.String("component", "lifecycle_adapter")),
	}
}

// LaunchAgent creates a new agentctl instance for a task.
// Agent subprocess is NOT started - call StartAgentProcess() explicitly.
// wrapSessionRecoveryGuardError translates the raw lifecycle recovery-guard
// sentinels into an orchestrator.SessionRecoveryGuardError so callers outside
// internal/agent/runtime/ can distinguish a retryable in-progress recovery
// from a non-retryable unstoppable-agent condition without importing
// lifecycle directly. reason names the latest failed retry stage for a
// retryable refusal. Errors that are not guard-related pass through unchanged.
func wrapSessionRecoveryGuardError(err error, sessionID, reason string) error {
	switch {
	case errors.Is(err, lifecycle.ErrSessionRecoveryGuarded):
		return &orchestrator.SessionRecoveryGuardError{
			Cause: err, SessionID: sessionID, Retryable: true, Reason: reason,
		}
	case errors.Is(err, lifecycle.ErrSessionUnstoppableAgent):
		return &orchestrator.SessionRecoveryGuardError{Cause: err, SessionID: sessionID, Retryable: false}
	default:
		return err
	}
}

func (a *lifecycleAdapter) WorktreePreparationRoot(taskDirName string) (string, error) {
	manager := a.mgr.WorktreeManager()
	if manager == nil {
		return "", fmt.Errorf("worktree manager is unavailable")
	}
	return manager.PreparationRoot(taskDirName)
}

func (a *lifecycleAdapter) BeginRepositoryPreparation(ctx context.Context, taskID, sessionID string) (context.Context, func(error)) {
	return a.mgr.BeginRepositoryPreparation(ctx, taskID, sessionID)
}

func (a *lifecycleAdapter) LaunchAgent(ctx context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
	// WorkspacePath wins when set (repo-less task with picked folder); otherwise
	// fall back to RepositoryURL (legacy: this carries a local filesystem path
	// for the workspace). Empty is also valid — lifecycle manager creates a
	// scratch workspace.
	workspacePath := req.WorkspacePath
	if workspacePath == "" {
		workspacePath = req.RepositoryURL
	}
	officeProfileID := req.OfficeAgentProfileID
	if officeProfileID == "" {
		officeProfileID = req.AgentProfileID
	}
	launchReq := buildLifecycleLaunchRequest(req, workspacePath, officeProfileID)

	// Create the agentctl execution (does NOT start agent process)
	execution, err := a.mgr.Launch(ctx, launchReq)
	if err != nil {
		return nil, wrapSessionRecoveryGuardError(err, req.SessionID, a.mgr.SessionRecoveryGuardReason(req.SessionID))
	}

	// Extract worktree info from metadata if available
	metadata := execution.MetadataSnapshot()
	var worktreeID, worktreePath, worktreeBranch string
	var worktreeBranchOwner, worktreeIntegrationRef string
	if metadata != nil {
		if id, ok := metadata["worktree_id"].(string); ok {
			worktreeID = id
		}
		if path, ok := metadata["worktree_path"].(string); ok {
			worktreePath = path
		}
		if branch, ok := metadata["worktree_branch"].(string); ok {
			worktreeBranch = branch
		}
	}
	if execution.PrepareResult != nil {
		worktreeBranchOwner = execution.PrepareResult.WorktreeBranchOwner
		worktreeIntegrationRef = execution.PrepareResult.WorktreeIntegrationRef
	}

	// Surface per-repo worktree results from the prepare step so the orchestrator
	// can persist N TaskEnvironmentRepo / TaskSessionWorktree rows when multi-repo.
	var worktrees []executor.RepoWorktreeResult
	var requestedBaseBranch, baseBranch, baseBranchFallbackWarning string
	if execution.PrepareResult != nil {
		requestedBaseBranch = execution.PrepareResult.RequestedBaseBranch
		baseBranch = execution.PrepareResult.BaseBranch
		baseBranchFallbackWarning = execution.PrepareResult.BaseBranchFallbackWarning
		if execution.PrepareResult.WorktreePath != "" {
			worktreePath = execution.PrepareResult.WorktreePath
		} else if worktreePath == "" && execution.PrepareResult.WorktreeID != "" && len(execution.PrepareResult.Worktrees) == 0 {
			worktreePath = execution.PrepareResult.WorkspacePath
		}
	}
	if execution.PrepareResult != nil && len(execution.PrepareResult.Worktrees) > 0 {
		worktrees = make([]executor.RepoWorktreeResult, 0, len(execution.PrepareResult.Worktrees))
		for _, w := range execution.PrepareResult.Worktrees {
			worktrees = append(worktrees, executor.RepoWorktreeResult{
				TaskRepositoryID:          w.TaskRepositoryID,
				RepositoryID:              w.RepositoryID,
				WorkspaceRelativePath:     w.WorkspaceRelativePath,
				BranchSlug:                w.BranchSlug,
				WorktreeID:                w.WorktreeID,
				WorktreeBranch:            w.WorktreeBranch,
				WorktreeBranchOwner:       w.WorktreeBranchOwner,
				WorktreeIntegrationRef:    w.WorktreeIntegrationRef,
				WorktreePath:              w.WorktreePath,
				MainRepoGitDir:            w.MainRepoGitDir,
				RequestedBaseBranch:       w.RequestedBaseBranch,
				BaseBranch:                w.BaseBranch,
				BaseBranchFallbackWarning: w.BaseBranchFallbackWarning,
				ErrorMessage:              w.ErrorMessage,
			})
		}
	}

	return &executor.LaunchAgentResponse{
		AgentExecutionID:          execution.ID,
		ContainerID:               execution.ContainerID,
		Status:                    execution.Status,
		WorktreeID:                worktreeID,
		WorktreePath:              worktreePath,
		WorktreeBranch:            worktreeBranch,
		WorktreeBranchOwner:       worktreeBranchOwner,
		WorktreeIntegrationRef:    worktreeIntegrationRef,
		RequestedBaseBranch:       requestedBaseBranch,
		BaseBranch:                baseBranch,
		BaseBranchFallbackWarning: baseBranchFallbackWarning,
		WorkspacePath:             execution.WorkspacePath,
		Metadata:                  metadata,
		PrepareResult:             execution.PrepareResult,
		Worktrees:                 worktrees,
	}, nil
}

func buildLifecycleLaunchRequest(
	req *executor.LaunchAgentRequest, workspacePath, officeProfileID string,
) *lifecycle.LaunchRequest {
	workspaceLayout := req.WorkspaceLayout
	if req.NativeWorkspacePath != "" {
		workspaceLayout = req.NativeWorkspaceLayout
	}
	launchReq := &lifecycle.LaunchRequest{
		TaskID:                        req.TaskID,
		CausingRunID:                  req.CausingRunID,
		TaskScope:                     req.TaskScope,
		SessionSettingsPolicy:         lifecycleSessionSettingsPolicy(req.SessionSettingsPolicy),
		RequiredNativeConversationID:  req.RequiredNativeConversationID,
		RuntimeAdapterVersion:         req.RuntimeAdapterVersion,
		InterruptedSubmissionID:       req.InterruptedSubmissionID,
		InterruptedStreamID:           req.InterruptedStreamID,
		InterruptedHarnessGeneration:  req.InterruptedHarnessGeneration,
		CandidateExecutionID:          req.CandidateExecutionID,
		OnExecutionAllocated:          req.OnExecutionAllocated,
		WorkspaceID:                   req.WorkspaceID,
		SessionID:                     req.SessionID,
		TaskEnvironmentID:             req.TaskEnvironmentID,
		WorkspaceReuseRequired:        req.WorkspaceReuseRequired,
		TaskEnvironmentProvisioned:    req.TaskEnvironmentProvisioned,
		AllowBranchReplacement:        req.AllowBranchReplacement,
		ForceContextContinuation:      req.ForceContextContinuation,
		ReplaceNativeConversation:     req.ReplaceNativeConversation,
		DeliveryJournalSetAsideID:     req.DeliveryJournalSetAsideID,
		RecoveryAction:                req.RecoveryAction,
		TaskTitle:                     req.TaskTitle,
		AgentProfileID:                officeProfileID,
		ExecutionProfileID:            req.AgentProfileID,
		StartAgent:                    req.StartAgent,
		SuppressBootStatusMessage:     req.SuppressBootStatusMessage,
		StartupRoundAttempt:           req.StartupRoundAttempt,
		TurnID:                        req.TurnID,
		WorkspacePath:                 workspacePath,
		OriginalWorkspacePath:         req.OriginalWorkspacePath,
		WorkspaceLayout:               workspaceLayout,
		NativeWorkspacePath:           req.NativeWorkspacePath,
		TaskDescription:               req.TaskDescription,
		Attachments:                   convertToLifecycleAttachments(req.Attachments),
		ModelSwitchInput:              req.ModelSwitchInput,
		ModelSwitchAttemptID:          req.ModelSwitchAttemptID,
		Env:                           req.Env,
		StateLayout:                   req.StateLayout,
		StateLayoutKnown:              req.StateLayoutKnown,
		PersistStateLayout:            req.PersistStateLayout,
		DurableStateKeepHashes:        append([]string(nil), req.DurableStateKeepHashes...),
		DurableStateKeepHashesFn:      req.DurableStateKeepHashesFn,
		AdditionalSkillSlugs:          append([]string(nil), req.AdditionalSkillSlugs...),
		ApprovedSecretEnvKeys:         append([]string(nil), req.ApprovedSecretEnvKeys...),
		EnvironmentDefinitions:        append([]runtimeenv.Definition(nil), req.EnvironmentDefinitions...),
		EnvironmentResolutionRequired: req.EnvironmentResolutionRequired,
		ManagedRuntimeOwnerUserID:     req.OwnerUserID,
		ACPSessionID:                  req.ACPSessionID,
		DeliveryStreamID:              req.DeliveryStreamID,
		DeliveryIncarnationID:         req.DeliveryIncarnationID,
		DeliveryHarnessGeneration:     req.DeliveryHarnessGeneration,
		InitialDeliverySubmissionID:   req.InitialDeliverySubmissionID,
		Metadata:                      req.Metadata,
		ModelOverride:                 req.ModelOverride,
		ExecutorType:                  req.ExecutorType,
		ExecutorConfig:                req.ExecutorConfig,
		ExecutorProfileConfig:         req.ExecutorProfileConfig,
		ExecutorProfileResolved:       req.ExecutorProfileResolved,
		ExecutorProfileEnvVars:        append([]models.ProfileEnvVar(nil), req.ExecutorProfileEnvVars...),
		AgentAuthMode:                 req.AgentAuthMode,
		AgentAuthModeExplicit:         req.AgentAuthModeExplicit,
		PreviousExecutionID:           req.PreviousExecutionID,
		McpMode:                       req.McpMode,
		McpProviders:                  req.McpProviders,
		McpProfile:                    req.McpProfile,
		IsEphemeral:                   req.IsEphemeral,
		IsPassthrough:                 req.IsPassthrough,
		ResumePassthrough:             req.ResumePassthrough,
		SetupScript:                   req.SetupScript,
		EnvironmentSetup:              req.EnvironmentSetup,
		CopyFiles:                     req.CopyFiles,
		UseWorktree:                   req.UseWorktree,
		WorktreeID:                    req.WorktreeID,
		RepositoryID:                  req.RepositoryID,
		TaskRepositoryID:              req.TaskRepositoryID,
		RepositoryPath:                req.RepositoryPath,
		BaseBranch:                    req.BaseBranch,
		BaseBranchFallbackPolicy:      req.BaseBranchFallbackPolicy,
		IntegrationRef:                req.IntegrationRef,
		DefaultBranch:                 req.DefaultBranch,
		CheckoutBranch:                req.CheckoutBranch,
		PRNumber:                      req.PRNumber,
		RemoteContribution:            req.RemoteContribution,
		CheckoutOptions:               req.CheckoutOptions,
		ContributionDestination:       req.ContributionDestination,
		ComparisonTarget:              req.ComparisonTarget,
		QualifiedPRBase:               req.QualifiedPRBase,
		WorktreeBranchPrefix:          req.WorktreeBranchPrefix,
		WorktreeBranchTemplate:        req.WorktreeBranchTemplate,
		WorktreeBranchTicket:          req.WorktreeBranchTicket,
		PullBeforeWorktree:            req.PullBeforeWorktree,
		RemoteSyncHandled:             req.RemoteSyncHandled,
		RefreshRepository:             req.RefreshRepository,
		RefreshRepositoryWithState:    req.RefreshRepositoryWithState,
		RemoteRefState:                req.RemoteRefState,
		TaskDirName:                   req.TaskDirName,
		RepoName:                      req.RepoName,
		BranchSlug:                    req.BranchSlug,
		BranchIdentitySlug:            req.BranchIdentitySlug,
		WorkspaceRelativePath:         req.WorkspaceRelativePath,
	}
	launchReq.WorkspaceFolders = lifecycleWorkspaceFolders(req.WorkspaceFolders)
	launchReq.ProjectWorkspace = lifecycleProjectWorkspace(req.ProjectWorkspace)
	launchReq.RouteOverride = lifecycleRouteOverride(req.RouteOverride)
	launchReq.Repositories = lifecycleRepoLaunchSpecs(req.Repositories)
	return launchReq
}

func lifecycleProjectWorkspace(projectWorkspace *executor.ProjectWorkspaceAccess) *lifecycle.ProjectWorkspaceAccess {
	if projectWorkspace == nil {
		return nil
	}
	return &lifecycle.ProjectWorkspaceAccess{
		ContextPath:             projectWorkspace.ContextPath,
		Tier:                    projectWorkspace.Tier,
		RepositoryWorktreePaths: append([]string(nil), projectWorkspace.RepositoryWorktreePaths...),
	}
}

func lifecycleSessionSettingsPolicy(policy executor.ResumeSettingsPolicy) lifecycle.SessionSettingsPolicy {
	if policy == executor.ResumeSettingsPolicyProviderRestored {
		return lifecycle.SessionSettingsPolicyProviderRestored
	}
	return lifecycle.SessionSettingsPolicyStrict
}

func lifecycleWorkspaceFolders(folders []executor.WorkspaceFolderSpec) []lifecycle.WorkspaceFolderSpec {
	if len(folders) == 0 {
		return nil
	}
	result := make([]lifecycle.WorkspaceFolderSpec, 0, len(folders))
	for _, f := range folders {
		result = append(result, lifecycle.WorkspaceFolderSpec{
			Name:                  f.Name,
			LocalPath:             f.LocalPath,
			WorkspaceRelativePath: f.WorkspaceRelativePath,
		})
	}
	return result
}

func lifecycleRouteOverride(override *executor.RouteOverride) *lifecycle.RouteOverride {
	if override == nil {
		return nil
	}
	return &lifecycle.RouteOverride{
		ExecutionProfileID: override.ExecutionProfileID,
		ProviderID:         override.ProviderID,
		Model:              override.Model,
		Tier:               override.Tier,
		Mode:               override.Mode,
		Flags:              override.Flags,
		Env:                override.Env,
	}
}

func lifecycleRepoLaunchSpecs(repos []executor.RepoSpec) []lifecycle.RepoLaunchSpec {
	if len(repos) == 0 {
		return nil
	}
	specs := make([]lifecycle.RepoLaunchSpec, 0, len(repos))
	for _, r := range repos {
		specs = append(specs, lifecycle.RepoLaunchSpec{
			TaskRepositoryID:           r.TaskRepositoryID,
			RepositoryID:               r.RepositoryID,
			RepositoryPath:             r.RepositoryPath,
			RepositoryURL:              r.RepositoryURL,
			RepoName:                   r.RepoName,
			BaseBranch:                 r.BaseBranch,
			BaseBranchFallbackPolicy:   r.BaseBranchFallbackPolicy,
			IntegrationRef:             r.IntegrationRef,
			DefaultBranch:              r.DefaultBranch,
			CheckoutBranch:             r.CheckoutBranch,
			PRNumber:                   r.PRNumber,
			RemoteContribution:         r.RemoteContribution,
			CheckoutOptions:            r.CheckoutOptions,
			ContributionDestination:    r.ContributionDestination,
			ComparisonTarget:           r.ComparisonTarget,
			QualifiedPRBase:            r.QualifiedPRBase,
			WorktreeID:                 r.WorktreeID,
			AllowBranchReplacement:     r.AllowBranchReplacement,
			WorktreeBranchPrefix:       r.WorktreeBranchPrefix,
			WorktreeBranchTemplate:     r.WorktreeBranchTemplate,
			WorktreeBranchTicket:       r.WorktreeBranchTicket,
			PullBeforeWorktree:         r.PullBeforeWorktree,
			RemoteSyncHandled:          r.RemoteSyncHandled,
			RefreshRepository:          r.RefreshRepository,
			RefreshRepositoryWithState: r.RefreshRepositoryWithState,
			RemoteRefState:             r.RemoteRefState,
			RepoSetupScript:            r.RepoSetupScript,
			RepoCleanupScript:          r.RepoCleanupScript,
			CopyFiles:                  r.CopyFiles,
			BranchSlug:                 r.BranchSlug,
			BranchIdentitySlug:         r.BranchIdentitySlug,
			WorkspaceRelativePath:      r.WorkspaceRelativePath,
		})
	}
	return specs
}

// convertToLifecycleAttachments converts v1.MessageAttachment to lifecycle.MessageAttachment.
func convertToLifecycleAttachments(attachments []v1.MessageAttachment) []lifecycle.MessageAttachment {
	if len(attachments) == 0 {
		return nil
	}
	result := make([]lifecycle.MessageAttachment, len(attachments))
	for i, att := range attachments {
		result[i] = lifecycle.MessageAttachment{
			CommentID: att.CommentID, AttachmentID: att.AttachmentID,
			Type:         att.Type,
			Data:         att.Data,
			MimeType:     att.MimeType,
			Name:         att.Name,
			SizeBytes:    att.SizeBytes,
			DeliveryMode: att.DeliveryMode,
		}
	}
	return result
}

// SetExecutionDescription updates the task description in an existing execution's metadata.
func (a *lifecycleAdapter) SetExecutionDescription(ctx context.Context, agentExecutionID string, description string) error {
	return a.mgr.SetExecutionDescription(ctx, agentExecutionID, description)
}

func (a *lifecycleAdapter) BindInitialPromptInput(
	ctx context.Context,
	agentExecutionID, prompt string,
	attachments []v1.MessageAttachment,
) error {
	return a.mgr.BindInitialPromptInput(ctx, agentExecutionID, prompt, convertToLifecycleAttachments(attachments))
}

func (a *lifecycleAdapter) BindOfficeWake(ctx context.Context, executionID, runID, turnID, prompt string) error {
	return a.mgr.BindOfficeWake(ctx, executionID, runID, turnID, prompt)
}

func (a *lifecycleAdapter) SetPromptTurnID(ctx context.Context, agentExecutionID, turnID string) error {
	return a.mgr.SetPromptTurnID(ctx, agentExecutionID, turnID)
}

func (a *lifecycleAdapter) SetWorkflowInvocationID(ctx context.Context, agentExecutionID, turnID string) error {
	return a.mgr.SetWorkflowInvocationID(ctx, agentExecutionID, turnID)
}

func (a *lifecycleAdapter) SetInitialDeliverySubmissionID(ctx context.Context, agentExecutionID, submissionID string) error {
	return a.mgr.SetInitialDeliverySubmissionID(ctx, agentExecutionID, submissionID)
}

// RequiresCloneURL implements executor.ExecutorTypeCapabilities by delegating to
// the lifecycle manager. Without this, executor types like local_docker and
// sprites can't tell the orchestrator they need a clone URL.
func (a *lifecycleAdapter) RequiresCloneURL(executorType string) bool {
	return a.mgr.RequiresCloneURL(executorType)
}

// ShouldApplyPreferredShell implements executor.ExecutorTypeCapabilities.
func (a *lifecycleAdapter) ShouldApplyPreferredShell(executorType string) bool {
	return a.mgr.ShouldApplyPreferredShell(executorType)
}

// ValidateExecutorRuntime implements executor.ExecutorTypeCapabilities. It is
// the required production runtime-admission wiring.
func (a *lifecycleAdapter) CheckExecutionPolicy(executorType string) error {
	return a.mgr.CheckExecutionPolicy(executorType)
}

func (a *lifecycleAdapter) ValidateExecutorRuntime(executorType string) error {
	return a.mgr.ValidateExecutorRuntime(executorType)
}

// ValidateExecutionRuntime implements executor.ExecutorExecutionRuntimeAdmission.
func (a *lifecycleAdapter) ValidateExecutionRuntime(ctx context.Context, sessionID, taskEnvironmentID, executorType string) error {
	return a.mgr.ValidateExecutionRuntime(ctx, sessionID, taskEnvironmentID, executorType)
}

// SetExecutionEnv updates per-run env vars in an existing execution.
func (a *lifecycleAdapter) SetExecutionEnv(ctx context.Context, agentExecutionID string, env map[string]string) error {
	return a.mgr.SetExecutionEnv(ctx, agentExecutionID, env)
}

// ExecutorProfileEnvForSession resolves the current executor profile
// environment for a prepared workspace before its agent process starts.
func (a *lifecycleAdapter) ExecutorProfileEnvForSession(ctx context.Context, sessionID, taskEnvironmentID string) (map[string]string, error) {
	return a.mgr.ExecutorProfileEnvForSession(ctx, sessionID, taskEnvironmentID)
}

// SetMcpMode changes the MCP tool mode on an existing execution's agentctl instance.
func (a *lifecycleAdapter) SetMcpMode(ctx context.Context, executionID string, mode string) error {
	return a.mgr.SetMcpMode(ctx, executionID, mode)
}

// StartAgentProcess starts the agent subprocess for an instance.
// The command is built internally based on the instance's agent profile.
func (a *lifecycleAdapter) StartAgentProcess(ctx context.Context, agentInstanceID string) error {
	return a.mgr.StartAgentProcess(ctx, agentInstanceID)
}

// RegisterInitialPromptDispatchCallbacks forwards initial prompt acceptance
// to orchestrator owners that must keep a launch attempt active until dispatch.
func (a *lifecycleAdapter) RegisterInitialPromptDispatchCallbacks(executionID string, onDispatched, onFailure func()) error {
	return a.mgr.RegisterInitialPromptDispatchCallbacks(executionID, onDispatched, onFailure)
}

func (a *lifecycleAdapter) IsAgentCommandConfigured(agentInstanceID string) bool {
	return a.mgr.IsAgentCommandConfigured(agentInstanceID)
}

// StopAgent stops a running agent
// RemoveSessionDurableState forwards the post-commit session-state removal to
// the lifecycle manager. The orchestrator asserts this method through a narrow
// interface; omitting the forwarder silently disables durable cleanup.
func (a *lifecycleAdapter) RemoveSessionDurableState(
	ctx context.Context,
	removal *lifecycle.SessionDurableStateRemoval,
) error {
	return a.mgr.RemoveSessionDurableState(ctx, removal)
}

func (a *lifecycleAdapter) StopAgent(ctx context.Context, agentInstanceID string, force bool) error {
	return a.mgr.StopAgent(ctx, agentInstanceID, force)
}

// StopAgentWithReason stops a running agent and propagates the stop reason to runtime teardown.
// The lifecycle-tier not-found sentinel is normalized to the public runtime
// sentinel at this seam so orchestrator consumers depend only on
// runtimeapi.ErrNotFound and never import runtime/lifecycle.
func (a *lifecycleAdapter) StopAgentWithReason(ctx context.Context, agentInstanceID string, reason string, force bool) error {
	return normalizeRuntimeStopError(a.mgr.StopAgentWithReason(ctx, agentInstanceID, reason, force))
}

// normalizeRuntimeStopError maps the backend lifecycle not-found sentinel onto
// the public runtime not-found sentinel while preserving the original error for
// diagnostics. Unrelated errors (and nil) pass through unchanged so a transient
// runtime failure is never mistaken for an absent runtime.
func normalizeRuntimeStopError(err error) error {
	if err == nil {
		return nil
	}
	if !errors.Is(err, lifecycle.ErrExecutionAbsenceUnconfirmed) && errors.Is(err, lifecycle.ErrExecutionNotFound) {
		return errors.Join(runtimeapi.ErrNotFound, err)
	}
	return err
}

// RowLiveness classifies the liveness of the OS process backing an
// executors_running row. It is the orchestrator's window into the
// platform-split liveness check (kept in the lifecycle package) used outside
// a reconciliation pass — e.g. the single-session idle reclaim path — and
// always takes its own fresh adopted-server enumeration for a standalone row
// rather than reusing one a pass cached (see RowLivenessScoped for the
// pass-scoped sibling). A local/enumeration check never runs against a
// remote/SSH row — such rows return Unknown.
func (a *lifecycleAdapter) RowLiveness(row *models.ExecutorRunning) models.ProcessLiveness {
	return a.mgr.RowLiveness(row)
}

// NewStandaloneLivenessScope takes one adopted-server enumeration for reuse
// across every row of a single reconciliation pass (design 02 "Persistence":
// "It has two kinds of caller, and only one of them is a pass"). Satisfies
// the orchestrator's optional standaloneLivenessScoper capability.
func (a *lifecycleAdapter) NewStandaloneLivenessScope(ctx context.Context) interface{} {
	return a.mgr.NewStandaloneLivenessScope(ctx)
}

// RowLivenessScoped classifies row's liveness reusing scope (from
// NewStandaloneLivenessScope) instead of taking a fresh enumeration.
func (a *lifecycleAdapter) RowLivenessScoped(row *models.ExecutorRunning, scope interface{}) models.ProcessLiveness {
	return a.mgr.RowLivenessScoped(row, scope)
}

// GetAgentStatus returns the status of an agent execution
func (a *lifecycleAdapter) GetAgentStatus(ctx context.Context, agentInstanceID string) (*v1.AgentExecution, error) {
	execution, found := a.mgr.GetExecution(agentInstanceID)
	if !found {
		return nil, fmt.Errorf("agent execution %q not found", agentInstanceID)
	}

	containerID := execution.ContainerID
	now := time.Now()
	result := &v1.AgentExecution{
		ID:             execution.ID,
		TaskID:         execution.TaskID,
		AgentProfileID: execution.AgentProfileID,
		ContainerID:    &containerID,
		Status:         execution.Status,
		StartedAt:      &execution.StartedAt,
		StoppedAt:      execution.FinishedAt,
		CreatedAt:      execution.StartedAt,
		UpdatedAt:      now,
	}

	if execution.ExitCode != nil {
		result.ExitCode = execution.ExitCode
	}
	if execution.ErrorMessage != "" {
		result.ErrorMessage = &execution.ErrorMessage
	}

	return result, nil
}

// ListAgentTypes returns available agent types
func (a *lifecycleAdapter) ListAgentTypes(ctx context.Context) ([]*v1.AgentType, error) {
	configs := a.registry.List()
	result := make([]*v1.AgentType, 0, len(configs))
	for _, cfg := range configs {
		result = append(result, registry.ToAPIType(cfg))
	}
	return result, nil
}

func (a *lifecycleAdapter) WasSessionInitialized(executionID string) bool {
	return a.mgr.WasSessionInitialized(executionID)
}

func (a *lifecycleAdapter) OwnsPromptGeneration(sessionID, executionID string, generation uint64) bool {
	return a.mgr.OwnsPromptGeneration(sessionID, executionID, generation)
}

func (a *lifecycleAdapter) GetPromptGenerationForSession(ctx context.Context, sessionID string) (uint64, error) {
	return a.mgr.GetPromptGenerationForSession(ctx, sessionID)
}

func (a *lifecycleAdapter) AcknowledgeRetainedPromptFailure(executionID string, generation uint64) bool {
	return a.mgr.AcknowledgeRetainedPromptFailure(executionID, generation)
}

func (a *lifecycleAdapter) BlockBackgroundRequestsBySessionID(ctx context.Context, sessionID string) error {
	return a.mgr.BlockBackgroundRequestsBySessionID(ctx, sessionID)
}

func (a *lifecycleAdapter) OwnsPromptActivity(sessionID, executionID string, generation, activityEpoch uint64) bool {
	return a.mgr.OwnsPromptActivity(sessionID, executionID, generation, activityEpoch)
}

func (a *lifecycleAdapter) GetPromptActivityForSession(ctx context.Context, sessionID string) (executionID string, generation, activityEpoch uint64, lastActivityAt time.Time, err error) {
	return a.mgr.GetPromptActivityForSession(ctx, sessionID)
}

func (a *lifecycleAdapter) SuspendIdle(ctx context.Context, identity runtimeapi.IdleSuspensionIdentity) error {
	return a.mgr.SuspendIdle(ctx, identity)
}

func (a *lifecycleAdapter) CancelIdleSuspension(ctx context.Context, sessionID, executionID string) error {
	return a.mgr.CancelIdleSuspension(ctx, sessionID, executionID)
}

func (a *lifecycleAdapter) CancelAgentForPrompt(ctx context.Context, sessionID, executionID string, generation, activityEpoch uint64) error {
	return a.mgr.CancelAgentForPrompt(ctx, sessionID, executionID, generation, activityEpoch)
}

// GetACPSessionIDForSession forwards to the lifecycle manager so
// orchestrator.Service.currentACPSessionID observes the live execution's
// actual ACP session identity in production, not just in tests against
// mockAgentManager (see the compile-time assertion above this type).
func (a *lifecycleAdapter) GetACPSessionIDForSession(sessionID string) (string, bool) {
	return a.mgr.GetACPSessionIDForSession(sessionID)
}

func (a *lifecycleAdapter) SetWakeupHold(sessionID string, hold *models.WakeupHold) {
	a.mgr.SetWakeupHold(sessionID, hold)
}

func (a *lifecycleAdapter) GetSessionAuthMethods(sessionID string) []streams.AuthMethodInfo {
	return a.mgr.GetSessionAuthMethods(sessionID)
}

// PromptAgent sends a follow-up prompt to a running agent
// Attachments (images) are passed to the agent if provided
func (a *lifecycleAdapter) PromptAgent(ctx context.Context, agentInstanceID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*executor.PromptResult, error) {
	result, err := a.mgr.PromptAgent(ctx, agentInstanceID, prompt, attachments, dispatchOnly)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{
		StopReason:   result.StopReason,
		AgentMessage: result.AgentMessage,
	}, nil
}

func (a *lifecycleAdapter) PromptAgentWithDispatchCallback(ctx context.Context, agentInstanceID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, onDispatched func()) (*executor.PromptResult, error) {
	result, err := a.mgr.PromptAgentWithDispatchCallback(ctx, agentInstanceID, prompt, attachments, dispatchOnly, onDispatched)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{
		StopReason:   result.StopReason,
		AgentMessage: result.AgentMessage,
	}, nil
}

// RegisterInitialPromptAdmissionCallbacks forwards the restart prompt's final
// ownership check and acceptance callbacks to the lifecycle execution.
func (a *lifecycleAdapter) RegisterInitialPromptAdmissionCallbacks(
	executionID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	return a.mgr.RegisterInitialPromptAdmissionCallbacks(
		executionID, beforeAdmission, onDispatched, onFailure,
	)
}

func (a *lifecycleAdapter) RegisterInitialPromptAdmissionCallbacksForAttempt(
	executionID, attemptID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	return a.mgr.RegisterInitialPromptAdmissionCallbacksForAttempt(
		executionID, attemptID, beforeAdmission, onDispatched, onFailure,
	)
}

func (a *lifecycleAdapter) RegisterInitialPromptCompletionCallback(executionID string, onCompleted func()) error {
	return a.mgr.RegisterInitialPromptCompletionCallback(executionID, onCompleted)
}

func (a *lifecycleAdapter) PromptAgentWithAdmissionCallback(
	ctx context.Context,
	agentInstanceID string,
	prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
) (*executor.PromptResult, error) {
	result, err := a.mgr.PromptAgentWithAdmissionCallback(
		ctx, agentInstanceID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched,
	)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{StopReason: result.StopReason, AgentMessage: result.AgentMessage}, nil
}

func (a *lifecycleAdapter) PromptAgentWithAdmissionCallbackAndSubmissionID(
	ctx context.Context,
	agentInstanceID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(),
	submissionID string,
) (*executor.PromptResult, error) {
	result, err := a.mgr.PromptAgentWithAdmissionCallbackAndSubmissionID(
		ctx, agentInstanceID, prompt, attachments, dispatchOnly, beforeAdmission, onDispatched, submissionID,
	)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{StopReason: result.StopReason, AgentMessage: result.AgentMessage}, nil
}

func (a *lifecycleAdapter) PromptAgentWithDispatchCallbackAndSubmissionID(
	ctx context.Context,
	agentInstanceID, prompt string,
	attachments []v1.MessageAttachment,
	dispatchOnly bool,
	onDispatched func(),
	submissionID string,
) (*executor.PromptResult, error) {
	result, err := a.mgr.PromptAgentWithDispatchCallbackAndSubmissionID(
		ctx, agentInstanceID, prompt, attachments, dispatchOnly, onDispatched, submissionID,
	)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{StopReason: result.StopReason, AgentMessage: result.AgentMessage}, nil
}

// Compile-time guard for the steer capability. The executor selects the steer
// path by asserting the agent manager to its unexported
// steerAgentWithDispatchCallback interface (internal/orchestrator/executor); that
// assertion fails silently at runtime if this method's signature drifts,
// disabling every production steer. Pin the exact shape here so drift is a build
// error, not a runtime regression.
var _ interface {
	SteerAgentWithDispatchCallback(context.Context, string, string, []v1.MessageAttachment, bool, func()) (*executor.PromptResult, error)
} = (*lifecycleAdapter)(nil)

var _ interface {
	StopPromptBeforeDispatch(context.Context, string) (bool, error)
} = (*lifecycleAdapter)(nil)

var _ interface {
	RegisterInitialPromptAdmissionCallbacks(string, func(context.Context, string, []v1.MessageAttachment) error, func(), func()) error
	RegisterInitialPromptAdmissionCallbacksForAttempt(string, string, func(context.Context, string, []v1.MessageAttachment) error, func(), func()) error
	RegisterInitialPromptCompletionCallback(string, func()) error
	RegisterInitialPromptDispatchCallbacks(string, func(), func()) error
} = (*lifecycleAdapter)(nil)

// SteerAgentWithDispatchCallback forwards a mid-turn steer to the lifecycle
// manager. Without it the executor's steer path type-assertion fails and every
// eligible steer returns ErrPromptDispatchCallbackUnsupported, so the production
// agent-manager client must satisfy the steerAgentWithDispatchCallback capability
// exactly as it does the ordinary dispatch-callback prompt.
func (a *lifecycleAdapter) SteerAgentWithDispatchCallback(ctx context.Context, agentInstanceID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool, onDispatched func()) (*executor.PromptResult, error) {
	result, err := a.mgr.SteerAgentWithDispatchCallback(ctx, agentInstanceID, prompt, attachments, dispatchOnly, onDispatched)
	if err != nil {
		return nil, err
	}
	return &executor.PromptResult{
		StopReason:   result.StopReason,
		AgentMessage: result.AgentMessage,
	}, nil
}

// CancelAgent interrupts the current agent turn without terminating the process.
func (a *lifecycleAdapter) CancelAgent(ctx context.Context, sessionID string) error {
	return a.mgr.CancelAgentBySessionID(ctx, sessionID)
}

// StopPromptBeforeDispatch stops an unsent prompt whose sender still holds the session guard.
func (a *lifecycleAdapter) StopPromptBeforeDispatch(ctx context.Context, sessionID string) (bool, error) {
	return a.mgr.StopPromptBeforeDispatch(ctx, sessionID)
}

func (a *lifecycleAdapter) EnsureAgentStartedTurnResumed(ctx context.Context, sessionID string) error {
	return a.mgr.EnsureAgentStartedTurnResumed(ctx, sessionID)
}

// RestartAgentProcess stops the agent subprocess and starts a fresh one with a new ACP session.
func (a *lifecycleAdapter) RestartAgentProcess(ctx context.Context, agentExecutionID string) error {
	return a.mgr.RestartAgentProcess(ctx, agentExecutionID)
}

// ResetAgentContext resets the agent's context using the fastest available strategy.
func (a *lifecycleAdapter) ResetAgentContext(ctx context.Context, agentExecutionID string) error {
	return a.mgr.ResetAgentContext(ctx, agentExecutionID)
}

// SetSessionModelBySessionID attempts an in-place model switch via ACP session/set_model.
func (a *lifecycleAdapter) SetSessionModelBySessionID(ctx context.Context, sessionID, modelID string) error {
	return a.mgr.SetSessionModelBySessionID(ctx, sessionID, modelID)
}

// SetSessionModelBySessionIDWithResult returns the provider-confirmed model
// response for workflow session configuration.
func (a *lifecycleAdapter) SetSessionModelBySessionIDWithResult(ctx context.Context, sessionID, modelID string) (lifecycle.SessionConfigurationResult, error) {
	return a.mgr.SetSessionModelBySessionIDWithResult(ctx, sessionID, modelID)
}

// SetSessionConfigOptionBySessionID applies an ACP dynamic session option.
// Workflow conditional configuration uses this optional seam so older agent
// manager test doubles and non-ACP providers can fail closed without widening
// the executor launch contract.
func (a *lifecycleAdapter) SetSessionConfigOptionBySessionID(ctx context.Context, sessionID, configID, value string) error {
	return a.mgr.SetSessionConfigOptionBySessionID(ctx, sessionID, configID, value)
}

// SetSessionConfigOptionBySessionIDWithResult returns the provider-confirmed
// option response for workflow session configuration.
func (a *lifecycleAdapter) SetSessionConfigOptionBySessionIDWithResult(ctx context.Context, sessionID, configID, value string) (lifecycle.SessionConfigurationResult, error) {
	return a.mgr.SetSessionConfigOptionBySessionIDWithResult(ctx, sessionID, configID, value)
}

// SetSessionModeBySessionID applies a session permission mode via ACP session/set_mode.
func (a *lifecycleAdapter) SetSessionModeBySessionID(ctx context.Context, sessionID, modeID string) error {
	return a.mgr.SetSessionModeBySessionID(ctx, sessionID, modeID)
}

// ForkSessionBySessionID asks an agent runtime with native fork support to
// fork one of its completed provider turns.
func (a *lifecycleAdapter) ForkSessionBySessionID(ctx context.Context, sessionID, providerTurnID string) (string, error) {
	return a.mgr.ForkSessionBySessionID(ctx, sessionID, providerTurnID)
}

// RespondToPermissionBySessionID sends a response to a permission request for a session
func (a *lifecycleAdapter) RespondToPermissionBySessionID(ctx context.Context, sessionID, pendingID, optionID string, cancelled bool) error {
	return a.mgr.RespondToPermissionBySessionID(sessionID, pendingID, optionID, cancelled)
}

func (a *lifecycleAdapter) ListPendingPermissionsBySessionID(ctx context.Context, sessionID string) ([]streams.PendingAgentPermission, error) {
	return a.mgr.ListPendingPermissionsBySessionID(ctx, sessionID)
}

func (a *lifecycleAdapter) ResolvePermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID, optionID string) (*streams.PermissionResolveResponse, error) {
	return a.mgr.ResolvePermissionBySessionID(ctx, sessionID, requestID, pendingID, optionID)
}

func (a *lifecycleAdapter) CancelPermissionBySessionID(ctx context.Context, sessionID, requestID, pendingID string) (*streams.PermissionCancelResponse, error) {
	return a.mgr.CancelPermissionBySessionID(ctx, sessionID, requestID, pendingID)
}

// ProbeBackgroundWorkloads samples a session's agent process for
// background-workload liveness (spec docs/specs/disambiguate-waiting/spec.md).
func (a *lifecycleAdapter) ProbeBackgroundWorkloads(ctx context.Context, sessionID string) (client.ProbeResult, error) {
	return a.mgr.ProbeBackgroundWorkloadsBySessionID(ctx, sessionID)
}

// IsAgentRunningForSession checks if an agent is actually running for a session
// This probes the actual agent (Docker container or standalone process)
func (a *lifecycleAdapter) IsAgentRunningForSession(ctx context.Context, sessionID string) bool {
	return a.mgr.IsAgentRunningForSession(ctx, sessionID)
}

// ProbeAgentRunningForSession preserves probe errors so orchestrator cleanup
// can distinguish an unavailable status check from a confirmed dead agent.
func (a *lifecycleAdapter) ProbeAgentRunningForSession(ctx context.Context, sessionID string) (bool, error) {
	return a.mgr.ProbeAgentRunningForSession(ctx, sessionID)
}

// IsAgentReadyForPrompt checks if the session can accept a prompt immediately.
func (a *lifecycleAdapter) IsAgentReadyForPrompt(ctx context.Context, sessionID string) bool {
	return a.mgr.IsAgentReadyForPrompt(ctx, sessionID)
}

func (a *lifecycleAdapter) RecoverAgentPromptStream(ctx context.Context, sessionID string) error {
	return a.mgr.RecoverAgentPromptStream(ctx, sessionID)
}

func (a *lifecycleAdapter) CatchUpAgentPromptStream(ctx context.Context, sessionID string) error {
	return a.mgr.CatchUpAgentPromptStream(ctx, sessionID)
}

func (a *lifecycleAdapter) RecoverSilentRestoreCandidateStream(ctx context.Context, sessionID, executionID, nativeID string) error {
	return a.mgr.RecoverSilentRestoreCandidateStream(ctx, sessionID, executionID, nativeID)
}

func (a *lifecycleAdapter) RecoverAgentPromptStreamWithIdentity(
	ctx context.Context,
	identity lifecycle.AgentDeliveryRecoveryIdentity,
) lifecycle.DeliveryReconciliationResult {
	return a.mgr.RecoverAgentPromptStreamWithIdentity(ctx, identity)
}

func (a *lifecycleAdapter) InspectDeliveryRecordEvidence(
	ctx context.Context,
	request runtimeapi.DeliveryRecordEvidenceRequest,
) (*runtimeapi.DeliveryRecordEvidence, error) {
	return a.mgr.InspectDeliveryRecordEvidence(ctx, request)
}

func (a *lifecycleAdapter) ReadDeliveryRecordSubmission(
	ctx context.Context,
	request runtimeapi.DeliveryRecordSubmissionRequest,
) (*runtimeapi.DeliveryRecordSubmission, error) {
	return a.mgr.ReadDeliveryRecordSubmission(ctx, request)
}

func (a *lifecycleAdapter) BindResumeAttempt(ctx context.Context, sessionID, attemptID string) error {
	return a.mgr.BindResumeAttempt(ctx, sessionID, attemptID)
}

// IsPassthroughSession checks if the given session is running in passthrough (PTY) mode.
func (a *lifecycleAdapter) IsPassthroughSession(ctx context.Context, sessionID string) bool {
	return a.mgr.IsPassthroughSession(ctx, sessionID)
}

func (a *lifecycleAdapter) PrepareRemotePassthroughCommentPrompt(
	ctx context.Context, sessionID, prompt string, files []v1.MessageAttachment,
) (string, bool, error) {
	return a.mgr.PrepareRemotePassthroughCommentPrompt(ctx, sessionID, prompt, files)
}

func (a *lifecycleAdapter) WritePassthroughStdin(ctx context.Context, sessionID string, data string) error {
	return a.mgr.WritePassthroughStdin(ctx, sessionID, data)
}

// ResolvePassthroughConfig returns the resolved PassthroughConfig for a session's agent.
func (a *lifecycleAdapter) ResolvePassthroughConfig(ctx context.Context, sessionID string) (agents.PassthroughConfig, error) {
	return a.mgr.ResolvePassthroughConfig(ctx, sessionID)
}

func (a *lifecycleAdapter) MarkPassthroughRunning(sessionID string) error {
	return a.mgr.MarkPassthroughRunning(sessionID)
}

func (a *lifecycleAdapter) IsLocalPassthroughReadyForResume(sessionID, executionID, attemptID string) bool {
	return a.mgr.IsLocalPassthroughReadyForResume(sessionID, executionID, attemptID)
}

func (a *lifecycleAdapter) MarkPassthroughRunningWithContext(ctx context.Context, sessionID string) error {
	return a.mgr.MarkPassthroughRunningWithContext(ctx, sessionID)
}

func (a *lifecycleAdapter) PreparePassthroughRunning(sessionID string) (func(), error) {
	return a.mgr.PreparePassthroughRunning(sessionID)
}

func (a *lifecycleAdapter) PollRemoteStatusForRecords(ctx context.Context, records []executor.RemoteStatusPollRequest) {
	lcRecords := make([]lifecycle.RemoteStatusPollRecord, len(records))
	for i, r := range records {
		lcRecords[i] = lifecycle.RemoteStatusPollRecord{
			TaskID:           r.TaskID,
			SessionID:        r.SessionID,
			Runtime:          r.Runtime,
			AgentExecutionID: r.AgentExecutionID,
			ContainerID:      r.ContainerID,
			Metadata:         r.Metadata,
		}
	}
	a.mgr.PollRemoteStatusForRecords(ctx, lcRecords)
}

func (a *lifecycleAdapter) CleanupStaleExecutionBySessionID(ctx context.Context, sessionID string) error {
	return a.mgr.CleanupStaleExecutionBySessionID(ctx, sessionID)
}

func (a *lifecycleAdapter) CleanupStaleExecutionBySessionIDIfCurrent(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	expectedUpdatedAt time.Time,
) error {
	return a.mgr.CleanupStaleExecutionBySessionIDIfCurrent(
		ctx, sessionID, expectedExecutionID, expectedUpdatedAt,
	)
}

func (a *lifecycleAdapter) CleanupStaleExecutionBySessionIDIfCurrentResult(
	ctx context.Context,
	sessionID, expectedExecutionID string,
	expectedUpdatedAt time.Time,
) (bool, error) {
	return a.mgr.CleanupStaleExecutionBySessionIDIfCurrentResult(
		ctx, sessionID, expectedExecutionID, expectedUpdatedAt,
	)
}

func (a *lifecycleAdapter) CleanupLiveExecutionIfCurrent(ctx context.Context, sessionID, executionID string, updatedAt time.Time) (bool, error) {
	return a.mgr.CleanupLiveExecutionIfCurrent(ctx, sessionID, executionID, updatedAt)
}

func (a *lifecycleAdapter) ConfirmTerminalRuntimeUnavailable(ctx context.Context, expected *models.ExecutorRunning) bool {
	return a.mgr.ConfirmTerminalRuntimeUnavailable(ctx, expected)
}

func (a *lifecycleAdapter) EnsureWorkspaceExecutionForSession(ctx context.Context, taskID, sessionID string) error {
	_, err := a.mgr.EnsureWorkspaceExecutionForSession(ctx, taskID, sessionID)
	return wrapSessionRecoveryGuardError(err, sessionID, a.mgr.SessionRecoveryGuardReason(sessionID))
}

func (a *lifecycleAdapter) CleanupFailedRestoreIfCurrent(
	ctx context.Context, sessionID, executionID string, updatedAt time.Time,
	checkpoint func(context.Context) error,
) error {
	return a.mgr.CleanupFailedRestoreIfCurrent(ctx, sessionID, executionID, updatedAt, checkpoint)
}

func (a *lifecycleAdapter) GetExecutionIDForSession(ctx context.Context, sessionID string) (string, error) {
	return a.mgr.GetExecutionIDForSession(ctx, sessionID)
}

func (a *lifecycleAdapter) ReadHistoryContinuationDelivery(
	ctx context.Context, executionID, nativeID, submissionID string, generation *models.HarnessSessionGeneration,
) (*runtimeapi.DeliveryRecordSubmission, error) {
	return a.mgr.ReadHistoryContinuationDelivery(ctx, executionID, nativeID, submissionID, generation)
}

func (a *lifecycleAdapter) DurableDeliveryCapabilityForExecution(
	ctx context.Context,
	executionID string,
) (runtimeapi.DurableDeliveryCapability, bool) {
	return a.mgr.DurableDeliveryCapabilityForExecution(ctx, executionID)
}

func (a *lifecycleAdapter) ListExecutionsForTask(taskID string) []lifecycle.ExecutionReference {
	return a.mgr.ListExecutionsForTask(taskID)
}

// LiveSessionIDsForTask satisfies taskservice.SessionExecutionRegistry: the
// session IDs under taskID that currently have a live in-memory execution
// registered by the agent runtime. The session reconciliation sweep uses the
// snapshot to tell an active session whose backing actor is alive from one
// whose actor is gone. Pinned here so a signature drift is a build error.
var _ taskservice.SessionExecutionRegistry = (*lifecycleAdapter)(nil)

func (a *lifecycleAdapter) LiveSessionIDsForTask(taskID string) []string {
	references := a.mgr.ListExecutionsForTask(taskID)
	sessionIDs := make([]string, 0, len(references))
	for _, reference := range references {
		// ListExecutionsForTask includes workspace-only infrastructure created
		// by file/shell access. Only an execution with an agent command (or a
		// live passthrough process) owns the agent session lifecycle.
		if reference.SessionID != "" && a.mgr.HasLiveAgentExecution(reference.SessionID) {
			sessionIDs = append(sessionIDs, reference.SessionID)
		}
	}
	return sessionIDs
}

func (a *lifecycleAdapter) GetRemoteRuntimeStatusBySession(ctx context.Context, sessionID string) (*executor.RemoteRuntimeStatus, error) {
	status, ok := a.mgr.GetRemoteStatusBySessionID(ctx, sessionID)
	if !ok || status == nil {
		return nil, nil
	}
	return &executor.RemoteRuntimeStatus{
		RuntimeName:   status.RuntimeName,
		RemoteName:    status.RemoteName,
		State:         status.State,
		CreatedAt:     status.CreatedAt,
		LastCheckedAt: status.LastCheckedAt,
		ErrorMessage:  status.ErrorMessage,
	}, nil
}

// ResolveAgentProfile resolves an agent profile ID to profile information
func (a *lifecycleAdapter) ResolveAgentProfile(ctx context.Context, profileID string) (*executor.AgentProfileInfo, error) {
	info, err := a.mgr.ResolveAgentProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	return &executor.AgentProfileInfo{
		ExecutionGrade:             info.ExecutionGrade,
		ProfileID:                  info.ProfileID,
		ProfileName:                info.ProfileName,
		AgentID:                    info.AgentID,
		AgentName:                  info.AgentName,
		Model:                      info.Model,
		Mode:                       info.Mode,
		FallbackModel:              info.FallbackModel,
		AutoFallback:               info.AutoFallback,
		RequireExactModel:          info.RequireExactModel,
		ConfigOptions:              info.ConfigOptions,
		AutoApprove:                info.AutoApprove,
		DangerouslySkipPermissions: info.DangerouslySkipPermissions,
		CLIPassthrough:             info.CLIPassthrough,
		NativeSessionResume:        info.NativeSessionResume,
		EnvVars:                    append([]models.ProfileEnvVar(nil), info.EnvVars...),
		SupportsMCP:                info.SupportsMCP,
	}, nil
}

// HasLiveExecution reports whether the session still has an agent execution
// owned by the runtime. It backs the task service's orphan-session
// reconciliation sweep; workspace-only infrastructure is not a live agent,
// and this lookup must never lazily create an execution.
func (a *lifecycleAdapter) HasLiveExecution(sessionID string) bool {
	return a.mgr.HasLiveAgentExecution(sessionID)
}

// HasPendingRemoteRecovery reports whether the exact remote execution owner
// still has retryable lifecycle recovery pending.
func (a *lifecycleAdapter) HasPendingRemoteRecovery(sessionID, executionID string) bool {
	return a.mgr.HasPendingRemoteRecovery(sessionID, executionID)
}

func (a *lifecycleAdapter) RemoteRecoveryProgress(
	sessionID, executionID string,
) *runtimeapi.RemoteRecoveryProgress {
	return a.mgr.RemoteRecoveryProgress(sessionID, executionID)
}

func (a *lifecycleAdapter) RequestForegroundRemoteRecovery(
	ctx context.Context,
	sessionID string,
) (runtimeapi.RemoteRecoveryForegroundResult, error) {
	return a.mgr.RequestForegroundRemoteRecovery(ctx, sessionID)
}

// GetGitLog retrieves the git log for a session from baseCommit to HEAD.
// If targetBranch is provided, uses dynamic merge-base calculation for accurate filtering.
func (a *lifecycleAdapter) GetGitLog(ctx context.Context, sessionID, baseCommit string, limit int, targetBranch string) (*client.GitLogResult, error) {
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok {
		return nil, nil // No execution, not an error
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentClient == nil {
		return nil, nil
	}
	return agentClient.GitLog(ctx, baseCommit, limit, targetBranch, "")
}

// GetCumulativeDiff retrieves the cumulative diff for a session from baseCommit to HEAD.
func (a *lifecycleAdapter) GetCumulativeDiff(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok {
		return nil, nil // No execution, not an error
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentClient == nil {
		return nil, nil
	}
	// Orchestrator-side cumulative diffs (snapshot tracking) anchor to the
	// caller-provided base SHA — no dynamic merge-base recomputation. The
	// live panel uses the WS-handler path, which passes targetBranch.
	return agentClient.GetCumulativeDiff(ctx, baseCommit, "")
}

// GetGitStatus retrieves the current git status for a session.
func (a *lifecycleAdapter) GetGitStatus(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok {
		return nil, nil // No execution, not an error
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentClient == nil {
		return nil, nil
	}
	return agentClient.GetGitStatus(ctx)
}

// GetGitStatusFresh retrieves a fresh (non-cached) git status for a session.
func (a *lifecycleAdapter) GetGitStatusFresh(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok {
		return nil, nil
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentClient == nil {
		return nil, nil
	}
	return agentClient.GetGitStatusFresh(ctx)
}

// PinArchiveGitObservation pins both archive Git reads to one execution and
// one acquired agentctl client. The execution's environment must match the
// environment the caller resolved, so a replacement cannot mix checkouts.
func (a *lifecycleAdapter) PinArchiveGitObservation(
	sessionID, taskEnvironmentID string,
) (orchestrator.ArchiveGitObservation, func(), bool) {
	if sessionID == "" || taskEnvironmentID == "" {
		return nil, nil, false
	}
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok || execution == nil || execution.TaskEnvironmentID != taskEnvironmentID {
		return nil, nil, false
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	if agentClient == nil {
		releaseClient()
		return nil, nil, false
	}
	return &pinnedArchiveGitObservation{client: agentClient}, releaseClient, true
}

type pinnedArchiveGitObservation struct {
	client *client.Client
}

func (p *pinnedArchiveGitObservation) GetCumulativeDiff(
	ctx context.Context, baseCommit string,
) (*client.CumulativeDiffResult, error) {
	return p.client.GetCumulativeDiff(ctx, baseCommit, "")
}

func (p *pinnedArchiveGitObservation) GetGitStatusWithDetails(
	ctx context.Context,
) (*client.GitStatusResult, error) {
	return p.client.GetGitStatusWithDetails(ctx)
}

// GetGitStatusWithDetails retrieves a fresh status after enrichment completes.
func (a *lifecycleAdapter) GetGitStatusWithDetails(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	execution, ok := a.mgr.GetExecutionBySessionID(sessionID)
	if !ok {
		return nil, nil
	}
	agentClient, releaseClient := execution.AcquireAgentCtlClient()
	defer releaseClient()
	if agentClient == nil {
		return nil, nil
	}
	return agentClient.GetGitStatusWithDetails(ctx)
}

// WaitForAgentctlReady waits for the agentctl HTTP server to be ready for a session.
func (a *lifecycleAdapter) WaitForAgentctlReady(ctx context.Context, sessionID string) error {
	err := a.mgr.WaitForAgentctlReadyForSession(ctx, sessionID)
	if errors.Is(err, lifecycle.ErrAgentctlClientUnavailable) || errors.Is(err, lifecycle.ErrNoExecutionForSession) {
		return fmt.Errorf("%w: %v", executor.ErrAgentctlClientUnavailable, err)
	}
	return err
}

// orchestratorWrapper wraps orchestrator.Service to implement taskhandlers.OrchestratorService.
// The wrapper only adapts ResumeTaskSession which returns *executor.TaskExecution that we don't need.
type orchestratorWrapper struct {
	svc *orchestrator.Service
}

var _ taskhandlers.AtomicQueuedPromptCoordinator = (*orchestratorWrapper)(nil)
var _ orchestrator.DeliverySubmissionPromptStarter = (*orchestratorWrapper)(nil)
var _ orchestrator.DirectPromptStarterWithDeliverySubmission = (*orchestratorWrapper)(nil)

// CatchUpSessionStream gives delayed durable output a bounded chance to finish
// before a message handler opens a new turn.
func (w *orchestratorWrapper) CatchUpSessionStream(ctx context.Context, sessionID string) error {
	return w.svc.CatchUpSessionStream(ctx, sessionID)
}

// PromptTask forwards directly to the orchestrator service.
// Attachments (images) are passed through to the agent.
func (w *orchestratorWrapper) PromptTask(ctx context.Context, taskID, taskSessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, dispatchOnly bool) (*orchestrator.PromptResult, error) {
	return w.svc.PromptTask(ctx, taskID, taskSessionID, prompt, model, planMode, attachments, dispatchOnly)
}

// PromptTaskWithPromptContext forwards an accepted direct message together
// with its server-owned reference snapshot and validated entity references.
func (w *orchestratorWrapper) PromptTaskWithPromptContext(
	ctx context.Context,
	taskID, taskSessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	dispatchOnly bool,
) (*orchestrator.PromptResult, error) {
	return w.svc.PromptTaskWithPromptContext(
		ctx, taskID, taskSessionID, prompt, model, planMode, attachments,
		promptReferenceContext, promptReferencesPrepared, references, dispatchOnly,
	)
}

// PromptTaskWithPromptContextAndDispatchOwnership lets the accepted first
// prompt pass the session's in-memory first-boundary admission gate.
func (w *orchestratorWrapper) PromptTaskWithPromptContextAndDispatchOwnership(
	ctx context.Context,
	taskID, taskSessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	dispatchOnly bool,
	initialTaskBriefDispatchOwner bool,
) (*orchestrator.PromptResult, error) {
	return w.svc.PromptTaskWithPromptContextAndDispatchOwnership(
		ctx, taskID, taskSessionID, prompt, model, planMode, attachments,
		promptReferenceContext, promptReferencesPrepared, references, dispatchOnly, initialTaskBriefDispatchOwner,
	)
}

// ResumeTaskSession forwards to the orchestrator service, discarding the TaskExecution result.
func (w *orchestratorWrapper) ResumeTaskSession(ctx context.Context, taskID, taskSessionID string) error {
	_, err := w.svc.ResumeTaskSession(ctx, taskID, taskSessionID)
	return err
}

// HasActiveSessionRecoveryForFailure forwards the correlated prompt-error
// ownership seam. Historical session errors never suppress a new failure.
func (w *orchestratorWrapper) HasActiveSessionRecoveryForFailure(ctx context.Context, taskID, taskSessionID string, failure error) bool {
	return w.svc.HasActiveSessionRecoveryForFailure(ctx, taskID, taskSessionID, failure)
}

// ResumeTaskSessionAndPrompt keeps the recovery attempt alive through prompt
// provider acceptance for the handler's internal retry.
func (w *orchestratorWrapper) ResumeTaskSessionAndPrompt(ctx context.Context, taskID, taskSessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment) (*orchestrator.PromptResult, error) {
	return w.svc.ResumeTaskSessionAndPrompt(ctx, taskID, taskSessionID, prompt, model, planMode, attachments)
}

// ResumeTaskSessionAndPromptWithPromptContext preserves the accepted direct
// prompt context through the handler's compound recovery retry.
func (w *orchestratorWrapper) ResumeTaskSessionAndPromptWithPromptContext(
	ctx context.Context,
	taskID, taskSessionID, prompt, model string,
	planMode bool,
	attachments []v1.MessageAttachment,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	references []v1.EntityReference,
	initialTaskBriefDispatchOwner bool,
	submissionID, resumeStopID string,
) (*orchestrator.PromptResult, error) {
	return w.svc.ResumeTaskSessionAndPromptWithPromptContext(
		ctx, taskID, taskSessionID, prompt, model, planMode, attachments,
		promptReferenceContext, promptReferencesPrepared, references, initialTaskBriefDispatchOwner, submissionID, resumeStopID,
	)
}

func (w *orchestratorWrapper) WithInitialTaskBriefAdmission(
	ctx context.Context,
	sessionID string,
	fn func(context.Context) error,
) error {
	return w.svc.WithInitialTaskBriefAdmission(ctx, sessionID, fn)
}

func (w *orchestratorWrapper) MarkInitialTaskBriefDispatchPending(sessionID string) {
	w.svc.MarkInitialTaskBriefDispatchPending(sessionID)
}

func (w *orchestratorWrapper) InitialTaskBriefDispatchPending(sessionID string) bool {
	return w.svc.InitialTaskBriefDispatchPending(sessionID)
}

func (w *orchestratorWrapper) CompleteInitialTaskBriefDispatch(ctx context.Context, taskID, sessionID string) {
	w.svc.CompleteInitialTaskBriefDispatch(ctx, taskID, sessionID)
}

// StartCreatedSession forwards to the orchestrator service, discarding the TaskExecution result.
func (w *orchestratorWrapper) StartCreatedSession(ctx context.Context, taskID, sessionID, agentProfileID, prompt string, skipMessageRecord, planMode, autoStart bool, attachments []v1.MessageAttachment, references []v1.EntityReference) error {
	_, err := w.svc.StartCreatedSession(ctx, taskID, sessionID, agentProfileID, prompt, skipMessageRecord, planMode, autoStart, attachments, references)
	return err
}

// PrepareDirectPrompt forwards the backend-owned direct-message preparation
// seam used by the WebSocket message handler.
func (w *orchestratorWrapper) PrepareDirectPrompt(ctx context.Context, prompt string, isPassthrough bool) (string, string) {
	return w.svc.PrepareDirectPrompt(ctx, prompt, isPassthrough)
}

// StartCreatedSessionWithPromptContext forwards direct-message startup while
// preserving the trusted saved-prompt context through the second canonicalizer.
func (w *orchestratorWrapper) StartCreatedSessionWithPromptContext(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
) (*executor.TaskExecution, error) {
	return w.svc.StartCreatedSessionWithPromptContext(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		promptReferencesPrepared,
	)
}

// StartCreatedSessionWithPromptContextAndCanvasGuidance forwards direct
// startup together with the server-resolved capability projection used when
// the message was persisted.
func (w *orchestratorWrapper) StartCreatedSessionWithPromptContextAndCanvasGuidance(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	canvasGuidanceResolved, includeCanvasGuidance bool,
) (*executor.TaskExecution, error) {
	return w.svc.StartCreatedSessionWithPromptContextAndCanvasGuidance(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		promptReferencesPrepared, canvasGuidanceResolved, includeCanvasGuidance,
	)
}

// StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt
// forwards a first direct prompt whose task brief was admitted and persisted
// before launch.
func (w *orchestratorWrapper) StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	skipMessageRecord, planMode, autoStart bool,
	attachments []v1.MessageAttachment,
	references []v1.EntityReference,
	promptReferenceContext string,
	promptReferencesPrepared bool,
	canvasGuidanceResolved, includeCanvasGuidance bool,
) (*executor.TaskExecution, error) {
	return w.svc.StartCreatedSessionWithPromptContextAndCanvasGuidancePreservingDirectPrompt(
		ctx, taskID, sessionID, agentProfileID, prompt,
		skipMessageRecord, planMode, autoStart, attachments, references, promptReferenceContext,
		promptReferencesPrepared, canvasGuidanceResolved, includeCanvasGuidance,
	)
}

func (w *orchestratorWrapper) StartCreatedSessionWithDeliverySubmission(
	ctx context.Context,
	taskID, sessionID, agentProfileID, prompt string,
	options orchestrator.DirectPromptStartOptions,
) (*executor.TaskExecution, error) {
	return w.svc.StartCreatedSessionWithDeliverySubmission(
		ctx, taskID, sessionID, agentProfileID, prompt, options,
	)
}

type githubTaskIssueStoreAdapter struct {
	svc *taskservice.Service
}

func (a githubTaskIssueStoreAdapter) GetTask(ctx context.Context, taskID string) (*models.Task, error) {
	task, err := a.svc.GetTask(ctx, taskID)
	if err != nil {
		return nil, wrapGitHubTaskIssueStoreError(err)
	}
	return task, nil
}

func (a githubTaskIssueStoreAdapter) ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error) {
	task, err := a.svc.GetTask(ctx, taskID)
	if err != nil {
		return nil, wrapGitHubTaskIssueStoreError(err)
	}
	return task.Repositories, nil
}

func (a githubTaskIssueStoreAdapter) GetRepository(ctx context.Context, repositoryID string) (*models.Repository, error) {
	return a.svc.GetRepository(ctx, repositoryID)
}

func (a githubTaskIssueStoreAdapter) UpdateTaskGitHubIssue(ctx context.Context, taskID string, link *models.TaskGitHubIssueLink) (*models.Task, error) {
	task, err := a.svc.UpdateTaskGitHubIssue(ctx, taskID, link)
	if err != nil {
		return nil, wrapGitHubTaskIssueStoreError(err)
	}
	return task, nil
}

func (a githubTaskIssueStoreAdapter) UpdateTaskRepositoryBaseBranch(
	ctx context.Context, taskID, repositoryID, headBranch, baseBranch string,
) error {
	taskRepos, err := a.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return err
	}
	taskRepo, err := selectTaskRepositoryForPR(taskRepos, repositoryID, headBranch)
	if err != nil {
		return err
	}
	_, err = a.svc.UpdateRepositoryBaseBranchFromSystem(ctx, taskservice.UpdateRepositoryBaseBranchRequest{
		TaskID: taskID, TaskRepositoryID: taskRepo.ID, BaseBranch: baseBranch,
	})
	return err
}

func selectTaskRepositoryForPR(
	taskRepos []*models.TaskRepository, repositoryID, headBranch string,
) (*models.TaskRepository, error) {
	matches := make([]*models.TaskRepository, 0, 1)
	for _, taskRepo := range taskRepos {
		if taskRepo != nil && taskRepo.RepositoryID == repositoryID {
			matches = append(matches, taskRepo)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	for _, taskRepo := range matches {
		if taskRepo.CheckoutBranch == headBranch {
			return taskRepo, nil
		}
	}
	return nil, fmt.Errorf("task repository for repository %q and branch %q not found", repositoryID, headBranch)
}

func wrapGitHubTaskIssueStoreError(err error) error {
	if errors.Is(err, taskrepo.ErrTaskNotFound) {
		return fmt.Errorf("%w: %w", githubsvc.ErrTaskNotFound, err)
	}
	return err
}

// ProcessOnTurnStart forwards to the orchestrator service.
func (w *orchestratorWrapper) ProcessOnTurnStart(ctx context.Context, taskID, sessionID string) (orchestrator.ProcessOnTurnStartResult, error) {
	return w.svc.ProcessOnTurnStart(ctx, taskID, sessionID)
}

// CaptureUserQueueResume forwards the read of the current Stop effects.
func (w *orchestratorWrapper) CaptureUserQueueResume(ctx context.Context, sessionID string) orchestrator.UserQueueResume {
	return w.svc.CaptureUserQueueResume(ctx, sessionID)
}

// FinishUserQueueAdmission forwards the end of an observed wakeup hold.
func (w *orchestratorWrapper) FinishUserQueueAdmission(ctx context.Context, sessionID string, resume orchestrator.UserQueueResume) {
	w.svc.FinishUserQueueAdmission(ctx, sessionID, resume)
}

// QueueComposerPrompt forwards a composer prompt with its observed Stop effects.
func (w *orchestratorWrapper) QueueComposerPrompt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool, resume orchestrator.UserQueueResume) error {
	return w.svc.QueueComposerPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded, resume)
}

// QueueUserPrompt forwards a prompt that must wait for workflow admission.
func (w *orchestratorWrapper) QueueUserPrompt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool) error {
	return w.svc.QueueUserPrompt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded)
}

// QueueUserPromptWithReceipt forwards the accepted workflow queue identity.
func (w *orchestratorWrapper) QueueUserPromptWithReceipt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool) (string, error) {
	return w.svc.QueueUserPromptWithReceipt(ctx, taskID, sessionID, prompt, model, planMode, attachments, metadata, userMessageRecorded)
}

func (w *orchestratorWrapper) MaxQueuedPromptsPerSession() int {
	return w.svc.MaxQueuedPromptsPerSession()
}

func (w *orchestratorWrapper) NotifyQueuedUserPrompt(ctx context.Context, taskID, sessionID string) {
	w.svc.NotifyQueuedUserPrompt(ctx, taskID, sessionID)
}

// ReserveMessageTurn reserves a bounded message-turn slot before a direct
// request is acknowledged.
func (w *orchestratorWrapper) ReserveMessageTurn(
	ctx context.Context, taskID, sessionID, incarnationID string,
) (*orchestrator.MessageTurnReservation, bool) {
	return w.svc.ReserveMessageTurn(ctx, taskID, sessionID, incarnationID)
}

// RegisterMessageCapacityWait records a queue head blocked by the session
// ceiling for the shared capacity sweep.
func (w *orchestratorWrapper) RegisterMessageCapacityWait(ctx context.Context, taskID, sessionID, entryID string) {
	w.svc.RegisterMessageCapacityWait(ctx, taskID, sessionID, entryID)
}

// StepRequiresCompletionSignal forwards to the orchestrator service.
func (w *orchestratorWrapper) StepRequiresCompletionSignal(ctx context.Context, taskID string) bool {
	return w.svc.StepRequiresCompletionSignal(ctx, taskID)
}

// TaskSessionPostMessageGuidance forwards the resolved post-message capability
// used when message handlers build the first prompt.
func (w *orchestratorWrapper) TaskSessionPostMessageGuidance(ctx context.Context, taskID, sessionID string) (bool, error) {
	return w.svc.TaskSessionPostMessageGuidance(ctx, taskID, sessionID)
}

// TaskSessionCanvasGuidanceEnabled forwards the resolved capability used when
// the message handler persists a first-turn prompt.
func (w *orchestratorWrapper) TaskSessionCanvasGuidanceEnabled(ctx context.Context, taskID, sessionID string) (bool, error) {
	return w.svc.TaskSessionCanvasGuidanceEnabled(ctx, taskID, sessionID)
}

// WorktreeAdoptionGuidance forwards the executor capability that controls the
// worktree adoption section in a first-turn prompt.
func (w *orchestratorWrapper) WorktreeAdoptionGuidance(ctx context.Context, taskID, sessionID string) (bool, error) {
	return w.svc.WorktreeAdoptionGuidance(ctx, taskID, sessionID)
}

// ForegroundActivity forwards to the orchestrator service (ADR-0049).
func (w *orchestratorWrapper) ForegroundActivity(sessionID string) v1.ForegroundActivity {
	return w.svc.ForegroundActivity(sessionID)
}

func (w *orchestratorWrapper) SteerEligible(sessionID string, state models.TaskSessionState) bool {
	return w.svc.SteerEligible(sessionID, state)
}

func (w *orchestratorWrapper) SteerTask(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment) (*orchestrator.PromptResult, error) {
	return w.svc.SteerTask(ctx, taskID, sessionID, prompt, model, planMode, attachments)
}

func (w *orchestratorWrapper) SteerRecordedMessage(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment) (*orchestrator.PromptResult, error) {
	return w.svc.SteerRecordedMessage(ctx, taskID, sessionID, prompt, model, planMode, attachments)
}

// subagentContextAdapter adapts the task service to the
// orchestrator.SubagentContextRecorder interface.
type subagentContextAdapter struct {
	svc *taskservice.Service
}

func (a *subagentContextAdapter) RecordSubagentContext(ctx context.Context, req taskservice.RecordSubagentContextRequest) {
	a.svc.RecordSubagentContext(ctx, req)
}

// messageCreatorAdapter adapts the task service to the orchestrator.MessageCreator interface
type messageCreatorAdapter struct {
	svc    *taskservice.Service
	logger *logger.Logger
	// duplicates hides older unanswered bundles a new bundle repeats. Nil
	// disables duplicate merging.
	duplicates clarificationDuplicateMerger

	// sessionModelCache caches the resolved model per session to avoid repeated DB lookups.
	// Invalidated via InvalidateModelCache when the model changes (e.g., model switch).
	sessionModelMu    sync.RWMutex
	sessionModelCache map[string]string
}

// getSessionModel resolves the model from the session's agent profile snapshot.
// Results are cached per session ID to avoid repeated DB queries during streaming.
func (a *messageCreatorAdapter) getSessionModel(ctx context.Context, sessionID string) string {
	// Check cache first
	a.sessionModelMu.RLock()
	if model, ok := a.sessionModelCache[sessionID]; ok {
		a.sessionModelMu.RUnlock()
		return model
	}
	a.sessionModelMu.RUnlock()

	// Cache miss — fetch from DB
	session, err := a.svc.GetTaskSession(ctx, sessionID)
	if err != nil || session == nil || session.AgentProfileSnapshot == nil {
		return ""
	}
	model, _ := session.AgentProfileSnapshot["model"].(string)

	// Store in cache
	a.sessionModelMu.Lock()
	if a.sessionModelCache == nil {
		a.sessionModelCache = make(map[string]string)
	}
	a.sessionModelCache[sessionID] = model
	a.sessionModelMu.Unlock()

	return model
}

// InvalidateModelCache clears the cached model for a session so the next message
// re-reads it from the DB. Called after model switches.
func (a *messageCreatorAdapter) InvalidateModelCache(sessionID string) {
	a.sessionModelMu.Lock()
	delete(a.sessionModelCache, sessionID)
	a.sessionModelMu.Unlock()
}

func (a *messageCreatorAdapter) agentMessageMetadata(ctx context.Context, agentSessionID, parentToolCallID string) map[string]interface{} {
	var metadata map[string]interface{}
	if model := a.getSessionModel(ctx, agentSessionID); model != "" {
		metadata = map[string]interface{}{"model": model}
	}
	if parentToolCallID != "" {
		if metadata == nil {
			metadata = map[string]interface{}{}
		}
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	return metadata
}

// CreateAgentMessage creates a message with author_type="agent"
func (a *messageCreatorAdapter) CreateAgentMessage(ctx context.Context, taskID, content, agentSessionID, turnID, parentToolCallID string) error {
	_, err := a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Metadata:      a.agentMessageMetadata(ctx, agentSessionID, parentToolCallID),
	})
	return err
}

// CreateUserMessage creates a message with author_type="user"
func (a *messageCreatorAdapter) CreateUserMessage(ctx context.Context, taskID, content, agentSessionID, turnID string, metadata map[string]interface{}) error {
	_, err := a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "user",
		Metadata:      metadata,
	})
	return err
}

func (a *messageCreatorAdapter) CreateUserMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, turnID string,
	metadata map[string]interface{},
) error {
	_, err := a.svc.CreateMessageIdempotent(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "user",
		Metadata:      metadata,
	})
	return err
}

// SetUserMessageDeliveryStatus marks an exact session-owned user message with
// the supplied delivery status and reports whether that message exists.
func (a *messageCreatorAdapter) SetUserMessageDeliveryStatus(
	ctx context.Context,
	messageID, agentSessionID, status string,
) (bool, error) {
	return a.svc.SetUserMessageDeliveryStatus(ctx, messageID, agentSessionID, status)
}

// CreateCompletedUserMessageIdempotent records a user message in an
// already-completed lifecycle-only turn.
func (a *messageCreatorAdapter) CreateCompletedUserMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, agentSessionID string,
	metadata map[string]interface{},
) error {
	_, err := a.svc.CreateCompletedUserMessageIdempotent(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		Content:       content,
		AuthorType:    "user",
		Metadata:      metadata,
	})
	return err
}

// CreateToolCallMessage creates a message for a tool call
func (a *messageCreatorAdapter) CreateToolCallMessage(ctx context.Context, taskID, toolCallID, parentToolCallID, title, status, agentSessionID, turnID string, normalized *streams.NormalizedPayload) error {
	metadata := map[string]interface{}{
		"tool_call_id": toolCallID,
		"title":        title,
		"status":       status,
	}
	// Add parent tool call ID for subagent nesting (if present)
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	// Add normalized tool data to metadata for frontend consumption
	if normalized != nil {
		metadata["normalized"] = normalized
	}

	// Determine message type from the normalized tool kind
	msgType := "tool_call"
	if normalized != nil {
		msgType = normalized.Kind().ToMessageType()
	}

	_, err := a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       title,
		AuthorType:    "agent",
		Type:          msgType,
		Metadata:      metadata,
	})
	return err
}

// UpdateToolCallMessage updates a tool call message's status.
// If the message doesn't exist, it creates it using taskID, turnID, and msgType.
func (a *messageCreatorAdapter) UpdateToolCallMessage(ctx context.Context, taskID, toolCallID, parentToolCallID, status, result, agentSessionID, title, turnID, msgType string, normalized *streams.NormalizedPayload) error {
	return a.svc.UpdateToolCallMessageWithCreate(ctx, agentSessionID, toolCallID, parentToolCallID, status, result, title, normalized, taskID, turnID, msgType)
}

func (a *messageCreatorAdapter) UpsertAgentPlanMessage(
	ctx context.Context,
	taskID, sourceToolCallID, agentSessionID, content, turnID string,
) error {
	return a.svc.UpsertAgentPlanMessage(
		ctx, taskID, sourceToolCallID, agentSessionID, content, turnID,
	)
}

// CreateSessionMessage creates a message for non-chat session updates (status/progress/error/etc).
func (a *messageCreatorAdapter) CreateSessionMessage(ctx context.Context, taskID, content, agentSessionID, messageType, turnID string, metadata map[string]interface{}, requestsInput bool) error {
	_, err := a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Type:          messageType,
		Metadata:      metadata,
		RequestsInput: requestsInput,
	})
	return err
}

// CreateLifecycleSessionMessage persists a message in an already-completed
// lifecycle-only turn.
func (a *messageCreatorAdapter) CreateLifecycleSessionMessage(
	ctx context.Context,
	taskID, content, agentSessionID, messageType string,
	metadata map[string]interface{},
) error {
	_, err := a.svc.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		CompletedTurn: true,
		Content:       content,
		AuthorType:    "agent",
		Type:          messageType,
		Metadata:      metadata,
	})
	return err
}

// CreateSessionMessageIdempotent persists a lifecycle/status message with a
// deterministic ID so a replayed failure event cannot add another transcript
// entry for the same failure stamp.
func (a *messageCreatorAdapter) CreateSessionMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, messageType, turnID string,
	metadata map[string]interface{}, requestsInput bool,
) error {
	_, err := a.createSessionMessageIdempotent(
		ctx, messageID, taskID, content, agentSessionID, messageType, turnID, metadata, requestsInput, false,
	)
	return err
}

func (a *messageCreatorAdapter) CreateSessionLifecycleMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, messageType string,
	metadata map[string]interface{},
) error {
	message, err := a.createSessionMessageIdempotent(
		ctx, messageID, taskID, content, agentSessionID, messageType, "", metadata, false, true,
	)
	if err != nil {
		return err
	}
	if !matchesLifecycleSessionMessage(message, taskID, agentSessionID, messageType, metadata) {
		return taskservice.ErrMessageIDConflict
	}
	return nil
}

func (a *messageCreatorAdapter) createSessionMessageIdempotent(
	ctx context.Context,
	messageID, taskID, content, agentSessionID, messageType, turnID string,
	metadata map[string]interface{}, requestsInput, completedTurn bool,
) (*models.Message, error) {
	return a.svc.CreateMessageIdempotent(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		CompletedTurn: completedTurn,
		Content:       content,
		AuthorType:    "agent",
		Type:          messageType,
		Metadata:      metadata,
		RequestsInput: requestsInput,
	})
}

func matchesLifecycleSessionMessage(
	message *models.Message,
	taskID, sessionID, messageType string,
	metadata map[string]interface{},
) bool {
	if message == nil || message.TaskID != taskID || message.TaskSessionID != sessionID ||
		message.AuthorType != models.MessageAuthorAgent || message.Type != models.MessageType(messageType) {
		return false
	}
	if expectedKind, hasKind := metadata["kind"]; hasKind {
		want, expectedKindIsString := expectedKind.(string)
		got, actualKindIsString := message.Metadata["kind"].(string)
		return expectedKindIsString && actualKindIsString && got == want
	}
	return true
}

func (a *messageCreatorAdapter) GetSessionMessage(ctx context.Context, messageID string) (*models.Message, error) {
	message, err := a.svc.GetMessage(ctx, messageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return message, err
}

// SessionMessageCreatedAt resolves the persisted message's immutable creation
// time, including when an idempotent replay returns an existing row.
func (a *messageCreatorAdapter) SessionMessageCreatedAt(ctx context.Context, messageID string) (time.Time, bool) {
	message, err := a.svc.GetMessage(ctx, messageID)
	if err != nil || message == nil || message.CreatedAt.IsZero() {
		return time.Time{}, false
	}
	return message.CreatedAt.UTC(), true
}

// CreatePermissionRequestMessage creates a message for a permission request
func (a *messageCreatorAdapter) CreatePermissionRequestMessage(ctx context.Context, taskID, sessionID, requestID, pendingID, toolCallID, title, turnID string, options []map[string]interface{}, actionType string, actionDetails map[string]interface{}, messageOptions models.PermissionRequestMessageOptions) (string, error) {
	metadata := map[string]interface{}{
		"request_id":     requestID,
		"pending_id":     pendingID,
		"tool_call_id":   toolCallID,
		"options":        options,
		"action_type":    actionType,
		"action_details": actionDetails,
	}
	presentation := messageOptions.Presentation
	if presentation == "" {
		presentation = models.PermissionPresentationInteractive
	}
	metadata[models.PermissionPresentationMetadataKey] = string(presentation)
	if messageOptions.ParentToolCallID != "" {
		metadata["parent_tool_call_id"] = messageOptions.ParentToolCallID
	}
	if messageOptions.Decision != nil {
		metadata["permission_decision"] = messageOptions.Decision
		metadata["status"] = string(models.PermissionStatusApproved)
	}

	request := &taskservice.CreateMessageRequest{
		TaskSessionID: sessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       title,
		AuthorType:    "agent",
		Type:          "permission_request",
		Metadata:      metadata,
	}
	var msg *models.Message
	var err error
	if requestID == "" {
		msg, err = a.svc.CreateMessage(ctx, request)
	} else {
		// A repeated bus delivery for one provider request must resolve to the
		// same transcript row instead of creating duplicate audit entries.
		messageID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("permission:"+taskID+":"+sessionID+":"+requestID)).String()
		msg, err = a.svc.CreateMessageIdempotent(ctx, messageID, request)
	}
	if err != nil {
		return "", err
	}
	return msg.ID, nil
}

// UpdatePermissionPresentation conditionally changes one exact permission
// transcript row's presentation.
func (a *messageCreatorAdapter) UpdatePermissionPresentation(ctx context.Context, request models.PermissionPresentationUpdate) (*models.Message, bool, error) {
	return a.svc.UpdatePermissionPresentation(ctx, request)
}

// UpdatePermissionMessage updates a permission message's status
func (a *messageCreatorAdapter) UpdatePermissionMessage(ctx context.Context, taskID, sessionID, requestID, pendingID string, status models.PermissionStatus) error {
	return a.svc.UpdatePermissionMessage(ctx, taskID, sessionID, requestID, pendingID, status)
}

func (a *messageCreatorAdapter) ClaimPermissionResolution(ctx context.Context, request models.PermissionResolutionClaimRequest) (*models.PermissionResolutionClaimResult, error) {
	return a.svc.ClaimPermissionResolution(ctx, request)
}

func (a *messageCreatorAdapter) FinalizePermissionResolution(ctx context.Context, request models.PermissionResolutionFinalizeRequest) (*models.PermissionResolutionFinalizeResult, error) {
	return a.svc.FinalizePermissionResolution(ctx, request)
}

func (a *messageCreatorAdapter) GetPermissionResolutionAudit(ctx context.Context, taskID, sessionID, requestID, pendingID string) (*models.PermissionResolutionAudit, error) {
	return a.svc.GetPermissionResolutionAudit(ctx, taskID, sessionID, requestID, pendingID)
}

// CreateClarificationRequestMessages emits one chat message per question in a
// clarification request bundle, all sharing the given pending_id. The frontend
// renders them as a stacked group; only the last message sets RequestsInput=true
// so the chat scrolls to the bottom of the group when the bundle arrives.
// Returns the created message IDs in the same order as the input questions.
//
// If any individual CreateMessage call fails, every previously created message
// in the bundle is deleted so we don't leave a half-rendered group dangling in
// the chat. Best-effort: if cleanup itself fails the caller still receives the
// original error and the orphan messages stay (logged at warn-level).
func clarificationQuestionData(question clarification.Question, options []interface{}) map[string]interface{} {
	data := map[string]interface{}{
		"id":      question.ID,
		"title":   question.Title,
		"prompt":  question.Prompt,
		"options": options,
	}
	if len(question.Images) > 0 {
		data["images"] = question.Images
	}
	if len(question.ImageGroups) > 0 {
		data["image_groups"] = question.ImageGroups
	}
	if question.AllowCustomText != nil {
		data["allow_custom_text"] = *question.AllowCustomText
	}
	return data
}

func clarificationOptionsData(options []clarification.Option) []interface{} {
	data := make([]interface{}, len(options))
	for j, opt := range options {
		item := map[string]interface{}{
			"option_id": opt.ID, "label": opt.Label, "description": opt.Description,
		}
		if len(opt.Images) > 0 {
			item["images"] = opt.Images
		}
		data[j] = item
	}
	return data
}

func (a *messageCreatorAdapter) CreateClarificationRequestMessages(ctx context.Context, taskID, sessionID, pendingID string, questions []clarification.Question, clarificationContext string) ([]string, error) {
	ids := make([]string, 0, len(questions))
	total := len(questions)
	for i, question := range questions {
		options := clarificationOptionsData(question.Options)

		questionData := clarificationQuestionData(question, options)

		metadata := map[string]interface{}{
			"pending_id":     pendingID,
			"question_id":    question.ID,
			"question":       questionData,
			"question_index": i,
			"question_total": total,
			"context":        clarificationContext,
			"status":         "pending",
		}

		// Only the last message marks the session as waiting for input so the
		// chat scrolls to the end of the group when the bundle arrives.
		requestsInput := i == total-1
		request := &taskservice.CreateMessageRequest{
			TaskSessionID: sessionID,
			TaskID:        taskID,
			Content:       question.Prompt,
			AuthorType:    "agent",
			Type:          "clarification_request",
			Metadata:      metadata,
			RequestsInput: requestsInput,
		}
		if deliveryOrigin, ok := origin.DeliveryOriginFromContext(ctx); ok {
			request.TurnOriginStreamID = deliveryOrigin.StreamID
			request.TurnOriginSequence = deliveryOrigin.Sequence
		}

		msg, err := a.svc.CreateMessage(ctx, request)
		if err != nil {
			a.rollbackPartialBundle(ctx, ids, pendingID)
			return nil, err
		}
		ids = append(ids, msg.ID)
	}
	a.mergeUnansweredDuplicates(ctx, taskID, pendingID, questions)
	return ids, nil
}

// clarificationDuplicateMerger is the repository write that marks older
// unanswered bundles merged into a newly asked one.
type clarificationDuplicateMerger interface {
	MergeUnansweredClarificationDuplicates(ctx context.Context, taskID, pendingID string, questions []models.ClarificationQuestionIdentity) ([]string, error)
}

// mergeUnansweredDuplicates is best-effort: the new bundle is already
// durable and answerable, so a failed merge only leaves the older duplicate
// listed as unanswered.
func (a *messageCreatorAdapter) mergeUnansweredDuplicates(ctx context.Context, taskID, pendingID string, questions []clarification.Question) {
	if a.duplicates == nil {
		return
	}
	merged, err := a.duplicates.MergeUnansweredClarificationDuplicates(ctx, taskID, pendingID, clarification.QuestionIdentities(questions))
	if err != nil {
		a.logger.Warn("failed to merge duplicate unanswered clarifications",
			zap.String("pending_id", pendingID), zap.String("task_id", taskID), zap.Error(err))
		return
	}
	if len(merged) > 0 {
		a.logger.Info("merged duplicate unanswered clarifications",
			zap.String("pending_id", pendingID), zap.Strings("merged_pending_ids", merged))
	}
}

// rollbackPartialBundle removes the messages already created when later writes
// in a multi-question bundle fail. Best-effort — failures are logged but do
// not bubble up because the caller already has a more useful error.
func (a *messageCreatorAdapter) rollbackPartialBundle(ctx context.Context, ids []string, pendingID string) {
	for _, id := range ids {
		if err := a.svc.DeleteMessage(ctx, id); err != nil {
			a.logger.Warn("failed to roll back partial clarification bundle message",
				zap.String("pending_id", pendingID),
				zap.String("message_id", id),
				zap.Error(err))
		}
	}
}

// UpdateClarificationMessage updates a clarification message's status and
// answer.
//
// A nil answer must be forwarded as an untyped nil, not as a nil
// *clarification.Answer boxed into the service method's interface{}
// parameter (COR-001): a typed nil pointer boxed into an interface produces
// a non-nil interface value, so the service's own `answer != nil` check
// would fire and write a literal "response": null into every rejected or
// cancelled clarification message's metadata.
func (a *messageCreatorAdapter) UpdateClarificationMessage(ctx context.Context, sessionID, pendingID, questionID, status string, answer *clarification.Answer) error {
	if answer == nil {
		return a.svc.UpdateClarificationMessageForQuestion(ctx, sessionID, pendingID, questionID, status, nil)
	}
	return a.svc.UpdateClarificationMessageForQuestion(ctx, sessionID, pendingID, questionID, status, answer)
}

func (a *messageCreatorAdapter) CompleteActiveClarificationBundle(
	ctx context.Context,
	pendingID, status string,
	responses map[string]interface{},
) ([]*models.Message, bool, error) {
	return a.svc.CompleteActiveClarificationBundle(ctx, pendingID, status, responses)
}

func (a *messageCreatorAdapter) FinalizeClarificationResponseDelivery(
	ctx context.Context,
	pendingID, terminalStatus string,
	claimedMessages []*models.Message,
) ([]*models.Message, bool, error) {
	return a.svc.FinalizeClarificationResponseDelivery(
		ctx,
		pendingID,
		terminalStatus,
		claimedMessages,
	)
}

func (a *messageCreatorAdapter) RestoreActiveClarificationBundle(
	ctx context.Context,
	pendingID, terminalStatus string,
	claimedMessages []*models.Message,
) ([]*models.Message, bool, error) {
	return a.svc.RestoreActiveClarificationBundle(
		ctx,
		pendingID,
		terminalStatus,
		claimedMessages,
	)
}

func (a *messageCreatorAdapter) PublishClarificationBundleUpdates(
	ctx context.Context,
	messages []*models.Message,
) error {
	return a.svc.PublishClarificationBundleUpdates(ctx, messages)
}

// CreateAgentMessageStreaming creates a new agent message with a pre-generated ID.
// This is used for real-time streaming where content arrives incrementally.
func (a *messageCreatorAdapter) CreateAgentMessageStreaming(ctx context.Context, messageID, taskID, content, agentSessionID, turnID, parentToolCallID string) error {
	_, err := a.svc.CreateMessageWithID(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       content,
		AuthorType:    "agent",
		Metadata:      a.agentMessageMetadata(ctx, agentSessionID, parentToolCallID),
	})
	return err
}

// AppendAgentMessage appends additional content to an existing streaming message.
func (a *messageCreatorAdapter) AppendAgentMessage(ctx context.Context, messageID, additionalContent string) error {
	return a.svc.AppendMessageContent(ctx, messageID, additionalContent)
}

// PublishMessageEvent announces a message that was already persisted by a
// canonical projector. It is used by the orchestrator's durable streaming
// path to notify connected clients without repeating the message write.
func (a *messageCreatorAdapter) PublishMessageEvent(ctx context.Context, eventType string, message *models.Message, receipts ...*models.ConversationMutationReceipt) error {
	return a.svc.PublishMessageEvent(ctx, eventType, message, receipts...)
}

// CreateThinkingMessageStreaming creates a new thinking message with a pre-generated ID.
// This is used for real-time streaming of agent thinking/reasoning content.
func (a *messageCreatorAdapter) CreateThinkingMessageStreaming(ctx context.Context, messageID, taskID, content, agentSessionID, turnID, parentToolCallID string) error {
	metadata := map[string]interface{}{
		"thinking": content,
	}
	if model := a.getSessionModel(ctx, agentSessionID); model != "" {
		metadata["model"] = model
	}
	if parentToolCallID != "" {
		metadata["parent_tool_call_id"] = parentToolCallID
	}
	_, err := a.svc.CreateMessageWithID(ctx, messageID, &taskservice.CreateMessageRequest{
		TaskSessionID: agentSessionID,
		TaskID:        taskID,
		TurnID:        turnID,
		Content:       "",
		AuthorType:    "agent",
		Type:          "thinking",
		Metadata:      metadata,
	})
	return err
}

// AppendThinkingMessage appends additional content to an existing streaming thinking message.
func (a *messageCreatorAdapter) AppendThinkingMessage(ctx context.Context, messageID, additionalContent string) error {
	return a.svc.AppendThinkingContent(ctx, messageID, additionalContent)
}
