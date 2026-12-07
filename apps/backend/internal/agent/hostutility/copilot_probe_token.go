package hostutility

import "strings"

// takeCopilotProbeToken moves a managed Copilot App access token out of the
// shared environment map. The probe request carries it separately so it is
// injected only at the child process boundary.
func takeCopilotProbeToken(env map[string]string) string {
	token := ""
	for key := range env {
		if strings.EqualFold(strings.TrimSpace(key), "KANDEV_COPILOT_APP_GRANT") {
			delete(env, key)
			continue
		}
		if strings.EqualFold(strings.TrimSpace(key), "COPILOT_GITHUB_TOKEN") {
			token = strings.TrimSpace(env[key])
			delete(env, key)
		}
	}
	return token
}
