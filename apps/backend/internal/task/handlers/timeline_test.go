package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
)

func timelineTool(id, status string) *models.Message {
	return &models.Message{ID: id, TaskSessionID: "sess-b", TurnID: "turn", Type: "tool_read",
		AuthorType: "agent", Content: "private tool body", Metadata: map[string]any{"tool_call_id": id, "status": status}}
}

func TestTimelineProjection(t *testing.T) {
	repo := &messageListRepo{}
	repo.turnWindow.Messages = []*models.Message{
		{ID: "reply", TaskSessionID: "sess-b", TurnID: "turn", Type: "message", Content: "answer"},
		timelineTool("second", "cancelled"),
		{ID: "resume", TaskSessionID: "sess-b", TurnID: "turn", Type: "status", Content: "Session resumed"},
		timelineTool("first", "failed"),
	}
	h := newMessageListHandlers(t, repo)
	c, rec := messageRequestAs(t, "user-b", "/messages?projection=timeline_v1&sort=desc", "sess-b")
	h.httpListMessages(c)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NotContains(t, rec.Body.String(), "private tool body")
	var result struct {
		Projection string `json:"projection"`
		Rows       []struct {
			ID        string `json:"id"`
			Count     int    `json:"count"`
			Failed    bool   `json:"failed"`
			Cancelled bool   `json:"cancelled"`
			Fold      bool   `json:"fold_eligible"`
		} `json:"rows"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	require.Equal(t, "timeline_v1", result.Projection)
	require.Len(t, result.Rows, 2)
	require.Equal(t, "turn-group-first", result.Rows[0].ID)
	require.Equal(t, 2, result.Rows[0].Count)
	require.True(t, result.Rows[0].Failed && result.Rows[0].Cancelled)
	require.False(t, result.Rows[0].Fold)
	reply, err := h.wsListMessages(context.Background(), &ws.Message{
		Action: ws.ActionMessageList, Payload: json.RawMessage(`{"session_id":"sess-b","projection":"timeline_v1","sort":"desc"}`),
	})
	require.NoError(t, err)
	require.JSONEq(t, rec.Body.String(), string(reply.Payload))
	c, rec = messageRequestAs(t, "user-b", "/messages?include_turns=true", "sess-b")
	h.httpListMessages(c)
	require.Contains(t, rec.Body.String(), "private tool body")
	require.NotContains(t, rec.Body.String(), "activity_group")
}

func TestTimelineMembers(t *testing.T) {
	repo := &messageListRepo{}
	repo.turnWindow.Messages = []*models.Message{timelineTool("b", "running"), timelineTool("a", "complete")}
	h := newMessageListHandlers(t, repo)
	c, rec := messageRequestAs(t, "user-b", "/messages?projection=timeline_v1", "sess-b")
	h.httpListMessages(c)
	var window struct {
		Rows []struct {
			Epoch string `json:"epoch"`
		} `json:"rows"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &window))
	require.Len(t, window.Rows, 1)
	epoch := window.Rows[0].Epoch
	require.NotEmpty(t, epoch)
	router := gin.New()
	h.registerHTTP(router)
	path := "/api/v1/task-sessions/sess-b/activity-groups/turn-group-a?limit=1&epoch=" + epoch
	read := func(user, suffix string, status int) string {
		c, rec := messageRequestAs(t, user, path+suffix, "sess-b")
		router.ServeHTTP(rec, c.Request)
		require.Equal(t, status, rec.Code, rec.Body.String())
		return rec.Body.String()
	}
	repo.turnWindow.Messages = []*models.Message{timelineTool("c", "running"), timelineTool("b", "complete"), timelineTool("a", "complete")}
	require.Contains(t, read("user-b", "&before=c", 200), `"id":"b"`)
	require.Contains(t, read("user-b", "&after=a", 200), `"id":"b"`)
	require.Contains(t, read("user-b", "&around=a", 200), `"id":"a"`)
	read("user-b", "&around=foreign", 404)
	read("user-a", "", 404)
	repo.turnWindow.Messages = repo.turnWindow.Messages[2:]
	read("user-b", "", 409)
	repo.turnWindow.Messages = []*models.Message{timelineTool("b", "complete")}
	read("user-b", "", 404)
	c, rec = messageRequestAs(t, "user-b", "/messages?projection=timeline_v1&around=b", "sess-b")
	h.httpListMessages(c)
	require.Equal(t, 200, rec.Code)
	require.Contains(t, rec.Body.String(), `"path":["turn-group-b","b"]`)
}
