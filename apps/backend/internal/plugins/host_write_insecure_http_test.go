package plugins

import (
	"strings"
	"testing"

	"github.com/kdlbs/kandev/pluginsdk"
)

func pluginRemoteDescriptor(cloneURL, providerHost string) *pluginsdk.RemoteRepositoryDescriptor {
	return &pluginsdk.RemoteRepositoryDescriptor{
		ProviderID: "forgejo", ProviderHost: providerHost, OwnerOrProject: "team",
		ProviderRepositoryID: "repo-1", Name: "widgets", CloneURL: cloneURL,
	}
}

func TestValidateRemoteRepositoryDescriptorHTTPSDefault(t *testing.T) {
	if err := validateRemoteRepositoryDescriptor(
		pluginRemoteDescriptor("https://forge.internal:3000/team/widgets.git", "https://forge.internal:3000"), false,
	); err != nil {
		t.Fatalf("HTTPS descriptor error = %v", err)
	}
	err := validateRemoteRepositoryDescriptor(
		pluginRemoteDescriptor("http://forge.internal:3000/team/widgets.git", "http://forge.internal:3000"), false,
	)
	if err == nil || !strings.Contains(err.Error(), "requires HTTPS") {
		t.Fatalf("HTTP descriptor without opt-in error = %v, want actionable rejection", err)
	}
	if err := validateRemoteRepositoryDescriptor(
		pluginRemoteDescriptor("http://forge.internal:3000/team/widgets.git", "http://forge.internal:3000"), true,
	); err != nil {
		t.Fatalf("opted-in HTTP descriptor error = %v", err)
	}
}

func TestValidateRemoteRepositoryDescriptorHTTPMismatchAndCredentials(t *testing.T) {
	for name, testCase := range map[string]struct {
		cloneURL     string
		providerHost string
	}{
		"host mismatch": {cloneURL: "http://evil.example/team/widgets.git", providerHost: "http://forge.internal:3000"},
		"port mismatch": {cloneURL: "http://forge.internal:3001/team/widgets.git", providerHost: "http://forge.internal:3000"},
		"credentials":   {cloneURL: "http://token@forge.internal:3000/team/widgets.git", providerHost: "http://forge.internal:3000"},
		"query":         {cloneURL: "http://forge.internal:3000/team/widgets.git?token=1", providerHost: "http://forge.internal:3000"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateRemoteRepositoryDescriptor(
				pluginRemoteDescriptor(testCase.cloneURL, testCase.providerHost), true,
			); err == nil {
				t.Fatal("validateRemoteRepositoryDescriptor() error = nil, want rejection")
			}
		})
	}
}
