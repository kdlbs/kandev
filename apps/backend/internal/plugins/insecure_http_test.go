package plugins

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/plugins/store"
	"github.com/kdlbs/kandev/pluginsdk"
)

func httpRepositoryDescriptor() []byte {
	return []byte(`{"repository":{"provider_id":"forgejo","provider_host":"http://forge.internal:3000","provider_scope":"",` +
		`"provider_repository_id":"repo-1","owner_or_project":"team","name":"widgets",` +
		`"clone_url":"http://forge.internal:3000/team/widgets.git","default_branch":"main"}}`)
}

func TestSetPluginAllowInsecureHTTPPersistsAndCaches(t *testing.T) {
	svc, fsStore, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")

	rec, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true)
	if err != nil {
		t.Fatalf("SetPluginAllowInsecureHTTP(true): %v", err)
	}
	if !rec.AllowInsecureHTTP {
		t.Fatal("returned record AllowInsecureHTTP = false, want true")
	}
	if !svc.AllowsInsecureHTTPForProvider("forgejo") || !svc.AllowsInsecureHTTPForPlugin("kandev-plugin-forgejo") {
		t.Fatal("live policy did not observe the persisted opt-in")
	}
	onDisk, err := fsStore.Get("kandev-plugin-forgejo")
	if err != nil {
		t.Fatalf("store.Get(): %v", err)
	}
	if !onDisk.AllowInsecureHTTP {
		t.Fatal("persisted AllowInsecureHTTP = false, want true")
	}

	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", false); err != nil {
		t.Fatalf("SetPluginAllowInsecureHTTP(false): %v", err)
	}
	if svc.AllowsInsecureHTTPForProvider("forgejo") {
		t.Fatal("live policy still allows HTTP after disabling")
	}
}

func TestSetPluginAllowInsecureHTTPRejectsNonProviderAndUnknown(t *testing.T) {
	svc, _, _ := newTestService(t)
	installTestPlugin(t, svc, "kandev-plugin-slack")
	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-slack", true); !errors.Is(err, ErrPluginNotRepositoryProvider) {
		t.Fatalf("non-provider error = %v, want ErrPluginNotRepositoryProvider", err)
	}
	if _, err := svc.SetPluginAllowInsecureHTTP("missing", true); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("unknown plugin error = %v, want store.ErrNotFound", err)
	}
}

func TestDisablingInsecureHTTPRevokesOnlyHTTPLeases(t *testing.T) {
	svc, _, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")
	var revoked []string
	svc.SetGitCredentialLeaseSchemeRevoker(func(provider, scheme string) {
		revoked = append(revoked, fmt.Sprintf("%s:%s", provider, scheme))
	})

	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if len(revoked) != 0 {
		t.Fatalf("enabling revoked leases: %v", revoked)
	}
	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if len(revoked) != 1 || revoked[0] != "forgejo:http" {
		t.Fatalf("revocations = %v, want [forgejo:http]", revoked)
	}
}

func TestAllowInsecureHTTPRequiresActivePlugin(t *testing.T) {
	svc, _, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")
	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if err := svc.Disable("kandev-plugin-forgejo"); err != nil {
		t.Fatalf("Disable(): %v", err)
	}
	if svc.AllowsInsecureHTTPForProvider("forgejo") || svc.AllowsInsecureHTTPForPlugin("kandev-plugin-forgejo") {
		t.Fatal("inactive plugin must not allow insecure HTTP")
	}
}

func TestInspectRepositoryProviderRejectsHTTPUntilOptedIn(t *testing.T) {
	svc, _, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")
	invoke := func(context.Context, string, pluginDispatchGeneration, *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
		return &pluginsdk.PluginActionResponse{Body: httpRepositoryDescriptor()}, nil
	}
	request := RepositoryProviderInspectionRequest{
		Provider: "forgejo", URL: "http://forge.internal:3000/team/widgets",
	}

	_, err := svc.inspectRepositoryProvider(context.Background(), "workspace-1", request, invoke)
	var providerErr *RepositoryProviderError
	if !errors.As(err, &providerErr) || providerErr.Code != RepositoryProviderErrorInsecureHTTP {
		t.Fatalf("inspection error = %v, want RepositoryProviderErrorInsecureHTTP", err)
	}

	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	inspection, err := svc.inspectRepositoryProvider(context.Background(), "workspace-1", request, invoke)
	if err != nil {
		t.Fatalf("opted-in inspection: %v", err)
	}
	if inspection.ProviderHost != "http://forge.internal:3000" ||
		inspection.CloneURL != "http://forge.internal:3000/team/widgets.git" {
		t.Fatalf("inspection = %+v, want the exact HTTP origin and clone URL", inspection)
	}
}

// TestAllowInsecureHTTPSurvivesUpgradeAndResetsWithoutProviders pins that the
// admin policy follows an in-place upgrade only while the capability remains.
func TestAllowInsecureHTTPSurvivesUpgradeAndResetsWithoutProviders(t *testing.T) {
	svc, _, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")
	if _, err := svc.SetPluginAllowInsecureHTTP("kandev-plugin-forgejo", true); err != nil {
		t.Fatalf("enable: %v", err)
	}

	upgraded, err := svc.Install(t.Context(), repositoryProviderInspectPackageVersion(t, "kandev-plugin-forgejo", "forgejo", "1.1.0"))
	if err != nil {
		t.Fatalf("provider-preserving upgrade: %v", err)
	}
	if !upgraded.AllowInsecureHTTP {
		t.Fatal("provider-preserving upgrade reset AllowInsecureHTTP")
	}

	reset, err := svc.Install(t.Context(), testPackage(t, "kandev-plugin-forgejo", "2.0.0", false))
	if err != nil {
		t.Fatalf("capability-dropping upgrade: %v", err)
	}
	if reset.AllowInsecureHTTP {
		t.Fatal("upgrade that dropped repository_providers preserved AllowInsecureHTTP")
	}
}

func TestInspectRepositoryProviderHTTPMismatchStaysGenericInvalid(t *testing.T) {
	svc, _, _ := newTestService(t)
	installRepositoryProviderPlugin(t, svc, "kandev-plugin-forgejo", "forgejo")
	invoke := func(context.Context, string, pluginDispatchGeneration, *pluginsdk.PluginActionRequest) (*pluginsdk.PluginActionResponse, error) {
		return &pluginsdk.PluginActionResponse{Body: []byte(`{"repository":{"provider_id":"forgejo","provider_host":"http://forge.internal:3000","provider_scope":"",` +
			`"provider_repository_id":"repo-1","owner_or_project":"team","name":"widgets",` +
			`"clone_url":"https://forge.internal:3000/team/widgets.git","default_branch":"main"}}`)}, nil
	}
	_, err := svc.inspectRepositoryProvider(context.Background(), "workspace-1", RepositoryProviderInspectionRequest{
		Provider: "forgejo", URL: "http://forge.internal:3000/team/widgets",
	}, invoke)
	var providerErr *RepositoryProviderError
	if !errors.As(err, &providerErr) || providerErr.Code != RepositoryProviderErrorInvalid {
		t.Fatalf("inspection error = %v, want RepositoryProviderErrorInvalid", err)
	}
}
