package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var ErrPasswordAlreadySet = errors.New("auth: local password already set")

// SetInitialPassword binds the write to the session before hashing.
func (d *BrowserDelivery) SetInitialPassword(r *http.Request, password string) error {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return err
	}
	if !d.isBoundSession(admission) {
		return store.ErrBrowserPredecessorChanged
	}
	if len(password) < minPasswordLength {
		return ErrValidation
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return d.writeInitialPassword(r, admission, hash)
}

func (d *BrowserDelivery) ChangePassword(r *http.Request, current, password string) error {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return err
	}
	if !d.isBoundSession(admission) {
		return store.ErrBrowserPredecessorChanged
	}
	change, err := d.service.preparePasswordChange(r.Context(), admission.Identity.UserID, current, password)
	if err != nil {
		return err
	}
	return d.useBoundSession(r, admission, func(ctx context.Context, tx *sqlx.Tx, _ *usermodels.User) error {
		return change(ctx, tx, admission.Identity.SessionID)
	})
}

func (d *BrowserDelivery) DisconnectIdentity(r *http.Request, id string, available SSOAdapterAvailability) error {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return err
	}
	return d.useBoundSession(r, admission, func(ctx context.Context, tx *sqlx.Tx, user *usermodels.User) error {
		return d.service.disconnectIdentityInTransaction(ctx, tx, user, id, available)
	})
}

func (d *BrowserDelivery) writeInitialPassword(r *http.Request, admission BrowserAdmission, hash string) error {
	return d.useBoundSession(r, admission, func(ctx context.Context, tx *sqlx.Tx, user *usermodels.User) error {
		_, err := store.GetLocalPasswordInTransaction(ctx, tx, user.ID)
		switch {
		case err == nil:
			return ErrPasswordAlreadySet
		case !errors.Is(err, store.ErrNotFound):
			return err
		}
		return store.InsertLocalPasswordInTransaction(ctx, tx, user.ID, user.Email, hash)
	})
}

func (d *BrowserDelivery) isBoundSession(admission BrowserAdmission) bool {
	return admission.Identity.SessionID != "" && admission.name != "" && admission.name != d.legacy
}

func (d *BrowserDelivery) useBoundSession(r *http.Request, admission BrowserAdmission, apply func(context.Context, *sqlx.Tx, *usermodels.User) error) error {
	if !d.isBoundSession(admission) {
		return store.ErrBrowserPredecessorChanged
	}
	cookies, _, err := d.snapshot(r, admission.owner)
	if err != nil {
		return err
	}
	if err := d.verifyPresentedPredecessor(r, admission, cookies); err != nil {
		return err
	}
	ctx := r.Context()
	expected := store.BrowserSessionExpectation{
		OwnerID: admission.owner, Revision: admission.revision, SessionID: admission.Identity.SessionID,
		UserID: admission.Identity.UserID, TokenHash: admission.hash, Clock: d.now,
	}
	return d.service.store.WithBrowserSession(ctx, expected, func(tx *sqlx.Tx) error {
		user, err := userstore.LockUserInAuthTransaction(ctx, tx, expected.UserID)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrBrowserPredecessorChanged
		}
		if err != nil {
			return err
		}
		if user.OrgID != admission.Identity.OrgID || user.Status != usermodels.StatusActive || user.IsOperator != admission.Identity.Instance {
			return store.ErrBrowserPredecessorChanged
		}
		if !user.IsOperator {
			if err := d.service.guardCredentialTenant(ctx, tx, user.OrgID); err != nil {
				return err
			}
		}
		return apply(ctx, tx, user)
	})
}
