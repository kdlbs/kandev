package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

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

// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2
// @covers AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8
func TestExternalTokenExpiration(t *testing.T) {
	router, svc := newAPIFixture(t, true)
	svc.SetExternalWorkspaceAccess(&auth.ExternalWorkspaceAccess{
		Authorize: func(context.Context, string, authz.Scope) error { return nil },
		Lookup: func(context.Context, string) (string, bool, error) {
			return "Homelab", true, nil
		},
	})
	client := &apiClient{t: t, router: router}
	setupOn(t, client, "")

	shapes := []struct {
		name  string
		build func(name string) map[string]any
	}{
		{
			name: "single-workspace",
			build: func(name string) map[string]any {
				return map[string]any{
					"name": name, "workspace_id": "ws-1", "access": store.ExternalAgentAccessRead,
				}
			},
		},
		{
			name: "extended",
			build: func(name string) map[string]any {
				return map[string]any{
					"name":            name,
					"workspace_scope": map[string]any{"mode": "selected", "workspace_ids": []string{"ws-1"}},
					"access":          store.ExternalAgentAccessRead,
				}
			},
		},
	}
	cases := []struct {
		name       string
		includeTTL bool
		ttlValue   any
		wantStatus int
		wantHours  int
		unlimited  bool
	}{
		{name: "absent", includeTTL: false, wantStatus: http.StatusCreated, wantHours: 720},
		{name: "null", includeTTL: true, ttlValue: nil, wantStatus: http.StatusCreated, wantHours: 720},
		{name: "zero", includeTTL: true, ttlValue: 0, wantStatus: http.StatusCreated, unlimited: true},
		{name: "one", includeTTL: true, ttlValue: 1, wantStatus: http.StatusCreated, wantHours: 1},
		{name: "max", includeTTL: true, ttlValue: 8760, wantStatus: http.StatusCreated, wantHours: 8760},
		{name: "negative", includeTTL: true, ttlValue: -1, wantStatus: http.StatusBadRequest},
		{name: "over-max", includeTTL: true, ttlValue: 8761, wantStatus: http.StatusBadRequest},
		{name: "fractional", includeTTL: true, ttlValue: 1.5, wantStatus: http.StatusBadRequest},
		{name: "string", includeTTL: true, ttlValue: "24", wantStatus: http.StatusBadRequest},
		{name: "boolean", includeTTL: true, ttlValue: true, wantStatus: http.StatusBadRequest},
		{name: "oversized", includeTTL: true, ttlValue: json.RawMessage("999999999999999999999999"), wantStatus: http.StatusBadRequest},
	}

	type mintedRecord struct {
		Name      string     `json:"name"`
		ExpiresAt *time.Time `json:"expires_at"`
	}
	type mintedResponse struct {
		Token  string       `json:"token"`
		Record mintedRecord `json:"record"`
	}
	mintedByName := map[string]*time.Time{}
	createdCount := 0
	for _, shape := range shapes {
		for _, tc := range cases {
			name := shape.name + "-" + tc.name
			body := shape.build(name)
			if tc.includeTTL {
				body["ttl_hours"] = tc.ttlValue
			}
			before := time.Now().UTC()
			rec := client.do(http.MethodPost, "/api/v1/auth/external-agent-tokens", body)
			after := time.Now().UTC()
			if rec.Code != tc.wantStatus {
				message := rec.Body.String()
				if tc.wantStatus == http.StatusCreated {
					message = "created response redacted"
				}
				t.Fatalf("%s/%s status = %d, want %d: %s", shape.name, tc.name, rec.Code, tc.wantStatus, message)
			}
			if tc.wantStatus != http.StatusCreated {
				if strings.Contains(rec.Body.String(), `"token"`) {
					t.Fatalf("%s/%s invalid request returned a token", shape.name, tc.name)
				}
				list := client.do(http.MethodGet, "/api/v1/auth/tokens", nil)
				if list.Code != http.StatusOK {
					t.Fatalf("list after invalid request status = %d", list.Code)
				}
				var listed struct {
					Tokens []json.RawMessage `json:"tokens"`
				}
				if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
					t.Fatal(err)
				}
				if len(listed.Tokens) != createdCount {
					t.Fatalf("%s/%s wrote a token: count = %d, want %d", shape.name, tc.name, len(listed.Tokens), createdCount)
				}
				continue
			}
			var minted mintedResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &minted); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(minted.Token, "kandev_agent_") || minted.Record.Name != name {
				t.Fatalf("%s/%s returned malformed minted record", shape.name, tc.name)
			}
			if tc.unlimited {
				if minted.Record.ExpiresAt != nil {
					t.Fatalf("%s/%s expires_at = %v, want null", shape.name, tc.name, minted.Record.ExpiresAt)
				}
			} else {
				want := time.Duration(tc.wantHours) * time.Hour
				if minted.Record.ExpiresAt == nil ||
					minted.Record.ExpiresAt.Before(before.Add(want)) ||
					minted.Record.ExpiresAt.After(after.Add(want)) {
					t.Fatalf("%s/%s expires_at outside expected %s window", shape.name, tc.name, want)
				}
			}
			expires := minted.Record.ExpiresAt
			mintedByName[name] = expires
			createdCount++
		}
	}

	list := client.do(http.MethodGet, "/api/v1/auth/tokens", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("list status = %d", list.Code)
	}
	var listed struct {
		Tokens []struct {
			Name      string     `json:"name"`
			Status    string     `json:"status"`
			Kind      string     `json:"kind"`
			ExpiresAt *time.Time `json:"expires_at"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Tokens) != createdCount {
		t.Fatalf("listed token count = %d, want %d", len(listed.Tokens), createdCount)
	}
	seen := map[string]bool{}
	for _, token := range listed.Tokens {
		expected, ok := mintedByName[token.Name]
		if !ok {
			t.Fatalf("unexpected listed token name %q", token.Name)
		}
		seen[token.Name] = true
		if token.Kind != store.APITokenKindExternalAgent || token.Status != store.ExternalAgentStatusActive {
			t.Fatalf("listed %s kind/status = %q/%q", token.Name, token.Kind, token.Status)
		}
		if expected == nil {
			if token.ExpiresAt != nil {
				t.Fatalf("listed %s expires_at = %v, want null", token.Name, token.ExpiresAt)
			}
		} else if token.ExpiresAt == nil || !token.ExpiresAt.Equal(*expected) {
			t.Fatalf("listed %s expiration differs from mint response", token.Name)
		}
	}
	if len(seen) != createdCount {
		t.Fatalf("listed unique names = %d, want %d", len(seen), createdCount)
	}
}
