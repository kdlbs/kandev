package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/common/httpmw"
)

// @covers AC-AGENTS-PROFILE-DUPLICATE-001.3 AC-AGENTS-PROFILE-DUPLICATE-001.4
// @covers AC-AGENTS-PROFILE-DUPLICATE-002.4 AC-AGENTS-PROFILE-DUPLICATE-002.5
func TestDuplicateProfileEndpoint_AppliesChangesAndMcpConfig(t *testing.T) {
	repo := newFakeSettingsRepo()
	repo.putAgent(&models.Agent{ID: "agent-1", Name: "codex-acp", SupportsMCP: true})
	source := repo.putProfile(&models.AgentProfile{
		ID:               "source-1",
		AgentID:          "agent-1",
		Name:             "Default",
		AgentDisplayName: "Codex",
		Model:            "old-model",
		EnvVars:          []models.ProfileEnvVar{{Key: "SOURCE_ONLY", Value: "keep"}},
		Enabled:          true,
	})
	repo.mcpConfigs[source.ID] = &models.AgentProfileMcpConfig{
		ProfileID: source.ID,
		Enabled:   true,
		Servers:   map[string]interface{}{"old": map[string]interface{}{"command": "old"}},
	}
	sourceMcpBefore, err := json.Marshal(repo.mcpConfigs[source.ID])
	if err != nil {
		t.Fatalf("marshal source MCP config before duplicate: %v", err)
	}
	sourceBefore, err := json.Marshal(source)
	if err != nil {
		t.Fatalf("marshal source before duplicate: %v", err)
	}
	router := newSettingsRouter(t, repo, nil)
	body := `{"changes":{"id":"ignored-id","force":true,"name":"Variant","model":"new-model","enabled":false,"env_vars":[{"key":"COPY_ONLY","value":"copy"}]},"mcp_config":{"enabled":false,"servers":{"custom":{"command":"node","args":["server.js"]}},"meta":{"origin":"copy"}}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/agent-profiles/source-1/duplicate", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(httpmw.InterimSettingsInterlockHeader, "test-interlock")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID      string                 `json:"id"`
		Name    string                 `json:"name"`
		Model   string                 `json:"model"`
		Enabled bool                   `json:"enabled"`
		EnvVars []models.ProfileEnvVar `json:"env_vars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.ID == "" || created.ID == source.ID || created.Name != "Variant" || created.Model != "new-model" || created.Enabled {
		t.Fatalf("created profile = %+v, want a changed copy with a fresh ID", created)
	}
	if len(created.EnvVars) != 1 || created.EnvVars[0].Key != "COPY_ONLY" || created.EnvVars[0].Value != "copy" {
		t.Errorf("created env vars = %+v, want only the copy override", created.EnvVars)
	}
	copyMcp := repo.mcpConfigs[created.ID]
	if copyMcp == nil || copyMcp.Enabled || copyMcp.Servers["custom"] == nil || copyMcp.Servers["old"] != nil {
		t.Errorf("copy MCP config = %+v, want the supplied disabled custom config", copyMcp)
	}
	if copyMcp != nil && copyMcp.Meta["origin"] != "copy" {
		t.Errorf("copy MCP metadata = %+v, want origin=copy", copyMcp.Meta)
	}
	sourceAfter, err := json.Marshal(source)
	if err != nil {
		t.Fatalf("marshal source after duplicate: %v", err)
	}
	if string(sourceAfter) != string(sourceBefore) {
		t.Errorf("source changed during duplicate:\nbefore %s\nafter  %s", sourceBefore, sourceAfter)
	}
	sourceMcpAfter, err := json.Marshal(repo.mcpConfigs[source.ID])
	if err != nil {
		t.Fatalf("marshal source MCP config after duplicate: %v", err)
	}
	if string(sourceMcpAfter) != string(sourceMcpBefore) {
		t.Errorf("source MCP config changed during duplicate:\nbefore %s\nafter  %s", sourceMcpBefore, sourceMcpAfter)
	}
}

// @covers AC-AGENTS-PROFILE-DUPLICATE-002.8 AC-AGENTS-PROFILE-DUPLICATE-002.9
func TestDuplicateProfileEndpoint_RejectsInvalidChanges(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{name: "empty name", body: `{"changes":{"name":""}}`, want: "profile name is required"},
		{name: "dynamic changes", body: `{"changes":{"dynamic":{"version":1}}}`, want: "dynamic"},
		{name: "invalid CLI flag", body: `{"changes":{"cli_flags":[{"flag":"\"\""}]}}`, want: "cli_flags[0].flag is required"},
		{name: "invalid environment variable", body: `{"changes":{"env_vars":[{"key":"BAD=KEY","value":"x"}]}}`, want: "invalid profile env vars"},
		{name: "MCP enabled required", body: `{"mcp_config":{"servers":{}}}`, want: "enabled is required"},
		{name: "malformed JSON", body: `{`, want: "invalid payload"},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := newFakeSettingsRepo()
			repo.profiles["source-1"] = &models.AgentProfile{ID: "source-1", AgentID: "agent-1", Name: "Default", Model: "model", Enabled: true}
			router := newSettingsRouter(t, repo, nil)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/agent-profiles/source-1/duplicate", strings.NewReader(test.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set(httpmw.InterimSettingsInterlockHeader, "test-interlock")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
			}
			if !strings.Contains(rec.Body.String(), test.want) {
				t.Errorf("body = %q, want it to contain %q", rec.Body.String(), test.want)
			}
			if len(repo.created) != 0 {
				t.Errorf("created %d profiles for invalid request", len(repo.created))
			}
		})
	}
}
