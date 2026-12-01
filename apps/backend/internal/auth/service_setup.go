package auth

import (
	"context"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// Setup atomically promotes the bootstrap user, claims unowned data, and
// writes the credential and setup marker. The cached mode is not the write gate.
func (s *Service) Setup(ctx context.Context, email, password, displayName, userAgent, ip string) (*usermodels.User, string, error) {
	if s.Mode() != ModeSetup {
		return nil, "", ErrSetupNotAvailable
	}
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return nil, "", err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, "", err
	}
	bootstrapID := userstore.DefaultUserID
	identity := store.LoginIdentity{UserID: bootstrapID, Provider: store.ProviderLocal, Subject: email, PasswordHash: hash}
	session, token, err := s.prepareSession(bootstrapID, userAgent, ip)
	if err != nil {
		return nil, "", err
	}
	var user *usermodels.User
	err = s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.claimSetupAccount(ctx, tx, bootstrapID); err != nil {
			return err
		}
		account, err := userstore.PromoteSetupUser(ctx, tx, bootstrapID, email, displayName)
		if err != nil {
			return err
		}
		user = account
		return store.PersistPasswordSetup(ctx, tx, &identity, session)
	})
	if err != nil {
		return nil, "", err
	}
	s.mode.Store(ModeEnabled)
	if s.log != nil {
		s.log.Info("authentication setup completed", zap.String("admin_email", email))
	}
	return user, token, nil
}

func (s *Service) claimSetupAccount(ctx context.Context, tx *sqlx.Tx, userID string) error {
	claimed, err := store.ClaimSetupCompletion(ctx, tx)
	if err != nil {
		return err
	}
	if !claimed {
		return ErrSetupNotAvailable
	}
	for _, backfill := range s.backfills {
		if err := backfill(ctx, tx, userID); err != nil {
			return err
		}
	}
	if s.adminCreated != nil {
		return s.adminCreated(ctx, tx, userID)
	}
	return nil
}
