package utility

import (
	"os/exec"
	"testing"
)

func TestApplyCopilotProbeTokenUsesPrivateChildEnvironment(t *testing.T) {
	cmd := exec.Command("copilot")
	cmd.Env = []string{"PATH=/usr/bin", "COPILOT_GITHUB_TOKEN=stale", "KANDEV_COPILOT_APP_GRANT=cpg"}
	applyCopilotProbeToken(cmd, "ghu_probe_sentinel")
	environment := map[string]string{}
	for _, entry := range cmd.Env {
		for index := 0; index < len(entry); index++ {
			if entry[index] == '=' {
				environment[entry[:index]] = entry[index+1:]
				break
			}
		}
	}
	if environment["COPILOT_GITHUB_TOKEN"] != "ghu_probe_sentinel" {
		t.Fatalf("COPILOT_GITHUB_TOKEN = %q", environment["COPILOT_GITHUB_TOKEN"])
	}
	if _, ok := environment["KANDEV_COPILOT_APP_GRANT"]; ok {
		t.Fatal("selector remained in child environment")
	}
}
