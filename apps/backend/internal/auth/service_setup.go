package auth

import (
	"context"

	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type preparedPasswordSetup struct {
	email, displayName, hash string
	user                     *usermodels.User
}

// Setup atomically promotes the bootstrap user, claims unowned data, and
// writes the credential and setup marker. The cached mode is not the write gate.
func (s *Service) Setup(ctx context.Context, email, password, displayName, userAgent, ip string) (*usermodels.User, string, error) {
	setup, err := s.preparePasswordSetup(email, password, displayName)
	if err != nil {
		return nil, "", err
	}
	token, err := s.issueLegacyCredential(ctx, userstore.DefaultUserID, userAgent, ip,
		func(ctx context.Context, tx *sqlx.Tx) error { return s.writePasswordSetup(ctx, tx, setup) })
	if err != nil {
		return nil, "", err
	}
	s.finishSetup(setup.email)
	return setup.user, token, nil
}

func (s *Service) preparePasswordSetup(email, password, displayName string) (*preparedPasswordSetup, error) {
	if s.Mode() != ModeSetup {
		return nil, ErrSetupNotAvailable
	}
	email = normalizeEmail(email)
	if err := validateEmailPassword(email, password); err != nil {
		return nil, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}
	return &preparedPasswordSetup{email: email, displayName: displayName, hash: hash}, nil
}

func (s *Service) writePasswordSetup(ctx context.Context, tx *sqlx.Tx, setup *preparedPasswordSetup) error {
	const bootstrapID = userstore.DefaultUserID
	if err := s.claimSetupAccount(ctx, tx, bootstrapID); err != nil {
		return err
	}
	account, err := userstore.PromoteSetupUser(ctx, tx, bootstrapID, setup.email, setup.displayName)
	if err != nil {
		return err
	}
	setup.user = account
	return store.InsertLocalPasswordInTransaction(ctx, tx, bootstrapID, setup.email, setup.hash)
}

func (s *Service) finishSetup(email string) {
	s.mode.Store(ModeEnabled)
	if s.log != nil {
		s.log.Info("authentication setup completed", zap.String("admin_email", email))
	}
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
