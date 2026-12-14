package orchestrator

import (
	"context"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

type pushRedirectRepo struct {
	repoStore
	owner        string
	tasks        map[string]*models.Task
	repositories map[string][]*models.TaskRepository
}

func (r pushRedirectRepo) GetWorkspaceGroupOwnerTaskID(context.Context, string) (string, error) {
	return r.owner, nil
}

func (r pushRedirectRepo) GetWorkspaceGroupOwnerTaskIDForSession(context.Context, string, string) (string, error) {
	return r.owner, nil
}

func (r pushRedirectRepo) GetTask(_ context.Context, id string) (*models.Task, error) {
	return r.tasks[id], nil
}

func (r pushRedirectRepo) ListTaskRepositories(_ context.Context, taskID string) ([]*models.TaskRepository, error) {
	return r.repositories[taskID], nil
}

func TestPushTaskRedirectLogsAtDebug(t *testing.T) {
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	service := &Service{
		logger: log,
		repo: pushRedirectRepo{
			owner: "task-owner",
			tasks: map[string]*models.Task{
				"task-owner": {ID: "task-owner"},
			},
			repositories: map[string][]*models.TaskRepository{
				"task-owner": {{RepositoryID: "repo-1"}},
			},
		},
	}

	got := service.resolveEffectivePushTaskIDForSession(context.Background(), "session-1", "task-child", "repo-1")
	if got != "task-owner" {
		t.Fatalf("resolved task = %q, want task-owner", got)
	}
	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("expected 1 log entry, got %d: %+v", len(entries), entries)
	}
	if entries[0].Level != zapcore.DebugLevel {
		t.Fatalf("level = %v, want debug", entries[0].Level)
	}
	if entries[0].Message != "redirecting push-detected PR/MR association to workspace group owner" {
		t.Fatalf("message = %q", entries[0].Message)
	}
}
