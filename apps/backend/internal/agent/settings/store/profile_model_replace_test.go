package store

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/testutil"
)

func TestReplaceAgentProfileModel(t *testing.T) {
	testReplaceAgentProfileModel(t, newFreshRepo(t))
}

func TestReplaceAgentProfileModelPostgres(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	repo, holder, monitor, _, _, _ := enabledIntentPostgresFixture(t, dsn, false)
	testReplaceAgentProfileModel(t, repo)

	// Another writer holds the row while the replacement waits. PostgreSQL must
	// evaluate the expected value against the row that writer commits.
	for _, tc := range profileModelFields {
		t.Run("waits_for_"+string(tc.field), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			id := seedReplaceModelProfile(t, repo, "waiting-"+string(tc.field))
			writerPID := enabledIntentPostgresPIDs(t, repo.db, holder, monitor)
			tx, err := holder.BeginTxx(ctx, nil)
			require.NoError(t, err)
			defer func() { _ = tx.Rollback() }()
			_, err = tx.ExecContext(ctx, "UPDATE agent_profiles SET "+tc.column+" = 'person-choice' WHERE id = $1", id)
			require.NoError(t, err)

			type outcome struct {
				replaced bool
				err      error
			}
			done := make(chan outcome, 1)
			go func() {
				replaced, err := repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: tc.field, Expected: tc.saved, Model: "plugin-choice"})
				done <- outcome{replaced, err}
			}()
			waitErr := waitEnabledIntentPostgresLock(ctx, monitor, writerPID)
			require.NoError(t, tx.Commit())
			got := <-done
			require.NoError(t, waitErr)
			require.NoError(t, got.err)
			require.False(t, got.replaced)
			require.EqualValues(t, "person-choice", profileRow(t, repo.db, id)[tc.column])
		})
	}
}

var profileModelFields = []struct {
	field         models.ProfileModelField
	column, saved string
}{
	{models.ProfileModelStart, "model", "start-v1"},
	{models.ProfileModelFallback, "fallback_model", "fallback-v1"},
}

func testReplaceAgentProfileModel(t *testing.T, repo *sqliteRepository) {
	t.Helper()
	ctx := context.Background()
	for _, tc := range profileModelFields {
		t.Run(string(tc.field), func(t *testing.T) {
			id := seedReplaceModelProfile(t, repo, "agent-"+string(tc.field))
			before := profileRow(t, repo.db, id)

			checked, err := repo.GetAgentProfile(ctx, id)
			require.NoError(t, err)
			replaced, err := repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: tc.field, Expected: tc.saved, Model: "v2", ReadAt: checked.UpdatedAt})
			require.NoError(t, err)
			require.True(t, replaced)
			after := profileRow(t, repo.db, id)
			require.NotEqual(t, before["updated_at"], after["updated_at"])
			want := profileRow(t, repo.db, id)
			for column, value := range before {
				want[column] = value
			}
			want[tc.column], want["updated_at"] = after[tc.column], after["updated_at"]
			require.EqualValues(t, "v2", after[tc.column])
			require.Equal(t, want, after, "only the model field and the update time may change")

			// The caller read v2, then a person saved another model.
			_, err = repo.db.Exec(repo.db.Rebind("UPDATE agent_profiles SET "+tc.column+" = ? WHERE id = ?"), "person-choice", id)
			require.NoError(t, err)
			before = profileRow(t, repo.db, id)
			replaced, err = repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: tc.field, Expected: "v2", Model: "v3"})
			require.NoError(t, err)
			require.False(t, replaced)
			require.Equal(t, before, profileRow(t, repo.db, id))

			require.NoError(t, repo.DeleteAgentProfile(ctx, id))
			before = profileRow(t, repo.db, id)
			replaced, err = repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: tc.field, Expected: "person-choice", Model: "v3"})
			require.NoError(t, err)
			require.False(t, replaced)
			require.Equal(t, before, profileRow(t, repo.db, id))
		})
	}
	t.Run("fills_an_empty_model_once", func(t *testing.T) {
		id := seedReplaceModelProfile(t, repo, "agent-empty")
		_, err := repo.db.Exec(repo.db.Rebind("UPDATE agent_profiles SET model = '' WHERE id = ?"), id)
		require.NoError(t, err)
		for _, probe := range []struct {
			model    string
			replaced bool
		}{{"probed", true}, {"other", false}} {
			replaced, err := repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: models.ProfileModelStart, Expected: "", Model: probe.model})
			require.NoError(t, err)
			require.Equal(t, probe.replaced, replaced)
		}
		row := profileRow(t, repo.db, id)
		require.EqualValues(t, "probed", row["model"])
		require.EqualValues(t, 0, row["user_modified"])
	})
	t.Run("marks_a_customized_profile", func(t *testing.T) {
		id := seedReplaceModelProfile(t, repo, "agent-customized")
		for _, change := range []models.ProfileModelReplacement{
			{Field: models.ProfileModelStart, Expected: "start-v1", Model: "v2", UserModified: true},
			{Field: models.ProfileModelStart, Expected: "v2", Model: "v3"},
		} {
			replaced, err := repo.ReplaceAgentProfileModel(ctx, id, change)
			require.NoError(t, err)
			require.True(t, replaced)
			require.EqualValues(t, 1, profileRow(t, repo.db, id)["user_modified"])
		}
	})
	t.Run("keeps_the_model_after_another_save", func(t *testing.T) {
		id := seedReplaceModelProfile(t, repo, "agent-saved")
		checked, err := repo.GetAgentProfile(ctx, id)
		require.NoError(t, err)
		edited := *checked
		edited.EnvVars = []models.ProfileEnvVar{{Key: "TOKEN", SecretID: "secret-2"}}
		require.NoError(t, repo.UpdateAgentProfile(ctx, &edited))
		before := profileRow(t, repo.db, id)
		replaced, err := repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: models.ProfileModelStart, Expected: "start-v1", Model: "v2", ReadAt: checked.UpdatedAt})
		require.NoError(t, err)
		require.False(t, replaced)
		require.Equal(t, before, profileRow(t, repo.db, id))
	})
	t.Run("rejects_an_unknown_field", func(t *testing.T) {
		id := seedReplaceModelProfile(t, repo, "agent-unknown")
		_, err := repo.ReplaceAgentProfileModel(ctx, id, models.ProfileModelReplacement{Field: "name", Expected: "start-v1", Model: "v2"})
		require.Error(t, err)
	})
}

func seedReplaceModelProfile(t *testing.T, repo *sqliteRepository, agentName string) string {
	t.Helper()
	ctx := context.Background()
	agent := &models.Agent{Name: agentName}
	require.NoError(t, repo.CreateAgent(ctx, agent))
	profile := &models.AgentProfile{
		AgentID: agent.ID, Name: "Full", AgentDisplayName: "Agent", Model: "start-v1", FallbackModel: "fallback-v1",
		Mode: "plan", RequireExactModel: true, AllowIndexing: true, Enabled: true, CommandPrefix: "wrap --",
		ConfigOptions: map[string]string{"effort": "high"},
		CLIFlags:      []models.CLIFlag{{Flag: "--verbose", Enabled: true}},
		EnvVars:       []models.ProfileEnvVar{{Key: "REGION", Value: "eu"}, {Key: "TOKEN", SecretID: "secret-1"}},
	}
	require.NoError(t, repo.CreateAgentProfile(ctx, profile))
	return profile.ID
}

// profileRow reads every column, so a new one is covered without a change here.
func profileRow(t *testing.T, db *sqlx.DB, id string) map[string]any {
	t.Helper()
	row := map[string]any{}
	require.NoError(t, db.QueryRowx(db.Rebind("SELECT * FROM agent_profiles WHERE id = ?"), id).MapScan(row))
	return row
}
