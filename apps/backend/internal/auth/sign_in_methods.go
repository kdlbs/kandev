package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

var ErrLastSignInMethod = errors.New("auth: cannot remove the last usable sign-in method")

type SSOAdapterAvailability func(key store.SSOProviderKey, revision string) bool

type LinkedSignInIdentity struct {
	ID         string    `json:"id"`
	PluginID   string    `json:"plugin_id"`
	ProviderID string    `json:"provider_id"`
	LinkedAt   time.Time `json:"linked_at"`
}

type SignInMethods struct {
	PasswordSet bool                   `json:"password_set"`
	Identities  []LinkedSignInIdentity `json:"identities"`
	Offers      []SSOProvider          `json:"offers,omitempty"`
}

func (s *Service) ListSignInMethods(ctx context.Context, userID string) (SignInMethods, error) {
	password, err := s.store.GetLocalIdentity(ctx, userID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return SignInMethods{}, err
	}
	links, err := s.store.ListUserSSOIdentities(ctx, userID)
	if err != nil {
		return SignInMethods{}, err
	}
	methods := SignInMethods{PasswordSet: password != nil && password.PasswordHash != "", Identities: make([]LinkedSignInIdentity, 0, len(links))}
	for _, identity := range links {
		methods.Identities = append(methods.Identities, LinkedSignInIdentity{
			ID: identity.ID, PluginID: identity.PluginID, ProviderID: identity.ProviderID, LinkedAt: identity.CreatedAt,
		})
	}
	return methods, nil
}

func (s *Service) DisconnectIdentity(ctx context.Context, userID, identityID string, available SSOAdapterAvailability) error {
	return s.store.WithAuthMutation(ctx, func(tx *sqlx.Tx) error {
		user, err := userstore.LockUserInAuthTransaction(ctx, tx, userID)
		if err != nil {
			return err
		}
		if user.Status != usermodels.StatusActive {
			return ErrInvalidCredentials
		}
		return s.disconnectIdentityInTransaction(ctx, tx, user, identityID, available)
	})
}

func (s *Service) disconnectIdentityInTransaction(ctx context.Context, tx *sqlx.Tx, user *usermodels.User, identityID string, available SSOAdapterAvailability) error {
	if err := store.DeleteUserSSOIdentity(ctx, tx, user.ID, identityID); err != nil {
		return err
	}
	if err := s.requireUsableSignInMethod(ctx, tx, user, available); err != nil {
		return err
	}
	return s.RequireSSORecovery(ctx, tx)
}

func (s *Service) requireUsableSignInMethod(ctx context.Context, tx *sqlx.Tx, user *usermodels.User, available SSOAdapterAvailability) error {
	if !user.IsOperator {
		if err := s.guardCredentialTenant(ctx, tx, user.OrgID); err != nil {
			return err
		}
	}
	password, err := store.GetLocalPasswordInTransaction(ctx, tx, user.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if password != nil && password.PasswordHash != "" {
		if err := s.guardLocalLogin(ctx, tx, user.Role, user.IsOperator); !errors.Is(err, ErrLocalLoginDisabled) {
			return err
		}
	}
	if available == nil {
		return ErrLastSignInMethod
	}
	methods, err := store.CurrentSSORecoveryMethods(ctx, tx, user.ID, user.OrgID, "")
	if err != nil {
		return err
	}
	for _, method := range methods {
		if available(store.SSOProviderKey{PluginID: method.PluginID, ProviderID: method.ProviderID}, method.AdapterRevision) {
			return nil
		}
	}
	return ErrLastSignInMethod
}
