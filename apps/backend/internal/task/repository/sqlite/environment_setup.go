package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/agent/profileenv"
	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

const environmentSetupSchemaDDL = `
	CREATE TABLE IF NOT EXISTS executor_environment_setup_revisions (
		id TEXT PRIMARY KEY,
		executor_profile_id TEXT NOT NULL,
		run_id TEXT NOT NULL DEFAULT '',
		source TEXT NOT NULL DEFAULT 'manual',
		status TEXT NOT NULL,
		shared_script TEXT NOT NULL DEFAULT '',
		repositories TEXT NOT NULL DEFAULT '[]',
		required_secrets TEXT NOT NULL DEFAULT '[]',
		secret_bindings TEXT NOT NULL DEFAULT '[]',
		summary TEXT NOT NULL DEFAULT '',
		digest TEXT NOT NULL DEFAULT '',
		approved_by TEXT NOT NULL DEFAULT '',
		approved_at TIMESTAMP,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_env_setup_revisions_profile
		ON executor_environment_setup_revisions(executor_profile_id, created_at DESC);

	CREATE UNIQUE INDEX IF NOT EXISTS uniq_env_setup_active_revision
		ON executor_environment_setup_revisions(executor_profile_id)
		WHERE status = 'active';

	CREATE UNIQUE INDEX IF NOT EXISTS uniq_env_setup_open_revision
		ON executor_environment_setup_revisions(executor_profile_id)
		WHERE status IN ('proposed', 'checking', 'failed');

	CREATE TABLE IF NOT EXISTS executor_environment_setup_runs (
		id TEXT PRIMARY KEY,
		executor_profile_id TEXT NOT NULL,
		workspace_id TEXT NOT NULL DEFAULT '',
		task_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		agent_profile_ids TEXT NOT NULL DEFAULT '[]',
		extra_instructions TEXT NOT NULL DEFAULT '',
		created_by TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_env_setup_runs_profile
		ON executor_environment_setup_runs(executor_profile_id, created_at DESC);

	CREATE UNIQUE INDEX IF NOT EXISTS uniq_env_setup_active_run
		ON executor_environment_setup_runs(executor_profile_id)
		WHERE status IN ('starting', 'active');

	CREATE INDEX IF NOT EXISTS idx_env_setup_runs_task
		ON executor_environment_setup_runs(task_id);

	CREATE TABLE IF NOT EXISTS executor_environment_setup_checks (
		id TEXT PRIMARY KEY,
		executor_profile_id TEXT NOT NULL,
		revision_id TEXT NOT NULL DEFAULT '',
		kind TEXT NOT NULL,
		status TEXT NOT NULL,
		task_id TEXT NOT NULL DEFAULT '',
		agent_profile_ids TEXT NOT NULL DEFAULT '[]',
		steps TEXT NOT NULL DEFAULT '[]',
		cleanup_error TEXT NOT NULL DEFAULT '',
		error_message TEXT NOT NULL DEFAULT '',
		created_at TIMESTAMP NOT NULL,
		updated_at TIMESTAMP NOT NULL,
		started_at TIMESTAMP,
		finished_at TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_env_setup_checks_profile
		ON executor_environment_setup_checks(executor_profile_id, created_at DESC);

	CREATE UNIQUE INDEX IF NOT EXISTS uniq_env_setup_running_check
		ON executor_environment_setup_checks(executor_profile_id)
		WHERE status = 'running';

	CREATE TABLE IF NOT EXISTS executor_environment_agent_results (
		executor_profile_id TEXT NOT NULL,
		agent_profile_id TEXT NOT NULL,
		installed TEXT NOT NULL DEFAULT 'not_run',
		signed_in TEXT NOT NULL DEFAULT 'not_run',
		prompted TEXT NOT NULL DEFAULT 'not_run',
		unsupported INTEGER NOT NULL DEFAULT 0,
		message TEXT NOT NULL DEFAULT '',
		config_fingerprint TEXT NOT NULL DEFAULT '',
		checked_at TIMESTAMP NOT NULL,
		PRIMARY KEY (executor_profile_id, agent_profile_id)
	);
`

func (r *Repository) initEnvironmentSetupSchema() error {
	if _, err := r.db.ExecContext(r.migrationContext(), environmentSetupSchemaDDL); err != nil {
		return err
	}
	for _, migration := range []struct{ name, query string }{
		{"executor_environment_setup_runs.active_index_v2", `DROP INDEX IF EXISTS uniq_env_setup_active_run`},
		{"executor_environment_setup_runs.live_index", `CREATE UNIQUE INDEX IF NOT EXISTS uniq_env_setup_active_run ON executor_environment_setup_runs(executor_profile_id) WHERE status IN ('starting', 'active')`},
		{"executor_environment_setup_runs.launch_error", `ALTER TABLE executor_environment_setup_runs ADD COLUMN launch_error TEXT NOT NULL DEFAULT ''`},
		{"executor_environment_setup_runs.cleanup_error", `ALTER TABLE executor_environment_setup_runs ADD COLUMN cleanup_error TEXT NOT NULL DEFAULT ''`},
		{"executor_environment_setup_revisions.source_task_id", `ALTER TABLE executor_environment_setup_revisions ADD COLUMN source_task_id TEXT NOT NULL DEFAULT ''`},
		{"executor_environment_setup_revisions.source_session_id", `ALTER TABLE executor_environment_setup_revisions ADD COLUMN source_session_id TEXT NOT NULL DEFAULT ''`},
		{"executor_environment_setup_revisions.prepare_script", `ALTER TABLE executor_environment_setup_revisions ADD COLUMN prepare_script TEXT`},
		{"executor_environment_setup_revisions.base_prepare_script", `ALTER TABLE executor_environment_setup_revisions ADD COLUMN base_prepare_script TEXT`},
	} {
		if err := r.migrate.Apply(migration.name, migration.query); err != nil {
			return err
		}
	}
	return nil
}

func deleteEnvironmentSetupForProfileTx(ctx context.Context, tx *sqlx.Tx, profileID string) error {
	for _, table := range []string{
		"executor_environment_setup_revisions",
		"executor_environment_setup_runs",
		"executor_environment_setup_checks",
		"executor_environment_agent_results",
	} {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM `+table+` WHERE executor_profile_id = ?`), profileID); err != nil {
			return err
		}
	}
	return nil
}

const environmentSetupRevisionColumns = `id, executor_profile_id, run_id, source_task_id, source_session_id, prepare_script, base_prepare_script, source, status, shared_script,
	repositories, required_secrets, secret_bindings, summary, digest, approved_by, approved_at, created_at, updated_at`

func scanEnvironmentSetupRevision(scanner interface{ Scan(...any) error }) (*models.EnvironmentSetupRevision, error) {
	var revision models.EnvironmentSetupRevision
	var repositoriesJSON, requiredJSON, bindingsJSON string
	var approvedAt sql.NullTime
	var prepareScript, basePrepareScript sql.NullString
	if err := scanner.Scan(
		&revision.ID, &revision.ExecutorProfileID, &revision.RunID, &revision.SourceTaskID, &revision.SourceSessionID,
		&prepareScript, &basePrepareScript, &revision.Source, &revision.Status,
		&revision.SharedScript, &repositoriesJSON, &requiredJSON, &bindingsJSON, &revision.Summary,
		&revision.Digest, &revision.ApprovedBy, &approvedAt, &revision.CreatedAt, &revision.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if prepareScript.Valid {
		revision.PrepareScript = &prepareScript.String
	}
	if basePrepareScript.Valid {
		revision.BasePrepareScript = &basePrepareScript.String
	}
	if approvedAt.Valid {
		value := approvedAt.Time
		revision.ApprovedAt = &value
	}
	if err := decodeEnvironmentSetupJSON(repositoriesJSON, &revision.Repositories); err != nil {
		return nil, fmt.Errorf("decode environment setup repositories: %w", err)
	}
	if err := decodeEnvironmentSetupJSON(requiredJSON, &revision.RequiredSecrets); err != nil {
		return nil, fmt.Errorf("decode environment setup secrets: %w", err)
	}
	if err := decodeEnvironmentSetupJSON(bindingsJSON, &revision.SecretBindings); err != nil {
		return nil, fmt.Errorf("decode environment setup bindings: %w", err)
	}
	normalizeEnvironmentSetupRevision(&revision)
	return &revision, nil
}

func normalizeEnvironmentSetupRevision(revision *models.EnvironmentSetupRevision) {
	if revision.Repositories == nil {
		revision.Repositories = []models.EnvironmentSetupRepository{}
	}
	if revision.RequiredSecrets == nil {
		revision.RequiredSecrets = []models.EnvironmentSetupRequiredSecret{}
	}
	if revision.SecretBindings == nil {
		revision.SecretBindings = []models.EnvironmentSetupSecretBinding{}
	}
}

func stringPointerValue(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func decodeEnvironmentSetupJSON(raw string, out any) error {
	if raw == "" || raw == jsonNull {
		return nil
	}
	return json.Unmarshal([]byte(raw), out)
}

func (r *Repository) CreateEnvironmentSetupRevision(ctx context.Context, revision *models.EnvironmentSetupRevision) error {
	if revision == nil {
		return errors.New("environment setup revision is required")
	}
	normalizeEnvironmentSetupRevision(revision)
	if revision.ID == "" {
		revision.ID = newEnvironmentSetupID()
	}
	if revision.Status == "" {
		revision.Status = models.EnvironmentSetupRevisionProposed
	}
	if revision.Source == "" {
		revision.Source = "manual"
	}
	revision.RefreshDigest()
	now := time.Now().UTC()
	revision.CreatedAt = now
	revision.UpdatedAt = now
	repositoriesJSON, err := json.Marshal(revision.Repositories)
	if err != nil {
		return err
	}
	requiredJSON, err := json.Marshal(revision.RequiredSecrets)
	if err != nil {
		return err
	}
	bindingsJSON, err := json.Marshal(revision.SecretBindings)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		INSERT INTO executor_environment_setup_revisions (`+environmentSetupRevisionColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), revision.ID, revision.ExecutorProfileID, revision.RunID, revision.SourceTaskID, revision.SourceSessionID,
		stringPointerValue(revision.PrepareScript), stringPointerValue(revision.BasePrepareScript),
		revision.Source, revision.Status,
		revision.SharedScript, string(repositoriesJSON), string(requiredJSON), string(bindingsJSON),
		revision.Summary, revision.Digest, revision.ApprovedBy, revision.ApprovedAt,
		revision.CreatedAt, revision.UpdatedAt); err != nil {
		return environmentSetupConflictError(err)
	}
	if err := trimEnvironmentSetupRevisionsTx(ctx, tx, revision.ExecutorProfileID); err != nil {
		return err
	}
	return tx.Commit()
}

func newEnvironmentSetupID() string { return uuid.NewString() }

func (r *Repository) GetEnvironmentSetupRevision(ctx context.Context, id string) (*models.EnvironmentSetupRevision, error) {
	revision, err := scanEnvironmentSetupRevision(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions WHERE id = ?`), id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrEnvironmentSetupRevisionNotFound
	}
	return revision, err
}

// GetOpenEnvironmentSetupRevision returns the profile's single proposed,
// checking or failed revision.
func (r *Repository) GetOpenEnvironmentSetupRevision(ctx context.Context, profileID string) (*models.EnvironmentSetupRevision, error) {
	revision, err := scanEnvironmentSetupRevision(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions
		 WHERE executor_profile_id = ? AND status IN ('proposed', 'checking', 'failed')
		 ORDER BY created_at DESC LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return revision, err
}

// GetActiveEnvironmentSetupRevision returns the profile's active saved setup.
func (r *Repository) GetActiveEnvironmentSetupRevision(ctx context.Context, profileID string) (*models.EnvironmentSetupRevision, error) {
	revision, err := scanEnvironmentSetupRevision(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions
		 WHERE executor_profile_id = ? AND status = 'active' LIMIT 1`), profileID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return revision, err
}

// GetEnvironmentSetupRevisionByRun returns the latest proposal created by a
// setup run.
func (r *Repository) GetEnvironmentSetupRevisionByRun(ctx context.Context, runID string) (*models.EnvironmentSetupRevision, error) {
	revision, err := scanEnvironmentSetupRevision(r.ro.QueryRowContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions
		 WHERE run_id = ? ORDER BY created_at DESC LIMIT 1`), runID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return revision, err
}

// ListEnvironmentSetupRevisions returns history newest first. The list keeps
// the active revision, the open revision and the last 20 other revisions.
func (r *Repository) ListEnvironmentSetupRevisions(ctx context.Context, profileID string) ([]*models.EnvironmentSetupRevision, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions
		 WHERE executor_profile_id = ? ORDER BY created_at DESC, id DESC LIMIT 64`), profileID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	revisions := make([]*models.EnvironmentSetupRevision, 0)
	for rows.Next() {
		revision, scanErr := scanEnvironmentSetupRevision(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		revisions = append(revisions, revision)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return retainEnvironmentSetupHistory(revisions), nil
}

func retainEnvironmentSetupHistory(revisions []*models.EnvironmentSetupRevision) []*models.EnvironmentSetupRevision {
	kept := make([]*models.EnvironmentSetupRevision, 0, len(revisions))
	historical := 0
	for _, revision := range revisions {
		switch revision.Status {
		case models.EnvironmentSetupRevisionActive, models.EnvironmentSetupRevisionProposed,
			models.EnvironmentSetupRevisionChecking, models.EnvironmentSetupRevisionFailed:
			kept = append(kept, revision)
		default:
			if historical < 20 {
				historical++
				kept = append(kept, revision)
			}
		}
	}
	return kept
}

func trimEnvironmentSetupRevisionsTx(ctx context.Context, tx *sqlx.Tx, profileID string) error {
	rows, err := tx.QueryContext(ctx, tx.Rebind(`
		SELECT id, status FROM executor_environment_setup_revisions
		WHERE executor_profile_id = ? ORDER BY created_at DESC, id DESC
	`), profileID)
	if err != nil {
		return err
	}
	var remove []string
	historical := 0
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			_ = rows.Close()
			return err
		}
		switch models.EnvironmentSetupRevisionStatus(status) {
		case models.EnvironmentSetupRevisionActive, models.EnvironmentSetupRevisionProposed,
			models.EnvironmentSetupRevisionChecking, models.EnvironmentSetupRevisionFailed:
		default:
			historical++
			if historical > 20 {
				remove = append(remove, id)
			}
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range remove {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`DELETE FROM executor_environment_setup_revisions WHERE id = ?`), id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) DiscardOpenEnvironmentSetupRevisions(ctx context.Context, profileID, exceptID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_revisions SET status = 'discarded', updated_at = ?
		WHERE executor_profile_id = ? AND id != ? AND status IN ('proposed', 'failed')
	`), time.Now().UTC(), profileID, exceptID)
	return err
}

// UpdateEnvironmentSetupRevisionStatus is a conditional status transition.
func (r *Repository) UpdateEnvironmentSetupRevisionStatus(
	ctx context.Context,
	id string,
	from []models.EnvironmentSetupRevisionStatus,
	to models.EnvironmentSetupRevisionStatus,
) error {
	query := `UPDATE executor_environment_setup_revisions SET status = ?, updated_at = ? WHERE id = ?`
	args := []any{to, time.Now().UTC(), id}
	if len(from) > 0 {
		query += ` AND status IN (`
		for index, status := range from {
			if index > 0 {
				query += ","
			}
			query += "?"
			args = append(args, status)
		}
		query += ")"
	}
	result, err := r.db.ExecContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return environmentSetupConflictError(err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return models.ErrEnvironmentSetupRevisionChanged
	}
	return nil
}

// SetEnvironmentSetupRevisionChecking verifies the exact digest and moves an
// open revision into checking with its approved secret bindings.
func (r *Repository) SetEnvironmentSetupRevisionChecking(
	ctx context.Context,
	id, digest, approvedBy string,
	bindings []models.EnvironmentSetupSecretBinding,
) (*models.EnvironmentSetupRevision, error) {
	if bindings == nil {
		bindings = []models.EnvironmentSetupSecretBinding{}
	}
	bindingsJSON, err := json.Marshal(bindings)
	if err != nil {
		return nil, err
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	var profileID string
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT executor_profile_id FROM executor_environment_setup_revisions WHERE id = ?
	`), id).Scan(&profileID); errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrEnvironmentSetupRevisionNotFound
	} else if err != nil {
		return nil, err
	}
	_, _, currentPrepareScript, err := lockEnvironmentSetupProfileTx(ctx, tx, profileID)
	if err != nil {
		return nil, err
	}
	revision, err := scanEnvironmentSetupRevision(tx.QueryRowContext(ctx, tx.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions WHERE id = ?`), id))
	if err != nil {
		return nil, err
	}
	if revision.Digest != digest ||
		(revision.Status != models.EnvironmentSetupRevisionProposed && revision.Status != models.EnvironmentSetupRevisionFailed) {
		return nil, models.ErrEnvironmentSetupRevisionChanged
	}
	if revision.PrepareScript != nil &&
		(revision.BasePrepareScript == nil || *revision.BasePrepareScript != currentPrepareScript) {
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			UPDATE executor_environment_setup_revisions SET status = 'failed', updated_at = ? WHERE id = ?
		`), time.Now().UTC(), id); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, models.ErrEnvironmentSetupPrepareScriptChanged
	}
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE executor_environment_setup_revisions
		SET status = 'checking', secret_bindings = ?, approved_by = ?, approved_at = ?, updated_at = ?
		WHERE id = ? AND digest = ? AND status IN ('proposed', 'failed')
	`), string(bindingsJSON), approvedBy, now, now, id, digest)
	if err != nil {
		return nil, environmentSetupConflictError(err)
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, models.ErrEnvironmentSetupRevisionChanged
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetEnvironmentSetupRevision(ctx, id)
}

// ActivateEnvironmentSetupRevision merges the revision's secret bindings into
// the executor profile and marks the revision active in one transaction.
func (r *Repository) ActivateEnvironmentSetupRevision(
	ctx context.Context,
	profileID, revisionID string,
	bindings []models.EnvironmentSetupSecretBinding,
	expectedCredentialEnv *[]models.ProfileEnvVar,
) (*models.ExecutorProfile, *models.EnvironmentSetupRevision, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	currentEnv, config, currentPrepareScript, err := lockEnvironmentSetupProfileTx(ctx, tx, profileID)
	if err != nil {
		return nil, nil, err
	}
	mergedEnv := mergeEnvironmentSetupBindings(currentEnv, bindings)
	if expectedCredentialEnv != nil && profileenv.SlotSourcesChanged(*expectedCredentialEnv, currentEnv, mergedEnv) {
		return nil, nil, models.ErrProfileCredentialSourcesChanged
	}
	revision, err := requireCheckingRevisionTx(ctx, tx, profileID, revisionID)
	if err != nil {
		return nil, nil, err
	}
	if revision.PrepareScript != nil &&
		(revision.BasePrepareScript == nil || *revision.BasePrepareScript != currentPrepareScript) {
		return nil, nil, models.ErrEnvironmentSetupPrepareScriptChanged
	}
	now := time.Now().UTC()
	revision, err = activateCheckedRevisionTx(ctx, tx, profileID, revision, bindings, mergedEnv, now)
	if err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, err
	}
	profile := &models.ExecutorProfile{
		ID:            profileID,
		Config:        config,
		EnvVars:       mergedEnv,
		PrepareScript: currentPrepareScript,
		UpdatedAt:     now,
	}
	if revision.PrepareScript != nil {
		profile.PrepareScript = *revision.PrepareScript
	}
	return profile, revision, nil
}

// lockEnvironmentSetupProfileTx reads the profile's environment and config for
// an update in the same transaction.
func lockEnvironmentSetupProfileTx(ctx context.Context, tx *sqlx.Tx, profileID string) ([]models.ProfileEnvVar, map[string]string, string, error) {
	query := `SELECT env_vars, config, prepare_script FROM executor_profiles WHERE id = ?`
	if dialect.IsPostgres(tx.DriverName()) {
		query += forUpdateClause
	}
	var envVarsJSON sql.NullString
	var configJSON string
	var prepareScript string
	if err := tx.QueryRowContext(ctx, tx.Rebind(query), profileID).Scan(&envVarsJSON, &configJSON, &prepareScript); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, "", fmt.Errorf("%w: %s", repoerrors.ErrExecutorProfileNotFound, profileID)
		}
		return nil, nil, "", err
	}
	var envVars []models.ProfileEnvVar
	if envVarsJSON.Valid && envVarsJSON.String != "" && envVarsJSON.String != jsonNull {
		if err := json.Unmarshal([]byte(envVarsJSON.String), &envVars); err != nil {
			return nil, nil, "", fmt.Errorf("decode executor profile env vars: %w", err)
		}
	}
	config := map[string]string{}
	if configJSON != "" && configJSON != "{}" {
		_ = json.Unmarshal([]byte(configJSON), &config)
	}
	return envVars, config, prepareScript, nil
}

func requireCheckingRevisionTx(ctx context.Context, tx *sqlx.Tx, profileID, revisionID string) (*models.EnvironmentSetupRevision, error) {
	revision, err := scanEnvironmentSetupRevision(tx.QueryRowContext(ctx, tx.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions WHERE id = ?`), revisionID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, models.ErrEnvironmentSetupRevisionNotFound
	}
	if err != nil {
		return nil, err
	}
	if revision.ExecutorProfileID != profileID {
		return nil, models.ErrEnvironmentSetupRevisionNotFound
	}
	if revision.Status != models.EnvironmentSetupRevisionChecking {
		return nil, models.ErrEnvironmentSetupRevisionChanged
	}
	return revision, nil
}

func activateCheckedRevisionTx(
	ctx context.Context,
	tx *sqlx.Tx,
	profileID string,
	revision *models.EnvironmentSetupRevision,
	bindings []models.EnvironmentSetupSecretBinding,
	mergedEnv []models.ProfileEnvVar,
	now time.Time,
) (*models.EnvironmentSetupRevision, error) {
	if _, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE executor_environment_setup_revisions
		SET status = 'superseded', updated_at = ?
		WHERE executor_profile_id = ? AND status = 'active' AND id != ?
	`), now, profileID, revision.ID); err != nil {
		return nil, err
	}
	mergedJSON, err := json.Marshal(mergedEnv)
	if err != nil {
		return nil, err
	}
	query := `UPDATE executor_profiles SET env_vars = ?, updated_at = ? WHERE id = ?`
	args := []any{string(mergedJSON), now, profileID}
	if revision.PrepareScript != nil {
		query = `UPDATE executor_profiles SET env_vars = ?, prepare_script = ?, updated_at = ? WHERE id = ?`
		args = []any{string(mergedJSON), *revision.PrepareScript, now, profileID}
	}
	if _, err := tx.ExecContext(ctx, tx.Rebind(query), args...); err != nil {
		return nil, err
	}
	bindingsJSON, err := json.Marshal(nonNilSecretBindings(bindings))
	if err != nil {
		return nil, err
	}
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE executor_environment_setup_revisions
		SET status = 'active', secret_bindings = ?, updated_at = ?
		WHERE id = ? AND status = 'checking'
	`), string(bindingsJSON), now, revision.ID)
	if err != nil {
		return nil, environmentSetupConflictError(err)
	}
	if affected, _ := result.RowsAffected(); affected == 0 {
		return nil, models.ErrEnvironmentSetupRevisionChanged
	}
	return scanEnvironmentSetupRevision(tx.QueryRowContext(ctx, tx.Rebind(
		`SELECT `+environmentSetupRevisionColumns+` FROM executor_environment_setup_revisions WHERE id = ?`), revision.ID))
}

func nonNilSecretBindings(bindings []models.EnvironmentSetupSecretBinding) []models.EnvironmentSetupSecretBinding {
	if bindings == nil {
		return []models.EnvironmentSetupSecretBinding{}
	}
	return bindings
}

func mergeEnvironmentSetupBindings(current []models.ProfileEnvVar, bindings []models.EnvironmentSetupSecretBinding) []models.ProfileEnvVar {
	merged := append([]models.ProfileEnvVar(nil), current...)
	for _, binding := range bindings {
		if binding.Key == "" || binding.SecretID == "" {
			continue
		}
		updated := false
		for index := range merged {
			if merged[index].Key == binding.Key {
				merged[index].SecretID = binding.SecretID
				merged[index].Value = ""
				merged[index].WorkspaceSecretSlotID = ""
				updated = true
				break
			}
		}
		if !updated {
			merged = append(merged, models.ProfileEnvVar{
				Key:      binding.Key,
				SecretID: binding.SecretID,
			})
		}
	}
	return merged
}

// RemoveActiveEnvironmentSetupRevision clears the profile's active setup.
// Later environments stop running it; earlier revisions stay in history.
func (r *Repository) RemoveActiveEnvironmentSetupRevision(ctx context.Context, profileID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE executor_environment_setup_revisions SET status = 'discarded', updated_at = ?
		WHERE executor_profile_id = ? AND status = 'active'
	`), time.Now().UTC(), profileID)
	return err
}

func environmentSetupConflictError(err error) error {
	if err == nil {
		return nil
	}
	text := err.Error()
	switch {
	case strings.Contains(text, "uniq_env_setup_active_run") ||
		strings.Contains(text, "executor_environment_setup_runs.executor_profile_id"):
		return models.ErrEnvironmentSetupRunActive
	case strings.Contains(text, "uniq_env_setup_running_check") ||
		strings.Contains(text, "executor_environment_setup_checks.executor_profile_id"):
		return models.ErrEnvironmentSetupCheckRunning
	case strings.Contains(text, "uniq_env_setup_open_revision") ||
		strings.Contains(text, "uniq_env_setup_active_revision") ||
		strings.Contains(text, "executor_environment_setup_revisions.executor_profile_id"):
		return models.ErrEnvironmentSetupRevisionChanged
	default:
		return err
	}
}
