package gitsync

import (
	"os"
	"strings"
)

const (
	// gitCredentialUserEnv and gitCredentialTokenEnv carry the HTTPS
	// credential to the git child process; the inline helper below reads
	// them, so the token never appears in a URL, argv, or the helper string.
	gitCredentialUserEnv  = "KANDEV_GIT_SYNC_CREDENTIAL_USERNAME"
	gitCredentialTokenEnv = "KANDEV_GIT_SYNC_CREDENTIAL_TOKEN"
	// gitCredentialHelperCommand is the inline credential helper: it answers
	// only "get" requests and emits the credential from its environment.
	gitCredentialHelperCommand = `!f() { if [ "$1" = get ]; then printf 'username=%s\npassword=%s\n' "$` +
		gitCredentialUserEnv + `" "$` + gitCredentialTokenEnv + `"; fi; }; f`
)

// Credential is the username/token pair for an authenticated HTTPS git
// source.
type Credential struct {
	Username string
	Token    string
}

// cleanSyncEnvironment builds the restricted git child environment: ambient
// host-identity and git-config variables are stripped (the fetch authenticates
// with the backend host's SSH identities and no ambient credential helper),
// prompts are disabled, and system/global config is neutralized. SSH_AUTH_SOCK
// is kept so the host's agent works. Mirrors repoclone's cleanGitEnvironment.
func cleanSyncEnvironment() []string {
	env := withoutEnv(os.Environ(),
		"GIT_ASKPASS", "SSH_ASKPASS", "GIT_SSH", "GIT_SSH_COMMAND",
		"GIT_CONFIG", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS",
		"GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM",
		gitCredentialUserEnv, gitCredentialTokenEnv,
	)
	return append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
	)
}

// gitEnvironment is cleanSyncEnvironment plus the credential helper wiring
// for an authenticated HTTPS credential. An empty or malformed credential
// (embedded newlines) injects nothing: the fetch then fails as requiring
// authentication instead of corrupting the environment.
func gitEnvironment(cred *Credential) []string {
	env := cleanSyncEnvironment()
	if !usableCredential(cred) {
		return env
	}
	return append(env,
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=credential.helper",
		"GIT_CONFIG_VALUE_0="+gitCredentialHelperCommand,
		gitCredentialUserEnv+"="+cred.Username,
		gitCredentialTokenEnv+"="+cred.Token,
	)
}

func usableCredential(cred *Credential) bool {
	if cred == nil || (cred.Username == "" && cred.Token == "") {
		return false
	}
	return !strings.ContainsAny(cred.Username, "\r\n") && !strings.ContainsAny(cred.Token, "\r\n")
}

// withoutEnv removes the given keys and every GIT_CONFIG_KEY_/GIT_CONFIG_VALUE_
// assignment from env.
func withoutEnv(env []string, keys ...string) []string {
	blocked := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		blocked[key] = struct{}{}
	}
	result := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if _, remove := blocked[key]; remove {
			continue
		}
		if strings.HasPrefix(key, "GIT_CONFIG_KEY_") || strings.HasPrefix(key, "GIT_CONFIG_VALUE_") {
			continue
		}
		result = append(result, entry)
	}
	return result
}
