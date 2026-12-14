package process

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types"
)

func TestCopilotAppTokenUsesPrivateChildEnvironment(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"COPILOT_GITHUB_TOKEN=legacy-token",
		"KANDEV_COPILOT_APP_GRANT=cpg_selector",
	}
	cmd := exec.Command("copilot")
	cmd.Env = append([]string(nil), base...)
	injectCopilotAppToken(cmd, &types.StartOptions{CopilotAppToken: "ghu_start_sentinel"})
	environment := envMap(cmd.Env)
	if environment["COPILOT_GITHUB_TOKEN"] != "ghu_start_sentinel" {
		t.Fatalf("COPILOT_GITHUB_TOKEN = %q", environment["COPILOT_GITHUB_TOKEN"])
	}
	if _, ok := environment["KANDEV_COPILOT_APP_GRANT"]; ok {
		t.Fatal("grant selector remained in child environment")
	}
	if !strings.Contains(strings.Join(base, "\n"), "COPILOT_GITHUB_TOKEN=legacy-token") ||
		!strings.Contains(strings.Join(base, "\n"), "KANDEV_COPILOT_APP_GRANT=cpg_selector") {
		t.Fatalf("base environment was mutated: %v", base)
	}
	scrubCopilotAppToken(cmd)
	if environment := envMap(cmd.Env); environment["COPILOT_GITHUB_TOKEN"] != "" {
		t.Fatal("managed token remained after start")
	}
}

func TestLegacyCopilotTokenSurvivesOrdinaryStart(t *testing.T) {
	cmd := exec.Command("copilot")
	cmd.Env = []string{"PATH=/usr/bin", "COPILOT_GITHUB_TOKEN=legacy-token"}
	injectCopilotAppToken(cmd, nil)
	if envMap(cmd.Env)["COPILOT_GITHUB_TOKEN"] != "legacy-token" {
		t.Fatal("legacy profile token was removed from an ordinary start")
	}
}

func envMap(env []string) map[string]string {
	values := make(map[string]string, len(env))
	for _, entry := range env {
		for index := 0; index < len(entry); index++ {
			if entry[index] == '=' {
				values[entry[:index]] = entry[index+1:]
				break
			}
		}
	}
	return values
}
