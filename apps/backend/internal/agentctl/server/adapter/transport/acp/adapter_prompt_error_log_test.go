package acp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
)

var promptErrorLogTestRun uint64

func TestPromptErrorDebugLog(t *testing.T) {
	if !shared.ACPDebugEnabled() {
		t.Skip("set KANDEV_DEBUG_AGENT_MESSAGES=true to test prompt error logging")
	}

	marker := fmt.Sprintf("debug-only-prompt-error-marker-%d", atomic.AddUint64(&promptErrorLogTestRun, 1))
	failure := sdk.NewInternalError(map[string]any{"details": marker})
	events, err := runCursorPromptFailure(t, cursorAgentID, failure, false)
	if err != nil {
		t.Fatalf("Prompt returned an error: %v", err)
	}

	for _, event := range events {
		encoded, err := json.Marshal(event)
		if err != nil {
			t.Fatalf("marshal emitted event: %v", err)
		}
		if strings.Contains(string(encoded), marker) {
			t.Fatalf("raw prompt error data reached an AgentEvent: %s", encoded)
		}
	}

	shared.FlushACPLogs()
	logPath := filepath.Join(acpTestDebugLogDir, "raw-acp-cursor-acp-session-handoff.jsonl")
	content, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read raw ACP log: %v", err)
	}
	var promptErrors int
	for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
		var entry struct {
			Event string `json:"event"`
			Data  struct {
				Code    int            `json:"code"`
				Message string         `json:"message"`
				Data    map[string]any `json:"data"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode raw ACP log entry: %v", err)
		}
		if entry.Event != "prompt_error" || entry.Data.Data["details"] != marker {
			continue
		}
		promptErrors++
		if entry.Data.Code != -32603 || entry.Data.Message != "Internal error" ||
			entry.Data.Data["details"] != marker {
			t.Fatalf("prompt_error data = %+v, want the remote RPC error", entry.Data)
		}
	}
	if promptErrors != 1 {
		t.Fatalf("prompt_error entries = %d, want exactly one", promptErrors)
	}
}
