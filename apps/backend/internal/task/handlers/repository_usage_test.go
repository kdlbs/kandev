package handlers

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-TASKS-REPO-ORDER-001.3
func TestRepositoryUsageIdentity(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	ctx := t.Context()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "private", Name: "Private", OwnerID: "other"}))
	for _, user := range []string{"alice", "bob", "local"} {
		identity := authn.Identity{UserID: user, Role: authn.RoleMember, Synthetic: user == "local"}
		require.NoError(t, repo.CreateRepository(ctx, &models.Repository{ID: user, WorkspaceID: "ws-1", Name: user}))
		require.NoError(t, repo.CreateTask(authn.WithIdentity(ctx, identity), &models.Task{ID: user, WorkspaceID: "ws-1", Title: user}))
		require.NoError(t, repo.CreateTaskRepository(ctx, &models.TaskRepository{TaskID: user, RepositoryID: user}))
	}
	request := func(ctx context.Context, workspace string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "/api/v1/workspaces/"+workspace+"/repositories/usage?user_id=bob", nil).WithContext(ctx)
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	for _, user := range []string{"alice", "bob", "local"} {
		identity := authn.Identity{UserID: user, Role: authn.RoleMember, Synthetic: user == "local"}
		caller := authn.WithIdentity(ctx, identity)
		resp := request(caller, "ws-1")
		require.Equal(t, 200, resp.Code, resp.Body.String())
		var body map[string][]map[string]any
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
		require.Len(t, body, 1)
		require.Len(t, body["usage"], 1)
		row := body["usage"][0]
		require.Len(t, row, 3)
		require.Equal(t, user, row["repository_id"])
		require.Equal(t, float64(1), row["task_count"])
		require.NotEmpty(t, row["last_used_at"])
		if !identity.Synthetic {
			require.Equal(t, 404, request(caller, "private").Code)
		}
	}
	require.Equal(t, 401, request(ctx, "ws-1").Code)
}
