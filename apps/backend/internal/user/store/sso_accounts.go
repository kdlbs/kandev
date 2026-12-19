package store

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/user/models"
)

// LockUserInAuthTransaction locks an existing account so account eligibility
// remains stable for credentials written by the same transaction.
func LockUserInAuthTransaction(ctx context.Context, tx *sqlx.Tx, userID string) (*models.User, error) {
	query := `SELECT ` + userColumns + ` FROM users WHERE id = ?`
	if dialect.IsPostgres(tx.DriverName()) {
		query += ` FOR UPDATE`
	}
	return scanUser(tx.QueryRowContext(ctx, tx.Rebind(query), userID))
}

// InsertUserIfEmailAvailable never resolves an existing email to an account.
// A false result means the email is already owned, including in another tenant.
func InsertUserIfEmailAvailable(ctx context.Context, tx *sqlx.Tx, user *models.User) (bool, error) {
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	result, err := tx.ExecContext(ctx, tx.Rebind(`INSERT INTO users
		(id, email, display_name, role, status, org_id, is_operator, settings, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (email) DO NOTHING`),
		user.ID, user.Email, user.DisplayName, user.Role, user.Status, user.OrgID,
		dialect.BoolToInt(user.IsOperator), newSidebarPresentationJSON, now, now)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

// HasOtherActiveAdmin checks whether the target organization retains another
// active administrator while a mapped role is applied.
func HasOtherActiveAdmin(ctx context.Context, tx *sqlx.Tx, user *models.User) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM users WHERE org_id = ? AND role = ? AND status = ? AND id <> ?
	)`), user.OrgID, models.RoleAdmin, models.StatusActive, user.ID)
	return exists, err
}

// SetAccountRoleStatusInAuthTransaction changes a stored account role without
// projecting SSO mapped administration into the user row.
func SetAccountRoleStatusInAuthTransaction(ctx context.Context, tx *sqlx.Tx, user *models.User, role, status string) error {
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE users SET role = ?, status = ?, updated_at = ? WHERE id = ?`), role, status, now, user.ID)
	if err != nil {
		return err
	}
	if err := checkUserRowsAffected(result, user.ID); err != nil {
		return err
	}
	user.Role, user.Status, user.UpdatedAt = role, status, now
	return nil
}
