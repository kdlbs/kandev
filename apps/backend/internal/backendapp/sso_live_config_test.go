package backendapp

import (
	"context"
	"errors"
	"testing"

	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/secrets"
)

func TestSSOManagedSlot06(t *testing.T) {
	leaves := []string{
		"matching-slot", "single", "bulk", "members", "descendant",
		"missing-ref", "missing-value", "wrong-existing-slot", "prefixed-ref", "revision-error",
		"rotation", "manual-preserved", "reapproval-only", "fresh-sign-in", "slot-revision-only",
		"guarded-reader", "bounded-reads", "inactive", "legacy",
	}
	for _, engine := range []string{"sqlite", "postgres"} {
		engine := engine
		t.Run(engine, func(t *testing.T) {
			for _, leaf := range leaves {
				leaf := leaf
				t.Run(leaf, func(t *testing.T) { runSSOManagedSlot06Case(t, engine, leaf) })
			}
		})
	}
}

type fakeSSOLivePlugins struct {
	digest              string
	packageDigest       string
	configuredSecretRef string
	digestErr           error
	packageErr          error
	configuredSecretErr error
}

func (f fakeSSOLivePlugins) SSOConfigDigest(string) (string, error) {
	return f.digest, f.digestErr
}

func (f fakeSSOLivePlugins) SSOV2PackageDigest(string) (string, error) {
	return f.packageDigest, f.packageErr
}

func (f fakeSSOLivePlugins) SSOConfigSecretRef(string, string) (string, error) {
	return f.configuredSecretRef, f.configuredSecretErr
}

type fakeSSOSecretRevisions struct {
	values map[string]string
	err    error
}

func (f fakeSSOSecretRevisions) ValueRevisions(context.Context, []string) (map[string]string, error) {
	return f.values, f.err
}

func TestBuildSSOBindingLiveConfigRequiresRealSlotRevisionMetadata(t *testing.T) {
	plugins := fakeSSOLivePlugins{
		digest: "config-digest", packageDigest: "package-digest", configuredSecretRef: "secret-ref",
	}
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

	binding.ClientSecretRef = "unrelated-slot"
	if _, _, _, err := build(fakeSSOSecretRevisions{values: map[string]string{"unrelated-slot": "revision-1"}}); err == nil {
		t.Fatal("binding to a different populated slot was accepted")
	}
	binding.ClientSecretRef = ""
	if _, _, _, err := build(nil); err == nil {
		t.Fatal("binding without a client secret reference was accepted")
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
