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
	otherStep      = "step-other"
)

func moveMarker(moveID string) map[string]interface{} {
	return map[string]interface{}{models.WorkflowMoveMarkerIDField: moveID, "from_step_id": "step-todo"}
}

func seedMoveMarkerTask(t *testing.T, repo *Repository) {
	t.Helper()
	seedMetadataCASTask(t, repo, map[string]interface{}{
		moveMarkerKey: moveMarker("move-1"),
		models.MetaKeyDeferredLaunch: map[string]interface{}{
			models.DeferredLaunchStartWhenUnblockedKey: true,
			models.CeilingDeferredKey:                  true,
		},
		"other_key": "keep me",
	})
	moveCASTask(t, repo, moveMarkerStep)
}

func moveCASTask(t *testing.T, repo *Repository, stepID string) {
	t.Helper()
	ctx := context.Background()
	task, err := repo.GetTask(ctx, casTaskID)
	require.NoError(t, err)
	task.WorkflowStepID = stepID
	require.NoError(t, repo.UpdateTask(ctx, task))
}

func deferredLaunchRecord(t *testing.T, repo *Repository) map[string]interface{} {
	t.Helper()
	value, _ := metadataValue(t, repo, models.MetaKeyDeferredLaunch)
	record, _ := value.(map[string]interface{})
	return record
}

func markerMoveIDOf(t *testing.T, repo *Repository) string {
	t.Helper()
	value, _ := metadataValue(t, repo, moveMarkerKey)
	return markerMoveID(value)
}

// runMoveMarkerClearContract covers the marker clear: only the marker that
// still names the caller's move is removed.
func runMoveMarkerClearContract(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	removed, err := repo.RemoveTaskMetadataKeyIfField(ctx, casTaskID, moveMarkerKey, models.WorkflowMoveMarkerIDField, "move-stale")
	require.NoError(t, err)
	require.False(t, removed, "a stale move id must not remove the current marker")
	require.Equal(t, "move-1", markerMoveIDOf(t, repo))
}

// runDeferredEntryClaimContract covers the claim: it matches only the
// observed step and marker, takes launch keys and marker together, and
// leaves ceiling keys.
func runDeferredEntryClaimContract(t *testing.T, repo *Repository) *models.DeferredEntryClaim {
	t.Helper()
	ctx := context.Background()
	for name, args := range map[string][2]string{
		"another step":    {otherStep, "move-1"},
		"a stale move":    {moveMarkerStep, "move-stale"},
		"expected absent": {moveMarkerStep, ""},
	} {
		claim, ok, err := repo.TakeTaskDeferredEntry(ctx, casTaskID, args[0], args[1])
		require.NoError(t, err, name)
		require.False(t, ok, name)
		require.Nil(t, claim, name)
	}
	require.Equal(t, "move-1", markerMoveIDOf(t, repo))
	require.Equal(t, true, deferredLaunchRecord(t, repo)[models.DeferredLaunchStartWhenUnblockedKey])

	claim, ok, err := repo.TakeTaskDeferredEntry(ctx, casTaskID, moveMarkerStep, "move-1")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, true, claim.LaunchKeys[models.DeferredLaunchStartWhenUnblockedKey])
	require.Equal(t, "move-1", markerMoveID(claim.Marker))
	require.Empty(t, markerMoveIDOf(t, repo))
	record := deferredLaunchRecord(t, repo)
	require.Equal(t, true, record[models.CeilingDeferredKey], "the claim took a ceiling key")
	require.NotContains(t, record, models.DeferredLaunchStartWhenUnblockedKey)
	other, _ := metadataValue(t, repo, "other_key")
	require.Equal(t, "keep me", other)

	again, ok, err := repo.TakeTaskDeferredEntry(ctx, casTaskID, moveMarkerStep, "")
	require.NoError(t, err)
	require.False(t, ok, "a second claim found launch keys to take")
	require.Nil(t, again)
	return claim
}

// runDeferredEntryRestoreContract covers the restore: launch keys always come
// back; the marker only for the same visit and only when no newer one exists.
func runDeferredEntryRestoreContract(t *testing.T, repo *Repository, claim *models.DeferredEntryClaim) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, repo.RestoreTaskDeferredEntry(ctx, casTaskID, claim))
	require.Equal(t, "move-1", markerMoveIDOf(t, repo), "a same-entry retry lost the move's options")
	require.Equal(t, true, deferredLaunchRecord(t, repo)[models.DeferredLaunchStartWhenUnblockedKey])

	claim = takeForRestore(t, repo, "move-1")
	require.NoError(t, repo.SetTaskMetadataKey(ctx, casTaskID, moveMarkerKey, moveMarker("move-2")))
	require.NoError(t, repo.RestoreTaskDeferredEntry(ctx, casTaskID, claim))
	require.Equal(t, "move-2", markerMoveIDOf(t, repo), "the restore replaced a newer move's marker")
	require.Equal(t, true, deferredLaunchRecord(t, repo)[models.DeferredLaunchStartWhenUnblockedKey])

	claim = takeForRestore(t, repo, "move-2")
	moveCASTask(t, repo, otherStep)
	moveCASTask(t, repo, moveMarkerStep)
	require.NoError(t, repo.RestoreTaskDeferredEntry(ctx, casTaskID, claim))
	require.Empty(t, markerMoveIDOf(t, repo), "the restore revived an earlier visit's options")
	require.Equal(t, true, deferredLaunchRecord(t, repo)[models.DeferredLaunchStartWhenUnblockedKey],
		"the start request did not come back after leaving and returning")
}

func takeForRestore(t *testing.T, repo *Repository, moveID string) *models.DeferredEntryClaim {
	t.Helper()
	claim, ok, err := repo.TakeTaskDeferredEntry(context.Background(), casTaskID, moveMarkerStep, moveID)
	require.NoError(t, err)
	require.True(t, ok)
	return claim
}

func runMoveMarkerContracts(t *testing.T, repo *Repository) {
	t.Helper()
	seedMoveMarkerTask(t, repo)
	runMoveMarkerClearContract(t, repo)
	claim := runDeferredEntryClaimContract(t, repo)
	runDeferredEntryRestoreContract(t, repo, claim)
}

func TestWorkflowMoveMarkerCASSQLite(t *testing.T) {
	runMoveMarkerContracts(t, newRepoForMetadataCASTests(t))
}

// The JSON statements are written per dialect. Skips unless
// KANDEV_TEST_POSTGRES_DSN is set.
func TestWorkflowMoveMarkerCASPostgres(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	runMoveMarkerContracts(t, newPostgresMetadataCASRepo(t, db))
}
