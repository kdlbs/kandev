package environmentsetup

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type checkTestStore struct {
	Store
	mu          sync.Mutex
	check       *taskmodels.EnvironmentSetupCheck
	revision    *taskmodels.EnvironmentSetupRevision
	revisionErr error
	statuses    []taskmodels.EnvironmentSetupRevisionStatus
	activateErr error
	run         *taskmodels.EnvironmentSetupRun
	runUpdates  []taskmodels.EnvironmentSetupRunStatus
	liveSteps   [][]taskmodels.EnvironmentSetupCheckStep
}

func (s *checkTestStore) GetEnvironmentSetupCheck(_ context.Context, id string) (*taskmodels.EnvironmentSetupCheck, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.check == nil || s.check.ID != id {
		return nil, taskmodels.ErrEnvironmentSetupCheckNotFound
	}
	copy := *s.check
	return &copy, nil
}

func (s *checkTestStore) GetEnvironmentSetupRevision(_ context.Context, id string) (*taskmodels.EnvironmentSetupRevision, error) {
	if s.revisionErr != nil {
		return nil, s.revisionErr
	}
	if s.revision != nil && s.revision.ID == id {
		return s.revision, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRevisionNotFound
}

func (s *checkTestStore) GetActiveEnvironmentSetupRevision(context.Context, string) (*taskmodels.EnvironmentSetupRevision, error) {
	return nil, nil
}

func (s *checkTestStore) UpdateEnvironmentSetupCheck(_ context.Context, check *taskmodels.EnvironmentSetupCheck) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	copy := *check
	s.check = &copy
	if len(check.Steps) > 0 {
		s.liveSteps = append(s.liveSteps, append([]taskmodels.EnvironmentSetupCheckStep(nil), check.Steps...))
	}
	return nil
}

func (s *checkTestStore) TrimEnvironmentSetupChecks(context.Context, string) error { return nil }

func (s *checkTestStore) SetEnvironmentSetupCheckCleanupError(context.Context, string, string) error {
	return nil
}

func (s *checkTestStore) UpdateEnvironmentSetupRevisionStatus(_ context.Context, _ string, _ []taskmodels.EnvironmentSetupRevisionStatus, to taskmodels.EnvironmentSetupRevisionStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses = append(s.statuses, to)
	if s.revision != nil {
		s.revision.Status = to
	}
	return nil
}

func (s *checkTestStore) ActivateEnvironmentSetupRevision(context.Context, string, string, []taskmodels.EnvironmentSetupSecretBinding, *[]taskmodels.ProfileEnvVar) (*taskmodels.ExecutorProfile, *taskmodels.EnvironmentSetupRevision, error) {
	if s.activateErr != nil {
		return nil, nil, s.activateErr
	}
	return &taskmodels.ExecutorProfile{ID: "profile-1"}, s.revision, nil
}

func (s *checkTestStore) GetEnvironmentSetupRun(_ context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	if s.run != nil && s.run.ID == id {
		return s.run, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRunNotFound
}

func (s *checkTestStore) UpdateEnvironmentSetupRunStatus(_ context.Context, id string, status taskmodels.EnvironmentSetupRunStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runUpdates = append(s.runUpdates, status)
	if s.run != nil && s.run.ID == id {
		s.run.Status = status
	}
	return nil
}

type checkTestTasks struct {
	TaskGateway
	profile     *taskmodels.ExecutorProfile
	executor    *taskmodels.Executor
	createErr   error
	deleteOrder *[]string
	deleteCount int
	resetCount  int
}

func (t *checkTestTasks) GetExecutorProfile(context.Context, string) (*taskmodels.ExecutorProfile, error) {
	return t.profile, nil
}
func (t *checkTestTasks) GetExecutor(context.Context, string) (*taskmodels.Executor, error) {
	return t.executor, nil
}
func (t *checkTestTasks) GetRepository(context.Context, string) (*taskmodels.Repository, error) {
	return nil, errors.New("not used")
}
func (t *checkTestTasks) GetWorkspace(context.Context, string) (*taskmodels.Workspace, error) {
	return &taskmodels.Workspace{ID: "ws-1"}, nil
}
func (t *checkTestTasks) ListWorkspaces(context.Context) ([]*taskmodels.Workspace, error) {
	return []*taskmodels.Workspace{{ID: "ws-1"}}, nil
}
func (t *checkTestTasks) AuthorizeWorkspaceScope(context.Context, string, authz.Scope) error {
	return nil
}
func (t *checkTestTasks) AuthorizeTaskWorkspaceScope(context.Context, string, string, authz.Scope) error {
	return nil
}
func (t *checkTestTasks) CreateTask(context.Context, *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error) {
	if t.createErr != nil {
		return taskservice.CreateTaskResult{}, t.createErr
	}
	return taskservice.CreateTaskResult{Task: &taskmodels.Task{ID: "check-task-1"}}, nil
}
func (t *checkTestTasks) DeleteTaskWithLifecycle(context.Context, string) error {
	if t.deleteOrder != nil {
		*t.deleteOrder = append(*t.deleteOrder, "delete")
	}
	t.deleteCount++
	return nil
}
func (t *checkTestTasks) ResetTaskEnvironment(context.Context, string, taskservice.ResetOptions) error {
	t.resetCount++
	return nil
}

type recordingPromptSender struct {
	mu       sync.Mutex
	order    *[]string
	messages []string
	err      error
}

func (p *recordingPromptSender) QueueUserPrompt(_ context.Context, _, _, prompt, _ string, _ bool, _ []v1.MessageAttachment, _ map[string]interface{}, _ bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.order != nil {
		*p.order = append(*p.order, "queue")
	}
	p.messages = append(p.messages, prompt)
	return p.err
}

type publishedPrepareLauncher struct {
	bus          bus.EventBus
	sessionID    string
	launchErr    error
	progressStep *lifecycle.PrepareStep
	blockUntil   func()
}

func (l *publishedPrepareLauncher) LaunchSession(ctx context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	if l.launchErr != nil {
		return nil, l.launchErr
	}
	if l.progressStep != nil {
		step := *l.progressStep
		_ = l.bus.Publish(ctx, events.ExecutorPrepareProgress, bus.NewEvent(events.ExecutorPrepareProgress, "test", &lifecycle.PrepareProgressEventPayload{
			TaskID: req.TaskID, SessionID: l.sessionID, StepName: step.Name, StepKind: step.Kind,
			StepCommand: step.Command, StepIndex: 0, TotalSteps: 1, Status: string(step.Status), Output: step.Output,
			EnvironmentSetupKind: step.EnvironmentSetupKind, EnvironmentSetupRepositoryID: step.EnvironmentSetupRepositoryID,
		}))
	}
	if l.blockUntil != nil {
		go func() {
			l.blockUntil()
			_ = l.bus.Publish(context.Background(), events.ExecutorPrepareCompleted, bus.NewEvent(events.ExecutorPrepareCompleted, "test", &lifecycle.PrepareCompletedEventPayload{
				TaskID: req.TaskID, SessionID: l.sessionID, Success: true,
				Steps: []lifecycle.PrepareStep{{Name: "Shared tools", Kind: "environment_setup", EnvironmentSetupKind: lifecycle.EnvironmentSetupStepKindShared, Status: lifecycle.PrepareStepCompleted}},
			}))
		}()
		return &orchestrator.LaunchSessionResponse{SessionID: l.sessionID}, nil
	}
	_ = l.bus.Publish(ctx, events.ExecutorPrepareCompleted, bus.NewEvent(events.ExecutorPrepareCompleted, "test", &lifecycle.PrepareCompletedEventPayload{
		TaskID: req.TaskID, SessionID: l.sessionID, Success: true,
		Steps: []lifecycle.PrepareStep{{Name: "Shared tools", Kind: "environment_setup", EnvironmentSetupKind: lifecycle.EnvironmentSetupStepKindShared, Status: lifecycle.PrepareStepCompleted}},
	}))
	return &orchestrator.LaunchSessionResponse{SessionID: l.sessionID}, nil
}

func candidateCheck(id, revisionID string) *taskmodels.EnvironmentSetupCheck {
	return &taskmodels.EnvironmentSetupCheck{
		ID: id, ExecutorProfileID: "profile-1", RevisionID: revisionID,
		Kind: taskmodels.EnvironmentSetupCheckCandidate, Status: taskmodels.EnvironmentSetupCheckRunning,
		Steps: []taskmodels.EnvironmentSetupCheckStep{},
	}
}

func candidateRevision(id string) *taskmodels.EnvironmentSetupRevision {
	return &taskmodels.EnvironmentSetupRevision{
		ID: id, ExecutorProfileID: "profile-1", Status: taskmodels.EnvironmentSetupRevisionChecking,
		Repositories: []taskmodels.EnvironmentSetupRepository{{RepositoryID: "repo-1", BaseBranch: "main"}},
	}
}

func newCheckTestService(store Store, tasks TaskGateway) *Service {
	return NewService(Dependencies{
		Store: store, Tasks: tasks, Logger: logger.Default(),
	})
}

func TestRunCandidateCheckProfileFailureFailsRevision(t *testing.T) {
	store := &checkTestStore{check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1")}
	tasks := &checkTestTasks{}
	svc := newCheckTestService(store, tasks)
	svc.runCandidateCheck(context.Background(), "check-1", "rev-1", "profile-1")
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed {
		t.Fatalf("check status = %q, want failed", store.check.Status)
	}
	if store.revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("revision status = %q, want failed", store.revision.Status)
	}
}

func TestRunCandidateCheckExecutorFailureFailsRevision(t *testing.T) {
	store := &checkTestStore{check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1")}
	tasks := &checkTestTasks{profile: &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"}}
	svc := newCheckTestService(store, tasks)
	svc.runCandidateCheck(context.Background(), "check-1", "rev-1", "profile-1")
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed || store.revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("check/revision = %q/%q, want failed/failed", store.check.Status, store.revision.Status)
	}
}

func TestRunCheckCandidateMissingRevisionFailsCheck(t *testing.T) {
	store := &checkTestStore{check: candidateCheck("check-1", "missing")}
	svc := newCheckTestService(store, &checkTestTasks{})
	svc.runCheck(context.Background(), "check-1", &taskmodels.ExecutorProfile{ID: "profile-1"}, &taskmodels.Executor{ID: "exec-1"})
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed {
		t.Fatalf("check status = %q, want failed", store.check.Status)
	}
}

func TestRunCheckCandidateCreateTaskFailureFailsRevision(t *testing.T) {
	store := &checkTestStore{check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1")}
	tasks := &checkTestTasks{
		profile:   &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor:  &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		createErr: errors.New("workspace unavailable"),
	}
	svc := newCheckTestService(store, tasks)
	svc.runCheck(context.Background(), "check-1", tasks.profile, tasks.executor)
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed || store.revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("check/revision = %q/%q, want failed/failed", store.check.Status, store.revision.Status)
	}
}

func TestRunCheckCandidatePrepareFailureCleansBeforeQueueing(t *testing.T) {
	order := []string{}
	store := &checkTestStore{
		check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1"),
		run: &taskmodels.EnvironmentSetupRun{ID: "run-1", TaskID: "setup-task", SessionID: "setup-session", Status: taskmodels.EnvironmentSetupRunActive},
	}
	store.revision.RunID = "run-1"
	tasks := &checkTestTasks{
		profile:     &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor:    &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		deleteOrder: &order,
	}
	sender := &recordingPromptSender{order: &order}
	eventBus := bus.NewMemoryEventBus(logger.Default())
	svc := NewService(Dependencies{
		Store: store, Tasks: tasks, Logger: logger.Default(),
		EventBus: eventBus, PromptSender: sender,
		Launcher: &publishedPrepareLauncher{bus: eventBus, launchErr: errors.New("no sandbox")},
	})
	svc.runCheck(context.Background(), "check-1", tasks.profile, tasks.executor)
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed || store.revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("check/revision = %q/%q, want failed/failed", store.check.Status, store.revision.Status)
	}
	if tasks.deleteCount != 1 || len(sender.messages) != 1 {
		t.Fatalf("delete count = %d, queued messages = %d, want 1/1", tasks.deleteCount, len(sender.messages))
	}
	if len(order) != 2 || order[0] != "delete" || order[1] != "queue" {
		t.Fatalf("cleanup/notify order = %v, want delete before queue", order)
	}
}

func TestRunCheckCandidateActivationFailureCleansAndNotifies(t *testing.T) {
	order := []string{}
	store := &checkTestStore{
		check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1"),
		activateErr: errors.New("activation failed"),
		run:         &taskmodels.EnvironmentSetupRun{ID: "run-1", TaskID: "setup-task", SessionID: "setup-session", Status: taskmodels.EnvironmentSetupRunActive},
	}
	store.revision.RunID = "run-1"
	tasks := &checkTestTasks{
		profile:     &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor:    &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		deleteOrder: &order,
	}
	sender := &recordingPromptSender{order: &order}
	eventBus := bus.NewMemoryEventBus(logger.Default())
	svc := NewService(Dependencies{
		Store: store, Tasks: tasks, Logger: logger.Default(),
		EventBus: eventBus, PromptSender: sender,
		Launcher: &publishedPrepareLauncher{bus: eventBus, sessionID: "check-session"},
	})
	svc.runCheck(context.Background(), "check-1", tasks.profile, tasks.executor)
	if store.check.Status != taskmodels.EnvironmentSetupCheckFailed || store.revision.Status != taskmodels.EnvironmentSetupRevisionFailed {
		t.Fatalf("check/revision = %q/%q, want failed/failed", store.check.Status, store.revision.Status)
	}
	if tasks.deleteCount != 1 || len(sender.messages) != 1 {
		t.Fatalf("delete count = %d, queued messages = %d, want 1/1", tasks.deleteCount, len(sender.messages))
	}
	if len(order) != 2 || order[0] != "delete" || order[1] != "queue" {
		t.Fatalf("cleanup/notify order = %v, want delete before queue", order)
	}
}

func TestRunCheckPublishesLivePreparationProgress(t *testing.T) {
	store := &checkTestStore{check: candidateCheck("check-1", "rev-1"), revision: candidateRevision("rev-1")}
	tasks := &checkTestTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	eventBus := bus.NewMemoryEventBus(logger.Default())
	launcher := &publishedPrepareLauncher{
		bus: eventBus, sessionID: "check-session",
		progressStep: &lifecycle.PrepareStep{
			Name: "Shared tools", Kind: "environment_setup",
			EnvironmentSetupKind: lifecycle.EnvironmentSetupStepKindShared,
			Command:              "echo live", Status: lifecycle.PrepareStepRunning, Output: "partial",
		},
	}
	launcher.blockUntil = func() {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			store.mu.Lock()
			seen := false
			for _, steps := range store.liveSteps {
				for _, step := range steps {
					if step.Status == taskmodels.EnvironmentSetupStepRunning &&
						step.Output == "partial" &&
						step.Kind == "shared" {
						seen = true
					}
				}
			}
			store.mu.Unlock()
			if seen {
				return
			}
			time.Sleep(time.Millisecond)
		}
	}
	svc := NewService(Dependencies{
		Store: store, Tasks: tasks, Logger: logger.Default(),
		EventBus: eventBus, Launcher: launcher,
	})
	svc.runCheck(context.Background(), "check-1", tasks.profile, tasks.executor)
	foundLive := false
	for _, steps := range store.liveSteps {
		for _, step := range steps {
			if step.Status == taskmodels.EnvironmentSetupStepRunning &&
				step.Output == "partial" &&
				step.Kind == "shared" {
				foundLive = true
			}
		}
	}
	if !foundLive {
		t.Fatalf("store never observed running preparation progress: %+v", store.liveSteps)
	}
	if store.check.Status != taskmodels.EnvironmentSetupCheckPassed {
		t.Fatalf("final check status = %q, want passed", store.check.Status)
	}
}

func TestTranslatePreparationStepsKeepsPrepareFailureAsWarning(t *testing.T) {
	steps := translatePreparationSteps([]lifecycle.PrepareStep{{
		Name: "Running prepare script", Kind: lifecycle.PrepareStepKindPrepareScript,
		Status: lifecycle.PrepareStepCompleted, Warning: "Prepare script failed; required steps completed",
		WarningDetail: "npm install failed",
	}})
	if len(steps) != 1 || steps[0].Status != taskmodels.EnvironmentSetupStepPassed {
		t.Fatalf("translated prepare steps = %+v, want a passing check with a prepare warning", steps)
	}
	if steps[0].Error == "" || steps[0].Output != "npm install failed" {
		t.Fatalf("translated prepare warning = %+v", steps[0])
	}
}

func TestPrepareScriptCheckFailureReturnsWarningOutputToSourceSession(t *testing.T) {
	svc, _, taskID, sessionID := ordinaryTaskSetupReadFixture()
	sender := &recordingPromptSender{}
	svc.promptSender = sender
	revision := &taskmodels.EnvironmentSetupRevision{
		ID: "revision-1", ExecutorProfileID: "remote-profile",
		SourceTaskID: taskID, SourceSessionID: sessionID,
	}
	svc.notifyCheckFailure(context.Background(), candidateCheck("check-1", revision.ID), revision,
		"proposed prepare script failed during the clean check", []taskmodels.EnvironmentSetupCheckStep{{
			Name: "Running prepare script", Status: taskmodels.EnvironmentSetupStepPassed,
			Error: "Prepare script failed; required steps completed", Output: "npm install failed",
		}})
	if len(sender.messages) != 1 || !strings.Contains(sender.messages[0], "npm install failed") {
		t.Fatalf("source session messages = %q; want prepare script output", sender.messages)
	}
}
