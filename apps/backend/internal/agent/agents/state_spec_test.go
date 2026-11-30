package agents

import (
	"testing"

	toml "github.com/pelletier/go-toml/v2"
)

func TestOnlyQualifiedAgentsDeclareDurableState(t *testing.T) {
	if StateSpecFor(NewCodexACP()) == nil {
		t.Fatal("codex-acp must declare an AgentStateSpec")
	}
	if spec := StateSpecFor(NewClaudeACP()); spec != nil {
		t.Fatalf("claude-acp unexpectedly declares durable state: %#v", spec)
	}
	if spec := StateSpecFor(NewDynamicAgent()); spec != nil {
		t.Fatalf("dynamic unexpectedly declares durable state: %#v", spec)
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
	if spec.RuntimePackage != "@agentclientprotocol/codex-acp" ||
		spec.QualifiedRuntimeVersion != "2.12.1" ||
		spec.BinaryOverrideEnvVar != "CODEX_PATH" {
		t.Fatalf("codex runtime qualification = %#v", spec)
	}
	if defaultVersion := NewCodexACP().ManagedNPMRuntime().DefaultVersionOrPinned(); defaultVersion != spec.QualifiedRuntimeVersion {
		t.Fatalf("managed default %q no longer matches the qualified bridge %q; re-run qualification and update the pin",
			defaultVersion, spec.QualifiedRuntimeVersion)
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
