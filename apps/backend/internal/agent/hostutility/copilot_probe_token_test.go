package hostutility

import "testing"

func TestTakeCopilotProbeTokenMovesValueOutOfSharedEnvironment(t *testing.T) {
	env := map[string]string{
		"COPILOT_GITHUB_TOKEN":     "ghu_sentinel",
		"KANDEV_COPILOT_APP_GRANT": "cpg_selector",
		"PATH":                     "/usr/bin",
	}
	token := takeCopilotProbeToken(env, false)
	if token != "ghu_sentinel" {
		t.Fatalf("token = %q", token)
	}
	if _, ok := env["COPILOT_GITHUB_TOKEN"]; ok {
		t.Fatal("token remained in shared environment")
	}
	if _, ok := env["KANDEV_COPILOT_APP_GRANT"]; ok {
		t.Fatal("selector remained in shared environment")
	}
}

func TestProfileContextRevisionDistinguishesGrantIdentityAndLegacyTokens(t *testing.T) {
	base := ProfileProbeContext{
		Scope: "user-1", Env: map[string]string{
			"PATH": "/usr/bin", "COPILOT_GITHUB_TOKEN": "ghu_one",
		},
		CredentialIdentity: "cpg_one", CredentialRevision: "1",
	}
	otherGrant := base
	otherGrant.CredentialIdentity = "cpg_two"
	first := profileContextRevision(nil, base, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1)
	if profileContextRevision(nil, otherGrant, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1) == first {
		t.Fatal("different grant identities shared a cache key")
	}
	rotated := base
	rotated.CredentialRevision = "2"
	if profileContextRevision(nil, rotated, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1) == first {
		t.Fatal("safe grant revision did not change the probe cache identity")
	}
	legacyOne := ProfileProbeContext{
		Scope: "user-1", Env: map[string]string{"COPILOT_GITHUB_TOKEN": "ghu_legacy_one"},
	}
	legacyTwo := ProfileProbeContext{
		Scope: "user-1", Env: map[string]string{"COPILOT_GITHUB_TOKEN": "ghu_legacy_two"},
	}
	if profileContextRevision(nil, legacyOne, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1) ==
		profileContextRevision(nil, legacyTwo, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1) {
		t.Fatal("different legacy tokens shared a cache key")
	}
}

func TestTakeCopilotProbeTokenLeavesLegacyTokenInEnvironment(t *testing.T) {
	env := map[string]string{
		"COPILOT_GITHUB_TOKEN": "ghu_legacy_sentinel",
		"PATH":                 "/usr/bin",
	}
	if token := takeCopilotProbeToken(env, false); token != "" {
		t.Fatalf("legacy token was moved out of the environment: %q", token)
	}
	if env["COPILOT_GITHUB_TOKEN"] != "ghu_legacy_sentinel" {
		t.Fatalf("legacy token = %q, want it preserved", env["COPILOT_GITHUB_TOKEN"])
	}
}

func TestTakeCopilotProbeTokenUsesControllerManagedIdentity(t *testing.T) {
	env := map[string]string{
		"COPILOT_GITHUB_TOKEN": "ghu_managed_sentinel",
		"PATH":                 "/usr/bin",
	}
	token := takeCopilotProbeToken(env, true)
	if token != "ghu_managed_sentinel" {
		t.Fatalf("managed token = %q", token)
	}
	if _, ok := env["COPILOT_GITHUB_TOKEN"]; ok {
		t.Fatal("managed token remained in the shared environment")
	}
}

func TestTakeCopilotProbeTokenWithoutManagedTokenRemovesSelector(t *testing.T) {
	env := map[string]string{
		"KANDEV_COPILOT_APP_GRANT": "cpg_selector",
		"PATH":                     "/usr/bin",
	}
	if token := takeCopilotProbeToken(env, false); token != "" {
		t.Fatalf("selector without a resolved token produced %q", token)
	}
	if _, ok := env["KANDEV_COPILOT_APP_GRANT"]; ok {
		t.Fatal("selector remained in the shared environment")
	}
}
