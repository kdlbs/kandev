package lifecycle

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/agents"
)

// TestAgentStateQualification is an opt-in harness for collecting executable
// evidence. It does not qualify a declaration by itself: AgentStateSpec.Qualified
// stays false until a credentialed turn, filesystem audit of the relocated and
// default stores, and a process-replacement native resume are recorded.
func TestAgentStateQualification(t *testing.T) {
	if os.Getenv("KANDEV_DURABLE_STATE_QUALIFY") != "1" {
		t.Skip("set KANDEV_DURABLE_STATE_QUALIFY=1 with disposable credentials and installed agent CLIs")
	}
	tests := []struct {
		name    string
		agent   agents.Agent
		command string
	}{
		{name: "claude-acp", agent: agents.NewClaudeACP(), command: "npx"},
		{name: "codex-acp", agent: agents.NewCodexACP(), command: "npx"},
		{name: "codex-app-server", agent: agents.NewCodexAppServer(true), command: "npx"},
		{name: "copilot-acp", agent: agents.NewCopilotACP(), command: "npx"},
		{name: "cursor-acp", agent: agents.NewCursorACP(), command: "cursor-agent"},
		{name: "omp-acp", agent: agents.NewOmpACP(), command: "omp"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spec := agents.StateSpecFor(test.agent)
			if spec == nil {
				t.Fatalf("%s has no durable state declaration", test.name)
			}
			credentialPresent := false
			for _, key := range spec.CredentialEnvVars {
				if strings.TrimSpace(os.Getenv(key)) != "" {
					credentialPresent = true
					break
				}
			}
			if !credentialPresent {
				t.Fatalf("%s: none of %v is set; the qualification matrix requires a disposable credential",
					test.name, spec.CredentialEnvVars)
			}
			if _, err := exec.LookPath(test.command); err != nil {
				t.Fatalf("%s: %s is not installed: %v", test.name, test.command, err)
			}
			if spec.MinRuntimeVersion == "" {
				t.Logf("%s: no explicit runtime floor; qualification evidence is the effective binary identity", test.name)
				return
			}
			if spec.RuntimePackage != "" {
				if _, ok := test.agent.(agents.ManagedNPMRuntimeAgent); !ok {
					t.Fatalf("%s declares a managed package but is not a managed npm agent", test.name)
				}
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, test.command, "--version").CombinedOutput()
			if err != nil {
				t.Fatalf("%s --version: %v (%s)", test.name, err, strings.TrimSpace(string(out)))
			}
			if strings.TrimSpace(string(out)) == "" {
				t.Fatalf("%s --version returned no version evidence", test.name)
			}
		})
	}
}
