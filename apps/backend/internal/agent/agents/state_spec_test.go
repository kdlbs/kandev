package agents

import (
	"testing"

	"github.com/Masterminds/semver/v3"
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
