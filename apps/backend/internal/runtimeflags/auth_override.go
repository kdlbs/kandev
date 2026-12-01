package runtimeflags

import (
	"context"
	"errors"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

const (
	keyAuth         = "features.auth"
	keyMultiTenancy = "features.multiTenancy"
	envAuth         = "KANDEV_FEATURES_AUTH"
	envMultiTenancy = "KANDEV_FEATURES_MULTI_TENANCY"
)

var (
	ErrAuthOverrideAuthority = errors.New("authentication and organizations require SSO authority")
	ErrAuthTenancyPair       = errors.New("organizations require authentication, including when environment pins are removed")
	ErrUnprovenAuthOverrides = errors.New("unverified authentication or organizations override: explicitly pin both KANDEV_FEATURES_AUTH and KANDEV_FEATURES_MULTI_TENANCY to confirm")
)

type authOverride struct {
	value, proven bool
}

type authOverrideChange struct {
	key   string
	value *bool
}

type authOverrideStore interface {
	updateAuthOverrides(context.Context, func(map[string]authOverride) ([]authOverrideChange, error)) error
}

func isAuthOverride(key string) bool { return key == keyAuth || key == keyMultiTenancy }

func (s *Service) setAuthOverride(ctx context.Context, key string, value *bool) error {
	identity, present := authn.IdentityFromContext(ctx)
	if !present || !authz.HasSSOAuthority(identity, s.opts.RuntimeValues[keyAuth], s.opts.RuntimeValues[keyMultiTenancy]) {
		return ErrAuthOverrideAuthority
	}
	store, ok := s.store.(authOverrideStore)
	if !ok {
		return ErrStoreUnset
	}
	return store.updateAuthOverrides(ctx, func(existing map[string]authOverride) ([]authOverrideChange, error) {
		if hasUnprovenAuthOverride(existing) {
			return nil, ErrUnprovenAuthOverrides
		}
		if value == nil {
			delete(existing, key)
		} else {
			existing[key] = authOverride{value: *value, proven: true}
		}
		if err := s.validateAuthOverrides(existing); err != nil {
			return nil, err
		}
		return []authOverrideChange{{key: key, value: value}}, nil
	})
}

// ResolveStartup confirms legacy trust overrides before building services and
// validates the prospective values both with and without environment pins.
func (s *Service) ResolveStartup(ctx context.Context) ([]RuntimeFlagState, error) {
	store, ok := s.store.(authOverrideStore)
	if !ok {
		return nil, ErrStoreUnset
	}
	if err := store.updateAuthOverrides(ctx, s.confirmAuthOverrides); err != nil {
		return nil, err
	}
	return s.ListStates(ctx)
}

// RecoveryUsesTenancy resolves the startup trust flags without writing
// overrides or migrating a schema. The caller owns the offline database.
func RecoveryUsesTenancy(ctx context.Context, reader *sqlx.DB, opts Options) (bool, error) {
	existing, err := loadAuthOverrides(ctx, reader)
	if err != nil {
		return false, err
	}
	service := Service{opts: opts}
	if _, err := service.confirmAuthOverrides(existing); err != nil {
		return false, err
	}
	if opts.IsExplicitEnv(envMultiTenancy) {
		return opts.EnvValues[envMultiTenancy], nil
	}
	return service.unpinnedAuthFlag(existing, keyMultiTenancy), nil
}

func hasUnprovenAuthOverride(existing map[string]authOverride) bool {
	for _, override := range existing {
		if !override.proven {
			return true
		}
	}
	return false
}

func (s *Service) confirmAuthOverrides(existing map[string]authOverride) ([]authOverrideChange, error) {
	if !hasUnprovenAuthOverride(existing) {
		return nil, s.validateAuthOverrides(existing)
	}
	if !s.opts.IsExplicitEnv(envAuth) || !s.opts.IsExplicitEnv(envMultiTenancy) {
		return nil, ErrUnprovenAuthOverrides
	}
	auth, tenancy := s.opts.EnvValues[envAuth], s.opts.EnvValues[envMultiTenancy]
	existing[keyAuth] = authOverride{value: auth, proven: true}
	existing[keyMultiTenancy] = authOverride{value: tenancy, proven: true}
	if err := s.validateAuthOverrides(existing); err != nil {
		return nil, err
	}
	return []authOverrideChange{{keyAuth, &auth}, {keyMultiTenancy, &tenancy}}, nil
}

func (s *Service) validateAuthOverrides(existing map[string]authOverride) error {
	fallbackAuth := s.unpinnedAuthFlag(existing, keyAuth)
	fallbackTenancy := s.unpinnedAuthFlag(existing, keyMultiTenancy)
	if fallbackTenancy && !fallbackAuth {
		return ErrAuthTenancyPair
	}
	effectiveAuth, effectiveTenancy := fallbackAuth, fallbackTenancy
	if s.opts.IsExplicitEnv(envAuth) {
		effectiveAuth = s.opts.EnvValues[envAuth]
	}
	if s.opts.IsExplicitEnv(envMultiTenancy) {
		effectiveTenancy = s.opts.EnvValues[envMultiTenancy]
	}
	if effectiveTenancy && !effectiveAuth {
		return ErrAuthTenancyPair
	}
	return nil
}

func (s *Service) unpinnedAuthFlag(existing map[string]authOverride, key string) bool {
	if override, ok := existing[key]; ok {
		return override.value
	}
	return s.opts.DefaultValues[key]
}
