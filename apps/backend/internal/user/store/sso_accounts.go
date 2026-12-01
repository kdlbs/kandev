package store

import (
	"context"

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
