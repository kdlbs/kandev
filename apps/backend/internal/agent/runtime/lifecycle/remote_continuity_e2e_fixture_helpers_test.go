//go:build sprites_e2e || remote_continuity_e2e

package lifecycle

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
)

const (
	remoteContinuityTrackedBaselineContent = "tracked baseline content from continuity fixture\n"
	remoteContinuityQueuePromptContent     = "Protected queued workflow prompt"
)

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
	DeferredLaunch  map[string]interface{}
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
	deferral := models.CeilingDeferral{
		Kind: models.CeilingLaunchStartCreated,
		Payload: map[string]interface{}{
			"session_id":             session.SessionID,
			"agent_profile_id":       resources.AgentID,
			"workflow_step_id":       resources.StepID,
			"prompt":                 remoteContinuityQueuePromptContent,
			"auto_start":             true,
			"required_session_state": string(models.TaskSessionStateCreated),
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
	c.execSQL(t,
		`UPDATE task_sessions SET executor_id = ?, executor_profile_id = ?, execution_profile_id = ? WHERE id = ?`,
		resources.ExecutorID, resources.ProfileID, resources.ProfileID, session.SessionID)
	c.execSQL(t, `UPDATE tasks SET metadata = json_set(CASE
		WHEN metadata IS NULL OR metadata = '' OR metadata = 'null' THEN '{}' ELSE metadata END,
		'$.deferred_launch', json(?)), updated_at = ? WHERE id = ?`,
		string(encodedRecord), time.Now().UTC().Format(time.RFC3339Nano), task.ID)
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
		DeferredLaunch:  record,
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
	require.True(t, models.HasCeilingDeferredIntent(&models.Task{ID: queued.TaskID, Metadata: decoded}),
		"protected deferred launch ownership must remain durable")
}
