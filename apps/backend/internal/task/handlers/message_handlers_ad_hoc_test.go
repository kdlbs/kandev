package handlers

import (
	"testing"

	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestAdHocChat(t *testing.T) {
	repo, _, h := newReadyInitialTaskBriefHarness(t, "brief")
	session := repo.sessions[repo.primaryID]
	current := &dto.GetTaskSessionResponse{Session: dto.FromTaskSession(session)}
	session.Metadata = map[string]any{models.SessionMetaKeyAdHoc: true}
	session.State = models.TaskSessionStateCompleted
	repo.primaryID = "replacement"
	repo.sessions[repo.primaryID] = &models.TaskSession{ID: repo.primaryID, TaskID: session.TaskID, State: models.TaskSessionStateRunning}
	_, err := h.resolveSessionAfterTurnStart(t.Context(), session.TaskID, session.ID, current)
	require.Error(t, err)
}
