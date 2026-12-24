package orchestrator

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type interruptionProjectionPublisher struct {
	updatedTasks []*models.Task
}

func (p *interruptionProjectionPublisher) PublishTaskUpdated(_ context.Context, task *models.Task, _ ...string) {
	p.updatedTasks = append(p.updatedTasks, task)
}

func (*interruptionProjectionPublisher) PublishTaskStateChanged(context.Context, *models.Task, v1.TaskState) {
}

func (*interruptionProjectionPublisher) PublishTaskActivityIfChanged(context.Context, string) {}

func TestDeleteOlderInterruptedSessionPublishesChangedWarningIdentity(t *testing.T) {
	ctx := context.Background()
	const (
		taskID  = "task-delete-interrupted-sibling"
		olderID = "session-older-interruption"
		newerID = "session-newer-interruption"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, olderID, models.TaskSessionStateWaitingForInput)
	olderSession, err := repo.GetTaskSession(ctx, olderID)
	require.NoError(t, err)
	newerSession := createInterruptionPromptSession(t, repo, taskID, newerID)
	addInterruptedSessionMarkerAt(t, repo, taskID, olderSession, "2026-12-20T10:00:00Z")
	addInterruptedSessionMarkerAt(t, repo, taskID, newerSession, "2026-12-20T11:00:00Z")

	before, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	latestInterruptedAt := models.StringFromAny(before.Metadata[models.MetaKeyInterruptedAt])
	beforeStamp := models.TaskInterruptionStamp(taskID, before.Metadata)
	require.NotEmpty(t, beforeStamp)

	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	publisher := &interruptionProjectionPublisher{}
	svc.SetTaskEventPublisher(publisher)
	require.NoError(t, svc.deleteSessionAndPublishRemoval(ctx, taskID, olderID))

	after, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	afterStamp := models.TaskInterruptionStamp(taskID, after.Metadata)
	require.Equal(t, latestInterruptedAt, models.StringFromAny(after.Metadata[models.MetaKeyInterruptedAt]))
	require.NotEqual(t, beforeStamp, afterStamp)
	require.Len(t, publisher.updatedTasks, 1)
	require.Equal(t, taskID, publisher.updatedTasks[0].ID)
	require.Equal(t, afterStamp, models.TaskInterruptionStamp(publisher.updatedTasks[0].ID, publisher.updatedTasks[0].Metadata))
}
