package backendapp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/plugins"
	"github.com/kandev/kandev/internal/plugins/manifest"
	pluginruntime "github.com/kandev/kandev/internal/plugins/runtime"
	"github.com/kandev/kandev/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

const legacySSOLoginHeader = "X-Kandev-Auth-Login"

func (rt *ssoUpgradeRuntime) probeLegacyWebhookLogin(t *testing.T, ctx context.Context) string {
	t.Helper()
	const pluginID = "legacy-sso-plugin"
	record, initiateURL := legacySSOProviderForProbe(t, rt, pluginID)
	// Each disposable copy has a different home. Launch its restored executable
	// instead of the absolute path recorded in the source installation.
	pluginDir := filepath.Join(rt.target.home, "plugins")
	restored := *record
	restored.InstallPath = filepath.Join(pluginDir, pluginID, record.Version)
	manager := pluginruntime.NewManager(pluginDir, nil, newTestLogger())
	defer manager.StopAll()
	require.NoError(t, manager.Start(ctx, &restored, func(string) pluginsdk.Host { return nil }))
	rt.pluginSv.SetRuntime(manager)
	rt.pluginSv.SetAuthLoginBridge(pluginSSOBridge{auth: rt.authSvc})

	defer gin.SetMode(gin.Mode())
	gin.SetMode(gin.TestMode)
	router := gin.New()
	plugins.RegisterRoutes(router, rt.pluginSv, nil, newTestLogger())
	initiate := serveLegacySSOInitiation(t, router, initiateURL, ctx)
	callback, callbackResult := serveLegacySSOCallback(t, router, pluginID, initiate.Host, ctx)

	return legacySSOLoginOutcome(t, rt, ctx, callback, callbackResult)
}

func legacySSOProviderForProbe(t *testing.T, rt *ssoUpgradeRuntime, pluginID string) (*store.Record, string) {
	t.Helper()
	record, ok := rt.pluginSv.Registry().Get(pluginID)
	require.True(t, ok, "legacy plugin record must come from the seeded installation")
	require.Equal(t, store.StatusActive, record.Status)
	require.True(t, record.Capabilities.Auth)
	require.NotEmpty(t, record.AuthProviders)
	require.Equal(t, "legacy-oidc", record.AuthProviders[0].ID)
	provider := record.AuthProviders[0]
	providers := rt.pluginSv.SSOProviders()
	require.Len(t, providers, 1)
	require.Equal(t, provider.ID, providers[0].ID)
	wantInitiatePath := "/api/plugins/" + pluginID + "/webhooks/" + provider.Initiate
	require.Equal(t, wantInitiatePath, providers[0].InitiateURL)
	callback, callbackDeclared := findUpgradeWebhook(record.Webhooks, "callback")
	require.True(t, callbackDeclared)
	require.Equal(t, manifest.WebhookAccessPublic, callback.EffectiveAccess(record.APIVersion))
	return record, providers[0].InitiateURL
}

const legacySSOExecutable = `#!/bin/sh
exec "$KANDEV_TEST_SSO_LEGACY_BINARY" -test.run='^TestSSOLegacyPluginProcess$'
`

func TestSSOLegacyPluginProcess(t *testing.T) {
	if os.Getenv(pluginsdk.Handshake.MagicCookieKey) != pluginsdk.Handshake.MagicCookieValue {
		t.Skip("only run as the legacy plugin subprocess")
	}
	pluginsdk.Serve(&ssoUpgradeLegacyPlugin{})
}

func serveLegacySSOInitiation(t *testing.T, router *gin.Engine, initiateURL string, ctx context.Context) *http.Request {
	t.Helper()
	initiate := httptest.NewRequest(http.MethodGet, initiateURL, nil)
	initiate.Host = "upgrade.example.test"
	initiate = initiate.WithContext(ctx)
	initiateResult := httptest.NewRecorder()
	router.ServeHTTP(initiateResult, initiate)
	require.Equal(t, http.StatusFound, initiateResult.Code)
	require.Equal(t, "https://id.example/authorize", initiateResult.Header().Get("Location"))
	return initiate
}

func serveLegacySSOCallback(t *testing.T, router *gin.Engine, pluginID, host string, ctx context.Context) (*http.Request, *httptest.ResponseRecorder) {
	t.Helper()
	callback := httptest.NewRequest(http.MethodGet,
		"/api/plugins/"+pluginID+"/webhooks/callback?code=fixture-code&state=fixture-state", nil)
	callback.Host = host
	callback.RemoteAddr = "127.0.0.1:34567"
	callback = callback.WithContext(ctx)
	callbackResult := httptest.NewRecorder()
	router.ServeHTTP(callbackResult, callback)
	return callback, callbackResult
}

func legacySSOLoginOutcome(t *testing.T, rt *ssoUpgradeRuntime, ctx context.Context, callback *http.Request, callbackResult *httptest.ResponseRecorder) string {
	t.Helper()
	require.Equal(t, http.StatusFound, callbackResult.Code)
	require.Equal(t, "/", callbackResult.Header().Get("Location"))
	require.Empty(t, callbackResult.Header().Get(legacySSOLoginHeader), "the login assertion must be consumed by the host")

	cookieName := rt.authSvc.CookieNameForRequest(callback)
	var token string
	for _, cookie := range callbackResult.Result().Cookies() {
		if cookie.Name == cookieName {
			token = cookie.Value
		}
	}
	require.NotEmpty(t, token, "the host bridge must issue its session cookie")
	identity, valid, err := rt.authSvc.ResolveSessionToken(ctx, token, "127.0.0.1")
	require.NoError(t, err)
	require.True(t, valid)
	require.Equal(t, ssoSeedLegacyUserID, identity.UserID, "the assertion must resolve through the seeded provider/subject link")
	return "ok:" + identity.UserID
}

func findUpgradeWebhook(webhooks []manifest.Webhook, key string) (manifest.Webhook, bool) {
	for _, webhook := range webhooks {
		if webhook.Key == key {
			return webhook, true
		}
	}
	return manifest.Webhook{}, false
}

type ssoUpgradeLegacyPlugin struct {
	pluginsdk.UnimplementedPlugin
}

func (p *ssoUpgradeLegacyPlugin) HandleWebhook(_ context.Context, req *pluginsdk.WebhookRequest) (*pluginsdk.WebhookResponse, error) {
	switch req.WebhookKey {
	case "initiate":
		return &pluginsdk.WebhookResponse{Status: http.StatusFound, Headers: map[string]string{
			"Location": "https://id.example/authorize",
		}}, nil
	case "callback":
		if req.Method != http.MethodGet || req.Query != "code=fixture-code&state=fixture-state" {
			return nil, fmt.Errorf("unexpected callback request")
		}
		assertion, err := json.Marshal(struct {
			Provider    string `json:"provider"`
			Subject     string `json:"subject"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
		}{
			Provider: ssoLegacyProvider, Subject: ssoLegacySubject, Email: "legacy@example.test", DisplayName: "Legacy",
		})
		if err != nil {
			return nil, err
		}
		return &pluginsdk.WebhookResponse{Status: http.StatusFound, Headers: map[string]string{
			"Location":           "/",
			legacySSOLoginHeader: string(assertion),
		}}, nil
	default:
		return &pluginsdk.WebhookResponse{Status: http.StatusNotFound}, nil
	}
}
