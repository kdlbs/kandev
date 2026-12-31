package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/orgunit"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// ListUsers returns the admin UI's account list. While organizations are
// active only the caller's organization is visible; the unscoped list remains
// the single-team behavior when the feature is off.
func (s *Service) ListUsers(ctx context.Context) ([]*usermodels.User, error) {
	orgID, err := s.adminOrgScope(ctx)
	if err != nil {
		return nil, err
	}
	if orgID == "" {
		return s.users.ListUsers(ctx)
	}
	repo, ok := s.tenantAccounts()
	if !ok {
		return nil, ErrOrganizationScopeRequired
	}
	return repo.ListUsersByOrg(ctx, orgID)
}

// AdminCreateUser creates a user with a password directly (no invite).
func (s *Service) AdminCreateUser(ctx context.Context, email, password, displayName, role string) (*usermodels.User, error) {
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return nil, err
	}
	orgID := callerOrgID(ctx)
	if s.tenancyEnabled() {
		scopedOrgID, err := s.adminOrgScope(ctx)
		if err != nil {
			return nil, err
		}
		orgID = scopedOrgID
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
		OrgID: orgID,
	}
	if role == usermodels.RoleAdmin && s.SSOMode() == store.SSOModeActive {
		if err := s.createSSOLocalAdmin(ctx, user, password); err != nil {
			return nil, err
		}
		return user, nil
	}
	if err := s.createLocalUser(ctx, user, password); err != nil {
		return nil, err
	}
	return user, nil
}

// AdminSetRoleStatus updates a user's role and/or status with a last-admin
// guard. Disabling a user revokes all of their sessions and API tokens.
func (s *Service) AdminSetRoleStatus(ctx context.Context, targetID, role, status string) (*usermodels.User, error) {
	orgID, err := s.adminOrgScope(ctx)
	if err != nil {
		return nil, err
	}
	if s.SSOMode() == store.SSOModeActive {
		return s.adminSetRoleStatusDuringSSO(ctx, orgID, targetID, role, status)
	}
	if orgID != "" {
		return s.adminSetRoleStatusInOrg(ctx, orgID, targetID, role, status)
	}
	target, err := s.users.GetUser(ctx, targetID)
	if err != nil {
		return nil, err
	}
	role, status = resolveRoleStatus(target, role, status)
	losesAdmin := target.Role == usermodels.RoleAdmin && target.Status == usermodels.StatusActive &&
		(role != usermodels.RoleAdmin || status != usermodels.StatusActive)
	if losesAdmin {
		if err := s.ensureAnotherAdmin(ctx, targetID); err != nil {
			return nil, err
		}
	}
	updated, err := s.users.UpdateUserRoleStatus(ctx, targetID, role, status)
	if err != nil {
		return nil, err
	}
	if updated.Status == usermodels.StatusDisabled {
		if err := s.revokeCredentials(ctx, targetID); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

func (s *Service) adminSetRoleStatusDuringSSO(
	ctx context.Context, orgID, targetID, role, status string,
) (*usermodels.User, error) {
	var updated *usermodels.User
	err := s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		var err error
		updated, err = s.updateRoleStatusDuringSSOInTransaction(ctx, tx, orgID, targetID, role, status)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	if updated != nil && updated.Status == usermodels.StatusDisabled {
		s.notifyRevocation(ctx, updated.ID)
	}
	return updated, nil
}

func (s *Service) updateRoleStatusDuringSSOInTransaction(
	ctx context.Context, tx *sqlx.Tx, orgID, targetID, role, status string,
) (*usermodels.User, error) {
	target, err := lockRoleStatusTarget(ctx, tx, orgID, targetID)
	if err != nil {
		return nil, err
	}
	resolvedRole, resolvedStatus := resolveRoleStatus(target, role, status)
	if err := s.rejectMappedAdminAuthorityChange(ctx, tx,
		target.Role == usermodels.RoleAdmin || target.IsOperator ||
			(resolvedRole == usermodels.RoleAdmin && target.Role != usermodels.RoleAdmin)); err != nil {
		return nil, err
	}
	if err := s.validateSSORolePromotion(ctx, tx, target, resolvedRole); err != nil {
		return nil, err
	}
	if roleStatusRemovesActiveAdmin(target, resolvedRole, resolvedStatus) || roleStatusRemovesActiveOperator(target, resolvedStatus) {
		if err := s.ensureRemainingAdmin(ctx, tx, orgID, target.ID); err != nil {
			return nil, err
		}
	}
	if err := userstore.SetAccountRoleStatusInAuthTransaction(ctx, tx, target, resolvedRole, resolvedStatus); err != nil {
		return nil, err
	}
	if resolvedStatus == usermodels.StatusDisabled {
		watermark, err := store.AdvanceSSOUserWatermarkInTransaction(ctx, tx, target.ID, s.nowTime())
		if err != nil {
			return nil, err
		}
		ready, err := unitAuthorityTablesReady(ctx, tx)
		if err != nil {
			return nil, err
		}
		if ready {
			if err := orgunit.SetUserGrantGenerationInTransaction(ctx, tx, target.ID, watermark.Generation); err != nil {
				return nil, err
			}
		}
		if err := store.ExpireSSOAttemptsForUserInTransaction(ctx, tx, target.ID); err != nil {
			return nil, err
		}
		if err := store.DeleteAccountCredentialsInTransaction(ctx, tx, target.ID); err != nil {
			return nil, err
		}
		actor, _ := authn.IdentityFromContext(ctx)
		if err := store.InsertSSOAuditEventInTransaction(ctx, tx, &store.SSOAuditEvent{
			OperationID: store.NewAuditOperationID(), ActorUserID: actor.UserID, Kind: "user_disable",
			UserID: target.ID, Outcome: "success", CreatedAt: s.nowTime(),
			Sequence: watermark.LastSequence, TenantID: target.OrgID,
		}); err != nil {
			return nil, err
		}
	}
	return target, nil
}

func lockRoleStatusTarget(ctx context.Context, tx *sqlx.Tx, orgID, targetID string) (*usermodels.User, error) {
	target, err := userstore.LockUserInAuthTransaction(ctx, tx, targetID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && orgID != "" && target.OrgID != orgID) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return target, nil
}

func (s *Service) validateSSORolePromotion(ctx context.Context, tx *sqlx.Tx, target *usermodels.User, role string) error {
	if role != usermodels.RoleAdmin || target.Role == usermodels.RoleAdmin {
		return nil
	}
	linked, err := store.HasLiveSSOLinkInTransaction(ctx, tx, target.ID)
	if err != nil {
		return err
	}
	if linked {
		return ErrSSODenied
	}
	return nil
}

func roleStatusRemovesActiveAdmin(target *usermodels.User, role, status string) bool {
	return target.Role == usermodels.RoleAdmin && target.Status == usermodels.StatusActive &&
		(role != usermodels.RoleAdmin || status != usermodels.StatusActive)
}

func roleStatusRemovesActiveOperator(target *usermodels.User, status string) bool {
	return target.IsOperator && target.Status == usermodels.StatusActive && status != usermodels.StatusActive
}

// adminSetRoleStatusInOrg applies partial role/status changes through the
// scoped store transaction. Omitted fields are resolved from the locked row,
// a foreign target is reported as missing, and the guard counts active
// administrators inside this organization only.
func (s *Service) adminSetRoleStatusInOrg(
	ctx context.Context, orgID, targetID, role, status string,
) (*usermodels.User, error) {
	repo, ok := s.tenantAccounts()
	if !ok {
		return nil, ErrOrganizationScopeRequired
	}
	updated, err := repo.UpdateUserRoleStatusInOrg(ctx, targetID, orgID, role, status)
	if errors.Is(err, userstore.ErrUserNotFound) {
		return nil, ErrUserNotFound
	}
	if errors.Is(err, userstore.ErrLastActiveAdmin) {
		return nil, ErrLastAdmin
	}
	if err != nil {
		return nil, err
	}
	if updated.Status == usermodels.StatusDisabled {
		if err := s.revokeCredentials(ctx, targetID); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

func resolveRoleStatus(target *usermodels.User, role, status string) (string, string) {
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
	return role, status
}

func (s *Service) revokeCredentials(ctx context.Context, targetID string) error {
	if err := s.store.DeleteSessionsByUser(ctx, targetID, ""); err != nil {
		return err
	}
	return s.store.DeleteAPITokensByUser(ctx, targetID)
}

// MaxTokenNameBytes bounds both personal and external token names.
const MaxTokenNameBytes = 255

// MintToken creates a personal access token. Returns the raw token once.
func (s *Service) MintToken(ctx context.Context, userID, name string, ttlHours int) (*store.APIToken, string, error) {
	if name == "" || len(name) > MaxTokenNameBytes {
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
		Kind:      store.APITokenKindPersonalAccess,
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

// RevokeToken deletes one of the user's PATs.
func (s *Service) RevokeToken(ctx context.Context, tokenID, userID string) error {
	return s.store.DeleteAPIToken(ctx, tokenID, userID)
}

func (s *Service) ensureAnotherAdmin(ctx context.Context, excludingID string) error {
	users, err := s.users.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, user := range users {
		if user.ID == excludingID {
			continue
		}
		if user.Role == usermodels.RoleAdmin && user.Status == usermodels.StatusActive {
			return nil
		}
	}
	return ErrLastAdmin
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
	if s.SSOMode() == store.SSOModeActive {
		return s.createSSOLocalAdmin(ctx, user, password)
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

// AccountCount is the number of accounts on the whole install, across every
// organization. It reveals no account.
func (s *Service) AccountCount(ctx context.Context) (int, error) {
	users, err := s.users.ListUsers(ctx)
	if err != nil {
		return 0, err
	}
	return len(users), nil
}
