package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/profileenv"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func checkExecutorProfileCredentialSources(ctx context.Context, tx *sqlx.Tx, profile *models.ExecutorProfile) error {
	if profile.ExpectedCredentialEnv == nil {
		return nil
	}
	query := `SELECT env_vars FROM executor_profiles WHERE id = ?`
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var raw sql.NullString
	if err := tx.GetContext(ctx, &raw, tx.Rebind(query), profile.ID); err != nil {
		return err
	}
	var current []models.ProfileEnvVar
	if raw.Valid && raw.String != "" && raw.String != jsonNull {
		if err := json.Unmarshal([]byte(raw.String), &current); err != nil {
			return err
		}
	}
	if profileenv.SlotSourcesChanged(*profile.ExpectedCredentialEnv, current, profile.EnvVars) {
		return models.ErrProfileCredentialSourcesChanged
	}
	return nil
}
