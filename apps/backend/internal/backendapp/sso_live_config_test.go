package backendapp

import (
	"context"
	"errors"
	"testing"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/secrets"
)

type fakeSSOLivePlugins struct {
	digest        string
	packageDigest string
	digestErr     error
	packageErr    error
}

func (f fakeSSOLivePlugins) SSOConfigDigest(string) (string, error) {
	return f.digest, f.digestErr
}

func (f fakeSSOLivePlugins) SSOV2PackageDigest(string) (string, error) {
	return f.packageDigest, f.packageErr
}

type fakeSSOSecretRevisions struct {
	values map[string]string
	err    error
}

func (f fakeSSOSecretRevisions) ValueRevisions(context.Context, []string) (map[string]string, error) {
	return f.values, f.err
}

func TestBuildSSOBindingLiveConfigRequiresRealSlotRevisionMetadata(t *testing.T) {
	plugins := fakeSSOLivePlugins{digest: "config-digest", packageDigest: "package-digest"}
	binding := authstore.SSOProviderBinding{PluginID: "plugin-1", ClientSecretRef: "secret-ref"}
	build := func(revisions secrets.ValueRevisionReader) (string, string, string, error) {
		return buildSSOBindingLiveConfig(plugins, revisions)(context.Background(), binding)
	}

	if _, _, _, err := build(nil); err == nil {
		t.Fatal("nonempty client secret reference accepted missing revision reader")
	}
	if _, _, _, err := build(fakeSSOSecretRevisions{err: errors.New("vault unavailable")}); err == nil {
		t.Fatal("revision reader failure was accepted")
	}
	for _, missing := range []string{"", secrets.MissingValueRevision} {
		if _, _, _, err := build(fakeSSOSecretRevisions{values: map[string]string{"secret-ref": missing}}); err == nil {
			t.Fatalf("slot revision %q was accepted", missing)
		}
	}
	digest, slot, packageDigest, err := build(fakeSSOSecretRevisions{values: map[string]string{"secret-ref": "revision-1"}})
	if err != nil || digest != "config-digest" || slot != "revision-1" || packageDigest != "package-digest" {
		t.Fatalf("live config = %q %q %q err=%v", digest, slot, packageDigest, err)
	}

	binding.ClientSecretRef = ""
	digest, slot, packageDigest, err = build(nil)
	if err != nil || digest != "config-digest" || slot != secrets.MissingValueRevision || packageDigest != "package-digest" {
		t.Fatalf("unreferenced live config = %q %q %q err=%v", digest, slot, packageDigest, err)
	}

	broken := fakeSSOLivePlugins{digestErr: errors.New("config unavailable")}
	if _, _, _, err := buildSSOBindingLiveConfig(broken, nil)(context.Background(), binding); err == nil {
		t.Fatal("config digest failure was accepted")
	}
	broken = fakeSSOLivePlugins{digest: "config-digest", packageErr: errors.New("package unavailable")}
	if _, _, _, err := buildSSOBindingLiveConfig(broken, nil)(context.Background(), binding); err == nil {
		t.Fatal("package digest failure was accepted")
	}
}
