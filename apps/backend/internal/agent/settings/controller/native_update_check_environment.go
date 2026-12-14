package controller

import (
	"runtime"
	"strings"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/remoteauth"
)

// nativeUpdateCheckCredentialEnvKeys is the shared conservative provider union
// plus credentials that some agents consume without declaring them through
// RemoteAuth. These values never select a release channel or package registry.
var nativeUpdateCheckCredentialEnvKeys = append(remoteauth.DefaultProviderEnvKeys(),
	"CODEX_API_KEY",
	"OPENCODE_CONFIG_CONTENT",
	"AZURE_OPENAI_API_KEY",
	"MISTRAL_API_KEY",
	"GOOGLE_CLOUD_ACCESS_TOKEN",
	"GOOGLE_CLOUD_TOKEN",
	"GOOGLE_OAUTH_ACCESS_TOKEN",
	"AWS_ACCESS_KEY_ID",
	"AWS_SECRET_ACCESS_KEY",
	"AWS_SESSION_TOKEN",
	"GITHUB_TOKEN",
	"GH_TOKEN",
	"GH_ENTERPRISE_TOKEN",
	"GITHUB_ENTERPRISE_TOKEN",
	"GITLAB_TOKEN",
)

var nativeUpdateCheckCredentialEnvKeySet = func() map[string]struct{} {
	keys := make(map[string]struct{}, len(nativeUpdateCheckCredentialEnvKeys))
	for _, key := range nativeUpdateCheckCredentialEnvKeys {
		keys[strings.ToUpper(key)] = struct{}{}
	}
	return keys
}()

// nativeUpdateCheckControlEnvPrefixes are reserved Kandev launch, agentctl,
// and provider-control namespaces. Their values belong to the host process and
// must not reach a trusted updater.
var nativeUpdateCheckControlEnvPrefixes = []string{"KANDEV_", "AGENTCTL_"}

const nativeUpdateCheckWindowsOS = "windows"

// nativeUpdateCheckEnvironment is the environment shared by the native update
// check and the harness-owned trusted updater. It preserves the install filter
// so workspace-injected npm values do not reach the child, then removes
// provider and control credentials before cache identity and launch.
func nativeUpdateCheckEnvironment() []string {
	return stripNativeUpdateCheckCredentials(filteredInstallEnv())
}

func stripNativeUpdateCheckCredentials(env []string) []string {
	windows := runtime.GOOS == nativeUpdateCheckWindowsOS
	filtered := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, ok := strings.Cut(entry, "=")
		if !ok || !nativeUpdateCheckCredentialKey(key, windows) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

func nativeUpdateCheckCredentialKey(key string, windows bool) bool {
	if windows {
		key = strings.ToUpper(key)
	}
	for _, prefix := range nativeUpdateCheckControlEnvPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	_, credential := nativeUpdateCheckCredentialEnvKeySet[key]
	return credential
}
