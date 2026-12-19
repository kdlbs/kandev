package plugins

import (
	"context"
	"errors"
	"net/http"
	"os"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/plugins/store"
)

func registerPluginRoutesWithIdentity(
	t *testing.T,
	svc *Service,
	identity authn.Identity,
	conversationReaders ...ConversationReader,
) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		authn.SetOnGin(ctx, identity)
		ctx.Next()
	})
	RegisterRoutes(router, svc, nil, testLogger(t), conversationReaders...)
	return router
}

func registerAdminPluginRoutes(t *testing.T, svc *Service) *gin.Engine {
	t.Helper()
	return registerPluginRoutesWithIdentity(t, svc, authn.Identity{
		UserID: "admin-1",
		Role:   authn.RoleAdmin,
	})
}

func registerMemberPluginRoutes(t *testing.T, svc *Service) *gin.Engine {
	t.Helper()
	return registerPluginRoutesWithIdentity(t, svc, authn.Identity{
		UserID: "member-1",
		Role:   authn.RoleMember,
	})
}

func requireMemberForbidden(t *testing.T, recStatus int, responseBody string) {
	t.Helper()
	if recStatus != http.StatusForbidden {
		t.Errorf("status = %d, want 403, body=%s", recStatus, responseBody)
	}
}

func TestPluginManagementUsesIndependentSSOAuthority(t *testing.T) {
	svc, _, _ := newTestService(t)
	svc.SetSSOControlGuard(func(_ context.Context, identity authn.Identity) (bool, bool, error) {
		allowed := identity.SessionID == "local-operator" && identity.Instance &&
			identity.TokenID == "" && !identity.MappedOrgAdmin && identity.CredentialProvenance == "local_password"
		return true, allowed, nil
	})
	paths := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/plugins/install", "{}"},
		{http.MethodPost, "/api/plugins/sync", ""},
		{http.MethodPut, "/api/plugins/settings", `{"auto_update_default":true}`},
		{http.MethodPatch, "/api/plugins/plugin", `{"config":{}}`},
		{http.MethodPut, "/api/plugins/plugin/auto-update", `{"enabled":true}`},
		{http.MethodPut, "/api/plugins/plugin/insecure-http", `{"enabled":true}`},
		{http.MethodPost, "/api/plugins/plugin/enable", ""},
		{http.MethodPost, "/api/plugins/plugin/disable", ""},
		{http.MethodDelete, "/api/plugins/plugin", ""},
		{http.MethodPost, "/api/plugins/marketplace/refresh", ""},
		{http.MethodPost, "/api/plugins/marketplace/sources", `{"name":"x","url":"https://example.test"}`},
		{http.MethodPost, "/api/plugins/themes/prepare", "{}"},
		{http.MethodDelete, "/api/plugins/themes/test?version=1.0.0&installation_id=test", ""},
	}
	identities := []authn.Identity{
		{UserID: "mapped", Role: authn.RoleAdmin, MappedOrgAdmin: true, SessionID: "mapped", CredentialProvenance: "sso"},
		{UserID: "pat", Role: authn.RoleAdmin, TokenID: "pat-1", CredentialProvenance: "pat"},
		{UserID: "linked", Role: authn.RoleAdmin, SessionID: "linked", CredentialProvenance: "local_password"},
		{UserID: "tenant-admin", Role: authn.RoleAdmin, SessionID: "tenant-admin", CredentialProvenance: "local_password"},
	}
	for _, identity := range identities {
		for _, route := range paths {
			router := registerPluginRoutesWithIdentity(t, svc, identity)
			response := doRequest(router, route.method, route.path, route.body, nil)
			if response.Code != http.StatusForbidden {
				t.Errorf("identity %+v %s %s = %d, want 403; body=%s", identity, route.method, route.path,
					response.Code, response.Body.String())
			}
		}
	}

	operator := authn.Identity{
		UserID: "operator", Role: authn.RoleMember, Instance: true, OrgID: "home-org",
		SessionID: "local-operator", CredentialProvenance: "local_password",
	}
	response := doRequest(registerPluginRoutesWithIdentity(t, svc, operator), http.MethodPost, "/api/plugins/plugin/enable", "", nil)
	if response.Code == http.StatusForbidden {
		t.Fatalf("verified local operator was rejected: %d body=%s", response.Code, response.Body.String())
	}
}

func TestUpdateConfigRechecksSSOAuthorityUnderPluginLock(t *testing.T) {
	svc, _, _ := newTestService(t)
	installTestPlugin(t, svc, "kandev-plugin-slack")
	beforeRecord, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	checks := 0
	svc.SetSSOControlGuard(func(_ context.Context, _ authn.Identity) (bool, bool, error) {
		checks++
		// First check is requireNativeAdmin middleware; second check runs under
		// UpdateConfig's plugin locks after simulated concurrent revocation.
		return true, checks == 1, nil
	})
	operator := authn.Identity{
		UserID: "operator", Role: authn.RoleMember, Instance: true, OrgID: "home-org",
		SessionID: "local-operator", CredentialProvenance: "local_password",
	}
	router := registerPluginRoutesWithIdentity(t, svc, operator)
	rec := doRequest(router, http.MethodPatch, "/api/plugins/kandev-plugin-slack", `{"config":{"default_channel":"#revoked"}}`, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("revoked UpdateConfig status = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
	if checks != 2 {
		t.Fatalf("SSO authority guard checks = %d, want 2 (middleware + under lock)", checks)
	}
	afterRecord, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("Get after denial: %v", err)
	}
	if afterRecord.AgentToolPolicyVersion != beforeRecord.AgentToolPolicyVersion {
		t.Fatalf("denied UpdateConfig rotated policy version %q -> %q", beforeRecord.AgentToolPolicyVersion, afterRecord.AgentToolPolicyVersion)
	}
	cfg, err := svc.GetMaskedConfig("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("GetMaskedConfig: %v", err)
	}
	if len(cfg) != 0 {
		t.Fatalf("denied UpdateConfig persisted config: %v", cfg)
	}
}

func TestUpdateConfigHandlerRejectsMemberBeforePersistenceOrRestart(t *testing.T) {
	svc, _, runtime := newTestService(t)
	router := registerMemberPluginRoutes(t, svc)
	installTestPlugin(t, svc, "kandev-plugin-slack")
	startCallsBefore := runtime.startCallCount("kandev-plugin-slack")

	rec := doRequest(router, http.MethodPatch, "/api/plugins/kandev-plugin-slack", `{"config":{"default_channel":"#member"}}`, nil)
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	config, err := svc.GetMaskedConfig("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("GetMaskedConfig: %v", err)
	}
	if len(config) != 0 {
		t.Errorf("member config persisted: %v", config)
	}
	if runtime.stopped("kandev-plugin-slack") {
		t.Error("member config request stopped the running plugin")
	}
	if got := runtime.startCallCount("kandev-plugin-slack"); got != startCallsBefore {
		t.Errorf("start calls = %d, want %d", got, startCallsBefore)
	}
}

func TestSyncHandlerRejectsMemberBeforeInstallingDroppedPackage(t *testing.T) {
	svc, pluginsDir, _, runtime := newTestServiceWithDir(t)
	router := registerMemberPluginRoutes(t, svc)
	tarPath := dropTarball(t, pluginsDir, "kandev-plugin-drop", "kandev-plugin-drop-1.0.0.tar.gz")

	rec := doRequest(router, http.MethodPost, "/api/plugins/sync", "", nil)
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	if _, err := os.Stat(tarPath); err != nil {
		t.Errorf("member sync consumed dropped package: %v", err)
	}
	if _, err := svc.Get("kandev-plugin-drop"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("member sync registered dropped package, error = %v", err)
	}
	if runtime.Running("kandev-plugin-drop") {
		t.Error("member sync started dropped package")
	}
}

func TestUpdateSettingsHandlerRejectsMemberBeforePersistence(t *testing.T) {
	router, svc := newTestRouterWithSettingsIdentity(t, authn.Identity{
		UserID: "member-1",
		Role:   authn.RoleMember,
	})

	rec := doRequest(router, http.MethodPut, "/api/plugins/settings",
		`{"auto_update_default":true}`, map[string]string{"Content-Type": "application/json"})
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	got, err := svc.AutoUpdateDefault()
	if err != nil {
		t.Fatalf("AutoUpdateDefault: %v", err)
	}
	if got {
		t.Error("member changed the global auto-update default")
	}
}

func TestSetAutoUpdateHandlerRejectsMemberBeforePersistence(t *testing.T) {
	router, svc := newTestRouterWithSettingsIdentity(t, authn.Identity{
		UserID: "member-1",
		Role:   authn.RoleMember,
	})
	installTestPlugin(t, svc, "kandev-plugin-slack")

	rec := doRequest(router, http.MethodPut, "/api/plugins/kandev-plugin-slack/auto-update",
		`{"auto_update":true}`, map[string]string{"Content-Type": "application/json"})
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	got, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.AutoUpdate != nil {
		t.Errorf("member persisted auto-update override: %v", *got.AutoUpdate)
	}
}

func TestUninstallHandlerRejectsMemberBeforeRemovalOrStop(t *testing.T) {
	svc, _, runtime := newTestService(t)
	router := registerMemberPluginRoutes(t, svc)
	installTestPlugin(t, svc, "kandev-plugin-slack")

	rec := doRequest(router, http.MethodDelete, "/api/plugins/kandev-plugin-slack", "", nil)
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	got, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("member uninstalled plugin: %v", err)
	}
	if got.Status != StatusActive || !runtime.Running(got.ID) {
		t.Errorf("plugin changed after member uninstall: status=%q running=%v", got.Status, runtime.Running(got.ID))
	}
	if runtime.stopped(got.ID) {
		t.Error("member uninstall stopped the plugin")
	}
}

func TestEnableHandlerRejectsMemberBeforeStart(t *testing.T) {
	svc, _, runtime := newTestService(t)
	router := registerMemberPluginRoutes(t, svc)
	installTestPlugin(t, svc, "kandev-plugin-slack")
	if err := svc.Disable("kandev-plugin-slack"); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	startCallsBefore := runtime.startCallCount("kandev-plugin-slack")

	rec := doRequest(router, http.MethodPost, "/api/plugins/kandev-plugin-slack/enable", "", nil)
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	got, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != StatusDisabled || runtime.Running(got.ID) {
		t.Errorf("plugin changed after member enable: status=%q running=%v", got.Status, runtime.Running(got.ID))
	}
	if calls := runtime.startCallCount(got.ID); calls != startCallsBefore {
		t.Errorf("start calls = %d, want %d", calls, startCallsBefore)
	}
}

func TestDisableHandlerRejectsMemberBeforeStop(t *testing.T) {
	svc, _, runtime := newTestService(t)
	router := registerMemberPluginRoutes(t, svc)
	installTestPlugin(t, svc, "kandev-plugin-slack")

	rec := doRequest(router, http.MethodPost, "/api/plugins/kandev-plugin-slack/disable", "", nil)
	requireMemberForbidden(t, rec.Code, rec.Body.String())
	got, err := svc.Get("kandev-plugin-slack")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != StatusActive || !runtime.Running(got.ID) {
		t.Errorf("plugin changed after member disable: status=%q running=%v", got.Status, runtime.Running(got.ID))
	}
	if runtime.stopped(got.ID) {
		t.Error("member disable stopped the plugin")
	}
}
