package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/authz"
)

func TestExternalAgentTokenHTTPIssuance(t *testing.T) {
	router, svc := newAPIFixture(t, true)
	svc.SetExternalWorkspaceAccess(&auth.ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error { return nil },
		Lookup: func(context.Context, string) (string, bool, error) {
			return "Homelab", true, nil
		},
	})
	client := &apiClient{t: t, router: router}
	setupOn(t, client, "")

	rec := client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", map[string]any{
		"name": "Dot", "workspace_id": "ws-1", "access": store.ExternalAgentAccessCreate,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("mint status = %d body=%s", rec.Code, rec.Body.String())
	}
	var minted struct {
		Token  string `json:"token"`
		Record struct {
			Kind          string  `json:"kind"`
			Status        string  `json:"status"`
			WorkspaceID   *string `json:"workspace_id"`
			WorkspaceName string  `json:"workspace_name"`
			Access        *string `json:"access"`
		} `json:"record"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &minted); err != nil {
		t.Fatal(err)
	}
	if minted.Record.Kind != store.APITokenKindExternalAgent ||
		minted.Record.Status != store.ExternalAgentStatusActive ||
		minted.Record.WorkspaceName != "Homelab" ||
		minted.Record.WorkspaceID == nil || *minted.Record.WorkspaceID != "ws-1" ||
		minted.Record.Access == nil || *minted.Record.Access != store.ExternalAgentAccessCreate {
		t.Fatalf("record = %+v", minted.Record)
	}
	if minted.Token == "" {
		t.Fatal("mint must return the raw token once")
	}

	rec = client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", map[string]any{
		"name": "Bad", "workspace_id": "ws-1", "access": "bogus",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid access status = %d body=%s", rec.Code, rec.Body.String())
	}

	// A valid personal access token still has no live browser session and
	// must not mint an external token.
	user, _, err := svc.Login(context.Background(), "admin@x.dev", "adminpass123", "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, pat, err := svc.MintToken(context.Background(), user.ID, "cli", 0)
	if err != nil {
		t.Fatal(err)
	}
	patClient := &apiClient{t: t, router: router}
	rec = patClient.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", map[string]any{
		"name": "Dot", "workspace_id": "ws-1", "access": store.ExternalAgentAccessRead,
	}, func(request *http.Request) {
		request.Header.Set("Authorization", "Bearer "+pat)
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PAT issuance status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = client.do(http.MethodGet, "/api/v1/auth/tokens", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d body=%s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Tokens []struct {
			Kind   string `json:"kind"`
			Status string `json:"status"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	foundExternal := false
	for _, token := range listed.Tokens {
		if token.Kind == store.APITokenKindExternalAgent && token.Status == store.ExternalAgentStatusActive {
			foundExternal = true
		}
	}
	if !foundExternal {
		t.Fatalf("listed = %+v", listed.Tokens)
	}
}

func TestExternalAgentTokenHTTPIssuanceDisabledAuth(t *testing.T) {
	router, _ := newAPIFixture(t, false)
	client := &apiClient{t: t, router: router}
	rec := client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", map[string]any{
		"name": "Dot", "workspace_id": "ws-1", "access": store.ExternalAgentAccessRead,
	})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled issuance status = %d body=%s", rec.Code, rec.Body.String())
	}
}
