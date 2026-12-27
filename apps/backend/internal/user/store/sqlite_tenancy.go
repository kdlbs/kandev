package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/user/models"
)

// Tenancy operations: assigning accounts to an organization, the instance
// operator tier, and removing an organization's accounts.
//
// Split from sqlite.go because that file is already at the 800-line limit.

// SetUserOrg assigns a user to an organization. A user belongs to exactly one
// org, and this is the only way a user's org changes: there is no transfer
// flow, because moving a person between tenants would leave their workspaces
// behind in the old one.
func (r *sqliteRepository) SetUserOrg(ctx context.Context, id, orgID string) error {
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE users SET org_id = ?, updated_at = ? WHERE id = ?
	`), orgID, time.Now().UTC(), id)
	return err
}

// AssignUsersWithoutOrg puts every account that has no organization into the
// given one. It is the user half of the tenancy migration and is idempotent.
func (r *sqliteRepository) AssignUsersWithoutOrg(ctx context.Context, orgID string) (int64, error) {
	result, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE users SET org_id = ? WHERE org_id = '' OR org_id IS NULL
	`), orgID)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// ListUsersByOrg returns the accounts belonging to one organization.
func (r *sqliteRepository) ListUsersByOrg(ctx context.Context, orgID string) ([]*models.User, error) {
	rows, err := r.ro.QueryContext(ctx, r.ro.Rebind(`
		SELECT `+userColumns+` FROM users WHERE org_id = ? ORDER BY created_at ASC, id ASC
	`), orgID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	users := make([]*models.User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// UpdateUserRoleStatusInOrg applies a partial role/status change only within
// the given organization. Omitted fields come from the row read under the
// transaction lock, the last-active-admin guard sees the final state, and
// foreign targets return ErrUserNotFound before any write.
func (r *sqliteRepository) UpdateUserRoleStatusInOrg(
	ctx context.Context, id, orgID, role, status string,
) (*models.User, error) {
	// Waiting for the organization lock must not pin the pre-lock snapshot.
	var opts *sql.TxOptions
	if dialect.IsPostgres(r.db.DriverName()) {
		opts = &sql.TxOptions{Isolation: sql.LevelReadCommitted}
	}
	tx, err := r.db.BeginTxx(ctx, opts)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	if err := lockUserAdminScope(ctx, tx, r.db.DriverName(), orgID); err != nil {
		return nil, err
	}
	target, err := getUserInOrgTx(ctx, tx, id, orgID)
	if err != nil {
		return nil, err
	}
	role, status = resolveRoleStatusTx(target, role, status)
	if err := ensureAnotherActiveAdminTx(ctx, tx, target, orgID, role, status); err != nil {
		return nil, err
	}
	updated, err := updateUserRoleStatusTx(ctx, tx, id, orgID, role, status)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return updated, nil
}

// resolveRoleStatusTx fills omitted fields from the locked target row.
func resolveRoleStatusTx(target *models.User, role, status string) (string, string) {
	if role == "" {
		role = target.Role
	}
	if status == "" {
		status = target.Status
	}
	role = models.NormalizeRole(role)
	if status != models.StatusDisabled {
		status = models.StatusActive
	}
	return role, status
}

// lockUserAdminScope serializes concurrent demotions in one organization.
// SQLite's writer connection already serializes transactions
// (txlock=immediate); PostgreSQL takes a transaction-scoped advisory lock.
func lockUserAdminScope(ctx context.Context, tx *sqlx.Tx, driverName, orgID string) error {
	if !dialect.IsPostgres(driverName) {
		return nil
	}
	_, err := tx.ExecContext(ctx, tx.Rebind(`SELECT pg_advisory_xact_lock(hashtextextended(?, 0))`),
		"user-admin:"+orgID)
	return err
}

func getUserInOrgTx(ctx context.Context, tx *sqlx.Tx, id, orgID string) (*models.User, error) {
	user, err := scanUser(tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT `+userColumns+` FROM users WHERE id = ? AND org_id = ?
	`), id, orgID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	return user, err
}

func ensureAnotherActiveAdminTx(
	ctx context.Context, tx *sqlx.Tx, target *models.User, orgID, role, status string,
) error {
	losesAdmin := target.Role == models.RoleAdmin && target.Status == models.StatusActive &&
		(role != models.RoleAdmin || status != models.StatusActive)
	if !losesAdmin {
		return nil
	}
	var count int
	if err := tx.QueryRowContext(ctx, tx.Rebind(`
		SELECT COUNT(*) FROM users
		WHERE org_id = ? AND id <> ? AND role = ? AND status = ?
	`), orgID, target.ID, models.RoleAdmin, models.StatusActive).Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		return ErrLastActiveAdmin
	}
	return nil
}

func updateUserRoleStatusTx(
	ctx context.Context, tx *sqlx.Tx, id, orgID, role, status string,
) (*models.User, error) {
	result, err := tx.ExecContext(ctx, tx.Rebind(`
		UPDATE users SET role = ?, status = ?, updated_at = ?
		WHERE id = ? AND org_id = ?
	`), role, status, time.Now().UTC(), id, orgID)
	if err != nil {
		return nil, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, ErrUserNotFound
	}
	return getUserInOrgTx(ctx, tx, id, orgID)
}

// SetOperator grants or revokes the instance operator tier.
func (r *sqliteRepository) SetOperator(ctx context.Context, id string, operator bool) error {
	flag := 0
	if operator {
		flag = 1
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`
		UPDATE users SET is_operator = ?, updated_at = ? WHERE id = ?
	`), flag, time.Now().UTC(), id)
	return err
}

// CountOperators reports how many accounts hold the operator tier. Used to
// refuse removing the last one.
func (r *sqliteRepository) CountOperators(ctx context.Context) (int, error) {
	var n int
	err := r.ro.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE is_operator = 1`).Scan(&n)
	return n, err
}

// FirstAdminID returns the oldest active admin account, or "" when there is
// none. Used to grant the operator tier during the tenancy migration.
func (r *sqliteRepository) FirstAdminID(ctx context.Context) (string, error) {
	var id string
	err := r.ro.QueryRowContext(ctx, r.ro.Rebind(`
		SELECT id FROM users WHERE role = 'admin' AND status = 'active'
		ORDER BY created_at ASC, id ASC LIMIT 1
	`)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// DeleteUsersByOrg removes every account belonging to an organization. Called
// only from organization deletion, after that org's data is gone.
func (r *sqliteRepository) DeleteUsersByOrg(ctx context.Context, orgID string) error {
	if orgID == "" {
		return nil
	}
	_, err := r.db.ExecContext(ctx, r.db.Rebind(`DELETE FROM users WHERE org_id = ?`), orgID)
	return err
}
