package sqlite

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestRemovingACPModelStateKeepsProviderCatalog(t *testing.T) {
	exerciseRemovingACPModelStateKeepsProviderCatalog(t, newRepoForSessionTests(t))
}

// Removing acp_model_state resets the provider's settings snapshot but keeps
// the stored provider record, with its revision and provenance, alone.
func exerciseRemovingACPModelStateKeepsProviderCatalog(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	record := map[string]any{"revision": float64(7), "profile_id": "old-profile", "owner": map[string]any{"execution_id": "old-execution"}}
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "removal-task", Title: "Removal"}))
	for _, tc := range []struct {
		name  string
		state any
		want  any
	}{
		{name: "provider record", state: map[string]any{"current_model_id": "old-model", "config_options_settled": true, sessioncatalog.ProviderMetadataField: record},
			want: map[string]any{sessioncatalog.ProviderMetadataField: record}},
		{name: "no provider record", state: map[string]any{"current_model_id": "old-model"}},
		{name: "null provider record", state: map[string]any{"current_model_id": "old-model", sessioncatalog.ProviderMetadataField: nil}},
		{name: "non-object state", state: "legacy"},
		{name: "absent state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessionID := "removal-" + tc.name
			metadata := map[string]any{models.SessionMetaKeyRuntimeConfig: map[string]any{"model": "old-model"}, "keep": "yes"}
			if tc.state != nil {
				metadata[models.SessionMetaKeyACPModelState] = tc.state
			}
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: "removal-task", State: models.TaskSessionStateIdle, Metadata: metadata}))
			session, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, "concurrent", "kept"))

			changed, err := repo.UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(ctx, session, models.TaskSessionStateIdle,
				[]string{models.SessionMetaKeyRuntimeConfig, models.SessionMetaKeyACPModelState})
			require.NoError(t, err)
			require.True(t, changed)

			stored, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			require.NotContains(t, stored.Metadata, models.SessionMetaKeyRuntimeConfig)
			require.Equal(t, "yes", stored.Metadata["keep"])
			require.Equal(t, "kept", stored.Metadata["concurrent"])
			if tc.want == nil {
				require.NotContains(t, stored.Metadata, models.SessionMetaKeyACPModelState)
				return
			}
			require.Equal(t, tc.want, stored.Metadata[models.SessionMetaKeyACPModelState])
		})
	}
}

// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestSettingACPModelStateKeepsProviderCatalog(t *testing.T) {
	exerciseSettingACPModelStateKeepsProviderCatalog(t, newRepoForSessionTests(t))
}

// Replacing acp_model_state keeps the stored provider record; a record carried
// by the new state, such as the caller's older copy, never replaces it.
func exerciseSettingACPModelStateKeepsProviderCatalog(t *testing.T, repo *Repository) {
	t.Helper()
	ctx := context.Background()
	stored := map[string]any{"revision": float64(7), "profile_id": "old-profile", "owner": map[string]any{"execution_id": "old-execution"}}
	stale := map[string]any{"revision": float64(6), "profile_id": "old-profile"}
	reset := map[string]any{"settings_source_execution_id": "new-execution", "settings_source_generation": float64(1)}
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "reset-task", Title: "Reset"}))
	for _, tc := range []struct {
		name   string
		stored any
		next   map[string]any
		want   any
	}{
		{name: "stored record over carried copy", stored: map[string]any{"current_model_id": "old-model", sessioncatalog.ProviderMetadataField: stored},
			next: map[string]any{"settings_source_execution_id": "new-execution", "settings_source_generation": float64(1), sessioncatalog.ProviderMetadataField: stale},
			want: map[string]any{"settings_source_execution_id": "new-execution", "settings_source_generation": float64(1), sessioncatalog.ProviderMetadataField: stored}},
		{name: "stored record", stored: map[string]any{"current_model_id": "old-model", sessioncatalog.ProviderMetadataField: stored}, next: reset,
			want: map[string]any{"settings_source_execution_id": "new-execution", "settings_source_generation": float64(1), sessioncatalog.ProviderMetadataField: stored}},
		{name: "no stored record", stored: map[string]any{"current_model_id": "old-model"},
			next: map[string]any{"settings_source_execution_id": "new-execution", "settings_source_generation": float64(1), sessioncatalog.ProviderMetadataField: stale}, want: reset},
		{name: "absent state", next: reset, want: reset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessionID := "reset-" + tc.name
			metadata := map[string]any{"keep": "yes"}
			if tc.stored != nil {
				metadata[models.SessionMetaKeyACPModelState] = tc.stored
			}
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: "reset-task", State: models.TaskSessionStateIdle, Metadata: metadata}))

			require.NoError(t, repo.SetSessionModelStateKeepingProviderCatalog(ctx, sessionID, tc.next))

			session, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			require.Equal(t, "yes", session.Metadata["keep"])
			require.Equal(t, tc.want, session.Metadata[models.SessionMetaKeyACPModelState])
		})
	}
	require.ErrorContains(t, repo.SetSessionModelStateKeepingProviderCatalog(ctx, "reset-missing", reset), "agent session not found")
}
