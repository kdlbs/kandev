//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	sprites "github.com/superfly/sprites-go"
)

func requiredRemoteContinuityCleanupCommand(t *testing.T, cfg *remoteContinuityHarnessConfig) string {
	t.Helper()
	key := envKey(cfg.Spec, remoteContinuityCleanupSuffix)
	command, err := parseRemoteContinuityCleanupCommand(key, os.Getenv(key), cfg.Prefix)
	if err != nil {
		t.Fatalf("%v", err)
	}
	return command
}

func parseRemoteContinuityCleanupCommand(key, raw, prefix string) (string, error) {
	command := strings.TrimSpace(raw)
	if command == "" {
		return "", fmt.Errorf("prerequisite missing for disposable continuity target: set %s to remove resources owned by %s", key, prefix)
	}
	if !strings.Contains(command, "{{prefix}}") {
		return "", fmt.Errorf("prerequisite invalid: %s must include {{prefix}} so cleanup stays scoped to the current fixture", key)
	}
	return strings.ReplaceAll(command, "{{prefix}}", prefix), nil
}

func registerRemoteContinuityCleanup(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	t.Cleanup(func() {
		if cfg.Spec.Sprites {
			cleanupOwnedRemoteContinuitySprites(t, cfg)
			return
		}
		(&remoteContinuityController{Harness: cfg}).runShellCommand(t, "cleanup", cfg.CleanupCommand)
	})
}

func cleanupOwnedRemoteContinuitySprites(t *testing.T, cfg *remoteContinuityHarnessConfig) {
	t.Helper()
	if len(cfg.SpritesToCleanup) == 0 {
		return
	}
	if cfg.SpritesToken == "" {
		t.Errorf("cannot clean up continuity Sprites without the configured test token")
		return
	}

	names := append([]string(nil), cfg.SpritesToCleanup...)
	sort.Strings(names)
	client := sprites.New(cfg.SpritesToken)
	for _, name := range names {
		if !strings.HasPrefix(name, spritesNamePrefix) {
			t.Errorf("refusing to clean up Sprite without the expected Kandev name prefix: %q", name)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		exists, err := remoteContinuitySpriteExists(ctx, client, name)
		if err != nil {
			cancel()
			t.Errorf("check continuity Sprite %q before cleanup: %v", name, err)
			continue
		}
		if !exists {
			cancel()
			t.Logf("continuity Sprite already absent after fixture run: %s", name)
			continue
		}
		if err := client.DeleteSprite(ctx, name); err != nil {
			cancel()
			t.Errorf("delete fixture-owned continuity Sprite %q: %v", name, err)
			continue
		}
		stillExists, err := remoteContinuitySpriteExists(ctx, client, name)
		cancel()
		if err != nil {
			t.Errorf("verify continuity Sprite %q cleanup: %v", name, err)
			continue
		}
		if stillExists {
			t.Errorf("fixture-owned continuity Sprite %q remained after cleanup", name)
			continue
		}
		t.Logf("continuity fixture-owned Sprite removed and verified absent: %s", name)
	}
}

func remoteContinuitySpriteExists(ctx context.Context, client *sprites.Client, name string) (bool, error) {
	list, err := client.ListSprites(ctx, &sprites.ListOptions{Prefix: name, MaxResults: 100})
	if err != nil {
		return false, err
	}
	for _, candidate := range list.Sprites {
		if candidate.Name == name {
			return true, nil
		}
	}
	return false, nil
}

func TestRemoteContinuityBuildEnvironmentScopesSpritesToken(t *testing.T) {
	t.Setenv("SPRITES_API_TOKEN", "test-only-inherited-sprites-token")
	controller := &remoteContinuityController{Harness: &remoteContinuityHarnessConfig{
		Spec:          remoteContinuityProviderSpec{Name: "SSH", EnvKey: "SSH"},
		BackendBinary: "/bin/true", MockAgentBinary: "/bin/true", AgentctlLinuxBinary: "/bin/true",
	}}
	for _, entry := range controller.buildEnvironment() {
		if strings.HasPrefix(entry, "SPRITES_API_TOKEN=") {
			t.Fatal("non-Sprites continuity child inherited SPRITES_API_TOKEN")
		}
	}

	controller.Harness.Spec.Sprites = true
	controller.Harness.SpritesToken = "test-only-owned-sprites-token"
	for _, entry := range controller.buildEnvironment() {
		if strings.HasPrefix(entry, "SPRITES_API_TOKEN=") {
			if entry != "SPRITES_API_TOKEN=test-only-owned-sprites-token" {
				t.Fatal("Sprites child did not receive only its explicitly configured test token")
			}
			return
		}
	}
	t.Fatal("Sprites continuity child did not receive its configured test token")
}

func TestRemoteContinuityCleanupCommandIsRequiredAndPrefixScoped(t *testing.T) {
	if _, err := parseRemoteContinuityCleanupCommand("CLEANUP_COMMAND", "  ", "fixture-prefix"); err == nil {
		t.Fatal("missing cleanup command must fail before a provider fixture starts")
	}
	if _, err := parseRemoteContinuityCleanupCommand("CLEANUP_COMMAND", "remove-all-resources", "fixture-prefix"); err == nil {
		t.Fatal("cleanup command without a fixture prefix must be rejected")
	}
	command, err := parseRemoteContinuityCleanupCommand(
		"CLEANUP_COMMAND", "remove-fixture --name {{prefix}}", "fixture-prefix",
	)
	if err != nil {
		t.Fatalf("parse cleanup command: %v", err)
	}
	if command != "remove-fixture --name fixture-prefix" {
		t.Fatalf("cleanup command = %q, want prefix-scoped command", command)
	}
}
