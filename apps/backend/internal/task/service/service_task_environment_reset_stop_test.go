package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// resetOrderStopper records owned stops and how much teardown had run when
// each execution was stopped.
type resetOrderStopper struct {
	stubStopper
	destroyer         *stubDestroyer
	owners            []string
	stopped           []string
	worktreesAtStop   int
	stopExecutionFail error
}

func (s *resetOrderStopper) RegisterExecutionStopOwner(sessionID, executionID string, _ bool) {
	s.owners = append(s.owners, sessionID+"/"+executionID)
}

func (s *resetOrderStopper) StopExecution(_ context.Context, executionID, _ string, _ bool) error {
	s.stopped = append(s.stopped, executionID)
	s.worktreesAtStop = len(s.destroyer.worktreeCalls)
	return s.stopExecutionFail
}

// stubEnvironmentSessions lists sessions by task and by bound environment.
type stubEnvironmentSessions struct {
	repository.SessionRepository
	sessions []*models.TaskSession
	envErr   error
}

func (s *stubEnvironmentSessions) ListTaskSessions(_ context.Context, taskID string) ([]*models.TaskSession, error) {
	var out []*models.TaskSession
	for _, session := range s.sessions {
		if session.TaskID == taskID {
			out = append(out, session)
		}
	}
	return out, nil
}

func (s *stubEnvironmentSessions) ListTaskSessionsByTaskEnvironment(_ context.Context, envID string) ([]*models.TaskSession, error) {
	if s.envErr != nil {
		return nil, s.envErr
	}
	var out []*models.TaskSession
	for _, session := range s.sessions {
		if session.TaskEnvironmentID == envID {
			out = append(out, session)
		}
	}
	return out, nil
}

// stubSessionExecutors has one running execution, named after it, per session.
type stubSessionExecutors struct {
	repository.ExecutorRepository
	idle map[string]bool
}

func (s *stubSessionExecutors) GetExecutorRunningBySessionID(_ context.Context, sessionID string) (*models.ExecutorRunning, error) {
	if s.idle[sessionID] {
		return nil, models.ErrExecutorRunningNotFound
	}
	return &models.ExecutorRunning{SessionID: sessionID, AgentExecutionID: "exec-" + sessionID}, nil
}

func waitingSession(id, taskID, envID string) *models.TaskSession {
	return &models.TaskSession{
		ID: id, TaskID: taskID, TaskEnvironmentID: envID, State: models.TaskSessionStateWaitingForInput,
	}
}

func newResetStopFixture(t *testing.T, stopErr error) (*Service, *stubEnvRepo, *stubDestroyer, *resetOrderStopper) {
	t.Helper()
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1",
		Repos: []*models.TaskEnvironmentRepo{{WorktreeID: "wt-1"}},
	}, resetJobID: "reset-job-1"}
	destroyer := &stubDestroyer{}
	stopper := &resetOrderStopper{destroyer: destroyer, stopExecutionFail: stopErr}
	svc := newResetTestService(t, repo)
	svc.SetSessionRunningChecker(&stubRunningChecker{running: false})
	svc.SetEnvironmentDestroyer(destroyer)
	svc.executionStopper = stopper
	svc.sessions = &stubEnvironmentSessions{sessions: []*models.TaskSession{waitingSession("1", "task-1", "env-1")}}
	svc.executors = &stubSessionExecutors{}
	return svc, repo, destroyer, stopper
}

func TestResetTaskEnvironmentStopsIdleExecutionsBeforeTeardown(t *testing.T) {
	svc, repo, destroyer, stopper := newResetStopFixture(t, nil)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if fmt.Sprint(stopper.owners) != "[1/exec-1]" || fmt.Sprint(stopper.stopped) != "[exec-1]" {
		t.Fatalf("owned stops = %v, stopped = %v; want 1/exec-1 owned and stopped", stopper.owners, stopper.stopped)
	}
	if stopper.worktreesAtStop != 0 || len(destroyer.worktreeCalls) != 1 || !repo.deleted {
		t.Fatalf("worktrees at stop = %d, after = %v, row deleted = %v; want stop before teardown",
			stopper.worktreesAtStop, destroyer.worktreeCalls, repo.deleted)
	}
}

func TestResetTaskEnvironmentKeepsEnvironmentWhenAnExecutionCannotStop(t *testing.T) {
	svc, repo, destroyer, _ := newResetStopFixture(t, errors.New("agent did not exit"))

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err == nil {
		t.Fatal("reset succeeded; want the failed stop reported")
	}
	if len(destroyer.worktreeCalls) != 0 || repo.deleted || repo.resetReleased != models.TaskResourceCleanupStateFailed {
		t.Fatalf("worktrees = %v, row deleted = %v, barrier = %q; want environment kept and reset failed",
			destroyer.worktreeCalls, repo.deleted, repo.resetReleased)
	}
}

func TestResetTaskEnvironmentStopsTheSessionsOfTheEnvironment(t *testing.T) {
	svc, repo, _, stopper := newResetStopFixture(t, nil)
	svc.sessions = &stubEnvironmentSessions{sessions: []*models.TaskSession{
		waitingSession("own", "task-1", "env-1"),
		waitingSession("unbound", "task-1", ""),
		waitingSession("elsewhere", "task-1", "env-2"),
		waitingSession("inherited", "task-child", "env-1"),
		waitingSession("exited", "task-child", "env-1"),
	}}
	svc.executors = &stubSessionExecutors{idle: map[string]bool{"exited": true}}

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := fmt.Sprint(stopper.stopped); got != "[exec-own exec-unbound exec-inherited]" || !repo.deleted {
		t.Fatalf("stopped = %s, row deleted = %v; want every session of env-1 and no other", got, repo.deleted)
	}
}

func TestResetTaskEnvironmentIgnoresARunningSessionInAnotherEnvironment(t *testing.T) {
	svc, repo, _, stopper := newResetStopFixture(t, nil)
	elsewhere := waitingSession("elsewhere", "task-1", "env-2")
	elsewhere.State = models.TaskSessionStateRunning
	svc.sessions = &stubEnvironmentSessions{sessions: []*models.TaskSession{
		waitingSession("own", "task-1", "env-1"), elsewhere,
	}}
	svc.SetSessionRunningChecker(nil)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if got := fmt.Sprint(stopper.stopped); got != "[exec-own]" || !repo.deleted {
		t.Fatalf("stopped = %s, row deleted = %v; want only env-1 reset", got, repo.deleted)
	}
}

func TestResetTaskEnvironmentRefusesWhileASessionOfTheEnvironmentRuns(t *testing.T) {
	inherited := waitingSession("inherited", "task-child", "env-1")
	inherited.State = models.TaskSessionStateRunning
	own := waitingSession("own", "task-1", "env-1")
	own.State = models.TaskSessionStateStarting
	cases := []struct {
		name     string
		sessions *stubEnvironmentSessions
		want     error
	}{
		{"own starting", &stubEnvironmentSessions{sessions: []*models.TaskSession{own}}, ErrSessionRunning},
		{"inherited running", &stubEnvironmentSessions{sessions: []*models.TaskSession{inherited}}, ErrSessionRunning},
		{"unreadable", &stubEnvironmentSessions{envErr: errors.New("db locked")}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, repo, destroyer, stopper := newResetStopFixture(t, nil)
			svc.sessions = tc.sessions
			svc.SetSessionRunningChecker(nil)

			err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{})
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("reset error = %v, want %v", err, tc.want)
			}
			if len(stopper.stopped) != 0 || len(destroyer.worktreeCalls) != 0 || repo.deleted {
				t.Fatalf("stopped = %v, worktrees = %v, row deleted = %v; want nothing changed",
					stopper.stopped, destroyer.worktreeCalls, repo.deleted)
			}
		})
	}
}

func TestSessionEnvironmentRemovedOnlyWhenTheBoundRowIsGone(t *testing.T) {
	ctx := context.Background()
	notFound := fmt.Errorf("%w: env-1", repoerrors.ErrTaskEnvironmentNotFound)
	cases := []struct {
		name    string
		repo    *stubEnvRepo
		boundTo string
		want    bool
		wantErr bool
	}{
		{name: "row deleted by reset", repo: &stubEnvRepo{getErr: notFound}, boundTo: "env-1", want: true},
		{name: "row present", repo: &stubEnvRepo{env: &models.TaskEnvironment{ID: "env-1"}}, boundTo: "env-1"},
		{name: "never bound", repo: &stubEnvRepo{getErr: notFound}},
		{name: "lookup failed", repo: &stubEnvRepo{getErr: errors.New("database locked")}, boundTo: "env-1", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := newResetTestService(t, tc.repo)
			got, err := svc.SessionEnvironmentRemoved(ctx, &models.TaskSession{TaskEnvironmentID: tc.boundTo})
			if got != tc.want || (err != nil) != tc.wantErr {
				t.Fatalf("removed = %v, err = %v; want %v, error %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
