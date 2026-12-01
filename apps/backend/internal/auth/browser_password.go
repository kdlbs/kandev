package auth

import (
	"context"
	"net/http"

	"github.com/jmoiron/sqlx"

	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// PasswordLogin captures the browser predecessor before doing password work.
func (d *BrowserDelivery) PasswordLogin(r *http.Request, email, password, ip string) (*usermodels.User, *http.Cookie, error) {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return nil, nil, err
	}
	user, credential, err := d.service.verifyPasswordLogin(r.Context(), email, password, ip)
	if err != nil {
		return nil, nil, err
	}
	cookie, err := d.Commit(r, admission, user.ID, r.UserAgent(), ip, d.service.guardPasswordLogin(user, credential))
	if err != nil {
		return nil, nil, err
	}
	return user, cookie, nil
}

// PasswordSetup claims setup and delivers the first session in one commit.
func (d *BrowserDelivery) PasswordSetup(r *http.Request, email, password, displayName, ip string) (*usermodels.User, *http.Cookie, error) {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return nil, nil, err
	}
	setup, err := d.service.preparePasswordSetup(email, password, displayName)
	if err != nil {
		return nil, nil, err
	}
	cookie, err := d.Commit(r, admission, userstore.DefaultUserID, r.UserAgent(), ip, func(ctx context.Context, tx *sqlx.Tx) error {
		return d.service.writePasswordSetup(ctx, tx, setup)
	})
	if err != nil {
		return nil, nil, err
	}
	d.service.finishSetup(setup.email)
	return setup.user, cookie, nil
}

// AcceptInvite does not consume an invite before winning browser ownership.
func (d *BrowserDelivery) AcceptInvite(r *http.Request, token, email, password, displayName, ip string) (*usermodels.User, *http.Cookie, error) {
	admission, err := d.AdmitNavigation(r)
	if err != nil {
		return nil, nil, err
	}
	user, apply, err := d.service.prepareInviteAcceptance(r.Context(), token, email, password, displayName)
	if err != nil {
		return nil, nil, err
	}
	cookie, err := d.Commit(r, admission, user.ID, r.UserAgent(), ip, apply)
	if err != nil {
		return nil, nil, err
	}
	return user, cookie, nil
}
