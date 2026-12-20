//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

func runRemoteContinuityExplicitResumeScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	spec.GoBuildProfile = true
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)
	resources := createRemoteContinuityFixtureWithPrompt(t, controller, `e2e:message("before manual resume")`)
	sessionID := resources.SessionID
	var v1FileHashes map[string]string
	if spec.RequireSpritesV1Fixture {
		v1FileHashes = verifyRemoteContinuitySpritesV1Fixture(t, cfg)
	}
	waitRemoteContinuityCondition(t, 3*time.Minute, func() bool {
		state := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, sessionID)
		count := controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages
			WHERE task_session_id = ? AND author_type = 'agent' AND content LIKE '%before manual resume%'`, sessionID)
		return state == "WAITING_FOR_INPUT" && count > 0
	})
	const nativeSessionQuery = `SELECT COALESCE((SELECT native_session_id
		FROM harness_session_generations WHERE session_id = ? ORDER BY generation DESC LIMIT 1), '')`
	nativeID := controller.queryString(t, nativeSessionQuery, sessionID)
	require.NotEmpty(t, nativeID)
	requireOneDispatchOnePrompt(t, controller, sessionID)
	runRemoteContinuitySpritesGoBuildScenario(t, cfg, controller, resources)
	if spec.RequireSpritesListOnlyToken {
		runRemoteContinuitySpritesListOnlyScenario(t, cfg, resources)
	}
	controller.requireDirtyGitStatus(t, sessionID)
	fileHashes := map[string]string{
		remoteContinuityDirtyTrackedName:   controller.fileContentHash(t, sessionID, remoteContinuityDirtyTrackedName),
		remoteContinuityDirtyUntrackedName: controller.fileContentHash(t, sessionID, remoteContinuityDirtyUntrackedName),
	}
	if spec.Sprites {
		stopRemoteContinuitySpritesAgentctl(t, cfg, resources)
	}
	controller.stop(t, syscall.SIGKILL)
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)
	requireOneDispatchOnePrompt(t, controller, sessionID)
	var resume map[string]any
	controller.requestWS(t, "session.recover", map[string]any{
		"task_id": resources.TaskID, "session_id": sessionID, "action": "resume",
	}, &resume)
	require.Equal(t, true, resume["success"])
	require.Equal(t, sessionID, resume["session_id"])
	waitRemoteContinuityCondition(t, time.Minute, func() bool {
		summary := controller.readSessionSummary(t, sessionID)
		return summary != nil && summary["connection"] == "connected"
	})
	require.Equal(t, nativeID, controller.queryString(t, nativeSessionQuery, sessionID))
	requireOneDispatchOnePrompt(t, controller, sessionID)
	for path, before := range fileHashes {
		require.Equal(t, before, controller.fileContentHash(t, sessionID, path), "retained Sprite file hash changed across controller loss: %s", path)
	}
	controller.requireDirtyGitStatus(t, sessionID)

	followUp := `e2e:message("after manual resume")`
	followUpID := uuid.NewString()
	var followUpResponse map[string]any
	controller.requestWS(t, "message.add", map[string]any{
		"task_id": resources.TaskID, "session_id": sessionID,
		"client_message_id": followUpID, "content": followUp,
	}, &followUpResponse)
	require.Equal(t, followUpID, followUpResponse["id"])
	require.Equal(t, "user", followUpResponse["author_type"])
	waitRemoteContinuityCondition(t, 3*time.Minute, func() bool {
		state := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, sessionID)
		count := controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages
			WHERE task_session_id = ? AND author_type = 'agent' AND content LIKE '%after manual resume%'`, sessionID)
		return state == "WAITING_FOR_INPUT" && count > 0
	})
	require.Equal(t, nativeID, controller.queryString(t, nativeSessionQuery, sessionID),
		"a distinct follow-up turn must remain on the saved native conversation")
	requireDispatchPromptCounts(t, controller, sessionID, 2)
	for path, before := range fileHashes {
		require.Equal(t, before, controller.fileContentHash(t, sessionID, path), "follow-up turn changed retained Sprite file hash: %s", path)
	}
	controller.requireDirtyGitStatus(t, sessionID)
	if spec.RequireSpritesV1Fixture {
		gotV1FileHashes := verifyRemoteContinuitySpritesV1Fixture(t, cfg)
		require.Equal(t, v1FileHashes, gotV1FileHashes, "retained Sprite 1 files changed across Sprite 2 Resume")
	}
	t.Logf("continuity explicit-resume provider=%s session=%s native_session=%s controller_loss=remote+host file_hashes_match=true follow_up=distinct prompt_count=2 dispatch_count=2",
		spec.Name, sessionID, nativeID)
}

// Install fixture files only on the fresh instance confirmed by this isolated
// controller. Leave the managed prepare script unchanged across both launches.
func stageRemoteContinuityGuest(t *testing.T, c *remoteContinuityController) string {
	t.Helper()
	var name string
	waitRemoteContinuityCondition(t, time.Minute, func() bool {
		data, err := os.ReadFile(filepath.Join(c.Home, "logs", "backend-logs.log"))
		if err != nil {
			return false
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(line, "\tfresh Sprite preflight complete\t") {
				continue
			}
			var event struct {
				ID   string `json:"instance_id"`
				Name string `json:"sprite_name"`
			}
			if json.Unmarshal([]byte(line[strings.LastIndexByte(line, '\t')+1:]), &event) != nil {
				continue
			}
			require.GreaterOrEqual(t, len(event.ID), 12)
			require.Equal(t, spritesNamePrefix+event.ID[:12], event.Name)
			name = event.Name
			return true
		}
		return false
	})
	cfg := c.Harness
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, name, defaultSpritesAPIBaseURL)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend)
	registerGuestCleanup(cfg, name, cfg.SpriteOwnerMarker)
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	script, _, found := strings.Cut(remoteContinuitySpritesPrepareScript(cfg.SpriteOwnerMarker, false), "{{kandev.agentctl.install}}")
	require.True(t, found)
	script = "test ! -e /workspace/.git && test ! -e /usr/local/bin/mock-agent && test ! -e " + remoteContinuitySpriteOwnerMarkerPath + " || exit 1\n" + script
	_, err = (&SpritesExecutor{}).runSpriteCommandOutput(ctx, cfg.SpritesToken, client.Sprite(name), backend, "bash", "-c", script)
	require.NoError(t, err)
	return name
}

func registerGuestCleanup(cfg *remoteContinuityHarnessConfig, spriteName, ownerMarker string) {
	cfg.SpritesToCleanup = append(cfg.SpritesToCleanup, spriteName)
	if cfg.SpritesOwnerMarkers == nil {
		cfg.SpritesOwnerMarkers = make(map[string]string)
	}
	cfg.SpritesOwnerMarkers[spriteName] = ownerMarker
}
