package lifecycle

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/agent/agents"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func launchCatalogExecution(t *testing.T, manager *Manager, profileID, previousID string) *AgentExecution {
	t.Helper()
	ctx := context.Background()
	execution, err := manager.Launch(ctx, &LaunchRequest{
		TaskID: "task-current-inputs", SessionID: "session-current-inputs",
		AgentProfileID: profileID, ExecutorType: "local",
		PreviousExecutionID: previousID, ACPSessionID: "native-retained",
		EnvironmentResolutionRequired: true,
	})
	require.NoError(t, err)
	require.NoError(t, manager.executionStore.WithLock(execution.ID, func(current *AgentExecution) {
		current.setSessionInitialized(true)
		current.Status = v1.AgentStatusReady
	}))
	return execution
}

// @covers AC-AGENTS-SESSION-CATALOG-001.7
// @covers AC-AGENTS-SESSION-CATALOG-002.3
func TestSessionCatalogRefreshUsesCurrentLaunchSettings(t *testing.T) {
	ctx := context.Background()
	profile := &AgentProfileInfo{
		ProfileID: "profile-current-inputs", AgentName: "auggie",
		CLIFlags:      []settingsmodels.CLIFlag{{Flag: "--catalog before", Enabled: true}},
		CommandPrefix: `"/before wrapper" --`,
		EnvVars:       []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "before"}},
	}
	resolver := &countingProfileResolver{info: profile}
	manager, _ := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
	first := launchCatalogExecution(t, manager, profile.ProfileID, "")
	before, err := manager.CurrentCatalogSavedSource(ctx, profile.ProfileID)
	require.NoError(t, err)
	initial, err := manager.CatalogRefreshExecution(ctx, first.SessionID, before)
	require.NoError(t, err)
	require.True(t, initial.SavedSourceCurrent, "a process launched under the current saved source can be probed")

	for name, edit := range map[string]func(*AgentProfileInfo){
		"environment value": func(p *AgentProfileInfo) {
			p.EnvVars = []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "after"}}
		},
		"secret binding": func(p *AgentProfileInfo) {
			p.ProviderAPIKeySecretID = "rebound-secret"
		},
		"CLI flags": func(p *AgentProfileInfo) {
			p.CLIFlags = []settingsmodels.CLIFlag{{Flag: "--catalog after", Enabled: true}}
		},
		"wrapper": func(p *AgentProfileInfo) { p.CommandPrefix = `"/after wrapper" --` },
		"provider binding": func(p *AgentProfileInfo) {
			p.ProviderKind, p.ProviderBaseURL = "openai-compatible", "https://provider.invalid"
		},
	} {
		t.Run(name, func(t *testing.T) {
			edited := *profile
			edit(&edited)
			resolver.info = &edited
			t.Cleanup(func() { resolver.info = profile })
			after, err := manager.CurrentCatalogSavedSource(ctx, profile.ProfileID)
			require.NoError(t, err)
			stale, err := manager.CatalogRefreshExecution(ctx, first.SessionID, after)
			require.NoError(t, err)
			require.NotEqual(t, before, after)
			require.False(t, stale.SavedSourceCurrent, "saving inputs cannot rewrite the initialized process")
		})
	}

	edited := *profile
	edited.CLIFlags = []settingsmodels.CLIFlag{{Flag: "--catalog after", Enabled: true}}
	edited.CommandPrefix = `"/after wrapper" --`
	edited.EnvVars = []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "after"}}
	resolver.info = &edited
	after, err := manager.CurrentCatalogSavedSource(ctx, profile.ProfileID)
	require.NoError(t, err)
	require.NoError(t, manager.StopAgent(ctx, first.ID, false))
	resumed := launchCatalogExecution(t, manager, profile.ProfileID, first.ID)
	current, err := manager.CatalogRefreshExecution(ctx, resumed.SessionID, after)
	require.NoError(t, err)
	require.True(t, current.SavedSourceCurrent, "ordinary resume must use current environment, flags and wrapper")
	historical, err := manager.CatalogRefreshExecution(ctx, resumed.SessionID, before)
	require.NoError(t, err)
	require.False(t, historical.SavedSourceCurrent, "historical launch inputs must not govern the resumed process")

	manager.executionStore.UpdateStatus(resumed.ID, v1.AgentStatusStopped)
	stopped, err := manager.CatalogRefreshExecution(ctx, resumed.SessionID, after)
	require.NoError(t, err)
	require.False(t, stopped.Initialized, "a stopped process cannot receive a live catalog publication")
	require.False(t, stopped.SavedSourceCurrent)
}

// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogTaskDiscoveryRequiresCurrentRuntimeEvidence(t *testing.T) {
	ctx := context.Background()
	profile := &AgentProfileInfo{ProfileID: "profile-probe-owner", AgentName: "auggie"}
	manager, _ := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, &countingProfileResolver{info: profile})
	execution := launchCatalogExecution(t, manager, profile.ProfileID, "")
	evidence, err := manager.CatalogRefreshExecution(ctx, execution.SessionID, "")
	require.NoError(t, err)

	stale := evidence.Owner
	stale.AttemptID = "replaced-attempt"
	_, err = manager.DiscoverTaskCatalogCandidates(ctx, execution.SessionID, stale)
	require.True(t, errors.Is(err, sessioncatalog.ErrTaskProbeOwner), "a stale owner must not reach agentctl: %v", err)
	var accessErr *sessioncatalog.TaskProbeAccessError
	require.False(t, errors.As(err, &accessErr), "only the access check carries access provenance")

	_, err = manager.DiscoverTaskCatalogCandidates(ctx, execution.SessionID, evidence.Owner)
	require.True(t, errors.Is(err, sessioncatalog.ErrTaskProbeUnavailable), "absent handshake epoch evidence is unavailable, not a guessed owner: %v", err)
	require.False(t, errors.As(err, &accessErr), "a probe failure is not an access failure")

	lookup := errors.New("TOKEN=private-lookup-detail")
	manager.SetSessionAccessChecker(func(context.Context, string) error { return lookup })
	_, err = manager.DiscoverTaskCatalogCandidates(ctx, execution.SessionID, evidence.Owner)
	require.ErrorAs(t, err, &accessErr, "the access check failure keeps its provenance")
	require.ErrorIs(t, err, lookup, "the access check cause stays classifiable")
	require.NotContains(t, err.Error(), "private-lookup-detail")
}

// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogLaunchTokenReusesResolvedLaunchInputs(t *testing.T) {
	ctx := context.Background()
	versionRuns := writeCountingNativeOpenCodeFixture(t, "1.18.32")
	profile := &AgentProfileInfo{
		ProfileID: "profile-opencode-catalog", AgentName: agents.OpenCodeACPAgentID,
		CLIFlags:               []settingsmodels.CLIFlag{{Flag: "--catalog before", Enabled: true}},
		CommandPrefix:          `"/before wrapper" --`,
		EnvVars:                []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "before"}},
		ProviderAPIKeySecretID: "provider-secret",
	}
	resolver := &countingProfileResolver{info: profile}
	manager, _ := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
	manager.SetManagedRuntimeSelectionStore(nativeOpenCodeAdmissionManager("1.18.32").managedRuntimeSelections)
	agent, err := manager.resolveLaunchableAgent(profile.AgentName)
	require.NoError(t, err)
	launchToken := func(profile *AgentProfileInfo) string {
		t.Helper()
		before := versionRuns()
		commands, err := manager.buildAgentCommandWithContext(ctx, &LaunchRequest{}, profile, agent,
			agentruntime.RuntimeStandalone, true)
		require.NoError(t, err)
		require.Equal(t, 1, versionRuns()-before, "one standalone command build runs the native version probe once")
		require.NotEmpty(t, commands.catalogSavedSource)
		current, err := manager.CurrentCatalogSavedSource(ctx, profile.ProfileID)
		require.NoError(t, err)
		require.Equal(t, commands.catalogSavedSource, current,
			"the launch token and the fresh saved-source token agree for the same saved inputs")
		return current
	}
	literal := launchToken(profile)

	bound := *profile
	bound.EnvVars = append(slices.Clone(profile.EnvVars),
		settingsmodels.ProfileEnvVar{Key: "ACCOUNT_TOKEN", SecretID: "account-secret"})
	resolver.info = &bound
	secret := launchToken(&bound)
	require.NotEqual(t, literal, secret)

	rebound := bound
	rebound.EnvVars = []settingsmodels.ProfileEnvVar{
		{Key: "ACCOUNT_SCOPE", Value: "before"},
		{Key: "ACCOUNT_TOKEN", SecretID: "rebound-secret"},
	}
	resolver.info = &rebound
	after, err := manager.CurrentCatalogSavedSource(ctx, profile.ProfileID)
	require.NoError(t, err)
	require.NotEqual(t, secret, after, "rebinding an environment secret changes the saved source")
}

// writeCountingNativeOpenCodeFixture puts an opencode executable on PATH that
// answers the version probe and records each run.
func writeCountingNativeOpenCodeFixture(t *testing.T, version string) func() int {
	t.Helper()
	dir := t.TempDir()
	runs := filepath.Join(dir, "runs")
	name, body := "opencode", "#!/bin/sh\nprintf 'run\\n' >> '"+runs+"'\nprintf 'opencode "+version+"\\n'\n"
	if runtime.GOOS == "windows" {
		name, body = "opencode.cmd", "@echo run>>\""+runs+"\"\r\n@echo opencode "+version+"\r\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755))
	t.Setenv("PATH", dir)
	return func() int {
		data, err := os.ReadFile(runs)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		require.NoError(t, err)
		return strings.Count(string(data), "run")
	}
}
