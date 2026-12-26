package repoclone

import (
	"os/exec"
	"strings"
)

// ConfigureGitAuthCommand configures cmd to run a Git operation authenticated
// with basic auth scoped to the exact origin of cloneURL. The credential is
// injected through an ephemeral credential helper — never the command line,
// environment values, or (on Unix) disk — and the returned cleanup must run
// after the command completes. An empty username falls back to the standard
// HTTPS placeholder. Only HTTPS URLs are supported, matching the managed
// clone origin contract.
func ConfigureGitAuthCommand(cmd *exec.Cmd, cloneURL, username, password string) (func(), error) {
	origin, err := gitCredentialOrigin(cloneURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(username) == "" {
		username = "x-access-token"
	}
	return configureGitCommand(cmd, &cloneAuth{origin: origin, username: username, password: password})
}
