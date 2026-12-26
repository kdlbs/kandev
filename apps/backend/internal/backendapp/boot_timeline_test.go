package backendapp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/dto"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	userdto "github.com/kandev/kandev/internal/user/dto"
	"github.com/stretchr/testify/require"
)

func TestBootTimeline(t *testing.T) {
	h := newBootStateTestHarness(t)
	ctx := context.Background()
	workspaces, err := h.taskSvc.ListWorkspaces(ctx)
	require.NoError(t, err)
	result, err := h.taskSvc.CreateTask(ctx, &service.CreateTaskRequest{WorkspaceID: workspaces[0].ID, Title: "Timeline", IsEphemeral: true})
	require.NoError(t, err)
	session := &models.TaskSession{ID: "timeline-session", TaskID: result.Task.ID, State: models.TaskSessionStateRunning}
	require.NoError(t, h.taskRepo.CreateTaskSession(ctx, session))
	now := time.Now().UTC()
	require.NoError(t, h.taskRepo.CreateTurn(ctx, &models.Turn{ID: "timeline-turn", TaskID: result.Task.ID, TaskSessionID: session.ID, StartedAt: now}))
	for range 51 {
		require.NoError(t, h.taskRepo.CreateMessage(ctx, &models.Message{TaskID: session.TaskID, TaskSessionID: session.ID, TurnID: "timeline-turn", Type: "tool_read", AuthorType: "agent", Content: "hidden-operation-body", CreatedAt: now, UpdatedAt: now}))
	}
	require.NoError(t, h.taskRepo.CreateMessage(ctx, &models.Message{TaskID: session.TaskID, TaskSessionID: session.ID, TurnID: "timeline-turn", Type: "message", AuthorType: "agent", Content: "visible answer", CreatedAt: now.Add(time.Second), UpdatedAt: now.Add(time.Second)}))
	builder := bootStateBuilder{p: routeParams{taskSvc: h.taskSvc}}
	boot := func() map[string]any {
		return builder.taskDetailInitialState(ctx, result.Task, dto.FromTask(result.Task), []*models.TaskSession{session}, session, session.ID, userdto.UserSettingsResponse{}, false)
	}
	legacy := boot()
	require.NotContains(t, legacy, "timelineBoot")
	require.Contains(t, legacy, "messages")
	builder.timeline = true
	state := boot()
	require.NotContains(t, state, "messages")
	encoded, err := json.Marshal(state["timelineBoot"])
	require.NoError(t, err)
	require.Contains(t, string(encoded), `"projection":"timeline_v1"`)
	require.Contains(t, string(encoded), `"count":51`)
	require.Contains(t, string(encoded), "visible answer")
	require.NotContains(t, string(encoded), "hidden-operation-body")
	require.Contains(t, state, "turns")
	session.IsPassthrough = true
	require.NotContains(t, boot(), "timelineBoot")
	require.Contains(t, boot(), "messages")
}
