package agents

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	toml "github.com/pelletier/go-toml/v2"
)

func TestOnlyQualifiedAgentsDeclareDurableState(t *testing.T) {
	for name, agent := range map[string]Agent{
		"codex-acp":        NewCodexACP(),
		"claude-acp":       NewClaudeACP(),
		"codex-app-server": NewCodexAppServer(true),
		"copilot-acp":      NewCopilotACP(),
		"cursor-acp":       NewCursorACP(),
		"omp-acp":          NewOmpACP(),
	} {
		if StateSpecFor(agent) == nil {
			t.Fatalf("%s must declare an AgentStateSpec", name)
		}
	}
	for name, agent := range map[string]Agent{
		"dynamic":      NewDynamicAgent(),
		"opencode-acp": NewOpenCodeACP(),
	} {
		if spec := StateSpecFor(agent); spec != nil {
			t.Fatalf("%s unexpectedly declares durable state: %#v", name, spec)
		}
	}
}

func TestAdditionalAgentStateSpecsQualifyOnlyDirectEnvDelivery(t *testing.T) {
	cases := []struct {
		name       string
		agent      Agent
		subdir     string
		envVar     string
		credential string
		qualified  bool
	}{
		{"claude-acp", NewClaudeACP(), "claude", "CLAUDE_CONFIG_DIR", "ANTHROPIC_API_KEY", false},
		{"codex-app-server", NewCodexAppServer(true), "codex", "CODEX_HOME", "OPENAI_API_KEY", false},
		{"copilot-acp", NewCopilotACP(), "copilot", "COPILOT_HOME", "COPILOT_GITHUB_TOKEN", false},
		{"cursor-acp", NewCursorACP(), "cursor", "CURSOR_CONFIG_DIR", "CURSOR_API_KEY", false},
		{"omp-acp", NewOmpACP(), "omp", "PI_CODING_AGENT_DIR", "ANTHROPIC_API_KEY", false},
	}
	for _, tc := range cases {
		spec := StateSpecFor(tc.agent)
		if spec == nil {
			t.Fatalf("%s has no state spec", tc.name)
		}
		if spec.StateSubdir != tc.subdir || spec.StateEnvVar != tc.envVar {
			t.Fatalf("%s state location = %q/%q", tc.name, spec.StateSubdir, spec.StateEnvVar)
		}
		if spec.Qualified != tc.qualified {
			t.Fatalf("%s Qualified = %v, want %v", tc.name, spec.Qualified, tc.qualified)
		}
		if !spec.DurableSafe(StateDeliveryAPIKey) {
			t.Fatalf("%s API-key delivery is not durable-safe", tc.name)
		}
		if spec.DurableSafe(StateDeliveryGateway) {
			t.Fatalf("%s unexpectedly qualifies gateway delivery", tc.name)
		}
		delivery, ok := spec.CredentialDelivery(map[string]string{tc.credential: "secret"}, false)
		if !ok || delivery != StateDeliveryAPIKey {
			t.Fatalf("%s credential delivery = %q, %v", tc.name, delivery, ok)
		}
	}
}

func TestCodexStateSpecQualifiesOnlyKeyAndGatewayDeliveries(t *testing.T) {
	spec := StateSpecFor(NewCodexACP())
	if spec == nil {
		t.Fatal("codex-acp has no state spec")
	}
	if spec.StateSubdir != "codex" || spec.StateEnvVar != "CODEX_HOME" || spec.StateConfigRelPath != "config.toml" {
		t.Fatalf("codex state spec = %#v", spec)
	}
	if !spec.Qualified {
		t.Fatal("codex-acp Phase 1A declaration lost its recorded qualification")
	}
	if spec.RuntimePackage != "@agentclientprotocol/codex-acp" ||
		spec.MinRuntimeVersion != "2.12.1" ||
		spec.BinaryOverrideEnvVar != "CODEX_PATH" {
		t.Fatalf("codex runtime qualification = %#v", spec)
	}
	minVersion, err := semver.NewVersion(spec.MinRuntimeVersion)
	if err != nil {
		t.Fatal(err)
	}
	defaultVersion, err := semver.NewVersion(NewCodexACP().ManagedNPMRuntime().DefaultVersionOrPinned())
	if err != nil {
		t.Fatal(err)
	}
	if defaultVersion.LessThan(minVersion) {
		t.Fatalf("managed default %q is below the qualified floor %q; re-run qualification and update the floor",
			defaultVersion, spec.MinRuntimeVersion)
	}
	for _, delivery := range []string{StateDeliveryAPIKey, StateDeliveryGateway} {
		if !spec.DurableSafe(delivery) {
			t.Fatalf("delivery %q is not durable-safe", delivery)
		}
	}
	if spec.DurableSafe("auth_file") || spec.DurableSafe("") {
		t.Fatal("unqualified delivery is durable-safe")
	}
}

func TestCodexShellOverlayMatchesGoOverlay(t *testing.T) {
	spec := StateSpecFor(NewCodexACP())
	if spec.StateConfigKey != "cli_auth_credentials_store" ||
		spec.StateConfigValue != codexEphemeralAuthStore {
		t.Fatalf("shell overlay key/value = %q/%q", spec.StateConfigKey, spec.StateConfigValue)
	}
}

func TestCodexEphemeralStoreConfigPreservesPortableSettings(t *testing.T) {
	spec := StateSpecFor(NewCodexACP())
	merged, err := spec.EphemeralStoreConfig([]byte(`
model = "gpt-5"
approval_policy = "never"
`))
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]interface{}
	if err := toml.Unmarshal(merged, &values); err != nil {
		t.Fatal(err)
	}
	if values["model"] != "gpt-5" || values["approval_policy"] != "never" {
		t.Fatalf("portable settings were lost: %#v", values)
	}
	if values["cli_auth_credentials_store"] != codexEphemeralAuthStore {
		t.Fatalf("credential store = %#v", values["cli_auth_credentials_store"])
	}

	replaced, err := spec.EphemeralStoreConfig([]byte(`cli_auth_credentials_store = "file"`))
	if err != nil {
		t.Fatal(err)
	}
	var replacedValues map[string]interface{}
	if err := toml.Unmarshal(replaced, &replacedValues); err != nil {
		t.Fatal(err)
	}
	if replacedValues["cli_auth_credentials_store"] != codexEphemeralAuthStore {
		t.Fatalf("existing credential store was not replaced: %#v", replacedValues["cli_auth_credentials_store"])
	}
}

func TestCodexEphemeralStoreConfigCreatesConfigAndRejectsMalformedTOML(t *testing.T) {
	spec := StateSpecFor(NewCodexACP())
	merged, err := spec.EphemeralStoreConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	var values map[string]interface{}
	if err := toml.Unmarshal(merged, &values); err != nil {
		t.Fatal(err)
	}
	if values["cli_auth_credentials_store"] != codexEphemeralAuthStore {
		t.Fatalf("created config = %s", merged)
	}
	if _, err := spec.EphemeralStoreConfig([]byte("model = [unterminated")); err == nil {
		t.Fatal("accepted malformed Codex config")
	}
}
