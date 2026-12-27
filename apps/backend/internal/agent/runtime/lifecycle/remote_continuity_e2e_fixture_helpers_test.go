//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	remoteContinuityTrackedBaselineContent = "tracked baseline content from continuity fixture\n"
	remoteContinuityQueuePromptContent     = "Protected queued workflow prompt"
)

func remoteContinuitySpritesPrepareScript(ownerMarker string, gateBulkOutput bool) string {
	wrapper := remoteContinuitySpritesMockAgentWrapper(gateBulkOutput)
	script := `#!/bin/bash
set -euo pipefail
mkdir -p /workspace
cd /workspace
git init -q -b main
git config user.email "continuity@example.test"
git config user.name "Continuity Fixture"
git config --global --add safe.directory /workspace
cat > __TRACKED_NAME__ <<'CONTINUITY_BASELINE'
tracked baseline content from continuity fixture
CONTINUITY_BASELINE
git add -- __TRACKED_NAME__
git commit -q -m "continuity baseline"
cat > __TRACKED_NAME__ <<'CONTINUITY_DIRTY'
tracked dirty content from continuity fixture
CONTINUITY_DIRTY
cat > __UNTRACKED_NAME__ <<'CONTINUITY_UNTRACKED'
untracked dirty content from continuity fixture
CONTINUITY_UNTRACKED
wrapper=$(mktemp)
cat > "$wrapper" <<'CONTINUITY_AGENT_WRAPPER'
__AGENT_WRAPPER__
CONTINUITY_AGENT_WRAPPER
if [ "$(id -u)" -eq 0 ]; then
  install -m 0755 "$wrapper" /usr/local/bin/mock-agent
else
  sudo -n install -m 0755 "$wrapper" /usr/local/bin/mock-agent
fi
rm -f "$wrapper"
printf '%s\n' '__OWNER_PREFIX__' > __OWNER_MARKER__
{{kandev.agentctl.install}}
{{kandev.agentctl.start}}
`
	return strings.NewReplacer(
		"__TRACKED_NAME__", remoteContinuityDirtyTrackedName,
		"__UNTRACKED_NAME__", remoteContinuityDirtyUntrackedName,
		"__AGENT_WRAPPER__", wrapper,
		"__OWNER_PREFIX__", ownerMarker,
		"__OWNER_MARKER__", remoteContinuitySpriteOwnerMarkerPath,
	).Replace(script)
}

func remoteContinuitySpritesMockAgentWrapper(gateBulkOutput bool) string {
	gateCode := ""
	if gateBulkOutput {
		gateCode = fmt.Sprintf(`        if b"Bulk message 1 of %d:" in line:
            wait_for_release(%q)
        elif b"Bulk message 2 of %d:" in line:
            wait_for_release(%q)
`, remoteContinuityBulkMessageCount, remoteContinuitySpriteReleaseFirstPath,
			remoteContinuityBulkMessageCount, remoteContinuitySpriteReleaseSecondPath)
	}
	return fmt.Sprintf(`#!/usr/bin/env python3
import os
import subprocess
import sys
import time

agent = %q
ready = %q
log_path = %q
wait_seconds = %d

def wait_for_release(path):
    deadline = time.monotonic() + wait_seconds
    while not os.path.exists(path):
        if time.monotonic() >= deadline:
            print("continuity fixture timed out waiting for " + path, file=sys.stderr)
            raise SystemExit(124)
        time.sleep(0.05)

deadline = time.monotonic() + wait_seconds
while not os.path.exists(ready):
    if time.monotonic() >= deadline:
        print("continuity fixture timed out waiting for mock-agent upload", file=sys.stderr)
        raise SystemExit(124)
    time.sleep(0.05)
if not os.access(agent, os.X_OK):
    print("continuity mock-agent upload is not executable", file=sys.stderr)
    raise SystemExit(126)

process = subprocess.Popen(
    [agent, *sys.argv[1:]], stdin=sys.stdin.buffer, stdout=subprocess.PIPE,
    stderr=sys.stderr.buffer,
)
with open(log_path, "ab", buffering=0) as observed:
    for line in process.stdout:
        observed.write(line)
        sys.stdout.buffer.write(line)
        sys.stdout.buffer.flush()
%sreturn_code = process.wait()
raise SystemExit(return_code)
`, remoteContinuitySpriteAgentPath, remoteContinuitySpriteAgentReadyPath,
		remoteContinuitySpriteAgentLogPath, remoteContinuitySpriteAgentWaitSeconds, gateCode)
}

func uploadRemoteContinuitySpritesMockAgent(
	ctx context.Context,
	client *sprites.Client,
	cfg *remoteContinuityHarnessConfig,
	spriteName string,
	ownerMarker string,
) error {
	binary, err := os.ReadFile(cfg.MockAgentBinary)
	if err != nil {
		return fmt.Errorf("read Sprite mock-agent binary: %w", err)
	}
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, spriteName, defaultSpritesAPIBaseURL)
	if err != nil {
		return fmt.Errorf("read Sprite backend identity: %w", err)
	}
	sprite := client.Sprite(spriteName)
	if err := waitForRemoteContinuitySpritesOwnerMarker(ctx, cfg.SpritesToken, sprite, backend, ownerMarker); err != nil {
		return err
	}
	uploader := &SpritesExecutor{}
	if err := uploader.writeFileWithRetry(ctx, cfg.SpritesToken, sprite, backend, "/usr/local/libexec", remoteContinuitySpriteAgentPath, binary, 0o755); err != nil {
		return fmt.Errorf("upload Sprite mock-agent binary: %w", err)
	}
	if err := uploader.writeFileWithRetry(ctx, cfg.SpritesToken, sprite, backend, "/tmp", remoteContinuitySpriteAgentReadyPath, []byte("ready\n"), 0o644); err != nil {
		return fmt.Errorf("release Sprite mock-agent wrapper: %w", err)
	}
	return nil
}

func stopRemoteContinuitySpritesAgentctl(t *testing.T, cfg *remoteContinuityHarnessConfig, resources remoteContinuityFixtureResources) {
	t.Helper()
	if cfg == nil || !cfg.Spec.Sprites || resources.SpriteName == "" || resources.SpriteOwnerMarker == "" {
		t.Fatal("refusing to stop a Sprite controller without a fixture-owned Sprite")
	}
	ctx, cancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, resources.SpriteName, defaultSpritesAPIBaseURL)
	require.NoError(t, err, "read Sprite backend identity before controller-loss fixture")
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	sprite := client.Sprite(resources.SpriteName)
	require.NoError(t, waitForRemoteContinuitySpritesOwnerMarker(
		ctx, cfg.SpritesToken, sprite, backend, resources.SpriteOwnerMarker,
	), "verify fixture ownership before stopping the managed controller")
	output, err := (&SpritesExecutor{}).runSpriteCommandOutput(
		ctx, cfg.SpritesToken, sprite, backend,
		"python3", "-c", remoteContinuitySpritesAgentctlKillScript(spritesAgentctlPort),
	)
	require.NoError(t, err, "stop the exact managed agentctl process on the fixture-owned Sprite")
	require.Equal(t, "managed agentctl stopped\n", string(output))
	t.Logf("continuity stopped managed controller provider=Sprites sprite=%s", resources.SpriteName)
}

func remoteContinuitySpritesAgentctlKillScript(port int) string {
	return fmt.Sprintf(`import os, signal, sys, time

expected = ["--port", "%d", "--workdir", "/workspace"]
matches = []
for process_id in os.listdir("/proc"):
    if not process_id.isdigit():
        continue
    try:
        with open("/proc/" + process_id + "/cmdline", "rb") as process_file:
            argv = [part.decode("utf-8", "strict") for part in process_file.read().split(b"\0") if part]
    except FileNotFoundError:
        continue
    except (OSError, UnicodeDecodeError):
        print("refusing controller-loss injection because process ownership is unknown", file=sys.stderr)
        sys.exit(80)
    if argv and os.path.basename(argv[0]) == "agentctl" and argv[1:] == expected:
        matches.append(int(process_id))

if len(matches) != 1:
    print("refusing controller-loss injection without one exact managed controller", file=sys.stderr)
    sys.exit(81)

process_id = matches[0]
os.kill(process_id, signal.SIGKILL)
deadline = time.monotonic() + 10
while time.monotonic() < deadline:
    if not os.path.exists("/proc/" + str(process_id)):
        print("managed agentctl stopped")
        sys.exit(0)
    time.sleep(0.05)
print("managed agentctl remained after stop request", file=sys.stderr)
sys.exit(82)
`, port)
}

func waitForRemoteContinuitySpritesOwnerMarker(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	want string,
) error {
	deadline := time.NewTimer(remoteContinuitySpriteOwnerMarkerTimeout)
	defer deadline.Stop()
	interval := time.NewTicker(250 * time.Millisecond)
	defer interval.Stop()
	for {
		marker, err := readRemoteContinuitySpritesFile(ctx, token, sprite, backend, "/tmp", remoteContinuitySpriteOwnerMarkerPath)
		if err == nil {
			if strings.TrimSpace(string(marker)) != want {
				return fmt.Errorf("sprite ownership marker did not match the launched fixture")
			}
			return nil
		}
		if !isSpritesNotFound(err) {
			return fmt.Errorf("read Sprite ownership marker: %w", err)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("wait for Sprite ownership marker: %w", ctx.Err())
		case <-deadline.C:
			return fmt.Errorf("timed out waiting for Sprite ownership marker")
		case <-interval.C:
		}
	}
}

func readRemoteContinuitySpritesFile(
	ctx context.Context,
	token string,
	sprite *sprites.Sprite,
	backend spriteBackend,
	allowedRoot string,
	path string,
) ([]byte, error) {
	return (&SpritesExecutor{}).readSpriteFile(ctx, token, sprite, backend, allowedRoot, path)
}

func remoteContinuitySpritesBulkOutputCount(t *testing.T, cfg *remoteContinuityHarnessConfig, spriteName string) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, spriteName, defaultSpritesAPIBaseURL)
	require.NoError(t, err, "read Sprite backend identity")
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	data, err := readRemoteContinuitySpritesFile(ctx, cfg.SpritesToken, client.Sprite(spriteName), backend, "/tmp", remoteContinuitySpriteAgentLogPath)
	require.NoError(t, err, "read independent Sprite mock-agent output")
	return strings.Count(string(data), "Bulk message ")
}

func releaseRemoteContinuitySpritesGate(t *testing.T, cfg *remoteContinuityHarnessConfig, spriteName, gatePath string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), remoteContinuityRequestTimeout)
	defer cancel()
	backend, err := readSpriteBackend(ctx, cfg.SpritesToken, spriteName, defaultSpritesAPIBaseURL)
	require.NoError(t, err, "read Sprite backend identity")
	client := sprites.New(cfg.SpritesToken, sprites.WithDisableControl())
	root := "/tmp"
	require.NoError(t, (&SpritesExecutor{}).writeFileWithRetry(ctx, cfg.SpritesToken, client.Sprite(spriteName), backend, root, gatePath, []byte("released\n"), 0o644),
		"release independent Sprite mock-agent output gate")
}

type remoteContinuityRuntimeCounters struct {
	Sessions            int
	ExecutorRows        int
	ActiveExecutions    int
	UserPrompts         int
	DeliverySubmissions int
	QueuedMessages      int
	AutoRunDisabled     int
}

type remoteContinuityProtectedQueue struct {
	TaskID          string
	SessionID       string
	QueuedMessageID string
}

func (c *remoteContinuityController) execSQL(t *testing.T, query string, args ...any) {
	t.Helper()
	connection, err := db.OpenSQLite(c.DBPath)
	require.NoError(t, err)
	defer func() { _ = connection.Close() }()
	_, err = connection.Exec(query, args...)
	require.NoError(t, err, "execute fixture SQL: %s", query)
}

func (c *remoteContinuityController) readRuntimeCounters(t *testing.T) remoteContinuityRuntimeCounters {
	t.Helper()
	return remoteContinuityRuntimeCounters{
		Sessions:            c.queryInt(t, `SELECT COUNT(*) FROM task_sessions`),
		ExecutorRows:        c.queryInt(t, `SELECT COUNT(*) FROM executors_running`),
		ActiveExecutions:    c.queryInt(t, `SELECT COUNT(*) FROM executors_running WHERE status IN ('starting', 'running', 'ready')`),
		UserPrompts:         c.queryInt(t, `SELECT COUNT(*) FROM task_session_messages WHERE author_type = 'user'`),
		DeliverySubmissions: c.queryInt(t, `SELECT COUNT(*) FROM agent_delivery_submissions`),
		QueuedMessages:      c.queryInt(t, `SELECT COUNT(*) FROM queued_messages`),
		AutoRunDisabled:     c.queryInt(t, `SELECT COUNT(*) FROM queue_session_state WHERE auto_run = 0`),
	}
}

func (c *remoteContinuityController) sendRequest(
	t *testing.T,
	socket *websocket.Conn,
	id, action string,
	payload any,
) {
	t.Helper()
	require.NoError(t, socket.WriteJSON(map[string]any{
		"id": id, "type": "request", "action": action, "payload": payload,
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
	}))
}

func (c *remoteContinuityController) dialWS(t *testing.T) *websocket.Conn {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: remoteContinuityRequestTimeout}
	header := http.Header{"Origin": []string{c.BaseURL}}
	socket, _, err := dialer.Dial("ws"+strings.TrimPrefix(c.BaseURL, "http")+"/ws", header)
	require.NoError(t, err)
	return socket
}

func (c *remoteContinuityController) subscribeSessionWS(t *testing.T, socket *websocket.Conn, sessionID string) {
	t.Helper()
	id := fmt.Sprintf("continuity-subscribe-%d", time.Now().UnixNano())
	c.sendRequest(t, socket, id, "session.subscribe", map[string]any{"session_id": sessionID})
	deadline := time.Now().Add(remoteContinuityRequestTimeout)
	for {
		require.NoError(t, socket.SetReadDeadline(deadline))
		var message struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Action  string          `json:"action"`
			Payload json.RawMessage `json:"payload"`
		}
		require.NoError(t, socket.ReadJSON(&message))
		if message.ID != id {
			continue
		}
		if message.Type == "error" {
			t.Fatalf("continuity WS session.subscribe failed: %s", message.Payload)
		}
		return
	}
}

func (c *remoteContinuityController) runShellCommandWS(
	t *testing.T,
	sessionID, command string,
) (string, int) {
	t.Helper()
	socket := c.dialWS(t)
	defer func() { _ = socket.Close() }()
	c.subscribeSessionWS(t, socket, sessionID)

	nonce := fmt.Sprintf("%d", time.Now().UnixNano())
	startMarker := "__KANDEV_CONTINUITY_START_" + nonce + "__"
	endMarker := "__KANDEV_CONTINUITY_END_" + nonce + "__"
	input := "printf '%s\\n' \"__KANDEV_\"\"CONTINUITY_START_" + nonce + "__\"; ( " + command +
		" ); __kandev_continuity_rc=$?; printf '%s\\n' \"__KANDEV_\"\"CONTINUITY_END_" + nonce +
		"__:$__kandev_continuity_rc\"\n"

	requestID := "continuity-shell-" + nonce
	c.sendRequest(t, socket, requestID, "shell.input", map[string]any{
		"session_id": sessionID, "data": input,
	})
	var output strings.Builder
	acknowledged := false
	deadline := time.Now().Add(2 * time.Minute)
	for !acknowledged || !strings.Contains(output.String(), endMarker+":") {
		remaining := time.Until(deadline)
		require.Positive(t, remaining, "continuity shell command timed out: %s\noutput=%s\n%s",
			command, output.String(), c.logTail(40))
		require.NoError(t, socket.SetReadDeadline(time.Now().Add(remaining)))
		var message struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Action  string          `json:"action"`
			Payload json.RawMessage `json:"payload"`
		}
		require.NoError(t, socket.ReadJSON(&message))
		if message.ID == requestID {
			if message.Type == "error" {
				t.Fatalf("continuity shell.input failed for %q: %s", command, message.Payload)
			}
			acknowledged = true
			continue
		}
		if message.Type != "notification" || message.Action != "session.shell.output" {
			continue
		}
		var payload struct {
			SessionID string `json:"session_id"`
			Type      string `json:"type"`
			Data      string `json:"data"`
		}
		if json.Unmarshal(message.Payload, &payload) != nil || payload.SessionID != sessionID || payload.Type != "output" {
			continue
		}
		output.WriteString(payload.Data)
	}
	normalized := strings.ReplaceAll(output.String(), "\r\n", "\n")
	startIndex := strings.LastIndex(normalized, startMarker+"\n")
	require.GreaterOrEqual(t, startIndex, 0, "continuity shell command start marker missing for %q: %q", command, normalized)
	body := normalized[startIndex+len(startMarker)+1:]
	endIndex := strings.Index(body, endMarker+":")
	require.GreaterOrEqual(t, endIndex, 0, "continuity shell command end marker missing for %q: %q", command, body)
	commandOutput := body[:endIndex]
	rcField := body[endIndex+len(endMarker)+1:]
	if lineEnd := strings.Index(rcField, "\n"); lineEnd >= 0 {
		rcField = rcField[:lineEnd]
	}
	rc, err := strconv.Atoi(strings.TrimSpace(rcField))
	require.NoError(t, err, "parse continuity shell exit code from %q", rcField)
	return commandOutput, rc
}

func (c *remoteContinuityController) requireShellSuccess(
	t *testing.T,
	sessionID, command string,
) string {
	t.Helper()
	output, rc := c.runShellCommandWS(t, sessionID, command)
	require.Zero(t, rc, "continuity shell command %q failed with exit code %d: %s", command, rc, output)
	return output
}

func (c *remoteContinuityController) prepareDirtyGitWorkspace(t *testing.T, sessionID string) {
	t.Helper()
	c.requireShellSuccess(t, sessionID,
		`git init -q && git config user.email "continuity@example.test" && git config user.name "Continuity Fixture"`)
	var createResponse map[string]any
	c.requestWS(t, "workspace.file.create", map[string]any{
		"session_id": sessionID, "path": remoteContinuityDirtyTrackedName,
	}, &createResponse)
	writeRemoteContinuityFile(t, c, sessionID, remoteContinuityDirtyTrackedName, remoteContinuityTrackedBaselineContent)
	c.requireShellSuccess(t, sessionID, "git add -- "+remoteContinuityDirtyTrackedName)
	c.requireShellSuccess(t, sessionID, `git commit -q -m "continuity baseline"`)
	c.requireShellSuccess(t, sessionID, "git ls-files --error-unmatch "+remoteContinuityDirtyTrackedName)
	clean := c.requireShellSuccess(t, sessionID, "git status --porcelain --untracked-files=all")
	require.Empty(t, strings.TrimSpace(clean), "dirty-file fixture baseline must start from a clean tracked tree")

	writeRemoteContinuityFile(t, c, sessionID, remoteContinuityDirtyTrackedName, remoteContinuityDirtyTrackedContent)
	c.requestWS(t, "workspace.file.create", map[string]any{
		"session_id": sessionID, "path": remoteContinuityDirtyUntrackedName,
	}, &createResponse)
	writeRemoteContinuityFile(t, c, sessionID, remoteContinuityDirtyUntrackedName, remoteContinuityDirtyUntrackedContent)
}

func (c *remoteContinuityController) requireDirtyGitStatus(t *testing.T, sessionID string) {
	t.Helper()
	output := c.requireShellSuccess(t, sessionID, "git status --porcelain --untracked-files=all")
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(output, "\r\n", "\n"), "\n"), "\n")
	require.ElementsMatch(t, []string{
		" M " + remoteContinuityDirtyTrackedName,
		"?? " + remoteContinuityDirtyUntrackedName,
	}, lines, "retained workspace must show one tracked modification and one untracked file")
}

func (c *remoteContinuityController) createProtectedQueuedTask(
	t *testing.T,
	resources remoteContinuityFixtureResources,
) remoteContinuityProtectedQueue {
	t.Helper()
	var task struct {
		ID string `json:"id"`
	}
	c.requestJSON(t, http.MethodPost, "/api/v1/tasks", map[string]any{
		"workspace_id": resources.WorkspaceID, "workflow_id": resources.WorkflowID,
		"workflow_step_id": resources.StepID, "title": "Protected queue " + c.Harness.Prefix,
		"description": "", "start_agent": false, "agent_profile_id": resources.AgentID,
		"executor_id": resources.ExecutorID, "executor_profile_id": resources.ProfileID,
	}, &task)
	require.NotEmpty(t, task.ID)
	var session struct {
		SessionID string `json:"session_id"`
	}
	c.requestJSON(t, http.MethodPost, "/api/v1/_test/task-sessions", map[string]any{
		"task_id": task.ID, "state": "WAITING_FOR_INPUT", "agent_profile_id": resources.AgentID,
	}, &session)
	require.NotEmpty(t, session.SessionID)

	incarnationID := c.queryString(t, `SELECT queue_incarnation_id FROM task_sessions WHERE id = ?`, session.SessionID)
	messageID := "protected-queued-" + c.Harness.Prefix + "-" + session.SessionID
	queuedAt := time.Now().UTC().Format(time.RFC3339Nano)
	route := c.protectedQueueRoute(t, task.ID, session.SessionID, resources.StepID)
	deferral := models.CeilingDeferral{
		Kind: models.CeilingLaunchStartCreated,
		Payload: map[string]interface{}{
			"session_id":             session.SessionID,
			"agent_profile_id":       resources.AgentID,
			"workflow_step_id":       resources.StepID,
			"prompt":                 remoteContinuityQueuePromptContent,
			"auto_start":             true,
			"required_session_state": string(models.TaskSessionStateCreated),
			models.CeilingLaunchEntryBindingKey: models.CeilingWorkflowEntryBinding{
				WorkflowID: resources.WorkflowID, DestinationStepID: route.DestinationStepID,
				RouteOperationID: route.OperationID, EntryIdentity: route.EntryIdentity,
				DestinationSessionID: route.DestinationID,
			},
		},
		Origin:          "automatic",
		ReasonCode:      "ceiling",
		QueuedAt:        time.Now().UTC(),
		Population:      1,
		PopulationKnown: true,
		Ceiling:         1,
	}
	record := models.CeilingRecordKeys(deferral)
	encodedRecord, err := json.Marshal(record)
	require.NoError(t, err)
	encodedRoute, err := json.Marshal(route)
	require.NoError(t, err)
	c.execSQL(t,
		`UPDATE task_sessions SET state = ?, executor_id = ?, executor_profile_id = ?, execution_profile_id = ? WHERE id = ?`,
		models.TaskSessionStateCreated, resources.ExecutorID, resources.ProfileID, resources.AgentID, session.SessionID)
	c.execSQL(t, `UPDATE tasks SET metadata = json_set(CASE
		WHEN metadata IS NULL OR metadata = '' OR metadata = 'null' THEN '{}' ELSE metadata END,
		'$.deferred_launch', json(?), '$.workflow_session_route', json(?)), updated_at = ? WHERE id = ?`,
		string(encodedRecord), string(encodedRoute), time.Now().UTC().Format(time.RFC3339Nano), task.ID)
	c.execSQL(t, `INSERT INTO queued_messages
		(id, session_id, task_id, position, content, model, plan_mode, attachments_json,
		 metadata_json, queued_at, queued_by)
		VALUES (?, ?, ?, 0, ?, '', 0, '[]', '{}', ?, 'workflow')`,
		messageID, session.SessionID, task.ID, remoteContinuityQueuePromptContent, queuedAt)
	c.execSQL(t, `INSERT INTO queue_session_state
		(session_id, session_incarnation_id, auto_run, next_position)
		VALUES (?, ?, 0, 1)
		ON CONFLICT(session_id) DO UPDATE SET
			session_incarnation_id = excluded.session_incarnation_id,
			auto_run = 0,
			next_position = excluded.next_position`,
		session.SessionID, incarnationID)
	return remoteContinuityProtectedQueue{
		TaskID:          task.ID,
		SessionID:       session.SessionID,
		QueuedMessageID: messageID,
	}
}

func (c *remoteContinuityController) protectedQueueRoute(t *testing.T, taskID, sessionID, stepID string) models.WorkflowSessionRoute {
	t.Helper()
	entryID := c.queryInt(t, `SELECT COALESCE(MAX(id), 0) FROM task_step_transitions WHERE task_id = ?`, taskID)
	var entryIdentity string
	if entryID > 0 {
		entryIdentity = fmt.Sprintf("entry:%020d", entryID)
	} else {
		createdAt := c.queryString(t, `SELECT created_at FROM tasks WHERE id = ?`, taskID)
		stamp, err := time.Parse(time.RFC3339Nano, createdAt)
		require.NoError(t, err)
		entryIdentity = "created:" + stamp.UTC().Format(time.RFC3339Nano)
	}
	return models.WorkflowSessionRoute{
		OperationID: "continuity-queue-" + taskID, DestinationStepID: stepID, EntryIdentity: entryIdentity,
		TargetKind: "new_session", DestinationID: sessionID, Phase: "committed",
	}
}

func (c *remoteContinuityController) requireProtectedQueueRetained(
	t *testing.T,
	queued remoteContinuityProtectedQueue,
) {
	t.Helper()
	require.Equal(t, 1, c.queryInt(t,
		`SELECT COUNT(*) FROM queued_messages WHERE id = ? AND session_id = ? AND task_id = ? AND queued_by = 'workflow'`,
		queued.QueuedMessageID, queued.SessionID, queued.TaskID),
		"protected queued message must remain owned by its workflow destination")
	require.Equal(t, 0, c.queryInt(t,
		`SELECT auto_run FROM queue_session_state WHERE session_id = ?`, queued.SessionID),
		"protected queue must keep auto-run disabled")
	metadata := c.queryString(t, `SELECT metadata FROM tasks WHERE id = ?`, queued.TaskID)
	var decoded map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(metadata), &decoded))
	stored, _ := decoded[models.MetaKeyDeferredLaunch].(map[string]interface{})
	deferral, err := models.ReadCeilingDeferral(stored)
	require.NoError(t, err, "protected deferred launch ownership must remain durable")
	require.True(t, models.CeilingDeferralTargetsSession(&models.Task{ID: queued.TaskID, Metadata: decoded}, deferral, queued.SessionID),
		"deferred launch must retain the original workflow route and session")
	var response struct {
		Session struct {
			ID string `json:"id"`
		} `json:"session"`
	}
	c.requestJSON(t, http.MethodGet, "/api/v1/task-sessions/"+queued.SessionID, nil, &response)
	require.Equal(t, queued.SessionID, response.Session.ID, "the queued session must resolve from the backend repository")
}
