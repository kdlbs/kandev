package orchestrator

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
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

	blocks := []models.SessionRecoveryBlock{
		{ID: "unsupported", Reason: "builtin_mcp_binding"},
		{ID: "unknown-prompt", Reason: unknownPromptOutcome},
		{ID: "unresolved-work", Reason: durableDeliveryUnresolvedReason},
	}
	for index := range blocks {
		block := &blocks[index]
		block.SessionID = session.ID
		block.IncarnationID = incarnationID
		block.ExpectedGeneration = generation
		block.State = models.RecoveryBlockOpen
		block.CreatedAt = time.Unix(int64(index+1), 0).UTC()
		require.NoError(t, repo.UpsertSessionRecoveryBlock(ctx, block))
	}

	require.NoError(t, service.resolveSessionRecoveryBlock(ctx, session.ID, sessionRecoveryActionContinueFromHistory))

	for _, expected := range blocks {
		stored, err := repo.GetSessionRecoveryBlock(ctx, expected.ID)
		require.NoError(t, err)
		require.Equal(t, expected.Reason, stored.Reason)
		if supportsHistoryContinuationReason(expected.Reason) {
			require.Equal(t, models.RecoveryBlockResolved, stored.State)
			require.Equal(t, sessionRecoveryActionContinueFromHistory, stored.AuthorizedAction)
			continue
		}
		require.Equal(t, models.RecoveryBlockOpen, stored.State)
		require.Empty(t, stored.AuthorizedAction)
	}
}
