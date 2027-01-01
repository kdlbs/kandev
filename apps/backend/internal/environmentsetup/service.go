package environmentsetup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.uber.org/zap"
)

var (
	// ErrNotFound hides missing and inaccessible profiles, revisions, runs and checks.
	ErrNotFound = errors.New("environment setup not found")
	// ErrIneligibleProfile rejects local, worktree and Windows SSH profiles.
	ErrIneligibleProfile = errors.New("executor profile does not support environment setup")
	// ErrForbidden maps to 403 for an authenticated caller missing a scope.
	ErrForbidden = errors.New("environment setup forbidden")
	// ErrInvalidInput maps to 400.
	ErrInvalidInput = errors.New("invalid environment setup input")
	// ErrAgentCredentials makes the API expose which setup agent is unusable.
	ErrAgentCredentials = errors.New("setup agent has no usable credentials")
	// ErrDigestMismatch rejects approval of content that changed after display.
	ErrDigestMismatch = errors.New("environment setup proposal changed")
	// ErrSecretRequired requires a binding for a declared secret name.
	ErrSecretRequired = errors.New("environment setup secret binding required")
	// ErrSecretValueIncluded rejects a proposal that echoed a secret value.
	ErrSecretValueIncluded = errors.New("environment setup proposal contains a secret value")
	// ErrRunInactive rejects delivery to a setup run that is no longer active.
	ErrRunInactive = errors.New("environment setup run is not active")
	// ErrRunActiveManualEdit rejects manual script edits while a setup run owns the profile.
	ErrRunActiveManualEdit = errors.New("stop the active setup before editing scripts manually")
	// ErrServiceShuttingDown rejects new checks after their owner has started draining.
	ErrServiceShuttingDown = errors.New("environment setup service is shutting down")
	// ErrRevisionNotFound / ErrRunNotFound / ErrCheckNotFound are route-level misses.
	ErrRevisionNotFound = taskmodels.ErrEnvironmentSetupRevisionNotFound
	ErrRunNotFound      = taskmodels.ErrEnvironmentSetupRunNotFound
	ErrCheckNotFound    = taskmodels.ErrEnvironmentSetupCheckNotFound
)

// Store is the environment setup slice of the task repository.
type Store interface {
	CreateEnvironmentSetupRevision(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision) error
	CreateEnvironmentSetupProposal(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision, expectedActiveRevisionID string) error
	GetEnvironmentSetupRevision(ctx context.Context, id string) (*taskmodels.EnvironmentSetupRevision, error)
	GetOpenEnvironmentSetupRevision(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupRevision, error)
	GetActiveEnvironmentSetupRevision(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupRevision, error)
	GetEnvironmentSetupRevisionByRun(ctx context.Context, runID string) (*taskmodels.EnvironmentSetupRevision, error)
	ListEnvironmentSetupRevisions(ctx context.Context, profileID string) ([]*taskmodels.EnvironmentSetupRevision, error)
	DiscardOpenEnvironmentSetupRevisions(ctx context.Context, profileID, exceptID string) error
	UpdateEnvironmentSetupRevisionStatus(ctx context.Context, id string, from []taskmodels.EnvironmentSetupRevisionStatus, to taskmodels.EnvironmentSetupRevisionStatus) error
	SetEnvironmentSetupRevisionChecking(ctx context.Context, id, digest, approvedBy string, bindings []taskmodels.EnvironmentSetupSecretBinding) (*taskmodels.EnvironmentSetupRevision, error)
	ActivateEnvironmentSetupRevision(ctx context.Context, profileID, revisionID string, bindings []taskmodels.EnvironmentSetupSecretBinding, expectedCredentialEnv *[]taskmodels.ProfileEnvVar) (*taskmodels.ExecutorProfile, *taskmodels.EnvironmentSetupRevision, error)
	RemoveActiveEnvironmentSetupRevision(ctx context.Context, profileID string) error

	CreateEnvironmentSetupRun(ctx context.Context, run *taskmodels.EnvironmentSetupRun) error
	GetEnvironmentSetupRun(ctx context.Context, id string) (*taskmodels.EnvironmentSetupRun, error)
	GetActiveEnvironmentSetupRun(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupRun, error)
	ListStartingEnvironmentSetupRuns(ctx context.Context) ([]*taskmodels.EnvironmentSetupRun, error)
	ListActiveEnvironmentSetupRuns(ctx context.Context, workspaceID string) ([]*taskmodels.EnvironmentSetupRun, error)
	GetLatestEnvironmentSetupRun(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupRun, error)
	GetStartingOrActiveEnvironmentSetupRunForSession(ctx context.Context, taskID, sessionID string) (*taskmodels.EnvironmentSetupRun, error)
	GetActiveEnvironmentSetupRunByTask(ctx context.Context, taskID string) (*taskmodels.EnvironmentSetupRun, error)
	SetEnvironmentSetupRunSession(ctx context.Context, runID, sessionID string) error
	UpdateEnvironmentSetupRunStatus(ctx context.Context, id string, status taskmodels.EnvironmentSetupRunStatus) error
	SetEnvironmentSetupRunLaunchError(ctx context.Context, id, message string) error
	SetEnvironmentSetupRunCleanupError(ctx context.Context, id, message string) error
	CancelEnvironmentSetupRunsForTask(ctx context.Context, taskID string) error

	CreateEnvironmentSetupCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) error
	GetEnvironmentSetupCheck(ctx context.Context, id string) (*taskmodels.EnvironmentSetupCheck, error)
	GetLatestEnvironmentSetupCheck(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupCheck, error)
	GetEnvironmentSetupCheckByTask(ctx context.Context, taskID string) (*taskmodels.EnvironmentSetupCheck, error)
	GetRunningEnvironmentSetupCheck(ctx context.Context, profileID string) (*taskmodels.EnvironmentSetupCheck, error)
	ListRunningEnvironmentSetupChecks(ctx context.Context) ([]*taskmodels.EnvironmentSetupCheck, error)
	UpdateEnvironmentSetupCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) error
	SetEnvironmentSetupCheckCleanupError(ctx context.Context, id, cleanupError string) error
	TrimEnvironmentSetupChecks(ctx context.Context, profileID string) error

	UpsertEnvironmentSetupAgentResult(ctx context.Context, result *taskmodels.EnvironmentSetupAgentResult) error
	ListEnvironmentSetupAgentResults(ctx context.Context, profileID string) ([]*taskmodels.EnvironmentSetupAgentResult, error)
	DeleteEnvironmentSetupAgentResultsByAgentProfile(ctx context.Context, agentProfileID string) error
}

// TaskGateway is the task-domain API used by the service. Authorization lives
// in the task service so profile and repository reach matches every other
// settings surface.
type TaskGateway interface {
	GetTask(ctx context.Context, id string) (*taskmodels.Task, error)
	GetTaskSession(ctx context.Context, id string) (*taskmodels.TaskSession, error)
	CreateTask(ctx context.Context, req *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error)
	DeleteTaskWithLifecycle(ctx context.Context, id string) error
	ResetTaskEnvironment(ctx context.Context, taskID string, opts taskservice.ResetOptions) error
	GetExecutorProfile(ctx context.Context, id string) (*taskmodels.ExecutorProfile, error)
	GetExecutor(ctx context.Context, id string) (*taskmodels.Executor, error)
	GetRepository(ctx context.Context, id string) (*taskmodels.Repository, error)
	GetWorkspace(ctx context.Context, id string) (*taskmodels.Workspace, error)
	ListWorkspaces(ctx context.Context) ([]*taskmodels.Workspace, error)
	AuthorizeWorkspaceScope(ctx context.Context, workspaceID string, scope authz.Scope) error
	AuthorizeTaskWorkspaceScope(ctx context.Context, taskID, workspaceID string, scope authz.Scope) error
}

// RepositoryRecordReader bypasses authorization to distinguish a deleted
// repository (shown removed) from an inaccessible one (hidden).
type RepositoryRecordReader interface {
	GetRepository(ctx context.Context, id string) (*taskmodels.Repository, error)
}

// SessionLauncher launches prepared sessions through the orchestrator.
type SessionLauncher interface {
	LaunchSession(ctx context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error)
}

// SessionStopper stops a setup session before its sandbox is released.
type SessionStopper interface {
	StopSessionSynchronously(ctx context.Context, sessionID, reason string, force bool) error
}

// SessionCompleter marks a normally finished setup session COMPLETED instead
// of CANCELLED so the task conversation ends cleanly.
type SessionCompleter interface {
	CompleteSessionSynchronously(ctx context.Context, sessionID, reason string, force bool) error
}

// PromptSender queues a message for delivery to an existing setup session.
type PromptSender interface {
	QueueUserPrompt(ctx context.Context, taskID, sessionID, prompt, model string, planMode bool, attachments []v1.MessageAttachment, metadata map[string]interface{}, userMessageRecorded bool) error
}

// AgentProfileReader resolves agent profiles by ID.
type AgentProfileReader interface {
	GetAgentProfile(ctx context.Context, id string) (*models.AgentProfile, error)
	ListAgentProfiles(ctx context.Context, agentID string) ([]*models.AgentProfile, error)
}

// AgentProfileValidator checks whether an agent profile can run on an executor.
type AgentProfileValidator interface {
	ValidateAgentProfileForExecutor(ctx context.Context, profile *models.AgentProfile, executor *taskmodels.Executor, executorProfile *taskmodels.ExecutorProfile) error
}

// WorkflowStepReader lists workflow steps for readiness evaluation.
type WorkflowStepReader interface {
	ListStepsByWorkflow(ctx context.Context, workflowID string) ([]*wfmodels.WorkflowStep, error)
}

// AgentCheckRunner runs installed/signed-in/answered checks in an environment.
type AgentCheckRunner interface {
	CheckAgentProfile(ctx context.Context, sessionID, agentProfileID string) (*AgentProfileCheckResult, error)
}

// AgentProfileCheckResult is the lifecycle evidence for one agent profile.
type AgentProfileCheckResult struct {
	Installed   string `json:"installed"`
	SignedIn    string `json:"signed_in"`
	Prompted    string `json:"prompted"`
	Unsupported bool   `json:"unsupported"`
	Message     string `json:"message,omitempty"`
}

// Dependencies are supplied by backend composition.
type Dependencies struct {
	Store                 Store
	Tasks                 TaskGateway
	Launcher              SessionLauncher
	SessionStopper        SessionStopper
	PromptSender          PromptSender
	AgentProfiles         AgentProfileReader
	AgentValidator        AgentProfileValidator
	WorkflowSteps         WorkflowStepReader
	Secrets               secrets.SecretStore
	ValidateSecretBinding func(ctx context.Context, secretID string) error
	Repositories          RepositoryRecordReader
	EventBus              bus.EventBus
	AgentCheckRunner      AgentCheckRunner
	PreparationTimeout    time.Duration
	Logger                *logger.Logger
}

// Service owns environment setup revisions, runs, checks, agent results and
// readiness evaluation for remote executor profiles.
type Service struct {
	store                 Store
	tasks                 TaskGateway
	launcher              SessionLauncher
	sessionStopper        SessionStopper
	promptSender          PromptSender
	agentProfiles         AgentProfileReader
	agentValidator        AgentProfileValidator
	workflowSteps         WorkflowStepReader
	secrets               secrets.SecretStore
	validateSecretBinding func(ctx context.Context, secretID string) error
	repositories          RepositoryRecordReader
	eventBus              bus.EventBus
	agentCheckRunner      AgentCheckRunner
	preparationTimeout    time.Duration
	cleanupTimeout        time.Duration
	cleanupStoreTimeout   time.Duration
	logger                *logger.Logger
	clock                 func() time.Time

	checkMu       sync.Mutex
	checkCancel   map[string]context.CancelFunc
	checkClosed   bool
	runningChecks sync.WaitGroup

	runLaunchMu      sync.Mutex
	runLaunchCancel  map[string]context.CancelFunc
	runLaunchClosed  bool
	runLaunchWorkers sync.WaitGroup

	expectedEnvMu sync.Mutex
	expectedEnv   map[string][]taskmodels.ProfileEnvVar
}

// NewService builds the environment setup service.
func NewService(deps Dependencies) *Service {
	log := deps.Logger
	if log == nil {
		log = logger.Default()
	}
	timeout := deps.PreparationTimeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	return &Service{
		store:                 deps.Store,
		tasks:                 deps.Tasks,
		launcher:              deps.Launcher,
		sessionStopper:        deps.SessionStopper,
		promptSender:          deps.PromptSender,
		agentProfiles:         deps.AgentProfiles,
		agentValidator:        deps.AgentValidator,
		workflowSteps:         deps.WorkflowSteps,
		secrets:               deps.Secrets,
		validateSecretBinding: deps.ValidateSecretBinding,
		repositories:          deps.Repositories,
		eventBus:              deps.EventBus,
		agentCheckRunner:      deps.AgentCheckRunner,
		preparationTimeout:    timeout,
		cleanupTimeout:        30 * time.Second,
		cleanupStoreTimeout:   5 * time.Second,
		logger:                log.WithFields(zap.String("component", "environmentsetup")),
		clock:                 func() time.Time { return time.Now().UTC() },
		checkCancel:           make(map[string]context.CancelFunc),
		runLaunchCancel:       make(map[string]context.CancelFunc),
		expectedEnv:           make(map[string][]taskmodels.ProfileEnvVar),
	}
}

func (s *Service) newCleanupContext(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := s.cleanupTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(context.WithoutCancel(parent), timeout)
}

func (s *Service) newCleanupStoreContext(parent context.Context) (context.Context, context.CancelFunc) {
	timeout := s.cleanupStoreTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return context.WithTimeout(context.WithoutCancel(parent), timeout)
}

func (s *Service) persistRunCleanupError(ctx context.Context, runID, message string) error {
	storeCtx, cancel := s.newCleanupStoreContext(ctx)
	defer cancel()
	return s.store.SetEnvironmentSetupRunCleanupError(storeCtx, runID, message)
}

func (s *Service) persistCheckCleanupError(ctx context.Context, checkID, message string) error {
	storeCtx, cancel := s.newCleanupStoreContext(ctx)
	defer cancel()
	return s.store.SetEnvironmentSetupCheckCleanupError(storeCtx, checkID, message)
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now().UTC()
}

// RevisionView is the access-filtered revision returned to clients.
type RevisionView struct {
	ID                    string                                     `json:"id"`
	ExecutorProfileID     string                                     `json:"executor_profile_id"`
	RunID                 string                                     `json:"run_id,omitempty"`
	SourceTaskID          string                                     `json:"source_task_id,omitempty"`
	PrepareScript         *string                                    `json:"prepare_script,omitempty"`
	BasePrepareScript     *string                                    `json:"base_prepare_script,omitempty"`
	PrepareScriptChanged  bool                                       `json:"prepare_script_changed,omitempty"`
	Source                string                                     `json:"source"`
	Status                taskmodels.EnvironmentSetupRevisionStatus  `json:"status"`
	SharedScript          string                                     `json:"shared_script"`
	Repositories          []RevisionRepositoryView                   `json:"repositories"`
	HiddenRepositoryCount int                                        `json:"hidden_repository_count,omitempty"`
	RequiredSecrets       []RequiredSecretView                       `json:"required_secrets"`
	SecretBindings        []taskmodels.EnvironmentSetupSecretBinding `json:"secret_bindings"`
	Summary               string                                     `json:"summary"`
	Digest                string                                     `json:"digest"`
	ApprovedBy            string                                     `json:"approved_by,omitempty"`
	ApprovedAt            *time.Time                                 `json:"approved_at,omitempty"`
	CreatedAt             time.Time                                  `json:"created_at"`
	UpdatedAt             time.Time                                  `json:"updated_at"`
}

// RevisionRepositoryView hides names and scripts for inaccessible repositories.
type RevisionRepositoryView struct {
	RepositoryID   string `json:"repository_id"`
	RepositoryName string `json:"repository_name,omitempty"`
	BaseBranch     string `json:"base_branch,omitempty"`
	Script         string `json:"script,omitempty"`
	CheckCommand   string `json:"check_command,omitempty"`
	Removed        bool   `json:"removed,omitempty"`
}

// RequiredSecretView reports whether a required secret already has a value.
type RequiredSecretView struct {
	Key        string `json:"key"`
	Purpose    string `json:"purpose"`
	Configured bool   `json:"configured"`
}

// Snapshot is the profile page read model.
type Snapshot struct {
	Eligible          bool                                      `json:"eligible"`
	ExecutorProfileID string                                    `json:"executor_profile_id"`
	Active            *RevisionView                             `json:"active_revision,omitempty"`
	Open              *RevisionView                             `json:"open_revision,omitempty"`
	ActiveRun         *taskmodels.EnvironmentSetupRun           `json:"active_run,omitempty"`
	LatestRun         *taskmodels.EnvironmentSetupRun           `json:"latest_run,omitempty"`
	LatestCheck       *taskmodels.EnvironmentSetupCheck         `json:"latest_check,omitempty"`
	AgentResults      []*taskmodels.EnvironmentSetupAgentResult `json:"agent_results"`
	HistoryCount      int                                       `json:"history_count"`
}

func (s *Service) requireConfigured() error {
	if s.store == nil || s.tasks == nil {
		return errors.New("environment setup service is not configured")
	}
	return nil
}

// EligibleExecutor reports whether profile can use environment setup.
func EligibleExecutor(executor *taskmodels.Executor, profile *taskmodels.ExecutorProfile) bool {
	if executor == nil || profile == nil || !taskmodels.IsRemoteExecutorType(executor.Type) {
		return false
	}
	if executor.Type == taskmodels.ExecutorTypeSSH {
		if isSSHWindowsProfile(profile) {
			return false
		}
	}
	return true
}

func isSSHWindowsProfile(profile *taskmodels.ExecutorProfile) bool {
	if profile == nil || profile.Config == nil {
		return false
	}
	for _, key := range []string{"ssh_remote_platform", "remote_platform", "ssh_os", "os"} {
		if strings.Contains(strings.ToLower(profile.Config[key]), "windows") {
			return true
		}
	}
	shell := strings.ToLower(strings.TrimSpace(profile.Config["ssh_shell"]))
	return strings.Contains(shell, "powershell") || strings.Contains(shell, "pwsh")
}

func requireExecutorTypeAdmin(ctx context.Context, executorType taskmodels.ExecutorType) error {
	if executorType != taskmodels.ExecutorTypeKubernetes && executorType != taskmodels.ExecutorTypeRemoteDocker {
		return nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.IsAdmin() {
		return ErrForbidden
	}
	return nil
}

// authorizeProfile resolves the caller-visible profile and enforces eligibility
// and the executor-type admin gate. Missing and inaccessible profiles both
// map to ErrNotFound.
func (s *Service) loadEligibleProfile(ctx context.Context, profileID string) (*taskmodels.ExecutorProfile, *taskmodels.Executor, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, nil, err
	}
	profile, err := s.tasks.GetExecutorProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrExecutorProfileNotFound) {
			return nil, nil, ErrNotFound
		}
		return nil, nil, err
	}
	executor, err := s.tasks.GetExecutor(ctx, profile.ExecutorID)
	if err != nil {
		return nil, nil, ErrNotFound
	}
	if !EligibleExecutor(executor, profile) {
		return nil, nil, ErrIneligibleProfile
	}
	return profile, executor, nil
}

func (s *Service) authorizeProfile(ctx context.Context, profileID string) (*taskmodels.ExecutorProfile, *taskmodels.Executor, error) {
	profile, executor, err := s.loadEligibleProfile(ctx, profileID)
	if err != nil {
		return nil, nil, err
	}
	if err := requireExecutorTypeAdmin(ctx, executor.Type); err != nil {
		return nil, nil, err
	}
	return profile, executor, nil
}

// GetSnapshot returns the profile page read model.
func (s *Service) GetSnapshot(ctx context.Context, profileID string) (*Snapshot, error) {
	if err := s.requireConfigured(); err != nil {
		return nil, err
	}
	snapshot := &Snapshot{
		ExecutorProfileID: profileID,
		AgentResults:      []*taskmodels.EnvironmentSetupAgentResult{},
	}
	profile, _, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		if errors.Is(err, ErrIneligibleProfile) {
			return snapshot, nil
		}
		return nil, err
	}
	snapshot.Eligible = true
	if err := s.addSnapshotRevisions(ctx, snapshot, profile); err != nil {
		return nil, err
	}
	run, err := s.store.GetActiveEnvironmentSetupRun(ctx, profileID)
	if err != nil {
		return nil, err
	}
	snapshot.ActiveRun = s.visibleActiveRun(ctx, run)
	latestRun, err := s.store.GetLatestEnvironmentSetupRun(ctx, profileID)
	if err != nil {
		return nil, err
	}
	snapshot.LatestRun = s.visibleActiveRun(ctx, latestRun)
	check, err := s.store.GetLatestEnvironmentSetupCheck(ctx, profileID)
	if err != nil {
		return nil, err
	}
	snapshot.LatestCheck = s.visibleCheck(ctx, check)
	results, err := s.store.ListEnvironmentSetupAgentResults(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if results != nil {
		snapshot.AgentResults = results
	}
	history, err := s.store.ListEnvironmentSetupRevisions(ctx, profileID)
	if err != nil {
		return nil, err
	}
	snapshot.HistoryCount = len(history)
	return snapshot, nil
}

func (s *Service) addSnapshotRevisions(ctx context.Context, snapshot *Snapshot, profile *taskmodels.ExecutorProfile) error {
	active, err := s.store.GetActiveEnvironmentSetupRevision(ctx, profile.ID)
	if err != nil {
		return err
	}
	if active != nil {
		if snapshot.Active, err = s.revisionView(ctx, active, profile); err != nil {
			return err
		}
	}
	open, err := s.store.GetOpenEnvironmentSetupRevision(ctx, profile.ID)
	if err != nil || open == nil {
		return err
	}
	snapshot.Open, err = s.revisionView(ctx, open, profile)
	return err
}

// ListRevisions returns access-filtered revision history newest first.
func (s *Service) ListRevisions(ctx context.Context, profileID string) ([]*RevisionView, error) {
	profile, _, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	revisions, err := s.store.ListEnvironmentSetupRevisions(ctx, profileID)
	if err != nil {
		return nil, err
	}
	views := make([]*RevisionView, 0, len(revisions))
	for _, revision := range revisions {
		view, viewErr := s.revisionView(ctx, revision, profile)
		if viewErr != nil {
			return nil, viewErr
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *Service) revisionView(
	ctx context.Context,
	revision *taskmodels.EnvironmentSetupRevision,
	profile *taskmodels.ExecutorProfile,
) (*RevisionView, error) {
	if revision == nil {
		return nil, nil
	}
	view := &RevisionView{
		ID:                revision.ID,
		ExecutorProfileID: revision.ExecutorProfileID,
		RunID:             revision.RunID,
		SourceTaskID:      revision.SourceTaskID,
		PrepareScript:     cloneStringPointer(revision.PrepareScript),
		BasePrepareScript: cloneStringPointer(revision.BasePrepareScript),
		PrepareScriptChanged: revision.PrepareScript != nil && revision.BasePrepareScript != nil &&
			*revision.BasePrepareScript != profile.PrepareScript,
		Source:          revision.Source,
		Status:          revision.Status,
		SharedScript:    revision.SharedScript,
		Repositories:    make([]RevisionRepositoryView, 0, len(revision.Repositories)),
		RequiredSecrets: make([]RequiredSecretView, 0, len(revision.RequiredSecrets)),
		SecretBindings:  append([]taskmodels.EnvironmentSetupSecretBinding(nil), revision.SecretBindings...),
		Summary:         revision.Summary,
		Digest:          revision.Digest,
		ApprovedBy:      revision.ApprovedBy,
		ApprovedAt:      revision.ApprovedAt,
		CreatedAt:       revision.CreatedAt,
		UpdatedAt:       revision.UpdatedAt,
	}
	configured := configuredProfileEnvKeys(profile)
	bound := make(map[string]struct{}, len(revision.SecretBindings))
	for _, binding := range revision.SecretBindings {
		bound[binding.Key] = struct{}{}
	}
	for _, secret := range revision.RequiredSecrets {
		_, hasValue := configured[secret.Key]
		_, hasBinding := bound[secret.Key]
		view.RequiredSecrets = append(view.RequiredSecrets, RequiredSecretView{
			Key: secret.Key, Purpose: secret.Purpose, Configured: hasValue || hasBinding,
		})
	}
	for _, repository := range revision.Repositories {
		repo, accessErr := s.tasks.GetRepository(ctx, repository.RepositoryID)
		if accessErr != nil || repo == nil {
			if s.repositoryExists(ctx, repository.RepositoryID) {
				view.HiddenRepositoryCount++
			} else {
				view.Repositories = append(view.Repositories, RevisionRepositoryView{
					RepositoryID: repository.RepositoryID,
					BaseBranch:   repository.BaseBranch,
					Removed:      true,
				})
			}
			continue
		}
		view.Repositories = append(view.Repositories, RevisionRepositoryView{
			RepositoryID:   repository.RepositoryID,
			RepositoryName: repo.Name,
			BaseBranch:     repository.BaseBranch,
			Script:         repository.Script,
			CheckCommand:   repository.CheckCommand,
		})
	}
	return view, nil
}

func (s *Service) repositoryExists(ctx context.Context, repositoryID string) bool {
	if s.repositories == nil || repositoryID == "" {
		return false
	}
	repo, err := s.repositories.GetRepository(ctx, repositoryID)
	return err == nil && repo != nil
}

// visibleActiveRun hides the setup run when its task environment or any of
// its repositories is not accessible to the caller.
func (s *Service) visibleActiveRun(ctx context.Context, run *taskmodels.EnvironmentSetupRun) *taskmodels.EnvironmentSetupRun {
	if run == nil {
		return nil
	}
	if err := s.tasks.AuthorizeWorkspaceScope(ctx, run.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil
	}
	terminal := setupRunOutlivesTask(run)
	if terminal && run.TaskID == "" {
		return run
	}
	task, err := s.tasks.GetTask(ctx, run.TaskID)
	if terminal && (errors.Is(err, repoerrors.ErrTaskNotFound) || (err == nil && task == nil)) {
		withoutTask := *run
		withoutTask.TaskID = ""
		return &withoutTask
	}
	if err != nil || task == nil {
		return nil
	}
	if err := s.tasks.AuthorizeTaskWorkspaceScope(ctx, run.TaskID, run.WorkspaceID, authz.ScopeWorkspaceRead); err != nil {
		return nil
	}
	if !s.taskRepositoriesReadable(ctx, task) {
		return nil
	}
	return run
}

// setupRunOutlivesTask reports whether the run still has an error to show
// after its setup task was removed.
func setupRunOutlivesTask(run *taskmodels.EnvironmentSetupRun) bool {
	switch run.Status {
	case taskmodels.EnvironmentSetupRunFailed:
		return true
	case taskmodels.EnvironmentSetupRunFinished, taskmodels.EnvironmentSetupRunCancelled:
		return run.CleanupError != ""
	}
	return false
}

func (s *Service) taskRepositoriesReadable(ctx context.Context, task *taskmodels.Task) bool {
	for _, repository := range task.Repositories {
		if repository == nil || strings.TrimSpace(repository.RepositoryID) == "" {
			continue
		}
		if _, err := s.tasks.GetRepository(ctx, repository.RepositoryID); err != nil {
			return false
		}
	}
	return true
}

// visibleCheck removes steps that belong to repositories the caller cannot
// read so commands and outputs never leak across repository boundaries.
func (s *Service) visibleCheck(ctx context.Context, check *taskmodels.EnvironmentSetupCheck) *taskmodels.EnvironmentSetupCheck {
	if check == nil {
		return nil
	}
	visible := *check
	visible.Steps = make([]taskmodels.EnvironmentSetupCheckStep, 0, len(check.Steps))
	hidden := 0
	for _, step := range check.Steps {
		if strings.TrimSpace(step.RepositoryID) != "" {
			if _, err := s.tasks.GetRepository(ctx, step.RepositoryID); err != nil {
				hidden++
				continue
			}
		}
		visible.Steps = append(visible.Steps, step)
	}
	if hidden > 0 && visible.ErrorMessage != "" {
		visible.ErrorMessage = "check failed; details for some repositories are hidden"
	}
	return &visible
}

func configuredProfileEnvKeys(profile *taskmodels.ExecutorProfile) map[string]struct{} {
	keys := make(map[string]struct{})
	if profile == nil {
		return keys
	}
	for _, envVar := range profile.EnvVars {
		if strings.TrimSpace(envVar.Key) == "" {
			continue
		}
		if strings.TrimSpace(envVar.Value) != "" || strings.TrimSpace(envVar.SecretID) != "" || strings.TrimSpace(envVar.WorkspaceSecretSlotID) != "" {
			keys[envVar.Key] = struct{}{}
		}
	}
	return keys
}

// RevisionInput is the editable content of a manual revision.
type RevisionInput struct {
	SharedScript     string                                      `json:"shared_script"`
	Repositories     []taskmodels.EnvironmentSetupRepository     `json:"repositories"`
	RequiredSecrets  []taskmodels.EnvironmentSetupRequiredSecret `json:"required_secrets"`
	Summary          string                                      `json:"summary"`
	SourceRevisionID string                                      `json:"source_revision_id,omitempty"`
}

// CreateManualRevision creates a proposed revision from manual input. When
// source_revision_id is supplied, the omitted content is copied from that
// revision.
func (s *Service) CreateManualRevision(ctx context.Context, profileID string, input RevisionInput) (*RevisionView, error) {
	profile, _, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if err := s.refuseManualRevisionDuringActiveRun(ctx, profileID); err != nil {
		return nil, err
	}
	if err := s.validateRevisionInput(ctx, &input); err != nil {
		return nil, err
	}
	if err := s.discardOpenRevision(ctx, profileID, ""); err != nil {
		return nil, err
	}
	revision := &taskmodels.EnvironmentSetupRevision{
		ExecutorProfileID: profileID,
		Source:            "manual",
		Status:            taskmodels.EnvironmentSetupRevisionProposed,
		SharedScript:      input.SharedScript,
		Repositories:      input.Repositories,
		RequiredSecrets:   input.RequiredSecrets,
		Summary:           input.Summary,
	}
	revision.RefreshDigest()
	if err := s.store.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		return nil, err
	}
	s.publishUpdated(ctx, profileID)
	return s.revisionView(ctx, revision, profile)
}

// CreateManualRevisionFromSource copies an earlier revision into a new manual
// proposal. It is the history "start a new proposal from this version" action.
func (s *Service) CreateManualRevisionFromSource(ctx context.Context, profileID, sourceID string) (*RevisionView, error) {
	profile, _, err := s.authorizeProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}
	if err := s.refuseManualRevisionDuringActiveRun(ctx, profileID); err != nil {
		return nil, err
	}
	source, err := s.store.GetEnvironmentSetupRevision(ctx, sourceID)
	if err != nil || source == nil || source.ExecutorProfileID != profileID {
		return nil, ErrRevisionNotFound
	}
	if err := s.authorizeRevisionRepositories(ctx, source); err != nil {
		return nil, err
	}
	if err := s.discardOpenRevision(ctx, profileID, ""); err != nil {
		return nil, err
	}
	revision := &taskmodels.EnvironmentSetupRevision{
		ExecutorProfileID: profileID,
		Source:            "manual",
		Status:            taskmodels.EnvironmentSetupRevisionProposed,
		SharedScript:      source.SharedScript,
		Repositories:      append([]taskmodels.EnvironmentSetupRepository(nil), source.Repositories...),
		RequiredSecrets:   append([]taskmodels.EnvironmentSetupRequiredSecret(nil), source.RequiredSecrets...),
		Summary:           source.Summary,
	}
	revision.RefreshDigest()
	if err := s.store.CreateEnvironmentSetupRevision(ctx, revision); err != nil {
		return nil, err
	}
	s.publishUpdated(ctx, profileID)
	return s.revisionView(ctx, revision, profile)
}

func (s *Service) refuseManualRevisionDuringActiveRun(ctx context.Context, profileID string) error {
	activeRun, err := s.store.GetActiveEnvironmentSetupRun(ctx, profileID)
	if err != nil {
		return err
	}
	if activeRun != nil {
		return ErrRunActiveManualEdit
	}
	return nil
}

func (s *Service) discardOpenRevision(ctx context.Context, profileID, exceptID string) error {
	open, err := s.store.GetOpenEnvironmentSetupRevision(ctx, profileID)
	if err != nil {
		return err
	}
	if open == nil || open.ID == exceptID {
		return nil
	}
	if open.Status == taskmodels.EnvironmentSetupRevisionChecking {
		return taskmodels.ErrEnvironmentSetupCheckRunning
	}
	return s.store.DiscardOpenEnvironmentSetupRevisions(ctx, profileID, exceptID)
}

func (s *Service) validateRevisionInput(ctx context.Context, input *RevisionInput) error {
	if input == nil {
		return fmt.Errorf("%w: input is required", ErrInvalidInput)
	}
	if len(input.SharedScript) > maxScriptBytes {
		return fmt.Errorf("%w: shared script exceeds 64 KiB", ErrInvalidInput)
	}
	if len(input.Repositories) > 64 {
		return fmt.Errorf("%w: too many repositories", ErrInvalidInput)
	}
	if len(input.RequiredSecrets) > maxSecretCount {
		return fmt.Errorf("%w: too many required secrets", ErrInvalidInput)
	}
	if err := s.validateRevisionRepositories(ctx, input.Repositories); err != nil {
		return err
	}
	if err := validateRequiredSecrets(input.RequiredSecrets); err != nil {
		return err
	}
	if strings.TrimSpace(input.SharedScript) == "" && len(input.Repositories) == 0 {
		return fmt.Errorf("%w: a shared script or repository script is required", ErrInvalidInput)
	}
	return nil
}

func (s *Service) validateRevisionRepositories(ctx context.Context, repositories []taskmodels.EnvironmentSetupRepository) error {
	seen := make(map[string]struct{}, len(repositories))
	for index, repository := range repositories {
		if strings.TrimSpace(repository.RepositoryID) == "" {
			return fmt.Errorf("%w: repositories[%d].repository_id is required", ErrInvalidInput, index)
		}
		key := repository.RepositoryID + "\x00" + repository.BaseBranch
		if _, duplicate := seen[key]; duplicate {
			return fmt.Errorf("%w: duplicate repository %q", ErrInvalidInput, repository.RepositoryID)
		}
		seen[key] = struct{}{}
		if len(repository.Script) > maxScriptBytes || len(repository.CheckCommand) > maxCheckCommandBytes {
			return fmt.Errorf("%w: repository script or check is too large", ErrInvalidInput)
		}
		if _, err := s.tasks.GetRepository(ctx, repository.RepositoryID); err != nil {
			return fmt.Errorf("%w: repository %q is unavailable", ErrInvalidInput, repository.RepositoryID)
		}
	}
	return nil
}

func validEnvKey(key string) bool {
	if key == "" || key[0] >= '0' && key[0] <= '9' {
		return false
	}
	for _, r := range key {
		if r == '_' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func (s *Service) authorizeRevisionRepositories(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision) error {
	if revision == nil {
		return ErrRevisionNotFound
	}
	for _, repository := range revision.Repositories {
		if _, err := s.tasks.GetRepository(ctx, repository.RepositoryID); err != nil {
			return ErrForbidden
		}
	}
	return nil
}

// RemoveSetup clears the active saved setup while keeping history.
func (s *Service) RemoveSetup(ctx context.Context, profileID string) error {
	if _, _, err := s.authorizeProfile(ctx, profileID); err != nil {
		return err
	}
	if err := s.store.RemoveActiveEnvironmentSetupRevision(ctx, profileID); err != nil {
		return err
	}
	s.publishUpdated(ctx, profileID)
	return nil
}

// publishUpdated emits the single profile-scoped read-model invalidation event.
func (s *Service) publishUpdated(ctx context.Context, profileID string) {
	if s.eventBus == nil || profileID == "" {
		return
	}
	profile, err := s.tasks.GetExecutorProfile(ctx, profileID)
	executorID := ""
	if err == nil && profile != nil {
		executorID = profile.ExecutorID
	}
	event := bus.NewEvent("executor.environment_setup.updated", "environmentsetup", map[string]interface{}{
		"executor_profile_id": profileID,
		"profile_id":          profileID,
		"executor_id":         executorID,
	})
	if err := s.eventBus.Publish(ctx, "executor.environment_setup.updated", event); err != nil {
		if s.logger != nil {
			s.logger.Warn("failed to publish environment setup update", zap.String("profile_id", profileID), zap.Error(err))
		}
	}
}
