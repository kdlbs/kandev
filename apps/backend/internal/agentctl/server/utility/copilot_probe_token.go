package utility

import (
	"os/exec"
	"strings"
)

// applyCopilotProbeToken adds a managed Copilot App access token to the final
// probe child environment. The value is never merged into InferenceConfig.Env,
// so it cannot reach configure, installer, journal, or diagnostic data.
func applyCopilotProbeToken(cmd *exec.Cmd, token string) {
	token = strings.TrimSpace(token)
	if cmd == nil || token == "" {
		return
	}
	filtered := cmd.Env[:0]
	for _, entry := range cmd.Env {
		name, _, ok := strings.Cut(entry, "=")
		if ok && (strings.EqualFold(name, "COPILOT_GITHUB_TOKEN") ||
			strings.EqualFold(name, "KANDEV_COPILOT_APP_GRANT")) {
			continue
		}
		filtered = append(filtered, entry)
	}
	cmd.Env = filtered
	if token != "" {
		cmd.Env = append(cmd.Env, "COPILOT_GITHUB_TOKEN="+token)
	}
}
