package secrets

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
	want := ChangeEvent{SecretID: created.ID, WorkspaceID: "ws-1", Personal: true}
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
	var created SecretListItem
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	want := ChangeEvent{SecretID: created.ID, WorkspaceID: "ws", ActorUserID: "owner"}
	assertChanges(t, "create", recorder.take(), want)

	rec = request(http.MethodDelete, "/api/v1/secrets/"+created.ID+"?workspace_id=ws", "")
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("delete status = %d: %s", rec.Code, rec.Body)
	}
	assertChanges(t, "delete", recorder.take(), want)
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
	if len(changes) != 1 || changes[0].SecretID == "" || changes[0].WorkspaceID != "" {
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

func assertChanges(t *testing.T, step string, got []ChangeEvent, want ChangeEvent) {
	t.Helper()
	if len(got) != 1 || got[0] != want {
		t.Fatalf("%s changes = %+v, want [%+v]", step, got, want)
	}
}
