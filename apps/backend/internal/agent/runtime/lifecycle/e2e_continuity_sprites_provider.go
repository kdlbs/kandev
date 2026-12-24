package lifecycle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	E2EContinuityProviderDirEnv = "KANDEV_E2E_CONTINUITY_DIR"
	E2EMockEnvVar               = "KANDEV_E2E_MOCK"
	E2EMockEnabledValue         = "true"
)

type e2eContinuitySpriteFixture struct {
	SessionID         string   `json:"session_id"`
	TaskID            string   `json:"task_id"`
	EnvironmentID     string   `json:"environment_id"`
	ExecutorID        string   `json:"executor_id"`
	ProfileID         string   `json:"profile_id"`
	SpriteName        string   `json:"sprite_name"`
	SpriteBackend     string   `json:"sprite_backend"`
	InstanceID        string   `json:"instance_id"`
	Port              int      `json:"port"`
	Token             string   `json:"token"`
	Workspace         string   `json:"workspace"`
	ExecutionID       string   `json:"execution_id"`
	StreamID          string   `json:"stream_id"`
	IncarnationID     string   `json:"incarnation_id"`
	NativeID          string   `json:"native_id"`
	HarnessGeneration uint64   `json:"harness_generation"`
	HighWater         uint64   `json:"high_water"`
	WorkspaceRoots    []string `json:"workspace_source_roots,omitempty"`
	HoldRecovery      bool     `json:"hold_recovery,omitempty"`
}

type e2eContinuitySpritesProvider struct {
	dir         string
	identityMu  sync.Mutex
	providerKey string
	workspace   string
	wakeMu      sync.Mutex
}

func newE2EContinuitySpritesProvider(dir string) (*e2eContinuitySpritesProvider, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, errors.New("E2E continuity provider directory is required")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve E2E continuity provider directory: %w", err)
	}
	if err := os.MkdirAll(absDir, 0o700); err != nil {
		return nil, fmt.Errorf("create E2E continuity provider directory: %w", err)
	}
	info, err := os.Stat(absDir)
	if err != nil {
		return nil, fmt.Errorf("inspect E2E continuity provider directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("E2E continuity provider path is not a directory: %s", absDir)
	}
	return &e2eContinuitySpritesProvider{dir: absDir}, nil
}

func (p *e2eContinuitySpritesProvider) fixtureFor(
	record *models.ExecutorRunning,
) (e2eContinuitySpriteFixture, bool, error) {
	if record == nil || !safeContinuityFileID(record.SessionID) {
		return e2eContinuitySpriteFixture{}, false, nil
	}
	fixturePath := filepath.Join(p.dir, record.SessionID+".json")
	data, err := os.ReadFile(fixturePath)
	if errors.Is(err, os.ErrNotExist) {
		return e2eContinuitySpriteFixture{}, false, nil
	}
	if err != nil {
		return e2eContinuitySpriteFixture{}, true, fmt.Errorf("read Sprite continuity fixture: %w", err)
	}
	var fixture e2eContinuitySpriteFixture
	if err := json.Unmarshal(data, &fixture); err != nil {
		return e2eContinuitySpriteFixture{}, true, fmt.Errorf("decode Sprite continuity fixture: %w", err)
	}
	if err := validateE2EContinuitySpriteFixture(record, fixture); err != nil {
		return e2eContinuitySpriteFixture{}, true, err
	}
	if err := p.validateSharedWorkspace(fixture); err != nil {
		return e2eContinuitySpriteFixture{}, true, err
	}
	return fixture, true, nil
}

func (p *e2eContinuitySpritesProvider) validateSharedWorkspace(
	fixture e2eContinuitySpriteFixture,
) error {
	key := fixture.EnvironmentID + "\x00" + fixture.SpriteName
	workspace := filepath.Clean(fixture.Workspace)
	p.identityMu.Lock()
	defer p.identityMu.Unlock()
	if p.providerKey != "" && (p.providerKey != key || p.workspace != workspace) {
		return errors.New("sprite continuity fixtures do not share one provider workspace")
	}
	p.providerKey = key
	p.workspace = workspace
	return nil
}

func validateE2EContinuitySpriteFixture(
	record *models.ExecutorRunning,
	fixture e2eContinuitySpriteFixture,
) error {
	if err := validateE2EContinuitySpriteOwner(record, fixture); err != nil {
		return err
	}
	if err := validateE2EContinuitySpriteProvider(record, fixture); err != nil {
		return err
	}
	if err := validateE2EContinuitySpriteDelivery(fixture); err != nil {
		return err
	}
	return validateE2EContinuityWorkspace(fixture.Workspace)
}

func validateE2EContinuitySpriteOwner(
	record *models.ExecutorRunning,
	fixture e2eContinuitySpriteFixture,
) error {
	if fixture.SessionID != record.SessionID || fixture.TaskID != record.TaskID ||
		fixture.ExecutorID != record.ExecutorID || fixture.ProfileID != record.ExecutionProfileID ||
		fixture.InstanceID != record.AgentExecutionID || fixture.ExecutionID != record.AgentExecutionID {
		return errors.New("sprite continuity fixture does not match the persisted session owner")
	}
	if fixture.EnvironmentID == "" || fixture.EnvironmentID != getMetadataString(record.Metadata, MetadataKeyTaskEnvironmentID) {
		return errors.New("sprite continuity fixture does not match the persisted task environment")
	}
	return nil
}

func validateE2EContinuitySpriteProvider(
	record *models.ExecutorRunning,
	fixture e2eContinuitySpriteFixture,
) error {
	if fixture.SpriteName == "" || fixture.SpriteName != getMetadataString(record.Metadata, MetadataKeySpriteName) ||
		fixture.SpriteBackend != string(spriteBackendV1) ||
		getMetadataString(record.Metadata, MetadataKeySpriteBackend) != string(spriteBackendV1) {
		return errors.New("sprite continuity fixture does not match the persisted Sprite identity")
	}
	if fixture.Port < 1 || fixture.Port > 65535 || fixture.Token == "" {
		return errors.New("sprite continuity fixture is missing provider connection details")
	}
	return nil
}

func validateE2EContinuitySpriteDelivery(fixture e2eContinuitySpriteFixture) error {
	if fixture.StreamID == "" || fixture.IncarnationID == "" ||
		fixture.NativeID == "" || fixture.HarnessGeneration == 0 || fixture.HighWater == 0 {
		return errors.New("sprite continuity fixture is missing retained delivery identity")
	}
	return nil
}

func validateE2EContinuityWorkspace(workspace string) error {
	if workspace == "" || !filepath.IsAbs(workspace) {
		return errors.New("sprite continuity workspace path is not absolute")
	}
	workspaceInfo, err := os.Stat(workspace)
	if err != nil || !workspaceInfo.IsDir() {
		return errors.New("sprite continuity workspace is unavailable")
	}
	return nil
}

func safeContinuityFileID(value string) bool {
	return value != "" && filepath.Base(value) == value && value != "." && value != ".."
}

func (p *e2eContinuitySpritesProvider) foregroundProbe(
	fixture e2eContinuitySpriteFixture,
) (foregroundRecoveryProbe, error) {
	awake, err := p.markerExists("awake")
	if err != nil {
		return foregroundRecoveryProbe{}, err
	}
	if awake {
		return foregroundRecoveryProbe{State: foregroundRecoveryActive}, nil
	}
	return foregroundRecoveryProbe{
		State: foregroundRecoveryCold,
		Wake: func(wakeCtx context.Context) error {
			return p.wake(wakeCtx, fixture)
		},
	}, nil
}

func (p *e2eContinuitySpritesProvider) wake(
	ctx context.Context,
	fixture e2eContinuitySpriteFixture,
) error {
	p.wakeMu.Lock()
	defer p.wakeMu.Unlock()
	line, err := json.Marshal(struct {
		EnvironmentID string `json:"environment_id"`
		SpriteName    string `json:"sprite_name"`
		SessionID     string `json:"session_id"`
	}{fixture.EnvironmentID, fixture.SpriteName, fixture.SessionID})
	if err != nil {
		return fmt.Errorf("encode Sprite wake observation: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(p.dir, "wake.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("open Sprite wake observation: %w", err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		_ = file.Close()
		return fmt.Errorf("record Sprite wake observation: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close Sprite wake observation: %w", err)
	}
	awake, err := p.markerExists("awake")
	if err != nil || awake {
		return err
	}
	if err := p.waitForMarker(ctx, "first-release"); err != nil {
		return err
	}
	return p.writeMarker("awake")
}

func (p *e2eContinuitySpritesProvider) recoverInstance(
	ctx context.Context,
	runtime *SpritesExecutor,
	record *models.ExecutorRunning,
	fixture e2eContinuitySpriteFixture,
) (*ExecutorInstance, RecoveryCandidateOutcome) {
	awake, err := p.markerExists("awake")
	if err != nil || !awake {
		return nil, RecoveryOutcomeUnknown
	}
	if fixture.HoldRecovery {
		hold, err := p.markerExists("luna-hold")
		if err != nil || !hold {
			return nil, RecoveryOutcomeUnknown
		}
		if err := p.waitForMarker(ctx, "luna-release"); err != nil {
			return nil, RecoveryOutcomeUnknown
		}
	}
	return runtime.buildE2EContinuityRecoveredInstance(record, fixture), ""
}

func (p *e2eContinuitySpritesProvider) markerExists(name string) (bool, error) {
	if filepath.Base(name) != name {
		return false, errors.New("invalid continuity marker name")
	}
	_, err := os.Stat(filepath.Join(p.dir, name))
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

func (p *e2eContinuitySpritesProvider) writeMarker(name string) error {
	if filepath.Base(name) != name {
		return errors.New("invalid continuity marker name")
	}
	file, err := os.OpenFile(filepath.Join(p.dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close continuity marker %q: %w", name, err)
	}
	return nil
}

func (p *e2eContinuitySpritesProvider) waitForMarker(ctx context.Context, name string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		found, err := p.markerExists(name)
		if err != nil {
			return fmt.Errorf("read continuity marker %q: %w", name, err)
		}
		if found {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (r *SpritesExecutor) buildE2EContinuityRecoveredInstance(
	record *models.ExecutorRunning,
	fixture e2eContinuitySpriteFixture,
) *ExecutorInstance {
	metadata := cloneSpriteRecoveryMetadata(record.Metadata)
	metadata[MetadataKeySpriteName] = fixture.SpriteName
	metadata[MetadataKeySpriteBackend] = fixture.SpriteBackend
	metadata[MetadataKeyTaskEnvironmentID] = fixture.EnvironmentID
	metadata[MetadataKeyLocalPort] = fixture.Port
	metadata[MetadataKeyReuseExistingProcess] = true
	metadata[MetadataKeyIsRemote] = true
	metadata[MetadataKeyDeliveryStreamID] = fixture.StreamID
	metadata[MetadataKeyDeliveryIncarnationID] = fixture.IncarnationID
	metadata[MetadataKeyDeliveryHarnessGeneration] = fixture.HarnessGeneration
	return &ExecutorInstance{
		InstanceID:               record.AgentExecutionID,
		TaskID:                   record.TaskID,
		SessionID:                record.SessionID,
		RuntimeName:              r.Name(),
		WorkspacePath:            fixture.Workspace,
		Metadata:                 metadata,
		WorkspaceSourceRoots:     append([]string(nil), fixture.WorkspaceRoots...),
		ProviderSessionID:        fixture.NativeID,
		expectedDeliveryStreamID: fixture.StreamID,
		Client: agentctl.NewClient("127.0.0.1", fixture.Port, r.logger,
			agentctl.WithAuthToken(fixture.Token),
			agentctl.WithExecutionID(fixture.ExecutionID),
			agentctl.WithSessionID(fixture.SessionID),
			agentctl.WithBuiltinMCPScopedRoutes(true)),
	}
}
