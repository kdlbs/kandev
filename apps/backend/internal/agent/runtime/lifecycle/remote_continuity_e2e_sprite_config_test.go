//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"strings"
	"testing"

	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	remoteContinuitySpritesListOnlyTokenEnv = "KANDEV_REMOTE_CONTINUITY_SPRITES_LIST_ONLY_TOKEN"
	remoteContinuitySpritesV1TokenEnv       = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_TOKEN"
	remoteContinuitySpritesV1FixtureNameEnv = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_FIXTURE_NAME"
	remoteContinuitySpritesV1MarkerEnv      = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_OWNER_MARKER"
	remoteContinuitySpritesV1ExecutionIDEnv = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_EXECUTION_ID"
	remoteContinuitySpritesV1TaskIDEnv      = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_TASK_ID"
	remoteContinuitySpritesV1SessionIDEnv   = "KANDEV_REMOTE_CONTINUITY_SPRITES_V1_SESSION_ID"
)

var remoteContinuitySpriteNamePattern = regexp.MustCompile(`^kandev-[a-zA-Z0-9][a-zA-Z0-9-]{0,62}$`)

type remoteContinuityRetainedSpriteFixture struct {
	Name        string
	OwnerMarker string
	ExecutionID string
	TaskID      string
	SessionID   string
}

type remoteContinuitySpritesLiveConfig struct {
	PrimaryToken  string
	ListOnlyToken string
	V1Fixture     remoteContinuityRetainedSpriteFixture
}

func parseRemoteContinuitySpritesLiveConfig(spec remoteContinuityProviderSpec, primaryToken, listOnlyToken, disposableOrg, v1Name, v1Marker, v1ExecutionID, v1TaskID, v1SessionID string) (remoteContinuitySpritesLiveConfig, error) {
	if err := validateRemoteContinuitySpritesCredential(primaryToken, disposableOrg); err != nil {
		return remoteContinuitySpritesLiveConfig{}, err
	}
	config := remoteContinuitySpritesLiveConfig{PrimaryToken: strings.TrimSpace(primaryToken)}
	if spec.RequireSpritesListOnlyToken {
		listOnlyToken = strings.TrimSpace(listOnlyToken)
		if listOnlyToken == "" {
			return remoteContinuitySpritesLiveConfig{}, fmt.Errorf("prerequisite missing: set %s to a separate scoped list-only fm2_ credential", remoteContinuitySpritesListOnlyTokenEnv)
		}
		if !strings.HasPrefix(listOnlyToken, "fm2_") || listOnlyToken == config.PrimaryToken {
			return remoteContinuitySpritesLiveConfig{}, fmt.Errorf("prerequisite invalid: Sprite list-only credential must be a separate scoped fm2_ credential")
		}
		config.ListOnlyToken = listOnlyToken
	}
	if spec.RequireSpritesV1Fixture {
		v1Name = strings.TrimSpace(v1Name)
		if !remoteContinuitySpriteNamePattern.MatchString(v1Name) {
			return remoteContinuitySpritesLiveConfig{}, fmt.Errorf("prerequisite invalid: %s fixture name must use the kandev- prefix", remoteContinuitySpritesV1FixtureNameEnv)
		}
		v1Marker = strings.TrimSpace(v1Marker)
		if v1Marker == "" || len(v1Marker) > 160 || strings.ContainsAny(v1Marker, "\x00\r\n") {
			return remoteContinuitySpritesLiveConfig{}, fmt.Errorf("prerequisite missing: %s must match the designated Sprite 1 owner marker", remoteContinuitySpritesV1MarkerEnv)
		}
		identities := []struct{ env, value string }{
			{remoteContinuitySpritesV1ExecutionIDEnv, v1ExecutionID},
			{remoteContinuitySpritesV1TaskIDEnv, v1TaskID},
			{remoteContinuitySpritesV1SessionIDEnv, v1SessionID},
		}
		for _, identity := range identities {
			value := strings.TrimSpace(identity.value)
			if value == "" || len(value) > 128 || strings.ContainsAny(value, "\x00\r\n \t") {
				return remoteContinuitySpritesLiveConfig{}, fmt.Errorf("prerequisite missing: %s must identify the retained Sprite 1 fixture session", identity.env)
			}
		}
		config.V1Fixture = remoteContinuityRetainedSpriteFixture{
			Name: v1Name, OwnerMarker: v1Marker,
			ExecutionID: strings.TrimSpace(v1ExecutionID), TaskID: strings.TrimSpace(v1TaskID), SessionID: strings.TrimSpace(v1SessionID),
		}
	}
	return config, nil
}

func runRemoteContinuityListOnlyProbe(
	ctx context.Context,
	token, resourceName string,
	list func(context.Context, string, string) error,
	exec func(context.Context, string, string) error,
) error {
	if ctx == nil || !strings.HasPrefix(strings.TrimSpace(token), "fm2_") || !remoteContinuitySpriteNamePattern.MatchString(resourceName) || list == nil || exec == nil {
		return fmt.Errorf("Sprite list-only access probe prerequisites are incomplete")
	}
	if err := list(ctx, token, resourceName); err != nil {
		return fmt.Errorf("Sprite list-only credential could not list its designated fixture")
	}
	if err := exec(ctx, token, resourceName); err == nil {
		return fmt.Errorf("Sprite list-only credential unexpectedly allowed private exec")
	} else if status := extractUploadHTTPStatus(err.Error()); status == 401 || status == 403 {
		return nil
	} else if status > 0 {
		return fmt.Errorf("Sprite list-only private exec failed with HTTP %d, not a permission denial", status)
	}
	return fmt.Errorf("Sprite list-only private exec failed without a verifiable permission denial")
}

func runRemoteContinuitySpritesListOnlyScenario(t *testing.T, cfg *remoteContinuityHarnessConfig, resources remoteContinuityFixtureResources) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	defer cancel()
	resourceName := resources.SpriteName
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, resourceName, defaultSpritesAPIBaseURL)
	if err != nil || backend != spriteBackendV2 {
		t.Fatalf("read list-only fixture backend: backend=%q err=%v", backend, err)
	}
	primaryClient := remoteContinuitySpriteClient(cfg.SpritesToken)
	sprite := primaryClient.Sprite(resourceName)
	if err := waitForRemoteContinuitySpritesOwnerMarker(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteOwnerMarker); err != nil {
		t.Fatalf("verify list-only fixture owner before denial check: %v", err)
	}
	client := remoteContinuitySpriteClient(cfg.SpritesListOnlyToken)
	executor := &SpritesExecutor{}
	err = runRemoteContinuityListOnlyProbe(ctx, cfg.SpritesListOnlyToken, resourceName,
		func(ctx context.Context, token, name string) error {
			result, err := remoteContinuitySpriteClient(token).ListSprites(ctx, &sprites.ListOptions{Prefix: name, MaxResults: 100})
			if err != nil {
				return err
			}
			for _, listed := range result.Sprites {
				if listed.Name == name {
					return nil
				}
			}
			return fmt.Errorf("designated Sprite is not in the list response")
		},
		func(ctx context.Context, token, name string) error {
			_, err := executor.runSpriteCommandOutput(ctx, token, client.Sprite(name), spriteBackendV2, "true")
			return err
		})
	if err != nil {
		t.Fatalf("Sprite list-only credential proof failed: %v", err)
	}
	if err := waitForRemoteContinuitySpritesOwnerMarker(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteOwnerMarker); err != nil {
		t.Fatalf("list-only denial changed or obscured the Sprite owner marker: %v", err)
	}
	exists, err := remoteContinuitySpriteExists(ctx, primaryClient, resourceName)
	if err != nil || !exists {
		t.Fatalf("list-only denial changed the fixture resource: exists=%t err=%v", exists, err)
	}
	t.Logf("continuity list-only access resource=%s list=allowed private_exec=denied fallback=false credential_value=redacted", resourceName)
}

func verifyRemoteContinuitySpritesV1Fixture(t *testing.T, cfg *remoteContinuityHarnessConfig) map[string]string {
	t.Helper()
	fixture := cfg.SpritesV1Fixture
	if fixture.Name == "" || fixture.OwnerMarker == "" {
		t.Fatalf("Sprite 1 fixture name and owner marker are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesV1Token, fixture.Name, defaultSpritesAPIBaseURL)
	if err != nil {
		t.Fatalf("read designated Sprite 1 backend identity: %v", err)
	}
	if backend != spriteBackendV1 {
		t.Fatalf("designated retained Sprite backend = %q, want %q", backend, spriteBackendV1)
	}
	client := remoteContinuitySpriteClient(cfg.SpritesV1Token)
	marker, err := readRemoteContinuitySpritesFile(ctx, cfg.SpritesV1Token, client.Sprite(fixture.Name), backend, "/tmp", remoteContinuitySpriteOwnerMarkerPath)
	if err != nil {
		t.Fatalf("read designated Sprite 1 ownership marker: %v", err)
	}
	if strings.TrimSpace(string(marker)) != fixture.OwnerMarker {
		t.Fatalf("designated Sprite 1 owner marker did not match")
	}
	sprite := client.Sprite(fixture.Name)
	runtime := newTestSpritesExecutor(&mockSecretStore{store: map[string]string{"sprite-token": cfg.SpritesV1Token}})
	runtime.agentctlPort = spritesAgentctlPort
	info, err := runtime.getExistingInstanceInfo(ctx, cfg.SpritesV1Token, sprite, backend, fixture.ExecutionID)
	if err != nil {
		t.Fatalf("read retained Sprite 1 agentctl identity: %v", err)
	}
	if info.ID != fixture.ExecutionID || info.TaskID != fixture.TaskID || info.SessionID != fixture.SessionID {
		t.Fatalf("retained Sprite 1 agentctl identity did not match the designated execution, task and session")
	}
	record := &models.ExecutorRunning{
		ID: fixture.SessionID, SessionID: fixture.SessionID, TaskID: fixture.TaskID,
		AgentExecutionID: fixture.ExecutionID, AgentctlPort: spritesAgentctlPort,
		Runtime: agentruntime.RuntimeSprites,
		Metadata: map[string]interface{}{
			MetadataKeySpriteName: fixture.Name, MetadataKeySpriteBackend: string(spriteBackendV1),
			"env_secret_id_SPRITES_API_TOKEN": "sprite-token",
		},
	}
	instances, outcomes, err := runtime.RecoverInstancesDetailed(ctx, []*models.ExecutorRunning{record})
	if err != nil || len(instances) != 1 {
		t.Fatalf("recover retained Sprite 1 fixture: instances=%d outcomes=%v err=%v", len(instances), outcomes, err)
	}
	instance := instances[0]
	defer instance.DiscardRecovery()
	defer instance.Client.Close()
	if instance.InstanceID != fixture.ExecutionID || instance.TaskID != fixture.TaskID || instance.SessionID != fixture.SessionID ||
		getMetadataString(instance.Metadata, MetadataKeySpriteBackend) != string(spriteBackendV1) {
		t.Fatalf("recovered retained Sprite 1 identity changed: instance=%s task=%s session=%s backend=%s",
			instance.InstanceID, instance.TaskID, instance.SessionID, getMetadataString(instance.Metadata, MetadataKeySpriteBackend))
	}
	if err := instance.Client.Health(ctx); err != nil {
		t.Fatalf("retained Sprite 1 agentctl health check: %v", err)
	}
	status, err := runtime.runSpriteCommandOutput(ctx, cfg.SpritesV1Token, sprite, backend,
		"git", "-C", spritesWorkspacePath, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		t.Fatalf("read retained Sprite 1 dirty-file status: %v", err)
	}
	wantStatus := strings.Join([]string{
		" M " + remoteContinuityDirtyTrackedName,
		"?? " + remoteContinuityDirtyUntrackedName,
	}, "\n")
	if strings.TrimRight(string(status), "\r\n") != wantStatus {
		t.Fatalf("retained Sprite 1 Git status did not match the prepared dirty tracked/untracked fixture")
	}
	fileHashes := make(map[string]string, 2)
	for name, wantContent := range map[string]string{
		remoteContinuityDirtyTrackedName:   remoteContinuityDirtyTrackedContent,
		remoteContinuityDirtyUntrackedName: remoteContinuityDirtyUntrackedContent,
	} {
		content, readErr := instance.Client.RequestFileContent(ctx, name, "")
		if readErr != nil {
			t.Fatalf("read retained Sprite 1 file %s: %v", name, readErr)
		}
		data := []byte(content.Content)
		if content.IsBinary {
			data, readErr = base64.StdEncoding.DecodeString(content.Content)
			if readErr != nil {
				t.Fatalf("decode retained Sprite 1 file %s: %v", name, readErr)
			}
		}
		if string(data) != wantContent {
			t.Fatalf("retained Sprite 1 file %s did not match its prepared sentinel", name)
		}
		digest := sha256.Sum256(data)
		fileHashes[name] = hex.EncodeToString(digest[:])
	}

	scratchPath := path.Join("/tmp", cfg.Prefix+"-v1-transport-probe")
	if _, err := readRemoteContinuitySpritesFile(ctx, cfg.SpritesV1Token, sprite, backend, "/tmp", scratchPath); err == nil {
		t.Fatalf("refusing to write existing retained Sprite scratch path")
	} else if !isSpritesNotFound(err) {
		t.Fatalf("check retained Sprite scratch path before write: %v", err)
	}
	scratchData := []byte("owned retained Sprite 1 transport probe\n")
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
		defer cleanupCancel()
		currentMarker, markerErr := readRemoteContinuitySpritesFile(cleanupCtx, cfg.SpritesV1Token, sprite, backend, "/tmp", remoteContinuitySpriteOwnerMarkerPath)
		if markerErr != nil || strings.TrimSpace(string(currentMarker)) != fixture.OwnerMarker {
			t.Errorf("refusing retained Sprite scratch cleanup after ownership verification failed")
			return
		}
		if _, cleanupErr := runtime.runSpriteCommandOutput(cleanupCtx, cfg.SpritesV1Token, sprite, backend, "rm", "-f", "--", scratchPath); cleanupErr != nil {
			t.Errorf("remove unique retained Sprite 1 transport probe: %v", cleanupErr)
			return
		}
		if _, readErr := readRemoteContinuitySpritesFile(cleanupCtx, cfg.SpritesV1Token, sprite, backend, "/tmp", scratchPath); !isSpritesNotFound(readErr) {
			t.Errorf("retained Sprite 1 scratch probe remained or could not be verified absent: %v", readErr)
		}
	}()
	if err := runtime.writeFileWithRetry(ctx, cfg.SpritesV1Token, sprite, backend, "/tmp", scratchPath, scratchData, 0o600); err != nil {
		t.Fatalf("write unique retained Sprite 1 transport probe: %v", err)
	}
	readBack, err := readRemoteContinuitySpritesFile(ctx, cfg.SpritesV1Token, sprite, backend, "/tmp", scratchPath)
	if err != nil || string(readBack) != string(scratchData) {
		t.Fatalf("retained Sprite 1 transfer readback mismatch: %v", err)
	}
	t.Logf("continuity retained fixture recovered sprite=%s backend=%s proxy=healthy file_roundtrip=true resource_cleanup=excluded owner_marker=redacted", fixture.Name, backend)
	return fileHashes
}

type remoteContinuityOwnedSprite struct {
	Name        string
	OwnerMarker string
}

func remoteContinuityMayDeleteSprite(name string, retained remoteContinuityRetainedSpriteFixture, owned []remoteContinuityOwnedSprite) bool {
	if name == "" || name == retained.Name || !strings.HasPrefix(name, spritesNamePrefix) {
		return false
	}
	for _, candidate := range owned {
		if candidate.Name == name && candidate.OwnerMarker != "" {
			return true
		}
	}
	return false
}
