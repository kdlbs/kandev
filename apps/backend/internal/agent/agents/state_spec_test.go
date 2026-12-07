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
		"opencode-acp":     NewOpenCodeACP(),
	} {
		if StateSpecFor(agent) == nil {
			t.Fatalf("%s must declare an AgentStateSpec", name)
		}
	}
	if spec := StateSpecFor(NewDynamicAgent()); spec != nil {
		t.Fatalf("dynamic unexpectedly declares durable state: %#v", spec)
	}
}

func TestAdditionalAgentStateSpecsMatchRecordedDeliveries(t *testing.T) {
	cases := []struct {
		name      string
		agent     Agent
		subdir    string
		envVar    string
		qualified bool
		delivery  string
	}{
		{"claude-acp", NewClaudeACP(), "claude", "CLAUDE_CONFIG_DIR", true, StateDeliveryLLMProxy},
		{"codex-app-server", NewCodexAppServer(true), "codex", "CODEX_HOME", false, StateDeliveryAPIKey},
		{"copilot-acp", NewCopilotACP(), "copilot", "COPILOT_HOME", false, StateDeliveryAPIKey},
		{"cursor-acp", NewCursorACP(), "cursor", "CURSOR_CONFIG_DIR", false, StateDeliveryAPIKey},
		{"omp-acp", NewOmpACP(), "omp", "PI_CODING_AGENT_DIR", false, StateDeliveryLLMProxy},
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
		if tc.qualified {
			if !spec.DurableSafe(tc.delivery) {
				t.Fatalf("%s delivery %q is not durable-safe", tc.name, tc.delivery)
			}
			if spec.DurableSafe(StateDeliveryAPIKey) {
				t.Fatalf("%s unexpectedly qualifies direct API-key delivery", tc.name)
			}
		}
		if spec.DurableSafe(StateDeliveryGateway) {
			t.Fatalf("%s unexpectedly qualifies gateway delivery", tc.name)
		}
	}
}

func TestOpenCodeStateSpecQualifiesBothFamiliesIndependently(t *testing.T) {
	spec := StateSpecFor(NewOpenCodeACP())
	if spec == nil {
		t.Fatal("opencode-acp has no state spec")
	}
	if !spec.Qualified || spec.StateSubdir != "xdg-data" || spec.StateEnvVar != "XDG_DATA_HOME" {
		t.Fatalf("opencode state spec = %#v", spec)
	}
	if !spec.DurableSafe(StateDeliveryLLMProxy) || spec.DurableSafe(StateDeliveryAPIKey) {
		t.Fatalf("opencode deliveries = %v", spec.DurableSafeDeliveries)
	}
	v1, ok := spec.RuntimeVariantFor("v1")
	if !ok || !v1.Qualified || v1.RuntimePackage != "opencode-ai" || v1.MinRuntimeVersion != "1.19.6" {
		t.Fatalf("opencode v1 variant = %#v, %v", v1, ok)
	}
	v2, ok := spec.RuntimeVariantFor("v2")
	if !ok || !v2.Qualified || v2.RuntimePackage != "@opencode/cli" || v2.MinRuntimeVersion != "2.4.2" {
		t.Fatalf("opencode v2 variant = %#v, %v", v2, ok)
	}
	if _, ok := spec.RuntimeVariantFor("v3"); ok {
		t.Fatal("unknown OpenCode family qualified")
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
	for _, delivery := range []string{StateDeliveryAPIKey, StateDeliveryGateway, StateDeliveryLLMProxy} {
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
	policy, _ := values["shell_environment_policy"].(map[string]interface{})
	excludes, _ := policy["exclude"].([]interface{})
	if len(excludes) == 0 {
		t.Fatalf("shell environment excludes = %#v", policy)
	}
	foundHeader := false
	for _, item := range excludes {
		if item == "CODEX_ACP_PROVIDER_HEADER_1" {
			foundHeader = true
		}
	}
	if !foundHeader {
		t.Fatalf("gateway header was not excluded from shell snapshots: %#v", excludes)
	}
	first := append([]interface{}(nil), excludes...)
	mergedAgain, err := spec.EphemeralStoreConfig(merged)
	if err != nil {
		t.Fatal(err)
	}
	var again map[string]interface{}
	if err := toml.Unmarshal(mergedAgain, &again); err != nil {
		t.Fatal(err)
	}
	againPolicy, _ := again["shell_environment_policy"].(map[string]interface{})
	againExcludes, _ := againPolicy["exclude"].([]interface{})
	if len(againExcludes) != len(first) {
		t.Fatalf("exclude list grew on merge: %d -> %d", len(first), len(againExcludes))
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
