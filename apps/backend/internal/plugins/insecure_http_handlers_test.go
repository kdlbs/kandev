package plugins

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
)

func TestSetAllowInsecureHTTPEndpointPersistsPolicy(t *testing.T) {
	router, svc := newTestRouterWithSettings(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")

	rec := doRequest(router, http.MethodPut, "/api/plugins/kandev-plugin-forgejo/insecure-http",
		`{"allow_insecure_http":true}`, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT insecure-http status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var got store.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.AllowInsecureHTTP {
		t.Fatal("response record AllowInsecureHTTP = false, want true")
	}
	if !svc.AllowsInsecureHTTPForProvider("forgejo") {
		t.Fatal("service policy did not observe the persisted opt-in")
	}
}

func TestSetAllowInsecureHTTPEndpointRejectsNonProviderPlugin(t *testing.T) {
	router, svc := newTestRouterWithSettings(t)
	installTestPlugin(t, svc, "kandev-plugin-slack")

	rec := doRequest(router, http.MethodPut, "/api/plugins/kandev-plugin-slack/insecure-http",
		`{"allow_insecure_http":true}`, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT insecure-http on non-provider status = %d, want 400 (body: %s)", rec.Code, rec.Body.String())
	}
}

func TestSetAllowInsecureHTTPEndpointRequiresAdmin(t *testing.T) {
	router, svc := newTestRouterWithSettingsIdentity(t, authn.Identity{UserID: "member-1", Role: authn.RoleMember})
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")

	rec := doRequest(router, http.MethodPut, "/api/plugins/kandev-plugin-forgejo/insecure-http",
		`{"allow_insecure_http":true}`, map[string]string{"Content-Type": "application/json"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PUT insecure-http as member status = %d, want 403 (body: %s)", rec.Code, rec.Body.String())
	}
}
