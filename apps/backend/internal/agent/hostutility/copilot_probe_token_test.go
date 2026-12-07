package hostutility

import "testing"

func TestTakeCopilotProbeTokenMovesValueOutOfSharedEnvironment(t *testing.T) {
	env := map[string]string{
		"COPILOT_GITHUB_TOKEN":     "ghu_sentinel",
		"KANDEV_COPILOT_APP_GRANT": "cpg_selector",
		"PATH":                     "/usr/bin",
	}
	token := takeCopilotProbeToken(env)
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

func TestProfileContextRevisionUsesSafeGrantRevision(t *testing.T) {
	base := ProfileProbeContext{
		Scope: "user-1", Env: map[string]string{
			"PATH": "/usr/bin", "COPILOT_GITHUB_TOKEN": "ghu_one",
		},
		CredentialRevision: "1",
	}
	rotated := base
	rotated.Env = map[string]string{
		"PATH": "/usr/bin", "COPILOT_GITHUB_TOKEN": "ghu_two",
	}
	first := profileContextRevision(nil, base, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1)
	same := profileContextRevision(nil, rotated, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1)
	if first != same {
		t.Fatal("raw grant token changed the probe cache identity")
	}
	rotated.CredentialRevision = "2"
	if profileContextRevision(nil, rotated, "copilot-acp", "acp", []string{"copilot"}, false, nil, 1, 1) == first {
		t.Fatal("safe grant revision did not change the probe cache identity")
	}
}
