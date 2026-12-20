package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecuteScriptContextWindowEmitsUsageAndTrace(t *testing.T) {
	tracePath := filepath.Join(t.TempDir(), "trace.jsonl")
	t.Setenv("E2E_MOCK_AGENT_ACP_TRACE_FILE", tracePath)
	e, mock := newTestEmitter()
	resetState()

	executeScript(e, "", "e2e:context_window(120000, 1000000)")

	updates := mock.getUpdates()
	if len(updates) != 1 {
		t.Fatalf("expected one update, got %d", len(updates))
	}
	usage := updates[0].notification.Update.UsageUpdate
	if usage == nil || usage.Used != 120000 || usage.Size != 1000000 {
		t.Fatalf("usage update = %#v, want used=120000 size=1000000", usage)
	}
	trace, err := os.ReadFile(tracePath)
	if err != nil {
		t.Fatalf("read trace: %v", err)
	}
	for _, want := range []string{`"event":"context_window"`, `"used":"120000"`, `"size":"1000000"`} {
		if !strings.Contains(string(trace), want) {
			t.Fatalf("trace %s missing %s", trace, want)
		}
	}
}

func TestExecuteScriptContextWindowRejectsMalformedArguments(t *testing.T) {
	e, mock := newTestEmitter()
	resetState()

	executeScript(e, "", "e2e:context_window(120000)")

	updates := mock.getUpdates()
	if len(updates) != 1 || updates[0].notification.Update.AgentMessageChunk == nil {
		t.Fatalf("updates = %#v, want one script error message", updates)
	}
}
