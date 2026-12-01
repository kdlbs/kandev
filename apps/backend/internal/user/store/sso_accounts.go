package store

import (
	"context"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/db/dialect"
	"github.com/kandev/kandev/internal/user/models"
)

// LockUserInAuthTransaction locks an existing account so that its tenant and
// active status agree with any credentials written in the transaction.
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
	result, err := insertUser(ctx, tx, user, ` ON CONFLICT (email) DO NOTHING`)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

// HasOtherActiveAdmin reads the target tenant under the shared auth mutation guard.
func HasOtherActiveAdmin(ctx context.Context, tx *sqlx.Tx, user *models.User) (bool, error) {
	var exists bool
	err := tx.GetContext(ctx, &exists, tx.Rebind(`SELECT EXISTS (
		SELECT 1 FROM users WHERE org_id = ? AND role = ? AND status = ? AND id <> ?
	)`), user.OrgID, models.RoleAdmin, models.StatusActive, user.ID)
	return exists, err
}

func SetAccountRoleStatusInAuthTransaction(ctx context.Context, tx *sqlx.Tx, user *models.User, role, status string) error {
	now := time.Now().UTC()
	result, err := tx.ExecContext(ctx, tx.Rebind(`UPDATE users SET role = ?, status = ?, updated_at = ?
		WHERE id = ?`), role, status, now, user.ID)
	if err != nil {
		return err
	}
	if err := checkUserRowsAffected(result, user.ID); err != nil {
		return err
	}
	user.Role, user.Status, user.UpdatedAt = role, status, now
	return nil
}
