package backendapp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/manifest"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	"github.com/stretchr/testify/require"
)

type sso06OfflinePluginHost struct {
	service *plugins.Service
	store   *pluginstore.FSStore
	manager *pluginruntime.Manager
	dir     string
}

func testSSOOIDC06Stamped(t *testing.T, archive []byte) {
	t.Run("floor", func(t *testing.T) {
		require.NoError(t, verifySSOOIDC06OldHostFloor(t, archive))
	})
	t.Run("no-registration", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, "0.109.0")
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.Error(t, err)
		_, err = host.service.Get(sso06PluginID)
		require.Error(t, err)
		_, err = os.Stat(filepath.Join(host.dir, sso06PluginID, "0.1.0"))
		require.True(t, os.IsNotExist(err))
	})
}

func testSSOOIDC06Unstamped(t *testing.T, archive []byte) {
	t.Run("install", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		record, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Equal(t, manifest.AuthContractV2, record.AuthContract)
		require.Equal(t, sso06PinnedPackageTreeDigest, mustSSO06OfflinePackageDigest(t, host))
	})
	t.Run("legacy-route", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		record, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Empty(t, record.AuthProviders)
		require.Empty(t, record.Webhooks)
		require.Empty(t, host.service.SSOProviders())
		require.Equal(t, http.StatusNotFound, sso06RequestLegacyRoute(t, host, "initiate").Code)
	})
	t.Run("legacy-header", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		record, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Equal(t, manifest.AuthContractV2, record.AuthContract)
		require.Empty(t, record.Webhooks, "the v2 package has no legacy webhook entry point")
		require.Empty(t, host.service.SSOProviders(), "legacy requests cannot dispatch to the v2 package")
		bridge := &sso06OfflineLoginBridge{}
		host.service.SetAuthLoginBridge(bridge)
		response := sso06RequestLegacyRoute(t, host, "callback")
		require.Equal(t, http.StatusNotFound, response.Code)
		require.Empty(t, response.Header().Get("Set-Cookie"))
		require.Zero(t, bridge.calls, "an undeclared legacy callback cannot reach the auth login bridge")
	})
	t.Run("restart", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		before, ok := host.manager.LoadedIdentity(sso06PluginID)
		require.True(t, ok)
		require.NoError(t, host.service.Disable(sso06PluginID))
		require.NoError(t, host.service.Enable(sso06PluginID))
		after, ok := host.manager.LoadedIdentity(sso06PluginID)
		require.True(t, ok)
		require.Greater(t, after.Generation, before.Generation)
		require.Equal(t, before.PackageDigest, after.PackageDigest)
		require.Empty(t, host.service.SSOProviders())
	})
}

func testSSOOIDC06Inactive(t *testing.T, archive []byte) {
	t.Run("absent", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := host.service.SSOV2PackageDigest(sso06PluginID)
		require.Error(t, err)
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("empty", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		stored, err := host.store.GetConfig(sso06PluginID)
		require.NoError(t, err)
		require.Empty(t, stored)
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("partial", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.NoError(t, host.store.SetConfig(sso06PluginID, map[string]any{"issuer": "https://idp.invalid"}))
		require.Error(t, startSSO06Plugin(t, host.service, "https://idp.invalid"))
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("outage", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.NoError(t, host.store.SetConfig(sso06PluginID, sso06OfflineCompleteConfig("https://oidc-host-unavailable.invalid")))
		require.Error(t, startSSO06Plugin(t, host.service, "https://oidc-host-unavailable.invalid"))
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("restart", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.NoError(t, host.service.Disable(sso06PluginID))
		require.NoError(t, host.service.Enable(sso06PluginID))
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("discovery", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Empty(t, host.service.SSOProviders())
	})
	t.Run("start", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Error(t, startSSO06Plugin(t, host.service, "https://idp.invalid"))
	})
	t.Run("callback", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		_, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		attempt := sso06OfflineAttempt(t, host.service, "https://idp.invalid")
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		identity, err := host.service.FinishSSOV2(ctx, attempt, "offline-code")
		require.Error(t, err)
		require.Empty(t, identity)
	})
	t.Run("local", func(t *testing.T) {
		sso := newSSO06FixtureWithArchive(t, "sqlite", archive)
		sso.switchToLegacyMode()
		user, token, err := sso.refresh.auth.Login(sso.refresh.ctx,
			"admin@example.com", "adminpass123", "oidc06-local-control", "127.0.0.1")
		require.NoError(t, err)
		require.NotNil(t, user)
		require.NotEmpty(t, token)
		identity, valid, err := sso.refresh.auth.ResolveSessionToken(sso.refresh.ctx, token, "127.0.0.1")
		require.NoError(t, err)
		require.True(t, valid)
		require.Equal(t, sso.refresh.adminIdentity.UserID, identity.UserID)
		require.Empty(t, sso.refresh.auth.SSOProvidersForLogin(sso.refresh.ctx))
		_, err = sso.pluginService.Get(sso06PluginID)
		require.NoError(t, err)
		_, err = sso.pluginService.GetMaskedConfig(sso06PluginID)
		require.NoError(t, err)
	})
	t.Run("legacy", func(t *testing.T) {
		host := newSSO06OfflinePluginHost(t, plugins.DevKandevVersion)
		record, err := installSSO06OfflinePackage(t, host, archive)
		require.NoError(t, err)
		require.Equal(t, manifest.AuthContractV2, record.AuthContract)
		require.Empty(t, record.AuthProviders)
		require.Empty(t, host.service.SSOProviders())
	})
}

type sso06OfflineLoginBridge struct{ calls int }

func (b *sso06OfflineLoginBridge) LoginExternal(*gin.Context, string, string, string, string) error {
	b.calls++
	return errors.New("unexpected legacy login invocation")
}

func (*sso06OfflineLoginBridge) SessionCookieName() string { return "kandev_session" }

func sso06RequestLegacyRoute(t *testing.T, host *sso06OfflinePluginHost, key string) *httptest.ResponseRecorder {
	t.Helper()
	previousMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(previousMode) })
	router := gin.New()
	plugins.RegisterRoutes(router, host.service, nil, newTestLogger())
	request := httptest.NewRequest(http.MethodGet,
		"/api/plugins/"+sso06PluginID+"/webhooks/"+key, nil)
	request = request.WithContext(authn.WithIdentity(request.Context(), authn.Identity{
		UserID: "oidc06-legacy-route-probe", Role: authn.RoleAdmin,
	}))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func newSSO06OfflinePluginHost(t *testing.T, version string) *sso06OfflinePluginHost {
	t.Helper()
	dir := t.TempDir()
	store := pluginstore.NewFSStore(dir)
	service := plugins.NewService(store, plugins.NewRegistry(), nil, newTestLogger())
	require.NoError(t, service.SetPluginsDir(dir))
	service.SetKandevVersion(version)
	service.SetSecrets(newSSO06ConfigVault())
	manager := pluginruntime.NewManager(dir, nil, newTestLogger(), pluginruntime.WithPingInterval(time.Hour))
	service.SetRuntime(manager)
	t.Cleanup(func() {
		_ = service.Close()
		manager.StopAll()
	})
	return &sso06OfflinePluginHost{service: service, store: store, manager: manager, dir: dir}
}

func installSSO06OfflinePackage(t *testing.T, host *sso06OfflinePluginHost, archive []byte) (*pluginstore.Record, error) {
	t.Helper()
	var installed *pluginstore.Record
	err := installVerifiedArchiveBuffer(bytes.NewReader(archive), sso06PinnedArchiveBytes, sso06PinnedArchiveSHA256,
		func(reader io.Reader) error {
			var err error
			installed, err = host.service.Install(t.Context(), reader)
			return err
		})
	return installed, err
}

func mustSSO06OfflinePackageDigest(t *testing.T, host *sso06OfflinePluginHost) string {
	t.Helper()
	digest, err := host.service.SSOV2PackageDigest(sso06PluginID)
	require.NoError(t, err)
	return digest
}

func startSSO06Plugin(t *testing.T, service *plugins.Service, issuer string) error {
	t.Helper()
	_, err := startSSO06PluginAuthorization(t, service, issuer)
	return err
}

func startSSO06PluginAuthorization(t *testing.T, service *plugins.Service, issuer string) (string, error) {
	t.Helper()
	attempt := sso06OfflineAttempt(t, service, issuer)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	return service.StartSSOV2(ctx, attempt)
}

func sso06OfflineAttempt(t *testing.T, service *plugins.Service, issuer string) plugins.SSOV2Attempt {
	binding := plugins.SSOV2Binding{
		PluginID: sso06PluginID, PackageDigest: mustSSO06OfflinePackageDigest(t, &sso06OfflinePluginHost{service: service}),
		Binding: "offline-binding", Revision: 1, Issuer: issuer, Endpoint: issuer + "/authorize",
		ClientID: "offline-client", RedirectURI: "https://kandev.example/api/v1/sso/callback", GroupClaim: "groups",
	}
	service.SetSSOV2BindingCheck(func(context.Context, plugins.SSOV2Binding) bool { return true })
	resolved, err := service.ResolveSSOV2Runtime(context.Background(), binding)
	require.NoError(t, err)
	return plugins.SSOV2Attempt{Binding: resolved, ID: "offline-attempt", State: "offline-state", Nonce: "offline-nonce"}
}

func sso06OfflineCompleteConfig(issuer string) map[string]any {
	return map[string]any{
		"issuer": issuer, "client_id": "offline-client", "client_secret": "offline-secret",
		"extra_scopes": "", "group_source": "id_token", "group_coverage_confirmed": true,
	}
}
