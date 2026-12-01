package auth

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
)

var (
	ErrSSOProviderLossMode         = errors.New("restore password sign-in for everyone before removing an in-use SSO provider")
	ErrSSOProviderLossConfirmation = errors.New("confirm the loss of sign-in for accounts without a password before removing this SSO provider")
)

func (s *Service) guardSSOProviderLoss(ctx context.Context, tx *sqlx.Tx, key store.SSOProviderKey, confirmed bool) error {
	linked, err := store.SSOProviderHasLinks(ctx, tx, key)
	if err != nil || !linked {
		return err
	}
	stored, err := store.ReadLocalLogin(ctx, tx)
	if err != nil {
		return err
	}
	if s.localLoginSettings(stored).Effective != LocalLoginAll || stored != string(LocalLoginAll) {
		return ErrSSOProviderLossMode
	}
	if !confirmed {
		return ErrSSOProviderLossConfirmation
	}
	return nil
}

// PrepareSSOPluginLoss runs while the plugin dispatch write lease is held.
// Closing regular sign-in admission here prevents Local Login from relying on
// the old revision between the auth transaction and runtime shutdown.
func (s *Service) PrepareSSOPluginLoss(ctx context.Context, plugin string, confirmed bool) error {
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		if err := s.guardSSOProviderLoss(ctx, tx, store.SSOProviderKey{PluginID: plugin}, confirmed); err != nil {
			return err
		}
		if err := store.DisableSSOPoliciesForPlugin(ctx, tx, plugin); err != nil {
			return err
		}
		return s.RequireSSORecovery(ctx, tx)
	})
}
