package handlers

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCommandPanelListingRequiresExactlyOneDistinctWorkflow(t *testing.T) {
	repo := &httpTaskRepo{}
	h := newHTTPTaskHandlers(t, repo)
	c, rec := taskRequestAs(t, "", http.MethodGet,
		"/api/v1/workspaces/ws-b/tasks?command_panel_visible=true&workflow_id=a&workflow_id=b", "ws-b")
	h.httpListTasksByWorkspace(c)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Empty(t, repo.listedWorkspaceID)
}

func TestCommandPanelListingAcceptsDuplicateWorkflowCollapsedToOne(t *testing.T) {
	repo := &commandPanelHTTPRepo{httpTaskRepo: &httpTaskRepo{}}
	h := newCommandPanelHTTPHandlers(t, repo)
	c, rec := taskRequestAs(t, "", http.MethodGet,
		"/api/v1/workspaces/ws-b/tasks?command_panel_visible=true&workflow_id=flow&workflow_id=flow&page=1&page_size=20", "ws-b")
	h.httpListTasksByWorkspace(c)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "flow", repo.workflow)
}
