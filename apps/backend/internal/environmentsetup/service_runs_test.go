package environmentsetup

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/orchestrator"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type finishRunStore struct {
	*stubStore
	run     *taskmodels.EnvironmentSetupRun
	updates []taskmodels.EnvironmentSetupRunStatus
}

func (s *finishRunStore) GetEnvironmentSetupRun(_ context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	if s.run != nil && s.run.ID == id {
		return s.run, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRunNotFound
}
func (s *finishRunStore) UpdateEnvironmentSetupRunStatus(_ context.Context, _ string, status taskmodels.EnvironmentSetupRunStatus) error {
	s.updates = append(s.updates, status)
	s.run.Status = status
	return nil
}

type stubSessionStopper struct {
	stopped []string
	err     error
}

func (s *stubSessionStopper) StopSessionSynchronously(_ context.Context, sessionID, _ string, _ bool) error {
	s.stopped = append(s.stopped, sessionID)
	return s.err
}

func TestEnvironmentSetupActivationFinishesRunAndKeepsSetupTask(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", TaskID: "setup-task", SessionID: "setup-session",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &finishRunStore{stubStore: &stubStore{}, run: run}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	stopper := &stubSessionStopper{}
	svc := newSetupTestService(store, tasks, Dependencies{SessionStopper: stopper})
	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave: %v", err)
	}
	if run.Status != taskmodels.EnvironmentSetupRunFinished || len(store.updates) != 1 || store.updates[0] != taskmodels.EnvironmentSetupRunFinished {
		t.Fatalf("run status = %q updates = %v, want finished", run.Status, store.updates)
	}
	if len(stopper.stopped) != 1 || stopper.stopped[0] != "setup-session" {
		t.Fatalf("stopped sessions = %v, want setup-session", stopper.stopped)
	}
	if tasks.resetCount != 1 {
		t.Fatalf("environment resets = %d, want 1", tasks.resetCount)
	}
	if tasks.deleteCount != 0 {
		t.Fatalf("setup task deletes = %d, want 0 (task and conversation stay)", tasks.deleteCount)
	}
}

func TestEnvironmentSetupActivationAllowsMissingSetupEnvironment(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", TaskID: "setup-task", SessionID: "setup-session",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &finishRunStore{stubStore: &stubStore{}, run: run}
	tasks := &stubTasks{resetErr: taskservice.ErrNoEnvironment}
	svc := newSetupTestService(store, tasks, Dependencies{SessionStopper: &stubSessionStopper{}})
	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave without environment: %v", err)
	}
	if run.Status != taskmodels.EnvironmentSetupRunFinished || tasks.resetCount != 1 {
		t.Fatalf("run status = %q resets = %d, want finished/1", run.Status, tasks.resetCount)
	}
}

func TestEnvironmentSetupManualRevisionRejectedWhileRunActive(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", TaskID: "setup-task",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	store := &stubStore{run: run}
	svc := newSetupTestService(store, tasks, Dependencies{})
	if _, err := svc.CreateManualRevision(context.Background(), "profile-1", RevisionInput{
		SharedScript: "echo manual",
	}); !errors.Is(err, ErrRunActiveManualEdit) {
		t.Fatalf("CreateManualRevision error = %v, want ErrRunActiveManualEdit", err)
	}
	if _, err := svc.CreateManualRevisionFromSource(context.Background(), "profile-1", "rev-source"); !errors.Is(err, ErrRunActiveManualEdit) {
		t.Fatalf("CreateManualRevisionFromSource error = %v, want ErrRunActiveManualEdit", err)
	}
}

type runLaunchTestStore struct {
	*stubStore
	mu            sync.Mutex
	activeRun     *taskmodels.EnvironmentSetupRun
	statusUpdates []taskmodels.EnvironmentSetupRunStatus
}

func (s *runLaunchTestStore) GetActiveEnvironmentSetupRun(_ context.Context, profileID string) (*taskmodels.EnvironmentSetupRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun != nil &&
		(s.activeRun.Status == taskmodels.EnvironmentSetupRunStarting || s.activeRun.Status == taskmodels.EnvironmentSetupRunActive) &&
		s.activeRun.ExecutorProfileID == profileID {
		copy := *s.activeRun
		return &copy, nil
	}
	return nil, nil
}

func (s *runLaunchTestStore) ListStartingEnvironmentSetupRuns(context.Context) ([]*taskmodels.EnvironmentSetupRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == nil || s.activeRun.Status != taskmodels.EnvironmentSetupRunStarting {
		return nil, nil
	}
	return []*taskmodels.EnvironmentSetupRun{{
		ID: s.activeRun.ID, ExecutorProfileID: s.activeRun.ExecutorProfileID, TaskID: s.activeRun.TaskID,
		Status: s.activeRun.Status,
	}}, nil
}

func (s *runLaunchTestStore) CreateEnvironmentSetupRun(_ context.Context, run *taskmodels.EnvironmentSetupRun) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if run.ID == "" {
		run.ID = "run-created"
	}
	copy := *run
	s.activeRun = &copy
	return nil
}

func (s *runLaunchTestStore) GetEnvironmentSetupRun(_ context.Context, id string) (*taskmodels.EnvironmentSetupRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun != nil && s.activeRun.ID == id {
		copy := *s.activeRun
		return &copy, nil
	}
	return nil, taskmodels.ErrEnvironmentSetupRunNotFound
}

func (s *runLaunchTestStore) SetEnvironmentSetupRunSession(_ context.Context, runID, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == nil || s.activeRun.ID != runID {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.activeRun.SessionID = sessionID
	s.activeRun.Status = taskmodels.EnvironmentSetupRunActive
	return nil
}

func (s *runLaunchTestStore) UpdateEnvironmentSetupRunStatus(_ context.Context, id string, status taskmodels.EnvironmentSetupRunStatus) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statusUpdates = append(s.statusUpdates, status)
	if s.activeRun != nil && s.activeRun.ID == id {
		s.activeRun.Status = status
	}
	return nil
}

func (s *runLaunchTestStore) SetEnvironmentSetupRunLaunchError(_ context.Context, id, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == nil || s.activeRun.ID != id || s.activeRun.Status != taskmodels.EnvironmentSetupRunStarting {
		return taskmodels.ErrEnvironmentSetupRunNotStarting
	}
	s.activeRun.Status = taskmodels.EnvironmentSetupRunFailed
	s.activeRun.LaunchError = message
	return nil
}

func (s *runLaunchTestStore) SetEnvironmentSetupRunCleanupError(_ context.Context, id, message string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == nil || s.activeRun.ID != id {
		return taskmodels.ErrEnvironmentSetupRunNotFound
	}
	s.activeRun.CleanupError = message
	return nil
}

func (s *runLaunchTestStore) snapshot() *taskmodels.EnvironmentSetupRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeRun == nil {
		return nil
	}
	copy := *s.activeRun
	return &copy
}

func (s *runLaunchTestStore) updates() []taskmodels.EnvironmentSetupRunStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]taskmodels.EnvironmentSetupRunStatus(nil), s.statusUpdates...)
}

type runLaunchTestTasks struct {
	*stubTasks
}

func (t *runLaunchTestTasks) CreateTask(_ context.Context, req *taskservice.CreateTaskRequest) (taskservice.CreateTaskResult, error) {
	return taskservice.CreateTaskResult{
		Task: &taskmodels.Task{ID: "setup-task", WorkspaceID: req.WorkspaceID},
	}, nil
}

type launchSessionFunc func(ctx context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error)

func (f launchSessionFunc) LaunchSession(ctx context.Context, req *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
	return f(ctx, req)
}

func newRunLaunchTestService(store *runLaunchTestStore, launcher SessionLauncher, timeout time.Duration) (*Service, *runLaunchTestTasks) {
	tasks := &runLaunchTestTasks{stubTasks: &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1", Name: "Sprites"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
		repository: &taskmodels.Repository{
			ID: "repo-1", WorkspaceID: "ws-1", DefaultBranch: "main",
		},
	}}
	svc := newSetupTestService(store, tasks, Dependencies{
		Launcher: launcher,
		AgentProfiles: &stubAgents{profiles: map[string]*models.AgentProfile{
			"agent-1": {ID: "agent-1", AgentID: "claude", Name: "Claude", Enabled: true},
		}},
		AgentValidator:     &stubValidator{},
		PreparationTimeout: timeout,
	})
	return svc, tasks
}

func TestEnvironmentSetupLaunchSurvivesRequestCancellationAfterRunCreation(t *testing.T) {
	store := &runLaunchTestStore{stubStore: &stubStore{}}
	started := make(chan struct{})
	release := make(chan struct{})
	launchContextErr := make(chan error, 1)
	var releaseOnce sync.Once
	releaseLaunch := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseLaunch)
	launcher := launchSessionFunc(func(ctx context.Context, _ *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(started)
		<-release
		launchContextErr <- ctx.Err()
		return &orchestrator.LaunchSessionResponse{SessionID: "setup-session-1"}, nil
	})
	svc, _ := newRunLaunchTestService(store, launcher, time.Minute)

	reqCtx, cancelReq := context.WithCancel(context.Background())
	type startResult struct {
		view *RunView
		err  error
	}
	done := make(chan startResult, 1)
	go func() {
		view, err := svc.StartRun(reqCtx, "profile-1", &StartRunRequest{
			Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
			AgentProfileID: "agent-1",
		})
		done <- startResult{view: view, err: err}
	}()

	<-started
	var result startResult
	select {
	case result = <-done:
	case <-time.After(250 * time.Millisecond):
		releaseLaunch()
		t.Fatal("StartRun waited for remote session launch")
	}
	if result.err != nil {
		t.Fatalf("StartRun: %v", result.err)
	}
	if result.view == nil || result.view.Status != taskmodels.EnvironmentSetupRunStatus("starting") || result.view.SessionID != "" {
		t.Fatalf("StartRun view = %+v, want starting without a session", result.view)
	}
	if run := store.snapshot(); run == nil || run.Status != taskmodels.EnvironmentSetupRunStatus("starting") || run.SessionID != "" {
		t.Fatalf("stored run = %+v, want starting without a session", run)
	}

	cancelReq()
	releaseLaunch()
	if err := <-launchContextErr; err != nil {
		t.Fatalf("launch context was canceled with the request: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		run := store.snapshot()
		if run != nil && run.Status == taskmodels.EnvironmentSetupRunActive && run.SessionID == "setup-session-1" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("stored run = %+v, want active with session", store.snapshot())
}

func TestEnvironmentSetupCancelRunCancelsInFlightLaunch(t *testing.T) {
	store := &runLaunchTestStore{stubStore: &stubStore{}}
	started := make(chan struct{})
	launchReturned := make(chan struct{})
	launcher := launchSessionFunc(func(ctx context.Context, _ *orchestrator.LaunchSessionRequest) (*orchestrator.LaunchSessionResponse, error) {
		close(started)
		<-ctx.Done()
		close(launchReturned)
		return nil, ctx.Err()
	})
	svc, tasks := newRunLaunchTestService(store, launcher, time.Minute)

	view, err := svc.StartRun(context.Background(), "profile-1", &StartRunRequest{
		Repositories:   []RunRepositoryInput{{RepositoryID: "repo-1"}},
		AgentProfileID: "agent-1",
	})
	if err != nil || view == nil || view.Status != taskmodels.EnvironmentSetupRunStatus("starting") {
		t.Fatalf("StartRun = %+v, %v, want starting", view, err)
	}
	<-started
	if err := svc.CancelRun(context.Background(), "profile-1", view.ID); err != nil {
		t.Fatalf("CancelRun: %v", err)
	}
	select {
	case <-launchReturned:
	case <-time.After(2 * time.Second):
		t.Fatal("launch worker did not return after CancelRun canceled it")
	}
	after := store.snapshot()
	if after.Status != taskmodels.EnvironmentSetupRunCancelled {
		t.Fatalf("run status = %q, want cancelled", after.Status)
	}
	if after.SessionID != "" {
		t.Fatalf("cancelled launch stored session %q", after.SessionID)
	}
	if tasks.deleteCount != 1 {
		t.Fatalf("setup task deletes = %d, want 1", tasks.deleteCount)
	}
	if updates := store.updates(); len(updates) != 1 || updates[0] != taskmodels.EnvironmentSetupRunCancelled {
		t.Fatalf("run status updates = %v, want one cancelled update", updates)
	}
}

type stubSessionCompleter struct {
	stopped   []string
	completed []string
}

func (s *stubSessionCompleter) StopSessionSynchronously(_ context.Context, sessionID, _ string, _ bool) error {
	s.stopped = append(s.stopped, sessionID)
	return nil
}

func (s *stubSessionCompleter) CompleteSessionSynchronously(_ context.Context, sessionID, _ string, _ bool) error {
	s.completed = append(s.completed, sessionID)
	return nil
}

func TestEnvironmentSetupActivationCompletesFinishedSetupSession(t *testing.T) {
	run := &taskmodels.EnvironmentSetupRun{
		ID: "run-1", ExecutorProfileID: "profile-1", TaskID: "setup-task", SessionID: "setup-session",
		Status: taskmodels.EnvironmentSetupRunActive,
	}
	store := &finishRunStore{stubStore: &stubStore{}, run: run}
	tasks := &stubTasks{
		profile:  &taskmodels.ExecutorProfile{ID: "profile-1", ExecutorID: "exec-1"},
		executor: &taskmodels.Executor{ID: "exec-1", Type: taskmodels.ExecutorTypeMockRemote},
	}
	completer := &stubSessionCompleter{}
	svc := newSetupTestService(store, tasks, Dependencies{SessionStopper: completer})
	if err := svc.finishSetupRunOnSave(context.Background(), run.ID); err != nil {
		t.Fatalf("finishSetupRunOnSave: %v", err)
	}
	if len(completer.completed) != 1 || completer.completed[0] != "setup-session" {
		t.Fatalf("completed sessions = %v, want setup-session", completer.completed)
	}
	if len(completer.stopped) != 0 {
		t.Fatalf("stopped sessions = %v, want none", completer.stopped)
	}
}
