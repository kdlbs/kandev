package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// sequencedRunningChecker answers each running check from its list in order.
type sequencedRunningChecker struct {
	answers []bool
	calls   int
}

func (s *sequencedRunningChecker) IsAnySessionRunningInEnvironment(context.Context, *models.TaskEnvironment) (bool, error) {
	answer := s.answers[min(s.calls, len(s.answers)-1)]
	s.calls++
	return answer, nil
}

func TestResetTaskEnvironmentBacksOffWhenASessionStartsBeforeTheClaim(t *testing.T) {
	repo := &stubEnvRepo{env: &models.TaskEnvironment{
		ID: "env-1", TaskID: "task-1", ContainerID: "container-abc",
	}, resetJobID: "reset-job"}
	destroyer := &stubDestroyer{}
	svc := newResetTestService(t, repo)
	svc.SetSessionRunningChecker(&sequencedRunningChecker{answers: []bool{false, true}})
	svc.SetEnvironmentDestroyer(destroyer)

	err := svc.ResetTaskEnvironment(context.Background(), "task-1", ResetOptions{})

	if !errors.Is(err, ErrSessionRunning) {
		t.Fatalf("ResetTaskEnvironment() error = %v, want ErrSessionRunning", err)
	}
	if repo.deleted || len(destroyer.containerCalls) != 0 {
		t.Fatalf("reset tore down a starting session: deleted=%v containers=%v", repo.deleted, destroyer.containerCalls)
	}
	if repo.resetReleased != models.TaskResourceCleanupStateCancelled {
		t.Fatalf("reset claim released as %q, want cancelled", repo.resetReleased)
	}
}
