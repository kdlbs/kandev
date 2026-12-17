package manifest

import (
	"strings"
	"testing"
)

func authContractManifest(contract string, auth bool, runtimeType string) []byte {
	authCapability := ""
	if auth {
		authCapability = "capabilities: {auth: true}\n"
	}
	runtimeBlock := "runtime: {type: binary, executables: {linux-amd64: server/plugin}}\n"
	if runtimeType == "remote" {
		runtimeBlock = "endpoints: {health: /health, events: /events, webhooks: /webhooks}\n"
	}
	contractLine := ""
	if contract != "" {
		contractLine = "auth_contract: " + contract + "\n"
	}
	return []byte("id: auth-contract-fixture\napi_version: 2\nversion: 1.0.0\ndisplay_name: Auth contract fixture\n" +
		runtimeBlock + authCapability + contractLine)
}

func TestManifestAuthContractDefaultsToLegacy(t *testing.T) {
	m, err := Parse(authContractManifest("", true, "binary"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	if m.AuthContract != 0 {
		t.Fatalf("AuthContract = %d, want 0 when omitted", m.AuthContract)
	}
}

func TestManifestAuthContractV2RequiresAuthNativeRuntime(t *testing.T) {
	m, err := Parse(authContractManifest("2", true, "binary"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	if m.AuthContract != AuthContractV2 {
		t.Fatalf("AuthContract = %d, want %d", m.AuthContract, AuthContractV2)
	}
	if got := m.Clone().AuthContract; got != AuthContractV2 {
		t.Fatalf("Clone().AuthContract = %d, want %d", got, AuthContractV2)
	}
}

func TestManifestAuthContractRejectsUnsupportedDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name     string
		contract string
		auth     bool
		runtime  string
		want     string
	}{
		{name: "version one", contract: "1", auth: true, runtime: "binary", want: "auth_contract"},
		{name: "unknown version", contract: "3", auth: true, runtime: "binary", want: "auth_contract"},
		{name: "negative", contract: "-1", auth: true, runtime: "binary", want: "auth_contract"},
		{name: "missing auth capability", contract: "2", auth: false, runtime: "binary", want: "capabilities.auth"},
		{name: "remote runtime", contract: "2", auth: true, runtime: "remote", want: "runtime.type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := Parse(authContractManifest(tc.contract, tc.auth, tc.runtime))
			if err != nil {
				t.Fatal(err)
			}
			err = m.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want error containing %q", err, tc.want)
			}
		})
	}
}
