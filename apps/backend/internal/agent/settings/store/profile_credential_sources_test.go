package store

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestPostgresAgentProfileCredentialSourcesAfterWriterWait(t *testing.T) {
	for _, change := range []string{"provider_destination", "env_removal", "unrelated_name"} {
		t.Run(change, func(t *testing.T) { testAgentProfileCredentialSourceWait(t, change) })
	}
}

func testAgentProfileCredentialSourceWait(t *testing.T, change string) {
	t.Helper()
	repo, holder, monitor, profile, _, _ := enabledIntentPostgresFixture(t, testutil.PostgresDSNFromEnv(t), false)
	repo.db.SetMaxOpenConns(1)
	profile.ProviderKind = models.ProviderKindOpenAICompatible
	profile.ProviderBaseURL = "https://original.example/v1"
	profile.ProviderAPIKeyWorkspaceSlotID = "original-provider-slot"
	profile.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "original-env-slot"}}
	require.NoError(t, repo.UpdateAgentProfile(t.Context(), profile))
	expected := profile.CredentialSources()
	profile.ExpectedCredentialSources = &expected
	profile.Name = "delayed-name"
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	writerPID := enabledIntentPostgresPIDs(t, repo.db, holder, monitor)
	tx, err := holder.BeginTxx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `SELECT id FROM agent_profiles WHERE id = $1 FOR UPDATE`, profile.ID)
	require.NoError(t, err)
	done := make(chan error, 1)
	go func() { done <- repo.UpdateAgentProfileWithEnabledIntent(ctx, profile, nil) }()
	joined := false
	defer func() {
		cancel()
		_ = tx.Rollback()
		if !joined {
			<-done
		}
	}()
	require.NoError(t, waitEnabledIntentPostgresLock(ctx, monitor, writerPID))
	switch change {
	case "provider_destination":
		_, err = tx.ExecContext(ctx, `UPDATE agent_profiles SET provider_base_url = 'https://replacement.example/v1', provider_api_key_workspace_slot_id = 'replacement-provider-slot' WHERE id = $1`, profile.ID)
	case "env_removal":
		_, err = tx.ExecContext(ctx, `UPDATE agent_profiles SET env_vars = '[]' WHERE id = $1`, profile.ID)
	case "unrelated_name":
		_, err = tx.ExecContext(ctx, `UPDATE agent_profiles SET name = 'other-name' WHERE id = $1`, profile.ID)
	}
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	writeErr := <-done
	joined = true
	if change == "unrelated_name" {
		require.NoError(t, writeErr)
	} else {
		require.ErrorIs(t, writeErr, taskmodels.ErrProfileCredentialSourcesChanged)
	}
	saved, err := repo.GetAgentProfile(ctx, profile.ID)
	require.NoError(t, err)
	switch change {
	case "provider_destination":
		require.Equal(t, "replacement-provider-slot", saved.ProviderAPIKeyWorkspaceSlotID)
		require.Equal(t, "https://replacement.example/v1", saved.ProviderBaseURL)
	case "env_removal":
		require.Empty(t, saved.EnvVars)
	case "unrelated_name":
		require.Equal(t, "delayed-name", saved.Name)
		require.Equal(t, "original-provider-slot", saved.ProviderAPIKeyWorkspaceSlotID)
	}
}

// @covers AC-WORKSPACES-PROFILE-SLOTS-001.3
func TestAgentProfileCredentialSourceSnapshotFollowsCommittedReuse(t *testing.T) {
	repo := openSQLiteProfileOrderRaceRepo(t)
	agent := &models.Agent{Name: "source-reuse"}
	require.NoError(t, repo.CreateAgent(t.Context(), agent))
	profile := &models.AgentProfile{AgentID: agent.ID, Name: "reuse", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN", WorkspaceSecretSlotID: "first-slot"}}}
	require.NoError(t, repo.CreateAgentProfile(t.Context(), profile))
	profile.EnvVars[0].WorkspaceSecretSlotID = "second-slot"
	require.NoError(t, repo.UpdateAgentProfile(t.Context(), profile))
	profile.Name = "reused after own write"
	require.NoError(t, repo.UpdateAgentProfile(t.Context(), profile))
	current, err := repo.GetAgentProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	current.EnvVars = nil
	require.NoError(t, repo.UpdateAgentProfile(t.Context(), current))
	profile.Name = "stale reused write"
	require.ErrorIs(t, repo.UpdateAgentProfile(t.Context(), profile), taskmodels.ErrProfileCredentialSourcesChanged)
	saved, err := repo.GetAgentProfile(t.Context(), profile.ID)
	require.NoError(t, err)
	require.Empty(t, saved.EnvVars)
}
