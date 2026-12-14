package store

import (
	"context"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/profileenv"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func checkAgentProfileCredentialSources(ctx context.Context, tx *sqlx.Tx, profile *models.AgentProfile) error {
	expected := profile.ExpectedCredentialSources
	if expected == nil {
		return nil
	}
	query := agentProfileSelectColumns + ` WHERE id = ? AND deleted_at IS NULL`
	if dialect.IsPostgres(tx.DriverName()) {
		query += ` FOR UPDATE`
	}
	current, err := scanAgentProfile(tx.QueryRowxContext(ctx, tx.Rebind(query), profile.ID))
	if err != nil {
		return err
	}
	if profileenv.SlotSourcesChanged(expected.EnvVars, current.EnvVars, profile.EnvVars) {
		return taskmodels.ErrProfileCredentialSourcesChanged
	}
	if expected.ProviderAPIKeyWorkspaceSlotID == "" && current.ProviderAPIKeyWorkspaceSlotID == "" && profile.ProviderAPIKeyWorkspaceSlotID == "" {
		return nil
	}
	actual := current.CredentialSources()
	if expected.ProviderKind != actual.ProviderKind || expected.ProviderBaseURL != actual.ProviderBaseURL || expected.ProviderAPIKeySecretID != actual.ProviderAPIKeySecretID || expected.ProviderAPIKeyWorkspaceSlotID != actual.ProviderAPIKeyWorkspaceSlotID {
		return taskmodels.ErrProfileCredentialSourcesChanged
	}
	return nil
}
