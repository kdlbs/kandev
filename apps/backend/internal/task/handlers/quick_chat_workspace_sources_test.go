package handlers

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPStartQuickChatRejectsMixedWorkspaceSourceShapes(t *testing.T) {
	h, orch, repo := newQuickChatHandlerForTest(t)
	c, rec := quickChatRequestContext(t, "/workspaces/ws-1/quick-chat", `{
		"agent_profile_id":"profile-1",
		"repositories":[{"repository_id":"repo-1","base_branch":"main"}],
		"workspace_sources":[{"kind":"folder","local_path":"/tmp/docs"}]
	}`)

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error_code":"quick_chat_creation_rejected"`)
	require.Zero(t, repo.createTaskCalls)
	require.Empty(t, orch.requests)
}

func TestHTTPStartQuickChatTypesLegacyRepositoryValidationRejection(t *testing.T) {
	h, orch, repo := newQuickChatHandlerForTest(t)
	c, rec := quickChatRequestContext(t, "/workspaces/ws-1/quick-chat", `{
		"agent_profile_id":"profile-1",
		"repositories":[
			{"repository_id":"repo-1","base_branch":"main"},
			{"repository_id":"repo-1","base_branch":"main"}
		]
	}`)

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), `"error_code":"quick_chat_creation_rejected"`)
	require.Zero(t, repo.createTaskCalls)
	require.Empty(t, orch.requests)
}
