package executor

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// officeRebindHookRepository runs a concurrent write against the real
// repository after the executor has read the session and before its guarded
// rebind write.
type officeRebindHookRepository struct {
	*tasksqlite.Repository
	beforeGuardedUpdate func()
}

func (r *officeRebindHookRepository) UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(
	ctx context.Context, session *models.TaskSession, expected models.TaskSessionState, keys []string,
) (bool, error) {
	if r.beforeGuardedUpdate != nil {
		r.beforeGuardedUpdate()
	}
	return r.Repository.UpdateTaskSessionIfCurrentStateRemovingMetadataKeys(ctx, session, expected, keys)
}

// Rebinding a reused Office session to another profile resets the previous
// provider's native settings, but the durable provider availability record
// keeps its per-session revision so the new owner's first advertisement
// supersedes any cached higher revision.
// @covers AC-AGENTS-SESSION-CATALOG-001.6
func TestEnsureSessionForAgentRebindKeepsProviderCatalogRevision(t *testing.T) {
	oldOwner := sessioncatalog.Owner{ExecutionID: "old-execution", AttemptID: "old-attempt", SourceGeneration: 3}
	oldRecord := func(revision uint64) map[string]any {
		return map[string]any{
			"revision": revision, "profile_id": "old-profile",
			"owner":  map[string]any{"execution_id": oldOwner.ExecutionID, "attempt_id": oldOwner.AttemptID, "source_generation": oldOwner.SourceGeneration},
			"result": map[string]any{"outcome": "unsupported", "models": map[string]any{"present": true}, "modes": map[string]any{"present": true}},
		}
	}
	for _, tc := range []struct {
		name         string
		seedRevision uint64
		// concurrentRevision, when set, is an old-owner provider write that
		// commits after the executor's read and before the guarded rebind.
		concurrentRevision uint64
		wantRetained       uint64
	}{
		{name: "provider record", seedRevision: 4, wantRetained: 4},
		{name: "provider record advanced before guarded write", seedRevision: 4, concurrentRevision: 5, wantRetained: 5},
		{name: "no provider record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db, _ := remoteSelectionSQLiteTemplate.Open(t)
			repo := tasksqlite.NewWithInitializedDB(db, db, nil)
			require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "workspace", Name: "Workspace"}))
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", WorkspaceID: "workspace", Title: "Office"}))
			oldState := map[string]any{
				"settings_source_execution_id": oldOwner.ExecutionID, "settings_attempt_id": oldOwner.AttemptID,
				"settings_source_generation": oldOwner.SourceGeneration, "settings_policy": "strict",
				"current_model_id": "old-model", "current_mode_id": "old-mode",
				"models":                 []map[string]any{{"modelId": "old-model"}},
				"config_options":         []map[string]any{{"id": "effort", "currentValue": "high"}},
				"config_options_settled": true,
			}
			if tc.seedRevision > 0 {
				oldState[sessioncatalog.ProviderMetadataField] = oldRecord(tc.seedRevision)
			}
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
				ID: "session", TaskID: "task", AgentProfileID: "office-agent", ExecutionProfileID: "old-profile",
				State: models.TaskSessionStateIdle, StartedAt: time.Now().UTC(),
				Metadata: map[string]any{
					"acp_session_id":                   "old-native-session",
					models.SessionMetaKeySessionMode:   "old-mode",
					models.SessionMetaKeyRuntimeConfig: map[string]any{"model": "old-model"},
					models.SessionMetaKeyACPModelState: oldState,
					"draft":                            "keep",
				},
			}))
			hooked := &officeRebindHookRepository{Repository: repo}
			if tc.concurrentRevision > 0 {
				hooked.beforeGuardedUpdate = func() {
					hooked.beforeGuardedUpdate = nil
					advanced := map[string]any{}
					for key, value := range oldState {
						advanced[key] = value
					}
					advanced[sessioncatalog.ProviderMetadataField] = oldRecord(tc.concurrentRevision)
					require.NoError(t, repo.SetSessionMetadataKey(ctx, "session", models.SessionMetaKeyACPModelState, advanced))
					require.NoError(t, repo.SetSessionMetadataKey(ctx, "session", "concurrent", "kept"))
				}
			}
			exec := newTestExecutor(t, &mockAgentManager{}, repo)
			exec.repo = hooked

			got, err := exec.EnsureSessionForAgent(ctx, &v1.Task{ID: "task", WorkspaceID: "workspace", Title: "Office"}, "office-agent", "new-profile", "", "")
			require.NoError(t, err)
			require.Equal(t, "session", got.ID)
			require.Equal(t, "new-profile", got.ExecutionProfileID)
			requireNoOldNativeSettings(t, got.Metadata)

			stored, err := repo.GetTaskSession(ctx, "session")
			require.NoError(t, err)
			require.Equal(t, "new-profile", stored.ExecutionProfileID)
			require.Equal(t, "keep", stored.Metadata["draft"])
			if tc.concurrentRevision > 0 {
				require.Equal(t, "kept", stored.Metadata["concurrent"])
			}
			requireNoOldNativeSettings(t, stored.Metadata)
			if tc.wantRetained > 0 {
				require.Equal(t, map[string]any{sessioncatalog.ProviderMetadataField: jsonRoundTrip(t, oldRecord(tc.wantRetained))},
					stored.Metadata[models.SessionMetaKeyACPModelState],
					"only the provider record survives, with its old owner and profile provenance")
			} else {
				require.NotContains(t, stored.Metadata, models.SessionMetaKeyACPModelState)
			}

			newOwner := sessioncatalog.Owner{ExecutionID: "new-execution", AttemptID: "new-attempt", SourceGeneration: 1}
			require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: "runtime", TaskID: "task", SessionID: "session", ExecutionProfileID: "new-profile",
				AgentExecutionID: newOwner.ExecutionID, Status: models.ExecutorRunningStatusStarting,
			}))
			launch, err := repo.BeginSessionCatalogDiscovery(ctx, "session", "new-profile", newOwner, sessioncatalog.PolicyStrict)
			require.NoError(t, err)
			require.NotNil(t, launch)
			result := sessioncatalog.Discovery{Outcome: sessioncatalog.OutcomeUnsupported, Models: sessioncatalog.Surface{Present: true}, Modes: sessioncatalog.Surface{Present: true}}
			provider, err := repo.PersistSessionCatalogAvailability(ctx, "session", newOwner, result)
			require.NoError(t, err)
			require.NotNil(t, provider)
			require.Equal(t, tc.wantRetained+1, provider.Revision, "the new owner's record must supersede the retained revision")
			require.Equal(t, newOwner, provider.Owner)
			require.Equal(t, "new-profile", provider.ProfileID)
		})
	}
}

func requireNoOldNativeSettings(t *testing.T, metadata map[string]any) {
	t.Helper()
	for _, key := range []string{"acp_session_id", models.SessionMetaKeySessionMode, models.SessionMetaKeyRuntimeConfig} {
		require.NotContains(t, metadata, key)
	}
	state, _ := metadata[models.SessionMetaKeyACPModelState].(map[string]any)
	for key := range state {
		require.Equal(t, sessioncatalog.ProviderMetadataField, key, "the previous provider's %s must not remain current", key)
	}
}

func jsonRoundTrip(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	var decoded any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	return decoded
}
