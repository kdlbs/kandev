//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
)

type remoteContinuityIdleOwnerSnapshot struct {
	ExecutionID string
	NativeID    string
	FileHashes  map[string]string
	SpriteNames []string
}

func runRemoteContinuityIdleOwnerDuplicateResumeScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)
	resources := createRemoteContinuityFixtureWithPrompt(t, controller, `e2e:message("idle owner before recovery")`)
	snapshot := captureRemoteContinuityIdleOwnerSnapshot(t, controller, cfg, resources)

	controller.stop(t, syscall.SIGKILL)
	verifyRemoteContinuityIdleOwnerSurvivesHostLoss(t, cfg, resources, snapshot.ExecutionID)
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)
	waitRemoteContinuityCondition(t, time.Minute, func() bool {
		summary := controller.readSessionSummary(t, resources.SessionID)
		return summary != nil && summary["connection"] == "connected"
	})

	proxy := newRemoteContinuityLateResponseProxy(t, controller.BaseURL)
	controller.WSURL = proxy.URL()
	defer func() {
		controller.WSURL = ""
		proxy.Close()
	}()
	assertRemoteContinuityDuplicateResumeResponses(t, controller, proxy, resources)
	assertRemoteContinuityIdleOwnerSnapshot(t, controller, cfg, resources, snapshot)
}

func captureRemoteContinuityIdleOwnerSnapshot(
	t *testing.T,
	controller *remoteContinuityController,
	cfg *remoteContinuityHarnessConfig,
	resources remoteContinuityFixtureResources,
) remoteContinuityIdleOwnerSnapshot {
	t.Helper()
	waitRemoteContinuityCondition(t, 3*time.Minute, func() bool {
		state := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, resources.SessionID)
		count := controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages
			WHERE task_session_id = ? AND author_type = 'agent' AND content LIKE '%idle owner before recovery%'`, resources.SessionID)
		return state == "WAITING_FOR_INPUT" && count > 0
	})
	const nativeSessionQuery = `SELECT COALESCE((SELECT native_session_id FROM harness_session_generations
		WHERE session_id = ? ORDER BY generation DESC LIMIT 1), '')`
	snapshot := remoteContinuityIdleOwnerSnapshot{
		ExecutionID: controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID),
		NativeID:    controller.queryString(t, nativeSessionQuery, resources.SessionID),
		FileHashes: map[string]string{
			remoteContinuityDirtyTrackedName:   controller.fileContentHash(t, resources.SessionID, remoteContinuityDirtyTrackedName),
			remoteContinuityDirtyUntrackedName: controller.fileContentHash(t, resources.SessionID, remoteContinuityDirtyUntrackedName),
		},
	}
	require.NotEmpty(t, snapshot.ExecutionID)
	require.NotEmpty(t, snapshot.NativeID)
	requireOneDispatchOnePrompt(t, controller, resources.SessionID)
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM executors_running WHERE session_id = ?`, resources.SessionID))
	controller.requireDirtyGitStatus(t, resources.SessionID)
	ctx, cancel := context.WithTimeout(t.Context(), remoteContinuityRequestTimeout)
	defer cancel()
	names, err := remoteContinuityListSpriteNames(ctx, cfg.SpritesToken)
	require.NoError(t, err)
	snapshot.SpriteNames = names
	return snapshot
}

func verifyRemoteContinuityIdleOwnerSurvivesHostLoss(
	t *testing.T,
	cfg *remoteContinuityHarnessConfig,
	resources remoteContinuityFixtureResources,
	executionID string,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), remoteContinuityRequestTimeout)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, resources.SpriteName, defaultSpritesAPIBaseURL)
	require.NoError(t, err)
	require.Equal(t, spriteBackendV2, backend)
	client := remoteContinuitySpriteClient(cfg.SpritesToken)
	sprite := client.Sprite(resources.SpriteName)
	require.NoError(t, waitForRemoteContinuitySpritesOwnerMarker(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteOwnerMarker))
	runtime := &SpritesExecutor{logger: newTestLogger(), agentctlPort: spritesAgentctlPort}
	info, err := runtime.getExistingInstanceInfo(ctx, cfg.SpritesToken, sprite, backend, executionID)
	require.NoError(t, err)
	require.Equal(t, resources.SessionID, info.SessionID)
	require.Equal(t, resources.TaskID, info.TaskID)
	proxy, err := runtime.createPortForwardingSession(ctx, cfg.SpritesToken, sprite, backend, resources.SpriteName, info.Port)
	require.NoError(t, err)
	defer runtime.closeProxySession(proxy)
	control := agentctl.NewClient("127.0.0.1", proxy.localPort, newTestLogger())
	defer control.Close()
	require.NoError(t, control.Health(ctx), "idle Sprite agentctl must remain the journal owner after host loss")
}

func assertRemoteContinuityDuplicateResumeResponses(
	t *testing.T,
	controller *remoteContinuityController,
	proxy *remoteContinuityLateResponseProxy,
	resources remoteContinuityFixtureResources,
) {
	t.Helper()
	payload := map[string]any{"task_id": resources.TaskID, "session_id": resources.SessionID, "action": "resume"}
	first, err := controller.openWSRequest(t.Context(), "session.recover", payload)
	require.NoError(t, err)
	defer func() { _ = first.Close() }()
	second, err := controller.openWSRequest(t.Context(), "session.recover", payload)
	require.NoError(t, err)
	defer func() { _ = second.Close() }()
	select {
	case <-proxy.firstHeld:
	case <-time.After(2 * time.Minute):
		t.Fatal("first duplicate Resume response did not reach the late-response gate")
	}
	secondResponse := readRemoteContinuityResumeResponse(t, second)
	requireResumeResponse(t, secondResponse, second.ID, resources.SessionID)
	proxy.ReleaseFirstResponse()
	firstResponse := readRemoteContinuityResumeResponse(t, first)
	requireResumeResponse(t, firstResponse, first.ID, resources.SessionID)
}

type remoteContinuityResumeResponse struct {
	Success   bool   `json:"success"`
	SessionID string `json:"session_id"`
	State     string `json:"state"`
}

func readRemoteContinuityResumeResponse(t *testing.T, call *remoteContinuityWSCall) remoteContinuityResumeResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	data, err := call.ReadResponse(ctx)
	require.NoError(t, err)
	var response remoteContinuityResumeResponse
	require.NoError(t, json.Unmarshal(data, &response))
	return response
}

func requireResumeResponse(t *testing.T, response remoteContinuityResumeResponse, requestID, sessionID string) {
	t.Helper()
	require.True(t, response.Success, "Resume request %s must succeed", requestID)
	require.Equal(t, sessionID, response.SessionID)
}

func assertRemoteContinuityIdleOwnerSnapshot(
	t *testing.T,
	controller *remoteContinuityController,
	cfg *remoteContinuityHarnessConfig,
	resources remoteContinuityFixtureResources,
	want remoteContinuityIdleOwnerSnapshot,
) {
	t.Helper()
	const nativeSessionQuery = `SELECT COALESCE((SELECT native_session_id FROM harness_session_generations
		WHERE session_id = ? ORDER BY generation DESC LIMIT 1), '')`
	waitRemoteContinuityCondition(t, time.Minute, func() bool {
		summary := controller.readSessionSummary(t, resources.SessionID)
		return summary != nil && summary["connection"] == "connected"
	})
	require.Equal(t, want.ExecutionID, controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID))
	require.Equal(t, want.NativeID, controller.queryString(t, nativeSessionQuery, resources.SessionID))
	require.Equal(t, "WAITING_FOR_INPUT", controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, resources.SessionID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM executors_running WHERE session_id = ?`, resources.SessionID))
	requireOneDispatchOnePrompt(t, controller, resources.SessionID)
	controller.requireDirtyGitStatus(t, resources.SessionID)
	for path, digest := range want.FileHashes {
		require.Equal(t, digest, controller.fileContentHash(t, resources.SessionID, path), "late duplicate Resume changed retained file %s", path)
	}
	ctx, cancel := context.WithTimeout(t.Context(), remoteContinuityRequestTimeout)
	defer cancel()
	names, err := remoteContinuityListSpriteNames(ctx, cfg.SpritesToken)
	require.NoError(t, err)
	require.Equal(t, strings.Join(want.SpriteNames, "\n"), strings.Join(names, "\n"), "duplicate Resume created or removed a Sprite resource")
	t.Logf("continuity idle-owner duplicate-resume session=%s native_session=%s late_response=true owner_starts=one prompt_count=1 dispatch_count=1 sprites_unchanged=true", resources.SessionID, want.NativeID)
}

func remoteContinuityListSpriteNames(ctx context.Context, token string) ([]string, error) {
	client := remoteContinuitySpriteClient(token)
	continuation := ""
	var names []string
	seenTokens := make(map[string]struct{})
	for range 100 {
		page, err := client.ListSprites(ctx, &sprites.ListOptions{Prefix: spritesNamePrefix, MaxResults: 100, ContinuationToken: continuation})
		if err != nil {
			return nil, fmt.Errorf("list isolated Sprite fixture names: %w", err)
		}
		for _, sprite := range page.Sprites {
			names = append(names, sprite.Name)
		}
		if !page.HasMore {
			sort.Strings(names)
			return names, nil
		}
		if page.NextContinuationToken == "" || page.NextContinuationToken == continuation {
			return nil, fmt.Errorf("Sprite resource listing returned an invalid continuation token")
		}
		if _, repeated := seenTokens[page.NextContinuationToken]; repeated {
			return nil, fmt.Errorf("Sprite resource listing repeated a continuation token")
		}
		seenTokens[page.NextContinuationToken] = struct{}{}
		continuation = page.NextContinuationToken
	}
	return nil, fmt.Errorf("Sprite resource listing exceeded 100 pages")
}
