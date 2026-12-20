package executor

import (
	"context"
	"errors"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	"testing"
)

func TestResumeCleanupAdmissionRollbackFailureRemainsVisible(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	cleanupAdmissionErr := lifecycle.ErrTaskCleanupActive
	rollbackErr := errors.New("resume rollback persistence failed")
	agentManager := &mockAgentManager{
		launchAgentFunc: func(context.Context, *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			return nil, cleanupAdmissionErr
		},
	}
	exec := newTestExecutor(t, agentManager, repo)
	exec.SetOnResumeFailureRollback(func(context.Context, ResumeFailureRollbackRequest) (bool, error) {
		return false, rollbackErr
	})

	_, err := exec.ResumeSession(context.Background(), repo.sessions["sess-1"], true)
	if !errors.Is(err, rollbackErr) {
		t.Fatalf("ResumeSession error = %v, want rollback failure", err)
	}
	if errors.Is(err, ErrTaskArchived) {
		t.Fatalf("ResumeSession error = %v, rollback failure must not be hidden as an archived conflict", err)
	}
	if current := repo.sessions["sess-1"]; current.State != models.TaskSessionStateStarting {
		t.Fatalf("session state after failed rollback = %s, want STARTING", current.State)
	}
}
