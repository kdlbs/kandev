package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
)

type fakeAccountBlockState struct {
	states map[string]bool
}

func (f *fakeAccountBlockState) AccountBlockHeld(id string) (bool, bool) {
	held, ok := f.states[id]
	return held, ok
}

func TestAgentSettingsAccountBlockDiscoveryRequiresConfigManage(t *testing.T) {
	repo := newFakeSettingsRepo()
	seedAgent(repo, "agent-1", "claude-acp", false)
	seedProfile(repo, "blocked", "agent-1", "Blocked", "")
	seedProfile(repo, "clear", "agent-1", "Clear", "")
	seedProfile(repo, "unknown", "agent-1", "Unknown", "")

	// A member sees the general profile catalog without account-block state.
	memberRouter, _, _ := newSettingsHarnessAs(t, repo, nil, authn.Identity{
		UserID: "member-1", Role: authn.RoleMember, OrgID: "org-a",
	})
	for _, path := range []string{"/api/v1/agents", "/api/v1/agents/agent-1"} {
		response := doSettingsRequest(memberRouter, http.MethodGet, path, "")
		if response.Code != http.StatusOK {
			t.Fatalf("member GET %s status = %d", path, response.Code)
		}
		if strings.Contains(response.Body.String(), "account_block_held") {
			t.Fatalf("member GET %s leaked account-block state: %s", path, response.Body.String())
		}
	}
	memberRelease := doSettingsRequest(
		memberRouter, http.MethodPost, "/api/v1/agent-profiles/blocked/account-block/release", "")
	if memberRelease.Code != http.StatusForbidden || !strings.Contains(memberRelease.Body.String(), "org.config.manage") {
		t.Fatalf("member release = %d %s, want org.config.manage refusal", memberRelease.Code, memberRelease.Body.String())
	}

	// A mapped org admin receives effective org.config.manage and may discover
	// held, clear and unavailable (omitted) states.
	mappedIdentity := authn.Identity{
		UserID: "mapped-1", Role: authn.RoleMember, OrgID: "org-a", MappedOrgAdmin: true,
	}
	mappedRouter, mappedCtrl, _ := newSettingsHarnessAs(t, repo, nil, mappedIdentity)
	mappedCtrl.SetAccountBlockStateReader(&fakeAccountBlockState{states: map[string]bool{
		"blocked": true,
		"clear":   false,
	}})
	for _, path := range []string{"/api/v1/agents", "/api/v1/agents/agent-1"} {
		response := doSettingsRequest(mappedRouter, http.MethodGet, path, "")
		if response.Code != http.StatusOK {
			t.Fatalf("mapped admin GET %s status = %d", path, response.Code)
		}
		var body struct {
			Agents   []struct{ Profiles []map[string]any } `json:"agents"`
			Profiles []map[string]any                      `json:"profiles"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		profiles := body.Profiles
		if len(body.Agents) > 0 {
			profiles = body.Agents[0].Profiles
		}
		states := map[string]any{}
		for _, profile := range profiles {
			states[profile["id"].(string)] = profile["account_block_held"]
		}
		if states["blocked"] != true || states["clear"] != false {
			t.Fatalf("%s states = %v, want blocked true and clear false", path, states)
		}
		if value, ok := states["unknown"]; !ok || value != nil {
			t.Fatalf("%s unknown state = %v (present=%t), want omitted/unknown distinct from false", path, value, ok)
		}
	}

	// Revoking mapped elevation removes discovery and direct-write access.
	revokedRouter, revokedCtrl, _ := newSettingsHarnessAs(t, repo, nil, authn.Identity{
		UserID: "mapped-1", Role: authn.RoleMember, OrgID: "org-a", MappedOrgAdmin: false,
	})
	revokedCtrl.SetAccountBlockStateReader(&fakeAccountBlockState{states: map[string]bool{"blocked": true}})
	revokedRead := doSettingsRequest(revokedRouter, http.MethodGet, "/api/v1/agents", "")
	if strings.Contains(revokedRead.Body.String(), "account_block_held") {
		t.Fatalf("revoked admin GET leaked account-block state: %s", revokedRead.Body.String())
	}
	revokedRelease := doSettingsRequest(
		revokedRouter, http.MethodPost, "/api/v1/agent-profiles/blocked/account-block/release", "")
	if revokedRelease.Code != http.StatusForbidden {
		t.Fatalf("revoked admin release status = %d, want 403", revokedRelease.Code)
	}
}
