package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	authstore "github.com/kandev/kandev/internal/auth/store"
)

func TestSSOOperatorDraftCoverageAndRecoveryRoutes(t *testing.T) {
	router, _ := newSSOControlFixture(t)
	admin := &apiClient{t: t, router: router}
	setupOn(t, admin, "kandev.example")
	draftPath := "https://kandev.example/api/v1/sso/admin/bindings"
	createBody := map[string]any{
		"password": "adminpass123", "plugin_id": "plugin-1", "provider_id": "provider-1",
		"issuer": "https://idp.example", "authorization_endpoint": "https://idp.example/auth",
		"client_id": "client-1", "group_claim": "groups", "client_secret_ref": "secret-ref",
		"scope_kind": "instance", "org_id": "",
		"admission_domains": []string{"example.com"}, "admission_groups": []string{"team"},
		"role_rules": []any{},
	}
	if rec := admin.do(http.MethodPost, draftPath, createBody, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site draft = %d, want 403", rec.Code)
	}
	created := admin.do(http.MethodPost, draftPath, createBody, sameSSOControlOrigin)
	if created.Code != http.StatusCreated {
		t.Fatalf("create draft = %d body=%s, want 201", created.Code, created.Body.String())
	}
	var body struct {
		Binding auth.SSOControlBinding `json:"binding"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil || body.Binding.ID == "" {
		t.Fatalf("draft response = %s err=%v", created.Body.String(), err)
	}
	bindingID := body.Binding.ID
	if body.Binding.Enabled || body.Binding.CoverageApproved || body.Binding.Status != "draft" ||
		len(body.Binding.RequiredGroups) != 1 || body.Binding.RequiredGroups[0] != "team" {
		t.Fatalf("draft readback = %+v", body.Binding)
	}
	recoveryPath := "https://kandev.example/api/v1/sso/admin/bindings/" + bindingID + "/recovery-check"
	if rec := admin.do(http.MethodPost, recoveryPath, map[string]any{"password": "adminpass123"}, crossSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site recovery check = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, recoveryPath, map[string]any{"password": "wrong"}, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong-password recovery check = %d, want 403", rec.Code)
	}
	if rec := admin.do(http.MethodPost, recoveryPath, map[string]any{"password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusOK {
		t.Fatalf("recovery check = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	policyPath := "https://kandev.example/api/v1/sso/admin/bindings/" + bindingID + "/policy"
	policy := map[string]any{
		"revision": 1, "password": "adminpass123", "enabled": true,
		"admission_domains": []string{"example.com"}, "admission_groups": []string{"team", "release"},
		"role_rules": []any{},
	}
	saved := admin.do(http.MethodPut, policyPath, policy, sameSSOControlOrigin)
	if saved.Code != http.StatusOK {
		t.Fatalf("save draft policy = %d body=%s, want 200", saved.Code, saved.Body.String())
	}
	reapprovePath := "https://kandev.example/api/v1/sso/admin/bindings/" + bindingID + "/reapprove"
	if rec := admin.do(http.MethodPost, reapprovePath, map[string]any{"revision": 2, "password": "adminpass123"}, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
		t.Fatalf("approval without coverage confirmation = %d, want 403", rec.Code)
	}
	coverage := authstore.SSOCoverageSHA256([]string{"team", "release"}, nil)
	for _, partial := range []map[string]any{
		{"coverage_confirmed": true},
		{"coverage_sha256": coverage},
	} {
		partial["revision"] = 2
		partial["password"] = "adminpass123"
		if rec := admin.do(http.MethodPost, reapprovePath, partial, sameSSOControlOrigin); rec.Code != http.StatusForbidden {
			t.Fatalf("approval with partial coverage confirmation = %d, want 403", rec.Code)
		}
	}
	approved := admin.do(http.MethodPost, reapprovePath, map[string]any{
		"revision": 2, "password": "adminpass123", "coverage_sha256": coverage, "coverage_confirmed": true,
	}, sameSSOControlOrigin)
	if approved.Code != http.StatusOK {
		t.Fatalf("coverage approval = %d body=%s, want 200", approved.Code, approved.Body.String())
	}
	var approvedBody struct {
		Binding auth.SSOControlBinding `json:"binding"`
	}
	if err := json.Unmarshal(approved.Body.Bytes(), &approvedBody); err != nil ||
		!approvedBody.Binding.CoverageApproved || approvedBody.Binding.CoverageSHA256 != coverage {
		t.Fatalf("approved readback = %s err=%v", approved.Body.String(), err)
	}
}
