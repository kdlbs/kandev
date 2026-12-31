package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	acp "github.com/coder/acp-go-sdk"
)

// Some providers, Codex among them, save a conversation only once it receives a
// prompt. This option makes the mock refuse to load one that never did.
const requirePromptedLoadEnv = "E2E_MOCK_AGENT_REQUIRE_PROMPTED_LOAD"

func requirePromptedLoad() bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv(requirePromptedLoadEnv)), "true")
}

// promptedMarkerPath lives on disk because the load arrives in another process.
func promptedMarkerPath(sid acp.SessionId) string {
	return filepath.Join(os.TempDir(), "mock-agent-prompted-"+filepath.Base(string(sid)))
}

func recordPromptedSession(sid acp.SessionId) {
	if !requirePromptedLoad() {
		return
	}
	if err := os.WriteFile(promptedMarkerPath(sid), nil, 0o600); err != nil {
		_, _ = fmt.Fprintf(logOutput, "mock-agent[%d]: record prompted session: %v\n", os.Getpid(), err)
	}
}

func unsavedSessionLoadError(sid acp.SessionId) error {
	if !requirePromptedLoad() {
		return nil
	}
	if _, err := os.Stat(promptedMarkerPath(sid)); err != nil {
		return fmt.Errorf("no rollout found for thread id %s", sid)
	}
	return nil
}
