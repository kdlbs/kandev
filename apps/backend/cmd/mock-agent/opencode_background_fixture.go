package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
)

// openCodeBackgroundJobs are the deterministic launches the OpenCode fixture
// reports. They mirror the investigated shapes: ordinary polling and test
// commands that OpenCode started with background=true.
var openCodeBackgroundJobs = []struct {
	title   string
	command string
	shellID string
}{
	{"CI poller", "gh pr checks 4821 --watch", "ses_e2e_shell_ci"},
	{"PR await", "./scripts/pr-await 4821", "ses_e2e_shell_await"},
	{"Local tests", "go test ./...", "ses_e2e_shell_tests"},
}

// emitOpenCodeBackgroundFixture emits the captured OpenCode 2.2.0 launch
// sequence: one execute tool call per job with background=true, then a
// completed launch result carrying metadata.shellID and metadata.status=running.
// The foreground prompt then returns normally. A runtime that ends delivery with
// the prompt cannot send a later job outcome, so Kandev must keep the launches
// inspectable and settle them as unknown rather than inventing completion.
//
// Usage: /opencode-background-fixture [auto] [count], default 3 (max 3).
// "auto" emits the launches after the foreground prompt response, reproducing
// an agent-started turn whose provider ends delivery before the jobs exit.
func emitOpenCodeBackgroundFixture(e *emitter, cmd string) {
	for _, part := range strings.Fields(cmd)[1:] {
		if strings.EqualFold(part, "wait") {
			for _, job := range []string{"timeout", "explicit"} {
				id := acp.ToolCallId("call-" + job)
				input := map[string]any{"command": "echo command-wait-sentinel", "timeout": 600000}
				if job == "explicit" {
					input["background"] = true
				}
				e.startTool(id, "Shell", acp.ToolKindExecute, input)
				e.completeTool(id, map[string]any{"metadata": map[string]any{"shellID": job, "status": "running"}})
			}
			e.text("Commands launched.")
			if signal := os.Getenv("E2E_MOCK_AGENT_OPENCODE_WAIT_SIGNAL_FILE"); signal != "" {
				ctx, cancel := context.WithTimeout(e.ctx, 45*time.Second)
				defer cancel()
				waitClaudeTerminalSignal(ctx, signal, "finish")
			}
			return
		}
		if strings.EqualFold(part, "nested") {
			emitOpenCodeNestedChildFixture(e)
			return
		}
	}
	count := len(openCodeBackgroundJobs)
	auto := false
	for _, part := range strings.Fields(cmd)[1:] {
		if strings.EqualFold(part, "auto") {
			auto = true
			continue
		}
		if parsed, err := strconv.Atoi(part); err == nil {
			count = min(max(parsed, 1), len(openCodeBackgroundJobs))
		}
	}
	if auto {
		e.text("Foreground response before the automatic background launches.")
		background := &emitter{ctx: context.Background(), conn: e.conn, sid: e.sid}
		go func() {
			time.Sleep(time.Second)
			emitOpenCodeBackgroundLaunches(background, count)
			background.text(fmt.Sprintf(
				"Started %d background jobs. I will report when they finish.",
				count,
			))
		}()
		return
	}

	emitOpenCodeBackgroundLaunches(e, count)
	e.text(fmt.Sprintf(
		"Started %d background jobs. I will report when they finish.",
		count,
	))
}

func emitOpenCodeBackgroundLaunches(e *emitter, count int) {
	for _, job := range openCodeBackgroundJobs[:count] {
		id := nextToolID()
		e.startTool(id, job.title, acp.ToolKindExecute, map[string]any{
			"command":    job.command,
			"background": true,
		})
		e.completeTool(id, map[string]any{
			"title":  job.title,
			"output": "Background process started",
			"metadata": map[string]any{
				"shellID": job.shellID,
				"status":  "running",
			},
		})
	}
}

const mockOpenCodeChildSignalEnv = "E2E_MOCK_AGENT_OPENCODE_CHILD_SIGNAL_FILE"

type openCodeNestedFixture struct {
	outerID, innerID                   string
	outerTitle, innerTitle             string
	outerAgent, innerAgent             string
	outerDescription, innerDescription string
	outerPrompt, innerPrompt           string
	innerLaunchCall                    acp.ToolCallId
}

func emitOpenCodeNestedChildFixture(e *emitter) {
	if !e.openCodeChildUpdates || e.rawOut == nil {
		e.text("OpenCode child-session updates are not enabled.")
		return
	}
	f := openCodeNestedFixture{
		outerID: "ses_e2e_child_explore", innerID: "ses_e2e_child_check",
		outerTitle: "Explore", innerTitle: "Check",
		outerAgent: "general", innerAgent: "reviewer",
		outerDescription: "Explore", innerDescription: "Check",
		outerPrompt: "Explore the nested OpenCode work", innerPrompt: "Check the nested OpenCode result",
	}
	outerLaunch := nextToolID()
	f.innerLaunchCall = acp.ToolCallId(f.outerID + ":" + string(nextToolID()))
	emitOpenCodeChildLaunch(e, outerLaunch, f.outerAgent, f.outerDescription, f.outerPrompt, f.outerID, "running", nil)
	emitOpenCodeChildStatus(e, f.outerID, string(e.sid), 1, f.outerTitle, "created")
	emitOpenCodeChildStatus(e, f.outerID, string(e.sid), 1, f.outerTitle, "running")
	emitOpenCodeChildLaunch(e, f.innerLaunchCall, f.innerAgent, f.innerDescription, f.innerPrompt, f.innerID, "running", &f)
	emitOpenCodeChildStatus(e, f.innerID, f.outerID, 2, f.innerTitle, "created")
	emitOpenCodeChildStatus(e, f.innerID, f.outerID, 2, f.innerTitle, "running")
	e.text("Started two nested OpenCode children.")

	signalFile := strings.TrimSpace(os.Getenv(mockOpenCodeChildSignalEnv))
	if signalFile == "" {
		return
	}
	backgroundCtx, cancel := context.WithCancel(context.Background())
	release := func() {}
	if e.registerDetachedWork != nil {
		release = e.registerDetachedWork(e.sid, cancel)
	}
	background := &emitter{
		ctx: context.Background(), conn: e.conn, rawOut: e.rawOut, sid: e.sid,
		openCodeChildUpdates: true,
	}
	go func() {
		defer release()
		defer cancel()
		if !waitClaudeTerminalSignal(backgroundCtx, signalFile, "complete-outer") {
			return
		}
		emitOpenCodeChildStatus(background, f.outerID, string(e.sid), 1, f.outerTitle, "completed")
		if !waitClaudeTerminalSignal(backgroundCtx, signalFile, "late-tool") {
			return
		}
		emitOpenCodeLateChildTool(background, f)
		if !waitClaudeTerminalSignal(backgroundCtx, signalFile, "interrupt-inner") {
			return
		}
		emitOpenCodeChildStatus(background, f.innerID, f.outerID, 2, f.innerTitle, "interrupted")
	}()
}

func emitOpenCodeChildLaunch(
	e *emitter,
	callID acp.ToolCallId,
	agent, description, prompt, childID, status string,
	parent *openCodeNestedFixture,
) {
	name := "subagent"
	rawInput := map[string]any{"agent": agent, "description": description, "prompt": prompt}
	if parent != nil {
		start := map[string]any{
			"sessionUpdate": "tool_call",
			"toolCallId":    string(callID),
			"name":          name,
			"title":         parent.outerTitle + ": subagent",
			"kind":          "think",
			"status":        "pending",
			"rawInput":      rawInput,
		}
		addOpenCodeChildMeta(start, parent.outerID, string(e.sid), 1, parent.outerTitle)
		emitOpenCodeChildUpdateFrame(e, parent.outerID, string(e.sid), 1, parent.outerTitle, start)
	} else {
		_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{
			SessionId: e.sid,
			Update: acp.StartToolCall(callID, "subagent",
				acp.WithStartKind(acp.ToolKind("think")),
				acp.WithStartStatus(acp.ToolCallStatusPending),
				acp.WithStartName(name),
				acp.WithStartRawInput(rawInput),
			),
		})
	}
	receipt := fmt.Sprintf(
		"The subagent is working in the background (sessionID: %s). "+
			`You will receive a <background-result kind="subagent"> message when it goes idle.`,
		childID,
	)
	update := acp.UpdateToolCall(callID,
		acp.WithUpdateStatus(acp.ToolCallStatusCompleted),
		acp.WithUpdateContent([]acp.ToolCallContent{acp.ToolContent(acp.TextBlock(receipt))}),
		acp.WithUpdateRawOutput(map[string]any{"metadata": map[string]any{
			"sessionID": childID, "status": status,
		}}),
	)
	if parent == nil {
		_ = e.conn.SessionUpdate(e.ctx, acp.SessionNotification{SessionId: e.sid, Update: update})
		return
	}
	envelopeUpdate := openCodeChildUpdateMap(update.ToolCallUpdate)
	envelopeUpdate["toolCallId"] = string(callID)
	addOpenCodeChildMeta(envelopeUpdate, parent.outerID, string(e.sid), 1, parent.outerTitle)
	emitOpenCodeChildUpdateFrame(e, parent.outerID, string(e.sid), 1, parent.outerTitle, envelopeUpdate)
}

func emitOpenCodeLateChildTool(e *emitter, f openCodeNestedFixture) {
	text := map[string]any{
		"sessionUpdate": "agent_message_chunk",
		"content":       map[string]any{"type": "text", "text": "late-inner-text-marker\n"},
	}
	addOpenCodeChildMeta(text, f.innerID, f.outerID, 2, f.innerTitle)
	emitOpenCodeChildUpdateFrame(e, f.innerID, f.outerID, 2, f.innerTitle, text)
	callID := acp.ToolCallId(f.innerID + ":late-tool")
	start := map[string]any{
		"sessionUpdate": "tool_call",
		"toolCallId":    string(callID),
		"title":         f.innerTitle + ": late-inner-marker",
		"kind":          "execute",
		"status":        "pending",
		"rawInput":      map[string]any{"command": "echo late-inner-marker"},
	}
	addOpenCodeChildMeta(start, f.innerID, f.outerID, 2, f.innerTitle)
	emitOpenCodeChildUpdateFrame(e, f.innerID, f.outerID, 2, f.innerTitle, start)
	complete := map[string]any{
		"sessionUpdate": "tool_call_update",
		"toolCallId":    string(callID),
		"status":        "completed",
		"content": []any{map[string]any{
			"type": "content", "content": map[string]any{"type": "text", "text": "late inner output"},
		}},
		"rawOutput": map[string]any{"output": "late inner output"},
	}
	addOpenCodeChildMeta(complete, f.innerID, f.outerID, 2, f.innerTitle)
	emitOpenCodeChildUpdateFrame(e, f.innerID, f.outerID, 2, f.innerTitle, complete)
}

func openCodeChildUpdateMap(u *acp.SessionToolCallUpdate) map[string]any {
	result := map[string]any{"sessionUpdate": "tool_call_update"}
	if u == nil {
		return result
	}
	result["toolCallId"] = string(u.ToolCallId)
	if u.Status != nil {
		result["status"] = string(*u.Status)
	}
	if u.RawInput != nil {
		result["rawInput"] = u.RawInput
	}
	if u.RawOutput != nil {
		result["rawOutput"] = u.RawOutput
	}
	if len(u.Content) > 0 {
		content := make([]any, 0, len(u.Content))
		for _, item := range u.Content {
			if item.Content == nil || item.Content.Content.Text == nil {
				continue
			}
			content = append(content, map[string]any{
				"type": "content", "content": map[string]any{
					"type": "text", "text": item.Content.Content.Text.Text,
				},
			})
		}
		result["content"] = content
	}
	return result
}

func addOpenCodeChildMeta(update map[string]any, childID, parentID string, depth int, title string) {
	update["_meta"] = map[string]any{
		"opencode/child-session": map[string]any{
			"id": childID, "parentID": parentID, "depth": depth, "title": title,
		},
	}
}

func emitOpenCodeChildStatus(e *emitter, childID, parentID string, depth int, title, status string) {
	if !e.openCodeChildUpdates || e.rawOut == nil {
		return
	}
	_ = e.rawOut.writeJSONRPC(map[string]any{
		"jsonrpc": "2.0", "method": "opencode/session/child_update",
		"params": map[string]any{
			"rootSessionId": string(e.sid), "parentSessionId": parentID,
			"childSessionId": childID, "depth": depth, "title": title,
			"type": "status", "status": status,
		},
	})
}

func emitOpenCodeChildUpdateFrame(
	e *emitter, childID, parentID string, depth int, title string, update map[string]any,
) {
	if !e.openCodeChildUpdates || e.rawOut == nil {
		return
	}
	_ = e.rawOut.writeJSONRPC(map[string]any{
		"jsonrpc": "2.0", "method": "opencode/session/child_update",
		"params": map[string]any{
			"rootSessionId": string(e.sid), "parentSessionId": parentID,
			"childSessionId": childID, "depth": depth, "title": title,
			"type": "update", "update": update,
		},
	})
}
