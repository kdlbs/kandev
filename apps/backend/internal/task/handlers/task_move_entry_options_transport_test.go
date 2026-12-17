package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	settingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	"github.com/kandev/kandev/internal/task/models"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type enabledProfiles struct{}

func (enabledProfiles) GetAgentProfile(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
	return &settingsmodels.AgentProfile{ID: id, Enabled: true}, nil
}

const moveOptionsTaskID = "task-move-options"

// newMoveOptionsHandlerTest seeds a task on "source" with a waiting primary
// session and a "target" step without auto-start, so every session override
// has a recipient.
func newMoveOptionsHandlerTest(t *testing.T) (*TaskHandlers, interface {
	GetTask(context.Context, string) (*models.Task, error)
}) {
	t.Helper()
	h, repo := newReorderHandlerTest(t, "source", moveOptionsTaskID)
	ctx := context.Background()
	now := time.Now().UTC()
	_, err := repo.DB().Exec(`INSERT INTO workflow_steps
		(id, workflow_id, name, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		"target", "wf-reorder-http", "Target", 1, now, now)
	require.NoError(t, err)
	h.service.SetWorkflowStepGetter(&reorderHandlerStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		"source": {ID: "source", WorkflowID: "wf-reorder-http", Name: "Source"},
		"target": {ID: "target", WorkflowID: "wf-reorder-http", Name: "Target", Position: 1},
	}})
	h.service.SetAgentProfileValidation(enabledProfiles{}, nil)
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-move-options", TaskID: moveOptionsTaskID, AgentProfileID: "profile-source",
		State: models.TaskSessionStateWaitingForInput, IsPrimary: true,
	}))
	return h, repo
}

// sendMove moves the task over HTTP or WebSocket and reports whether the
// transport accepted the request.
func sendMove(t *testing.T, h *TaskHandlers, transport, entryOptions string) bool {
	t.Helper()
	request := `{"id":"` + moveOptionsTaskID + `","workflow_id":"wf-reorder-http","workflow_step_id":"target",
		"entry_options":` + entryOptions + `}`
	if transport == "http" {
		gin.SetMode(gin.TestMode)
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Params = gin.Params{{Key: "id", Value: moveOptionsTaskID}}
		c.Request = httptest.NewRequest(http.MethodPost, "/tasks/"+moveOptionsTaskID+"/move", strings.NewReader(request))
		c.Request.Header.Set("Content-Type", "application/json")
		h.httpMoveTask(c)
		return rec.Code == http.StatusOK
	}
	reply, err := h.wsMoveTask(context.Background(), &ws.Message{
		ID: "move", Action: ws.ActionTaskMove, Payload: json.RawMessage(request),
	})
	require.NoError(t, err)
	return reply.Type != ws.MessageTypeError
}

// AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1: a move over either transport
// stores all six session overrides on the move marker, explicit false
// included, and an unknown option is refused before the task changes.
func TestMoveTaskEntryOptionsTransport(t *testing.T) {
	for _, transport := range []string{"http", "ws"} {
		t.Run(transport+"/overrides", func(t *testing.T) {
			h, repo := newMoveOptionsHandlerTest(t)
			require.True(t, sendMove(t, h, transport, `{
				"agent_profile_id": " profile-qa ", "model": " mock-smart ",
				"config_options": {"effort": " high "}, "session_mode": " plan ",
				"plan_mode": false, "auto_start": false
			}`))
			task, err := repo.GetTask(context.Background(), moveOptionsTaskID)
			require.NoError(t, err)
			require.Equal(t, "target", task.WorkflowStepID)
			marker, ok := task.Metadata[models.MetaKeyWorkflowMovePending].(map[string]interface{})
			require.True(t, ok, "the move stored no marker: %v", task.Metadata)
			options, ok := marker[models.WorkflowMoveMarkerOptionsField].(string)
			require.True(t, ok, "the marker holds no encoded options: %v", marker)
			require.JSONEq(t, `{
				"agent_profile_id": "profile-qa", "model": "mock-smart",
				"config_options": {"effort": "high"}, "session_mode": "plan",
				"plan_mode": false, "auto_start": false
			}`, options)
		})
		t.Run(transport+"/unknown option", func(t *testing.T) {
			h, repo := newMoveOptionsHandlerTest(t)
			require.False(t, sendMove(t, h, transport, `{"set_as_original": true}`))
			task, err := repo.GetTask(context.Background(), moveOptionsTaskID)
			require.NoError(t, err)
			require.Equal(t, "source", task.WorkflowStepID)
			require.NotContains(t, task.Metadata, models.MetaKeyWorkflowMovePending)
		})
	}
}
