package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const (
	defaultInviteTTL = 7 * 24 * time.Hour
	maxInviteTTL     = 90 * 24 * time.Hour
)

// CreateInvite mints an invite link token. Email is optional; when set, the
// accept step must use the same address. Returns the raw token exactly once.
func (s *Service) CreateInvite(ctx context.Context, createdBy, email, role string, ttlHours int) (*store.Invite, string, error) {
	role = usermodels.NormalizeRole(role)
	ttl := defaultInviteTTL
	if ttlHours > 0 {
		ttl = time.Duration(ttlHours) * time.Hour
		if ttl > maxInviteTTL {
			ttl = maxInviteTTL
		}
	}
	token, hash, err := GenerateSessionToken()
	if err != nil {
		return nil, "", err
	}
	invite := &store.Invite{
		TokenHash: hash,
		Email:     normalizeEmail(email),
		Role:      role,
		// The invite joins the minting admin's organization, so accepting it
		// can never place an account in a tenant the inviter cannot see.
		OrgID:     callerOrgID(ctx),
		CreatedBy: createdBy,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}
	if err := s.store.CreateInvite(ctx, invite); err != nil {
		return nil, "", err
	}
	return invite, token, nil
}

// AcceptInvite consumes a valid invite, creates the user + local identity,
// and mints their first session.
func (s *Service) AcceptInvite(ctx context.Context, token, email, password, displayName, userAgent, ip string) (*usermodels.User, string, error) {
	user, apply, err := s.prepareInviteAcceptance(ctx, token, email, password, displayName)
	if err != nil {
		return nil, "", err
	}
	sessionToken, err := s.issueLegacyCredential(ctx, user.ID, userAgent, ip, apply)
	if err != nil {
		return nil, "", err
	}
	return user, sessionToken, nil
}

func (s *Service) prepareInviteAcceptance(ctx context.Context, token, email, password, displayName string) (*usermodels.User, func(context.Context, *sqlx.Tx) error, error) {
	if s.Mode() != ModeEnabled {
		return nil, nil, ErrInviteInvalid
	}
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return nil, nil, err
	}
	invite, err := s.validInvite(ctx, token, email)
	if err != nil {
		return nil, nil, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, nil, err
	}
	user := &usermodels.User{
		ID:          uuid.NewString(),
		Email:       email,
		DisplayName: displayName,
		Role:        invite.Role,
		Status:      usermodels.StatusActive,
		// The organization comes from the invite, which recorded the minting
		// admin's org. Accepting an invite is an anonymous request, so this is
		// the only trustworthy source for it.
		OrgID: invite.OrgID,
	}
	return user, func(ctx context.Context, tx *sqlx.Tx) error {
		return s.commitInviteAcceptance(ctx, tx, invite.ID, user, hash)
	}, nil
}

func (s *Service) commitInviteAcceptance(ctx context.Context, tx *sqlx.Tx, inviteID string, user *usermodels.User, hash string) error {
	if err := s.guardCredentialTenant(ctx, tx, user.OrgID); err != nil {
		return err
	}
	if err := store.MarkInviteUsedInAuthTransaction(ctx, tx, inviteID, user.ID, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return ErrInviteInvalid
		}
		return err
	}
	created, err := userstore.InsertUserIfEmailAvailable(ctx, tx, user)
	if err != nil {
		return err
	}
	if !created {
		return ErrEmailTaken
	}
	return store.InsertLocalPasswordInTransaction(ctx, tx, user.ID, user.Email, hash)
}

// InspectInvite validates a raw invite token for the accept page (prefill).
func (s *Service) InspectInvite(ctx context.Context, token string) (*store.Invite, error) {
	return s.validInvite(ctx, token, "")
}

// ListInvites returns all invites for the admin UI.
func (s *Service) ListInvites(ctx context.Context) ([]*store.Invite, error) {
	return s.store.ListInvites(ctx)
}

// DeleteInvite revokes an invite link.
func (s *Service) DeleteInvite(ctx context.Context, id string) error {
	return s.store.DeleteInvite(ctx, id)
}

func (s *Service) validInvite(ctx context.Context, token, email string) (*store.Invite, error) {
	if token == "" {
		return nil, ErrInviteInvalid
	}
	invite, err := s.store.GetInviteByTokenHash(ctx, HashToken(token))
	if err != nil {
		return nil, ErrInviteInvalid
	}
	if invite.UsedBy != nil || invite.ExpiresAt.Before(time.Now().UTC()) {
		return nil, ErrInviteInvalid
	}
	if email != "" && invite.Email != "" && invite.Email != email {
		return nil, ErrInviteInvalid
	}
	return invite, nil
}
