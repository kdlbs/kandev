package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/kandev/kandev/internal/task/repository"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kandev/kandev/internal/agent/agents"
	agentdto "github.com/kandev/kandev/internal/agent/dto"
	"github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// mockAgentManager implements AgentManagerClient for testing
type mockAgentManager struct {
	launchAgentFunc                                       func(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error)
	startAgentProcessFunc                                 func(ctx context.Context, agentExecutionID string) error
	startupDisposition                                    lifecycle.AgentStartupDisposition
	stopAgentFunc                                         func(ctx context.Context, agentExecutionID string, force bool) error
	stopAgentWithReasonFunc                               func(ctx context.Context, agentExecutionID string, reason string, force bool) error
	resolveAgentProfileFunc                               func(ctx context.Context, profileID string) (*AgentProfileInfo, error)
	setExecutionDescriptionFunc                           func(ctx context.Context, agentExecutionID string, description string) error
	bindInitialPromptInputFunc                            func(ctx context.Context, agentExecutionID, prompt string, attachments []v1.MessageAttachment) error
	registerInitialPromptAdmissionCallbacksForAttemptFunc func(
		executionID, attemptID string,
		beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
		onDispatched, onFailure func(),
	) error
	setInitialDeliverySubmissionIDFunc func(ctx context.Context, agentExecutionID, submissionID string) error
	setExecutionEnvFunc                func(ctx context.Context, agentExecutionID string, env map[string]string) error
	executorProfileEnvFunc             func(ctx context.Context, sessionID, taskEnvironmentID string) (map[string]string, error)
	getExecutionIDForSessionFunc       func(ctx context.Context, sessionID string) (string, error)
	listExecutionsForTaskFunc          func(taskID string) []lifecycle.ExecutionReference
	isAgentCommandConfiguredFunc       func(agentExecutionID string) bool
	isAgentRunningForSessionFunc       func(ctx context.Context, sessionID string) bool
	cleanupStaleExecutionFunc          func(ctx context.Context, sessionID string) error
	cleanupStaleExecutionIfCurrentFunc func(ctx context.Context, sessionID, executionID string, updatedAt time.Time) error
	promptAgentFunc                    func(ctx context.Context, agentExecutionID, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*PromptResult, error)
	isPassthroughSessionFunc           func(ctx context.Context, sessionID string) bool
	writePassthroughStdinFunc          func(ctx context.Context, sessionID, data string) error
	markPassthroughRunningFunc         func(sessionID string) error
	resolvePassthroughConfigFunc       func(ctx context.Context, sessionID string) (agents.PassthroughConfig, error)
	launchAgentCallCount               int
	cleanupStaleExecutionCallCount     int
	setExecutionEnvCallCount           int
	setMcpModeCallCount                int
	startAgentProcessCallCount         atomic.Int32
	stopAgentCallCount                 int
	isAgentRunningForSessionCallArgs   []string
	promptAgentCallCount               int
	writePassthroughStdinCalls         []passthroughStdinCall
	markPassthroughRunningCalls        []string
}

// passthroughStdinCall captures one invocation of WritePassthroughStdin for assertions.
type passthroughStdinCall struct {
	SessionID string
	Data      string
}

func (m *mockAgentManager) LaunchAgent(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
	m.launchAgentCallCount++
	if m.launchAgentFunc != nil {
		return m.launchAgentFunc(ctx, req)
	}
	return &LaunchAgentResponse{
		AgentExecutionID: "exec-123",
		ContainerID:      "container-123",
		Status:           v1.AgentStatusStarting,
	}, nil
}

func (m *mockAgentManager) SetExecutionDescription(ctx context.Context, agentExecutionID string, description string) error {
	if m.setExecutionDescriptionFunc != nil {
		return m.setExecutionDescriptionFunc(ctx, agentExecutionID, description)
	}
	return nil
}

func (m *mockAgentManager) BindInitialPromptInput(ctx context.Context, agentExecutionID, prompt string, attachments []v1.MessageAttachment) error {
	if m.bindInitialPromptInputFunc != nil {
		return m.bindInitialPromptInputFunc(ctx, agentExecutionID, prompt, attachments)
	}
	return nil
}

func (m *mockAgentManager) RegisterInitialPromptAdmissionCallbacksForAttempt(
	executionID, attemptID string,
	beforeAdmission func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched, onFailure func(),
) error {
	if m.registerInitialPromptAdmissionCallbacksForAttemptFunc != nil {
		return m.registerInitialPromptAdmissionCallbacksForAttemptFunc(
			executionID, attemptID, beforeAdmission, onDispatched, onFailure,
		)
	}
	return nil
}

func (m *mockAgentManager) SetInitialDeliverySubmissionID(ctx context.Context, agentExecutionID, submissionID string) error {
	if m.setInitialDeliverySubmissionIDFunc != nil {
		return m.setInitialDeliverySubmissionIDFunc(ctx, agentExecutionID, submissionID)
	}
	return nil
}
func (m *mockAgentManager) SetExecutionEnv(ctx context.Context, executionID string, env map[string]string) error {
	m.setExecutionEnvCallCount++
	if m.setExecutionEnvFunc != nil {
		return m.setExecutionEnvFunc(ctx, executionID, env)
	}
	return nil
}

func (m *mockAgentManager) ExecutorProfileEnvForSession(ctx context.Context, sessionID, taskEnvironmentID string) (map[string]string, error) {
	if m.executorProfileEnvFunc != nil {
		return m.executorProfileEnvFunc(ctx, sessionID, taskEnvironmentID)
	}
	return nil, nil
}

func (m *mockAgentManager) SetMcpMode(_ context.Context, _ string, _ string) error {
	m.setMcpModeCallCount++
	return nil
}

// StartAgentProcess counts asynchronous starts before invoking the configured handler.
func (m *mockAgentManager) StartAgentProcess(ctx context.Context, agentExecutionID string) error {
	m.startAgentProcessCallCount.Add(1)
	if m.startAgentProcessFunc != nil {
		return m.startAgentProcessFunc(ctx, agentExecutionID)
	}
	return nil
}

func (m *mockAgentManager) StartupDisposition(string) lifecycle.AgentStartupDisposition {
	if m.startupDisposition == "" {
		return lifecycle.AgentStartupCreatedByAttempt
	}
	return m.startupDisposition
}

func (m *mockAgentManager) IsAgentCommandConfigured(agentExecutionID string) bool {
	if m.isAgentCommandConfiguredFunc != nil {
		return m.isAgentCommandConfiguredFunc(agentExecutionID)
	}
	return true
}

func (m *mockAgentManager) StopAgent(ctx context.Context, agentExecutionID string, force bool) error {
	m.stopAgentCallCount++
	if m.stopAgentFunc != nil {
		return m.stopAgentFunc(ctx, agentExecutionID, force)
	}
	return nil
}

func (m *mockAgentManager) StopAgentWithReason(ctx context.Context, agentExecutionID string, reason string, force bool) error {
	if m.stopAgentWithReasonFunc != nil {
		return m.stopAgentWithReasonFunc(ctx, agentExecutionID, reason, force)
	}
	return m.StopAgent(ctx, agentExecutionID, force)
}

func (m *mockAgentManager) PromptAgent(ctx context.Context, agentExecutionID string, prompt string, attachments []v1.MessageAttachment, dispatchOnly bool) (*PromptResult, error) {
	m.promptAgentCallCount++
	if m.promptAgentFunc != nil {
		return m.promptAgentFunc(ctx, agentExecutionID, prompt, attachments, dispatchOnly)
	}
	return nil, nil
}

func (m *mockAgentManager) CancelAgent(ctx context.Context, sessionID string) error {
	return nil
}

func (m *mockAgentManager) RespondToPermissionBySessionID(ctx context.Context, sessionID, pendingID, optionID string, cancelled bool) error {
	return nil
}

func (m *mockAgentManager) ListPendingPermissionsBySessionID(context.Context, string) ([]streams.PendingAgentPermission, error) {
	return nil, nil
}

func (m *mockAgentManager) ResolvePermissionBySessionID(context.Context, string, string, string, string) (*streams.PermissionResolveResponse, error) {
	return nil, nil
}

func (m *mockAgentManager) CancelPermissionBySessionID(context.Context, string, string, string) (*streams.PermissionCancelResponse, error) {
	return nil, nil
}

func (m *mockAgentManager) ProbeBackgroundWorkloads(ctx context.Context, sessionID string) (client.ProbeResult, error) {
	return client.ProbeResultUnknown, nil
}

func (m *mockAgentManager) RestartAgentProcess(ctx context.Context, agentExecutionID string) error {
	return nil
}
func (m *mockAgentManager) ResetAgentContext(ctx context.Context, agentExecutionID string) error {
	return nil
}

func (m *mockAgentManager) SetSessionModelBySessionID(ctx context.Context, sessionID, modelID string) error {
	return fmt.Errorf("not supported")
}

func (m *mockAgentManager) SetSessionModeBySessionID(ctx context.Context, sessionID, modeID string) error {
	return fmt.Errorf("not supported")
}

func (m *mockAgentManager) IsAgentRunningForSession(ctx context.Context, sessionID string) bool {
	m.isAgentRunningForSessionCallArgs = append(m.isAgentRunningForSessionCallArgs, sessionID)
	if m.isAgentRunningForSessionFunc != nil {
		return m.isAgentRunningForSessionFunc(ctx, sessionID)
	}
	return false
}

func (m *mockAgentManager) IsAgentReadyForPrompt(ctx context.Context, sessionID string) bool {
	return m.IsAgentRunningForSession(ctx, sessionID)
}

func (m *mockAgentManager) WasSessionInitialized(_ string) bool { return false }
func (m *mockAgentManager) GetSessionAuthMethods(_ string) []streams.AuthMethodInfo {
	return nil
}
func (m *mockAgentManager) IsPassthroughSession(ctx context.Context, sessionID string) bool {
	if m.isPassthroughSessionFunc != nil {
		return m.isPassthroughSessionFunc(ctx, sessionID)
	}
	return false
}
func (m *mockAgentManager) WritePassthroughStdin(ctx context.Context, sessionID string, data string) error {
	m.writePassthroughStdinCalls = append(m.writePassthroughStdinCalls, passthroughStdinCall{
		SessionID: sessionID,
		Data:      data,
	})
	if m.writePassthroughStdinFunc != nil {
		return m.writePassthroughStdinFunc(ctx, sessionID, data)
	}
	return nil
}
func (m *mockAgentManager) ResolvePassthroughConfig(ctx context.Context, sessionID string) (agents.PassthroughConfig, error) {
	if m.resolvePassthroughConfigFunc != nil {
		return m.resolvePassthroughConfigFunc(ctx, sessionID)
	}
	// Default to a sensible passthrough config (SubmitSequence "\r") when the
	// session is in passthrough mode, so most tests don't need to override.
	if m.isPassthroughSessionFunc != nil && m.isPassthroughSessionFunc(ctx, sessionID) {
		return agents.PassthroughConfig{Supported: true, SubmitSequence: "\r"}, nil
	}
	return agents.PassthroughConfig{}, nil
}
func (m *mockAgentManager) MarkPassthroughRunning(sessionID string) error {
	m.markPassthroughRunningCalls = append(m.markPassthroughRunningCalls, sessionID)
	if m.markPassthroughRunningFunc != nil {
		return m.markPassthroughRunningFunc(sessionID)
	}
	return nil
}

func (m *mockAgentManager) GetRemoteRuntimeStatusBySession(ctx context.Context, sessionID string) (*RemoteRuntimeStatus, error) {
	return nil, nil
}
func (m *mockAgentManager) PollRemoteStatusForRecords(ctx context.Context, records []RemoteStatusPollRequest) {
}
func (m *mockAgentManager) CleanupStaleExecutionBySessionID(ctx context.Context, sessionID string) error {
	m.cleanupStaleExecutionCallCount++
	if m.cleanupStaleExecutionFunc != nil {
		return m.cleanupStaleExecutionFunc(ctx, sessionID)
	}
	return nil
}
func (m *mockAgentManager) CleanupStaleExecutionBySessionIDIfCurrent(
	ctx context.Context,
	sessionID, executionID string,
	updatedAt time.Time,
) error {
	m.cleanupStaleExecutionCallCount++
	if m.cleanupStaleExecutionIfCurrentFunc != nil {
		return m.cleanupStaleExecutionIfCurrentFunc(ctx, sessionID, executionID, updatedAt)
	}
	if m.cleanupStaleExecutionFunc != nil {
		return m.cleanupStaleExecutionFunc(ctx, sessionID)
	}
	return nil
}
func (m *mockAgentManager) EnsureWorkspaceExecutionForSession(ctx context.Context, taskID, sessionID string) error {
	return nil
}
func (m *mockAgentManager) GetExecutionIDForSession(ctx context.Context, sessionID string) (string, error) {
	if m.getExecutionIDForSessionFunc != nil {
		return m.getExecutionIDForSessionFunc(ctx, sessionID)
	}
	return "", lifecycle.ErrNoExecutionForSession
}
func (m *mockAgentManager) ListExecutionsForTask(taskID string) []lifecycle.ExecutionReference {
	if m.listExecutionsForTaskFunc != nil {
		return m.listExecutionsForTaskFunc(taskID)
	}
	return nil
}

func (m *mockAgentManager) ResolveAgentProfile(ctx context.Context, profileID string) (*AgentProfileInfo, error) {
	if m.resolveAgentProfileFunc != nil {
		return m.resolveAgentProfileFunc(ctx, profileID)
	}
	return &AgentProfileInfo{
		ProfileID:   profileID,
		ProfileName: "Test Profile",
		AgentID:     "agent-123",
		AgentName:   "Test Agent",
		Model:       "claude-3-opus",
	}, nil
}

func (m *mockAgentManager) GetGitLog(ctx context.Context, sessionID, baseCommit string, limit int, targetBranch string) (*client.GitLogResult, error) {
	return nil, nil
}

func (m *mockAgentManager) GetCumulativeDiff(ctx context.Context, sessionID, baseCommit string) (*client.CumulativeDiffResult, error) {
	return nil, nil
}

func (m *mockAgentManager) GetGitStatus(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	// Return a mock git status with a head commit for base commit capture
	return &client.GitStatusResult{
		Success:    true,
		Branch:     "main",
		HeadCommit: "abc123def456",
	}, nil
}

func (m *mockAgentManager) GetGitStatusFresh(ctx context.Context, sessionID string) (*client.GitStatusResult, error) {
	return m.GetGitStatus(ctx, sessionID)
}

func (m *mockAgentManager) WaitForAgentctlReady(ctx context.Context, sessionID string) error {
	// Mock returns immediately
	return nil
}

// mockRepository implements executorStore for testing
type mockRepository struct {
	// Membership is not exercised by this fake; the embedded default
	// reports no membership, which is the narrower answer.
	repository.UnsupportedWorkspaceMembers
	mu                   sync.Mutex
	sessions             map[string]*models.TaskSession
	tasks                map[string]*models.Task
	taskRepositories     map[string]*models.TaskRepository
	repositories         map[string]*models.Repository
	executors            map[string]*models.Executor
	executorProfiles     map[string]*models.ExecutorProfile
	executorsRunning     map[string]*models.ExecutorRunning
	taskEnvironments     map[string]*models.TaskEnvironment
	taskEnvironmentRepos map[string][]*models.TaskEnvironmentRepo // env_id → rows
	// failMaterializationCalls records sessions whose claim release was requested.
	failMaterializationCalls []string
	// reelectFailedCalls records environments whose re-election was requested;
	// reelectFailedFunc, when set, replaces the default re-election outcome.
	reelectFailedCalls []string
	reelectFailedFunc  func(ctx context.Context, environmentID, sessionID string) (bool, error)
	plans              map[string]*models.TaskPlan // task_id → plan

	// Optional hook to inject behavior into GetTaskSession (e.g. simulate a
	// transient DB error); if nil, the default map lookup is used.
	getTaskSessionFunc             func(ctx context.Context, id string) (*models.TaskSession, error)
	getTaskFunc                    func(ctx context.Context, id string) (*models.Task, error)
	getTaskEnvironmentFunc         func(ctx context.Context, id string) (*models.TaskEnvironment, error)
	getTaskEnvironmentByTaskIDFunc func(ctx context.Context, taskID string) (*models.TaskEnvironment, error)
	getExecutorRunningFunc         func(ctx context.Context, sessionID string) (*models.ExecutorRunning, error)
	getExecutorFunc                func(ctx context.Context, id string) (*models.Executor, error)
	deleteExecutorRunningFunc      func(ctx context.Context, sessionID string) error
	hasExecutorRunningFunc         func(ctx context.Context, sessionID string) (bool, error)
	createTaskEnvironmentRepoErr   error
	finalizeTaskEnvironmentErr     error
	createTaskSessionFunc          func(ctx context.Context, session *models.TaskSession) error
	// listTaskRepositoriesFunc, when non-nil, overrides ListTaskRepositories
	// entirely — used to simulate a transient attachment-set read failure.
	listTaskRepositoriesFunc func(ctx context.Context, taskID string) ([]*models.TaskRepository, error)
	// getTaskSessionByTaskAndAgentFunc, when non-nil, overrides
	// GetTaskSessionByTaskAndAgent entirely — used to simulate a transient
	// lookup failure (e.g. the AC-003.7 re-read-after-conflict arm in
	// createOfficeSessionWithBoundedRecovery), which the default map lookup
	// can never produce on its own.
	getTaskSessionByTaskAndAgentFunc      func(ctx context.Context, taskID, agentInstanceID string) (*models.TaskSession, error)
	updateTaskSessionStateFunc            func(ctx context.Context, sessionID string, state models.TaskSessionState, errorMessage string) error
	updateTaskSessionWorkspaceBindingFunc func(
		ctx context.Context,
		session *models.TaskSession,
		expected models.TaskSessionState,
		attemptID string,
	) (bool, time.Time, error)
	updateTaskSessionResumeStateIfCurrentAttemptFunc func(
		ctx context.Context,
		taskID, sessionID, attemptID string,
		expected, next models.TaskSessionState,
		errorMessage string,
		updateState bool,
		restoreCredentialSnapshot, credentialSnapshotPresent bool,
		credentialSnapshot interface{},
	) (bool, time.Time, error)
	listActiveTaskSessionsByTaskIDFunc func(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	// listTaskSessionsFunc, when non-nil, overrides ListTaskSessions
	// entirely — used to simulate a transient sibling-session read failure
	// (the session-coresidency observation's fail-closed skip path).
	listTaskSessionsFunc                              func(ctx context.Context, taskID string) ([]*models.TaskSession, error)
	listExecutorsRunningByTaskIDFunc                  func(ctx context.Context, taskID string) ([]*models.ExecutorRunning, error)
	repairWorkspaceInventoryFunc                      func(ctx context.Context, repair *models.WorkspaceInventoryRepair) (*models.WorkspaceInventoryRecoveryReceipt, error)
	getWorkspaceInventoryRepairReceiptFunc            func(ctx context.Context, taskID, idempotencyKey string) (*models.WorkspaceInventoryRecoveryReceipt, error)
	getWorkspaceInventoryRepairReceiptForRowFunc      func(ctx context.Context, taskID, environmentRepoID string) (*models.WorkspaceInventoryRecoveryReceipt, error)
	recordWorkspaceInventoryPostRepairAttestationFunc func(ctx context.Context, taskID, idempotencyKey string, evidence *models.WorkspaceInventoryPreservation, matched bool, verifiedAt time.Time) error
	// workspaceInventoryReceipts is the default in-memory store used by
	// RepairWorkspaceInventory/GetWorkspaceInventoryRepairReceipt/
	// RecordWorkspaceInventoryPostRepairAttestation when a test does not
	// override the corresponding *Func hook, so tests can exercise the real
	// executor-level idempotency short-circuit and attestation wiring
	// end-to-end against the mock alone.
	workspaceInventoryReceipts map[string]*models.WorkspaceInventoryRecoveryReceipt
	inventoryClaims            map[string]*models.TaskEnvironmentRecoveryClaim
	// Optional hook invoked at the top of UpdateTaskStateIfCurrentIn, before
	// it reads task state/archived_at. Lets tests simulate the exact TOCTOU
	// window this CAS closes: an earlier (non-transactional) archived-state
	// guard already passed, then an archive commits in the gap before this
	// call — the hook mutates the task here to model that gap. If nil, the
	// CAS runs immediately against the task as currently seeded.
	preCASHook func(taskID string)
	// updateTaskStateIfNotArchivedCh, when non-nil, receives a non-blocking
	// signal every time UpdateTaskStateIfNotArchived records a call — lets
	// tests wait via select instead of polling with time.Sleep for a
	// background goroutine's call to land. Buffered so a signal is never
	// lost even if the test hasn't started waiting yet.
	updateTaskStateIfNotArchivedCh chan struct{}

	// Track calls for verification
	createTaskSessionCalls                 []*models.TaskSession
	updateTaskSessionCalls                 []*models.TaskSession
	updateTaskSessionSnapshots             []*models.TaskSession
	workspaceBindingWrites                 []workspaceBindingWrite
	updateTaskSessionIfCurrentCalls        int
	updateTaskSessionIfCurrentFailOn       int
	updateTaskSessionIfCurrentFailErr      error
	updateTaskSessionStateIfCurrentCalls   int
	updateTaskSessionStateIfCurrentFailOn  int
	updateTaskSessionStateIfCurrentFailErr error
	setSessionMetadataKeyCalls             []setSessionMetadataKeyCall
	setSessionPrimaryCalls                 []string
	createTaskEnvironmentCalls             []*models.TaskEnvironment
	sharedWorkspaceBindingCalls            []sharedWorkspaceBindingCall
	updateTaskEnvironmentCalls             []*models.TaskEnvironment
	finalizeTaskEnvironmentCalls           []*models.TaskEnvironment
	updateTaskStateIfCurrentInCalls        []updateTaskStateIfCurrentInCall
	updateTaskStateIfNotArchivedCalls      []updateTaskStateIfNotArchivedCall

	// writeCallLog records the relative order of environment-row and
	// environment-status writes (e.g. "create_repo", "update_env") so tests
	// can pin ordering invariants that a call-count assertion alone cannot
	// catch — see TestPersistTaskEnvironment_NonMaterializerSiblingPersistsReposBeforeReady.
	writeCallLog []string
}

type sharedWorkspaceBindingCall struct {
	Session *models.TaskSession
	GroupID string
}

type workspaceBindingWrite struct {
	SessionID         string
	TaskEnvironmentID string
	WorkspacePath     string
	ExpectedState     models.TaskSessionState
	AttemptID         string
}

// updateTaskStateIfCurrentInCall records one UpdateTaskStateIfCurrentIn
// invocation so tests can assert callers route guarded REVIEW writes
// through the archive-aware CAS instead of the unconditional
// UpdateTaskState.
type updateTaskStateIfCurrentInCall struct {
	TaskID  string
	State   v1.TaskState
	Allowed []v1.TaskState
}

// updateTaskStateIfNotArchivedCall records one UpdateTaskStateIfNotArchived
// invocation — the IN_PROGRESS/FAILED-writer analog of
// updateTaskStateIfCurrentInCall, used to assert those callers route
// through the archive-aware CAS instead of the unconditional UpdateTaskState.
type updateTaskStateIfNotArchivedCall struct {
	TaskID string
	State  v1.TaskState
}

type setSessionMetadataKeyCall struct {
	SessionID string
	Key       string
	Value     interface{}
}

func newMockRepository() *mockRepository {
	return &mockRepository{
		sessions:         make(map[string]*models.TaskSession),
		tasks:            make(map[string]*models.Task),
		taskRepositories: make(map[string]*models.TaskRepository),
		repositories:     make(map[string]*models.Repository),
		executors: map[string]*models.Executor{
			"executor-123":            {ID: "executor-123", Type: models.ExecutorTypeLocal},
			"executor":                {ID: "executor", Type: models.ExecutorTypeLocal},
			"exec-local":              {ID: "exec-local", Type: models.ExecutorTypeLocal},
			"exec-1":                  {ID: "exec-1", Type: models.ExecutorTypeLocal},
			"exec-special":            {ID: "exec-special", Type: models.ExecutorTypeLocal},
			"executor-local":          {ID: "executor-local", Type: models.ExecutorTypeLocal},
			"exec-worktree":           {ID: "exec-worktree", Type: models.ExecutorTypeWorktree},
			"exec-local-docker":       {ID: "exec-local-docker", Type: models.ExecutorTypeLocalDocker},
			"executor-1":              {ID: "executor-1", Type: models.ExecutorTypeLocal},
			"executor-runner":         {ID: "executor-runner", Type: models.ExecutorTypeLocal},
			"local-executor":          {ID: "local-executor", Type: models.ExecutorTypeLocal},
			"executor-worktree":       {ID: "executor-worktree", Type: models.ExecutorTypeWorktree},
			"executor-home":           {ID: "executor-home", Type: models.ExecutorTypeLocal},
			"projection-executor":     {ID: "projection-executor", Type: models.ExecutorTypeLocal},
			"workspace-same-executor": {ID: "workspace-same-executor", Type: models.ExecutorTypeLocal},
			"stale-executor":          {ID: "stale-executor", Type: models.ExecutorTypeLocal},
			"repointed-executor":      {ID: "repointed-executor", Type: models.ExecutorTypeLocal},
			"executor-transition-ssh": {ID: "executor-transition-ssh", Type: models.ExecutorTypeSSH},
			"executor-k8s":            {ID: "executor-k8s", Type: models.ExecutorTypeKubernetes},
		},
		executorProfiles:               make(map[string]*models.ExecutorProfile),
		executorsRunning:               make(map[string]*models.ExecutorRunning),
		taskEnvironments:               make(map[string]*models.TaskEnvironment),
		taskEnvironmentRepos:           make(map[string][]*models.TaskEnvironmentRepo),
		workspaceInventoryReceipts:     make(map[string]*models.WorkspaceInventoryRecoveryReceipt),
		plans:                          make(map[string]*models.TaskPlan),
		updateTaskStateIfNotArchivedCh: make(chan struct{}, 8),
	}
}

// Implement required repository methods

func (m *mockRepository) GetPrimaryTaskRepository(ctx context.Context, taskID string) (*models.TaskRepository, error) {
	// Delegate to ListTaskRepositories, mirroring the sqlite implementation
	// (GetPrimaryTaskRepository there is a thin wrapper over
	// ListTaskRepositories()[0]) so the mock's primary selection agrees with
	// its own ordering instead of raw map iteration order.
	repos, err := m.ListTaskRepositories(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if len(repos) == 0 {
		return nil, nil
	}
	return repos[0], nil
}

func (m *mockRepository) GetRepository(ctx context.Context, id string) (*models.Repository, error) {
	if repo, ok := m.repositories[id]; ok {
		return repo, nil
	}
	return nil, nil
}

func (m *mockRepository) CreateTaskSession(ctx context.Context, session *models.TaskSession) error {
	m.mu.Lock()
	m.createTaskSessionCalls = append(m.createTaskSessionCalls, session)
	fn := m.createTaskSessionFunc
	if fn == nil {
		m.sessions[session.ID] = session
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()
	return fn(ctx, session)
}

func (m *mockRepository) CreateTaskSessionWithSharedGroupWorkspaceBinding(ctx context.Context, session *models.TaskSession, environment *models.TaskEnvironment, groupID string) error {
	m.mu.Lock()
	m.sharedWorkspaceBindingCalls = append(m.sharedWorkspaceBindingCalls, sharedWorkspaceBindingCall{Session: session, GroupID: groupID})
	if environment.ID == "" {
		environment.ID = "environment-" + session.ID
	}
	session.TaskEnvironmentID = environment.ID
	m.taskEnvironments[environment.ID] = environment
	m.mu.Unlock()
	return m.CreateTaskSession(ctx, session)
}

func (m *mockRepository) ClaimInheritedTaskEnvironmentTransition(
	_ context.Context,
	taskID, sessionID, inheritedEnvironmentID, executorType, executorID, executorProfileID string,
) (*models.TaskEnvironment, bool, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var canonical *models.TaskEnvironment
	for _, environment := range m.taskEnvironments {
		if environment != nil && environment.TaskID == taskID {
			canonical = environment
			break
		}
	}
	session := m.sessions[sessionID]
	if session == nil || session.TaskID != taskID {
		return nil, false, false, fmt.Errorf("transition session not found")
	}
	if canonical == nil {
		return m.claimMockInheritedEnvironmentTransition(
			taskID, sessionID, inheritedEnvironmentID, executorType, executorID, executorProfileID, session,
		)
	}
	return m.attachMockCanonicalTransitionEnvironment(sessionID, executorType, executorID, executorProfileID, canonical, session)
}

func (m *mockRepository) claimMockInheritedEnvironmentTransition(
	taskID, sessionID, inheritedEnvironmentID, executorType, executorID, executorProfileID string,
	session *models.TaskSession,
) (*models.TaskEnvironment, bool, bool, error) {
	inherited := m.taskEnvironments[inheritedEnvironmentID]
	if inherited == nil || inherited.TaskID == taskID {
		return nil, false, false, nil
	}
	inheritedExecutorType, known := inherited.EffectiveExecutorType()
	if !known {
		return nil, false, false, models.ErrWorkspaceReuseUnsafe
	}
	if string(inheritedExecutorType) == executorType || executorType == string(models.ExecutorTypeKubernetes) {
		return nil, false, false, nil
	}
	if inheritedExecutorType == models.ExecutorTypeKubernetes {
		return nil, false, false, models.ErrWorkspaceReuseUnsafe
	}
	canonical := &models.TaskEnvironment{
		ID: "env-" + taskID, TaskID: taskID, ExecutorType: executorType,
		ExecutorID: executorID, ExecutorProfileID: executorProfileID,
		Status: models.TaskEnvironmentStatusCreating, MaterializationSessionID: sessionID,
	}
	m.taskEnvironments[canonical.ID] = canonical
	m.createTaskEnvironmentCalls = append(m.createTaskEnvironmentCalls, canonical)
	changed := session.TaskEnvironmentID != canonical.ID
	session.TaskEnvironmentID = canonical.ID
	session.WorkspacePath = ""
	return canonical, true, changed, nil
}

func (m *mockRepository) attachMockCanonicalTransitionEnvironment(
	sessionID, executorType, executorID, executorProfileID string,
	canonical *models.TaskEnvironment,
	session *models.TaskSession,
) (*models.TaskEnvironment, bool, bool, error) {
	canonicalExecutorType, known := canonical.EffectiveExecutorType()
	if !known {
		return nil, false, false, models.ErrWorkspaceReuseUnsafe
	}
	if string(canonicalExecutorType) != executorType {
		session.TaskEnvironmentID = canonical.ID
		session.WorkspacePath = canonical.WorkspacePath
		return nil, false, false, fmt.Errorf("%w: canonical task environment uses executor %q; selected executor is %q",
			models.ErrWorkspaceExecutorMismatch, canonicalExecutorType, executorType)
	}
	if err := m.recoverMockCanonicalTransitionEnvironment(sessionID, executorID, executorProfileID, canonical); err != nil {
		return nil, false, false, err
	}
	changed := session.TaskEnvironmentID != canonical.ID
	session.TaskEnvironmentID = canonical.ID
	session.WorkspacePath = canonical.WorkspacePath
	return canonical, true, changed, nil
}

func (m *mockRepository) recoverMockCanonicalTransitionEnvironment(
	sessionID, executorID, executorProfileID string,
	canonical *models.TaskEnvironment,
) error {
	switch canonical.Status {
	case models.TaskEnvironmentStatusFailed:
		if canonical.WorkspacePath != "" || canonical.ContainerID != "" || canonical.SandboxID != "" || len(canonical.Repos) != 0 {
			return models.ErrTaskEnvironmentResetRequired
		}
		canonical.Status = models.TaskEnvironmentStatusCreating
		canonical.MaterializationSessionID = sessionID
		canonical.ExecutorID = executorID
		canonical.ExecutorProfileID = executorProfileID
	case models.TaskEnvironmentStatusCreating, models.TaskEnvironmentStatusReady, models.TaskEnvironmentStatusStopped:
	default:
		return fmt.Errorf("%w: canonical task environment is not attachable", models.ErrWorkspaceReuseUnsafe)
	}
	return nil
}

func (m *mockRepository) GetTaskSession(ctx context.Context, id string) (*models.TaskSession, error) {
	m.mu.Lock()
	fn := m.getTaskSessionFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[id]; ok {
		// SQLite scans each query into a fresh value. Match that ownership
		// boundary so concurrent executor paths cannot share mutable rows.
		return cloneMockTaskSession(session), nil
	}
	return nil, nil
}

func (m *mockRepository) UpdateTaskSession(ctx context.Context, session *models.TaskSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateTaskSessionCalls = append(m.updateTaskSessionCalls, session)
	m.sessions[session.ID] = cloneMockTaskSession(session)
	return nil
}

func (m *mockRepository) PinTaskSessionStateLayoutIfCurrentAttempt(
	ctx context.Context,
	pin models.TaskSessionStateLayoutPin,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[pin.SessionID]
	if !ok {
		return false, models.ErrTaskSessionNotFound
	}
	if session.StateLayoutKnown && session.StateLayout != "" &&
		session.StateLayout != pin.Layout {
		return false, models.ErrTaskSessionStateLayoutConflict
	}
	attemptID, _ := session.Metadata[models.SessionMetaKeyAgentStartAttemptID].(string)
	if pin.ExpectedState != "" && session.State != pin.ExpectedState ||
		(pin.EnvironmentID != "" && session.TaskEnvironmentID != pin.EnvironmentID) ||
		(pin.IncarnationID != "" && session.QueueIncarnationID != pin.IncarnationID) ||
		(pin.StartAttemptID != "" && attemptID != pin.StartAttemptID) {
		return false, models.ErrTaskSessionStateLayoutStale
	}
	session.StateLayout = pin.Layout
	session.StateLayoutKnown = true
	return true, nil
}

func (m *mockRepository) UpdateTaskSessionIfCurrentState(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[session.ID]
	if !ok {
		return false, models.ErrTaskSessionNotFound
	}
	if current.State != expected {
		return false, nil
	}
	m.updateTaskSessionIfCurrentCalls++
	if m.updateTaskSessionIfCurrentFailOn > 0 &&
		m.updateTaskSessionIfCurrentCalls == m.updateTaskSessionIfCurrentFailOn {
		return false, m.updateTaskSessionIfCurrentFailErr
	}
	m.updateTaskSessionSnapshots = append(m.updateTaskSessionSnapshots, cloneMockTaskSession(session))
	m.updateTaskSessionCalls = append(m.updateTaskSessionCalls, session)
	m.sessions[session.ID] = cloneMockTaskSession(session)
	return true, nil
}

func (m *mockRepository) UpdateTaskSessionIfCurrentStateWithStartAttempt(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	return m.UpdateTaskSessionIfCurrentStateForLaunch(ctx, session, expected, attemptID)
}

func (m *mockRepository) UpdateTaskSessionIfCurrentStateForLaunch(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[session.ID]
	if !ok {
		return false, models.ErrTaskSessionNotFound
	}
	if current.State != expected || models.WorkflowParkingSupersedesLaunch(session, current, expected) {
		return false, nil
	}
	if attemptID != "" {
		if session.Metadata == nil {
			session.Metadata = make(map[string]interface{})
		}
		session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	}
	m.updateTaskSessionIfCurrentCalls++
	if m.updateTaskSessionIfCurrentFailOn > 0 &&
		m.updateTaskSessionIfCurrentCalls == m.updateTaskSessionIfCurrentFailOn {
		return false, m.updateTaskSessionIfCurrentFailErr
	}
	m.updateTaskSessionSnapshots = append(m.updateTaskSessionSnapshots, cloneMockTaskSession(session))
	m.updateTaskSessionCalls = append(m.updateTaskSessionCalls, session)
	m.sessions[session.ID] = cloneMockTaskSession(session)
	return true, nil
}

func (m *mockRepository) UpdateTaskSessionAgentStartAttemptIfCurrentStateForLaunch(
	_ context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[session.ID]
	if !ok {
		return false, models.ErrTaskSessionNotFound
	}
	if current.State != expected || models.WorkflowParkingSupersedesLaunch(session, current, expected) {
		return false, nil
	}
	if current.Metadata == nil {
		current.Metadata = make(map[string]interface{})
	}
	current.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyAgentStartAttemptID] = attemptID
	m.updateTaskSessionSnapshots = append(m.updateTaskSessionSnapshots, cloneMockTaskSession(session))
	m.updateTaskSessionCalls = append(m.updateTaskSessionCalls, session)
	return true, nil
}

func (m *mockRepository) UpdateTaskSessionWorkspaceBindingIfCurrentAttempt(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	attemptID string,
) (bool, time.Time, error) {
	m.mu.Lock()
	fn := m.updateTaskSessionWorkspaceBindingFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, session, expected, attemptID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[session.ID]
	if !ok {
		return false, time.Time{}, nil
	}
	if current.TaskID != session.TaskID || current.State != expected {
		return false, time.Time{}, nil
	}
	if attemptID != "" && models.StringFromAny(current.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != attemptID {
		return false, time.Time{}, nil
	}
	now := time.Now().UTC()
	m.workspaceBindingWrites = append(m.workspaceBindingWrites, workspaceBindingWrite{
		SessionID:         session.ID,
		TaskEnvironmentID: session.TaskEnvironmentID,
		WorkspacePath:     session.WorkspacePath,
		ExpectedState:     expected,
		AttemptID:         attemptID,
	})
	current.TaskEnvironmentID = session.TaskEnvironmentID
	current.WorkspacePath = session.WorkspacePath
	current.UpdatedAt = now
	session.UpdatedAt = now
	return true, now, nil
}

func (m *mockRepository) UpdateTaskSessionResumeStateIfCurrentAttempt(
	ctx context.Context,
	taskID, sessionID, attemptID string,
	expected, next models.TaskSessionState,
	errorMessage string,
	updateState bool,
	restoreCredentialSnapshot, credentialSnapshotPresent bool,
	credentialSnapshot interface{},
) (bool, time.Time, error) {
	m.mu.Lock()
	fn := m.updateTaskSessionResumeStateIfCurrentAttemptFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, taskID, sessionID, attemptID, expected, next, errorMessage, updateState,
			restoreCredentialSnapshot, credentialSnapshotPresent, credentialSnapshot)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[sessionID]
	if !ok || current == nil || current.TaskID != taskID || current.State != expected ||
		models.StringFromAny(current.Metadata[models.SessionMetaKeyAgentStartAttemptID]) != attemptID {
		return false, time.Time{}, nil
	}
	now := time.Now().UTC()
	if updateState {
		current.State = next
		current.ErrorMessage = errorMessage
		if next == models.TaskSessionStateCompleted || next == models.TaskSessionStateFailed ||
			next == models.TaskSessionStateCancelled {
			current.CompletedAt = &now
		} else {
			current.CompletedAt = nil
		}
	}
	current.UpdatedAt = now
	if restoreCredentialSnapshot {
		if current.Metadata == nil {
			current.Metadata = make(map[string]interface{})
		} else {
			current.Metadata = cloneMockSessionMap(current.Metadata)
		}
		if credentialSnapshotPresent {
			current.Metadata[models.SessionMetaKeyGitCredentialSnapshot] = credentialSnapshot
		} else {
			delete(current.Metadata, models.SessionMetaKeyGitCredentialSnapshot)
		}
	}
	return true, now, nil
}

// UpdateTaskSessionStateIfCurrent mirrors the production narrow-CAS
// semantics: only state/error_message/completed_at/updated_at change, so a
// concurrent update to any other field on the stored session survives.
func (m *mockRepository) UpdateTaskSessionStateIfCurrent(
	_ context.Context,
	id string,
	expected, status models.TaskSessionState,
	errorMessage string,
) (bool, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.sessions[id]
	if !ok {
		return false, time.Time{}, models.ErrTaskSessionNotFound
	}
	if current.State != expected {
		return false, time.Time{}, nil
	}
	m.updateTaskSessionStateIfCurrentCalls++
	if m.updateTaskSessionStateIfCurrentFailOn > 0 &&
		m.updateTaskSessionStateIfCurrentCalls == m.updateTaskSessionStateIfCurrentFailOn {
		return false, time.Time{}, m.updateTaskSessionStateIfCurrentFailErr
	}
	now := time.Now().UTC()
	current.State = status
	current.ErrorMessage = errorMessage
	current.UpdatedAt = now
	if status == models.TaskSessionStateCompleted ||
		status == models.TaskSessionStateFailed ||
		status == models.TaskSessionStateCancelled {
		current.CompletedAt = &now
	} else {
		current.CompletedAt = nil
	}
	return true, now, nil
}

// CommitBootstrapFailureIfCurrentExecution mirrors the production admission
// boundary for executor tests. The fake has no separate executor table, so the
// session's execution identity is the equivalent ownership fence.
func (m *mockRepository) CommitBootstrapFailureIfCurrentExecution(
	_ context.Context,
	taskID, sessionID, agentExecutionID string,
	expectedState models.TaskSessionState,
	expectedStamp string,
	errorValue models.LastAgentError,
) (bool, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[sessionID]
	if !ok || session == nil || (session.TaskID != "" && session.TaskID != taskID) || session.State != expectedState {
		return false, time.Time{}, nil
	}
	if agentExecutionID != "" && session.AgentExecutionID != "" && session.AgentExecutionID != agentExecutionID {
		return false, time.Time{}, nil
	}
	current, hasCurrent := models.LoadLastAgentError(session.Metadata)
	if expectedStamp == "" {
		if hasCurrent {
			return false, time.Time{}, nil
		}
	} else if !hasCurrent || current.Stamp() != expectedStamp {
		return false, time.Time{}, nil
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[models.SessionMetaKeyLastAgentError] = errorValue
	now := time.Now().UTC()
	session.State = models.TaskSessionStateFailed
	session.ErrorMessage = errorValue.Message
	session.CompletedAt = &now
	session.UpdatedAt = now
	return true, now, nil
}

func (m *mockRepository) UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(
	ctx context.Context,
	session *models.TaskSession,
	expected models.TaskSessionState,
	keys []string,
) (bool, error) {
	updated := cloneMockTaskSession(session)
	for _, key := range keys {
		delete(updated.Metadata, key)
	}
	return m.UpdateTaskSessionIfCurrentState(ctx, updated, expected)
}

func cloneMockTaskSession(session *models.TaskSession) *models.TaskSession {
	if session == nil {
		return nil
	}
	clone := *session
	clone.Metadata = cloneMockSessionMap(session.Metadata)
	clone.AgentProfileSnapshot = cloneMockSessionMap(session.AgentProfileSnapshot)
	clone.ExecutorSnapshot = cloneMockSessionMap(session.ExecutorSnapshot)
	clone.EnvironmentSnapshot = cloneMockSessionMap(session.EnvironmentSnapshot)
	clone.RepositorySnapshot = cloneMockSessionMap(session.RepositorySnapshot)
	if session.Worktrees != nil {
		clone.Worktrees = make([]*models.TaskEnvironmentRepo, len(session.Worktrees))
		for i, worktree := range session.Worktrees {
			if worktree == nil {
				continue
			}
			worktreeClone := *worktree
			clone.Worktrees[i] = &worktreeClone
		}
	}
	if session.CompletedAt != nil {
		completedAt := *session.CompletedAt
		clone.CompletedAt = &completedAt
	}
	return &clone
}

func cloneMockSessionMap(values map[string]interface{}) map[string]interface{} {
	if values == nil {
		return nil
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		panic(fmt.Sprintf("marshal mock task session map: %v", err))
	}
	var clone map[string]interface{}
	if err := json.Unmarshal(encoded, &clone); err != nil {
		panic(fmt.Sprintf("unmarshal mock task session map: %v", err))
	}
	return clone
}

func (m *mockRepository) UpdateTaskSessionAgentProfileSnapshot(
	_ context.Context,
	sessionID string,
	snapshot map[string]interface{},
) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.sessions[sessionID]
	if !ok {
		return fmt.Errorf("session not found: %s", sessionID)
	}
	session.AgentProfileSnapshot = snapshot
	return nil
}

func (m *mockRepository) SetSessionPrimary(ctx context.Context, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setSessionPrimaryCalls = append(m.setSessionPrimaryCalls, sessionID)
	for _, session := range m.sessions {
		session.IsPrimary = session.ID == sessionID
	}
	return nil
}

func (m *mockRepository) UpdateTaskStateIfPrimarySessionState(
	_ context.Context,
	taskID, sessionID string,
	expectedSessionState models.TaskSessionState,
	state v1.TaskState,
) (v1.TaskState, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	task := m.tasks[taskID]
	session := m.sessions[sessionID]
	if task == nil || session == nil {
		return "", false, nil
	}
	oldState := task.State
	if task.ArchivedAt != nil || session.TaskID != taskID ||
		session.State != expectedSessionState || !session.IsPrimary {
		return oldState, false, nil
	}
	task.State = state
	return oldState, true, nil
}

func (m *mockRepository) UpdateTaskSessionState(ctx context.Context, sessionID string, state models.TaskSessionState, errorMessage string) error {
	m.mu.Lock()
	fn := m.updateTaskSessionStateFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, sessionID, state, errorMessage)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[sessionID]; ok {
		session.State = state
		session.ErrorMessage = errorMessage
	}
	return nil
}

func (m *mockRepository) UpdateTaskSessionBaseCommit(ctx context.Context, sessionID string, baseCommitSHA string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if session, ok := m.sessions[sessionID]; ok {
		session.BaseCommitSHA = baseCommitSHA
	}
	return nil
}

func (m *mockRepository) GetExecutor(ctx context.Context, id string) (*models.Executor, error) {
	if m.getExecutorFunc != nil {
		return m.getExecutorFunc(ctx, id)
	}
	if exec, ok := m.executors[id]; ok {
		return exec, nil
	}
	return nil, nil
}

func (m *mockRepository) UpsertExecutorRunning(ctx context.Context, running *models.ExecutorRunning) error {
	return nil
}

func (m *mockRepository) UpdateTaskState(ctx context.Context, taskID string, state v1.TaskState) error {
	return nil
}

// UpdateTaskStateIfCurrentIn mirrors the real repository's archive-aware CAS
// semantics (task.go's UpdateTaskStateIfCurrentIn): the write only lands when
// the task's current state is in allowed AND the task is not archived.
func (m *mockRepository) UpdateTaskStateIfCurrentIn(
	ctx context.Context, taskID string, state v1.TaskState, allowed []v1.TaskState,
) (v1.TaskState, bool, error) {
	if m.preCASHook != nil {
		m.preCASHook(taskID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateTaskStateIfCurrentInCalls = append(m.updateTaskStateIfCurrentInCalls, updateTaskStateIfCurrentInCall{
		TaskID: taskID, State: state, Allowed: allowed,
	})
	task, ok := m.tasks[taskID]
	if !ok {
		return "", false, fmt.Errorf("task not found: %s", taskID)
	}
	currentState := task.State
	if task.ArchivedAt != nil {
		return currentState, false, nil
	}
	for _, candidate := range allowed {
		if currentState == candidate {
			task.State = state
			return currentState, true, nil
		}
	}
	return currentState, false, nil
}

// UpdateTaskStateIfNotArchived mirrors the real repository's archive-aware
// CAS semantics (task.go's UpdateTaskStateIfNotArchived): unlike
// UpdateTaskStateIfCurrentIn, there is no "allowed" prior-state set — the
// write lands whenever the task is not archived. Reuses preCASHook so tests
// can model the same TOCTOU window (archive commits between an earlier
// non-transactional guard read and this call) for IN_PROGRESS/FAILED writers.
func (m *mockRepository) UpdateTaskStateIfNotArchived(
	ctx context.Context, taskID string, state v1.TaskState,
) (v1.TaskState, bool, error) {
	if m.preCASHook != nil {
		m.preCASHook(taskID)
	}
	defer m.notifyUpdateTaskStateIfNotArchived()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.updateTaskStateIfNotArchivedCalls = append(m.updateTaskStateIfNotArchivedCalls, updateTaskStateIfNotArchivedCall{
		TaskID: taskID, State: state,
	})
	task, ok := m.tasks[taskID]
	if !ok {
		return "", false, fmt.Errorf("task not found: %s", taskID)
	}
	currentState := task.State
	if task.ArchivedAt != nil {
		return currentState, false, nil
	}
	task.State = state
	return currentState, true, nil
}

// notifyUpdateTaskStateIfNotArchived signals updateTaskStateIfNotArchivedCh
// (if the test wired one) that a call just landed. Non-blocking so it never
// stalls the caller when nothing is listening.
func (m *mockRepository) notifyUpdateTaskStateIfNotArchived() {
	if m.updateTaskStateIfNotArchivedCh == nil {
		return
	}
	select {
	case m.updateTaskStateIfNotArchivedCh <- struct{}{}:
	default:
	}
}
func (m *mockRepository) ArchiveTask(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListTasksForAutoArchive(ctx context.Context) ([]*models.Task, error) {
	return nil, nil
}
func (m *mockRepository) ListArchivedTasksWithActiveSessions(ctx context.Context) ([]string, error) {
	return nil, nil
}
func (m *mockRepository) ListUnarchivedTasksWithActiveSessions(ctx context.Context) ([]*models.Task, error) {
	return nil, nil
}

func (m *mockRepository) GetWorkspace(ctx context.Context, id string) (*models.Workspace, error) {
	return nil, nil
}

// Stub implementations for additional repository methods

// Workspace operations
func (m *mockRepository) CreateWorkspace(ctx context.Context, workspace *models.Workspace) error {
	return nil
}
func (m *mockRepository) UpdateWorkspaceFields(_ context.Context, _ string, _ models.WorkspaceFieldUpdate, _ *time.Time) (*models.Workspace, error) {
	return nil, nil
}
func (m *mockRepository) UpdateWorkspace(ctx context.Context, workspace *models.Workspace) error {
	return nil
}
func (m *mockRepository) DeleteWorkspace(ctx context.Context, id string) error { return nil }
func (m *mockRepository) DeleteWorkspaceCascadeWithName(ctx context.Context, id, name string) ([]*models.Task, []*models.Workflow, error) {
	return nil, nil, m.DeleteWorkspace(ctx, id)
}
func (m *mockRepository) ListWorkspaces(ctx context.Context) ([]*models.Workspace, error) {
	return nil, nil
}

// Task operations
func (m *mockRepository) CreateTask(ctx context.Context, task *models.Task) error { return nil }
func (m *mockRepository) GetTask(ctx context.Context, id string) (*models.Task, error) {
	if m.getTaskFunc != nil {
		return m.getTaskFunc(ctx, id)
	}
	if task, ok := m.tasks[id]; ok {
		return task, nil
	}
	return nil, nil
}
func (m *mockRepository) GetTasksByIDs(ctx context.Context, ids []string) ([]*models.Task, error) {
	var out []*models.Task
	for _, id := range ids {
		if task, ok := m.tasks[id]; ok {
			out = append(out, task)
		}
	}
	return out, nil
}
func (m *mockRepository) UpdateTask(ctx context.Context, task *models.Task) error { return nil }

func (m *mockRepository) UpdateTaskFieldsWithParentAdmission(context.Context, string, models.TaskFieldUpdate, repository.TaskParentValidator) (*models.TaskFieldUpdateResult, error) {
	return nil, fmt.Errorf("field updates are not supported by this test repository")
}
func (m *mockRepository) UpdateTaskWithExplicitPosition(ctx context.Context, task *models.Task) error {
	return nil
}
func (m *mockRepository) UpdateTaskPreservingDeferredLaunch(ctx context.Context, task *models.Task) error {
	return nil
}
func (m *mockRepository) DeleteTask(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListTasks(ctx context.Context, workflowID string) ([]*models.Task, error) {
	return nil, nil
}
func (m *mockRepository) ListTasksByWorkspace(ctx context.Context, workspaceID, workflowID, repositoryID, query string, page, pageSize int, sort string, includeArchived, includeEphemeral, onlyEphemeral, excludeConfig bool) ([]*models.Task, int, error) {
	return nil, 0, nil
}
func (m *mockRepository) ListTasksByWorkflowStep(ctx context.Context, workflowStepID string) ([]*models.Task, error) {
	return nil, nil
}
func (m *mockRepository) AddTaskToWorkflow(ctx context.Context, taskID, workflowID, workflowStepID string, position int) error {
	return nil
}
func (m *mockRepository) RemoveTaskFromWorkflow(ctx context.Context, taskID, workflowID string) error {
	return nil
}

// TaskRepository operations
func (m *mockRepository) ReplaceTaskRepositories(context.Context, string, func(models.TaskRepositoryReplacementSnapshot) ([]*models.TaskRepository, error)) ([]*models.TaskRepository, error) {
	return nil, fmt.Errorf("complete repository replacement is unsupported by this executor fixture")
}

func (m *mockRepository) CreateTaskRepository(ctx context.Context, taskRepo *models.TaskRepository) error {
	return nil
}
func (m *mockRepository) GetTaskRepository(ctx context.Context, id string) (*models.TaskRepository, error) {
	return nil, nil
}
func (m *mockRepository) ListTaskRepositories(ctx context.Context, taskID string) ([]*models.TaskRepository, error) {
	if m.listTaskRepositoriesFunc != nil {
		return m.listTaskRepositoriesFunc(ctx, taskID)
	}
	var out []*models.TaskRepository
	for _, tr := range m.taskRepositories {
		if tr.TaskID == taskID {
			out = append(out, tr)
		}
	}
	// Order by Position, then CreatedAt, then ID, mirroring the production
	// ORDER BY position ASC, created_at ASC, id ASC: map iteration order is
	// random, so ties left unbroken would make tests flaky rather than
	// deterministic.
	sort.Slice(out, func(i, j int) bool {
		if out[i].Position != out[j].Position {
			return out[i].Position < out[j].Position
		}
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}
func (m *mockRepository) ListTaskWorkspaceFolders(context.Context, string) ([]*models.TaskWorkspaceFolder, error) {
	return nil, nil
}
func (m *mockRepository) ListTaskRepositoriesByTaskIDs(_ context.Context, _ []string) (map[string][]*models.TaskRepository, error) {
	return make(map[string][]*models.TaskRepository), nil
}
func (m *mockRepository) UpdateTaskRepository(ctx context.Context, taskRepo *models.TaskRepository) error {
	return nil
}
func (m *mockRepository) DeleteTaskRepository(ctx context.Context, id string) error { return nil }
func (m *mockRepository) DeleteTaskRepositoriesByTask(ctx context.Context, taskID string) error {
	return nil
}

// Workflow operations
func (m *mockRepository) CreateWorkflow(ctx context.Context, workflow *models.Workflow) error {
	return nil
}
func (m *mockRepository) GetWorkflow(ctx context.Context, id string) (*models.Workflow, error) {
	return nil, nil
}
func (m *mockRepository) UpdateWorkflow(ctx context.Context, workflow *models.Workflow) error {
	return nil
}
func (m *mockRepository) DeleteWorkflow(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListWorkflows(ctx context.Context, workspaceID string, includeHidden bool) ([]*models.Workflow, error) {
	return nil, nil
}
func (m *mockRepository) ReorderWorkflows(ctx context.Context, workspaceID string, workflowIDs []string) error {
	return nil
}

// Message operations
func (m *mockRepository) CreateMessage(ctx context.Context, message *models.Message) error {
	return nil
}
func (m *mockRepository) GetMessage(ctx context.Context, id string) (*models.Message, error) {
	return nil, nil
}

// GetMessageWithPromptIndex returns the message for id with its derived prompt index, mirroring the repository contract.
func (m *mockRepository) GetMessageWithPromptIndex(ctx context.Context, id string) (*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) GetMessageByToolCallID(ctx context.Context, sessionID, toolCallID string) (*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) GetMessageByPendingID(ctx context.Context, sessionID, pendingID string) (*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) FindMessageByPendingID(ctx context.Context, pendingID string) (*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) FindMessagesByPendingID(ctx context.Context, pendingID string) ([]*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) FindMessageByPendingIDAndQuestion(ctx context.Context, sessionID, pendingID, questionID string) (*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) UpdateMessage(ctx context.Context, message *models.Message) error {
	return nil
}
func (m *mockRepository) ListMessages(ctx context.Context, sessionID string) ([]*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) ListMessagesPaginated(ctx context.Context, sessionID string, opts models.ListMessagesOptions) ([]*models.Message, bool, error) {
	return nil, false, nil
}
func (m *mockRepository) ListMessagesForPlugin(ctx context.Context, filter models.PluginMessageFilter) ([]*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) SearchMessages(ctx context.Context, sessionID string, opts models.SearchMessagesOptions) ([]*models.Message, error) {
	return nil, nil
}
func (m *mockRepository) DeleteMessage(ctx context.Context, id string) error { return nil }

// Turn operations
func (m *mockRepository) CreateTurn(ctx context.Context, turn *models.Turn) error { return nil }
func (m *mockRepository) GetTurn(ctx context.Context, id string) (*models.Turn, error) {
	return nil, nil
}
func (m *mockRepository) GetActiveTurnBySessionID(ctx context.Context, sessionID string) (*models.Turn, error) {
	return nil, nil
}
func (m *mockRepository) UpdateTurn(ctx context.Context, turn *models.Turn) error { return nil }
func (m *mockRepository) PatchTurnMetadata(
	context.Context,
	string,
	string,
	map[string]interface{},
) (bool, time.Time, error) {
	return false, time.Time{}, nil
}
func (m *mockRepository) CompleteTurn(ctx context.Context, id string) error { return nil }
func (m *mockRepository) CompletePendingToolCallsForTurn(ctx context.Context, turnID string) (int64, error) {
	return 0, nil
}
func (m *mockRepository) ListTurnsBySession(ctx context.Context, sessionID string) ([]*models.Turn, error) {
	return nil, nil
}

// Task Session operations
func (m *mockRepository) GetTaskSessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) GetActiveTaskSessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) GetTaskSessionByTaskAndAgent(ctx context.Context, taskID, agentInstanceID string) (*models.TaskSession, error) {
	m.mu.Lock()
	fn := m.getTaskSessionByTaskAndAgentFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, taskID, agentInstanceID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		if s.TaskID == taskID && s.AgentProfileID == agentInstanceID {
			return s, nil
		}
	}
	return nil, nil
}
func (m *mockRepository) ListTaskSessions(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	m.mu.Lock()
	fn := m.listTaskSessionsFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, taskID)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sessions := make([]*models.TaskSession, 0)
	for _, session := range m.sessions {
		if session.TaskID == taskID {
			sessions = append(sessions, session)
		}
	}
	return sessions, nil
}
func (m *mockRepository) ListActiveTaskSessions(ctx context.Context) ([]*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) ListActiveTaskSessionsByTaskID(ctx context.Context, taskID string) ([]*models.TaskSession, error) {
	m.mu.Lock()
	fn := m.listActiveTaskSessionsByTaskIDFunc
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, taskID)
	}
	return nil, nil
}
func (m *mockRepository) HasActiveTaskSessionsByAgentProfile(ctx context.Context, agentProfileID string) (bool, error) {
	return false, nil
}
func (m *mockRepository) GetActiveTaskInfoByAgentProfile(ctx context.Context, agentProfileID string) ([]agentdto.ActiveTaskInfo, error) {
	return nil, nil
}
func (m *mockRepository) HasActiveTaskSessionsByExecutor(ctx context.Context, executorID string) (bool, error) {
	return false, nil
}
func (m *mockRepository) HasActiveTaskSessionsByEnvironment(ctx context.Context, environmentID string) (bool, error) {
	return false, nil
}
func (m *mockRepository) HasActiveTaskSessionsByRepository(ctx context.Context, repositoryID string) (bool, error) {
	return false, nil
}
func (m *mockRepository) CountActiveTaskSessionsByRepository(ctx context.Context, repositoryID string) (int, error) {
	return 0, nil
}
func (m *mockRepository) DeleteEphemeralTasksByAgentProfile(ctx context.Context, agentProfileID string) (int64, error) {
	return 0, nil
}
func (m *mockRepository) DeleteTaskSession(ctx context.Context, session *models.TaskSession) error {
	return nil
}

// Workflow-related session operations
func (m *mockRepository) GetPrimarySessionByTaskID(ctx context.Context, taskID string) (*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) GetPrimarySessionIDsByTaskIDs(ctx context.Context, taskIDs []string) (map[string]string, error) {
	return nil, nil
}
func (m *mockRepository) GetSessionCountsByTaskIDs(ctx context.Context, taskIDs []string) (map[string]int, error) {
	return nil, nil
}
func (m *mockRepository) GetPrimarySessionInfoByTaskIDs(ctx context.Context, taskIDs []string) (map[string]*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) BatchGetSessionsByTaskIDs(ctx context.Context, taskIDs []string) (map[string][]*models.TaskSession, error) {
	return nil, nil
}
func (m *mockRepository) UpdateSessionWorkflowStep(ctx context.Context, sessionID string, stepID string) error {
	return nil
}
func (m *mockRepository) UpdateSessionReviewStatus(ctx context.Context, sessionID string, status string) error {
	return nil
}
func (m *mockRepository) UpdateSessionMetadata(ctx context.Context, sessionID string, metadata map[string]interface{}) error {
	return nil
}
func (m *mockRepository) SetSessionMetadataKey(ctx context.Context, sessionID, key string, value interface{}) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.setSessionMetadataKeyCalls = append(m.setSessionMetadataKeyCalls, setSessionMetadataKeyCall{
		SessionID: sessionID,
		Key:       key,
		Value:     value,
	})
	session := m.sessions[sessionID]
	if session == nil {
		return nil
	}
	if session.Metadata == nil {
		session.Metadata = make(map[string]interface{})
	}
	session.Metadata[key] = value
	return nil
}
func (m *mockRepository) GetLastAgentMessage(_ context.Context, _ string) (string, error) {
	return "", nil
}

// Task Session Worktree operations
func (m *mockRepository) ListTaskSessionWorktrees(ctx context.Context, sessionID string) ([]*models.TaskEnvironmentRepo, error) {
	if m.taskEnvironmentRepos == nil {
		return nil, nil
	}
	// Resolve session → environment, then return that environment's repos.
	for _, session := range m.sessions {
		if session == nil || session.ID != sessionID {
			continue
		}
		return m.taskEnvironmentRepos[session.TaskEnvironmentID], nil
	}
	return nil, nil
}
func (m *mockRepository) ListWorktreesBySessionIDs(_ context.Context, _ []string) (map[string][]*models.TaskEnvironmentRepo, error) {
	return make(map[string][]*models.TaskEnvironmentRepo), nil
}

// Git Snapshot operations
func (m *mockRepository) CreateGitSnapshot(ctx context.Context, snapshot *models.GitSnapshot) error {
	return nil
}
func (m *mockRepository) DeleteLiveMonitorSnapshots(ctx context.Context, sessionID string) error {
	return nil
}
func (m *mockRepository) GetLatestGitSnapshot(ctx context.Context, sessionID string) (*models.GitSnapshot, error) {
	return nil, nil
}
func (m *mockRepository) GetFirstGitSnapshot(ctx context.Context, sessionID string) (*models.GitSnapshot, error) {
	return nil, nil
}
func (m *mockRepository) GetGitSnapshotsBySession(ctx context.Context, sessionID string, limit int) ([]*models.GitSnapshot, error) {
	return nil, nil
}

// Session Commit operations
func (m *mockRepository) CreateSessionCommit(ctx context.Context, commit *models.SessionCommit) (bool, error) {
	return true, nil
}
func (m *mockRepository) GetSessionCommits(ctx context.Context, sessionID string) ([]*models.SessionCommit, error) {
	return nil, nil
}
func (m *mockRepository) GetLatestSessionCommit(ctx context.Context, sessionID string) (*models.SessionCommit, error) {
	return nil, nil
}
func (m *mockRepository) DeleteSessionCommit(ctx context.Context, id string) error { return nil }

// Repository operations
func (m *mockRepository) CreateRepository(ctx context.Context, repository *models.Repository) error {
	return nil
}
func (m *mockRepository) UpdateRepository(ctx context.Context, repository *models.Repository) error {
	return nil
}
func (m *mockRepository) DeleteRepository(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListRepositories(ctx context.Context, workspaceID string) ([]*models.Repository, error) {
	return nil, nil
}

// Repository script operations
func (m *mockRepository) CreateRepositoryScript(ctx context.Context, script *models.RepositoryScript) error {
	return nil
}
func (m *mockRepository) GetRepositoryScript(ctx context.Context, id string) (*models.RepositoryScript, error) {
	return nil, nil
}
func (m *mockRepository) UpdateRepositoryScript(ctx context.Context, script *models.RepositoryScript) error {
	return nil
}
func (m *mockRepository) DeleteRepositoryScript(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListRepositoryScripts(ctx context.Context, repositoryID string) ([]*models.RepositoryScript, error) {
	return nil, nil
}
func (m *mockRepository) ListScriptsByRepositoryIDs(_ context.Context, _ []string) (map[string][]*models.RepositoryScript, error) {
	return make(map[string][]*models.RepositoryScript), nil
}
func (m *mockRepository) GetRepositoryByProviderIdentity(_ context.Context, _ models.ProviderRepositoryIdentity) (*models.Repository, error) {
	return nil, nil
}
func (m *mockRepository) GetRepositoryByLocalPath(_ context.Context, _, _ string) (*models.Repository, error) {
	return nil, nil
}

// Executor operations
func (m *mockRepository) CreateExecutor(ctx context.Context, executor *models.Executor) error {
	return nil
}
func (m *mockRepository) UpdateExecutor(ctx context.Context, executor *models.Executor) error {
	return nil
}
func (m *mockRepository) DeleteExecutor(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListExecutors(ctx context.Context) ([]*models.Executor, error) {
	return nil, nil
}

// Executor running operations
func (m *mockRepository) ListExecutorsRunning(ctx context.Context) ([]*models.ExecutorRunning, error) {
	return nil, nil
}
func (m *mockRepository) GetExecutorRunningBySessionID(ctx context.Context, sessionID string) (*models.ExecutorRunning, error) {
	if m.getExecutorRunningFunc != nil {
		return m.getExecutorRunningFunc(ctx, sessionID)
	}
	if running, ok := m.executorsRunning[sessionID]; ok {
		return running, nil
	}
	return nil, nil
}
func (m *mockRepository) ListExecutorsRunningByTaskID(ctx context.Context, taskID string) ([]*models.ExecutorRunning, error) {
	if m.listExecutorsRunningByTaskIDFunc != nil {
		return m.listExecutorsRunningByTaskIDFunc(ctx, taskID)
	}
	var result []*models.ExecutorRunning
	for _, running := range m.executorsRunning {
		if running != nil && running.TaskID == taskID {
			result = append(result, running)
		}
	}
	return result, nil
}
func (m *mockRepository) DeleteExecutorRunningBySessionID(ctx context.Context, sessionID string) error {
	if m.deleteExecutorRunningFunc != nil {
		return m.deleteExecutorRunningFunc(ctx, sessionID)
	}
	delete(m.executorsRunning, sessionID)
	return nil
}
func (m *mockRepository) HasExecutorRunningRow(ctx context.Context, sessionID string) (bool, error) {
	if m.hasExecutorRunningFunc != nil {
		return m.hasExecutorRunningFunc(ctx, sessionID)
	}
	if m.executorsRunning != nil {
		_, ok := m.executorsRunning[sessionID]
		return ok, nil
	}
	return false, nil
}

// UpdateExecutorRunningStatus mirrors the production sqlite repo: returns
// ErrExecutorRunningNotFound when no row exists for the session. Tests that
// exercise the "no row" warning-log path can rely on this, and tests that want
// the status flip to land must seed m.executorsRunning[sessionID] first.
func (m *mockRepository) UpdateExecutorRunningStatus(ctx context.Context, sessionID, status string) error {
	if m.executorsRunning == nil {
		return models.ErrExecutorRunningNotFound
	}
	row, ok := m.executorsRunning[sessionID]
	if !ok {
		return models.ErrExecutorRunningNotFound
	}
	row.Status = status
	return nil
}

// Environment operations
func (m *mockRepository) CreateEnvironment(ctx context.Context, environment *models.Environment) error {
	return nil
}
func (m *mockRepository) GetEnvironment(ctx context.Context, id string) (*models.Environment, error) {
	return nil, nil
}
func (m *mockRepository) UpdateEnvironment(ctx context.Context, environment *models.Environment) error {
	return nil
}
func (m *mockRepository) DeleteEnvironment(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListEnvironments(ctx context.Context) ([]*models.Environment, error) {
	return nil, nil
}

// Task environment operations
func (m *mockRepository) GetTaskEnvironment(ctx context.Context, id string) (*models.TaskEnvironment, error) {
	if m.getTaskEnvironmentFunc != nil {
		return m.getTaskEnvironmentFunc(ctx, id)
	}
	if env, ok := m.taskEnvironments[id]; ok {
		return env, nil
	}
	return nil, nil
}
func (m *mockRepository) GetTaskEnvironmentByTaskID(ctx context.Context, taskID string) (*models.TaskEnvironment, error) {
	if m.getTaskEnvironmentByTaskIDFunc != nil {
		return m.getTaskEnvironmentByTaskIDFunc(ctx, taskID)
	}
	for _, env := range m.taskEnvironments {
		if env.TaskID == taskID {
			return env, nil
		}
	}
	return nil, nil
}
func (m *mockRepository) CreateTaskEnvironment(_ context.Context, env *models.TaskEnvironment) error {
	if env.ID == "" {
		env.ID = "env-" + env.TaskID
	}
	m.createTaskEnvironmentCalls = append(m.createTaskEnvironmentCalls, env)
	m.taskEnvironments[env.ID] = env
	for _, r := range env.Repos {
		r.TaskEnvironmentID = env.ID
		if r.ID == "" {
			r.ID = env.ID + "-repo-" + r.RepositoryID
		}
	}
	if len(env.Repos) > 0 {
		m.taskEnvironmentRepos[env.ID] = append(m.taskEnvironmentRepos[env.ID], env.Repos...)
	}
	return nil
}
func (m *mockRepository) UpdateTaskEnvironment(_ context.Context, env *models.TaskEnvironment) error {
	if env.ID == "" {
		return nil
	}
	m.writeCallLog = append(m.writeCallLog, "update_env")
	m.updateTaskEnvironmentCalls = append(m.updateTaskEnvironmentCalls, env)
	m.taskEnvironments[env.ID] = env
	return nil
}
func (m *mockRepository) FailTaskEnvironmentMaterialization(_ context.Context, sessionID string) (bool, error) {
	m.failMaterializationCalls = append(m.failMaterializationCalls, sessionID)
	for _, env := range m.taskEnvironments {
		if env.Status == models.TaskEnvironmentStatusCreating && env.MaterializationSessionID == sessionID {
			env.Status = models.TaskEnvironmentStatusFailed
			env.MaterializationSessionID = ""
			return true, nil
		}
	}
	return false, nil
}
func (m *mockRepository) ReelectFailedTaskEnvironmentMaterialization(ctx context.Context, environmentID, sessionID string) (bool, error) {
	m.reelectFailedCalls = append(m.reelectFailedCalls, environmentID)
	if m.reelectFailedFunc != nil {
		return m.reelectFailedFunc(ctx, environmentID, sessionID)
	}
	env := m.taskEnvironments[environmentID]
	if env == nil || env.Status != models.TaskEnvironmentStatusFailed || env.MaterializationSessionID != "" ||
		env.WorkspacePath != "" || env.ContainerID != "" || env.SandboxID != "" ||
		len(env.Repos) > 0 || len(m.taskEnvironmentRepos[environmentID]) > 0 {
		return false, nil
	}
	env.Status = models.TaskEnvironmentStatusCreating
	env.MaterializationSessionID = sessionID
	return true, nil
}
func (m *mockRepository) SetTaskEnvironmentTaskDirNameIfEmpty(_ context.Context, environmentID, taskDirName string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	env := m.taskEnvironments[environmentID]
	if env == nil {
		return false, fmt.Errorf("task environment not found: %s", environmentID)
	}
	if env.TaskDirName != "" {
		return false, nil
	}
	env.TaskDirName = taskDirName
	m.writeCallLog = append(m.writeCallLog, "stamp_task_dir")
	return true, nil
}
func (m *mockRepository) FinalizeTaskEnvironmentMaterialization(_ context.Context, env *models.TaskEnvironment, repos []*models.TaskEnvironmentRepo, _ string) error {
	if m.finalizeTaskEnvironmentErr != nil {
		return m.finalizeTaskEnvironmentErr
	}
	m.finalizeTaskEnvironmentCalls = append(m.finalizeTaskEnvironmentCalls, env)
	m.taskEnvironments[env.ID] = env
	m.taskEnvironmentRepos[env.ID] = repos
	return nil
}
func (m *mockRepository) CreateTaskEnvironmentRepo(_ context.Context, repo *models.TaskEnvironmentRepo) error {
	if m.createTaskEnvironmentRepoErr != nil {
		return m.createTaskEnvironmentRepoErr
	}
	if repo.ID == "" {
		repo.ID = repo.TaskEnvironmentID + "-repo-" + repo.RepositoryID
		if repo.BranchSlug != "" {
			repo.ID += "-branch-" + repo.BranchSlug
		}
	}
	m.writeCallLog = append(m.writeCallLog, "create_repo")
	m.taskEnvironmentRepos[repo.TaskEnvironmentID] = append(m.taskEnvironmentRepos[repo.TaskEnvironmentID], repo)
	return nil
}
func (m *mockRepository) ListTaskEnvironmentRepos(_ context.Context, envID string) ([]*models.TaskEnvironmentRepo, error) {
	return m.taskEnvironmentRepos[envID], nil
}

func (m *mockRepository) CompareAndSetSSHCloneBranchIdentity(
	_ context.Context,
	environmentID, environmentRepoID, repositoryID, workspaceRelativePath, expectedBranchSlug, branchSlug string,
) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, row := range m.taskEnvironmentRepos[environmentID] {
		if row == nil || row.ID != environmentRepoID || row.RepositoryID != repositoryID ||
			row.WorkspaceRelativePath != workspaceRelativePath || row.BranchSlug != expectedBranchSlug ||
			row.Status != taskEnvironmentRepoStatusActive || row.DeletedAt != nil ||
			row.WorktreeOrigin != models.WorktreeOriginKandev || row.WorktreeID != "" || row.WorktreePath != "" {
			continue
		}
		row.BranchSlug = branchSlug
		return true, nil
	}
	return false, nil
}
func (m *mockRepository) UpdateTaskEnvironmentRepo(_ context.Context, repo *models.TaskEnvironmentRepo) error {
	rows := m.taskEnvironmentRepos[repo.TaskEnvironmentID]
	for i, row := range rows {
		if row.ID == repo.ID {
			rows[i] = repo
			m.taskEnvironmentRepos[repo.TaskEnvironmentID] = rows
			return nil
		}
	}
	m.taskEnvironmentRepos[repo.TaskEnvironmentID] = append(rows, repo)
	return nil
}
func (m *mockRepository) RepairWorkspaceInventory(ctx context.Context, repair *models.WorkspaceInventoryRepair) (*models.WorkspaceInventoryRecoveryReceipt, error) {
	if m.repairWorkspaceInventoryFunc != nil {
		return m.repairWorkspaceInventoryFunc(ctx, repair)
	}
	if m.workspaceInventoryReceipts == nil {
		return nil, models.ErrWorkspaceInventoryRecoveryInvalid
	}
	key := repair.TaskID + "\x00" + repair.IdempotencyKey
	if existing, ok := m.workspaceInventoryReceipts[key]; ok {
		if existing.RequestHash != repair.RequestHash {
			return nil, models.ErrWorkspaceInventoryRecoveryIdempotencyConflict
		}
		deduplicated := *existing
		deduplicated.ResultCode = models.WorkspaceInventoryRecoveryDeduplicated
		return &deduplicated, nil
	}
	receipt := &models.WorkspaceInventoryRecoveryReceipt{
		ID: uuid.NewString(), TaskID: repair.TaskID, WorkspaceID: repair.WorkspaceID,
		SessionID: repair.SessionID, TaskEnvironmentID: repair.TaskEnvironmentID,
		TaskRepositoryID: repair.TaskRepositoryID, EnvironmentRepoID: repair.EnvironmentRepoID,
		RepositoryID: repair.RepositoryID, IdempotencyKey: repair.IdempotencyKey,
		RequestHash: repair.RequestHash, ResultCode: models.WorkspaceInventoryRecoveryRepaired,
		ExpectedEnvironmentUpdatedAt:  repair.ExpectedEnvironmentUpdatedAt,
		ExpectedTaskRepositoryUpdate:  repair.ExpectedTaskRepositoryUpdate,
		ExpectedEnvironmentRepoUpdate: repair.ExpectedEnvironmentRepoUpdate,
		Preservation:                  repair.Preservation, CreatedAt: time.Now().UTC(),
	}
	// Store an independent copy: like the real repository, the returned
	// in-memory receipt is decoupled from committed storage once the
	// transaction returns, so a caller mutating fields on its own copy (e.g.
	// surfacing post-repair attestation results) never silently taints what
	// a concurrent or later read observes as durably persisted.
	stored := *receipt
	m.workspaceInventoryReceipts[key] = &stored
	rows := m.taskEnvironmentRepos[repair.TaskEnvironmentID]
	repaired := &models.TaskEnvironmentRepo{
		ID: repair.EnvironmentRepoID, TaskEnvironmentID: repair.TaskEnvironmentID,
		RepositoryID: repair.RepositoryID, BranchSlug: repair.BranchSlug,
		WorktreeID: repair.WorktreeID, WorktreePath: repair.WorktreePath,
		WorktreeBranch: repair.WorktreeBranch, Position: repair.Position,
	}
	updated := false
	for i, row := range rows {
		if row != nil && row.ID == repair.EnvironmentRepoID {
			rows[i] = repaired
			updated = true
			break
		}
	}
	if !updated {
		rows = append(rows, repaired)
	}
	m.taskEnvironmentRepos[repair.TaskEnvironmentID] = rows
	return receipt, nil
}
func (m *mockRepository) GetWorkspaceInventoryRepairReceipt(ctx context.Context, taskID, idempotencyKey string) (*models.WorkspaceInventoryRecoveryReceipt, error) {
	if m.getWorkspaceInventoryRepairReceiptFunc != nil {
		return m.getWorkspaceInventoryRepairReceiptFunc(ctx, taskID, idempotencyKey)
	}
	if m.workspaceInventoryReceipts == nil {
		return nil, nil
	}
	existing, ok := m.workspaceInventoryReceipts[taskID+"\x00"+idempotencyKey]
	if !ok {
		return nil, nil
	}
	found := *existing
	found.ResultCode = models.WorkspaceInventoryRecoveryDeduplicated
	return &found, nil
}

// GetWorkspaceInventoryRepairReceiptForRow returns the latest receipt
// recorded against a specific environment-repo row, regardless of which
// session or idempotency key produced it — mirrors the sqlite repository's
// row-scoped lookup used to gate an already-valid canonical row on durable
// attestation independent of the current caller's own idempotency key.
func (m *mockRepository) GetWorkspaceInventoryRepairReceiptForRow(ctx context.Context, taskID, environmentRepoID string) (*models.WorkspaceInventoryRecoveryReceipt, error) {
	if m.getWorkspaceInventoryRepairReceiptForRowFunc != nil {
		return m.getWorkspaceInventoryRepairReceiptForRowFunc(ctx, taskID, environmentRepoID)
	}
	if m.workspaceInventoryReceipts == nil {
		return nil, nil
	}
	var found *models.WorkspaceInventoryRecoveryReceipt
	for _, existing := range m.workspaceInventoryReceipts {
		if existing == nil || existing.TaskID != taskID || existing.EnvironmentRepoID != environmentRepoID {
			continue
		}
		if found == nil || existing.CreatedAt.After(found.CreatedAt) {
			found = existing
		}
	}
	if found == nil {
		return nil, nil
	}
	copied := *found
	return &copied, nil
}

func (m *mockRepository) RecordWorkspaceInventoryPostRepairAttestation(
	ctx context.Context,
	taskID, idempotencyKey string,
	evidence *models.WorkspaceInventoryPreservation,
	matched bool,
	verifiedAt time.Time,
) error {
	if m.recordWorkspaceInventoryPostRepairAttestationFunc != nil {
		return m.recordWorkspaceInventoryPostRepairAttestationFunc(ctx, taskID, idempotencyKey, evidence, matched, verifiedAt)
	}
	if m.workspaceInventoryReceipts == nil {
		return models.ErrWorkspaceInventoryRecoveryInvalid
	}
	existing, ok := m.workspaceInventoryReceipts[taskID+"\x00"+idempotencyKey]
	if !ok {
		return models.ErrWorkspaceInventoryRecoveryInvalid
	}
	updated := *existing
	updated.PostRepairEvidence = evidence
	updated.PostRepairMatched = matched
	verified := verifiedAt
	updated.PostRepairVerifiedAt = &verified
	m.workspaceInventoryReceipts[taskID+"\x00"+idempotencyKey] = &updated
	return nil
}

// Task Plan operations
func (m *mockRepository) CreateTaskPlan(_ context.Context, plan *models.TaskPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plans[plan.TaskID] = plan
	return nil
}
func (m *mockRepository) GetTaskPlan(ctx context.Context, taskID string) (*models.TaskPlan, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.plans[taskID], nil
}
func (m *mockRepository) UpdateTaskPlan(_ context.Context, plan *models.TaskPlan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.plans[plan.TaskID] = plan
	return nil
}
func (m *mockRepository) DeleteTaskPlan(_ context.Context, taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.plans, taskID)
	return nil
}

// Session File Review operations
func (m *mockRepository) UpsertSessionFileReview(ctx context.Context, review *models.SessionFileReview) error {
	return nil
}
func (m *mockRepository) GetSessionFileReviews(ctx context.Context, sessionID string) ([]*models.SessionFileReview, error) {
	return nil, nil
}
func (m *mockRepository) DeleteSessionFileReviews(ctx context.Context, sessionID string) error {
	return nil
}
func (m *mockRepository) CountTasksByWorkflow(ctx context.Context, workflowID string) (int, error) {
	return 0, nil
}
func (m *mockRepository) CountTasksByWorkflowStep(ctx context.Context, stepID string) (int, error) {
	return 0, nil
}

// Executor profile operations
func (m *mockRepository) CreateExecutorProfile(ctx context.Context, profile *models.ExecutorProfile) error {
	return nil
}
func (m *mockRepository) GetExecutorProfile(ctx context.Context, id string) (*models.ExecutorProfile, error) {
	if p, ok := m.executorProfiles[id]; ok {
		return p, nil
	}
	return nil, nil
}
func (m *mockRepository) UpdateExecutorProfile(ctx context.Context, profile *models.ExecutorProfile) error {
	return nil
}
func (m *mockRepository) UpdateExecutorProfileIfUnmodified(ctx context.Context, profile *models.ExecutorProfile, expectedUpdatedAt time.Time) error {
	return nil
}
func (m *mockRepository) DeleteExecutorProfile(ctx context.Context, id string) error { return nil }
func (m *mockRepository) ListExecutorProfiles(ctx context.Context, executorID string) ([]*models.ExecutorProfile, error) {
	return nil, nil
}
func (m *mockRepository) ListAllExecutorProfiles(ctx context.Context) ([]*models.ExecutorProfile, error) {
	return nil, nil
}

// Close operation
func (m *mockRepository) Close() error { return nil }

// mockShellPrefs implements ShellPreferenceProvider
type mockShellPrefs struct{}

func (m *mockShellPrefs) PreferredShell(ctx context.Context) (string, error) {
	return "/bin/bash", nil
}

// mockCapabilities implements ExecutorTypeCapabilities for testing.
type mockCapabilities struct{}

func (m *mockCapabilities) RequiresCloneURL(executorType string) bool {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker, models.ExecutorTypeSprites:
		return true
	default:
		return false
	}
}

func (m *mockCapabilities) ShouldApplyPreferredShell(executorType string) bool {
	switch models.ExecutorType(executorType) {
	case models.ExecutorTypeLocal, models.ExecutorTypeWorktree, models.ExecutorTypeMockRemote:
		return true
	default:
		return false
	}
}

func (m *mockCapabilities) ValidateExecutorRuntime(executorType string) error {
	return nil
}

func (m *mockCapabilities) ValidateExecutionRuntime(context.Context, string, string, string) error {
	return nil
}

// Helper to create a test executor
func newTestExecutor(t *testing.T, agentManager AgentManagerClient, repo executorStore) *Executor {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json"})
	if err != nil {
		t.Fatalf("failed to create logger: %v", err)
	}
	exec := NewExecutor(agentManager, repo, log, ExecutorConfig{
		ShellPrefs: &mockShellPrefs{},
	})
	exec.SetCapabilities(&mockCapabilities{})
	return exec
}
