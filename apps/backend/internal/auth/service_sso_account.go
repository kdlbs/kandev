package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// SSOSignInTarget is derived by the host from the selected provider policy.
// Guard locks and rechecks the applied policy and tenant before account I/O.
type SSOSignInTarget struct {
	OrgID                string
	Role                 string
	SyncRole             bool
	TrustUnverifiedEmail bool
	Guard                func(context.Context, *sqlx.Tx) error
}

// PrepareSSOSignIn plans ordinary sign-in without treating email as proof of
// an existing identity. The returned mutation makes no writes until commit.
func (s *Service) PrepareSSOSignIn(ctx context.Context, in SSOAdapterRequest, assertion SSOAssertion, target SSOSignInTarget) (SSOAccountCommit, error) {
	if s.Mode() != ModeEnabled || !in.Pins.Enabled || target.Guard == nil {
		return SSOAccountCommit{}, SSONotAllowed
	}
	if assertion.Version != ssoAssertionVersion || assertion.AuthProvider != in.ProviderID ||
		assertion.Issuer == "" || assertion.Issuer != in.Pins.Issuer || assertion.Subject == "" {
		return SSOAccountCommit{}, SSOFailed
	}
	known, err := s.store.LookupSSOIdentity(ctx, in.PluginID, in.ProviderID, assertion.Subject)
	if err == nil {
		if known.Issuer != in.Pins.Issuer {
			return SSOAccountCommit{}, SSOExpired
		}
		return SSOAccountCommit{UserID: known.UserID, Apply: func(ctx context.Context, tx *sqlx.Tx) error {
			return s.completeKnownSSOAccount(ctx, tx, known, target)
		}}, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return SSOAccountCommit{}, err
	}
	return prepareNewSSOAccount(in, assertion, target)
}

func prepareNewSSOAccount(in SSOAdapterRequest, assertion SSOAssertion, target SSOSignInTarget) (SSOAccountCommit, error) {
	if !assertion.EmailVerified && !target.TrustUnverifiedEmail {
		return SSOAccountCommit{}, SSOEmailUnverified
	}
	email := normalizeEmail(assertion.Email)
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return SSOAccountCommit{}, SSONotAllowed
	}
	if target.Role == "" {
		target.Role = models.RoleMember
	}
	user := models.User{
		ID: uuid.NewString(), Email: email, DisplayName: assertion.DisplayName, OrgID: target.OrgID,
		Role: target.Role, Status: models.StatusActive,
	}
	return SSOAccountCommit{UserID: user.ID, Apply: func(ctx context.Context, tx *sqlx.Tx) error {
		return provisionSSOAccount(ctx, tx, in, assertion.Subject, user, target)
	}}, nil
}

func (s *Service) completeKnownSSOAccount(ctx context.Context, tx *sqlx.Tx, known store.SSOIdentity, target SSOSignInTarget) error {
	if err := target.lock(ctx, tx); err != nil {
		return err
	}
	link, err := store.GetSSOIdentity(ctx, tx, known.PluginID, known.ProviderID, known.Subject)
	if errors.Is(err, store.ErrNotFound) {
		return SSOExpired
	}
	if err != nil {
		return err
	}
	if link.ID != known.ID || link.UserID != known.UserID || link.Issuer != known.Issuer {
		return SSOExpired
	}
	user, err := userstore.LockUserInAuthTransaction(ctx, tx, link.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return SSONotAllowed
	}
	if err != nil {
		return err
	}
	if user.OrgID != target.OrgID || user.Status != models.StatusActive {
		return SSONotAllowed
	}
	if target.SyncRole && target.Role != user.Role {
		return s.syncSSOAccountRole(ctx, tx, user, target.Role)
	}
	return nil
}

func provisionSSOAccount(ctx context.Context, tx *sqlx.Tx, in SSOAdapterRequest, subject string, user models.User, target SSOSignInTarget) error {
	if err := target.lock(ctx, tx); err != nil {
		return err
	}
	inserted, err := userstore.InsertUserIfEmailAvailable(ctx, tx, &user)
	if err != nil {
		return err
	}
	if !inserted {
		return SSONotAllowed
	}
	link := store.SSOIdentity{
		UserID: user.ID, PluginID: in.PluginID, ProviderID: in.ProviderID, Issuer: in.Pins.Issuer,
		Subject: subject, CreatedAt: time.Now().UTC(),
	}
	return link.Insert(ctx, tx)
}

func (target SSOSignInTarget) lock(ctx context.Context, tx *sqlx.Tx) error {
	if err := store.LockAuthMutation(ctx, tx); err != nil {
		return err
	}
	return target.Guard(ctx, tx)
}

func (s *Service) syncSSOAccountRole(ctx context.Context, tx *sqlx.Tx, user *models.User, role string) error {
	if err := ensureTenantAdmin(ctx, tx, user, role, user.Status); err != nil {
		if !errors.Is(err, ErrLastAdmin) {
			return err
		}
		if s.log != nil {
			s.log.Warn("SSO role sync retained the tenant's last active admin", zap.String("user_id", user.ID))
		}
		return nil
	}
	preservesRecovery, err := s.preservesRecoveryOnRoleSync(ctx, tx, user, role)
	if err != nil {
		return err
	}
	if !preservesRecovery {
		if s.log != nil {
			s.log.Warn("SSO role sync retained the last recovery authority", zap.String("user_id", user.ID))
		}
		return nil
	}
	return userstore.SetAccountRoleStatusInAuthTransaction(ctx, tx, user, role, user.Status)
}
