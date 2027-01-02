package executor

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestLaunchPreparedSessionRequiresExecutorActorUserID(t *testing.T) {
	repo := newMockRepository()
	repo.tasks["task-1"] = &models.Task{ID: "task-1"}
	repo.sessions["sess-1"] = &models.TaskSession{
		ID: "sess-1", TaskID: "task-1", State: models.TaskSessionStateCreated,
	}
	agentManager := &mockAgentManager{}
	exec := newTestExecutor(t, agentManager, repo)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{Role: authn.RoleMember})

	_, err := exec.LaunchPreparedSession(ctx, &v1.Task{ID: "task-1"}, "sess-1", LaunchOptions{
		StartAgent: true, RequireExecutorActor: true,
	})
	if !errors.Is(err, ErrExecutorActorUnavailable) {
		t.Fatalf("LaunchPreparedSession() error = %v, want %v", err, ErrExecutorActorUnavailable)
	}
	if agentManager.launchAgentCallCount != 0 {
		t.Fatalf("LaunchAgent calls = %d, want 0", agentManager.launchAgentCallCount)
	}
}

func TestResumeSessionWithOptionsRequiresExecutorActorWithoutAdmission(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	agentManager := &mockAgentManager{}
	exec := newTestExecutor(t, agentManager, repo)

	_, err := exec.ResumeSessionWithOptions(
		t.Context(), repo.sessions["sess-1"], true, ResumeOptions{RequireExecutorActor: true},
	)
	if !errors.Is(err, ErrExecutorActorUnavailable) {
		t.Fatalf("ResumeSessionWithOptions error = %v, want %v", err, ErrExecutorActorUnavailable)
	}
	if agentManager.launchAgentCallCount != 0 {
		t.Fatalf("LaunchAgent calls = %d, want 0", agentManager.launchAgentCallCount)
	}
}

func TestResumeSessionWithOptionsRequiresUserIDForRealExecutorActor(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	agentManager := &mockAgentManager{}
	exec := newTestExecutor(t, agentManager, repo)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{Role: authn.RoleMember})

	_, err := exec.ResumeSessionWithOptions(
		ctx, repo.sessions["sess-1"], true, ResumeOptions{RequireExecutorActor: true},
	)
	if !errors.Is(err, ErrExecutorActorUnavailable) {
		t.Fatalf("ResumeSessionWithOptions error = %v, want %v", err, ErrExecutorActorUnavailable)
	}
	if agentManager.launchAgentCallCount != 0 {
		t.Fatalf("LaunchAgent calls = %d, want 0", agentManager.launchAgentCallCount)
	}
}
