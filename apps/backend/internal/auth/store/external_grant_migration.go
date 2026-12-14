package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/db/dialect"
)

type inlineExternalAgentGrant struct {
	TokenID     string         `db:"id"`
	WorkspaceID sql.NullString `db:"workspace_id"`
	Access      sql.NullString `db:"access"`
}

func (s *Store) migrateInlineExternalAgentGrants() error {
	columns, err := db.TableColumns(s.db, "auth_api_tokens")
	if err != nil || !columns["workspace_id"] && !columns["access"] {
		return err
	}

	ctx := context.Background()
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if dialect.IsPostgres(tx.DriverName()) {
		// Hold the token rows and schema stable while moving their bindings.
		if _, err := tx.ExecContext(ctx, `LOCK TABLE auth_api_tokens IN ACCESS EXCLUSIVE MODE`); err != nil {
			return err
		}
	}
	columns, err = db.TableColumns(tx, "auth_api_tokens")
	if err != nil {
		return err
	}
	if err := moveInlineExternalAgentGrants(ctx, tx, columns); err != nil {
		return err
	}
	for _, column := range []string{"workspace_id", "access"} {
		if columns[column] {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE auth_api_tokens DROP COLUMN `+column); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func moveInlineExternalAgentGrants(ctx context.Context, tx *sqlx.Tx, columns map[string]bool) error {
	workspaceColumn, accessColumn := "NULL", "NULL"
	if columns["workspace_id"] {
		workspaceColumn = "workspace_id"
	}
	if columns["access"] {
		accessColumn = "access"
	}
	var rows []inlineExternalAgentGrant
	if err := tx.SelectContext(ctx, &rows, fmt.Sprintf(`
		SELECT id, %[1]s AS workspace_id, %[2]s AS access FROM auth_api_tokens
		WHERE %[1]s IS NOT NULL OR %[2]s IS NOT NULL`, workspaceColumn, accessColumn)); err != nil {
		return err
	}
	for _, row := range rows {
		ids := []string{}
		if row.WorkspaceID.Valid {
			ids = append(ids, row.WorkspaceID.String)
		}
		workspaceIDs, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		// Conflicting bindings were already invalid. Preserve that denial.
		if _, err := tx.ExecContext(ctx, tx.Rebind(`
			INSERT INTO auth_external_agent_grants
				(token_id, workspace_mode, access, workspace_ids_json, management_grants_json)
			VALUES (?, ?, ?, ?, '[]')
			ON CONFLICT(token_id) DO UPDATE SET workspace_mode = excluded.workspace_mode,
				access = '', workspace_ids_json = '[]', management_grants_json = '[]'
		`), row.TokenID, externalAgentLegacyWorkspaceMode, row.Access.String, string(workspaceIDs)); err != nil {
			return err
		}
	}
	return nil
}
