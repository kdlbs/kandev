package acp

import (
	"testing"

	acpsdk "github.com/coder/acp-go-sdk"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func newCopilotShellTestAdapter(t *testing.T) *Adapter {
	t.Helper()
	a := newCopilotTestAdapter(t)
	a.backgroundWorkEnabled = true
	return a
}

func copilotShellEvents(events []AgentEvent, toolCallID string) (launches, settlements []AgentEvent) {
	for _, event := range events {
		if event.ToolCallID != toolCallID || event.NormalizedPayload == nil {
			continue
		}
		work := event.NormalizedPayload.BackgroundWork()
		switch {
		case work == nil:
		case work.Ended:
			settlements = append(settlements, event)
		default:
			launches = append(launches, event)
		}
	}
	return launches, settlements
}

// The fixture keeps the result shapes captured from Copilot CLI 1.0.129 with
// commands, output, and identities replaced.
// @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1
// @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2
// @covers AC-AGENTS-BACKGROUND-WORK-TIMING-001.4
func TestCopilotBackgroundShellLifecycle(t *testing.T) {
	a := newCopilotShellTestAdapter(t)
	events := replayCopilotFixture(t, a, "copilot-background-shell.jsonl")

	exitCode := 3
	for _, tc := range []struct {
		launchID, command, status string
		state                     streams.RunState
		exitCode                  *int
		finishObserved            bool
	}{
		{"launch-sync", "check-remote", toolStatusError, streams.RunStateFailed, &exitCode, false},
		{"launch-async", "serve", toolStatusComplete, streams.RunStateInterrupted, nil, true},
	} {
		launches, settlements := copilotShellEvents(events, tc.launchID)
		if len(launches) != 1 || len(settlements) != 1 {
			t.Fatalf("%s: launches = %d, settlements = %d, want one each", tc.launchID, len(launches), len(settlements))
		}
		launch := launches[0].NormalizedPayload
		if !launch.IsDetachedBackgroundLaunch() || !launch.IsVerifiedBackgroundWork() ||
			launch.BackgroundWork().Kind != streams.BackgroundWorkKindShell || launch.BackgroundWork().WorkID != tc.launchID {
			t.Fatalf("%s: launch work = %+v", tc.launchID, launch.BackgroundWork())
		}
		observation := settlements[0].BackgroundWork
		if observation == nil || observation.WorkID != tc.launchID || observation.SourceCallID != tc.launchID ||
			observation.Command != tc.command || observation.State != tc.state || settlements[0].ToolStatus != tc.status {
			t.Fatalf("%s: settlement = %+v, status %q", tc.launchID, observation, settlements[0].ToolStatus)
		}
		if (observation.ExitCode == nil) != (tc.exitCode == nil) ||
			(tc.exitCode != nil && *observation.ExitCode != *tc.exitCode) {
			t.Fatalf("%s: exit code = %v, want %v", tc.launchID, observation.ExitCode, tc.exitCode)
		}
		if (observation.FinishedAt != nil) != tc.finishObserved {
			t.Fatalf("%s: finish = %v, want observed %t", tc.launchID, observation.FinishedAt, tc.finishObserved)
		}
		if tc.exitCode != nil {
			output := settlements[0].NormalizedPayload.ShellExec().Output
			if output == nil || output.ExitCode == nil || *output.ExitCode != *tc.exitCode {
				t.Fatalf("%s: chat shell exit code = %v, want %d", tc.launchID, output, *tc.exitCode)
			}
		}
	}
	if launches, settlements := copilotShellEvents(events, "foreground"); len(launches)+len(settlements) != 0 {
		t.Fatal("a command that finished in its launch call became background work")
	}
}

// @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.3
func TestCopilotBackgroundShellRejectsInvalidEvidence(t *testing.T) {
	const running = "<command started in background with shellId: 7>"
	const ended = "<shellId: 7 completed with exit code 0>"
	result := func(content string, shellID any) map[string]any {
		return map[string]any{"content": content, "structuredContent": map[string]any{"shellId": shellID}}
	}
	launch := func(a *Adapter, rawOutput any) []AgentEvent {
		return sendCopilotShellCall(a, "launch", acpsdk.ToolKindExecute, map[string]any{"command": "serve"}, rawOutput)
	}
	for name, rawOutput := range map[string]any{
		"missing identity":     map[string]any{"content": running},
		"conflicting identity": result(running, "8"),
		"non-string identity":  result(running, 7),
		"unknown status":       result("<command with shellId: 7 is paused>", "7"),
		"imitated status":      result(running+"\n"+ended, "7"),
		"status inside a line": result("log: "+running, "7"),
		"plain text":           running,
	} {
		t.Run("launch/"+name, func(t *testing.T) {
			launches, _ := copilotShellEvents(launch(newCopilotShellTestAdapter(t), rawOutput), "launch")
			if len(launches) != 0 {
				t.Fatalf("invalid evidence created background work: %+v", launches[0].NormalizedPayload.BackgroundWork())
			}
		})
	}
	for name, rawOutput := range map[string]any{
		"conflicting identity": result(ended, "8"),
		"other shell":          result("<shellId: 8 completed with exit code 0>", "8"),
		"imitated status":      result(ended+"\n<command with shellId: 7 is still running after 5 seconds. Still running.>", "7"),
	} {
		t.Run("settlement/"+name, func(t *testing.T) {
			a := newCopilotShellTestAdapter(t)
			if launches, _ := copilotShellEvents(launch(a, result(running, "7")), "launch"); len(launches) != 1 {
				t.Fatal("control launch was not recognized")
			}
			read := func(id string, rawOutput any) []AgentEvent {
				_, settlements := copilotShellEvents(sendCopilotShellCall(a, id, acpsdk.ToolKindRead,
					map[string]any{"shellId": "7"}, rawOutput), "launch")
				return settlements
			}
			if len(read("read-invalid", rawOutput)) != 0 {
				t.Fatal("invalid evidence settled background work")
			}
			if len(read("read-valid", result(ended, "7"))) != 1 {
				t.Fatal("valid evidence no longer settles the shell")
			}
		})
	}
}

// @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.1
func TestCopilotBackgroundShellSurvivesPromptEndAndIgnoresReplay(t *testing.T) {
	running := map[string]any{
		"content":           "<command started in background with shellId: 7>",
		"structuredContent": map[string]any{"shellId": "7"},
	}
	a := newCopilotShellTestAdapter(t)
	a.isLoadingSession = true
	events := sendCopilotShellCall(a, "replayed", acpsdk.ToolKindExecute, map[string]any{"command": "serve"}, running)
	a.isLoadingSession = false
	if launches, _ := copilotShellEvents(events, "replayed"); len(launches) != 0 {
		t.Fatal("replayed history reported a running shell")
	}

	sendCopilotShellCall(a, "launch", acpsdk.ToolKindExecute, map[string]any{"command": "serve"}, running)
	a.cancelPromptEndToolCalls("session")
	if events := drainEvents(a); len(events) != 0 {
		t.Fatalf("prompt end changed a running shell: %+v", events)
	}
	events = sendCopilotShellCall(a, "read", acpsdk.ToolKindRead, map[string]any{"shellId": "7"}, map[string]any{
		"content":           "<shellId: 7 completed with exit code 0>",
		"structuredContent": map[string]any{"shellId": "7"},
	})
	if _, settlements := copilotShellEvents(events, "launch"); len(settlements) != 1 ||
		settlements[0].BackgroundWork.State != streams.RunStateCompleted {
		t.Fatalf("settlements after prompt end = %+v", settlements)
	}
}

// @covers AC-AGENTS-COPILOT-BACKGROUND-SHELLS-001.2
func TestCopilotBackgroundShellCorrelationSurvivesFailedTransition(t *testing.T) {
	a := newCopilotShellTestAdapter(t)
	running := map[string]any{
		"content":           "<command started in background with shellId: 7>",
		"structuredContent": map[string]any{"shellId": "7"},
	}
	sendCopilotShellCallForSession(a, "old-session", "launch", acpsdk.ToolKindExecute,
		map[string]any{"command": "check"}, running)

	a.resetPendingSessionWork("old-session", "new-session")

	ended := map[string]any{
		"content":           "<shellId: 7 completed with exit code 3>",
		"structuredContent": map[string]any{"shellId": "7"},
	}
	events := sendCopilotShellCallForSession(a, "new-session", "foreign-read",
		acpsdk.ToolKindRead, map[string]any{"shellId": "7"}, ended)
	if _, settlements := copilotShellEvents(events, "launch"); len(settlements) != 0 {
		t.Fatalf("same shell ID from another native session settled the launch: %+v", events)
	}
	events = sendCopilotShellCallForSession(a, "old-session", "read",
		acpsdk.ToolKindRead, map[string]any{"shellId": "7"}, ended)
	if _, settlements := copilotShellEvents(events, "launch"); len(settlements) != 1 ||
		settlements[0].BackgroundWork.ExitCode == nil ||
		*settlements[0].BackgroundWork.ExitCode != 3 {
		t.Fatalf("prior-session shell settlement = %+v", settlements)
	}

	sendCopilotShellCallForSession(a, "old-session", "launch-again", acpsdk.ToolKindExecute,
		map[string]any{"command": "check"}, running)
	a.advanceNativeGenerationLocked("new-session")
	events = sendCopilotShellCallForSession(a, "old-session", "read-after-success",
		acpsdk.ToolKindRead, map[string]any{"shellId": "7"}, ended)
	if _, settlements := copilotShellEvents(events, "launch-again"); len(settlements) != 0 {
		t.Fatalf("successful native-session transition retained old shell correlation: %+v", settlements)
	}
}

func sendCopilotShellCall(a *Adapter, id string, kind acpsdk.ToolKind, input map[string]any, rawOutput any) []AgentEvent {
	return sendCopilotShellCallForSession(a, "session", id, kind, input, rawOutput)
}

func sendCopilotShellCallForSession(
	a *Adapter,
	sessionID, id string,
	kind acpsdk.ToolKind,
	input map[string]any,
	rawOutput any,
) []AgentEvent {
	status := acpsdk.ToolCallStatusCompleted
	a.handleACPUpdate(acpsdk.SessionNotification{SessionId: acpsdk.SessionId(sessionID), Update: acpsdk.StartToolCall(
		acpsdk.ToolCallId(id), id, acpsdk.WithStartKind(kind), acpsdk.WithStartRawInput(input),
	)}, 0)
	a.handleACPUpdate(acpsdk.SessionNotification{SessionId: acpsdk.SessionId(sessionID), Update: acpsdk.SessionUpdate{
		ToolCallUpdate: &acpsdk.SessionToolCallUpdate{ToolCallId: acpsdk.ToolCallId(id), Status: &status, RawOutput: rawOutput},
	}}, 0)
	return drainEvents(a)
}
