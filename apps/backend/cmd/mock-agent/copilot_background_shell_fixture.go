package main

import (
	"context"
	"os"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

const (
	copilotBackgroundShellReleaseEnv = "E2E_MOCK_COPILOT_BACKGROUND_SHELL_RELEASE"
	copilotBackgroundShellPrompt     = "/e2e:copilot-background-shell"
)

// handleCopilotBackgroundShellFixture reproduces a Copilot turn that posts its
// final message while a shell still runs. The prompt stays open until the test
// creates the release file, then Copilot reads the finished shell and continues.
func (a *mockAgent) handleCopilotBackgroundShellFixture(
	ctx context.Context,
	sessionID acp.SessionId,
	prompt string,
) (acp.PromptResponse, error, bool) {
	release := os.Getenv(copilotBackgroundShellReleaseEnv)
	if release == "" || strings.TrimSpace(stripKandevSystem(prompt)) != copilotBackgroundShellPrompt {
		return acp.PromptResponse{}, nil, false
	}
	const shellID = "7"
	result := func(line string) map[string]any {
		return map[string]any{"content": line, "structuredContent": map[string]any{"shellId": shellID}}
	}
	e := &emitter{ctx: ctx, conn: a.conn, sid: sessionID}
	e.startTool("copilot-shell-launch", "check-remote", acp.ToolKindExecute, map[string]any{
		"command": "check-remote", "description": "Check the remote", "initial_wait": 120,
	})
	e.completeTool("copilot-shell-launch", result(
		"<command with shellId: 7 is still running after 120 seconds. The command is still running. Use stop_bash to stop it.>",
	))
	e.textWithID("All requested work is pushed.")
	if err := waitForScriptFile(ctx, release); err != nil {
		return acp.PromptResponse{StopReason: acp.StopReasonCancelled}, nil, true
	}
	e.startTool("copilot-shell-read", "Reading shell output", acp.ToolKindRead, map[string]any{"shellId": shellID})
	e.completeTool("copilot-shell-read", result("<shellId: 7 completed with exit code 3>"))
	e.textWithID("The remote check failed with exit code 3.")
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil, true
}
