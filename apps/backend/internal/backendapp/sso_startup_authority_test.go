package backendapp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/runtimeflags"
)

const (
	testAuthPin    = "KANDEV_FEATURES_AUTH"
	testTenancyPin = "KANDEV_FEATURES_MULTI_TENANCY"
)

func TestSSOStartupAuthority(t *testing.T) {
	t.Run("MaskedInvalidFallback", func(t *testing.T) {
		t.Setenv(testAuthPin, "true")
		t.Setenv(testTenancyPin, "true")
		cfg, _ := loadSSOTrustConfig(t, false, true)
		repos, _, _ := newSSOTrustRepository(t)
		require.False(t, applyStartupRuntimeFlags(t.Context(), cfg, repos, testLogger(t)))
	})
	t.Run("ValidMixedSources", testSSOStartupMixedTrust)
	t.Run("ActualPinRemoval", func(t *testing.T) {
		t.Setenv(testAuthPin, "false")
		t.Setenv(testTenancyPin, "false")
		cfg, path := loadSSOTrustConfig(t, true, true)
		repos, _, _ := newSSOTrustRepository(t)
		require.True(t, applyStartupRuntimeFlags(t.Context(), cfg, repos, testLogger(t)))
		require.NoError(t, os.Unsetenv(testTenancyPin))
		cfg, err := config.LoadWithPath(path)
		require.NoError(t, err)
		require.False(t, applyStartupRuntimeFlags(t.Context(), cfg, repos, testLogger(t)))
	})
	t.Run("InterruptedLegacyConfirmation", testSSOStartupInterruptedTrust)
	t.Run("LivenessThenInvalidExit", testSSOInvalidStartupExitsAfterLiveness)
}

func newSSOTrustRepository(t *testing.T) (*Repositories, *runtimeflags.SQLiteStore, *sqlx.DB) {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	flags, err := runtimeflags.NewSQLiteStore(db, db)
	require.NoError(t, err)
	return &Repositories{RuntimeFlags: flags}, flags, db
}

func loadSSOTrustConfig(t *testing.T, auth, tenancy bool) (*config.Config, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	contents := fmt.Sprintf("features:\n  auth: %t\n  multi_tenancy: %t\n", auth, tenancy)
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	cfg, err := config.LoadWithPath(path)
	require.NoError(t, err)
	return cfg, path
}

func testSSOStartupMixedTrust(t *testing.T) {
	t.Setenv(testAuthPin, "true")
	t.Setenv(testTenancyPin, "false")
	require.NoError(t, os.Unsetenv(testTenancyPin))
	cfg, _ := loadSSOTrustConfig(t, true, false)
	repos, store, _ := newSSOTrustRepository(t)
	seed := runtimeflags.NewService(store, runtimeflags.Options{DefaultValues: map[string]bool{"features.auth": true}})
	authority := authn.WithIdentity(t.Context(), authn.Identity{UserID: "operator", Synthetic: true})
	value := true
	_, err := seed.SetOverride(authority, "features.multiTenancy", &value)
	require.NoError(t, err)
	require.True(t, applyStartupRuntimeFlags(t.Context(), cfg, repos, testLogger(t)))
	require.True(t, cfg.Features.Auth)
	require.True(t, cfg.Features.MultiTenancy)
}

func testSSOStartupInterruptedTrust(t *testing.T) {
	t.Setenv(testAuthPin, "true")
	t.Setenv(testTenancyPin, "true")
	cfg, _ := loadSSOTrustConfig(t, false, false)
	repos, store, db := newSSOTrustRepository(t)
	require.NoError(t, store.SetOverride(t.Context(), "features.auth", false))
	_, err := db.Exec(`CREATE TRIGGER interrupt_confirmation BEFORE INSERT ON runtime_auth_override_provenance
		WHEN NEW.key = 'features.multiTenancy' BEGIN SELECT RAISE(ABORT, 'fixture interrupted confirmation'); END`)
	require.NoError(t, err)
	require.False(t, applyStartupRuntimeFlags(t.Context(), cfg, repos, testLogger(t)))
	actual, err := store.ListOverrides(t.Context())
	require.NoError(t, err)
	require.Equal(t, map[string]bool{"features.auth": false}, actual)
	var records int
	require.NoError(t, db.Get(&records, `SELECT COUNT(*) FROM runtime_auth_override_provenance`))
	require.Zero(t, records)
}

func testSSOInvalidStartupExitsAfterLiveness(t *testing.T) {
	t.Setenv(testAuthPin, "true")
	t.Setenv(testTenancyPin, "true")
	cfg, _ := loadSSOTrustConfig(t, false, true)
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", freePort(t)
	repos, _, _ := newSSOTrustRepository(t)
	entered, release, completed := make(chan struct{}), make(chan struct{}), make(chan bool, 1)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	log := testLogger(t)
	go func() {
		completed <- runWithBootstrap(ctx, cfg, log, func(ctx context.Context) bool {
			close(entered)
			select {
			case <-release:
				return applyStartupRuntimeFlags(ctx, cfg, repos, log)
			case <-ctx.Done():
				return false
			}
		})
	}()
	select {
	case <-entered:
	case <-completed:
		t.Fatal("bootstrap exited before opening liveness")
	}
	status, _, err := getJSON(cfg.Server.Host, cfg.Server.Port, "/health")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	status, _, err = getJSON(cfg.Server.Host, cfg.Server.Port, "/ready")
	require.NoError(t, err)
	require.Equal(t, http.StatusServiceUnavailable, status)
	close(release)
	require.False(t, <-completed)
	_, _, err = getJSON(cfg.Server.Host, cfg.Server.Port, "/health")
	require.Error(t, err)
}
