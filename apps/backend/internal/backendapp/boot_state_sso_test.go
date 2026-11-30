package backendapp

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/plugins/pkgtar/pkgtartest"
	userstore "github.com/kandev/kandev/internal/user/store"
	"github.com/kandev/kandev/internal/webapp"
)

// newSSOTestAuthService provides an isolated auth service in setup mode.
func newSSOTestAuthService(t *testing.T) *auth.Service {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.New(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: st, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	if svc.Mode() == auth.ModeDisabled {
		t.Fatalf("test auth service is disabled; the plugin branch would be unreachable")
	}
	return svc
}

func TestSSOProductionBootDoesNotOfferAdapters(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	authService := newEnabledAuthService(t, cfg)
	pluginsService := newTestPluginsService(t)
	var archive bytes.Buffer
	manifest := fmt.Sprintf(`
id: auth-adapter
api_version: 2
version: 1.0.0
display_name: Adapter
capabilities: {auth: true}
webhooks:
  - {key: start, access: authenticated}
  - {key: callback, access: authenticated}
  - {key: legacy, access: public}
auth_providers:
  - {id: oidc, display_name: Adapter, initiate: start, callback: callback}
  - {id: old, display_name: Legacy, initiate: legacy}
runtime:
  type: binary
  executables:
    %s-%s: server/plugin
`, runtime.GOOS, runtime.GOARCH)
	if err := pkgtartest.WritePackage(&archive, map[string][]byte{
		"manifest.yaml": []byte(manifest),
		"server/plugin": []byte("#!/bin/sh\necho fixture\n"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := pluginsService.Install(t.Context(), &archive); err != nil {
		t.Fatal(err)
	}
	if providers := pluginsService.SSOProviders(); len(providers) != 1 || providers[0].Key != "auth-adapter/oidc" {
		t.Fatalf("active adapter declarations: %+v", providers)
	}
	path := "/"
	req := httptest.NewRequest(http.MethodGet, path, nil)
	state := bootInitialState(t.Context(), req, routeParams{
		authSvc:  authService,
		services: &Services{Plugins: pluginsService},
	}, webapp.ClassifyRoute(path))
	payload := state["auth"].(auth.StatePayload)
	if payload.Authenticated || len(payload.SSOProviders) != 0 {
		t.Errorf("anonymous production auth payload: %+v", payload)
	}
}
