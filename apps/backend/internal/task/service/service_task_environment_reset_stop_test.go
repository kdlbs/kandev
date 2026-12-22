package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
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
	svc.executors = &stubExecutors{runningByTaskID: []*models.ExecutorRunning{
		{SessionID: "sess-1", AgentExecutionID: "exec-1"},
	}}
	return svc, repo, destroyer, stopper
}

func TestResetTaskEnvironmentStopsIdleExecutionsBeforeTeardown(t *testing.T) {
	svc, repo, destroyer, stopper := newResetStopFixture(t, nil)

	if err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{}); err != nil {
		t.Fatalf("reset: %v", err)
	}
	if fmt.Sprint(stopper.owners) != "[sess-1/exec-1]" || fmt.Sprint(stopper.stopped) != "[exec-1]" {
		t.Fatalf("owned stops = %v, stopped = %v; want sess-1/exec-1 owned and stopped", stopper.owners, stopper.stopped)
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
