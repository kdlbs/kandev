package org

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
)

type controllerAccounts struct{ AccountMigrator }

func (controllerAccounts) DeleteUsersByOrg(context.Context, string) error { return nil }

type controllerData struct{ DataMigrator }

func (controllerData) DeleteOrgData(context.Context, string) error { return nil }

func TestOperatorCannotSuspendOrDeleteOwnOrganization(t *testing.T) {
	router, service, own, _ := newControllerFixture(t)
	ctx := context.Background()

	rec := serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/"+own.ID,
		`{"status":"suspended"}`)
	assertSelfActionRejected(t, rec, "suspend")
	current, err := service.Get(ctx, own.ID)
	if err != nil {
		t.Fatalf("Get own: %v", err)
	}
	if current.Status != string(StatusActive) || current.Name != own.Name {
		t.Fatalf("rejected self-suspend changed the organization: %+v", current)
	}

	rec = serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/"+own.ID,
		`{"name":"Renamed","status":"suspended"}`)
	assertSelfActionRejected(t, rec, "suspend")
	current, err = service.Get(ctx, own.ID)
	if err != nil {
		t.Fatalf("Get own after combined patch: %v", err)
	}
	if current.Name != own.Name || current.Status != string(StatusActive) {
		t.Fatalf("combined rename-and-suspend wrote before rejection: %+v", current)
	}

	rec = serveOrgRequest(router, http.MethodDelete, "/api/v1/instance/orgs/"+own.ID,
		`{"slug":"`+own.Slug+`"}`)
	assertSelfActionRejected(t, rec, "delete")
	if _, err := service.Get(ctx, own.ID); err != nil {
		t.Fatalf("rejected self-delete removed the organization: %v", err)
	}
}

func TestOperatorCanRenameOwnAndManageAnotherOrganization(t *testing.T) {
	router, service, own, other := newControllerFixture(t)
	ctx := context.Background()

	rec := serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/"+own.ID,
		`{"name":"Still mine"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("standalone rename status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if current, err := service.Get(ctx, own.ID); err != nil || current.Name != "Still mine" {
		t.Fatalf("standalone rename not applied: org=%+v err=%v", current, err)
	}

	rec = serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/"+other.ID,
		`{"status":"suspended"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("suspend other status = %d, body=%s", rec.Code, rec.Body.String())
	}
	rec = serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/"+other.ID,
		`{"status":"active"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("resume other status = %d, body=%s", rec.Code, rec.Body.String())
	}
	rec = serveOrgRequest(router, http.MethodDelete, "/api/v1/instance/orgs/"+other.ID,
		`{"slug":"`+other.Slug+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete other status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if _, err := service.Get(ctx, other.ID); err == nil {
		t.Fatal("other organization still exists after deletion")
	}
}

func TestNonOperatorCannotReachOrganizationLifecycle(t *testing.T) {
	service := newControllerService(t)
	router := newOrgRouter(t, service, authn.Identity{
		UserID: "member", Role: authn.RoleMember, OrgID: "org-1",
	})
	rec := serveOrgRequest(router, http.MethodPatch, "/api/v1/instance/orgs/org-1",
		`{"status":"suspended"}`)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func newControllerFixture(t *testing.T) (*gin.Engine, *Service, *Org, *Org) {
	t.Helper()
	service := newControllerService(t)
	own, err := service.Create(context.Background(), "Own", "")
	if err != nil {
		t.Fatalf("Create own: %v", err)
	}
	other, err := service.Create(context.Background(), "Other", "")
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}
	router := newOrgRouter(t, service, authn.Identity{
		UserID: "operator", Role: authn.RoleAdmin, OrgID: own.ID, Instance: true,
	})
	return router, service, own, other
}

func newControllerService(t *testing.T) *Service {
	t.Helper()
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "org-controller.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	store, err := NewStore(db.NewPool(database, database))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	return NewService(store, controllerAccounts{}, controllerData{}, true, log)
}

func newOrgRouter(t *testing.T, service *Service, identity authn.Identity) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		authn.SetOnGin(c, identity)
		c.Next()
	})
	NewController(service, log).RegisterRoutes(router)
	return router
}

func serveOrgRequest(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func assertSelfActionRejected(t *testing.T, rec *httptest.ResponseRecorder, action string) {
	t.Helper()
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Error     string `json:"error"`
		ErrorCode string `json:"error_code"`
		Action    string `json:"action"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
	}
	if payload.ErrorCode != "organization_self_action_forbidden" || payload.Action != action {
		t.Fatalf("rejection = %+v, want stable code and action %q", payload, action)
	}
}
