package service

import (
	"context"
	"errors"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/system/sessioncapacity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
)

type recordingPriorityTaskRepository struct {
	repository.TaskRepository
	db             *sqliterepo.Repository
	priorityWrites int
	fullWrites     int
}

func (r *recordingPriorityTaskRepository) UpdateTaskPriority(ctx context.Context, taskID, priority string) error {
	r.priorityWrites++
	_, err := r.db.DB().ExecContext(ctx, `UPDATE tasks SET priority = ? WHERE id = ?`, priority, taskID)
	return err
}

func (r *recordingPriorityTaskRepository) UpdateTask(ctx context.Context, task *models.Task) error {
	r.fullWrites++
	return r.TaskRepository.UpdateTask(ctx, task)
}

func (r *recordingPriorityTaskRepository) UpdateTaskPreservingDeferredLaunch(ctx context.Context, task *models.Task) error {
	r.fullWrites++
	return r.TaskRepository.UpdateTaskPreservingDeferredLaunch(ctx, task)
}

func TestUpdateTask_PriorityOnlyUsesFieldScopedRepositoryWrite(t *testing.T) {
	svc, eventBus, repo := createTestService(t)
	// The cleanup worker reads svc.tasks; stop it before swapping the
	// repository so the test does not race a background pass.
	svc.StopTaskResourceCleanupWorker()
	ctx := context.Background()
	setupTestTask(t, repo)

	recording := &recordingPriorityTaskRepository{TaskRepository: repo, db: repo}
	svc.tasks = recording
	eventBus.ClearEvents()

	priority := "high"
	updated, err := svc.UpdateTask(ctx, "task-123", &UpdateTaskRequest{Priority: &priority})
	if err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	if updated.Priority != priority {
		t.Fatalf("priority = %q, want %q", updated.Priority, priority)
	}
	if recording.priorityWrites != 1 {
		t.Fatalf("priority writes = %d, want 1", recording.priorityWrites)
	}
	if recording.fullWrites != 0 {
		t.Fatalf("full task writes = %d, want 0 for a priority-only update", recording.fullWrites)
	}
	if got := len(eventBus.GetPublishedEvents()); got != 1 {
		t.Fatalf("published events = %d, want 1", got)
	}
}

var _ repository.TaskPriorityRepository = (*recordingPriorityTaskRepository)(nil)

// @covers AC-AGENTS-SESSION-CEILING-005.2
func TestUpdateTask_ExecutionGradePreservesFieldPresence(t *testing.T) {
	svc, _, repo := createTestService(t)
	setupTestTask(t, repo)
	ctx := context.Background()
	grade, priority := "work", "high"
	updated, err := svc.UpdateTask(ctx, "task-123", &UpdateTaskRequest{ExecutionGrade: &grade, Priority: &priority})
	if err != nil || updated.ExecutionGrade != grade || updated.Priority != priority {
		t.Fatalf("grade and priority update = %+v, %v", updated, err)
	}
	description := "unrelated edit"
	updated, err = svc.UpdateTask(ctx, "task-123", &UpdateTaskRequest{Description: &description})
	if err != nil || updated.ExecutionGrade != grade {
		t.Fatalf("unrelated update lost grade: %+v, %v", updated, err)
	}
	invalid := "bad\x00grade"
	if _, err := svc.UpdateTask(ctx, "task-123", &UpdateTaskRequest{ExecutionGrade: &invalid}); !errors.Is(err, sessioncapacity.ErrValidation) {
		t.Fatalf("invalid grade update = %v, want validation refusal", err)
	}
	stored, err := repo.GetTask(ctx, "task-123")
	if err != nil || stored.ExecutionGrade != grade {
		t.Fatalf("invalid update changed stored grade: %+v, %v", stored, err)
	}
	grade = ""
	updated, err = svc.UpdateTask(ctx, "task-123", &UpdateTaskRequest{ExecutionGrade: &grade})
	if err != nil || updated.ExecutionGrade != "" {
		t.Fatalf("explicit grade clear = %+v, %v", updated, err)
	}
}
