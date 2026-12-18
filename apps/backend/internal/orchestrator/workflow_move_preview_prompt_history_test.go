package orchestrator

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	workflowmove "github.com/kandev/kandev/internal/workflow/move"
)

type countingPromptHistoryRepo struct {
	*sqliterepo.Repository
	calls atomic.Int32
}

func (r *countingPromptHistoryRepo) HasUserPromptHistory(ctx context.Context, sessionID string) (bool, error) {
	r.calls.Add(1)
	return r.Repository.HasUserPromptHistory(ctx, sessionID)
}

// The preview reads prompt history only for the entry's recipient, once per
// request, however many sessions the task has and however many passes the
// defaults take.
func TestPreviewWorkflowMove_ReadsPromptHistoryOncePerRecipient(t *testing.T) {
	svc, stepID := previewDefaultsFixture(t)
	repo, ok := svc.repo.(*sqliterepo.Repository)
	if !ok {
		t.Fatalf("repo is %T", svc.repo)
	}
	now := time.Now().UTC()
	for i := 0; i < 6; i++ {
		if err := repo.CreateTaskSession(t.Context(), &models.TaskSession{
			ID: fmt.Sprintf("session-old-%d", i), TaskID: "task-defaults",
			State: models.TaskSessionStateCompleted, StartedAt: now, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("CreateTaskSession: %v", err)
		}
	}
	counting := &countingPromptHistoryRepo{Repository: repo}
	svc.repo = counting

	previewForTest(t, svc, stepID, &workflowmove.EntryOptions{
		Model: "gpt-5.6-terra", PlanMode: boolPtrForTest(true), AutoStart: boolPtrForTest(false),
	})
	if got := counting.calls.Load(); got != 1 {
		t.Fatalf("HasUserPromptHistory calls = %d, want 1 for the recipient", got)
	}
}
