package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/agents"
	"github.com/kandev/kandev/internal/agent/managedruntime"
	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/stretchr/testify/require"
)

// catalogResetProfile is a native Codex app-server host profile. Codex
// app-server is the qualified task-discovery capability and has no in-process
// session reset, so a context reset restarts its process.
func catalogResetProfile() *AgentProfileInfo {
	return &AgentProfileInfo{
		ProfileID: "profile-reset-catalog", AgentName: agents.NewCodexAppServer(true).ID(),
		CLIFlags:      []settingsmodels.CLIFlag{{Flag: "--catalog before", Enabled: true}},
		CommandPrefix: `"/before wrapper" --`,
		EnvVars:       []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "before"}},
	}
}

func codexRuntimeSelection(version string) managedRuntimeSelectionStore {
	return managedRuntimeSelectionStore{found: true, selection: managedruntime.Selection{
		Package: agents.NewCodexAppServer(true).ManagedNPMRuntime().Package, Version: version,
	}}
}

// launchCatalogResetExecution launches a host session whose agentctl peer
// accepts a complete context-reset process restart.
func launchCatalogResetExecution(t *testing.T, profile *AgentProfileInfo) (*Manager, *countingProfileResolver, *restartMockAgentctlServer, *AgentExecution) {
	t.Helper()
	resolver := &countingProfileResolver{info: profile}
	manager, backend := newEnvironmentExecutionTestManagerWithProfileResolver(t, nil, resolver)
	require.NoError(t, manager.registry.Replace(agents.NewCodexAppServer(true)))
	manager.SetManagedRuntimeSelectionStore(codexRuntimeSelection("0.171.0"))
	mock := newRestartMockAgentctlServer(t, false, false)
	mock.supportsLaunchWrapper = true
	mock.newModelState = restartDefaultModelState()
	backend.client = createTestClient(t, mock.server.URL)
	t.Cleanup(backend.client.Close)
	return manager, resolver, mock, launchCatalogExecution(t, manager, profile.ProfileID, "")
}

// resetRestartCatalogEvidence restarts the process for a context reset and
// reads its refresh evidence against the profile's current saved source.
func resetRestartCatalogEvidence(t *testing.T, manager *Manager, execution *AgentExecution) sessioncatalog.ExecutionEvidence {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	require.NoError(t, manager.RestartAgentProcess(ctx, execution.ID))
	current, err := manager.CurrentCatalogSavedSource(ctx, execution.AgentProfileID)
	require.NoError(t, err)
	evidence, err := manager.CatalogRefreshExecution(ctx, execution.SessionID, current)
	require.NoError(t, err)
	require.True(t, evidence.Initialized, "the restarted process is initialized, so only its saved source decides")
	return evidence
}

// @covers AC-AGENTS-SESSION-CATALOG-001.1
// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogResetRestartKeepsOnlyAnUnchangedSavedSource(t *testing.T) {
	for name, test := range map[string]struct {
		edit    func(*AgentProfileInfo)
		runtime string
		current bool
	}{
		"unchanged profile": {runtime: "0.171.0", current: true},
		"CLI flags": {runtime: "0.171.0", edit: func(p *AgentProfileInfo) {
			p.CLIFlags = []settingsmodels.CLIFlag{{Flag: "--catalog after", Enabled: true}}
		}},
		"wrapper": {runtime: "0.171.0", edit: func(p *AgentProfileInfo) {
			p.CommandPrefix = `"/after wrapper" --`
		}},
		"runtime selection": {runtime: "0.169.0"},
	} {
		t.Run(name, func(t *testing.T) {
			profile := catalogResetProfile()
			manager, resolver, _, execution := launchCatalogResetExecution(t, profile)
			edited := *profile
			if test.edit != nil {
				test.edit(&edited)
			}
			resolver.info = &edited
			manager.SetManagedRuntimeSelectionStore(codexRuntimeSelection(test.runtime))

			evidence := resetRestartCatalogEvidence(t, manager, execution)
			require.Equal(t, test.current, evidence.SavedSourceCurrent)
		})
	}
}

// @covers AC-AGENTS-SESSION-CATALOG-001.7
func TestSessionCatalogResetRestartKeepsADriftedProcessUnverified(t *testing.T) {
	profile := catalogResetProfile()
	manager, resolver, mock, execution := launchCatalogResetExecution(t, profile)
	edited := *profile
	edited.EnvVars = []settingsmodels.ProfileEnvVar{{Key: "ACCOUNT_SCOPE", Value: "after"}}
	resolver.info = &edited

	for restart := 1; restart <= 2; restart++ {
		evidence := resetRestartCatalogEvidence(t, manager, execution)
		_, _, env := mock.getConfiguredProcess()
		require.Equal(t, "before", env["ACCOUNT_SCOPE"], "a reset restart reuses the launch environment snapshot")
		require.False(t, evidence.SavedSourceCurrent,
			"restart %d: a process still running launch-time environment bindings is not current", restart)
	}
}
