package main

import (
	"fmt"
	"os"

	acp "github.com/coder/acp-go-sdk"
)

const utilityFailureMarkerEnv = "E2E_MOCK_AGENT_FAIL_ONCE_FILE"

// handleConfiguredOnceFailure returns one classified provider error for the profile that
// configures a marker file path, then succeeds on later attempts. Utility
// fallback E2E assigns the marker only to the first candidate so a second
// provider/profile can complete the same logical utility call.
func (a *mockAgent) handleConfiguredOnceFailure() (acp.PromptResponse, error, bool) {
	marker := os.Getenv(utilityFailureMarkerEnv)
	if marker == "" {
		return acp.PromptResponse{}, nil, false
	}
	if _, err := os.Stat(marker); err == nil {
		return acp.PromptResponse{}, nil, false
	}
	if err := os.WriteFile(marker, []byte("failed-once\n"), 0o600); err != nil {
		return acp.PromptResponse{}, fmt.Errorf("write utility failure marker: %w", err), true
	}
	return acp.PromptResponse{}, &acp.RequestError{Code: -32603, Message: "provider temporarily unavailable"}, true
}
