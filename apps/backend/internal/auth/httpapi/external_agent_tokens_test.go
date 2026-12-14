package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/auth"
	"github.com/kdlbs/kandev/apps/backend/internal/auth/store"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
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

func TestExternalAgentTokenHTTPIssuanceWithExtendedGrant(t *testing.T) {
	router, svc := newAPIFixture(t, true)
	allowWrite := true
	svc.SetExternalWorkspaceAccess(&auth.ExternalWorkspaceAccess{
		Authorize: func(_ context.Context, workspaceID string, scope authz.Scope) error {
			if scope == authz.ScopeTaskWrite && workspaceID == "ws-read-only" ||
				!allowWrite && scope != authz.ScopeWorkspaceRead {
				return auth.ErrExternalAgentWorkspaceForbidden
			}
			return nil
		},
		Lookup: func(_ context.Context, workspaceID string) (string, bool, error) {
			return "Name " + workspaceID, workspaceID != "ws-missing", nil
		},
		List: func(context.Context) ([]auth.ExternalWorkspace, error) {
			return []auth.ExternalWorkspace{
				{ID: "ws-b", Name: "Name ws-b"},
				{ID: "ws-a", Name: "Name ws-a"},
			}, nil
		},
	})
	client := &apiClient{t: t, router: router}
	setupOn(t, client, "")

	rec := client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", map[string]any{
		"name":              "Manager",
		"workspace_scope":   map[string]any{"mode": "selected", "workspace_ids": []string{"ws-b", "ws-a"}},
		"access":            store.ExternalAgentAccessManage,
		"management_grants": []string{store.ExternalAgentGrantTasks, store.ExternalAgentGrantSessions},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("extended mint status = %d body=%s", rec.Code, rec.Body.String())
	}
	var minted struct {
		Token  string `json:"token"`
		Record struct {
			WorkspaceID               *string                            `json:"workspace_id"`
			WorkspaceScope            *store.ExternalAgentWorkspaceScope `json:"workspace_scope"`
			ManagementGrants          []string                           `json:"management_grants"`
			WorkspaceNames            []string                           `json:"workspace_names"`
			UnavailableWorkspaceCount int                                `json:"unavailable_workspace_count"`
			CanManage                 *bool                              `json:"can_manage"`
			Access                    string                             `json:"access"`
		} `json:"record"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &minted); err != nil {
		t.Fatal(err)
	}
	if minted.Token == "" || minted.Record.WorkspaceID != nil || minted.Record.Access != store.ExternalAgentAccessManage ||
		minted.Record.WorkspaceScope == nil || minted.Record.WorkspaceScope.Mode != store.ExternalAgentWorkspaceModeSelected ||
		len(minted.Record.WorkspaceScope.WorkspaceIDs) != 2 || minted.Record.WorkspaceScope.WorkspaceIDs[0] != "ws-a" ||
		len(minted.Record.ManagementGrants) != 2 || len(minted.Record.WorkspaceNames) != 2 ||
		minted.Record.WorkspaceNames[0] != "Name ws-a" || minted.Record.UnavailableWorkspaceCount != 0 ||
		minted.Record.CanManage == nil || !*minted.Record.CanManage {
		t.Fatalf("extended record = %+v", minted.Record)
	}

	for _, body := range []map[string]any{
		{
			"name": "Missing base", "workspace_scope": map[string]any{"mode": "selected", "workspace_ids": []string{"ws-a"}},
			"access": store.ExternalAgentAccessManage, "management_grants": []string{store.ExternalAgentGrantDelete},
		},
		{
			"name": "Conflicting scope", "workspace_id": "ws-a",
			"workspace_scope": map[string]any{"mode": "selected", "workspace_ids": []string{"ws-a"}}, "access": store.ExternalAgentAccessRead,
		},
	} {
		rec = client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("invalid extended mint status = %d body=%s", rec.Code, rec.Body.String())
		}
	}

	allowWrite = false
	rec = client.do(http.MethodGet, "/api/v1/auth/tokens", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("token list after permission loss status = %d body=%s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Tokens []struct {
			Name      string `json:"name"`
			CanManage *bool  `json:"can_manage"`
			Status    string `json:"status"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	for _, token := range listed.Tokens {
		if token.Name == "Manager" && (token.CanManage == nil || *token.CanManage || token.Status != store.ExternalAgentStatusActive) {
			t.Fatalf("permission-loss record = %+v", token)
		}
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
