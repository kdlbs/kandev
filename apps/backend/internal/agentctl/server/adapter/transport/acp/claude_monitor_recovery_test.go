package acp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func TestClaudeMonitorRuntimeVersions(t *testing.T) {
	for bridge, native := range map[string]string{"0.118.1": "2.1.347", "0.119.0": "2.1.354"} {
		require.True(t, verifiedClaudeMonitorEvidenceBridge(claudeAgentID, claudeMonitorEvidenceBridgeName, bridge))
		line := strings.Replace(claudeMonitorFixtureLine(t), claudeNativeVersion, native, 1)
		_, ok := parseClaudeMonitorCompletionRecord(line, "native-session-1", "")
		require.True(t, ok)
		_, ok = parseClaudeMonitorCompletionRecord(line, "native-session-1", claudeNativeVersion)
		require.False(t, ok)
	}
	require.True(t, verifiedClaudeMonitorEvidenceBridge(claudeAgentID, claudeMonitorEvidenceBridgeName, verifiedClaudeTerminalBridgeFloorVersion))
	for _, v := range []string{"0.97.0", "0.106.9", "0.120.0-beta", "0.119", "invalid"} {
		require.False(t, verifiedClaudeMonitorEvidenceBridge(claudeAgentID, claudeMonitorEvidenceBridgeName, v))
	}
	require.False(t, verifiedClaudeMonitorEvidenceBridge(claudeAgentID, "other", "0.119.0"))
	for _, v := range []string{"2.1.322", "2.1.354-rc", "3.0", "invalid"} {
		require.False(t, isQualifiedClaudeNativeVersion(v))
	}
}

const monitorExpiryNotice = `<task-notification>
<task-id>b75jcgf5p</task-id>
<summary>Monitor event: "watch"</summary>
<event>[Monitor expired after 1m with 3 events delivered. Re-arm it if you still need the watch.]</event>
</task-notification>`

func TestClaudeMonitorExpiry(t *testing.T) {
	const session = "native-session-1"
	const notice = monitorExpiryNotice
	a := newClaudeMonitorTaskStopTestAdapter(t, claudeAgentID, session)
	registerClaudeMonitorTaskStopTestMonitor(t, a, session, "b75jcgf5p", "target")
	sibling := registerClaudeMonitorTaskStopTestMonitor(t, a, session, "other", "sibling")
	var record map[string]any
	require.NoError(t, json.Unmarshal([]byte(claudeMonitorFixtureLine(t)), &record))
	encode := func(body string) string {
		record["attachment"].(map[string]any)["prompt"] = "[SYSTEM NOTIFICATION - NOT USER INPUT]\n" + body
		data, err := json.Marshal(record)
		require.NoError(t, err)
		return string(data)
	}
	for _, bad := range []string{
		strings.Replace(notice, "[Monitor", "output [Monitor", 1),
		strings.Replace(notice, "<event>", "<tool-use-id>sibling</tool-use-id><event>", 1),
		strings.Replace(notice, "Monitor expired", "Monitor updated", 1),
		notice + notice,
	} {
		_, ok := parseClaudeMonitorCompletionRecord(encode(bad), session, "")
		require.False(t, ok)
	}
	line := encode(notice)
	for _, input := range []string{line, claudeMonitorUserRecordLine(t, line, "", "", time.Now())} {
		completion, ok := parseClaudeMonitorCompletionRecord(input, session, "")
		require.True(t, ok)
		a.registerClaudeMonitorCompletionForGeneration(session, a.nativeGeneration+1, completion)
		unknown := completion
		unknown.TaskID = "unknown"
		a.registerClaudeMonitorCompletion(session, unknown)
		require.Empty(t, a.pendingClaudeMonitorCompletions[session])
		if input == line {
			require.Empty(t, drainEvents(a))
		}
		a.registerClaudeMonitorCompletion(session, completion)
	}
	requireClaudeMonitorSettlementEvents(t, drainEvents(a), "b75jcgf5p", "target", streams.RunStateEnded)
	require.True(t, sibling.IsActiveMonitor())
}

func TestClaudeMonitorFollowup(t *testing.T) {
	const session = "native-session-1"
	config, work := t.TempDir(), t.TempDir()
	path := filepath.Join(config, claudeMonitorSessionPath(work, session))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	appendRecord := func(line string) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		require.NoError(t, err)
		_, err = f.WriteString(line + "\n")
		require.NoError(t, f.Close())
		require.NoError(t, err)
	}
	appendRecord(claudeMonitorUserRecordLine(t, claudeMonitorFixtureLine(t), "sibling", "two", time.Now().Add(time.Second)))
	a := newClaudeMonitorCompletionTestAdapter(t, config, work, session, true)
	a.endClaudeMonitorPrompt(session, a.beginClaudeMonitorPrompt(session))
	launch := func(tool string) {
		require.NotNil(t, a.convertToolCallUpdate(session, &acp.SessionUpdateToolCall{
			ToolCallId: acp.ToolCallId(tool), Title: monitorToolName, Kind: "other", Meta: monitorMeta(), RawInput: map[string]any{"command": "watch checks"},
		}))
	}
	finish := func(tool, status, output string) *AgentEvent {
		event := a.convertToolCallResultUpdate(session, &acp.SessionToolCallUpdate{
			ToolCallId: acp.ToolCallId(tool), Status: toolCallStatus(status), Meta: monitorMeta(), RawOutput: output,
		})
		require.NotNil(t, event)
		return event
	}
	launch("failed")
	finish("failed", "failed", "failed")
	require.Nil(t, a.claudeMonitorReaders[session])
	launch("one")
	launch("two")
	appendRecord(claudeMonitorUserRecordLine(t, claudeMonitorFixtureLine(t), "first", "one", time.Now().Add(time.Second)))
	registration := finish("one", "completed", "Monitor started (task first, timeout 60000ms).")
	a.mu.RLock()
	started := a.claudeMonitorReaders[session].started
	a.mu.RUnlock()
	require.False(t, started, "reader must wait for the registration to be queued")
	a.sendUpdate(*registration)
	queued := <-a.updatesCh
	require.Equal(t, toolStatusInProgress, queued.ToolStatus)
	require.Eventually(t, func() bool { return len(a.updatesCh) >= 2 }, time.Second, 10*time.Millisecond)
	requireClaudeMonitorSettlementEvents(t, drainEvents(a), "first", "one", streams.RunStateCompleted)
	a.sendUpdate(*finish("two", "completed", "Monitor started (task sibling, timeout 60000ms)."))
	<-a.updatesCh
	var record map[string]any
	require.NoError(t, json.Unmarshal([]byte(claudeMonitorFixtureLine(t)), &record))
	record["attachment"].(map[string]any)["prompt"] = strings.Replace(monitorExpiryNotice, "b75jcgf5p", "sibling", 1)
	record["timestamp"] = time.Now().UTC().Format(time.RFC3339Nano)
	encoded, err := json.Marshal(record)
	require.NoError(t, err)
	appendRecord(string(encoded))
	require.Eventually(t, func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.claudeMonitorReaders[session] == nil && len(a.updatesCh) >= 2
	}, time.Second, 10*time.Millisecond)
	requireClaudeMonitorSettlementEvents(t, drainEvents(a), "sibling", "two", streams.RunStateEnded)
}

func TestClaudeMonitorCancelledLaunchReleasesReader(t *testing.T) {
	const session = "native-session-1"
	a := newClaudeMonitorCompletionTestAdapter(t, t.TempDir(), t.TempDir(), session, true)
	prompt := a.beginClaudeMonitorPrompt(session)
	require.NotNil(t, prompt)
	require.NotNil(t, a.convertToolCallUpdate(session, &acp.SessionUpdateToolCall{
		ToolCallId: "unregistered", Title: monitorToolName, Kind: "other", Meta: monitorMeta(),
		RawInput: map[string]any{"command": "watch checks"},
	}))
	a.cancelPromptEndToolCalls(session)
	a.endClaudeMonitorPrompt(session, prompt)
	a.mu.RLock()
	defer a.mu.RUnlock()
	require.Nil(t, a.claudeMonitorReaders[session])
}
