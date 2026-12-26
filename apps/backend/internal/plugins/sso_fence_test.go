package plugins

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/plugins/manifest"
)

type orderingVault struct {
	*fakeSecretRevealer
	events  *[]string
	failSet bool
}

func (v *orderingVault) Set(ctx context.Context, id, name, value string) error {
	if v.failSet {
		return errors.New("injected vault write failure")
	}
	*v.events = append(*v.events, "vault-set:"+id)
	return v.fakeSecretRevealer.Set(ctx, id, name, value)
}

func (v *orderingVault) Delete(ctx context.Context, id string) error {
	*v.events = append(*v.events, "vault-delete:"+id)
	return v.fakeSecretRevealer.Delete(ctx, id)
}

func (v *orderingVault) Reveal(ctx context.Context, id string) (string, error) {
	return v.fakeSecretRevealer.Reveal(ctx, id)
}

func (v *orderingVault) ListIDs(ctx context.Context) ([]string, error) {
	return v.fakeSecretRevealer.ListIDs(ctx)
}

func TestSSOBindingWriteFenceCoversConfigAndVaultWriters(t *testing.T) {
	svc, fsStore, _ := newTestService(t)
	events := []string{}
	vault := &orderingVault{fakeSecretRevealer: newFakeSecretRevealer(), events: &events}
	svc.SetSecrets(vault)
	rec := installConfigPlugin(t, svc, "kandev-plugin-github")
	fences := []auth.SSOBindingWriteFence{}
	svc.SetSSOBindingWriteFence(
		func(_ context.Context, pluginID, writeID string) ([]auth.SSOBindingWriteFence, error) {
			events = append(events, "suspend:"+pluginID)
			fence := auth.SSOBindingWriteFence{BindingID: "binding-1", Revision: 2, WriteID: writeID}
			fences = append(fences, fence)
			return []auth.SSOBindingWriteFence{fence}, nil
		},
		func(_ context.Context, completed []auth.SSOBindingWriteFence) error {
			if len(completed) != 1 || completed[0] != fences[len(fences)-1] {
				t.Errorf("completed fences = %+v, want matching revision/write id", completed)
			}
			events = append(events, "complete")
			return nil
		},
	)
	svc.SetSSOBindingSecretWriteFence(func(_ context.Context, pluginID, vaultID, writeID string) ([]auth.SSOBindingWriteFence, error) {
		events = append(events, "secret-suspend:"+pluginID+":"+vaultID)
		fence := auth.SSOBindingWriteFence{BindingID: "binding-1", Revision: 3, WriteID: writeID}
		fences = append(fences, fence)
		return []auth.SSOBindingWriteFence{fence}, nil
	})

	events = events[:0]
	if err := svc.UpdateConfig(context.Background(), rec.ID, map[string]any{"github_token": "ghp_value"}); err != nil {
		t.Fatalf("UpdateConfig with fence: %v", err)
	}
	if got := strings.Join(events, ","); !strings.HasPrefix(got, "suspend:kandev-plugin-github,vault-set:") ||
		!strings.HasSuffix(got, ",complete") {
		t.Fatalf("UpdateConfig fence order = %v, want suspension before vault write and completion after", events)
	}

	// A failed config commit leaves suspension in force (no completion).
	events = events[:0]
	svc.store = &failingStore{Store: fsStore, setConfigErr: errors.New("disk full")}
	if err := svc.UpdateConfig(context.Background(), rec.ID, map[string]any{"github_token": "ghp_new"}); err == nil {
		t.Fatal("UpdateConfig with failing store succeeded")
	}
	for _, event := range events {
		if event == "complete" {
			t.Fatalf("failed config write completed suspension: %v", events)
		}
	}
	if len(events) == 0 || events[0] != "suspend:kandev-plugin-github" {
		t.Fatalf("failed config write did not suspend first: %v", events)
	}

	// pluginHost secret writes use the exact-slot fence before vault effects.
	svc.store = fsStore
	host := &pluginHost{
		service: svc, pluginID: rec.ID, secrets: vault,
		capabilities: manifest.Capabilities{Secrets: true},
	}
	events = events[:0]
	if err := host.SetSecret(context.Background(), "token", "new-value"); err != nil {
		t.Fatalf("host.SetSecret: %v", err)
	}
	vaultID := pluginSecretID(rec.ID, "token")
	if got := strings.Join(events, ","); got != "secret-suspend:"+rec.ID+":"+vaultID+",vault-set:"+vaultID+",complete" {
		t.Fatalf("host.SetSecret fence order = %v", events)
	}
	events = events[:0]
	if err := host.DeleteSecret(context.Background(), "token"); err != nil {
		t.Fatalf("host.DeleteSecret: %v", err)
	}
	if got := strings.Join(events, ","); got != "secret-suspend:"+rec.ID+":"+vaultID+",vault-delete:"+vaultID+",complete" {
		t.Fatalf("host.DeleteSecret fence order = %v", events)
	}

	// A vault failure after suspension never completes the write.
	events = events[:0]
	vault.failSet = true
	if err := host.SetSecret(context.Background(), "token", "failed"); err == nil {
		t.Fatal("host.SetSecret with failing vault succeeded")
	}
	vault.failSet = false
	for _, event := range events {
		if event == "complete" {
			t.Fatalf("failed vault write completed suspension: %v", events)
		}
	}

	// Uninstall prefix purge is fenced before deleting plugin vault entries.
	configVaultID := pluginConfigSecretID(rec.ID, "github_token")
	events = events[:0]
	if err := svc.Uninstall(context.Background(), rec.ID); err != nil {
		t.Fatalf("Uninstall with fence: %v", err)
	}
	joined := strings.Join(events, ",")
	if !strings.HasPrefix(joined, "suspend:"+rec.ID+",vault-delete:") || !strings.HasSuffix(joined, ",complete") {
		t.Fatalf("Uninstall fence order = %v", events)
	}
	if _, ok := vault.get(configVaultID); ok {
		t.Fatal("uninstall left config vault entry")
	}
}

func TestSSOBindingWriteFenceCoversInstallReplacementAndRejectsInvalidAutomationIDs(t *testing.T) {
	svc, _, _ := newTestService(t)
	events := []string{}
	svc.SetSecrets(&orderingVault{fakeSecretRevealer: newFakeSecretRevealer(), events: &events})
	first := installTestPlugin(t, svc, "kandev-plugin-replace")
	svc.SetSSOBindingWriteFence(
		func(_ context.Context, pluginID, _ string) ([]auth.SSOBindingWriteFence, error) {
			events = append(events, "suspend:"+pluginID)
			return []auth.SSOBindingWriteFence{{BindingID: "b", Revision: 2, WriteID: "w"}}, nil
		},
		func(context.Context, []auth.SSOBindingWriteFence) error {
			events = append(events, "complete")
			return nil
		},
	)
	events = events[:0]
	replaced, err := svc.Install(context.Background(), testPackage(t, first.ID, "2.0.0", false))
	if err != nil {
		t.Fatalf("replace install: %v", err)
	}
	if replaced.Version != "2.0.0" {
		t.Fatalf("replaced version = %q", replaced.Version)
	}
	if got := strings.Join(events, ","); got != "suspend:"+first.ID+",complete" {
		t.Fatalf("install replacement fence order = %v", events)
	}

	// Automation secrets are restricted to their own namespace and cannot
	// address a bound plugin slot.
	if err := svc.SetAutomationSecret(context.Background(), "plugin:kandev-plugin-replace:config:secret", "x"); err == nil {
		t.Fatal("automation secret accepted plugin vault namespace")
	}
	if err := svc.DeleteAutomationSecret(context.Background(), "plugin:kandev-plugin-replace:config:secret"); err == nil {
		t.Fatal("automation secret delete accepted plugin vault namespace")
	}
	if err := svc.SetAutomationSecret(context.Background(), "automation-webhook:test-id", "secret"); err != nil {
		t.Fatalf("valid automation secret rejected: %v", err)
	}
	if err := svc.DeleteAutomationSecret(context.Background(), "automation-webhook:test-id"); err != nil {
		t.Fatalf("valid automation secret delete rejected: %v", err)
	}
}

func TestSSOConfigDigestTracksLiveIdentityWithoutSecretValues(t *testing.T) {
	svc, _, _ := newTestServiceWithVault(t)
	rec := installConfigPlugin(t, svc, "kandev-plugin-github")
	digest, err := svc.SSOConfigDigest(rec.ID)
	if err != nil || digest == "" {
		t.Fatalf("initial digest = %q err=%v", digest, err)
	}
	if err := svc.UpdateConfig(context.Background(), rec.ID, map[string]any{"github_token": "ghp_secret_plaintext"}); err != nil {
		t.Fatalf("UpdateConfig: %v", err)
	}
	updated, err := svc.SSOConfigDigest(rec.ID)
	if err != nil || updated == "" || updated == digest {
		t.Fatalf("updated digest = %q (initial %q) err=%v", updated, digest, err)
	}
	if strings.Contains(updated, "ghp_secret_plaintext") {
		t.Fatal("config digest exposed secret plaintext")
	}
	// A same-config save rotates the host policy revision and digest.
	if err := svc.UpdateConfig(context.Background(), rec.ID, map[string]any{"github_token": configSecretMask}); err != nil {
		t.Fatalf("same-config UpdateConfig: %v", err)
	}
	rotated, err := svc.SSOConfigDigest(rec.ID)
	if err != nil || rotated == updated {
		t.Fatalf("same-config digest = %q (previous %q) err=%v", rotated, updated, err)
	}
	err = svc.WithSSOBindingConfigFence(context.Background(), rec.ID, func() error {
		return errors.New("fenced failure")
	})
	if err == nil || !strings.Contains(err.Error(), "fenced failure") {
		t.Fatalf("config fence error = %v", err)
	}
}

func TestSSOConfigSecretRefRequiresTheDeclaredPersistedSlot(t *testing.T) {
	svc, fsStore, _ := newTestServiceWithVault(t)
	rec := installConfigPlugin(t, svc, "kandev-plugin-github")
	if err := svc.UpdateConfig(context.Background(), rec.ID, map[string]any{
		"github_token": "synthetic-client-secret", "org": "kdlbs",
	}); err != nil {
		t.Fatalf("persist secret config: %v", err)
	}

	ref, err := svc.SSOConfigSecretRef(rec.ID, "github_token")
	if err != nil || ref != pluginConfigSecretID(rec.ID, "github_token") {
		t.Fatalf("declared secret ref = %q err=%v", ref, err)
	}
	if _, err := svc.SSOConfigSecretRef(rec.ID, "org"); !errors.Is(err, ErrSSOV2Unavailable) {
		t.Fatalf("nonsecret config field lookup = %v, want refusal", err)
	}
	if _, err := svc.SSOConfigSecretRef("kandev-plugin-missing", "github_token"); err == nil {
		t.Fatal("missing plugin secret reference accepted")
	}

	for _, value := range []any{
		"synthetic-client-secret",
		"vault:plugin:kandev-plugin-other:config:github_token",
		42,
	} {
		if err := fsStore.SetConfig(rec.ID, map[string]any{"github_token": value, "org": "kdlbs"}); err != nil {
			t.Fatalf("seed malformed persisted secret ref %v: %v", value, err)
		}
		if _, err := svc.SSOConfigSecretRef(rec.ID, "github_token"); !errors.Is(err, ErrSSOV2Unavailable) {
			t.Fatalf("malformed persisted secret ref %v accepted: %v", value, err)
		}
	}
}
