package acpv2

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

const (
	debugScenarioEnv      = "KANDEV_ACP_V2_DEBUG_SCENARIO"
	debugLogDirEnv        = "KANDEV_ACP_V2_DEBUG_LOG_DIR"
	debugResultEnv        = "KANDEV_ACP_V2_DEBUG_RESULT"
	debugFlagEnv          = "KANDEV_DEBUG_AGENT_MESSAGES"
	debugLogEnv           = "KANDEV_DEBUG_LOG_DIR"
	debugMaxFileBytesEnv  = "KANDEV_DEBUG_ACP_MAX_FILE_BYTES"
	debugAgentID          = "claude-acp"
	debugOtherSession     = "other-session"
	debugRecoveredSession = "recovered-session"
	debugScenarioCapture  = "capture"
	debugScenarioDisabled = "isolation-disabled"
	debugScenarioBlocked  = "isolation-blocked"
)

type debugCaptureResult struct {
	Delivered []json.RawMessage            `json:"delivered"`
	Raw       map[string][]json.RawMessage `json:"raw"`
}

type debugIsolationResult struct {
	Delivered []json.RawMessage `json:"delivered"`
}

type debugRawLogEntry struct {
	Protocol string          `json:"protocol"`
	Agent    string          `json:"agent"`
	Event    string          `json:"event"`
	Data     json.RawMessage `json:"data"`
}

type debugNormalizedLogEntry struct {
	Event json.RawMessage `json:"event"`
}

// TestMain keeps v2 fixture frames out of the developer's real ACP log
// directory when their shell enables debug logging.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "kandev-acpv2-test-logs-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create isolated ACP v2 test log directory: %v\n", err)
		os.Exit(1)
	}
	shared.SetDebugLogDirForTest(dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

// @covers AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.1
// @covers AC-PLATFORM-ACP-DEBUG-LOG-RETENTION-003.2
func TestV2SessionDebugLogging(t *testing.T) {
	switch scenario := os.Getenv(debugScenarioEnv); scenario {
	case "":
		runV2SessionDebugLoggingCases(t)
	case debugScenarioCapture:
		runV2DebugCaptureChild(t)
	case debugScenarioDisabled:
		runV2DebugDisabledChild(t)
	case debugScenarioBlocked:
		runV2DebugBlockedChild(t)
	default:
		t.Fatalf("unknown debug logging scenario %q", scenario)
	}
}

func runV2SessionDebugLoggingCases(t *testing.T) {
	t.Helper()
	t.Run("capture", testV2DebugCapture)
	t.Run("isolation", func(t *testing.T) {
		root := t.TempDir()
		disabledLogs := filepath.Join(root, "disabled-logs")
		require.NoError(t, os.Mkdir(disabledLogs, 0o700))
		disabledResult := filepath.Join(root, "disabled-result.json")
		runV2DebugChild(t, debugScenarioDisabled, false, disabledLogs, disabledResult)
		t.Run("disabled", func(t *testing.T) {
			entries, err := os.ReadDir(disabledLogs)
			require.NoError(t, err)
			require.Empty(t, entries)
		})
		t.Run("storage failure", func(t *testing.T) {
			blockedLogs := filepath.Join(root, "blocked-logs")
			require.NoError(t, os.WriteFile(blockedLogs, []byte("regular file blocks log directory"), 0o600))
			blockedResult := filepath.Join(root, "blocked-result.json")
			runV2DebugChild(t, debugScenarioBlocked, true, blockedLogs, blockedResult)
			disabled := readV2DebugResult[debugIsolationResult](t, disabledResult)
			blocked := readV2DebugResult[debugIsolationResult](t, blockedResult)
			require.NotEmpty(t, disabled.Delivered)
			requireV2DebugEventsEqual(t, disabled.Delivered, blocked.Delivered)
			requireV2DebugRecoveredLogs(t, blockedLogs)
		})
	})
}

func testV2DebugCapture(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	logDir := filepath.Join(root, "logs")
	require.NoError(t, os.Mkdir(logDir, 0o700))
	resultPath := filepath.Join(root, "capture-result.json")
	runV2DebugChild(t, debugScenarioCapture, true, logDir, resultPath)
	result := readV2DebugResult[debugCaptureResult](t, resultPath)
	requireV2DebugCaptureFiles(t, logDir, result)
}

func runV2DebugChild(t *testing.T, scenario string, enabled bool, logDir, resultPath string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0],
		"-test.run=^TestV2SessionDebugLogging$", "-test.timeout=60s", "-test.v")
	flag := "false"
	if enabled {
		flag = "true"
	}
	cmd.Env = replaceEnv(os.Environ(), map[string]string{
		debugScenarioEnv:     scenario,
		debugLogDirEnv:       logDir,
		debugResultEnv:       resultPath,
		debugFlagEnv:         flag,
		debugLogEnv:          logDir,
		debugMaxFileBytesEnv: "8388608",
	})
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("debug scenario %s failed: %v\n%s", scenario, err, output)
	}
}

func replaceEnv(base []string, overrides map[string]string) []string {
	env := make([]string, 0, len(base)+len(overrides))
	for _, entry := range base {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := overrides[name]; !replaced {
			env = append(env, entry)
		}
	}
	for name, value := range overrides {
		env = append(env, name+"="+value)
	}
	return env
}

func configureV2DebugDirectory(t *testing.T) string {
	t.Helper()
	dir := os.Getenv(debugLogDirEnv)
	require.NotEmpty(t, dir)
	shared.SetDebugLogDirForTest(dir)
	return dir
}

func writeV2DebugResult[T any](t *testing.T, result T) {
	t.Helper()
	path := os.Getenv(debugResultEnv)
	require.NotEmpty(t, path)
	data, err := json.Marshal(result)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))
}

func readV2DebugResult[T any](t *testing.T, path string) T {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	var result T
	require.NoError(t, json.Unmarshal(data, &result))
	return result
}

func runV2DebugCaptureChild(t *testing.T) {
	t.Helper()
	_ = configureV2DebugDirectory(t)
	require.True(t, shared.ACPDebugEnabled())
	fixture := newWireFixture(t)
	fixture.initialize()
	raw := map[string][]json.RawMessage{}
	done := asyncCall(func() error { return fixture.adapter.LoadSession(fixture.ctx, fixtureSession, nil) })
	request := fixture.read("session/resume")
	require.Equal(t, fixtureSession, request.Params["sessionId"])
	require.Equal(t, map[string]any{"type": "start"}, request.Params["replayFrom"])
	recordV2DebugReplayUpdates(t, fixture, raw)
	fixture.reply(request, map[string]any{})
	require.NoError(t, fixture.wait(done))
	delivered := readV2DebugCommittedEvents(t, fixture)
	recordV2DebugLiveUpdates(t, fixture, raw)
	delivered = append(delivered, readV2DebugEvent(t, fixture, streams.EventTypeMessageChunk))
	shared.FlushACPLogs()
	writeV2DebugResult(t, debugCaptureResult{Delivered: delivered, Raw: raw})
}

func recordV2DebugReplayUpdates(t *testing.T, fixture *wireFixture, raw map[string][]json.RawMessage) {
	t.Helper()
	recordV2DebugChunk(fixture, raw, fixtureSession, "replayed-message", "persisted text")
	background := backgroundState(backgroundEntries("terminal", "child"), true)
	background["_meta"] = map[string]any{"fixture": "background"}
	recordV2DebugUpdate(fixture, raw, fixtureSession, background)
	recordV2DebugUpdate(fixture, raw, fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	recordV2DebugChunk(fixture, raw, fixtureSession, "staged-live", "live text")
	recordV2DebugUpdate(fixture, raw, fixtureSession, backgroundState(backgroundEntries("terminal"), true))
}

func recordV2DebugLiveUpdates(t *testing.T, fixture *wireFixture, raw map[string][]json.RawMessage) {
	t.Helper()
	recordV2DebugUpdate(fixture, raw, fixtureSession, map[string]any{
		"sessionUpdate": "future_update", "note": "preserve me",
	})
	recordV2DebugChunk(fixture, raw, debugOtherSession, "unrelated-id", "other text")
	recordV2DebugChunk(fixture, raw, fixtureSession, "after-commit", "after text")
}

func recordV2DebugUpdate(
	fixture *wireFixture, raw map[string][]json.RawMessage, session string, update map[string]any,
) {
	fixture.t.Helper()
	params := map[string]any{"sessionId": session, "update": update}
	expected, err := json.Marshal(params)
	require.NoError(fixture.t, err)
	raw[session] = append(raw[session], expected)
	fixture.send(map[string]any{"method": "session/update", "params": params})
}

func recordV2DebugChunk(fixture *wireFixture, raw map[string][]json.RawMessage, session, id, text string) {
	fixture.t.Helper()
	recordV2DebugUpdate(fixture, raw, session, map[string]any{
		"sessionUpdate": "agent_message_chunk", "messageId": id,
		"content": map[string]any{"type": "text", "text": text},
	})
}

func readV2DebugCommittedEvents(t *testing.T, fixture *wireFixture) []json.RawMessage {
	t.Helper()
	delivered := []json.RawMessage{
		readV2DebugEvent(t, fixture, streams.EventTypeSessionStatus),
		readV2DebugEvent(t, fixture, streams.EventTypeSessionModels),
		readV2DebugEvent(t, fixture, streams.EventTypeMessageChunk),
	}
	var live streams.AgentEvent
	require.NoError(t, json.Unmarshal(delivered[2], &live))
	require.Equal(t, "live text", live.Text)
	return delivered
}

func readV2DebugEvent(t *testing.T, fixture *wireFixture, kind string) json.RawMessage {
	t.Helper()
	event := fixture.event(kind)
	require.Equal(t, fixtureSession, event.SessionID)
	data, err := json.Marshal(event)
	require.NoError(t, err)
	return data
}

func runV2DebugDisabledChild(t *testing.T) {
	t.Helper()
	logDir := configureV2DebugDirectory(t)
	require.False(t, shared.ACPDebugEnabled())
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	delivered := runV2DebugIsolationUpdates(t, fixture, fixtureSession)
	require.Empty(t, shared.ACPRingTail(fixtureSession, 100))
	entries, err := os.ReadDir(logDir)
	require.NoError(t, err)
	require.Empty(t, entries)
	writeV2DebugResult(t, debugIsolationResult{Delivered: delivered})
}

func runV2DebugBlockedChild(t *testing.T) {
	t.Helper()
	logDir := configureV2DebugDirectory(t)
	require.True(t, shared.ACPDebugEnabled())
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	delivered := runV2DebugIsolationUpdates(t, fixture, fixtureSession)
	require.NoError(t, os.Remove(logDir))
	recovered := newWireFixture(t)
	recovered.initialize()
	recovered.newSession(debugRecoveredSession)
	recovered.chunk(debugRecoveredSession, "recovered-message", "recovered text")
	event := recovered.event(streams.EventTypeMessageChunk)
	require.Equal(t, "recovered text", event.Text)
	shared.FlushACPLogs()
	require.NotEmpty(t, shared.ACPRingTail(debugRecoveredSession, 100))
	writeV2DebugResult(t, debugIsolationResult{Delivered: delivered})
}

func runV2DebugIsolationUpdates(t *testing.T, fixture *wireFixture, session string) []json.RawMessage {
	t.Helper()
	var delivered []json.RawMessage
	fixture.chunk(session, "message-one", "first reply")
	first := fixture.event(streams.EventTypeMessageChunk)
	require.Equal(t, "first reply", first.Text)
	require.Equal(t, session, first.SessionID)
	delivered = append(delivered, marshalV2DebugEvent(t, first))
	fixture.update(session, backgroundState(backgroundEntries("terminal"), true))
	fixture.update(session, map[string]any{"sessionUpdate": "future_update", "note": "no event"})
	fixture.chunk(session, "message-two", "second reply")
	second := fixture.event(streams.EventTypeMessageChunk)
	require.Equal(t, "second reply", second.Text)
	require.Equal(t, session, second.SessionID)
	return append(delivered, marshalV2DebugEvent(t, second))
}

func marshalV2DebugEvent(t *testing.T, event streams.AgentEvent) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(event)
	require.NoError(t, err)
	return data
}

func requireV2DebugEventsEqual(t *testing.T, expected, actual []json.RawMessage) {
	t.Helper()
	require.Len(t, actual, len(expected))
	for i := range expected {
		require.JSONEq(t, string(expected[i]), string(actual[i]))
	}
}

func requireV2DebugCaptureFiles(t *testing.T, logDir string, result debugCaptureResult) {
	t.Helper()
	entries, err := os.ReadDir(logDir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	require.ElementsMatch(t, []string{
		"raw-acp-claude-acp-native-session.jsonl",
		"normalized-acp-claude-acp-native-session.jsonl",
		"raw-acp-claude-acp-other-session.jsonl",
	}, names)

	raw := readV2DebugJSONLines[debugRawLogEntry](t,
		filepath.Join(logDir, "raw-acp-claude-acp-native-session.jsonl"))
	requireV2DebugRawEntries(t, raw, result.Raw[fixtureSession])
	otherRaw := readV2DebugJSONLines[debugRawLogEntry](t,
		filepath.Join(logDir, "raw-acp-claude-acp-other-session.jsonl"))
	requireV2DebugRawEntries(t, otherRaw, result.Raw[debugOtherSession])

	normalized := readV2DebugJSONLines[debugNormalizedLogEntry](t,
		filepath.Join(logDir, "normalized-acp-claude-acp-native-session.jsonl"))
	require.NotEmpty(t, result.Delivered)
	require.Greater(t, len(result.Raw[fixtureSession]), len(result.Delivered))
	require.Len(t, normalized, len(result.Delivered))
	for i, entry := range normalized {
		require.JSONEq(t, string(result.Delivered[i]), string(entry.Event))
	}
}

func requireV2DebugRawEntries(t *testing.T, entries []debugRawLogEntry, expected []json.RawMessage) {
	t.Helper()
	require.NotEmpty(t, expected)
	require.Len(t, entries, len(expected))
	for i, entry := range entries {
		require.Equal(t, shared.ProtocolACP, entry.Protocol)
		require.Equal(t, debugAgentID, entry.Agent)
		require.Equal(t, "session_notification", entry.Event)
		require.JSONEq(t, string(expected[i]), string(entry.Data))
	}
}

func requireV2DebugRecoveredLogs(t *testing.T, logDir string) {
	t.Helper()
	entries, err := os.ReadDir(logDir)
	require.NoError(t, err)
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	require.ElementsMatch(t, []string{
		"raw-acp-claude-acp-recovered-session.jsonl",
		"normalized-acp-claude-acp-recovered-session.jsonl",
	}, names)

	raw := readV2DebugJSONLines[debugRawLogEntry](t,
		filepath.Join(logDir, "raw-acp-claude-acp-recovered-session.jsonl"))
	require.Len(t, raw, 1)
	require.Equal(t, shared.ProtocolACP, raw[0].Protocol)
	require.Equal(t, debugAgentID, raw[0].Agent)
	require.Equal(t, "session_notification", raw[0].Event)
	var payload struct {
		SessionID string `json:"sessionId"`
		Update    struct {
			SessionUpdate string `json:"sessionUpdate"`
		} `json:"update"`
	}
	require.NoError(t, json.Unmarshal(raw[0].Data, &payload))
	require.Equal(t, debugRecoveredSession, payload.SessionID)
	require.Equal(t, "agent_message_chunk", payload.Update.SessionUpdate)

	normalized := readV2DebugJSONLines[debugNormalizedLogEntry](t,
		filepath.Join(logDir, "normalized-acp-claude-acp-recovered-session.jsonl"))
	require.NotEmpty(t, normalized)
	var recovered streams.AgentEvent
	require.NoError(t, json.Unmarshal(normalized[len(normalized)-1].Event, &recovered))
	require.Equal(t, streams.EventTypeMessageChunk, recovered.Type)
	require.Equal(t, "recovered text", recovered.Text)
}

func readV2DebugJSONLines[T any](t *testing.T, path string) []T {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	entries := make([]T, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry T
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		entries = append(entries, entry)
	}
	return entries
}
