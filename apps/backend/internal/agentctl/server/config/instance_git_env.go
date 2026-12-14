package config

import (
	"errors"
	"os"

	"github.com/kdlbs/kandev/apps/backend/internal/gitconfigenv"
	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

// CollectInstanceAgentEnvWithError inherits runtime tools and user configuration,
// while managed Git authorization must come from the instance request.
func CollectInstanceAgentEnvWithError(additional map[string]string) ([]string, error) {
	return collectAgentEnvWithError(additional, true)
}

// InstanceAgentEnvPolicy is the bounded child-process authentication policy.
// It carries key names and the resolved mode only, never values.
type InstanceAgentEnvPolicy struct {
	AuthMode               string
	AuthModeExplicit       bool
	AgentType              string
	ProviderEnvKeys        []string
	ProviderEnvKeyPrefixes []string
	ControllerEnvKeys      []string
	ControllerEnv          map[string]string
	CopilotGitIsolated     bool
}

// CollectInstanceAgentEnvWithPolicy composes the child environment under an
// explicit agent authentication policy. Managed mode clears inherited
// provider keys before applying resolved values; executor mode preserves the
// destination's provider environment and drops controller-supplied values.
func CollectInstanceAgentEnvWithPolicy(additional map[string]string, policy InstanceAgentEnvPolicy) ([]string, error) {
	if err := validateInstanceAgentAuthMode(policy.AuthMode); err != nil {
		return nil, err
	}
	return collectAgentEnvWithPolicy(additional, true, policy)
}

// CollectAgentEnvWithPolicy applies the same policy to a non-instance child.
func CollectAgentEnvWithPolicy(additional map[string]string, policy InstanceAgentEnvPolicy) ([]string, error) {
	if err := validateInstanceAgentAuthMode(policy.AuthMode); err != nil {
		return nil, err
	}
	return collectAgentEnvWithPolicy(additional, false, policy)
}

func validateInstanceAgentAuthMode(mode string) error {
	switch mode {
	case "", "managed", "executor":
		return nil
	default:
		return errors.New("invalid agent auth mode")
	}
}

// InstalledGitCredentialHelperPath captures runtime-installed tooling separately
// from session authorization. Agentctl itself implements the helper command.
func InstalledGitCredentialHelperPath() string {
	if path := os.Getenv(githubauth.CredentialHelperPathEnv); path != "" {
		return path
	}
	path, _ := os.Executable()
	return path
}

func withoutInheritedManagedGitAuthorization(env map[string]string) (map[string]string, error) {
	managed := env[githubauth.CredentialBrokerURLEnv] != "" || env[githubauth.CredentialLeaseEnv] != ""
	DeactivateManagedGitTools(env, env[githubauth.CredentialCLIShimDirEnv], env[githubauth.CredentialCLIBashEnvEnv])
	filtered, err := gitconfigenv.Filter(env, func(index int, entries []gitconfigenv.Entry) bool {
		return !githubauth.IsManagedGitCredentialConfigEntry(index, entries, managed) && !githubauth.IsHostGitHubCredentialHelperEntry(entries[index].Key, entries[index].Value)
	})
	if err != nil {
		return nil, errors.New("invalid inherited Git configuration")
	}
	helper, shim, bash := filtered[githubauth.CredentialHelperPathEnv], filtered[githubauth.CredentialCLIShimDirEnv], filtered[githubauth.CredentialCLIBashEnvEnv]
	githubauth.RemoveManagedCredentialEnvironment(filtered)
	for key, value := range map[string]string{githubauth.CredentialHelperPathEnv: helper, githubauth.CredentialCLIShimDirEnv: shim, githubauth.CredentialCLIBashEnvEnv: bash} {
		if value != "" {
			filtered[key] = value
		}
	}
	return filtered, nil
}
