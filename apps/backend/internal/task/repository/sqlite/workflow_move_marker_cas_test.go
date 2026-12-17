package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

const (
	moveMarkerKey  = models.MetaKeyWorkflowMovePending
	moveMarkerStep = "step-review"
)

func seedMoveMarkerTask(t *testing.T, repo *Repository, metadata map[string]interface{}) {
	t.Helper()
	seedMetadataCASTask(t, repo, metadata)
	ctx := context.Background()
	task, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	task.WorkflowStepID = moveMarkerStep
	require.NoError(t, repo.UpdateTask(ctx, task))
}

// runMoveMarkerCASContract covers both statements per dialect: the claim must
// remove only the marker that still carries the caller's move id, and the
// restore must write only while the key is absent and the task has not left
// the step.
func runMoveMarkerCASContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	marker := map[string]interface{}{"move_id": "move-1", "from_step_id": "step-todo"}

	removed, err := repo.RemoveTaskMetadataKeyIfField(ctx, casTaskID, moveMarkerKey, "move_id", "move-stale")
	require.NoError(t, err)
	require.False(t, removed, "a stale move id must not remove the current marker")
	_, ok := metadataValue(t, repo, moveMarkerKey)
	require.True(t, ok)

	removed, err = repo.RemoveTaskMetadataKeyIfField(ctx, casTaskID, moveMarkerKey, "move_id", "move-1")
	require.NoError(t, err)
	require.True(t, removed)
	_, ok = metadataValue(t, repo, moveMarkerKey)
	require.False(t, ok)
	other, _ := metadataValue(t, repo, "other_key")
	require.Equal(t, "keep me", other)

	removed, err = repo.RemoveTaskMetadataKeyIfField(ctx, casTaskID, moveMarkerKey, "move_id", "move-1")
	require.NoError(t, err)
	require.False(t, removed, "a second claim must find nothing")

	restored, err := repo.SetTaskMetadataKeyIfAbsentAtStep(ctx, casTaskID, "step-other", moveMarkerKey, marker)
	require.NoError(t, err)
	require.False(t, restored, "a task that left the step must not get the marker back")

	restored, err = repo.SetTaskMetadataKeyIfAbsentAtStep(ctx, casTaskID, moveMarkerStep, moveMarkerKey, marker)
	require.NoError(t, err)
	require.True(t, restored)
	value, ok := metadataValue(t, repo, moveMarkerKey)
	require.True(t, ok)
	require.Equal(t, "move-1", value.(map[string]interface{})["move_id"])

	newer := map[string]interface{}{"move_id": "move-2"}
	restored, err = repo.SetTaskMetadataKeyIfAbsentAtStep(ctx, casTaskID, moveMarkerStep, moveMarkerKey, newer)
	require.NoError(t, err)
	require.False(t, restored, "restore must not replace a marker that is already present")
	value, _ = metadataValue(t, repo, moveMarkerKey)
	require.Equal(t, "move-1", value.(map[string]interface{})["move_id"])
}

func moveMarkerSeed() map[string]interface{} {
	return map[string]interface{}{
		moveMarkerKey: map[string]interface{}{"move_id": "move-1", "from_step_id": "step-todo"},
		"other_key":   "keep me",
	}
}

func TestWorkflowMoveMarkerCASSQLite(t *testing.T) {
	repo := newRepoForMetadataCASTests(t)
	seedMoveMarkerTask(t, repo, moveMarkerSeed())
	runMoveMarkerCASContract(t, repo)
}

// The JSON statements are written per dialect. Skips unless
// KANDEV_TEST_POSTGRES_DSN is set.
func TestWorkflowMoveMarkerCASPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo := newPostgresMetadataCASRepo(t, db)
	seedMoveMarkerTask(t, repo, moveMarkerSeed())
	runMoveMarkerCASContract(t, repo)
}
