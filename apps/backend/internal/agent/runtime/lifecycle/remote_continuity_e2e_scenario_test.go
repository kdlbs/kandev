//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"
)

const remoteContinuityBulkPrompt = "/bulk:1000"

func createRemoteContinuityFixture(
	t *testing.T,
	controller *remoteContinuityController,
) remoteContinuityFixtureResources {
	t.Helper()
	return createRemoteContinuityFixtureWithPrompt(t, controller, remoteContinuityBulkPrompt)
}

func createRemoteContinuityFixtureWithPrompt(
	t *testing.T,
	controller *remoteContinuityController,
	prompt string,
) remoteContinuityFixtureResources {
	t.Helper()
	workspaceID, workflowID, stepID := controller.workspaceAndWorkflow(t)
	agentProfileID := controller.mockAgentProfileID(t)
	executorID := createRemoteContinuityExecutor(t, controller)
	profileID := createRemoteContinuityProfile(t, controller, executorID)
	var task struct {
		ID        string `json:"id"`
		SessionID string `json:"session_id"`
	}
	controller.requestJSON(t, http.MethodPost, "/api/v1/tasks", map[string]any{
		"workspace_id": workspaceID, "workflow_id": workflowID, "workflow_step_id": stepID,
		"title": "Continuity " + controller.Harness.Prefix, "description": prompt,
		"start_agent": true, "agent_profile_id": agentProfileID,
		"executor_id": executorID, "executor_profile_id": profileID,
	}, &task)
	require.NotEmpty(t, task.ID, "continuity task create returned no id")
	if task.SessionID == "" {
		task.SessionID = waitRemoteContinuitySession(t, controller, task.ID)
	}
	spriteName := ""
	spriteOwnerMarker := ""
	if controller.Harness.Spec.Sprites {
		spriteOwnerMarker = controller.Harness.SpriteOwnerMarker
		spriteName = recordRemoteContinuitySpriteName(t, controller, task.SessionID, spriteOwnerMarker)
	}
	return remoteContinuityFixtureResources{
		WorkspaceID: workspaceID, WorkflowID: workflowID, StepID: stepID,
		ExecutorID: executorID, ProfileID: profileID, TaskID: task.ID,
		SessionID: task.SessionID, AgentID: agentProfileID,
		SpriteName: spriteName, SpriteOwnerMarker: spriteOwnerMarker,
	}
}

func recordRemoteContinuitySpriteName(
	t *testing.T,
	controller *remoteContinuityController,
	sessionID string,
	ownerMarker string,
) string {
	t.Helper()
	var spriteName string
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		if controller.queryInt(t, `SELECT COUNT(*) FROM executors_running WHERE session_id = ?`, sessionID) == 0 {
			return false
		}
		metadata := controller.queryString(t, `SELECT metadata FROM executors_running WHERE session_id = ?`, sessionID)
		var decoded map[string]any
		if json.Unmarshal([]byte(metadata), &decoded) != nil {
			return false
		}
		spriteName, _ = decoded[MetadataKeySpriteName].(string)
		return spriteName != ""
	})
	controller.Harness.SpritesToCleanup = append(controller.Harness.SpritesToCleanup, spriteName)
	if controller.Harness.SpritesOwnerMarkers == nil {
		controller.Harness.SpritesOwnerMarkers = make(map[string]string)
	}
	controller.Harness.SpritesOwnerMarkers[spriteName] = ownerMarker
	ctx, cancel := context.WithTimeout(context.Background(), spriteUploadTimeout)
	defer cancel()
	client := sprites.New(controller.Harness.SpritesToken, sprites.WithDisableControl())
	if err := uploadRemoteContinuitySpritesMockAgent(ctx, client, controller.Harness, spriteName, ownerMarker); err != nil {
		t.Fatalf("install continuity mock-agent on fixture-owned Sprite %q: %v", spriteName, err)
	}
	return spriteName
}

func createRemoteContinuityExecutor(t *testing.T, controller *remoteContinuityController) string {
	t.Helper()
	if controller.Harness.Spec.PluginFixture {
		controller.installPluginFixture(t)
		for _, executor := range controller.listExecutors(t) {
			provider, _ := executor["provider"].(map[string]any)
			if provider != nil && provider["plugin_id"] == remoteContinuityPluginFixtureID && provider["key"] == remoteContinuityPluginFixtureKey {
				id, _ := executor["id"].(string)
				require.NotEmpty(t, id, "plugin fixture executor returned no id")
				return id
			}
		}
		t.Fatalf("plugin fixture did not register %s/%s", remoteContinuityPluginFixtureID, remoteContinuityPluginFixtureKey)
	}
	var executor struct {
		ID string `json:"id"`
	}
	controller.requestJSON(t, http.MethodPost, "/api/v1/executors", map[string]any{
		"name":   "Continuity " + controller.Harness.Spec.Name + " " + controller.Harness.Prefix,
		"type":   controller.Harness.Spec.ExecutorType,
		"config": controller.Harness.ExecutorConfig,
	}, &executor)
	require.NotEmpty(t, executor.ID, "continuity executor create returned no id")
	return executor.ID
}

func createRemoteContinuityProfile(
	t *testing.T,
	controller *remoteContinuityController,
	executorID string,
) string {
	t.Helper()
	var profile struct {
		ID string `json:"id"`
	}
	body := map[string]any{
		"name": "Continuity " + controller.Harness.Spec.Name, "config": controller.Harness.ProfileConfig,
		"prepare_script": "", "cleanup_script": "",
	}
	if controller.Harness.Spec.Sprites {
		if controller.Harness.SpriteOwnerMarker == "" {
			controller.Harness.SpriteOwnerMarker = uniqueRemoteContinuityPrefix()
		}
		body["prepare_script"] = remoteContinuitySpritesPrepareScript(
			controller.Harness.SpriteOwnerMarker,
			controller.Harness.Spec.GateSpriteAgentOutput,
		)
		secretID := controller.createRemoteContinuitySpritesSecret(t)
		body["env_vars"] = []map[string]string{{"key": "SPRITES_API_TOKEN", "secret_id": secretID}}
	} else if len(controller.Harness.ProfileEnv) > 0 {
		body["env_vars"] = controller.Harness.ProfileEnv
	}
	controller.requestJSON(t, http.MethodPost, "/api/v1/executors/"+executorID+"/profiles", body, &profile)
	require.NotEmpty(t, profile.ID, "continuity profile create returned no id")
	return profile.ID
}

func (c *remoteContinuityController) createRemoteContinuitySpritesSecret(t *testing.T) string {
	t.Helper()
	if c.Harness.SpritesSecretID != "" {
		return c.Harness.SpritesSecretID
	}
	var secret struct {
		ID string `json:"id"`
	}
	c.requestJSON(t, http.MethodPost, "/api/v1/secrets", map[string]any{
		"name":  "Continuity Sprites " + c.Harness.Prefix,
		"scope": "global",
		"value": c.Harness.SpritesToken,
	}, &secret)
	require.NotEmpty(t, secret.ID, "continuity global Sprite secret returned no id")
	c.Harness.SpritesSecretID = secret.ID
	return secret.ID
}

func waitRemoteContinuitySession(
	t *testing.T,
	controller *remoteContinuityController,
	taskID string,
) string {
	t.Helper()
	var sessionID string
	waitRemoteContinuityCondition(t, 30*time.Second, func() bool {
		if controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, taskID) == 0 {
			return false
		}
		sessionID = controller.queryString(t, `SELECT id FROM task_sessions WHERE task_id = ? ORDER BY started_at DESC LIMIT 1`, taskID)
		return sessionID != ""
	})
	return sessionID
}

func waitRemoteContinuityBulkFirstMessage(t *testing.T, controller *remoteContinuityController, sessionID string) []remoteContinuityEvent {
	t.Helper()
	var events []remoteContinuityEvent
	waitRemoteContinuityCondition(t, 3*time.Minute, func() bool {
		events = controller.readEvents(t, sessionID)
		for _, event := range events {
			if strings.Contains(event.Content, "Bulk message 1 of 1000:") {
				return true
			}
		}
		return false
	})
	return events
}

var bulkSequencePattern = regexp.MustCompile(`Bulk message ([0-9]+) of 1000:`)

func bulkNumberedSequences(events []remoteContinuityEvent) []int {
	var sequences []int
	for _, event := range events {
		if event.Author != "agent" {
			continue
		}
		// Adjacent streamed chunks, including the introductory text, can share one chat row.
		for _, match := range bulkSequencePattern.FindAllStringSubmatch(event.Content, -1) {
			sequence, err := strconv.Atoi(match[1])
			if err == nil {
				sequences = append(sequences, sequence)
			}
		}
	}
	return sequences
}

func TestRemoteContinuityGroupedBulkMessages(t *testing.T) {
	events := []remoteContinuityEvent{
		{Author: "user", Content: "Bulk message 4 of 1000:"},
		{Author: "agent", Content: "Generating…Bulk message 1 of 1000: text Bulk message 2 of 1000: text"},
		{Author: "agent", Content: "Bulk message 2 of 1000: duplicate"},
	}
	require.Equal(t, []int{1, 2, 2}, bulkNumberedSequences(events))
}

func requireOneDispatchOnePrompt(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	submissions := controller.queryInt(t, `SELECT COUNT(*) FROM agent_delivery_submissions WHERE session_id = ?`, sessionID)
	prompts := controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, sessionID)
	require.Equal(t, 1, submissions, "journaled/limited continuity recovery must keep exactly one delivery dispatch")
	require.Equal(t, 1, prompts, "continuity recovery must keep exactly one user prompt without automatic resend")
}

func requireNumberedMessagesCompleteOnce(t *testing.T, events []remoteContinuityEvent) {
	t.Helper()
	sequences := bulkNumberedSequences(events)
	require.Len(t, sequences, remoteContinuityBulkMessageCount, "expected exactly 1000 numbered output messages")
	for index, sequence := range sequences {
		require.Equal(t, index+1, sequence, "numbered output must be ordered and unique at index %d", index)
	}
	seen := make(map[string]struct{}, len(events))
	for _, event := range events {
		_, duplicate := seen[event.ID]
		require.False(t, duplicate, "duplicate continuity event projected: %s", event.ID)
		seen[event.ID] = struct{}{}
	}
}

func runRemoteContinuityRestartTrials(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGKILL} {
		t.Run("signal-"+signalName(sig), func(t *testing.T) {
			runRemoteContinuityRestartTrial(t, spec, sig)
		})
	}
}

func signalName(sig syscall.Signal) string {
	if sig == syscall.SIGTERM {
		return "SIGTERM"
	}
	return "SIGKILL"
}

func runRemoteContinuityRestartTrial(t *testing.T, spec remoteContinuityProviderSpec, sig syscall.Signal) {
	t.Helper()
	if spec.Sprites {
		spec.GateSpriteAgentOutput = true
	}
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	resources := createRemoteContinuityFixture(t, controller)
	events := waitRemoteContinuityBulkFirstMessage(t, controller, resources.SessionID)
	require.NotEmpty(t, events)
	hashes := map[string]string{}
	if spec.PersistentFiles {
		hashes = controller.writeDirtyFiles(t, resources.SessionID)
	}
	executionID := controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID)
	if spec.Sprites {
		runSpritesRemoteContinuityRestartSequence(t, cfg, &controller, root, resources, executionID, sig, hashes)
		return
	}
	firstShutdown := controller.stop(t, sig)
	bulkReceived := len(bulkNumberedSequences(controller.readEvents(t, resources.SessionID)))
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	assertRemoteContinuityNoAutomaticPrompt(t, controller, resources, executionID)
	if spec.Journaled {
		waitRemoteContinuityMidReplay(t, controller, resources.SessionID, bulkReceived)
	}
	secondShutdown := controller.stop(t, sig)
	if spec.Journaled {
		projected := len(bulkNumberedSequences(controller.readEvents(t, resources.SessionID)))
		require.Greater(t, projected, bulkReceived)
		require.Less(t, projected, remoteContinuityBulkMessageCount, "second shutdown must interrupt replay")
	}
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	if spec.Journaled {
		waitRemoteContinuityReplayComplete(t, controller, resources.SessionID)
	} else {
		waitRemoteContinuityLimitedSummary(t, controller, resources.SessionID)
	}
	verifyRemoteContinuityRestartResult(t, controller, resources, hashes)
	t.Logf("continuity evidence provider=%s signal=%s first_shutdown=%s second_shutdown=%s execution_id=%s session_id=%s sql_projection_complete=true",
		spec.Name, signalName(sig), firstShutdown.Format(time.RFC3339Nano), secondShutdown.Format(time.RFC3339Nano), executionID, resources.SessionID)
}

func runSpritesRemoteContinuityRestartSequence(
	t *testing.T,
	cfg *remoteContinuityHarnessConfig,
	controller **remoteContinuityController,
	root string,
	resources remoteContinuityFixtureResources,
	executionID string,
	sig syscall.Signal,
	hashes map[string]string,
) {
	t.Helper()
	require.Equal(t, 1, remoteContinuitySpritesBulkOutputCount(t, cfg, resources.SpriteName),
		"mock-agent must be held after the first warm output")
	firstShutdown := (*controller).stop(t, sig)
	releaseRemoteContinuitySpritesGate(t, cfg, resources.SpriteName, remoteContinuitySpriteReleaseFirstPath)
	waitForRemoteContinuitySpriteBulkOutput(t, cfg, resources.SpriteName, 2)
	require.Len(t, bulkNumberedSequences((*controller).readEvents(t, resources.SessionID)), 1,
		"the offline controller must not project output while stopped")

	*controller = newRemoteContinuityController(t, cfg, root)
	(*controller).start(t)
	assertRemoteContinuityNoAutomaticPrompt(t, *controller, resources, executionID)
	waitForRemoteContinuityProjectedBulkCount(t, *controller, resources.SessionID, 2)
	secondShutdown := (*controller).stop(t, sig)
	releaseRemoteContinuitySpritesGate(t, cfg, resources.SpriteName, remoteContinuitySpriteReleaseSecondPath)
	waitForRemoteContinuitySpriteBulkOutput(t, cfg, resources.SpriteName, remoteContinuityBulkMessageCount)
	require.Len(t, bulkNumberedSequences((*controller).readEvents(t, resources.SessionID)), 2,
		"the second offline controller must not project output while stopped")

	*controller = newRemoteContinuityController(t, cfg, root)
	(*controller).start(t)
	waitRemoteContinuityReplayComplete(t, *controller, resources.SessionID)
	verifyRemoteContinuityRestartResult(t, *controller, resources, hashes)
	t.Logf("continuity evidence provider=Sprites signal=%s first_shutdown=%s second_shutdown=%s execution_id=%s session_id=%s offline_agent_messages=1000 sql_projection_complete=true",
		signalName(sig), firstShutdown.Format(time.RFC3339Nano), secondShutdown.Format(time.RFC3339Nano), executionID, resources.SessionID)
}

func waitForRemoteContinuitySpriteBulkOutput(
	t *testing.T,
	cfg *remoteContinuityHarnessConfig,
	spriteName string,
	want int,
) {
	t.Helper()
	waitRemoteContinuityCondition(t, 5*time.Minute, func() bool {
		return remoteContinuitySpritesBulkOutputCount(t, cfg, spriteName) >= want
	})
}

func waitForRemoteContinuityProjectedBulkCount(
	t *testing.T,
	controller *remoteContinuityController,
	sessionID string,
	want int,
) {
	t.Helper()
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		return len(bulkNumberedSequences(controller.readEvents(t, sessionID))) >= want
	})
}

func waitRemoteContinuityMidReplay(t *testing.T, controller *remoteContinuityController, sessionID string, baseline int) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		sequences := bulkNumberedSequences(controller.readEvents(t, sessionID))
		if len(sequences) > baseline && len(sequences) < remoteContinuityBulkMessageCount {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("continuity replay completed or stalled before the mid-replay interruption could be observed")
}

func assertRemoteContinuityNoAutomaticPrompt(
	t *testing.T,
	controller *remoteContinuityController,
	resources remoteContinuityFixtureResources,
	executionID string,
) {
	t.Helper()
	waitRemoteContinuityCondition(t, 10*time.Second, func() bool {
		return controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID) == 1
	})
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID),
		"restart reconciliation must not create a replacement session")
	require.Equal(t, executionID, controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID),
		"restart reconciliation must preserve the exact recorded execution identity")
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, resources.SessionID),
		"restart reconciliation must not dispatch a new user prompt")
}

func waitRemoteContinuityReplayComplete(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	waitRemoteContinuityCondition(t, 5*time.Minute, func() bool {
		events := controller.readEvents(t, sessionID)
		if len(bulkNumberedSequences(events)) < remoteContinuityBulkMessageCount {
			return false
		}
		for _, event := range events {
			if event.Author == "agent" && strings.Contains(event.Content, "Done. Emitted") {
				return true
			}
		}
		return false
	})
}

func waitRemoteContinuityLimitedSummary(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		summary := controller.readSessionSummary(t, sessionID)
		return summary != nil && summary["history_integrity"] != nil
	})
}

func verifyRemoteContinuityRestartResult(
	t *testing.T,
	controller *remoteContinuityController,
	resources remoteContinuityFixtureResources,
	hashes map[string]string,
) {
	t.Helper()
	events := controller.readEvents(t, resources.SessionID)
	requireOneDispatchOnePrompt(t, controller, resources.SessionID)
	if controller.Harness.Spec.Journaled {
		requireNumberedMessagesCompleteOnce(t, events)
	}
	if !controller.Harness.Spec.Journaled {
		summary := controller.readSessionSummary(t, resources.SessionID)
		require.NotNil(t, summary, "limited owner must expose an explicit recovery summary")
		require.NotEqual(t, "verified", summary["history_integrity"], "limited owner must not claim verified history")
		require.Equal(t, "limited", summary["output_recovery"], "limited owner must disclose limited output recovery")
	}
	if controller.Harness.Spec.PersistentFiles {
		require.NotEmpty(t, hashes, "persistent resource fixture must record file hashes before interruption")
		for path, before := range hashes {
			after := controller.fileContentHash(t, resources.SessionID, path)
			require.Equal(t, before, after, "retained file hash changed across controller shutdown: %s", path)
		}
		controller.requireDirtyGitStatus(t, resources.SessionID)
		t.Logf("continuity file hashes provider=%s files=%d all_matching=true tracked_dirty=true untracked=true git_status_verified=true",
			controller.Harness.Spec.Name, len(hashes))
	}
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID))
	t.Logf("continuity projection provider=%s session=%s event_count=%d bulk_count=%d",
		controller.Harness.Spec.Name, resources.SessionID, len(events), len(bulkNumberedSequences(events)))
}

func runRemoteContinuityAbsentWorkerScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	resources := createRemoteContinuityFixture(t, controller)
	waitRemoteContinuityBulkFirstMessage(t, controller, resources.SessionID)
	executionID := controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID)
	controller.stop(t, syscall.SIGKILL)
	removeRemoteContinuityWorker(t, controller, resources.SessionID)
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	time.Sleep(5 * time.Second)
	assertRemoteContinuityNoAutomaticPrompt(t, controller, resources, executionID)
	summary := controller.readSessionSummary(t, resources.SessionID)
	require.NotNil(t, summary)
	require.NotEqual(t, "connected", summary["connection"], "absent provider worker must not appear as a verified live process")
	require.NotNil(t, summary["history_integrity"], "absent provider worker must expose independent history state")
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID))
	t.Logf("continuity absent-worker provider=%s session=%s summary=%v automatic_replacement=false", spec.Name, resources.SessionID, summary)
}

func removeRemoteContinuityWorker(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	if controller.Harness.Spec.Sprites {
		metadata := controller.queryString(t, `SELECT metadata FROM executors_running WHERE session_id = ?`, sessionID)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal([]byte(metadata), &decoded))
		name, _ := decoded[MetadataKeySpriteName].(string)
		require.NotEmpty(t, name, "sprites recovery row has no saved sprite_name for absence scenario")
		marker := controller.Harness.SpritesOwnerMarkers[name]
		require.NotEmpty(t, marker, "refusing to remove an unowned Sprite")
		client := sprites.New(controller.Harness.SpritesToken, sprites.WithDisableControl())
		ctx, cancel := context.WithTimeout(context.Background(), remoteContinuitySpriteOwnerMarkerTimeout)
		defer cancel()
		require.NoError(t, waitForRemoteContinuitySpritesOwnerMarker(ctx, client.Sprite(name), marker))
		require.NoError(t, client.DeleteSprite(ctx, name))
		t.Logf("continuity removed disposable sprite provider=%s sprite=%s", controller.Harness.Spec.Name, name)
		return
	}
	controller.runShellCommand(t, "remove-worker", controller.Harness.RemoveWorkerCommand)
}

func runRemoteContinuityExplicitStopScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	resources := createRemoteContinuityFixture(t, controller)
	waitRemoteContinuityBulkFirstMessage(t, controller, resources.SessionID)
	var stopResponse map[string]any
	controller.requestWS(t, "session.stop", map[string]any{
		"session_id": resources.SessionID, "reason": "user", "force": true,
	}, &stopResponse)
	waitRemoteContinuityCondition(t, time.Minute, func() bool {
		state := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, resources.SessionID)
		return state != "RUNNING" && state != "STARTING"
	})
	stateBefore := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, resources.SessionID)
	controller.stop(t, syscall.SIGTERM)
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	time.Sleep(3 * time.Second)
	stateAfter := controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, resources.SessionID)
	require.Equal(t, stateBefore, stateAfter, "restart must not revive an explicitly stopped continuity agent")
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, resources.SessionID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, resources.TaskID))
	t.Logf("continuity explicit-stop provider=%s session=%s state=%s resurrected=false", spec.Name, resources.SessionID, stateAfter)
}

func runRemoteContinuityExplicitResumeScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)
	resources := createRemoteContinuityFixtureWithPrompt(t, controller, `e2e:message("before manual resume")`)
	sessionID := resources.SessionID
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
	var stopResponse map[string]any
	controller.requestWS(t, "session.stop", map[string]any{
		"task_id": resources.TaskID, "session_id": sessionID, "reason": "user",
	}, &stopResponse)
	require.Equal(t, true, stopResponse["success"])
	controller.stop(t, syscall.SIGTERM)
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
}

func runRemoteContinuityRestartNoDispatchScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	resources := createRemoteContinuityFixture(t, controller)
	waitRemoteContinuityBulkFirstMessage(t, controller, resources.SessionID)
	executionID := controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID)
	stoppedTask := createStoppedRemoteContinuityTask(t, controller, resources)
	queuedTask := controller.createProtectedQueuedTask(t, resources)
	controller.requireProtectedQueueRetained(t, queuedTask)
	var queuedStatus map[string]any
	controller.requestWS(t, "task.session.status", map[string]any{
		"task_id": queuedTask.TaskID, "session_id": queuedTask.SessionID,
	}, &queuedStatus)
	require.Equal(t, false, queuedStatus["auto_resume_allowed"])
	require.Equal(t, "launch_queued", queuedStatus["auto_resume_blocked_reason"])

	before := controller.readRuntimeCounters(t)
	require.Equal(t, 3, before.Sessions, "live, stopped and protected-queue sessions")
	require.Equal(t, 1, before.QueuedMessages)
	require.Equal(t, 1, before.AutoRunDisabled)
	controller.stop(t, syscall.SIGKILL)
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	time.Sleep(5 * time.Second)

	afterRestart := controller.readRuntimeCounters(t)
	require.Equal(t, before, afterRestart, "restart must not start, resume or dispatch any recorded work")
	controller.requireProtectedQueueRetained(t, queuedTask)
	require.Equal(t, executionID, controller.queryString(t, `SELECT agent_execution_id FROM executors_running WHERE session_id = ?`, resources.SessionID),
		"restart must preserve the live execution identity")
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, resources.SessionID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM agent_delivery_submissions WHERE session_id = ?`, resources.SessionID))
	require.Equal(t, "COMPLETED", controller.queryString(t, `SELECT state FROM task_sessions WHERE id = ?`, stoppedTask.SessionID))
	require.Equal(t, 0, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ?`, stoppedTask.SessionID))

	for _, autoStart := range []bool{false, true} {
		var liveEnsure map[string]any
		controller.requestWS(t, "session.ensure", map[string]any{
			"task_id": resources.TaskID, "auto_start": autoStart, "activation_source": "session_open",
		}, &liveEnsure)
		require.Equal(t, resources.SessionID, liveEnsure["session_id"])
		require.Equal(t, false, liveEnsure["newly_created"])

		var stoppedEnsure map[string]any
		controller.requestWS(t, "session.ensure", map[string]any{
			"task_id": stoppedTask.TaskID, "auto_start": autoStart, "activation_source": "session_open",
		}, &stoppedEnsure)
		require.Equal(t, stoppedTask.SessionID, stoppedEnsure["session_id"])
		require.Equal(t, false, stoppedEnsure["newly_created"])

		var queuedEnsure map[string]any
		controller.requestWS(t, "session.ensure", map[string]any{
			"task_id": queuedTask.TaskID, "auto_start": autoStart, "activation_source": "session_open",
		}, &queuedEnsure)
		require.Equal(t, queuedTask.SessionID, queuedEnsure["session_id"])
		require.Equal(t, false, queuedEnsure["newly_created"])
		require.Equal(t, "existing_queued", queuedEnsure["source"], "passive queue response: %+v", queuedEnsure)
		require.Equal(t, "queued", queuedEnsure["activation_disposition"])
		require.Equal(t, "session_capacity", queuedEnsure["activation_reason"])
	}

	var queuedLaunch map[string]any
	controller.requestWS(t, "session.launch", map[string]any{
		"task_id": queuedTask.TaskID, "session_id": queuedTask.SessionID,
		"intent": "resume", "activation_source": "session_open",
	}, &queuedLaunch)
	require.Equal(t, "queued", queuedLaunch["activation_disposition"])
	require.Equal(t, "launch_queued", queuedLaunch["activation_reason"])
	require.Equal(t, queuedTask.SessionID, controller.queryString(t, `SELECT id FROM task_sessions WHERE task_id = ?`, queuedTask.TaskID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_sessions WHERE task_id = ?`, queuedTask.TaskID))
	require.Equal(t, 0, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ?`, queuedTask.SessionID))
	controller.requireProtectedQueueRetained(t, queuedTask)

	afterOpen := controller.readRuntimeCounters(t)
	require.Equal(t, before, afterOpen, "opening live, stopped and protected-queued tasks must not start, resume or dispatch work")
	t.Logf("continuity restart-no-dispatch provider=%s live_session=%s stopped_session=%s queued_session=%s "+
		"sessions_before=%d sessions_after_restart=%d sessions_after_open=%d "+
		"execution_rows_before=%d execution_rows_after_restart=%d execution_rows_after_open=%d "+
		"active_executions_before=%d active_executions_after_restart=%d active_executions_after_open=%d "+
		"user_prompts_before=%d user_prompts_after=%d delivery_submissions_before=%d delivery_submissions_after=%d "+
		"queued_messages_before=%d queued_messages_after=%d auto_run_disabled_before=%d auto_run_disabled_after=%d "+
		"restart_session_delta=%d open_session_delta=%d execution_row_delta=%d active_execution_delta=%d "+
		"user_prompt_delta=%d delivery_submission_delta=%d queued_message_delta=%d protected_queue_retained=true",
		spec.Name, resources.SessionID, stoppedTask.SessionID, queuedTask.SessionID,
		before.Sessions, afterRestart.Sessions, afterOpen.Sessions,
		before.ExecutorRows, afterRestart.ExecutorRows, afterOpen.ExecutorRows,
		before.ActiveExecutions, afterRestart.ActiveExecutions, afterOpen.ActiveExecutions,
		before.UserPrompts, afterOpen.UserPrompts,
		before.DeliverySubmissions, afterOpen.DeliverySubmissions,
		before.QueuedMessages, afterOpen.QueuedMessages,
		before.AutoRunDisabled, afterOpen.AutoRunDisabled,
		afterRestart.Sessions-before.Sessions, afterOpen.Sessions-before.Sessions,
		afterOpen.ExecutorRows-before.ExecutorRows, afterOpen.ActiveExecutions-before.ActiveExecutions,
		afterOpen.UserPrompts-before.UserPrompts, afterOpen.DeliverySubmissions-before.DeliverySubmissions,
		afterOpen.QueuedMessages-before.QueuedMessages)
}

type remoteContinuityStoppedTask struct {
	TaskID    string
	SessionID string
}

func createStoppedRemoteContinuityTask(
	t *testing.T,
	controller *remoteContinuityController,
	resources remoteContinuityFixtureResources,
) remoteContinuityStoppedTask {
	t.Helper()
	var task struct {
		ID string `json:"id"`
	}
	controller.requestJSON(t, http.MethodPost, "/api/v1/tasks", map[string]any{
		"workspace_id": resources.WorkspaceID, "workflow_id": resources.WorkflowID,
		"workflow_step_id": resources.StepID, "title": "Stopped continuity " + controller.Harness.Prefix,
		"description": "", "start_agent": false, "agent_profile_id": resources.AgentID,
		"executor_id": resources.ExecutorID, "executor_profile_id": resources.ProfileID,
	}, &task)
	require.NotEmpty(t, task.ID)
	var session struct {
		SessionID string `json:"session_id"`
	}
	controller.requestJSON(t, http.MethodPost, "/api/v1/_test/task-sessions", map[string]any{
		"task_id": task.ID, "state": "COMPLETED", "agent_profile_id": resources.AgentID,
		"completed_at": time.Now().UTC().Format(time.RFC3339Nano),
	}, &session)
	require.NotEmpty(t, session.SessionID)
	return remoteContinuityStoppedTask{TaskID: task.ID, SessionID: session.SessionID}
}

func runRemoteContinuityOvernightScenario(t *testing.T, spec remoteContinuityProviderSpec) {
	t.Helper()
	if strings.TrimSpace(os.Getenv("KANDEV_REMOTE_CONTINUITY_RUN_OVERNIGHT")) != "1" {
		t.Fatalf("prerequisite missing for overnight continuity case: set KANDEV_REMOTE_CONTINUITY_RUN_OVERNIGHT=1")
	}
	duration := 8 * time.Hour
	if raw := strings.TrimSpace(os.Getenv("KANDEV_REMOTE_CONTINUITY_OVERNIGHT_DURATION")); raw != "" {
		parsed, err := time.ParseDuration(raw)
		require.NoError(t, err, "KANDEV_REMOTE_CONTINUITY_OVERNIGHT_DURATION must be a Go duration")
		duration = parsed
	}
	if duration < 8*time.Hour {
		t.Fatalf("prerequisite invalid: overnight continuity run must last at least 8h, got %s", duration)
	}
	cfg := requireRemoteContinuityHarness(t, spec)
	root := t.TempDir()
	registerRemoteContinuityCleanup(t, cfg)
	controller := newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	long := createRemoteContinuityFixtureWithPrompt(t, controller, "/sleep 28801")
	waitRemoteContinuitySubmission(t, controller, long.SessionID)
	short := createRemoteContinuityFixtureWithPrompt(t, controller, "/e2e:simple-message")
	waitRemoteContinuityCompletionMessage(t, controller, short.SessionID)
	controller.stop(t, syscall.SIGTERM)
	t.Logf("continuity overnight offline wait started provider=%s duration=%s started_at=%s", spec.Name, duration, time.Now().UTC().Format(time.RFC3339Nano))
	time.Sleep(duration)
	t.Logf("continuity overnight offline wait finished provider=%s ended_at=%s", spec.Name, time.Now().UTC().Format(time.RFC3339Nano))
	controller = newRemoteContinuityController(t, cfg, root)
	controller.start(t)

	waitRemoteContinuityCompletionMessage(t, controller, short.SessionID)
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, long.SessionID))
	require.Equal(t, 1, controller.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND author_type = 'user'`, short.SessionID))
	summary := waitRemoteContinuityOvernightSummary(t, controller, long.SessionID)
	require.Equal(t, "paused", summary["turn_disposition"], "an outage beyond the offline budget must project a paused turn")
	require.Equal(t, 1, controller.queryInt(t,
		`SELECT COUNT(*) FROM task_session_messages WHERE task_session_id = ? AND type = 'status'
		 AND json_extract(metadata, '$.kind') = 'paused_offline_budget'`, long.SessionID),
		"the budget-limited turn must persist exactly one paused offline-budget status record")
	t.Logf("continuity overnight evidence provider=%s long_session=%s long_turn=%v paused_status_records=1 short_session=%s completed=true resend=false",
		spec.Name, long.SessionID, summary["turn_disposition"], short.SessionID)
}

func waitRemoteContinuitySubmission(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		return controller.queryInt(t, `SELECT COUNT(*) FROM agent_delivery_submissions WHERE session_id = ?`, sessionID) == 1
	})
}

func waitRemoteContinuityCompletionMessage(t *testing.T, controller *remoteContinuityController, sessionID string) {
	t.Helper()
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		for _, event := range controller.readEvents(t, sessionID) {
			if strings.Contains(event.Content, "simple mock response") {
				return true
			}
		}
		return false
	})
}

func waitRemoteContinuityOvernightSummary(t *testing.T, controller *remoteContinuityController, sessionID string) map[string]any {
	t.Helper()
	var summary map[string]any
	waitRemoteContinuityCondition(t, 2*time.Minute, func() bool {
		summary = controller.readSessionSummary(t, sessionID)
		return summary != nil && summary["turn_disposition"] == "paused"
	})
	return summary
}
