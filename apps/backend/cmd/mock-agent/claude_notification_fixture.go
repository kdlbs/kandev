package main

import (
	"context"
	"os"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// emitClaudeNotificationRecoveryFixture replays the Claude notification shape:
// a detached shell launched during the parent prompt finishes after the prompt
// returns, then an agent-started follow-up emits denied tool activity, a
// cancelled ScheduleWakeup, final text and (optionally) a trailing
// task-notification boundary. The no-boundary variant completes a foreground
// tool instead of leaving active calls and omits the trailing boundary so the
// idle finalizer owns completion.
func emitClaudeNotificationRecoveryFixture(e *emitter, cmd string) {
	noBoundary := strings.Contains(strings.ToLower(cmd), "no-boundary")
	releasePath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE"))
	taskID := nextToolID()
	e.startDetachedBackgroundShell(taskID, "sleep 30", "Detached notification check")
	e.completeDetachedBackgroundShell(taskID, "Command running in background.")
	e.text("Detached shell is running in the background.")

	background := &emitter{ctx: context.Background(), conn: e.conn, sid: e.sid}
	go func() {
		time.Sleep(250 * time.Millisecond)
		background.finishDetachedBackgroundShell(taskID, "Detached shell finished.")
		background.completeDetachedWork()
		time.Sleep(150 * time.Millisecond)
		background.text("Background follow-up started.")
		var checkID acp.ToolCallId
		if !noBoundary {
			background.startTool(nextToolID(), "Bash", acp.ToolKindExecute, map[string]any{"command": "rm -rf /"})
			background.startTool(nextToolID(), "Read", acp.ToolKindRead, map[string]any{"file_path": "/etc/shadow"})
			wakeupID := nextToolID()
			background.startTool(wakeupID, "ScheduleWakeup", acp.ToolKindOther, map[string]any{"prompt": "wake later"})
			background.completeToolWithMeta(wakeupID, acp.ToolCallStatus("cancelled"), "cancelled", map[string]any{
				"claudeCode": map[string]any{"toolName": "ScheduleWakeup"},
			})
		} else {
			// Keep the turn active until the browser has observed it and released the fixture.
			checkID = nextToolID()
			background.startTool(checkID, "Read", acp.ToolKindRead, map[string]any{"file_path": "/etc/hostname"})
		}
		if releasePath != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			if !waitClaudeTerminalSignal(ctx, releasePath, "release-follow-up") {
				return
			}
		} else {
			time.Sleep(250 * time.Millisecond)
		}
		if noBoundary {
			background.completeTool(checkID, "completed")
		}
		background.text("Background follow-up final reply.")
		if !noBoundary {
			background.completeDetachedWork()
		}
	}()
}
