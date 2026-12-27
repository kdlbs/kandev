package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

func claudeShellExactTerminalID(native, callDetail string) string {
	return claudeShellEntity(native, "shell:"+callDetail)
}

func seedVerifiedClaudeShellRow(
	t *testing.T,
	repo interface {
		UpsertBackgroundWorkload(context.Context, *models.BackgroundWorkload) error
	},
	row *models.BackgroundWorkload,
) {
	t.Helper()
	require.NoError(t, repo.UpsertBackgroundWorkload(context.Background(), row))
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1
// @covers AC-AGENTS-BACKGROUND-WORK-002.2
func TestClaudeShellExactTerminalOwnsLaunchOrigin(t *testing.T) {
	for _, origin := range []string{"", "turn-2"} {
		name := "empty update origin"
		if origin != "" {
			name = "other turn update origin"
		}
		t.Run(name, func(t *testing.T) {
			svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
			native := "native-exact-" + origin
			callDetail := "toolu_exact"
			callID := claudeShellEntity(native, callDetail)
			shellID := claudeShellExactTerminalID(native, callDetail)
			launchOrigin := "turn-1"

			launch := claudeShellAliasObservation(
				sessionID, native, callID, callID, launchOrigin, "Wait for checks", streams.RunStateRunning,
			)
			launch.Capabilities = claudeShellCaps("none", true)
			_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
			require.NoError(t, err)

			running := claudeShellAliasObservation(
				sessionID, native, shellID, callID, origin, "Wait for checks", streams.RunStateRunning,
			)
			running.Capabilities = claudeShellCaps("stream", false)
			committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, running, taskID, sessionID)
			require.NoError(t, err)
			require.Equal(t, callID, committed.WorkID)
			require.Equal(t, launchOrigin, committed.OriginTurnID)
			require.Equal(t, streams.RunStateRunning, committed.State)

			ended := claudeShellAliasObservation(
				sessionID, native, shellID, callID, origin, "Wait for checks", streams.RunStateEnded,
			)
			ended.Capabilities = claudeShellCaps("stream", false)
			ended.Output = "all checks passed"
			finishedAt := time.Now().UTC()
			ended.FinishedAt = &finishedAt
			committed, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, ended, taskID, sessionID)
			require.NoError(t, err)
			require.Equal(t, callID, committed.WorkID)
			require.Equal(t, streams.RunStateEnded, committed.State)
			require.Equal(t, launchOrigin, committed.OriginTurnID)
			require.Equal(t, "all checks passed", committed.Output)

			rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.Equal(t, callID, rows[0].ID)
			require.Equal(t, launchOrigin, rows[0].OriginTurnID)
			require.Equal(t, string(streams.RunStateEnded), rows[0].State)
			require.Equal(t, "all checks passed", rows[0].Output)
			provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
			require.NoError(t, err)
			require.Nil(t, provider)
		})
	}
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1
func TestClaudeShellVerifiedPairRepair(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
	native := "native-repair"
	launchA := claudeShellEntity(native, "toolu_a")
	shellA := claudeShellExactTerminalID(native, "toolu_a")
	launchB := claudeShellEntity(native, "toolu_b")
	shellB := claudeShellExactTerminalID(native, "toolu_b")
	origin := "turn-repair"
	startedAt := time.Now().UTC().Add(-time.Minute)
	finishedAt := time.Now().UTC()

	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: launchA, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "Wait for checks",
		State: string(streams.RunStateRunning), OriginTurnID: origin, SourceCallID: launchA,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("none", true)),
		StartedAt:        &startedAt, Revision: 1,
	})
	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: shellA, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "go test ./...",
		State: string(streams.RunStateEnded), OriginTurnID: "", SourceCallID: launchA,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("stream", false)),
		Output:           "retained verified output", StartedAt: &startedAt, FinishedAt: &finishedAt,
		Revision: 1,
	})
	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: launchB, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "Wait for more checks",
		State: string(streams.RunStateRunning), OriginTurnID: origin, SourceCallID: launchB,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("none", true)),
		StartedAt:        &startedAt, Revision: 1,
	})
	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: shellB, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "go test ./...",
		State: string(streams.RunStateRunning), OriginTurnID: "", SourceCallID: launchB,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("stream", false)),
		StartedAt:        &startedAt, Revision: 1,
	})

	rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 2, "each verified exact pair must converge to one job")
	byID := make(map[string]*models.BackgroundWorkload, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	repairedA := byID[launchA]
	require.NotNil(t, repairedA)
	require.Equal(t, string(streams.RunStateEnded), repairedA.State)
	require.Equal(t, "retained verified output", repairedA.Output)
	require.Equal(t, origin, repairedA.OriginTurnID)
	repairedB := byID[launchB]
	require.NotNil(t, repairedB)
	require.Equal(t, string(streams.RunStateRunning), repairedB.State)
	require.Equal(t, origin, repairedB.OriginTurnID)
	for _, sourceID := range []string{shellA, shellB} {
		source, err := repo.GetBackgroundWorkload(ctx, sessionID, sourceID)
		require.NoError(t, err)
		require.Nil(t, source)
	}

	revisions := map[string]int64{launchA: repairedA.Revision, launchB: repairedB.Revision}
	again, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, again, 2)
	for _, row := range again {
		require.Equal(t, revisions[row.ID], row.Revision, "a second read must not rewrite repaired rows")
	}
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2
func TestClaudeShellTitleSurvivesReplay(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
	native := "native-title"
	callID := claudeShellEntity(native, "toolu_title")
	origin := "turn-title"
	described := claudeShellAliasObservation(
		sessionID, native, callID, callID, origin, "Wait for all checks", streams.RunStateRunning,
	)
	described.Command = "go test ./..."
	described.Capabilities = claudeShellCaps("none", true)
	_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, described, taskID, sessionID)
	require.NoError(t, err)

	for _, state := range []streams.RunState{streams.RunStateRunning, streams.RunStateEnded} {
		replay := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "go test ./...", state,
		)
		replay.Command = "go test ./..."
		replay.Capabilities = claudeShellCaps("stream", false)
		if state != streams.RunStateRunning {
			replay.Output = "checks passed"
			finishedAt := time.Now().UTC()
			replay.FinishedAt = &finishedAt
		}
		_, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, replay, taskID, sessionID)
		require.NoError(t, err)
		stored, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		require.Equal(t, "Wait for all checks", stored.Title)
		require.Equal(t, "go test ./...", stored.Command)
	}
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2
func TestClaudeShellPlaceholderTitleFallsBackToCommand(t *testing.T) {
	svc, ctx, taskID, sessionID, _ := newClaudeShellSession(t)
	native := "native-placeholder"
	launch := claudeShellEntity(native, "toolu_placeholder")
	shell := claudeShellExactTerminalID(native, "toolu_placeholder")
	for _, title := range []string{"Terminal", "go test ./..."} {
		observation := claudeShellAliasObservation(
			sessionID, native, shell, launch, "turn-1", title, streams.RunStateRunning,
		)
		observation.Command = ""
		if title != "Terminal" {
			observation.Command = title
		}
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, observation, taskID, sessionID)
		require.NoError(t, err)
	}
	rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "go test ./...", rows[0].Title)
	require.Equal(t, "go test ./...", rows[0].Command)
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2
func TestClaudeShellVerifiedPairRepairReplacesPlaceholderTitle(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
	native := "native-placeholder-pair"
	launch := claudeShellEntity(native, "toolu_placeholder_pair")
	shell := claudeShellExactTerminalID(native, "toolu_placeholder_pair")
	startedAt := time.Now().UTC()
	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: launch, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "Terminal",
		State: string(streams.RunStateRunning), OriginTurnID: "turn-1", SourceCallID: launch,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("none", true)),
		StartedAt:        &startedAt, Revision: 1,
	})
	seedVerifiedClaudeShellRow(t, repo, &models.BackgroundWorkload{
		ID: shell, TaskID: taskID, SessionID: sessionID,
		Kind: string(streams.WorkloadKindShell), Title: "go test ./...", Command: "go test ./...",
		State: string(streams.RunStateRunning), OriginTurnID: "", SourceCallID: launch,
		SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
		Capabilities:     streams.EncodeWorkloadCapabilities(claudeShellCaps("stream", false)),
		StartedAt:        &startedAt, Revision: 1,
	})
	rows, err := svc.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "go test ./...", rows[0].Title)
	require.Equal(t, "go test ./...", rows[0].Command)
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3
func TestClaudeShellStopCapabilityFollowsNewestDeclaration(t *testing.T) {
	svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
	native := "native-stop-capability"
	callID := claudeShellEntity(native, "toolu_stop")
	origin := "turn-stop"
	launch := claudeShellAliasObservation(
		sessionID, native, callID, callID, origin, "Wait for checks", streams.RunStateRunning,
	)
	launch.Capabilities = claudeShellCaps("none", true)
	_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
	require.NoError(t, err)

	withdrawnCaps := streams.WorkloadCapabilities{
		Discovery: "snapshot", Output: "stream", Transcript: true,
		Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
			streams.WorkloadActionStop: {
				Supported: false, Available: false,
				Reason: string(streams.ActionReasonUnsupported),
			},
		},
	}
	update := claudeShellAliasObservation(
		sessionID, native, claudeShellExactTerminalID(native, "toolu_stop"), callID,
		origin, "Wait for checks", streams.RunStateRunning,
	)
	update.Capabilities = withdrawnCaps
	committed, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, update, taskID, sessionID)
	require.NoError(t, err)
	require.Equal(t, callID, committed.WorkID)
	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	caps, ok := streams.DecodeWorkloadCapabilities(stored.Capabilities)
	require.True(t, ok)
	require.False(t, caps.Actions[streams.WorkloadActionStop].Supported)
	require.False(t, caps.Actions[streams.WorkloadActionStop].Available)
}
