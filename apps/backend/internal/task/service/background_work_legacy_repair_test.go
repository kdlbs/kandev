package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func setClaudeShellLegacyCapabilities(
	t *testing.T,
	repo interface {
		GetBackgroundWorkload(context.Context, string, string) (*models.BackgroundWorkload, error)
		UpsertBackgroundWorkload(context.Context, *models.BackgroundWorkload) error
	},
	ctx context.Context,
	sessionID, launchID, providerID string,
	launchCaps, providerCaps string,
) {
	t.Helper()
	for id, raw := range map[string]string{launchID: launchCaps, providerID: providerCaps} {
		row, err := repo.GetBackgroundWorkload(ctx, sessionID, id)
		require.NoError(t, err)
		require.NotNil(t, row)
		row.Capabilities = raw
		require.NoError(t, repo.UpsertBackgroundWorkload(ctx, row))
	}
}

func legacyShellActiveAndHistory(rows []*models.BackgroundWorkload) (active, history int) {
	for _, row := range rows {
		if row == nil {
			continue
		}
		if streams.RunState(row.State).IsTerminal() {
			history++
			continue
		}
		if row.State == string(streams.RunStateRunning) || row.State == string(streams.RunStateWaiting) {
			active++
		}
	}
	return active, history
}

const (
	productionLaunchCapabilities = `{"discovery":"events_only","output":"none","transcript":false,"parentage":false,"reasoning_summary":false,"attributable_usage":false}`
	productionShellCapabilities  = `{"discovery":"snapshot","output":"snapshot","transcript":true,"parentage":false,"reasoning_summary":false,"attributable_usage":false}`
)

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeShellLegacyRepairRequiresPositiveIdentity(t *testing.T) {
	type pairSeed struct {
		name      string
		native    string
		callID    string
		shellID   string
		foreign   bool
		malformed bool
	}
	cases := []pairSeed{
		{
			name:   "unencoded legacy ids stay separate",
			native: "unused", callID: "plain-tool-call", shellID: "independent-work",
		},
		{
			name:   "malformed native prefix stays separate",
			native: "unused", callID: `"unterminated:call`, shellID: `"unterminated:shell:work`,
			malformed: true,
		},
		{
			name:    "encoded mismatched native sessions stay separate",
			native:  "native-a",
			callID:  claudeShellEntity("native-a", "call-launch"),
			shellID: claudeShellEntity("native-b", "shell:terminal"),
		},
		{
			name:    "encoded non-shell entity stays separate",
			native:  "native-a",
			callID:  claudeShellEntity("native-a", "call-launch"),
			shellID: claudeShellEntity("native-a", "subagent:child"),
		},
		{
			name:    "encoded foreign capability attribution stays separate",
			native:  "native-foreign",
			callID:  claudeShellEntity("native-foreign", "call-launch"),
			shellID: claudeShellEntity("native-foreign", "shell:terminal"),
			foreign: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
			seedClaudeShellLegacyPair(
				t, repo, taskID, sessionID, tc.native, tc.callID, tc.shellID, "turn-1", "Run tests",
			)
			if tc.foreign {
				provider, err := repo.GetBackgroundWorkload(ctx, sessionID, tc.shellID)
				require.NoError(t, err)
				provider.Capabilities = streams.EncodeWorkloadCapabilities(claudeShellCaps("snapshot", false))
				provider.Revision++
				require.NoError(t, repo.UpsertBackgroundWorkload(ctx, provider))
			}
			require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
				ID: claudeShellEntity("native-unrelated", "shell:other"), TaskID: taskID, SessionID: sessionID,
				Kind: string(streams.WorkloadKindShell), Title: "Unrelated job",
				State: string(streams.RunStateRunning), OriginTurnID: "turn-other",
				SourceCallID: claudeShellEntity("native-unrelated", "call-other"), Revision: 1,
			}))
			beforeLaunch, err := repo.GetBackgroundWorkload(ctx, sessionID, tc.callID)
			require.NoError(t, err)
			beforeProvider, err := repo.GetBackgroundWorkload(ctx, sessionID, tc.shellID)
			require.NoError(t, err)

			rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
			require.NoError(t, err)
			require.Len(t, rows, 3, "unclassified or foreign pair must remain separate")

			launch, err := repo.GetBackgroundWorkload(ctx, sessionID, tc.callID)
			require.NoError(t, err)
			require.Equal(t, string(streams.RunStateRunning), launch.State)
			require.Equal(t, beforeLaunch.Revision, launch.Revision)
			provider, err := repo.GetBackgroundWorkload(ctx, sessionID, tc.shellID)
			require.NoError(t, err)
			require.Equal(t, string(streams.RunStateEnded), provider.State)
			require.Equal(t, beforeProvider.Revision, provider.Revision)
			require.Equal(t, "retained job output", provider.Output)
			unrelated, err := repo.GetBackgroundWorkload(ctx, sessionID, claudeShellEntity("native-unrelated", "shell:other"))
			require.NoError(t, err)
			require.Equal(t, "Unrelated job", unrelated.Title)
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeShellLegacyRepairProductionCapabilities(t *testing.T) {
	t.Run("exact terminal entity matches launch call and reconciles", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native"
		callID := claudeShellEntity(native, "toolu_example")
		shellID := claudeShellEntity(native, "shell:toolu_example")
		seedClaudeShellLegacyPair(t, repo, taskID, sessionID, native, callID, shellID, "turn-1", "Run tests")
		setClaudeShellLegacyCapabilities(
			t, repo, ctx, sessionID, callID, shellID,
			productionLaunchCapabilities, productionShellCapabilities,
		)

		rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, rows, 1, "production-shaped incident pair must converge to one job")
		work := rows[0]
		require.Equal(t, callID, work.ID)
		require.Equal(t, callID, work.SourceCallID)
		require.Equal(t, "turn-1", work.OriginTurnID)
		require.Equal(t, string(streams.RunStateEnded), work.State)
		require.Nil(t, work.ExitCode)
		require.Equal(t, "retained job output", work.Output)
		require.True(t, work.Revision > 1)
		caps, ok := streams.DecodeWorkloadCapabilities(work.Capabilities)
		require.True(t, ok)
		require.Equal(t, claudeShellDiscoverySnapshot, caps.Discovery)
		require.Equal(t, claudeShellDiscoverySnapshot, caps.Output)
		require.True(t, caps.Transcript)
		active, history := legacyShellActiveAndHistory(rows)
		require.Zero(t, active, "repaired incident pair must leave zero active jobs")
		require.Equal(t, 1, history, "repaired incident pair must leave one history job")
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Nil(t, provider)
	})

	t.Run("mismatched terminal sibling stays separate", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native"
		callID := claudeShellEntity(native, "toolu_example")
		siblingID := claudeShellEntity(native, "shell:toolu_other")
		seedClaudeShellLegacyPair(t, repo, taskID, sessionID, native, callID, siblingID, "turn-1", "Run tests")
		setClaudeShellLegacyCapabilities(
			t, repo, ctx, sessionID, callID, siblingID,
			productionLaunchCapabilities, productionShellCapabilities,
		)

		rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, rows, 2, "a sibling terminal with a different entity must stay separate")
		active, history := legacyShellActiveAndHistory(rows)
		require.Equal(t, 1, active)
		require.Equal(t, 1, history)
		launch, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), launch.State)
		require.Equal(t, int64(1), launch.Revision)
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, siblingID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateEnded), provider.State)
		require.Equal(t, int64(1), provider.Revision)
		require.Equal(t, "retained job output", provider.Output)
	})

	t.Run("matching terminal entity with foreign capability split stays separate", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native"
		callID := claudeShellEntity(native, "toolu_example")
		shellID := claudeShellEntity(native, "shell:toolu_example")
		seedClaudeShellLegacyPair(t, repo, taskID, sessionID, native, callID, shellID, "turn-1", "Run tests")
		setClaudeShellLegacyCapabilities(
			t, repo, ctx, sessionID, callID, shellID,
			streams.EncodeWorkloadCapabilities(claudeShellCaps("none", true)),
			productionShellCapabilities,
		)

		rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, rows, 2, "capability attribution must agree with the entity binding")
		active, history := legacyShellActiveAndHistory(rows)
		require.Equal(t, 1, active)
		require.Equal(t, 1, history)
	})

	t.Run("duplicate provider rows for one launch stay separate", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native"
		callID := claudeShellEntity(native, "toolu_example")
		shellID := claudeShellEntity(native, "shell:toolu_example")
		otherProviderID := claudeShellEntity(native, "shell:toolu_other")
		seedClaudeShellLegacyPair(t, repo, taskID, sessionID, native, callID, shellID, "turn-1", "Run tests")
		setClaudeShellLegacyCapabilities(
			t, repo, ctx, sessionID, callID, shellID,
			productionLaunchCapabilities, productionShellCapabilities,
		)
		require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
			ID: otherProviderID, TaskID: taskID, SessionID: sessionID,
			Kind: string(streams.WorkloadKindShell), Title: "Run tests",
			State: string(streams.RunStateEnded), OriginTurnID: "turn-1",
			SourceCallID: callID, Capabilities: productionShellCapabilities,
			Output: "duplicate provider output", Revision: 1,
		}))

		rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
		require.NoError(t, err)
		require.Len(t, rows, 3, "a launch with multiple provider rows is ambiguous")
		launch, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), launch.State)
		require.Equal(t, int64(1), launch.Revision)
		active, history := legacyShellActiveAndHistory(rows)
		require.Equal(t, 1, active)
		require.Equal(t, 2, history)
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeShellLegacyRepairPositiveIncidentIdentity(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
	native := "native-legacy-incident"
	callID := claudeShellEntity(native, "call-launch")
	shellID := claudeShellEntity(native, "shell:terminal-1")
	seedClaudeShellLegacyPair(t, repo, taskID, sessionID, native, callID, shellID, "turn-1", "Run tests")

	rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 1, "exact incident legacy identity must still repair")
	work := rows[0]
	require.Equal(t, callID, work.ID)
	require.Equal(t, callID, work.SourceCallID)
	require.Equal(t, "turn-1", work.OriginTurnID)
	require.Equal(t, string(streams.RunStateEnded), work.State)
	require.Nil(t, work.ExitCode)
	require.Equal(t, "retained job output", work.Output)
	require.True(t, work.Revision > 1)
	provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
	require.NoError(t, err)
	require.Nil(t, provider)
}
