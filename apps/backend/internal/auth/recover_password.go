package auth

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/org"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var errRecoveryAuthority = errors.New("target must be an existing active recovery authority; if none exists, restore a known-good backup")

// RecoverPassword is for the offline launcher under the backend ownership lock.
// Do not initialize the database or consult startup overrides or an external IdP.
func RecoverPassword(ctx context.Context, writer *sqlx.DB, multiTenancy bool, userID, password string) error {
	if len(password) < minPasswordLength {
		return errors.New("password must be at least eight characters")
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return store.WithAuthMutation(ctx, writer, func(tx *sqlx.Tx) error {
		complete, err := store.SetupCompletedInTransaction(ctx, tx)
		if err != nil {
			return err
		}
		if !complete {
			return errors.New("password recovery requires completed setup")
		}
		user, err := userstore.LockUserInAuthTransaction(ctx, tx, userID)
		if errors.Is(err, sql.ErrNoRows) {
			return errRecoveryAuthority
		}
		if err != nil {
			return err
		}
		if err := checkRecoveryAuthority(ctx, tx, user, multiTenancy); err != nil {
			return err
		}
		err = store.UpdateLocalPasswordInTransaction(ctx, tx, user.ID, hash)
		if errors.Is(err, store.ErrNotFound) {
			err = store.InsertLocalPasswordInTransaction(ctx, tx, user.ID, user.Email, hash)
		}
		if err != nil {
			return err
		}
		return store.RevokeUserSessionsInTransaction(ctx, tx, user.ID, "")
	})
}

func checkRecoveryAuthority(ctx context.Context, tx *sqlx.Tx, user *usermodels.User, multiTenancy bool) error {
	if user.Status != usermodels.StatusActive || user.Email == "" {
		return errRecoveryAuthority
	}
	if !multiTenancy {
		if user.Role == usermodels.RoleAdmin {
			return nil
		}
		return errRecoveryAuthority
	}
	if !user.IsOperator {
		return errRecoveryAuthority
	}
	active, err := org.ActiveInAuthTransaction(ctx, tx, user.OrgID)
	if err != nil {
		return err
	}
	if !active {
		return errRecoveryAuthority
	}
	return nil
}
