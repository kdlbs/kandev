package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

// promptErrorCmdRe matches `/prompt-error` and its deterministic variants. Each
// variant is a plain JSON-RPC error response: no capacity marker, no transient
// keyword, and no disconnect-shaped Data. The runtime must therefore keep the
// conversation usable purely from response provenance.
//
// `/prompt-error` (or `-storage`)  Internal error: Failed to execute statement
// `/prompt-error-opencode-storage` captured OpenCode envelope (errorName/service)
// `/prompt-error-auth`            Authentication required
// `/prompt-error-quota`           insufficient_quota
// `/prompt-error-model`           invalid model id
// `/prompt-error-empty`           empty diagnostic message
// An optional `:N` suffix fails N consecutive prompts (default 1).
var promptErrorCmdRe = regexp.MustCompile(
	`(?i)^/(?:e2e:)?prompt-error(?:-(opencode-storage|internal|storage|auth|quota|model|empty))?(?::(\d+))?$`,
)

const openCodeStorageErrorKind = "opencode-storage"

// parsePromptErrorCmd reports whether the prompt is a /prompt-error scenario
// and the number of consecutive prompts that should fail.
func parsePromptErrorCmd(prompt string) (kind string, failTimes int, ok bool) {
	cmd := stripKandevSystem(strings.TrimSpace(prompt))
	m := promptErrorCmdRe.FindStringSubmatch(cmd)
	if m == nil {
		return "", 0, false
	}
	kind = strings.ToLower(m[1])
	if kind == "" || kind == "internal" {
		kind = "storage"
	}
	failTimes = 1
	if m[2] != "" {
		if n, err := strconv.Atoi(m[2]); err == nil && n >= 0 {
			failTimes = n
		}
	}
	return kind, failTimes, true
}

func promptErrorRequest(kind string) *acp.RequestError {
	switch kind {
	case "auth":
		return &acp.RequestError{Code: -32000, Message: "Authentication required"}
	case "quota":
		return &acp.RequestError{Code: -32603, Message: "insufficient_quota"}
	case "model":
		return &acp.RequestError{Code: -32603, Message: "invalid model id"}
	case "empty":
		return &acp.RequestError{Code: -32603, Message: ""}
	case openCodeStorageErrorKind:
		return &acp.RequestError{
			Code:    -32603,
			Message: "Internal error: Failed to execute statement",
			Data:    map[string]any{"errorName": "unknown", "service": "session"},
		}
	default:
		return &acp.RequestError{
			Code:    -32603,
			Message: "Internal error: Failed to execute statement",
			Data:    map[string]any{"details": "SQLiteError: database is locked"},
		}
	}
}

// handlePromptErrorContinuity returns a real prompt-time ACP error for the
// first N /prompt-error prompts of a session, then recovers with normal output.
func (a *mockAgent) handlePromptErrorContinuity(
	ctx context.Context,
	sid acp.SessionId,
	prompt string,
) (acp.PromptResponse, error, bool) {
	kind, failTimes, ok := parsePromptErrorCmd(prompt)
	if ok && kind == openCodeStorageErrorKind {
		return a.handleOpenCodeStoragePromptFailures(ctx, sid, failTimes)
	}
	if !ok {
		if strings.TrimSpace(stripKandevSystem(strings.TrimSpace(prompt))) == "continue" {
			if activeFailTimes, active := loadOpenCodeStorageFailTimes(sid); active {
				return a.handleOpenCodeStorageContinuation(ctx, sid, activeFailTimes)
			}
		}
		return acp.PromptResponse{}, nil, false
	}
	attempt := nextPromptErrorAttempt(sid)
	if attempt <= failTimes {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: emitting %s prompt error for session %s (failure %d/%d)\n",
			os.Getpid(), kind, sid, attempt, failTimes)
		return acp.PromptResponse{}, promptErrorRequest(kind), true
	}
	_ = os.Remove(promptErrorCounterPath(sid))
	e := &emitter{ctx: ctx, conn: a.conn, sid: sid}
	e.text(fmt.Sprintf("Agent recovered after a %s prompt error. Here is your response.", kind))
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil, true
}

func (a *mockAgent) handleOpenCodeStoragePromptFailures(
	ctx context.Context,
	sid acp.SessionId,
	failTimes int,
) (acp.PromptResponse, error, bool) {
	previous, active := loadOpenCodeStorageFailTimes(sid)
	if !active || previous != failTimes {
		_ = os.Remove(openCodeStorageCounterPath(sid))
	}
	saveOpenCodeStorageFailTimes(sid, failTimes)
	return a.handleOpenCodeStorageContinuation(ctx, sid, failTimes)
}

func (a *mockAgent) handleOpenCodeStorageContinuation(
	ctx context.Context,
	sid acp.SessionId,
	failTimes int,
) (acp.PromptResponse, error, bool) {
	attempt := nextOpenCodeStorageAttempt(sid)
	if attempt <= failTimes {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: emitting %s prompt error for session %s (failure %d/%d)\n",
			os.Getpid(), openCodeStorageErrorKind, sid, attempt, failTimes)
		if a.conn != nil {
			e := &emitter{ctx: ctx, conn: a.conn, sid: sid}
			toolID := acp.ToolCallId(fmt.Sprintf("opencode-store-tool-%d", attempt))
			e.startTool(toolID, "Read fixture.txt", acp.ToolKindRead, map[string]any{"path": "fixture.txt"})
			e.completeTool(toolID, "fixture.txt read.")
		}
		return acp.PromptResponse{}, promptErrorRequest(openCodeStorageErrorKind), true
	}
	_ = os.Remove(openCodeStorageCounterPath(sid))
	_ = os.Remove(openCodeStorageStatePath(sid))
	if a.conn != nil {
		e := &emitter{ctx: ctx, conn: a.conn, sid: sid}
		e.text("OpenCode recovered after the storage failure.")
	}
	return acp.PromptResponse{StopReason: acp.StopReasonEndTurn}, nil, true
}

func promptErrorCounterPath(sid acp.SessionId) string {
	safe := strings.NewReplacer("/", "_", "\\", "_", "..", "_").Replace(string(sid))
	return filepath.Join(os.TempDir(), "kandev-mock-prompt-error-"+safe+".count")
}

func openCodeStorageCounterPath(sid acp.SessionId) string {
	return promptErrorCounterPath(sid) + ".opencode"
}

func openCodeStorageStatePath(sid acp.SessionId) string {
	return promptErrorCounterPath(sid) + ".opencode-state"
}

func saveOpenCodeStorageFailTimes(sid acp.SessionId, failTimes int) {
	_ = os.WriteFile(openCodeStorageStatePath(sid), []byte(strconv.Itoa(failTimes)), 0o600)
}

func loadOpenCodeStorageFailTimes(sid acp.SessionId) (int, bool) {
	raw, err := os.ReadFile(openCodeStorageStatePath(sid))
	if err != nil {
		return 0, false
	}
	failTimes, convErr := strconv.Atoi(strings.TrimSpace(string(raw)))
	if convErr != nil || failTimes < 0 {
		return 0, false
	}
	return failTimes, true
}

func nextPromptErrorAttempt(sid acp.SessionId) int {
	return nextCounterAttempt(promptErrorCounterPath(sid))
}

func nextOpenCodeStorageAttempt(sid acp.SessionId) int {
	return nextCounterAttempt(openCodeStorageCounterPath(sid))
}

func nextCounterAttempt(path string) int {
	prev := 0
	if raw, err := os.ReadFile(path); err == nil {
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(raw))); convErr == nil {
			prev = n
		}
	}
	next := prev + 1
	_ = os.WriteFile(path, []byte(strconv.Itoa(next)), 0o600)
	return next
}
