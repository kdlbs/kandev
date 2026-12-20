package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
)

type concurrentAliasRepository struct {
	repository.BackgroundWorkRepository
	mu           sync.Mutex
	conflictOnce bool
}

func (r *concurrentAliasRepository) ReconcileBackgroundWorkloadAlias(
	ctx context.Context,
	target *models.BackgroundWorkload,
	sourceID string,
	expectedTargetRevision *int64,
	expectedSourceRevision int64,
) (*models.BackgroundWorkload, error) {
	r.mu.Lock()
	conflict := r.conflictOnce
	r.conflictOnce = false
	r.mu.Unlock()
	if !conflict {
		reconciler := r.BackgroundWorkRepository.(backgroundWorkloadAliasRepository)
		return reconciler.ReconcileBackgroundWorkloadAlias(
			ctx, target, sourceID, expectedTargetRevision, expectedSourceRevision,
		)
	}
	reconciler := r.BackgroundWorkRepository.(backgroundWorkloadAliasRepository)
	if _, err := reconciler.ReconcileBackgroundWorkloadAlias(
		ctx, target, sourceID, expectedTargetRevision, expectedSourceRevision,
	); err != nil {
		return nil, err
	}
	return nil, repository.ErrBackgroundWorkVersionConflict
}

func TestClaudeShellAliasRejectionKeepsProviderIdentity(t *testing.T) {
	t.Run("incompatible runs keep provider identity", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-reject-runs"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		fallback := claudeShellEntity(native, "terminal:terminal-1")
		origin := "turn-1"

		launch := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
		)
		launch.RunID = "run-launch"
		launch.Capabilities = claudeShellCaps("none", true)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
		require.NoError(t, err)

		initial := claudeShellAliasObservation(
			sessionID, native, shellID, fallback, origin, "Run tests", streams.RunStateRunning,
		)
		initial.RunID = "run-provider"
		initial.Capabilities = claudeShellCaps("snapshot", false)
		_, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, initial, taskID, sessionID)
		require.NoError(t, err)

		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		bound.Output = "retained job output"
		finishedAt := time.Now().UTC()
		bound.FinishedAt = &finishedAt
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, shellID, committed.WorkID,
			"a rejected merge must not settle the canonical launch")
		require.Empty(t, committed.ReplacedWorkIDs)
		launchRow, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Equal(t, string(streams.RunStateRunning), launchRow.State)
		providerRow, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.NotNil(t, providerRow)
		require.Equal(t, string(streams.RunStateEnded), providerRow.State)
		require.Equal(t, "retained job output", providerRow.Output)
	})

	t.Run("rekey rejection keeps provider identity", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-reject-rekey"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		otherCall := claudeShellEntity(native, "call-other")
		origin := "turn-1"
		require.NoError(t, repo.UpsertBackgroundWorkload(ctx, &models.BackgroundWorkload{
			ID: shellID, TaskID: taskID, SessionID: sessionID,
			Kind: string(streams.WorkloadKindShell), Title: "Run tests",
			State: string(streams.RunStateRunning), OriginTurnID: origin,
			SourceCallID: otherCall, SourceProvenance: models.BackgroundWorkProvenanceClaudeVerified,
			Capabilities: streams.EncodeWorkloadCapabilities(claudeShellCaps("snapshot", false)),
			Revision:     1,
		}))

		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, shellID, committed.WorkID,
			"a rejected rekey must leave the provider row authoritative")
		require.Empty(t, committed.ReplacedWorkIDs)
		canonical, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Nil(t, canonical)
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.NotNil(t, provider)
		require.Equal(t, otherCall, provider.SourceCallID,
			"a rejected rekey must preserve the observed provider source identity")
		require.Equal(t, string(streams.RunStateEnded), provider.State)

		replayed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.False(t, changed, "a rejected rekey replay must not rewrite the provider row")
		require.Equal(t, shellID, replayed.WorkID)
		require.Empty(t, replayed.ReplacedWorkIDs)
		canonical, err = repo.GetBackgroundWorkload(ctx, sessionID, callID)
		require.NoError(t, err)
		require.Nil(t, canonical)
		provider, err = repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.NotNil(t, provider)
		require.Equal(t, otherCall, provider.SourceCallID)
		require.Equal(t, string(streams.RunStateEnded), provider.State)
	})
}

func TestClaudeShellAliasRetiredIdentityPublication(t *testing.T) {
	t.Run("pair merge reports the retired provider identity", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-publish-pair"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		fallback := claudeShellEntity(native, "terminal:terminal-1")
		origin := "turn-1"

		launch := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
		)
		launch.Capabilities = claudeShellCaps("none", true)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
		require.NoError(t, err)
		initial := claudeShellAliasObservation(
			sessionID, native, shellID, fallback, origin, "Run tests", streams.RunStateRunning,
		)
		initial.Capabilities = claudeShellCaps("snapshot", false)
		_, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, initial, taskID, sessionID)
		require.NoError(t, err)

		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, callID, committed.WorkID)
		require.Equal(t, []string{shellID}, committed.ReplacedWorkIDs)
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Nil(t, provider)
	})
}

func TestClaudeShellAliasConcurrentCompletionRevalidatesCanonical(t *testing.T) {
	t.Run("pair completion", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-concurrent-pair"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		fallback := claudeShellEntity(native, "terminal:terminal-1")
		origin := "turn-1"

		launch := claudeShellAliasObservation(
			sessionID, native, callID, callID, origin, "Run tests", streams.RunStateRunning,
		)
		launch.Capabilities = claudeShellCaps("none", true)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, launch, taskID, sessionID)
		require.NoError(t, err)
		initial := claudeShellAliasObservation(
			sessionID, native, shellID, fallback, origin, "Run tests", streams.RunStateRunning,
		)
		initial.Capabilities = claudeShellCaps("snapshot", false)
		_, _, err = svc.RecordBackgroundWorkloadObservationWithResult(ctx, initial, taskID, sessionID)
		require.NoError(t, err)

		racing := &concurrentAliasRepository{
			BackgroundWorkRepository: repo,
			conflictOnce:             true,
		}
		svc.backgroundWork = racing
		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, callID, committed.WorkID)
		require.Equal(t, []string{shellID}, committed.ReplacedWorkIDs)
		require.Equal(t, streams.RunStateEnded, committed.State)
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Nil(t, provider)
	})

	t.Run("rekey completion", func(t *testing.T) {
		svc, ctx, taskID, sessionID, repo := newClaudeShellSession(t)
		native := "native-concurrent-rekey"
		callID := claudeShellEntity(native, "call-launch")
		shellID := claudeShellEntity(native, "shell:terminal-1")
		fallback := claudeShellEntity(native, "terminal:terminal-1")
		origin := "turn-1"

		initial := claudeShellAliasObservation(
			sessionID, native, shellID, fallback, origin, "Run tests", streams.RunStateRunning,
		)
		initial.Capabilities = claudeShellCaps("snapshot", false)
		_, _, err := svc.RecordBackgroundWorkloadObservationWithResult(ctx, initial, taskID, sessionID)
		require.NoError(t, err)

		racing := &concurrentAliasRepository{
			BackgroundWorkRepository: repo,
			conflictOnce:             true,
		}
		svc.backgroundWork = racing
		bound := claudeShellAliasObservation(
			sessionID, native, shellID, callID, origin, "Run tests", streams.RunStateEnded,
		)
		bound.Capabilities = claudeShellCaps("snapshot", false)
		committed, changed, err := svc.RecordBackgroundWorkloadObservationWithResult(
			ctx, bound, taskID, sessionID,
		)
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, callID, committed.WorkID)
		require.Equal(t, []string{shellID}, committed.ReplacedWorkIDs)
		require.Equal(t, streams.RunStateEnded, committed.State)
		provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
		require.NoError(t, err)
		require.Nil(t, provider)
	})
}
