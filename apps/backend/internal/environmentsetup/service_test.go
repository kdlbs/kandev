package environmentsetup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type stubStore struct {
	Store
	activeRevision  *taskmodels.EnvironmentSetupRevision
	openRevision    *taskmodels.EnvironmentSetupRevision
	revision        *taskmodels.EnvironmentSetupRevision
	revisions       []*taskmodels.EnvironmentSetupRevision
	run             *taskmodels.EnvironmentSetupRun
	activeRuns      []*taskmodels.EnvironmentSetupRun
	startingRuns    []*taskmodels.EnvironmentSetupRun
	latestRun       *taskmodels.EnvironmentSetupRun
	checks          []*taskmodels.EnvironmentSetupCheck
	agentResults    []*taskmodels.EnvironmentSetupAgentResult
	updatedStatuses []taskmodels.EnvironmentSetupRevisionStatus
	cleanupErrors   map[string]string
}

func (s *stubStore) GetActiveEnvironmentSetupRevision(context.Context, string) (*taskmodels.EnvironmentSetupRevision, error) {
	return s.activeRevision, nil
}
func (s *stubStore) GetOpenEnvironmentSetupRevision(context.Context, string) (*taskmodels.EnvironmentSetupRevision, error) {
	return s.openRevision, nil
}
func (s *stubStore) GetEnvironmentSetupRevision(_ context.Context, id string) (*taskmodels.EnvironmentSetupRevision, error) {
	if s.revision != nil && s.revision.ID == id {
		return s.revision, nil
	}
	for _, revision := range s.revisions {
		if revision.ID == id {
			return revision, nil
		}
	}
	return nil, taskmodels.ErrEnvironmentSetupRevisionNotFound
}
func (s *stubStore) ListEnvironmentSetupRevisions(context.Context, string) ([]*taskmodels.EnvironmentSetupRevision, error) {
	return s.revisions, nil
}
func (s *stubStore) GetActiveEnvironmentSetupRun(context.Context, string) (*taskmodels.EnvironmentSetupRun, error) {
	return s.run, nil
}
func (s *stubStore) ListActiveEnvironmentSetupRuns(context.Context, string) ([]*taskmodels.EnvironmentSetupRun, error) {
	return s.activeRuns, nil
}

func (s *stubStore) ListStartingEnvironmentSetupRuns(context.Context) ([]*taskmodels.EnvironmentSetupRun, error) {
	return s.startingRuns, nil
}
func (s *stubStore) SetEnvironmentSetupRunLaunchError(_ context.Context, id, message string) error {
	if s.run == nil || s.run.ID != id || s.run.Status != taskmodels.EnvironmentSetupRunStarting {
		return taskmodels.ErrEnvironmentSetupRunNotStarting
	}
	s.run.Status = taskmodels.EnvironmentSetupRunFailed
	s.run.LaunchError = message
	return nil
}
func (s *stubStore) SetEnvironmentSetupRunCleanupError(_ context.Context, id, message string) error {
	if s.run == nil || s.run.ID != id {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.run.CleanupError = message
	return nil
}
func (s *stubStore) GetLatestEnvironmentSetupRun(context.Context, string) (*taskmodels.EnvironmentSetupRun, error) {
	return s.latestRun, nil
}
func (s *stubStore) GetLatestEnvironmentSetupCheck(context.Context, string) (*taskmodels.EnvironmentSetupCheck, error) {
	if len(s.checks) == 0 {
		return nil, nil
	}
	return s.checks[len(s.checks)-1], nil
}
func (s *stubStore) ListEnvironmentSetupAgentResults(context.Context, string) ([]*taskmodels.EnvironmentSetupAgentResult, error) {
	return s.agentResults, nil
}
func (s *stubStore) ListRunningEnvironmentSetupChecks(context.Context) ([]*taskmodels.EnvironmentSetupCheck, error) {
	return s.checks, nil
}
func (s *stubStore) UpdateEnvironmentSetupCheck(_ context.Context, check *taskmodels.EnvironmentSetupCheck) error {
	for i, existing := range s.checks {
		if existing.ID == check.ID {
			s.checks[i] = check
			return nil
		}
	}
	s.checks = append(s.checks, check)
	return nil
}
func (s *stubStore) SetEnvironmentSetupCheckCleanupError(_ context.Context, id, message string) error {
	if s.cleanupErrors == nil {
		s.cleanupErrors = map[string]string{}
	}
	s.cleanupErrors[id] = message
	return nil
}
func (s *stubStore) UpdateEnvironmentSetupRevisionStatus(_ context.Context, _ string, _ []taskmodels.EnvironmentSetupRevisionStatus, to taskmodels.EnvironmentSetupRevisionStatus) error {
	s.updatedStatuses = append(s.updatedStatuses, to)
	return nil
}

type stubTasks struct {
	TaskGateway
	profile      *taskmodels.ExecutorProfile
	executor     *taskmodels.Executor
	workspace    *taskmodels.Workspace
	repository   *taskmodels.Repository
	task         *taskmodels.Task
	deleteErr    error
	deleteCount  int
	resetErr     error
	resetCount   int
	onReset      func()
	authorizeErr error
}

func (t *stubTasks) GetExecutorProfile(context.Context, string) (*taskmodels.ExecutorProfile, error) {
	return t.profile, nil
}
func (t *stubTasks) GetExecutor(context.Context, string) (*taskmodels.Executor, error) {
	return t.executor, nil
}
func (t *stubTasks) GetWorkspace(context.Context, string) (*taskmodels.Workspace, error) {
	return t.workspace, nil
}
func (t *stubTasks) GetRepository(context.Context, string) (*taskmodels.Repository, error) {
	if t.repository == nil {
		return nil, errors.New("repository not found")
	}
	return t.repository, nil
}
func (t *stubTasks) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return t.task, nil
}
func (t *stubTasks) DeleteTaskWithLifecycle(context.Context, string) error {
	t.deleteCount++
	return t.deleteErr
}
func (t *stubTasks) ResetTaskEnvironment(context.Context, string, taskservice.ResetOptions) error {
	t.resetCount++
	if t.onReset != nil {
		t.onReset()
	}
	return t.resetErr
}
func (t *stubTasks) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return t.authorizeErr
}
func (t *stubTasks) AuthorizeTaskWorkspaceScope(context.Context, string, string, authz.Scope) error {
	return nil
}

type stubSteps struct {
	WorkflowStepReader
	steps []*wfmodels.WorkflowStep
}

func (s *stubSteps) ListStepsByWorkflow(context.Context, string) ([]*wfmodels.WorkflowStep, error) {
	return s.steps, nil
}

type stubAgents struct {
	AgentProfileReader
	profiles map[string]*models.AgentProfile
}

func (a *stubAgents) GetAgentProfile(_ context.Context, id string) (*models.AgentProfile, error) {
	if profile := a.profiles[id]; profile != nil {
		return profile, nil
	}
	return nil, errors.New("agent not found")
}

type stubValidator struct {
	AgentProfileValidator
	errByProfile map[string]error
}

func (v *stubValidator) ValidateAgentProfileForExecutor(_ context.Context, profile *models.AgentProfile, _ *taskmodels.Executor, _ *taskmodels.ExecutorProfile) error {
	return v.errByProfile[profile.ID]
}

func newSetupTestService(store Store, tasks TaskGateway, deps Dependencies) *Service {
	deps.Store = store
	deps.Tasks = tasks
	deps.Logger = logger.Default()
	return NewService(deps)
}

// @covers AC-EXECUTORS-ENVIRONMENT-SETUP-008.1
// @covers AC-EXECUTORS-ENVIRONMENT-SETUP-008.2
func TestEnvironmentSetupServiceUsesSavedSetupWithoutFeatureToggle(t *testing.T) {
	active := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-active", ExecutorProfileID: "profile-1",
		Status: taskmodels.EnvironmentSetupRevisionActive, SharedScript: "echo saved setup",
	}
	store := &stubStore{activeRevision: active}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	svc := NewService(Dependencies{Store: store, Tasks: tasks, Logger: logger.Default()})

	snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("GetSnapshot without feature toggle: %v", err)
	}
	if !snapshot.Eligible || snapshot.Active == nil || snapshot.Active.SharedScript != "echo saved setup" {
		t.Fatalf("snapshot = %+v, want eligible profile with saved setup", snapshot)
	}
}

func TestEnvironmentSetupDigestTracksScriptsChecksAndSecretNames(t *testing.T) {
	baseShared := "echo shared"
	repos := []taskmodels.EnvironmentSetupRepository{
		{RepositoryID: "repo-1", BaseBranch: "main", Script: "pnpm install", CheckCommand: "pnpm test"},
	}
	secrets := []taskmodels.EnvironmentSetupRequiredSecret{
		{Key: "B_TOKEN", Purpose: "b"},
		{Key: "A_TOKEN", Purpose: "a"},
	}
	digest := taskmodels.ComputeEnvironmentSetupDigest(baseShared, repos, secrets)
	if digest == "" {
		t.Fatal("digest is empty")
	}
	reordered := taskmodels.ComputeEnvironmentSetupDigest(baseShared, repos, []taskmodels.EnvironmentSetupRequiredSecret{
		{Key: "A_TOKEN", Purpose: "a"},
		{Key: "B_TOKEN", Purpose: "b"},
	})
	if digest != reordered {
		t.Fatalf("secret order changed digest: %s != %s", digest, reordered)
	}
	if digest == taskmodels.ComputeEnvironmentSetupDigest(baseShared+" ", repos, secrets) {
		t.Fatal("shared script change kept digest")
	}
	changedCheck := append([]taskmodels.EnvironmentSetupRepository(nil), repos...)
	changedCheck[0].CheckCommand = "pnpm test --watch=false"
	if digest == taskmodels.ComputeEnvironmentSetupDigest(baseShared, changedCheck, secrets) {
		t.Fatal("check command change kept digest")
	}
}

func TestEnvironmentSetupValidateApprovalBindings(t *testing.T) {
	profile := &taskmodels.ExecutorProfile{
		ID: "profile-1", EnvVars: []taskmodels.ProfileEnvVar{{Key: "EXISTING", SecretID: "secret-existing"}},
	}
	revision := &taskmodels.EnvironmentSetupRevision{
		ExecutorProfileID: "profile-1",
		RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{
			{Key: "EXISTING", Purpose: "already configured"},
			{Key: "NEEDED", Purpose: "must bind"},
		},
	}
	svc := newSetupTestService(&stubStore{}, &stubTasks{}, Dependencies{
		ValidateSecretBinding: func(context.Context, string) error { return nil },
	})
	if _, err := svc.validateApprovalBindings(context.Background(), profile, revision, nil); !errors.Is(err, ErrSecretRequired) {
		t.Fatalf("missing binding error = %v, want secret required", err)
	}
	bindings, err := svc.validateApprovalBindings(context.Background(), profile, revision, []taskmodels.EnvironmentSetupSecretBinding{
		{Key: "NEEDED", SecretID: "secret-new"},
	})
	if err != nil || len(bindings) != 1 || bindings[0].Key != "NEEDED" {
		t.Fatalf("bindings = %+v, %v", bindings, err)
	}
	if _, err := svc.validateApprovalBindings(context.Background(), profile, revision, []taskmodels.EnvironmentSetupSecretBinding{
		{Key: "UNKNOWN", SecretID: "secret-new"},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown key error = %v, want invalid input", err)
	}
}

func TestEnvironmentSetupProposalValidationChecksRunRepositories(t *testing.T) {
	task := &taskmodels.Task{
		ID: "task-setup", WorkspaceID: "ws-1", Origin: taskmodels.TaskOriginEnvironmentSetup, IsEphemeral: true,
		Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "release"}},
	}
	tasks := &stubTasks{repository: &taskmodels.Repository{ID: "repo-1", WorkspaceID: "ws-1"}}
	svc := newSetupTestService(&stubStore{}, tasks, Dependencies{})
	repos, err := svc.validateProposalInput(context.Background(), task, ProposalInput{
		SharedScript: "echo shared",
		Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "pnpm install", CheckCommand: "pnpm test"}},
	})
	if err != nil || len(repos) != 1 || repos[0].BaseBranch != "release" {
		t.Fatalf("valid proposal = %+v, %v", repos, err)
	}
	if _, err := svc.validateProposalInput(context.Background(), task, ProposalInput{
		Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "true"}},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("missing check error = %v, want invalid input", err)
	}
	if _, err := svc.validateProposalInput(context.Background(), task, ProposalInput{
		Repositories: []ProposalRepositoryInput{{RepositoryID: "unknown", Script: "true", CheckCommand: "true"}},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("unknown repository error = %v, want invalid input", err)
	}
	if _, err := svc.validateProposalInput(context.Background(), task, ProposalInput{
		Repositories:    []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "true", CheckCommand: "true"}},
		RequiredSecrets: []taskmodels.EnvironmentSetupRequiredSecret{{Key: "bad-name", Purpose: "x"}},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid secret name error = %v, want invalid input", err)
	}
}

func setupReadinessFixture(t *testing.T, active *taskmodels.EnvironmentSetupRevision, results []*taskmodels.EnvironmentSetupAgentResult) (*Service, *stubTasks, *stubStore) {
	t.Helper()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	profile := &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1", EnvVars: []taskmodels.ProfileEnvVar{{Key: "TOKEN", Value: "x"}}}
	executor := &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote}
	tasks := &stubTasks{profile: profile, executor: executor, workspace: &taskmodels.Workspace{ID: "ws-1"}}
	store := &stubStore{activeRevision: active, agentResults: results}
	agents := &stubAgents{profiles: map[string]*models.AgentProfile{
		"agent-a": {ID: "agent-a", AgentID: "claude", Name: "Claude", Enabled: true},
		"agent-b": {ID: "agent-b", AgentID: "codex", Name: "Codex", Enabled: true},
		"agent-c": {ID: "agent-c", AgentID: "opencode", Name: "OpenCode", Enabled: true},
	}}
	validator := &stubValidator{errByProfile: map[string]error{"agent-c": errors.New("no credential")}}
	steps := &stubSteps{steps: []*wfmodels.WorkflowStep{
		{ID: "step-1", WorkflowID: "wf-1", Name: "Implement", AgentProfileID: "agent-a"},
		{ID: "step-2", WorkflowID: "wf-1", Name: "Review", AgentProfileID: "agent-a"},
		{ID: "step-3", WorkflowID: "wf-1", Name: "Check", AgentProfileID: "agent-b"},
		{ID: "step-4", WorkflowID: "wf-1", Name: "Child", AgentProfileID: "agent-c", SessionTarget: &wfmodels.WorkflowSessionTarget{}},
	}}
	svc := newSetupTestService(store, tasks, Dependencies{
		AgentProfiles: agents, AgentValidator: validator, WorkflowSteps: steps,
		Secrets: secrets.SecretStore(nil),
	})
	svc.clock = func() time.Time { return now }
	return svc, tasks, store
}

func TestReadinessEvaluatorStatesAndFixedWorkflowSteps(t *testing.T) {
	fingerprint := "placeholder"
	checkedRecent := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	checkedStale := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	results := []*taskmodels.EnvironmentSetupAgentResult{
		{ExecutorProfileID: "profile-1", AgentProfileID: "agent-a", Installed: "passed", SignedIn: "passed", Prompted: "passed", ConfigFingerprint: fingerprint, CheckedAt: checkedRecent},
		{ExecutorProfileID: "profile-1", AgentProfileID: "agent-b", Installed: "passed", SignedIn: "failed", Prompted: "not_run", ConfigFingerprint: fingerprint, CheckedAt: checkedStale},
	}
	svc, _, _ := setupReadinessFixture(t, &taskmodels.EnvironmentSetupRevision{ID: "rev-1"}, results)
	results[0].ConfigFingerprint = svc.agentConfigFingerprint(context.Background(), &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1", EnvVars: []taskmodels.ProfileEnvVar{{Key: "TOKEN", Value: "x"}}}, "agent-a")
	results[1].ConfigFingerprint = svc.agentConfigFingerprint(context.Background(), &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1", EnvVars: []taskmodels.ProfileEnvVar{{Key: "TOKEN", Value: "x"}}}, "agent-b")

	response, err := svc.EvaluateReadiness(context.Background(), ReadinessRequest{
		WorkspaceID: "ws-1", WorkflowID: "wf-1", AgentProfileID: "agent-a",
		WorkflowAgentOverrides: map[string]string{"agent-a": "agent-b"},
		ExecutorProfileID:      "profile-1",
	})
	if err != nil {
		t.Fatalf("EvaluateReadiness: %v", err)
	}
	if response.Blocked {
		t.Fatalf("blocked = true, want false: %+v", response.Agents)
	}
	byAgent := map[string]AgentReadiness{}
	for _, agent := range response.Agents {
		byAgent[agent.AgentProfileID] = agent
	}
	if len(response.Agents) != 2 {
		t.Fatalf("agents = %+v, want distinct start/override and review agent only", response.Agents)
	}
	if byAgent["agent-b"].State != ReadinessStateFailed {
		t.Fatalf("agent-b = %+v, want failed", byAgent["agent-b"])
	}
	if len(byAgent["agent-b"].StepNames) != 3 {
		t.Fatalf("agent-b steps = %+v, want replaced start plus Implement and Review", byAgent["agent-b"].StepNames)
	}
	if byAgent["agent-a"].State != ReadinessStateReady || byAgent["agent-a"].Warn {
		t.Fatalf("agent-a = %+v, want ready without warning", byAgent["agent-a"])
	}
}

func TestReadinessEvaluatorBlocksMissingCredentialsAndWarnsStaleChangedUntested(t *testing.T) {
	fingerprint := "old"
	results := []*taskmodels.EnvironmentSetupAgentResult{
		{ExecutorProfileID: "profile-1", AgentProfileID: "agent-a", Installed: "passed", SignedIn: "passed", Prompted: "passed", ConfigFingerprint: fingerprint, CheckedAt: time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)},
	}
	svc, _, _ := setupReadinessFixture(t, &taskmodels.EnvironmentSetupRevision{ID: "rev-1"}, results)
	svc.workflowSteps = &stubSteps{steps: []*wfmodels.WorkflowStep{
		{ID: "step-1", WorkflowID: "wf-1", Name: "Review", AgentProfileID: "agent-a"},
		{ID: "step-2", WorkflowID: "wf-1", Name: "Broken", AgentProfileID: "agent-c"},
	}}
	response, err := svc.EvaluateReadiness(context.Background(), ReadinessRequest{
		WorkspaceID: "ws-1", WorkflowID: "wf-1", AgentProfileID: "agent-a", ExecutorProfileID: "profile-1",
	})
	if err != nil {
		t.Fatalf("EvaluateReadiness: %v", err)
	}
	if !response.Blocked {
		t.Fatalf("blocked = false, want true for missing credentials: %+v", response.Agents)
	}
	byAgent := map[string]AgentReadiness{}
	for _, agent := range response.Agents {
		byAgent[agent.AgentProfileID] = agent
	}
	if byAgent["agent-c"].State != ReadinessStateMissingCredentials || !byAgent["agent-c"].Blocked {
		t.Fatalf("agent-c = %+v, want blocked missing credentials", byAgent["agent-c"])
	}
	if byAgent["agent-a"].State != ReadinessStateChanged || !byAgent["agent-a"].Warn {
		t.Fatalf("agent-a = %+v, want changed warning", byAgent["agent-a"])
	}

	// Removing the active setup and any matching result yields an untested
	// warning only, never a block.
	svc.store.(*stubStore).activeRevision = nil
	svc.store.(*stubStore).agentResults = nil
	response, err = svc.EvaluateReadiness(context.Background(), ReadinessRequest{
		WorkspaceID: "ws-1", WorkflowID: "wf-1", AgentProfileID: "agent-a", ExecutorProfileID: "profile-1",
		WorkflowAgentOverrides: map[string]string{"agent-c": "agent-a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if response.Blocked {
		t.Fatalf("removed active setup must not block: %+v", response.Agents)
	}
}

func TestCheckRecoveryInterruptsAndRetriesCleanup(t *testing.T) {
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-1", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionChecking,
	}
	store := &stubStore{
		revisions: []*taskmodels.EnvironmentSetupRevision{revision},
		checks: []*taskmodels.EnvironmentSetupCheck{{
			ID: "check-1", ExecutorProfileID: "profile-1", RevisionID: "rev-1",
			Kind: taskmodels.EnvironmentSetupCheckCandidate, Status: taskmodels.EnvironmentSetupCheckRunning,
			TaskID: "check-task-1",
		}},
	}
	tasks := &stubTasks{deleteErr: errors.New("provider unavailable")}
	svc := newSetupTestService(store, tasks, Dependencies{})
	if err := svc.Recover(context.Background()); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	check := store.checks[0]
	if check.Status != taskmodels.EnvironmentSetupCheckInterrupted || check.FinishedAt == nil {
		t.Fatalf("check after recovery = %+v, want interrupted", check)
	}
	if len(store.updatedStatuses) != 1 || store.updatedStatuses[0] != taskmodels.EnvironmentSetupRevisionProposed {
		t.Fatalf("revision transitions = %+v, want proposed", store.updatedStatuses)
	}
	if store.cleanupErrors["check-1"] != "provider unavailable" {
		t.Fatalf("cleanup error = %q, want provider failure", store.cleanupErrors["check-1"])
	}
	if tasks.deleteCount != 1 {
		t.Fatalf("delete calls = %d, want 1", tasks.deleteCount)
	}
}

func TestEnvironmentSetupStartRunRejectsMissingCredentialsBeforeCreatingTask(t *testing.T) {
	tasks := &stubTasks{
		profile:   &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor:  &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		workspace: &taskmodels.Workspace{ID: "ws-1"},
	}
	agents := &stubAgents{profiles: map[string]*models.AgentProfile{
		"agent-1": {ID: "agent-1", AgentID: "claude", Name: "Claude", Enabled: true},
	}}
	validator := &stubValidator{errByProfile: map[string]error{"agent-1": errors.New("no usable credential")}}
	svc := newSetupTestService(&stubStore{}, tasks, Dependencies{
		AgentProfiles: agents, AgentValidator: validator,
	})
	_, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		WorkspaceID: "ws-1", AgentProfileID: "agent-1",
	})
	if !errors.Is(err, ErrAgentCredentials) {
		t.Fatalf("StartRun error = %v, want agent credentials", err)
	}
	if tasks.deleteCount != 0 {
		t.Fatalf("missing credentials must not create or delete a task, deletes = %d", tasks.deleteCount)
	}
}

func TestEnvironmentSetupApprovalRejectsChangedDigest(t *testing.T) {
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-1", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionProposed,
		Digest: "expected-digest",
	}
	store := &stubStore{revision: revision}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})
	if _, err := svc.ApproveRevision(context.Background(), "profile-1", "rev-1", "old-digest", nil); !errors.Is(err, ErrDigestMismatch) {
		t.Fatalf("ApproveRevision error = %v, want digest mismatch", err)
	}
	if revision.Status != taskmodels.EnvironmentSetupRevisionProposed {
		t.Fatalf("revision status changed on rejected digest: %s", revision.Status)
	}
}

type proposalTestStore struct {
	*stubStore
	activeRun *taskmodels.EnvironmentSetupRun
	created   []*taskmodels.EnvironmentSetupRevision
}

func (s *proposalTestStore) GetStartingOrActiveEnvironmentSetupRunForSession(_ context.Context, taskID, sessionID string) (*taskmodels.EnvironmentSetupRun, error) {
	if s.activeRun != nil && (s.activeRun.Status == taskmodels.EnvironmentSetupRunStarting || s.activeRun.Status == taskmodels.EnvironmentSetupRunActive) &&
		s.activeRun.TaskID == taskID && (s.activeRun.SessionID == sessionID || s.activeRun.SessionID == "") {
		return s.activeRun, nil
	}
	return nil, nil
}
func (s *proposalTestStore) DiscardOpenEnvironmentSetupRevisions(context.Context, string, string) error {
	return nil
}
func (s *proposalTestStore) CreateEnvironmentSetupRevision(_ context.Context, revision *taskmodels.EnvironmentSetupRevision) error {
	if revision.ID == "" {
		revision.ID = "rev-created"
	}
	revision.RefreshDigest()
	s.created = append(s.created, revision)
	return nil
}

func (s *proposalTestStore) CreateEnvironmentSetupProposal(ctx context.Context, revision *taskmodels.EnvironmentSetupRevision, _ string) error {
	return s.CreateEnvironmentSetupRevision(ctx, revision)
}

type proposalTestTasks struct {
	*stubTasks
}

func (t *proposalTestTasks) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return nil, nil
}

func TestEnvironmentSetupProposalAuthorizesThroughActiveRunForRestrictedExecutors(t *testing.T) {
	for _, executorType := range []taskmodels.ExecutorType{taskmodels.ExecutorTypeKubernetes, taskmodels.ExecutorTypeRemoteDocker} {
		t.Run(string(executorType), func(t *testing.T) {
			task := &taskmodels.Task{
				ID: "task-setup", WorkspaceID: "ws-1", Origin: taskmodels.TaskOriginEnvironmentSetup, IsEphemeral: true,
				Repositories: []*taskmodels.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
			}
			run := &taskmodels.EnvironmentSetupRun{
				ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: task.ID,
				SessionID: "session-1", Status: taskmodels.EnvironmentSetupRunActive,
			}
			store := &proposalTestStore{stubStore: &stubStore{}, activeRun: run}
			tasks := &proposalTestTasks{stubTasks: &stubTasks{
				profile:    &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
				executor:   &taskmodels.Executor{ID: "exec-1", Type: executorType},
				repository: &taskmodels.Repository{ID: "repo-1", WorkspaceID: "ws-1", Name: "kandev"},
				task:       task,
			}}
			svc := newSetupTestService(store, tasks, Dependencies{})
			view, err := svc.SubmitProposal(context.Background(), task.ID, run.SessionID, ProposalInput{
				Summary:      "Prepared",
				SharedScript: "echo shared",
				Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo repo", CheckCommand: "true"}},
			})
			if err != nil {
				t.Fatalf("SubmitProposal without auth identity = %v, want success through active run", err)
			}
			if view == nil || view.Status != taskmodels.EnvironmentSetupRevisionProposed {
				t.Fatalf("proposal view = %+v, want proposed", view)
			}
			// A non-admin identity is still authorized by the active run that
			// passed the admin gate when it started.
			memberCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "member-1", Role: authn.RoleMember})
			if _, err := svc.SubmitProposal(memberCtx, task.ID, run.SessionID, ProposalInput{
				SharedScript: "echo shared",
				Repositories: []ProposalRepositoryInput{{RepositoryID: "repo-1", Script: "echo repo2", CheckCommand: "true"}},
			}); err != nil {
				t.Fatalf("SubmitProposal as member = %v, want success through active run", err)
			}
		})
	}
}

func TestEnvironmentSetupStartRunPreservesAdminGateForRestrictedExecutors(t *testing.T) {
	tasks := &stubTasks{
		profile:    &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor:   &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeKubernetes},
		workspace:  &taskmodels.Workspace{ID: "ws-1"},
		repository: &taskmodels.Repository{ID: "repo-1", WorkspaceID: "ws-1", DefaultBranch: "main"},
	}
	svc := newSetupTestService(&stubStore{}, tasks, Dependencies{})
	memberCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "member-1", Role: authn.RoleMember})
	if _, err := svc.StartRun(memberCtx, "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("StartRun as non-admin = %v, want forbidden", err)
	}
}

type requestChangesStore struct {
	*stubStore
	run *taskmodels.EnvironmentSetupRun
}

func (s *requestChangesStore) GetEnvironmentSetupRun(_ context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	if s.run != nil && s.run.ID == id {
		return s.run, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRunNotFound
}

type requestChangesQueue struct {
	calls int
	err   error
}

func (q *requestChangesQueue) QueueUserPrompt(context.Context, string, string, string, string, bool, []v1.MessageAttachment, map[string]interface{}, bool) error {
	q.calls++
	return q.err
}

func TestEnvironmentSetupRequestChangesWithoutActiveRunReturnsError(t *testing.T) {
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-1", ExecutorProfileID: "profile-1", RunID: "run-gone",
		Status: taskmodels.EnvironmentSetupRevisionProposed,
	}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	svc := newSetupTestService(&requestChangesStore{stubStore: &stubStore{revision: revision}}, tasks, Dependencies{})
	if err := svc.RequestChanges(context.Background(), "profile-1", revision.ID, "Use pnpm"); !errors.Is(err, ErrRunInactive) {
		t.Fatalf("RequestChanges without active run = %v, want ErrRunInactive", err)
	}
}

func TestEnvironmentSetupRequestChangesQueuesThroughMessageQueue(t *testing.T) {
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-1", ExecutorProfileID: "profile-1", RunID: "run-1",
		Status: taskmodels.EnvironmentSetupRevisionProposed,
	}
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", TaskID: "task-1", SessionID: "session-1", Status: taskmodels.EnvironmentSetupRunActive,
	}
	queue := &requestChangesQueue{}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	svc := newSetupTestService(&requestChangesStore{stubStore: &stubStore{revision: revision}, run: run}, tasks, Dependencies{
		PromptSender: queue,
	})
	if err := svc.RequestChanges(context.Background(), "profile-1", revision.ID, "Use pnpm"); err != nil {
		t.Fatalf("RequestChanges = %v", err)
	}
	if queue.calls != 1 {
		t.Fatalf("queue calls = %d, want 1", queue.calls)
	}
}

type snapshotTestStore struct {
	*stubStore
	check *taskmodels.EnvironmentSetupCheck
	run   *taskmodels.EnvironmentSetupRun
}

func (s *snapshotTestStore) GetLatestEnvironmentSetupCheck(context.Context, string) (*taskmodels.EnvironmentSetupCheck, error) {
	return s.check, nil
}
func (s *snapshotTestStore) GetActiveEnvironmentSetupRun(context.Context, string) (*taskmodels.EnvironmentSetupRun, error) {
	return s.run, nil
}
func (s *snapshotTestStore) GetLatestEnvironmentSetupRun(context.Context, string) (*taskmodels.EnvironmentSetupRun, error) {
	return s.latestRun, nil
}

type snapshotTestTasks struct {
	*stubTasks
	denied map[string]bool
	repos  []*taskmodels.TaskRepository
}

func (t *snapshotTestTasks) GetRepository(_ context.Context, id string) (*taskmodels.Repository, error) {
	if t.denied[id] {
		return nil, errors.New("forbidden")
	}
	return &taskmodels.Repository{ID: id, Name: id}, nil
}
func (t *snapshotTestTasks) GetTask(context.Context, string) (*taskmodels.Task, error) {
	return &taskmodels.Task{ID: "task-1", WorkspaceID: "ws-1", Repositories: t.repos}, nil
}
func (t *snapshotTestTasks) AuthorizeTaskWorkspaceScope(context.Context, string, string, authz.Scope) error {
	return nil
}

func TestEnvironmentSetupSnapshotHidesInaccessibleCheckStepsAndActiveRun(t *testing.T) {
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "rev-active", ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionActive,
		Repositories: []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-visible", BaseBranch: "main"}},
	}
	check := &taskmodels.EnvironmentSetupCheck{
		ID: "check-1", ExecutorProfileID: "profile-1", RevisionID: revision.ID,
		Kind: taskmodels.EnvironmentSetupCheckCandidate, Status: taskmodels.EnvironmentSetupCheckFailed,
		ErrorMessage: "repository check failed",
		Steps: []taskmodels.EnvironmentSetupCheckStep{
			{Name: "Shared tools", Kind: "shared", Status: taskmodels.EnvironmentSetupStepPassed, Command: "echo shared", Output: "shared-output"},
			{Name: "Repository check: visible", RepositoryID: "repo-visible", Kind: "check", Status: taskmodels.EnvironmentSetupStepPassed, Command: "pnpm test", Output: "visible-output"},
			{Name: "Repository check: secret", RepositoryID: "repo-hidden", Kind: "check", Status: taskmodels.EnvironmentSetupStepFailed, Command: "secret-command", Output: "secret-output"},
		},
	}
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1", TaskID: "task-1", Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &snapshotTestStore{stubStore: &stubStore{activeRevision: revision}, check: check, run: run}
	tasks := &snapshotTestTasks{
		stubTasks: &stubTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
			executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		},
		denied: map[string]bool{"repo-hidden": true},
		repos:  []*taskmodels.TaskRepository{{RepositoryID: "repo-visible"}, {RepositoryID: "repo-hidden"}},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})
	snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if snapshot.ActiveRun != nil {
		t.Fatalf("active run = %+v, want hidden when a task repository is inaccessible", snapshot.ActiveRun)
	}
	if snapshot.LatestCheck == nil {
		t.Fatal("latest check missing")
	}
	if len(snapshot.LatestCheck.Steps) != 2 {
		t.Fatalf("visible steps = %+v, want shared and visible repository steps", snapshot.LatestCheck.Steps)
	}
	for _, step := range snapshot.LatestCheck.Steps {
		if step.RepositoryID == "repo-hidden" || step.Command == "secret-command" || step.Output == "secret-output" {
			t.Fatalf("hidden repository step leaked: %+v", step)
		}
	}
}

func TestEnvironmentSetupSnapshotIncludesLatestFinishedRun(t *testing.T) {
	latestRun := &taskmodels.EnvironmentSetupRun{
		ID: "run-finished", ExecutorProfileID: "profile-1", WorkspaceID: "ws-1",
		TaskID: "task-1", Status: taskmodels.EnvironmentSetupRunFinished,
	}
	store := &snapshotTestStore{
		stubStore: &stubStore{latestRun: latestRun},
	}
	tasks := &snapshotTestTasks{
		stubTasks: &stubTasks{
			profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
			executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		},
		repos: []*taskmodels.TaskRepository{{RepositoryID: "repo-visible"}},
	}
	svc := newSetupTestService(store, tasks, Dependencies{})
	snapshot, err := svc.GetSnapshot(context.Background(), "profile-1")
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if snapshot.ActiveRun != nil {
		t.Fatalf("active run = %+v, want nil", snapshot.ActiveRun)
	}
	if snapshot.LatestRun == nil || snapshot.LatestRun.ID != latestRun.ID {
		t.Fatalf("latest run = %+v, want %s", snapshot.LatestRun, latestRun.ID)
	}
}
