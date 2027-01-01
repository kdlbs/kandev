package main

import (
	"os"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

const (
	// agentTeamHoldMillis keeps the last agent running long enough to inspect
	// when no test-owned release file is configured. Cancelling the turn ends
	// the hold.
	agentTeamHoldMillis = 20_000
	agentTeamSignalEnv  = "E2E_MOCK_AGENT_AGENT_TEAM_SIGNAL_FILE"
	agentTeamFinish     = "finish"
)

// scenarioAgentTeam runs one completed, one failed and one running subagent,
// a nested running subagent, one background shell job and a pending child
// permission. The running agents stay unsettled until the test-owned release
// signal arrives.
func scenarioAgentTeam(e *emitter) {
	e.text("I'll split this review across three agents.")

	completed := nextToolID()
	e.startSubagentTool(completed, "Review the auth changes",
		"Review the auth changes on this branch. Check token expiry, session refresh and the logout path, then report what needs to change.",
		"Explore")
	e.childShell(completed, "git diff main --stat", "auth/session.go | 42 ++++\nauth/token.go | 9 +-")
	e.childShell(completed, "go test ./auth/...", "ok  auth  0.412s")
	e.completeTeamSubagent(completed,
		"Two of the three paths are correct.\n\n- **Token expiry** is checked before use.\n- **Logout** clears the session.\n- Session refresh in `auth/session.go` ignores a failed write.",
		subagentResult{agentID: "agent_team_1", subagentType: "Explore", durationMs: 74_000, totalTokens: 48_210, toolUseCount: 2})

	failed := nextToolID()
	e.startSubagentTool(failed, "Run the browser tests", "Run the browser tests and report failures.", "general-purpose")
	e.childShell(failed, "pnpm e2e", "Error: browser did not start")
	e.failSubagentTool(failed, "The browser did not start")

	running := nextToolID()
	e.startSubagentTool(running, "Update the documentation for the new session refresh behavior",
		"Update the documentation.", "general-purpose")
	e.childShell(running, "rg -n refresh docs", "docs/auth.md:12: refresh")

	nested := nextToolID()
	e.startNestedSubagentTool(nested, running, "Check the docs links", "Check every link in docs.", "Explore")
	e.childShell(nested, "lychee docs", "12 links checked")

	job := nextToolID()
	e.startDetachedBackgroundShell(job, "pnpm test --watch", "Run the test watcher")
	e.completeDetachedBackgroundShell(job, "Command running in background with ID: "+string(job)+".")

	open := nextToolID()
	e.startChildTool(open, running, "pnpm docs:build", acp.ToolKindExecute,
		map[string]any{rawInputCommandKey: "pnpm docs:build"})
	allowed := e.requestPermission(open, "Run the docs build", acp.ToolKindExecute,
		map[string]any{rawInputCommandKey: "pnpm docs:build"})
	if e.ctx != nil && e.ctx.Err() != nil {
		return
	}
	output := "built"
	if !allowed {
		output = "denied"
	}
	e.completeChildTool(open, running, map[string]any{rawOutputKey: output})

	signalFile := strings.TrimSpace(os.Getenv(agentTeamSignalEnv))
	if signalFile == "" {
		waitForDelay(e.ctx, agentTeamHoldMillis)
	} else if !waitClaudeMonitorLifecycleSignal(e.ctx, signalFile, agentTeamFinish) {
		return
	}
	if e.ctx != nil && e.ctx.Err() != nil {
		return
	}

	e.finishDetachedBackgroundShell(job, "Tests passed.")
	e.completeDetachedWork()
	e.completeTeamSubagent(nested, "All links work.", subagentResult{
		agentID: "agent_team_4", subagentType: "Explore", durationMs: 9_000, totalTokens: 3_100, toolUseCount: 1,
	})
	e.completeTeamSubagent(running, "The documentation now covers session refresh.", subagentResult{
		agentID: "agent_team_3", subagentType: "general-purpose", durationMs: 45_000, totalTokens: 21_400, toolUseCount: 3,
	})
	e.text("The review is complete.")
}

func (e *emitter) childShell(parent acp.ToolCallId, command, output string) {
	id := nextToolID()
	e.startChildTool(id, parent, command, acp.ToolKindExecute, map[string]any{rawInputCommandKey: command})
	fixedDelay(50)
	e.completeChildTool(id, parent, map[string]any{rawOutputKey: output})
	fixedDelay(50)
}

func (e *emitter) startNestedSubagentTool(id, parent acp.ToolCallId, description, prompt, subagentType string) {
	meta := map[string]any{"claudeCode": map[string]any{
		"toolName":        "Agent",
		"parentToolUseId": string(parent),
	}}
	_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.StartToolCall(id, "Task",
			acp.WithStartKind(acp.ToolKindOther),
			acp.WithStartStatus(acp.ToolCallStatusPending),
			acp.WithStartRawInput(map[string]any{
				subagentKeyDescription:  description,
				subagentKeyPrompt:       prompt,
				subagentKeySubagentType: subagentType,
			}),
			func(tc *acp.SessionUpdateToolCall) { tc.Meta = toMetaMap(meta) },
		),
	})
}

func (e *emitter) failSubagentTool(id acp.ToolCallId, reason string) {
	_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
		SessionId: e.sid,
		Update: acp.UpdateToolCall(id,
			acp.WithUpdateStatus(acp.ToolCallStatusFailed),
			acp.WithUpdateRawOutput(reason),
			func(tu *acp.SessionToolCallUpdate) { tu.Meta = toMetaMap(subagentClaudeMeta()) },
		),
	})
}

func (e *emitter) completeTeamSubagent(id acp.ToolCallId, report string, result subagentResult) {
	result.report = report
	e.completeSubagentTool(id, report, result)
}
