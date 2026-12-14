package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

// A question superseded between the active and unanswered reads appears in
// both pages. It must be listed once, labelled unanswered, and count once.
func TestHandleListPendingQuestionsIncludeUnansweredListsSupersededOnce(t *testing.T) {
	svc, _ := newTestTaskService(t)
	lister := newUnansweredLister()
	lister.page.Bundles = append(lister.page.Bundles, models.ClarificationBundleSummary{
		PendingID: "unanswered-1", TaskID: "task-b", SessionID: "session-b", CreatedAt: unansweredListBase,
	})
	h := &Handlers{taskSvc: svc, clarificationBundles: lister, logger: testLogger(t)}
	h.SetUnansweredClarificationBundleLister(lister)

	resp, err := h.handleListPendingQuestions(context.Background(), makeWSMessage(t, ws.ActionMCPListPendingQuestions, map[string]interface{}{
		"include_unanswered": true,
	}))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeResponse, resp.Type)
	var body listPendingQuestionsResponse
	require.NoError(t, json.Unmarshal(resp.Payload, &body))
	require.Equal(t, 2, body.Count)
	require.Len(t, body.Bundles, 2)
	require.Equal(t, "unanswered-1", body.Bundles[0].PendingID)
	require.Equal(t, pendingQuestionStateUnanswered, body.Bundles[0].State)
	require.Equal(t, "active-1", body.Bundles[1].PendingID)
	require.Equal(t, pendingQuestionStateActive, body.Bundles[1].State)
}
