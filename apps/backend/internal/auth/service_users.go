package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// ListUsers returns all users for the admin UI.
func (s *Service) ListUsers(ctx context.Context) ([]*usermodels.User, error) {
	return s.users.ListUsers(ctx)
}

// AdminCreateUser creates a user with a password directly (no invite).
func (s *Service) AdminCreateUser(ctx context.Context, email, password, displayName, role string) (*usermodels.User, error) {
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return nil, err
	}
	role = usermodels.NormalizeRole(role)
	if _, err := s.users.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrEmailTaken
	}
	user := &usermodels.User{
		ID:          uuid.New().String(),
		Email:       email,
		DisplayName: displayName,
		Role:        role,
		Status:      usermodels.StatusActive,
		// A new account joins the creating admin's organization. There is no
		// org parameter on this path on purpose: an admin can only ever create
		// users in their own tenant, so the org comes from the caller's
		// identity rather than from the request.
		OrgID: callerOrgID(ctx),
	}
	if err := s.createLocalUser(ctx, user, password); err != nil {
		return nil, err
	}
	return user, nil
}

// AdminSetRoleStatus updates a user's role and/or status with a last-admin
// guard. Disabling a user revokes all of their sessions and API tokens.
func (s *Service) AdminSetRoleStatus(ctx context.Context, targetID, role, status string) (*usermodels.User, error) {
	var updated *usermodels.User
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		target, err := userstore.LockUserInAuthTransaction(ctx, tx, targetID)
		if err != nil {
			return err
		}
		if err := authorizeAdminAccountMutation(ctx, tx, target); err != nil {
			return err
		}
		if err := updateAdminRoleStatus(ctx, tx, target, role, status); err != nil {
			return err
		}
		if err := s.RequireSSORecovery(ctx, tx); err != nil {
			return err
		}
		updated = target
		return nil
	})
	return updated, err
}

func updateAdminRoleStatus(ctx context.Context, tx *sqlx.Tx, target *usermodels.User, role, status string) error {
	if role == "" {
		role = target.Role
	}
	if status == "" {
		status = target.Status
	}
	role = usermodels.NormalizeRole(role)
	if status != usermodels.StatusDisabled {
		status = usermodels.StatusActive
	}
	if err := ensureTenantAdmin(ctx, tx, target, role, status); err != nil {
		return err
	}
	if err := userstore.SetAccountRoleStatusInAuthTransaction(ctx, tx, target, role, status); err != nil {
		return err
	}
	if status == usermodels.StatusDisabled {
		return store.RevokeAccountCredentials(ctx, tx, target.ID)
	}
	return nil
}

// MintToken creates a personal access token. Returns the raw token once.
func (s *Service) MintToken(ctx context.Context, userID, name string, ttlHours int) (*store.APIToken, string, error) {
	if name == "" {
		return nil, "", ErrValidation
	}
	token, prefix, hash, err := GeneratePAT()
	if err != nil {
		return nil, "", err
	}
	record := &store.APIToken{
		UserID:    userID,
		Name:      name,
		Prefix:    prefix,
		TokenHash: hash,
	}
	if ttlHours > 0 {
		expires := time.Now().UTC().Add(time.Duration(ttlHours) * time.Hour)
		record.ExpiresAt = &expires
	}
	if err := s.store.CreateAPIToken(ctx, record); err != nil {
		return nil, "", err
	}
	return record, token, nil
}

// ListTokens returns the user's PATs.
func (s *Service) ListTokens(ctx context.Context, userID string) ([]*store.APIToken, error) {
	return s.store.ListAPITokensByUser(ctx, userID)
}

// RevokeToken deletes one of the user's PATs.
func (s *Service) RevokeToken(ctx context.Context, tokenID, userID string) error {
	return s.store.DeleteAPIToken(ctx, tokenID, userID)
}

func authorizeAdminAccountMutation(ctx context.Context, tx *sqlx.Tx, target *usermodels.User) error {
	actor, present := authn.IdentityFromContext(ctx)
	if !present && target.OrgID == "" {
		return nil
	}
	if !present || actor.Synthetic || !actor.IsAdmin() || actor.OrgID != target.OrgID {
		return ErrUserScope
	}
	account := target
	if actor.UserID != target.ID {
		var err error
		account, err = userstore.LockUserInAuthTransaction(ctx, tx, actor.UserID)
		if err != nil {
			return err
		}
	}
	if account.OrgID != target.OrgID || account.Status != usermodels.StatusActive || account.Role != usermodels.RoleAdmin {
		return ErrUserScope
	}
	return nil
}

func ensureTenantAdmin(ctx context.Context, tx *sqlx.Tx, target *usermodels.User, role, status string) error {
	if target.Role != usermodels.RoleAdmin || target.Status != usermodels.StatusActive ||
		(role == usermodels.RoleAdmin && status == usermodels.StatusActive) {
		return nil
	}
	other, err := userstore.HasOtherActiveAdmin(ctx, tx, target)
	if err == nil && !other {
		return ErrLastAdmin
	}
	return err
}

// CreateUserInOrg provisions an account in a named organization.
//
// It exists for exactly one caller: the operator creating an organization's
// first administrator. Every other creation path takes the org from the
// requesting admin's identity, because an admin may only ever create accounts
// in their own tenant.
func (s *Service) CreateUserInOrg(
	ctx context.Context, orgID, email, password, displayName string,
) error {
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return err
	}
	if _, err := s.users.GetUserByEmail(ctx, email); err == nil {
		return ErrEmailTaken
	}
	user := &usermodels.User{
		ID:          uuid.New().String(),
		Email:       email,
		DisplayName: displayName,
		Role:        usermodels.RoleAdmin,
		Status:      usermodels.StatusActive,
		OrgID:       orgID,
	}
	return s.createLocalUser(ctx, user, password)
}

func (s *Service) createLocalUser(ctx context.Context, user *usermodels.User, password string) error {
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if err := s.users.CreateUser(ctx, user); err != nil {
		return ErrEmailTaken
	}
	if err := s.store.CreateIdentity(ctx, &store.LoginIdentity{
		UserID:       user.ID,
		Provider:     store.ProviderLocal,
		Subject:      user.Email,
		PasswordHash: hash,
	}); err != nil {
		return errors.Join(err, s.users.DeleteUser(ctx, user.ID))
	}
	return nil
}
