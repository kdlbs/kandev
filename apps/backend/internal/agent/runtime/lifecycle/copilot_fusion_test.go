package lifecycle

import (
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/settings/models"
)

func TestCopilotFusionLaunch(t *testing.T) {
	profile := copilotProcessProfile("fusion", "rev", t.TempDir())
	profile.Model = "auto"
	const preset = "--model fusion --fusion-tier high --reasoning-effort none"
	profile.CLIFlags = []models.CLIFlag{{Enabled: true, Flag: preset}}
	manager := newCopilotLifecycleManager(t, profile, &copilotSelectionReader{version: "1.0.129"})
	execution := buildCopilotProcessExecution(t, manager, profile, nil, t.TempDir(), false, "")
	if strings.Count(strings.Join(execution.AgentArgs, " "), preset) != 1 {
		t.Fatalf("unexpected launch args: %v", execution.AgentArgs)
	}
	profile.ConfigOptions = map[string]string{"reasoning_effort": "max"}
	if _, _, err := manager.resolveProfileLaunchTokens(profile, agents.CopilotACPAgentID); err == nil {
		t.Fatal("accepted saved reasoning effort alongside Fusion")
	}
	profile.ConfigOptions = nil
	profile.CLIPassthrough = true
	if _, _, err := manager.resolveProfileLaunchTokens(profile); err == nil {
		t.Fatal("accepted a Fusion preset in passthrough")
	}
	profile.CLIPassthrough = false
	for _, conflict := range []string{"--reasoning-effort=max", "--model other", "--auto-tier other", "--fusion-tier=other"} {
		profile.CLIFlags = []models.CLIFlag{{Enabled: true, Flag: preset}, {Enabled: true, Flag: conflict}}
		if _, _, err := manager.resolveProfileLaunchTokens(profile, agents.CopilotACPAgentID); err == nil {
			t.Errorf("accepted conflict %q", conflict)
		}
		profile.CLIFlags[0].Enabled = false
		if _, _, err := manager.resolveProfileLaunchTokens(profile, agents.CopilotACPAgentID); err != nil {
			t.Fatalf("disabled preset changed custom flag behavior: %v", err)
		}
	}
}
