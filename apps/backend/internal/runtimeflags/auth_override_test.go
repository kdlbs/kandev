package runtimeflags

import (
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
)

func TestRuntimeFlagAuthorityAndMaskedFallback(t *testing.T) {
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	store, err := NewSQLiteStore(database, database)
	require.NoError(t, err)
	options := Options{
		RuntimeValues: map[string]bool{"features.auth": true, "features.multiTenancy": true},
		EnvValues:     map[string]bool{"KANDEV_FEATURES_AUTH": true},
		IsExplicitEnv: func(env string) bool { return env == "KANDEV_FEATURES_AUTH" },
	}
	svc := NewService(store, options)
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "tenant-admin", OrgID: "org", Role: authn.RoleAdmin})
	enabled := true
	_, err = svc.SetOverride(member, "features.multiTenancy", &enabled)
	require.ErrorIs(t, err, ErrAuthOverrideAuthority)
	operator := authn.WithIdentity(t.Context(), authn.Identity{UserID: "operator", Instance: true})
	_, err = svc.SetOverride(operator, "features.multiTenancy", &enabled)
	require.ErrorIs(t, err, ErrAuthTenancyPair)
	saved, err := store.ListOverrides(t.Context())
	require.NoError(t, err)
	require.Empty(t, saved)
}

func TestRuntimeFlagLegacyConfirmationRollsBackValuesAndProvenance(t *testing.T) {
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	store, err := NewSQLiteStore(database, database)
	require.NoError(t, err)
	ctx := t.Context()
	require.NoError(t, store.SetOverride(ctx, keyAuth, false))
	_, err = NewService(store, Options{}).ResolveStartup(ctx)
	require.ErrorIs(t, err, ErrUnprovenAuthOverrides)

	options := Options{
		EnvValues:     map[string]bool{envAuth: true, envMultiTenancy: true},
		IsExplicitEnv: func(env string) bool { return env == envAuth || env == envMultiTenancy },
	}
	_, err = database.Exec(`CREATE TRIGGER reject_second_provenance BEFORE INSERT ON runtime_auth_override_provenance
		WHEN NEW.key = 'features.multiTenancy' BEGIN SELECT RAISE(ABORT, 'fixture interrupted confirmation'); END`)
	require.NoError(t, err)
	_, err = NewService(store, options).ResolveStartup(ctx)
	require.ErrorContains(t, err, "fixture interrupted confirmation")
	overrides, err := store.ListOverrides(ctx)
	require.NoError(t, err)
	require.Equal(t, map[string]bool{keyAuth: false}, overrides)
	_, err = NewService(store, Options{}).ResolveStartup(ctx)
	require.ErrorIs(t, err, ErrUnprovenAuthOverrides)

	_, err = database.Exec(`DROP TRIGGER reject_second_provenance`)
	require.NoError(t, err)
	_, err = NewService(store, options).ResolveStartup(ctx)
	require.NoError(t, err)
	states, err := NewService(store, Options{}).ResolveStartup(ctx)
	require.NoError(t, err)
	require.True(t, stateByKey(t, states, keyAuth).EffectiveValue)
	require.True(t, stateByKey(t, states, keyMultiTenancy).EffectiveValue)
}

func TestRuntimeFlagStartupRevalidatesAfterActualPinRemoval(t *testing.T) {
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = database.Close() })
	store, err := NewSQLiteStore(database, database)
	require.NoError(t, err)
	options := Options{
		DefaultValues: map[string]bool{keyAuth: true, keyMultiTenancy: true},
		EnvValues:     map[string]bool{envAuth: false, envMultiTenancy: false},
		IsExplicitEnv: func(env string) bool { return env == envAuth || env == envMultiTenancy },
	}
	states, err := NewService(store, options).ResolveStartup(t.Context())
	require.NoError(t, err)
	require.False(t, stateByKey(t, states, keyAuth).EffectiveValue)
	require.False(t, stateByKey(t, states, keyMultiTenancy).EffectiveValue)
	options.IsExplicitEnv = func(env string) bool { return env == envAuth }
	_, err = NewService(store, options).ResolveStartup(t.Context())
	require.ErrorIs(t, err, ErrAuthTenancyPair)
}
