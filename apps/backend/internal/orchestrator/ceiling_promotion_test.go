package orchestrator

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/watcher"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

func TestCeilingDropThenPromotionStartsOnce(t *testing.T) {
	for _, id := range []string{"control", "cleared"} {
		t.Run(id, func(t *testing.T) {
			ctx := t.Context()
			f := newSchedulingOrphanFixture(t)
			f.seedTask(t, id, orphanAutoStep, nil)
			if id == "cleared" {
				deferral := models.CeilingDeferral{
					Kind: models.CeilingLaunchStart, Payload: map[string]interface{}{},
					Origin: string(launchOriginAutomatic), QueuedAt: time.Now().UTC().Truncate(time.Second),
				}
				stored, _, err := f.repo.SetTaskDeferredLaunchIfUnchanged(ctx, id, tasksqlite.AbsentDeferredLaunch(), models.CeilingRecordKeys(deferral))
				require.NoError(t, err)
				require.True(t, stored)
				task, err := f.repo.GetTask(ctx, id)
				require.NoError(t, err)
				f.svc.dropCeilingDeferral(ctx, task, "", deferral, ceilingReasonSuperseded, "workflow entry identity changed")
				task, err = f.repo.GetTask(ctx, id)
				require.NoError(t, err)
				if raw, present := task.Metadata[models.MetaKeyDeferredLaunch]; present {
					t.Errorf("unexpected deferred launch after drop: %v", raw)
				}
				require.Zero(t, f.launches.count())
			}

			require.NoError(t, f.repo.SetTaskMetadataKey(ctx, id, models.MetaKeyQueuePromotionPending, true))
			event := watcher.TaskEventData{TaskID: id}
			f.svc.handleTaskQueuePromoted(ctx, event)
			require.True(t, f.launches.awaitLaunch(0), "promotion did not launch the task")
			awaitLaunchedSession(t, f.repo, id)
			f.svc.handleTaskQueuePromoted(ctx, event)
			require.False(t, f.launches.awaitLaunch(1), "duplicate promotion launched twice")
		})
	}
}
