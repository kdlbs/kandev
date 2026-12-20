package auth

import (
	"context"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type ssoLocalAuthority struct {
	ID    string `db:"id"`
	OrgID string `db:"org_id"`
}

func (s *Service) rejectMappedAdminAuthorityChange(ctx context.Context, tx *sqlx.Tx, protected bool) error {
	if !protected {
		return nil
	}
	var mode store.SSOMode
	if err := tx.GetContext(ctx, &mode, `SELECT mode FROM auth_sso_mode WHERE id = 1`); err != nil {
		return err
	}
	actor, ok := authn.IdentityFromContext(ctx)
	if mode == store.SSOModeActive && ok && actor.MappedOrgAdmin {
		return ErrSSODenied
	}
	return nil
}

func (s *Service) createSSOLocalAdmin(ctx context.Context, user *usermodels.User, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if user.ID == "" {
		user.ID = uuid.NewString()
	}
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.rejectMappedAdminAuthorityChange(ctx, tx, true); err != nil {
			return err
		}
		inserted, err := userstore.InsertUserIfEmailAvailable(ctx, tx, user)
		if err != nil {
			return err
		}
		if !inserted {
			return ErrEmailTaken
		}
		return store.InsertIdentityInAuthTransaction(ctx, tx, &store.LoginIdentity{
			UserID: user.ID, Provider: store.ProviderLocal, Subject: user.Email, PasswordHash: hash,
		})
	})
}

func (s *Service) ensureRemainingAdmin(ctx context.Context, tx *sqlx.Tx, orgID, targetID string) error {
	admins, err := s.localPasswordAuthorities(ctx, tx, usermodels.RoleAdmin, false, orgID,
		orgID != "", false, targetID, "")
	if err != nil {
		return err
	}
	admins, err = s.activeHomeAuthorities(ctx, tx, admins)
	if err != nil {
		return err
	}
	if len(admins) == 0 {
		return ErrLastAdmin
	}
	if !s.tenancyEnabled() {
		return nil
	}
	operators, err := s.localPasswordAuthorities(ctx, tx, "", true, "", false, true, targetID, "")
	if err != nil {
		return err
	}
	operators, err = s.activeHomeAuthorities(ctx, tx, operators)
	if err != nil {
		return err
	}
	return authorityPairExists(admins, operators)
}

func (s *Service) requireBindingRecoveryAuthority(
	ctx context.Context, tx *sqlx.Tx, binding store.SSOProviderBinding,
) error {
	if binding.ScopeKind != ssoScopeInstance && binding.ScopeKind != ssoScopeOrganization {
		return ErrSSODenied
	}
	if binding.ScopeKind == ssoScopeOrganization && (!s.tenancyEnabled() || binding.OrgID == "") {
		return ErrSSODenied
	}
	adminOrg := binding.OrgID
	requireOrg := binding.ScopeKind == ssoScopeOrganization
	requireHome := binding.ScopeKind == ssoScopeInstance && s.tenancyEnabled()
	admins, err := s.localPasswordAuthorities(ctx, tx, usermodels.RoleAdmin, false, adminOrg,
		requireOrg, requireHome, "", binding.ID)
	if err != nil {
		return err
	}
	admins, err = s.activeHomeAuthorities(ctx, tx, admins)
	if err != nil {
		return err
	}
	if len(admins) == 0 {
		return ErrSSODenied
	}
	if !s.tenancyEnabled() {
		return nil
	}
	operators, err := s.localPasswordAuthorities(ctx, tx, "", true, "", false, true, "", binding.ID)
	if err != nil {
		return err
	}
	operators, err = s.activeHomeAuthorities(ctx, tx, operators)
	if err != nil {
		return err
	}
	if err := authorityPairExists(admins, operators); err != nil {
		return ErrSSODenied
	}
	return nil
}

func (s *Service) localPasswordAuthorities(
	ctx context.Context, tx *sqlx.Tx, role string, operator bool, orgID string, requireOrg, requireHome bool,
	excludedUserID, enablingBindingID string,
) ([]ssoLocalAuthority, error) {
	query := `SELECT u.id, u.org_id FROM users u
		JOIN auth_identities i ON i.user_id = u.id AND i.provider = ? AND i.password_hash <> ''
		WHERE u.status = ? AND u.id <> ?`
	args := []any{store.ProviderLocal, usermodels.StatusActive, excludedUserID}
	if role != "" {
		query += ` AND u.role = ?`
		args = append(args, role)
	}
	if operator {
		query += ` AND u.is_operator <> 0`
	}
	if requireOrg {
		query += ` AND u.org_id = ?`
		args = append(args, orgID)
	}
	if requireHome {
		query += ` AND u.org_id <> ''`
	}
	query += ` AND NOT EXISTS (
		SELECT 1 FROM auth_sso_links l JOIN auth_sso_bindings b ON b.id = l.binding_id
		WHERE l.user_id = u.id AND (b.enabled = TRUE`
	if enablingBindingID != "" {
		query += ` OR l.binding_id = ?`
		args = append(args, enablingBindingID)
	}
	query += `)) ORDER BY u.id`
	var candidates []ssoLocalAuthority
	if err := tx.SelectContext(ctx, &candidates, tx.Rebind(query), args...); err != nil {
		return nil, err
	}
	return candidates, nil
}

func (s *Service) activeHomeAuthorities(
	ctx context.Context, tx *sqlx.Tx, candidates []ssoLocalAuthority,
) ([]ssoLocalAuthority, error) {
	if !s.tenancyEnabled() {
		return candidates, nil
	}
	if s.ssoTenantGuard == nil {
		return nil, ErrSSODenied
	}
	active := make([]ssoLocalAuthority, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.OrgID == "" {
			continue
		}
		ok, err := s.ssoTenantGuard(ctx, tx, candidate.OrgID)
		if err != nil {
			return nil, err
		}
		if ok {
			active = append(active, candidate)
		}
	}
	return active, nil
}

func authorityPairExists(admins, operators []ssoLocalAuthority) error {
	if len(admins) > 0 && len(operators) > 0 {
		return nil
	}
	return ErrLastAdmin
}
