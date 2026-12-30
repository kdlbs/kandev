package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/executors/authmode"
	"github.com/kandev/kandev/internal/executors/spritelogin"
	"github.com/kandev/kandev/internal/task/models"
	"maps"
)

// UpdateExecutorProfileWithScriptIntent writes explicit scripts and captures
// this commit's script pair without a later profile read.
func (r *Repository) UpdateExecutorProfileWithScriptIntent(ctx context.Context, profile *models.ExecutorProfile, intent models.ExecutorProfileScriptIntent) error {
	return r.updateExecutorProfile(ctx, profile, intent, nil)
}

func (r *Repository) updateExecutorProfile(ctx context.Context, profile *models.ExecutorProfile, intent models.ExecutorProfileScriptIntent, expected *time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	envJSON, err := json.Marshal(profile.EnvVars)
	if err != nil {
		return fmt.Errorf("failed to serialize profile env_vars: %w", err)
	}
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := ctx.Err(); err != nil {
		return err
	}
	owner, err := r.profileOwnershipForUpdateTx(ctx, tx, profile)
	if err != nil {
		return err
	}
	if err := checkExecutorProfileCredentialSources(ctx, tx, profile); err != nil {
		return err
	}
	configJSON, err := r.profileConfigForUpdate(ctx, tx, profile)
	if err != nil {
		return err
	}
	query, args := profileUpdateQuery(profile, intent, owner, string(configJSON), string(envJSON), expected)
	rows, err := tx.QueryContext(ctx, r.db.Rebind(query), args...)
	if err != nil {
		return err
	}
	committed, err := scanCommittedProfileScripts(rows, profile.ID)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	profile.PrepareScript = committed.PrepareScript
	profile.CleanupScript = committed.CleanupScript
	profile.UpdatedAt = committed.UpdatedAt
	profile.OwnerUserID = committed.OwnerUserID
	profile.Config = committed.Config
	profile.ConfigOmitted = false
	profile.OwnershipIntent = nil
	profile.ExpectedCredentialEnv = nil
	return nil
}

// profileConfigForUpdate serializes the config and checks and completes it
// against the committed one. The read shares the update transaction so a
// concurrent save cannot be lost between the caller's profile load and this
// write.
func (r *Repository) profileConfigForUpdate(ctx context.Context, tx *sqlx.Tx, profile *models.ExecutorProfile) (string, error) {
	stored, err := r.committedProfileConfig(ctx, tx, profile.ID)
	if err != nil {
		return "", err
	}
	config := profile.Config
	if stored != nil {
		config = preserveCommittedConfig(profile, stored)
	}
	if profile.DevcontainerLocked {
		if err := models.CheckDevcontainerLocked(config, stored); err != nil {
			return "", err
		}
	}
	serialized, err := json.Marshal(config)
	if err != nil {
		return "", fmt.Errorf("failed to serialize profile config: %w", err)
	}
	return string(serialized), nil
}

// committedProfileConfig returns nil for a config that is empty or unreadable,
// and for a missing profile, which the UPDATE reports.
func (r *Repository) committedProfileConfig(ctx context.Context, tx *sqlx.Tx, id string) (map[string]string, error) {
	var raw string
	err := tx.GetContext(ctx, &raw, r.db.Rebind(`SELECT config FROM executor_profiles WHERE id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var stored map[string]string
	if raw == "" || json.Unmarshal([]byte(raw), &stored) != nil {
		return nil, nil
	}
	return stored, nil
}

// preserveCommittedConfig keeps a stored agent auth mode when the replacement
// omits the key. A save that omits the config also keeps the values that must
// not return to an older state.
func preserveCommittedConfig(profile *models.ExecutorProfile, stored map[string]string) map[string]string {
	config := maps.Clone(profile.Config)
	if config == nil {
		config = make(map[string]string)
	}
	var keys []string
	if _, explicit := config[authmode.ConfigKey]; !explicit || profile.ConfigOmitted {
		if _, ok := stored[authmode.ConfigKey]; ok {
			keys = append(keys, authmode.ConfigKey)
		}
	}
	if profile.ConfigOmitted {
		keys = append(append(keys, spritelogin.Key), models.DevcontainerConfigKeys...)
	}
	for _, key := range keys {
		delete(config, key)
		if value, ok := stored[key]; ok {
			config[key] = value
		}
	}
	return config
}

func scanCommittedProfileScripts(rows *sql.Rows, id string) (*models.ExecutorProfile, error) {
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("executor profile not found: %s", id)
	}
	var committed models.ExecutorProfile
	var committedConfig string
	if err := rows.Scan(&committed.PrepareScript, &committed.CleanupScript, &committed.UpdatedAt, &committed.OwnerUserID, &committedConfig); err != nil {
		return nil, err
	}
	if strings.TrimSpace(committedConfig) != "" && committedConfig != "{}" {
		if err := json.Unmarshal([]byte(committedConfig), &committed.Config); err != nil {
			return nil, fmt.Errorf("executor profile %s returned an invalid committed config", id)
		}
	}
	if rows.Next() {
		return nil, fmt.Errorf("multiple executor profiles returned for %s", id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return &committed, nil
}

func profileUpdateQuery(profile *models.ExecutorProfile, intent models.ExecutorProfileScriptIntent, owner, configJSON, envJSON string, expected *time.Time) (string, []any) {
	query := `UPDATE executor_profiles SET name = ?, mcp_policy = ?, config = ?, env_vars = ?, updated_at = ?, owner_user_id = NULLIF(?, '')`
	args := []any{profile.Name, profile.McpPolicy, configJSON, envJSON, time.Now().UTC(), owner}
	if intent.PrepareScript != nil {
		query += ", prepare_script = ?"
		args = append(args, *intent.PrepareScript)
	}
	if intent.CleanupScript != nil {
		query += ", cleanup_script = ?"
		args = append(args, *intent.CleanupScript)
	}
	query += " WHERE id = ?"
	args = append(args, profile.ID)
	if expected != nil {
		query += " AND updated_at = ?"
		args = append(args, *expected)
	}
	query += " RETURNING prepare_script, cleanup_script, updated_at, COALESCE(owner_user_id, ''), config"
	return query, args
}
