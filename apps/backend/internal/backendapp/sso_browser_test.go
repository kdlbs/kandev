package backendapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	"github.com/kandev/kandev/internal/startup"
)

const (
	testSSOOrigin   = "https://kandev.example.test:8443"
	testTrustedPeer = "192.0.2.10:2000"
)

type ssoBrowserVariant struct {
	name      string
	request   func(*http.Request)
	canonical bool
}

func ssoBrowserVariants() []ssoBrowserVariant {
	forward := func(r *http.Request) {
		r.TLS = nil
		r.Host = "backend.internal:3000"
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Forwarded-Host", "kandev.example.test:8443")
	}
	return []ssoBrowserVariant{
		{"DirectHTTPS", func(*http.Request) {}, true},
		{"TrustedForwarded", forward, true},
		{"UntrustedForwarded", func(r *http.Request) { forward(r); r.RemoteAddr = "192.0.2.11:2000" }, false},
		{"WrongMethod", func(r *http.Request) { r.Method = http.MethodPost }, false},
		{"WrongOrigin", func(r *http.Request) { r.Host = "kandev.example.test:9443" }, false},
		{"WrongPath", func(r *http.Request) { r.URL.Path += "/extra" }, false},
		{"AmbiguousForwardedAuthority", func(r *http.Request) {
			forward(r)
			r.Header.Add("X-Forwarded-Host", "unrelated.example.test")
		}, false},
		{"EncodedPath", func(r *http.Request) {
			r.URL.RawPath = strings.Replace(r.URL.Path, "/oidc", "/%6fidc", 1)
		}, false},
	}
}

func TestSSOBrowserStorageUnavailable(t *testing.T) {
	t.Run("Bootstrap", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Auth.CanonicalOrigin = testSSOOrigin
		cfg.Server.Host = "127.0.0.1"
		cfg.Server.Port = freePort(t)
		cfg.Server.TrustedProxies = []string{"192.0.2.10"}
		handler, server, listeners, err := bindBootstrapListeners(cfg, testLogger(t), "test")
		require.NoError(t, err)
		t.Cleanup(func() {
			listeners.Stop()
			require.NoError(t, server.Close())
		})
		assertSSOBrowserVariants(t, handler)
		assertSSOBootstrapControls(t, handler)
	})
	t.Run("RequiredStores", func(t *testing.T) {
		tracker := ssoRequiredStoreTracker(t)
		require.NoError(t, tracker.RecordProbe("auth", errTestPersistence))
		f := newSSOCredentialFixture(t, "")
		router := newApplicationRouter(t, ssoApplicationConfig(), f.svc, requiredstores.NewHealth(tracker, nil, nil))
		assertSSOBrowserVariants(t, router)
		assertSSOJSONControls(t, router, `"code":"persistence_unavailable"`)
	})
	t.Run("CookieLookup", assertSSOCookieLookupFailure)
}

func ssoApplicationConfig() *config.Config {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.CanonicalOrigin = testSSOOrigin
	cfg.Server.TrustedProxies = []string{"192.0.2.10"}
	return cfg
}

func ssoRequiredStoreTracker(t *testing.T) *requiredstores.Tracker {
	t.Helper()
	tracker, err := requiredstores.NewTracker([]requiredstores.Descriptor{{
		ID: "auth", OwnerPackage: "internal/auth/store", RequiredTables: []string{"auth_sessions"},
		Sweep: startup.StepStoresRepositories,
	}})
	require.NoError(t, err)
	require.NoError(t, tracker.RecordSuccess("auth"))
	return tracker
}

func assertSSOBrowserVariants(t *testing.T, handler http.Handler) {
	t.Helper()
	assertSSOBrowserVariantStatus(t, handler, func(ssoBrowserVariant) int { return http.StatusServiceUnavailable })
}

func assertSSOBrowserVariantStatus(t *testing.T, handler http.Handler, status func(ssoBrowserVariant) int) {
	t.Helper()
	for _, v := range ssoBrowserVariants() {
		t.Run(v.name, func(t *testing.T) {
			for _, route := range []struct{ name, path string }{{"Start", "start"}, {"Callback", "callback"}} {
				t.Run(route.name, func(t *testing.T) {
					r := httptest.NewRequest(http.MethodGet, testSSOOrigin+"/api/v1/auth/sso/"+route.path+"/adapter/oidc?state=opaque", nil)
					r.RemoteAddr = testTrustedPeer
					r.Header.Set("Accept-Language", "pt-PT")
					v.request(r)
					rec := serveSSOBrowserTest(handler, r)
					require.Equal(t, status(v), rec.Code)
					require.Empty(t, rec.Header().Values("Set-Cookie"))
					require.Empty(t, rec.Header().Get("Location"))
					if v.canonical {
						require.Contains(t, rec.Header().Get("Content-Type"), "text/html")
						require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
						require.Contains(t, rec.Body.String(), `lang="pt-pt"`)
						require.Contains(t, rec.Body.String(), "sessão")
					} else {
						require.Contains(t, rec.Header().Get("Content-Type"), "application/json")
					}
				})
			}
		})
	}
}

func assertSSOBootstrapControls(t *testing.T, handler http.Handler) {
	t.Helper()
	t.Run("LivenessAndReadiness", func(t *testing.T) {
		for _, want := range []struct {
			path string
			code int
		}{{"/health", 200}, {"/ready", 503}} {
			got := serveSSOBrowserTest(handler, httptest.NewRequest(http.MethodGet, testSSOOrigin+want.path, nil))
			require.Equal(t, want.code, got.Code, want.path)
		}
	})
	assertSSOJSONControls(t, handler, `"status":"starting"`)
}

func assertSSOJSONControls(t *testing.T, handler http.Handler, jsonFragment string) {
	t.Helper()
	for _, want := range []struct{ name, method, path string }{
		{"LinkPOST", http.MethodPost, "/api/v1/auth/identities/links"},
		{"AdjacentAPI", http.MethodGet, "/api/v1/auth/me"},
	} {
		t.Run(want.name, func(t *testing.T) {
			got := serveSSOBrowserTest(handler, httptest.NewRequest(want.method, testSSOOrigin+want.path, nil))
			require.Equal(t, http.StatusServiceUnavailable, got.Code)
			require.Contains(t, got.Header().Get("Content-Type"), "application/json")
			require.Contains(t, got.Body.String(), jsonFragment)
			require.Empty(t, got.Header().Values("Set-Cookie"))
		})
	}
}

func serveSSOBrowserTest(handler http.Handler, request *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request)
	return rec
}
