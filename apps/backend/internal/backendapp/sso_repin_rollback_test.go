package backendapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/testutil"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestSQLiteSSORepinRollback(t *testing.T) {
	runSSORepinRollbacks(t, func(t *testing.T) ssoCredentialFixture { return newSSOCredentialFixture(t, "") })
}

func TestPostgresSSORepinRollback(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	runSSORepinRollbacks(t, func(t *testing.T) ssoCredentialFixture {
		return newSSOCredentialFixtureWithDB(t, "", testutil.OpenIsolatedPostgres(t, dsn))
	})
}

func runSSORepinRollbacks(t *testing.T, fixture func(*testing.T) ssoCredentialFixture) {
	t.Helper()
	t.Run("AfterLinkDeletion", func(t *testing.T) { testSSORepinRollback(t, fixture(t), true) })
	t.Run("BeforeCommitAfterAllWrites", func(t *testing.T) { testSSORepinRollback(t, fixture(t), false) })
}

func testSSORepinRollback(t *testing.T, f ssoCredentialFixture, afterDelete bool) {
	t.Helper()
	row := policyTestRow(t, f.store, "fixture", "oidc")
	link := store.SSOIdentity{UserID: userstore.DefaultUserID, PluginID: row.PluginID, ProviderID: row.ProviderID,
		Issuer: row.Issuer, Subject: "retained", CreatedAt: time.Now().UTC()}
	require.NoError(t, link.Insert(t.Context(), f.conn))
	browser, err := auth.NewBrowserDelivery(f.svc, make([]byte, 32), "https://policy.example.test")
	require.NoError(t, err)
	adapter := &ssoPolicyTestAuthority{svc: f.svc, start: make(map[string]string),
		enter: make(chan auth.SSOAdapterRequest, 1), leave: make(chan struct{})}
	flow := auth.NewSSOFlow(browser, adapter)
	callback, secret, _ := policyTestCallback(t, flow, browser, row, "a")
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	result := make(chan auth.SSOResponse, 1)
	go func() { result <- flow.Callback(callback.WithContext(ctx), row.PluginID, row.ProviderID) }()
	dispatched := awaitPolicyDispatch(t, adapter, result)
	require.Equal(t, row.Endpoint, dispatched.Pins.Endpoint)

	next := store.SSOProviderPins{Issuer: row.Issuer, Endpoint: "https://issuer.example.test/replacement"}
	if afterDelete {
		installRepinDeleteGuard(t, f.conn)
		_, err := f.store.RepinSSOProvider(t.Context(), row.SSOProviderKey, row.Revision, next, true)
		require.ErrorContains(t, err, "re-pin link deletion staged")
	} else {
		rollbackRepinWrites(t, f, row, next)
	}
	assertSSORepinState(t, f, row, link)
	close(adapter.leave)
	completed := <-result
	require.Empty(t, completed.Outcome)
	require.NotNil(t, completed.Cookie)
	callback.AddCookie(completed.Cookie)
	_, err = browser.AdmitReadback(callback, secret)
	require.NoError(t, err)
}

func rollbackRepinWrites(t *testing.T, f ssoCredentialFixture, original store.SSOProviderPolicy, pins store.SSOProviderPins) {
	t.Helper()
	disallowCommit := errors.New("test: all re-pin changes staged, refusing commit")
	err := f.store.WithAuthMutation(t.Context(), func(tx *sqlx.Tx) error {
		next, err := store.RepinSSOProviderTx(t.Context(), tx, original.SSOProviderKey, original.Revision, pins, true)
		require.NoError(t, err)
		require.Equal(t, original.Revision+1, next.Revision)
		require.Equal(t, original.Fence+1, next.Fence)
		require.Equal(t, pins, next.SSOProviderPins)
		require.NoError(t, store.LockSSOProviderFence(t.Context(), tx, next))
		var remaining bool
		require.NoError(t, tx.GetContext(t.Context(), &remaining, tx.Rebind(`SELECT EXISTS(
			SELECT 1 FROM auth_sso_identities WHERE plugin_id = ? AND provider_id = ?)`), next.PluginID, next.ProviderID))
		require.False(t, remaining)
		return disallowCommit
	})
	require.ErrorIs(t, err, disallowCommit)
}

func assertSSORepinState(t *testing.T, f ssoCredentialFixture, original store.SSOProviderPolicy, link store.SSOIdentity) {
	t.Helper()
	policy, err := f.store.GetSSOProviderPolicy(t.Context(), original.SSOProviderKey)
	require.NoError(t, err)
	require.Equal(t, original, policy)
	retained, err := f.store.LookupSSOIdentity(t.Context(), link.PluginID, link.ProviderID, link.Subject)
	require.NoError(t, err)
	require.Equal(t, link.ID, retained.ID)
}

func installRepinDeleteGuard(t *testing.T, conn *sqlx.DB) {
	t.Helper()
	const deleted = `NOT EXISTS (SELECT 1 FROM auth_sso_identities
		WHERE plugin_id = OLD.plugin_id AND provider_id = OLD.provider_id AND subject = 'retained')`
	const message = "re-pin link deletion staged"
	if conn.DriverName() == "pgx" {
		_, err := conn.Exec(`CREATE FUNCTION test_fail_repin() RETURNS trigger LANGUAGE plpgsql AS $$
			BEGIN IF ` + deleted + ` THEN RAISE EXCEPTION '` + message + `'; END IF; RETURN NEW; END $$`)
		require.NoError(t, err)
		_, err = conn.Exec(`CREATE TRIGGER test_fail_repin BEFORE UPDATE OF authorization_endpoint ON auth_sso_provider_policies
			FOR EACH ROW EXECUTE FUNCTION test_fail_repin()`)
		require.NoError(t, err)
		return
	}
	_, err := conn.Exec(strings.Join([]string{`CREATE TRIGGER test_fail_repin BEFORE UPDATE OF authorization_endpoint ON auth_sso_provider_policies`,
		`WHEN`, deleted, `BEGIN SELECT RAISE(ABORT, '` + message + `'); END`}, " "))
	require.NoError(t, err)
}
