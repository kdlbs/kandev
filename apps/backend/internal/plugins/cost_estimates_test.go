package plugins

import (
	"testing"

	taskmodels "github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestCostEstimateRoutes(t *testing.T) {
	r, s, _ := newUserStateTestRouter(t)
	installUserStatePlugin(t, s, "kandev-plugin-voice", true)
	_, err := s.Install(t.Context(), liveUsageActionPackage(t))
	require.NoError(t, err)
	s.taskData = &fakeTaskDataSource{
		tasksByID:      map[string]*taskmodels.Task{"t": {ID: "t", WorkspaceID: "w"}},
		sessionsByTask: map[string][]*taskmodels.TaskSession{"t": {{ID: "s", TaskID: "t"}}},
	}
	const write = "/api/plugins/kandev-plugin-voice/cost-estimates"
	const read = "/api/plugins/kandev-plugin-live-cost/cost-estimates"
	const scope = "?scope=session&taskId=t&sessionId=s"
	const event = `{"id":"resp_a","taskId":"t","sessionId":"s","model":"voice","nanoUsd":15000000}`
	for _, body := range []string{event, event} {
		resp := userStateReq(r, "POST", write, "alice", body)
		require.Equal(t, 204, resp.Code, resp.Body.String())
	}
	require.Equal(t, 404, userStateReq(r, "POST", write, "alice", `{"id":"missing","attach":true,"taskId":"t"}`).Code)
	require.Equal(t, 409, userStateReq(r, "POST", write, "alice", `{"id":"resp_a","attach":true,"taskId":"t"}`).Code)
	require.Equal(t, 403, userStateReq(r, "POST", read, "alice", event).Code)
	require.Equal(t, 403, userStateReq(r, "GET", write+scope, "alice", "").Code)
	require.Equal(t, 400, userStateReq(r, "POST", write, "alice", `{"id":"x","model":"a","text":"private"}`).Code)
	require.Equal(t, 404, userStateReq(r, "POST", write, "alice", `{"id":"x","model":"a","taskId":"t","sessionId":"wrong"}`).Code)
	resp := userStateReq(r, "GET", read+scope, "alice", "")
	require.Equal(t, 200, resp.Code)
	require.Contains(t, resp.Body.String(), `"nanoUsd":15000000`)
	require.JSONEq(t, "[]", userStateReq(r, "GET", read+scope, "bob", "").Body.String())
	require.Equal(t, 204, userStateReq(r, "DELETE", write, "alice", "").Code)
	require.JSONEq(t, "[]", userStateReq(r, "GET", read+scope, "alice", "").Body.String())
}
