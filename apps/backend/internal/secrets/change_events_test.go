package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
)

type changeRecorder struct{ changes []ChangeEvent }

func (r *changeRecorder) publish(_ context.Context, change ChangeEvent) {
	r.changes = append(r.changes, change)
}

func (r *changeRecorder) take() []ChangeEvent {
	changes := r.changes
	r.changes = nil
	return changes
}

func TestSecretWritesPublishOneChangeWithoutSecretData(t *testing.T) {
	svc := newSecretsHandlerService(t, map[string]bool{"ws-1": true}, nil, nil)
	svc.SetReferenceChecker(func(context.Context, string) ([]Reference, error) { return nil, nil })
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)

	rec := doTransferHTTP(t, router, http.MethodPost, "/api/v1/secrets",
		`{"name":"api-token","value":"value-1","scope":"workspace","workspace_id":"ws-1"}`)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body)
	}
	var created SecretListItem
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	want := ChangeEvent{WorkspaceID: "ws-1", Personal: true}
	assertChanges(t, "create", recorder.take(), want)

	rec = doTransferHTTP(t, router, http.MethodPut, "/api/v1/secrets/"+created.ID+"?workspace_id=ws-1", `{"value":"value-2"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d: %s", rec.Code, rec.Body)
	}
	assertChanges(t, "update", recorder.take(), want)

	rec = doTransferHTTP(t, router, http.MethodDelete, "/api/v1/secrets/"+created.ID+"?workspace_id=ws-1", "")
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body)
	}
	assertChanges(t, "delete", recorder.take(), want)
}

func TestSharedSecretChangeIsNotPersonal(t *testing.T) {
	svc, _ := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	svc.SetReferenceChecker(func(context.Context, string) ([]Reference, error) { return nil, nil })
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body)).WithContext(sharedTestContext("owner"))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}

	rec := request(http.MethodPost, "/api/v1/secrets",
		`{"name":"shared-token","value":"v","scope":"workspace","owner_kind":"workspace","workspace_id":"ws","use_policy":"collaborators"}`)
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body)
	}
	id := itemID(t, rec)
	want := ChangeEvent{WorkspaceID: "ws", ActorUserID: "owner"}
	assertChanges(t, "create", recorder.take(), want)

	rec = request(http.MethodPut, "/api/v1/secrets/"+id+"?workspace_id=ws", `{"value":"rotated"}`)
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("update status = %d: %s", rec.Code, rec.Body)
	}
	assertChanges(t, "update", recorder.take(), want)

	rec = request(http.MethodDelete, "/api/v1/secrets/"+id+"?workspace_id=ws", "")
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body)
	}
	assertChanges(t, "delete", recorder.take(), want)
}

func itemID(t *testing.T, response *httptest.ResponseRecorder) string {
	t.Helper()
	var item SecretListItem
	if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item.ID == "" {
		t.Fatal("response item has no id")
	}
	return item.ID
}

func TestGlobalSecretChangeHasNoWorkspace(t *testing.T) {
	svc := newSecretsHandlerService(t, nil, nil, nil)
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)

	rec := doTransferHTTP(t, router, http.MethodPost, "/api/v1/secrets", `{"name":"global-key","value":"v"}`)
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body)
	}
	changes := recorder.take()
	if len(changes) != 1 || changes[0].WorkspaceID != "" || !changes[0].Personal {
		t.Fatalf("global create changes = %+v", changes)
	}
}

func TestFailedSecretWritePublishesNothing(t *testing.T) {
	svc := newSecretsHandlerService(t, map[string]bool{"ws-1": true}, nil, nil)
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)

	rec := doTransferHTTP(t, router, http.MethodPut, "/api/v1/secrets/missing?workspace_id=ws-1", `{"value":"v"}`)
	if rec.Code < http.StatusBadRequest {
		t.Fatalf("update of a missing secret succeeded: %d", rec.Code)
	}
	if changes := recorder.take(); len(changes) != 0 {
		t.Fatalf("failed update published %+v", changes)
	}
}

func TestSecretRotationInvalidation(t *testing.T) {
	svc, _ := newSharedTestService(t, map[string]authz.WorkspaceRole{
		"owner": authz.WorkspaceRoleOwner, "manager": authz.WorkspaceRoleOwner,
	})
	var routedSecret, routedOrg string
	routed := []string{"workspace-b", "workspace-a", "workspace-b"}
	svc.SetWorkspaceProfileSlotRouter(func(_ context.Context, secretID, orgID string) ([]string, error) {
		routedSecret, routedOrg = secretID, orgID
		return routed, nil
	})
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)
	adminCtx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "manager", Role: authn.RoleAdmin, OrgID: "tenant"})
	item, err := svc.Create(adminCtx, &CreateSecretRequest{
		Name: "central", Value: "before", OwnerKind: OwnerKindOrg, AccessPolicy: AccessPolicyOrg,
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder.take()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/secrets/"+item.ID, bytes.NewBufferString(`{"value":"after"}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(adminCtx)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code >= http.StatusBadRequest {
		t.Fatalf("org rotation status = %d: %s", response.Code, response.Body)
	}
	if routedSecret != item.ID || routedOrg != "tenant" {
		t.Fatalf("router arguments = %q %q", routedSecret, routedOrg)
	}
	changes := recorder.take()
	if len(changes) != 3 || changes[0] != (ChangeEvent{ActorUserID: "manager"}) ||
		changes[1] != (ChangeEvent{WorkspaceID: "workspace-a"}) ||
		changes[2] != (ChangeEvent{WorkspaceID: "workspace-b"}) {
		t.Fatalf("org rotation changes = %+v", changes)
	}

	svc.SetWorkspaceProfileSlotRouter(func(context.Context, string, string) ([]string, error) {
		return []string{"workspace-c"}, errors.New("routing store unavailable")
	})
	request = httptest.NewRequest(http.MethodPut, "/api/v1/secrets/"+item.ID, bytes.NewBufferString(`{"value":"again"}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(adminCtx)
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code >= http.StatusBadRequest {
		t.Fatalf("org rotation with routing failure status = %d: %s", response.Code, response.Body)
	}
	failedLookup := recorder.take()
	if len(failedLookup) != 1 || failedLookup[0] != (ChangeEvent{ActorUserID: "manager"}) {
		t.Fatalf("routing failure widened audience: %+v", failedLookup)
	}
}

func TestSharedRotationInvalidation(t *testing.T) {
	svc, _ := newSharedTestService(t, map[string]authz.WorkspaceRole{"owner": authz.WorkspaceRoleOwner})
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	router := newSecretsHTTPRouter(t, svc)
	ctx := sharedTestContext("owner")
	item, err := svc.Create(ctx, &CreateSecretRequest{
		Name: "team-key", Value: "before", Scope: ScopeWorkspace, WorkspaceID: "ws-1",
		OwnerKind: OwnerKindWorkspace, UsePolicy: UsePolicyCollaborators,
	})
	if err != nil {
		t.Fatal(err)
	}
	recorder.take()
	request := httptest.NewRequest(http.MethodPut, "/api/v1/secrets/"+item.ID+"?workspace_id=ws-1", bytes.NewBufferString(`{"value":"after"}`))
	request.Header.Set("Content-Type", "application/json")
	request = request.WithContext(ctx)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code >= http.StatusBadRequest {
		t.Fatalf("shared rotation status = %d: %s", response.Code, response.Body)
	}
	assertChanges(t, "shared rotation", recorder.take(), ChangeEvent{WorkspaceID: "ws-1", ActorUserID: "owner"})
}

func TestOrgChangeRoutingDetachesPostCommitCancellation(t *testing.T) {
	svc := &Service{}
	recorder := &changeRecorder{}
	svc.SetChangePublisher(recorder.publish)
	var routedSecret, routedOrg, routedUser, routedTenant string
	svc.SetWorkspaceProfileSlotRouter(func(ctx context.Context, secretID, orgID string) ([]string, error) {
		routedSecret, routedOrg = secretID, orgID
		if identity, ok := authn.IdentityFromContext(ctx); ok {
			routedUser, routedTenant = identity.UserID, identity.OrgID
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return []string{"workspace-b", "workspace-a", "workspace-b"}, nil
	})
	ctx, cancel := context.WithCancel(authn.WithIdentity(context.Background(), authn.Identity{
		UserID: "manager", Role: authn.RoleAdmin, OrgID: "tenant",
	}))
	// Simulate the editor disconnecting immediately after the Org write commits.
	cancel()
	svc.publishOrgChange(ctx, "fixture-secret", "tenant")
	if routedSecret != "fixture-secret" || routedOrg != "tenant" ||
		routedUser != "manager" || routedTenant != "tenant" {
		t.Fatalf("routing context = %q/%q identity=%q/%q", routedSecret, routedOrg, routedUser, routedTenant)
	}
	changes := recorder.take()
	want := []ChangeEvent{
		{ActorUserID: "manager"},
		{WorkspaceID: "workspace-a"},
		{WorkspaceID: "workspace-b"},
	}
	if len(changes) != len(want) {
		t.Fatalf("canceled post-commit changes = %+v, want %+v", changes, want)
	}
	for i := range want {
		if changes[i] != want[i] {
			t.Fatalf("canceled post-commit changes = %+v, want %+v", changes, want)
		}
	}

	// A genuine routing failure after cancellation still must not widen the
	// recipient audience beyond the actor.
	svc.SetWorkspaceProfileSlotRouter(func(context.Context, string, string) ([]string, error) {
		return []string{"workspace-c"}, errors.New("routing unavailable")
	})
	svc.publishOrgChange(ctx, "fixture-secret", "tenant")
	failed := recorder.take()
	if len(failed) != 1 || failed[0] != (ChangeEvent{ActorUserID: "manager"}) {
		t.Fatalf("canceled routing failure widened audience: %+v", failed)
	}
}

func assertChanges(t *testing.T, step string, got []ChangeEvent, want ChangeEvent) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("%s changes = %+v, want [%+v]", step, got, want)
	}
}
