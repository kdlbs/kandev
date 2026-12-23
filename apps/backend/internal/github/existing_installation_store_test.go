package github

import (
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/stretchr/testify/require"
)

// @covers AC-INTEGRATIONS-GITHUB-AUTHENTICATION-003.4
func TestExistingAppInstallationPersistence(t *testing.T) {
	for _, engine := range []string{"SQLite", "PostgreSQL"} {
		t.Run(engine, func(t *testing.T) {
			var store *Store
			if engine == "SQLite" {
				store = newTestStore(t)
			} else {
				database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
				_, err := database.Exec(`CREATE TABLE workspaces (id TEXT PRIMARY KEY); CREATE TABLE tasks (id TEXT PRIMARY KEY, workspace_id TEXT, archived_at TIMESTAMPTZ)`)
				require.NoError(t, err)
				store, err = NewStore(database, database)
				require.NoError(t, err)
			}
			exerciseExistingInstallationPersistence(t, store)
		})
	}
}

func exerciseExistingInstallationPersistence(t *testing.T, store *Store) {
	t.Helper()
	_, err := store.db.Exec(store.db.Rebind(`INSERT INTO workspaces (id) VALUES (?)`), "workspace-1")
	require.NoError(t, err)
	seedStoreAppRegistration(t, store)
	flows := NewOAuthFlowManager(store)
	oldID := int64(41)
	request := OAuthFlowRequest{WorkspaceID: "workspace-1", UserID: "alice", AppRegistrationID: "registration-store-test", Kind: AuthFlowKindAppInstallation, ExpectedInstallationID: &oldID, ExpectedWorkspaceGeneration: 3, RedirectURI: "https://kandev.example/callback"}
	legacy, err := flows.Start(t.Context(), request)
	require.NoError(t, err)
	request.Kind = AuthFlowKindPersonal
	personal, err := flows.Start(t.Context(), request)
	require.NoError(t, err)
	before := map[string]*AuthFlow{}
	for _, state := range []string{legacy.State, personal.State} {
		before[state], err = store.GetAuthFlow(t.Context(), stateDigest(state))
		require.NoError(t, err)
	}
	// Remove only the new nullable field to reproduce the supported pre-column schema.
	_, err = store.db.Exec(`ALTER TABLE github_auth_flows DROP COLUMN target_installation_id`)
	require.NoError(t, err)
	store = reopenExistingInstallationStore(t, store.db)
	store = reopenExistingInstallationStore(t, store.db)
	for state, expected := range before {
		got, readErr := store.GetAuthFlow(t.Context(), stateDigest(state))
		require.NoError(t, readErr)
		require.Equal(t, expected, got)
	}
	target := int64(77)
	request.Kind = AuthFlowKindAppInstallation
	request.TargetInstallationID = &target
	start, err := NewOAuthFlowManager(store).Start(t.Context(), request)
	require.NoError(t, err)
	store = reopenExistingInstallationStore(t, store.db)
	flow, err := NewOAuthFlowManager(store).ConsumeBound(t.Context(), start.State, request.AppRegistrationID, request.Kind)
	require.NoError(t, err)
	require.Equal(t, int64(77), *flow.TargetInstallationID)
	require.Equal(t, int64(41), *flow.ExpectedInstallationID)
	require.Equal(t, int64(3), flow.ExpectedWorkspaceGeneration)
	require.Equal(t, OAuthPolicyPKCES256, flow.OAuthPolicy)
	require.NotEmpty(t, flow.PKCEVerifier)
	require.NotEqual(t, start.State, flow.StateHash)
	require.WithinDuration(t, time.Now().Add(appInstallationStateTTL), flow.ExpiresAt, time.Minute)
	_, err = NewOAuthFlowManager(store).ConsumeBound(t.Context(), start.State, request.AppRegistrationID, request.Kind)
	require.ErrorIs(t, err, ErrOAuthStateInvalid)
	require.NoError(t, store.DeleteWorkspaceConnection(t.Context(), "workspace-1"))
	deleted, err := store.GetAuthFlow(t.Context(), stateDigest(start.State))
	require.NoError(t, err)
	require.Nil(t, deleted, "disconnect fences even an already-consumed target flow")
	legacyFlow, err := store.GetAuthFlow(t.Context(), stateDigest(legacy.State))
	require.NoError(t, err)
	require.Equal(t, before[legacy.State], legacyFlow, "legacy flow behavior is unchanged")
}

func reopenExistingInstallationStore(t *testing.T, database *sqlx.DB) *Store {
	t.Helper()
	store, err := NewStore(database, database)
	require.NoError(t, err)
	return store
}
