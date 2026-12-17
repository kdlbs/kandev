//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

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
		defer http.DefaultClient.CloseIdleConnections()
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
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	for _, name := range names {
		if !strings.HasPrefix(name, spritesNamePrefix) {
			t.Errorf("refusing to clean up Sprite without the expected Kandev name prefix: %q", name)
			continue
		}
		ownerMarker := cfg.SpritesOwnerMarkers[name]
		if ownerMarker == "" {
			t.Errorf("refusing to clean up Sprite %q without its fixture ownership marker", name)
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), remoteContinuitySpriteOwnerMarkerTimeout)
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
		if err := waitForRemoteContinuitySpritesOwnerMarker(ctx, client.Sprite(name), ownerMarker); err != nil {
			cancel()
			t.Errorf("refusing to clean up Sprite %q with an unverified ownership marker: %v", name, err)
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

func TestRemoteContinuityBuildEnvironmentIsolatesDatabase(t *testing.T) {
	t.Setenv("KANDEV_DATABASE_DRIVER", "postgres")
	t.Setenv("KANDEV_DATABASE_HOST", "outside-fixture")
	controller := &remoteContinuityController{DBPath: "/tmp/fixture.db", Harness: &remoteContinuityHarnessConfig{
		BackendBinary: "/bin/true", MockAgentBinary: "/bin/true", AgentctlLinuxBinary: "/bin/true",
	}}
	var database []string
	for _, entry := range controller.buildEnvironment() {
		if strings.HasPrefix(entry, "KANDEV_DATABASE_") {
			database = append(database, entry)
		}
	}
	sort.Strings(database)
	if strings.Join(database, " ") != "KANDEV_DATABASE_DRIVER=sqlite KANDEV_DATABASE_PATH=/tmp/fixture.db" {
		t.Fatalf("disposable controller inherited database configuration: %q", database)
	}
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

func TestRemoteContinuitySpritesProfileUsesGlobalSecretAndPreparedWorkspace(t *testing.T) {
	type capturedRequest struct {
		path string
		body map[string]any
	}
	var mu sync.Mutex
	var requests []capturedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read request body", http.StatusInternalServerError)
			return
		}
		var body map[string]any
		if err := json.Unmarshal(data, &body); err != nil {
			http.Error(w, "decode request body", http.StatusBadRequest)
			return
		}
		mu.Lock()
		requests = append(requests, capturedRequest{path: r.URL.Path, body: body})
		mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/secrets":
			_, _ = w.Write([]byte(`{"id":"fixture-global-secret"}`))
		case "/api/v1/executors/executor-1/profiles":
			_, _ = w.Write([]byte(`{"id":"fixture-profile"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	controller := &remoteContinuityController{
		BaseURL: server.URL,
		Harness: &remoteContinuityHarnessConfig{
			Spec:          remoteContinuityProviderSpec{Name: "Sprites", EnvKey: "SPRITES", Sprites: true},
			Prefix:        "kandev-continuity-test",
			ProfileConfig: map[string]string{},
			SpritesToken:  "synthetic-sprites-token",
		},
	}
	if got := createRemoteContinuityProfile(t, controller, "executor-1"); got != "fixture-profile" {
		t.Fatalf("profile ID = %q, want fixture-profile", got)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 2 || requests[0].path != "/api/v1/secrets" || requests[1].path != "/api/v1/executors/executor-1/profiles" {
		t.Fatalf("profile setup requests = %#v, want global secret followed by profile", requests)
	}
	if requests[0].body["scope"] != "global" || requests[0].body["value"] != "synthetic-sprites-token" {
		t.Fatalf("global secret request = %#v", requests[0].body)
	}
	profile := requests[1].body
	envVars, ok := profile["env_vars"].([]any)
	if !ok || len(envVars) != 1 {
		t.Fatalf("profile env_vars = %#v, want one global secret reference", profile["env_vars"])
	}
	envVar, ok := envVars[0].(map[string]any)
	if !ok || envVar["key"] != "SPRITES_API_TOKEN" || envVar["secret_id"] != "fixture-global-secret" {
		t.Fatalf("profile Sprite credential = %#v, want secret_id reference", envVars[0])
	}
	if _, hasRawValue := envVar["value"]; hasRawValue {
		t.Fatal("Sprite profile must persist a global secret reference, not a literal value")
	}
	if strings.Contains(fmt.Sprint(profile), "synthetic-sprites-token") {
		t.Fatal("Sprite token leaked into the executor profile request")
	}
	prepareScript, ok := profile["prepare_script"].(string)
	if !ok {
		t.Fatalf("profile prepare_script = %#v, want a prepared empty-workspace script", profile["prepare_script"])
	}
	for _, marker := range []string{
		"git init -q -b main", "git commit -q", remoteContinuityDirtyTrackedName,
		remoteContinuityDirtyUntrackedName, "{{kandev.agentctl.install}}", "{{kandev.agentctl.start}}",
	} {
		if !strings.Contains(prepareScript, marker) {
			t.Errorf("Sprites prepare script missing %q", marker)
		}
	}
}
