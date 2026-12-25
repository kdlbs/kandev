package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestReleaseProvisionalTurnKeepsMissingTurn(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	setupTestTask(t, repo)
	sessionID := setupTestSession(t, repo)

	outcome, err := svc.ReleaseProvisionalTurn(ctx, sessionID, "turn-already-released")
	require.NoError(t, err)
	require.Equal(t, models.ProvisionalTurnKept, outcome)
}
