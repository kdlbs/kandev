package backendapp

import (
	"net/http/httptest"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/common/config"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/webapp"
	"github.com/stretchr/testify/require"
)

func TestBootPRInboxUnavailableServicePreservesQuestions(t *testing.T) {
	h := newBootStateTestHarness(t)
	require.NoError(t, h.taskRepo.CreateWorkspace(t.Context(), &models.Workspace{ID: "ws-1", Name: "Only"}))
	seedInboxAnswerableBundle(t, h.taskRepo, 1, "ws-1", time.Now().UTC())
	params := routeParams{taskSvc: h.taskSvc, taskRepo: h.taskRepo, userCtrl: h.userCtrl, features: config.FeaturesConfig{NeedsYouInbox: true}}
	state := bootInitialState(t.Context(), httptest.NewRequest("GET", "/", nil), params, webapp.RouteClassification{Route: webapp.RouteHome})
	require.NotContains(t, state, "prAttentionBoot")
	decoded := decodeNeedsYouInboxBoot(t, state)
	require.NotNil(t, decoded.NeedsYouInboxBoot)
	require.Equal(t, 1, decoded.NeedsYouInboxBoot.Count)
}

func TestBootPRInboxMissingConnectionSeedsCompleteWhenNoOpenPRs(t *testing.T) {
	h := newBootStateTestHarness(t)
	require.NoError(t, h.taskRepo.CreateWorkspace(t.Context(), &models.Workspace{ID: "ws-1", Name: "Only"}))
	store, err := github.NewStore(h.db, h.db)
	require.NoError(t, err)
	svc := github.NewService(nil, github.AuthMethodNone, nil, store, nil, newTestLogger())
	t.Cleanup(svc.Stop)
	svc.SetWorkspaceAuthorizer(h.taskSvc.AuthorizeWorkspaceAccess)
	params := routeParams{taskSvc: h.taskSvc, taskRepo: h.taskRepo, userCtrl: h.userCtrl, features: config.FeaturesConfig{NeedsYouInbox: true}, services: &Services{GitHub: svc}}
	state := bootInitialState(t.Context(), httptest.NewRequest("GET", "/", nil), params, webapp.RouteClassification{Route: webapp.RouteHome})
	seed, ok := state["prAttentionBoot"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "ws-1", seed["workspaceId"])
	require.Equal(t, 0, seed["count"])
	require.Equal(t, true, seed["complete"])
	require.Equal(t, "not_configured", seed["health"].(github.InboxAttentionHealth).State)

	require.NoError(t, h.taskRepo.CreateTask(t.Context(), &models.Task{ID: "t-pr", WorkspaceID: "ws-1", Title: "Has PR"}))
	require.NoError(t, store.CreateTaskPR(t.Context(), &github.TaskPR{
		WorkspaceID: "ws-1", TaskID: "t-pr", Owner: "acme", Repo: "app", PRNumber: 1,
		State: "open", HeadSHA: "h", CreatedAt: time.Now().UTC(),
	}))
	state = bootInitialState(t.Context(), httptest.NewRequest("GET", "/", nil), params, webapp.RouteClassification{Route: webapp.RouteHome})
	seed, ok = state["prAttentionBoot"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, false, seed["complete"])
	require.Equal(t, "not_configured", seed["health"].(github.InboxAttentionHealth).State)
}
