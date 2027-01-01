package hostutility

import "strings"

const copilotAppGrantEnvKey = "KANDEV_COPILOT_APP_GRANT"

// takeCopilotProbeToken moves a managed Copilot App access token out of the
// shared environment map. The probe request carries it separately so it is
// injected only at the child process boundary. A legacy literal or secret
// COPILOT_GITHUB_TOKEN stays in the environment unless the profile selected a
// managed grant, so older helpers and non-grant profiles keep working.
func takeCopilotProbeToken(env map[string]string, managed bool) string {
	selectorKey := findCopilotEnvKey(env, copilotAppGrantEnvKey)
	if selectorKey != "" {
		delete(env, selectorKey)
	}
	if !managed && selectorKey == "" {
		return ""
	}
	tokenKey := findCopilotEnvKey(env, "COPILOT_GITHUB_TOKEN")
	if tokenKey == "" {
		return ""
	}
	token := strings.TrimSpace(env[tokenKey])
	delete(env, tokenKey)
	return token
}

func findCopilotEnvKey(env map[string]string, key string) string {
	for candidate := range env {
		if strings.EqualFold(strings.TrimSpace(candidate), key) {
			return candidate
		}
	}
	return ""
}
