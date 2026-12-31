package acp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// @covers AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1
// @covers AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.2
func TestCopilotNativeShellCompletion(t *testing.T) {
	a := newCopilotNativeShellTestAdapter(t, "7")
	a.cancelPromptEndToolCalls(testCopilotNativeSession)
	drainEvents(a)

	method, params := readCopilotShellCompletionFixture(t)
	if _, ok := decodeCopilotNativeEvent(method, params); !ok {
		t.Fatal("decodeCopilotNativeEvent rejected the captured shell completion")
	}
	a.handleExtensionNotification(method, params)
	settlement := nextUpdate(t, a)
	if settlement.Type != streams.EventTypeToolUpdate || settlement.ToolCallID != "launch" {
		t.Fatalf("native completion update = %+v, want the original launch update", settlement)
	}
	work := settlement.NormalizedPayload.BackgroundWork()
	observation := settlement.BackgroundWork
	if work == nil || !work.Ended || observation == nil ||
		observation.State != streams.RunStateFailed ||
		observation.ExitCode == nil || *observation.ExitCode != 3 || observation.FinishedAt == nil {
		t.Fatalf("native shell settlement = payload %+v observation %+v, want ended exit code 3 with a finish time", work, observation)
	}
	output := settlement.NormalizedPayload.ShellExec().Output
	if output == nil || output.ExitCode == nil || *output.ExitCode != 3 {
		t.Fatalf("chat shell output = %+v, want exit code 3", output)
	}
	a.mu.RLock()
	remaining := len(a.copilotShells)
	a.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("tracked shell count = %d, want 0", remaining)
	}

	a.handleExtensionNotification(method, params)
	waitForCopilotNativeQueue(t, a)
	if events := drainEvents(a); len(events) != 0 {
		t.Fatalf("duplicate native completion emitted updates: %+v", events)
	}
}

// @covers AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.3
func TestCopilotNativeShellCompletionRejectsUntrustedReports(t *testing.T) {
	tests := []struct {
		name   string
		params string
	}{
		{
			name:   "missing shell identity",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":{"kind":{"type":"shell_completed","exitCode":3}}}`,
		},
		{
			name:   "unknown shell",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"8","exitCode":3}}}`,
		},
		{
			name:   "child agent",
			params: `{"sessionId":"native-session-1","agentId":"child-1","type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"7","exitCode":3}}}`,
		},
		{
			name:   "other conversation",
			params: `{"sessionId":"other-session","type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"7","exitCode":3}}}`,
		},
		{
			name:   "omitted data",
			params: `{"sessionId":"native-session-1","type":"system.notification"}`,
		},
		{
			name:   "unknown notification kind",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":{"kind":{"type":"terminal_completed","shellId":"7","exitCode":3}}}`,
		},
		{
			name:   "malformed data",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":[]}`,
		},
		{
			name:   "malformed attribution",
			params: `{"sessionId":"native-session-1","agentId":null,"type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"7","exitCode":3}}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newCopilotNativeShellTestAdapter(t, "7")
			a.handleExtensionNotification(copilotSessionEventMethod, json.RawMessage(tc.params))
			waitForCopilotNativeQueue(t, a)
			if events := drainEvents(a); len(events) != 0 {
				t.Fatalf("untrusted native report emitted updates: %+v", events)
			}
		})
	}
}

// @covers AC-AGENTS-COPILOT-BACKGROUND-EVENTS-001.1
func TestCopilotNativeShellCompletionWithoutUsableExitCode(t *testing.T) {
	tests := []struct {
		name   string
		params string
	}{
		{
			name:   "missing exit code",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"7"}}}`,
		},
		{
			name:   "non-integer exit code",
			params: `{"sessionId":"native-session-1","type":"system.notification","data":{"kind":{"type":"shell_completed","shellId":"7","exitCode":3.5}}}`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newCopilotNativeShellTestAdapter(t, "7")
			a.handleExtensionNotification(copilotSessionEventMethod, json.RawMessage(tc.params))
			settlement := nextUpdate(t, a)
			if settlement.Type != streams.EventTypeToolUpdate || settlement.BackgroundWork == nil ||
				settlement.BackgroundWork.State != streams.RunStateCompleted ||
				settlement.BackgroundWork.ExitCode != nil {
				t.Fatalf("completion with unusable exit code = %+v", settlement)
			}
		})
	}
}

func newCopilotNativeShellTestAdapter(t *testing.T, shellID string) *Adapter {
	t.Helper()
	a := newCopilotNativeTestAdapter(t)
	a.backgroundWorkEnabled = true
	running := map[string]any{
		"content":           "<command started in background with shellId: " + shellID + ">",
		"structuredContent": map[string]any{"shellId": shellID},
	}
	launches, _ := copilotShellEvents(sendCopilotShellCallForSession(
		a, testCopilotNativeSession, "launch", acpsdk.ToolKindExecute,
		map[string]any{"command": "check"}, running,
	), "launch")
	if len(launches) != 1 {
		t.Fatalf("control launch count = %d, want 1", len(launches))
	}
	return a
}

func readCopilotShellCompletionFixture(t *testing.T) (string, json.RawMessage) {
	t.Helper()
	encoded, err := os.ReadFile(filepath.Join("testdata", "copilot-shell-completed.jsonl"))
	if err != nil {
		t.Fatalf("read shell completion fixture: %v", err)
	}
	var frame struct {
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(encoded, &frame); err != nil {
		t.Fatalf("decode shell completion fixture: %v", err)
	}
	return frame.Method, frame.Params
}

func waitForCopilotNativeQueue(t *testing.T, a *Adapter) {
	t.Helper()
	done := make(chan struct{})
	a.notifQueue <- notifWork{sync: done}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Copilot native notification barrier")
	}
}
