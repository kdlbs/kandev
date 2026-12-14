package orchestrator

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-UNDELIVERED-PROMPT-001.3, AC-PLATFORM-UNDELIVERED-PROMPT-001.4, AC-AGENTS-HARNESS-SESSION-CONTINUITY-002.2
func TestContinuationResolvesSupportedRecoveryBlocks(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-continuation-blocks", "session-continuation-blocks", "step-1")
	session, err := repo.GetTaskSession(ctx, "session-continuation-blocks")
	require.NoError(t, err)
	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	incarnationID, generation, err := service.recoverySessionIdentity(ctx, session.ID)
	require.NoError(t, err)

	blocks := []struct {
		block      models.SessionRecoveryBlock
		wantState  string
		wantAction string
	}{
		{
			block:     models.SessionRecoveryBlock{ID: "unsupported", Reason: "builtin_mcp_binding"},
			wantState: models.RecoveryBlockOpen,
		},
		{
			block:      models.SessionRecoveryBlock{ID: "unknown-prompt", Reason: unknownPromptOutcome},
			wantState:  models.RecoveryBlockResolved,
			wantAction: sessionRecoveryActionContinueFromHistory,
		},
		{
			block:      models.SessionRecoveryBlock{ID: "unresolved-work", Reason: durableDeliveryUnresolvedReason},
			wantState:  models.RecoveryBlockResolved,
			wantAction: sessionRecoveryActionContinueFromHistory,
		},
	}
	for index := range blocks {
		block := &blocks[index].block
		block.SessionID = session.ID
		block.IncarnationID = incarnationID
		block.ExpectedGeneration = generation
		block.State = models.RecoveryBlockOpen
		block.CreatedAt = time.Unix(int64(index), 0).UTC()
		require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, block))
	}

	require.NoError(t, service.resolveSessionRecoveryBlock(ctx, session.ID, sessionRecoveryActionContinueFromHistory))

	for _, expected := range blocks {
		stored, err := repo.GetSessionRecoveryBlock(ctx, expected.block.ID)
		require.NoError(t, err)
		require.Equal(t, expected.block.Reason, stored.Reason)
		require.Equal(t, expected.wantState, stored.State)
		require.Equal(t, expected.wantAction, stored.AuthorizedAction)
	}
}

// @covers AC-PLATFORM-UNDELIVERED-PROMPT-001.3, AC-PLATFORM-UNDELIVERED-PROMPT-001.4
func TestContinuationResolvesOnlyCapturedRecoveryBlocks(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedSession(t, repo, "task-continuation-snapshot", "session-continuation-snapshot", "step-1")
	session, err := repo.GetTaskSession(ctx, "session-continuation-snapshot")
	require.NoError(t, err)
	service := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	incarnationID, generation, err := service.recoverySessionIdentity(ctx, session.ID)
	require.NoError(t, err)
	existing := &models.SessionRecoveryBlock{
		ID: "continuation-snapshot-existing", SessionID: session.ID,
		IncarnationID: incarnationID, ExpectedGeneration: generation,
		Reason: durableDeliveryUnresolvedReason, State: models.RecoveryBlockOpen,
		CreatedAt: time.Unix(1, 0).UTC(),
	}
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, existing))

	captured, err := service.listHistoryContinuationBlocks(ctx, session.ID)
	require.NoError(t, err)
	require.Len(t, captured, 1)
	createdDuringPrompt := &models.SessionRecoveryBlock{
		ID: "continuation-snapshot-created-during-prompt", SessionID: session.ID,
		IncarnationID: incarnationID, ExpectedGeneration: generation,
		Reason: unknownPromptOutcome, State: models.RecoveryBlockOpen,
		CreatedAt: time.Unix(2, 0).UTC(),
	}
	require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, createdDuringPrompt))

	require.NoError(t, service.resolveHistoryContinuationBlocks(ctx, session.ID, captured))

	storedExisting, err := repo.GetSessionRecoveryBlock(ctx, existing.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockResolved, storedExisting.State)
	storedCreatedDuringPrompt, err := repo.GetSessionRecoveryBlock(ctx, createdDuringPrompt.ID)
	require.NoError(t, err)
	require.Equal(t, models.RecoveryBlockOpen, storedCreatedDuringPrompt.State)
}
