package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/prompts/models"
)

func newMemberRouter(t *testing.T) (*gin.Engine, func()) {
	t.Helper()
	return newTestRouterForIdentity(t, authn.Identity{
		UserID: "member-1", Role: authn.RoleMember, OrgID: "org-1",
	})
}

// Import writes configuration, so a member without org.config.manage must be
// rejected before the service runs.
func TestHTTPImportPromptsRequiresConfigScope(t *testing.T) {
	router, cleanup := newMemberRouter(t)
	t.Cleanup(cleanup)
	rec := importPromptsJSON(t, router, promptExportYAML(t, models.PromptPortable{Name: "x", Content: "y"}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body %s", rec.Code, rec.Body.String())
	}
}

// Export needs no permission beyond the list route group, so members can read
// the portable document.
func TestHTTPExportPromptsNeedsNoConfigScope(t *testing.T) {
	router, cleanup := newMemberRouter(t)
	t.Cleanup(cleanup)

	all := getResponse(t, router, "/api/v1/prompts/export")
	if all.Code != http.StatusOK {
		t.Fatalf("export all: expected 200, got %d body %s", all.Code, all.Body.String())
	}

	listed := getResponse(t, router, "/api/v1/prompts")
	var list struct {
		Prompts []struct {
			ID string `json:"id"`
		} `json:"prompts"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Prompts) == 0 {
		t.Fatal("expected seeded built-in prompts")
	}
	one := getResponse(t, router, "/api/v1/prompts/"+list.Prompts[0].ID+"/export")
	if one.Code != http.StatusOK {
		t.Fatalf("export one: expected 200, got %d body %s", one.Code, one.Body.String())
	}
	document := decodeExportBody(t, one)
	if len(document.Prompts) != 1 {
		t.Fatalf("expected one entry, got %+v", document.Prompts)
	}
	// The member still cannot create through the regular route.
	create := postJSON(t, router, "/api/v1/prompts", map[string]string{"name": "member-made", "content": "x"})
	if create.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for member create, got %d", create.Code)
	}
}
