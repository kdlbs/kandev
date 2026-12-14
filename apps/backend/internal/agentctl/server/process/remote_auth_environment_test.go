package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/server/config"
	"github.com/kdlbs/kandev/apps/backend/internal/githubauth"
)

func TestRemoteAuthModeConfigureAtomic(t *testing.T) {
	t.Parallel()

	overlay := map[string]string{
		"ANTHROPIC_API_KEY": "controller-managed",
		"HTTP_PROXY":        "http://proxy",
	}
	cfg := &config.InstanceConfig{
		AgentAuthMode:        "executor",
		AgentProviderEnvKeys: []string{"ANTHROPIC_API_KEY"},
	}

	filtered := filterConfiguredAgentAuthOverlay(overlay, cfg)

	require.NotContains(t, filtered, "ANTHROPIC_API_KEY")
	require.Equal(t, "http://proxy", filtered["HTTP_PROXY"])
}

func TestRemoteAuthModeConfigureRecomposesBothTransitions(t *testing.T) {
	t.Parallel()

	cfg := &config.InstanceConfig{
		AgentAuthMode:        "executor",
		AgentProviderEnvKeys: []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"},
		ControllerEnvKeys:    []string{"ANTHROPIC_API_KEY"},
		AgentEnv: []string{
			"ANTHROPIC_API_KEY=controller-managed",
			"HTTP_PROXY=http://proxy",
		},
		DestinationEnv: []string{
			"ANTHROPIC_API_KEY=destination-login",
			"ANTHROPIC_AUTH_TOKEN=destination-alt-login",
		},
	}

	executorBase := environmentMapFromSlice(configuredAgentAuthBase(cfg, "executor"))
	require.Equal(t, "destination-login", executorBase["ANTHROPIC_API_KEY"])
	require.Equal(t, "destination-alt-login", executorBase["ANTHROPIC_AUTH_TOKEN"])
	require.Equal(t, "http://proxy", executorBase["HTTP_PROXY"])

	cfg.AgentAuthMode = "managed"
	cfg.AgentAuthModeExplicit = true
	managedBase := environmentMapFromSlice(configuredAgentAuthBase(cfg, "executor"))
	require.NotContains(t, managedBase, "ANTHROPIC_API_KEY")
	require.Equal(t, "http://proxy", managedBase["HTTP_PROXY"])
}

func TestRemoteAuthModeConfigureIsolatesCopilotChildGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("BASH_ENV isolation is a POSIX shell contract")
	}
	t.Parallel()

	env := []string{
		githubauth.CredentialCLIShimDirEnv + "=/kandev/shim",
		githubauth.CredentialCLIBashEnvEnv + "=/kandev/bash-env",
		"BASH_ENV=/kandev/bash-env",
		"PATH=/usr/bin:/kandev/shim",
		githubauth.CredentialBrokerURLEnv + "=https://broker.example",
	}
	cfg := &config.InstanceConfig{CopilotGitIsolated: true}

	isolated := environmentMapFromSlice(isolateConfiguredAgentGitPolicy(env, cfg))

	require.NotContains(t, isolated["PATH"], "/kandev/shim")
	require.NotEqual(t, "/kandev/bash-env", isolated["BASH_ENV"])
	require.Equal(t, "https://broker.example", isolated[githubauth.CredentialBrokerURLEnv])
}

func TestExecutorModeCopilotChildUsesRemoteGh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake gh fixture uses a POSIX shell")
	}
	destinationBin := t.TempDir()
	shimDir := t.TempDir()
	writeFakeGH := func(dir, body string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\nprintf %s "+body+"\n"), 0o755))
	}
	writeFakeGH(destinationBin, "destination-gh")
	writeFakeGH(shimDir, "kandev-shim-gh")

	canonical := map[string]string{
		"PATH":                             destinationBin + string(os.PathListSeparator) + shimDir,
		githubauth.CredentialCLIShimDirEnv: shimDir,
		githubauth.CredentialCLIBashEnvEnv: "/kandev/bash-env",
		"BASH_ENV":                         "/kandev/bash-env",
		"GH_TOKEN":                         "controller-managed-token",
		githubauth.CredentialBrokerURLEnv:  "https://broker.example",
	}
	config.ActivateManagedGitTools(canonical, shimDir, "/kandev/bash-env")
	cfg := &config.InstanceConfig{
		AgentAuthMode:        "executor",
		AgentProviderEnvKeys: []string{"GH_TOKEN"},
		AgentType:            "copilot-acp",
		CopilotGitIsolated:   true,
	}
	child := filterConfiguredAgentAuthOverlay(canonical, cfg)
	child = environmentMapFromSlice(isolateConfiguredAgentGitPolicy(sortedEnvironmentSlice(child), cfg))

	runGH := func(env map[string]string) string {
		t.Helper()
		cmd := exec.Command("sh", "-c", "gh")
		cmd.Env = sortedEnvironmentSlice(env)
		out, err := cmd.Output()
		require.NoError(t, err)
		return string(out)
	}
	require.Equal(t, "destination-gh", strings.TrimSpace(runGH(child)))
	require.NotContains(t, child, "GH_TOKEN")
	require.Equal(t, "kandev-shim-gh", strings.TrimSpace(runGH(canonical)),
		"the canonical instance environment keeps the managed shim for Git and shell operations")
}
