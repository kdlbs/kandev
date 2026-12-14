package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

const quickChatPluginProviderIdentity = "quick-chat-plugin-executor"

func newPluginQuickChatHandlerForTest(
	t *testing.T,
	profiles ...*models.ExecutorProfile,
) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo, string) {
	t.Helper()
	h, orch, repo := newQuickChatHandlerForTest(t)
	executorID := models.ExecutorProviderExecutorID(quickChatPluginProviderIdentity)
	repo.executors[executorID] = &models.Executor{
		ID:     executorID,
		Name:   "Plugin executor",
		Type:   models.ExecutorTypePluginRemote,
		Status: models.ExecutorStatusActive,
	}
	repo.defaultExecutorID = executorID
	repo.profilesByExecutor = map[string][]*models.ExecutorProfile{executorID: profiles}
	for _, profile := range profiles {
		profile.ExecutorID = executorID
	}
	return h, orch, repo, executorID
}

func waitForQuickChatStartDispatch(t *testing.T, orch *captureOrchestrator) {
	t.Helper()
	select {
	case <-orch.startCreatedCalled:
	case <-time.After(time.Second):
		t.Fatal("Quick Chat did not dispatch its deferred start")
	}
}

func quickChatPrepareRequests(orch *captureOrchestrator) []*orchestrator.LaunchSessionRequest {
	orch.mu.Lock()
	defer orch.mu.Unlock()
	requests := make([]*orchestrator.LaunchSessionRequest, 0, len(orch.requests))
	for _, request := range orch.requests {
		if request.Intent == orchestrator.IntentPrepare {
			requests = append(requests, request)
		}
	}
	return requests
}

func decodeQuickChatErrorBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	require.NoError(t, jsonUnmarshal(body, &decoded))
	return decoded
}

func TestHTTPStartQuickChatPluginExecutorProfile(t *testing.T) {
	t.Run("uses the sole visible profile for the plugin executor", func(t *testing.T) {
		visible := &models.ExecutorProfile{ID: "profile-visible", Name: "Visible", OwnerUserID: "user-a"}
		private := &models.ExecutorProfile{ID: "profile-private", Name: "Private", OwnerUserID: "user-b"}
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t, visible, private)
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContextForIdentity(t, http.MethodPost,
			"/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`,
			authn.Identity{UserID: "user-a", Role: authn.RoleMember},
		)
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, repo.task)
		require.Equal(t, executorID, repo.task.Metadata[models.MetaKeyExecutorID])
		require.Equal(t, visible.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
		require.Equal(t, []string{executorID}, repo.listProfilesCalls)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, executorID, prepare[0].ExecutorID)
		require.Equal(t, visible.ID, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("explicit plugin executor overrides the workspace default", func(t *testing.T) {
		profile := &models.ExecutorProfile{ID: "profile-1", Name: "Sole"}
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t, profile)
		repo.defaultExecutorID = models.ExecutorIDLocal
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","executor_id":"`+executorID+`","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, executorID, repo.task.Metadata[models.MetaKeyExecutorID])
		require.Equal(t, profile.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, profile.ID, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("missing profile rejects before task allocation", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		body := decodeQuickChatErrorBody(t, rec.Body.Bytes())
		require.Equal(t, "quick_chat_creation_rejected", body[errorDetailKeyErrorCode])
		require.Equal(t, quickChatExecutorProfileMissingCode, body["code"])
		require.Zero(t, repo.createTaskCalls)
		require.Nil(t, repo.task)
		require.Empty(t, orch.requests)
	})

	t.Run("ambiguous profiles reject before task allocation", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t,
			&models.ExecutorProfile{ID: "profile-1", Name: "One"},
			&models.ExecutorProfile{ID: "profile-2", Name: "Two"},
		)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		body := decodeQuickChatErrorBody(t, rec.Body.Bytes())
		require.Equal(t, "quick_chat_creation_rejected", body[errorDetailKeyErrorCode])
		require.Equal(t, quickChatExecutorProfileAmbiguousCode, body["code"])
		require.Zero(t, repo.createTaskCalls)
		require.Nil(t, repo.task)
		require.Empty(t, orch.requests)
	})

	t.Run("profile lookup failure has its own error path", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t)
		repo.listProfilesErr = errors.New("profile store unavailable")

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
		body := decodeQuickChatErrorBody(t, rec.Body.Bytes())
		require.Equal(t, quickChatExecutorProfileLookupFailCode, body["code"])
		require.Zero(t, repo.createTaskCalls)
		require.Nil(t, repo.task)
		require.Empty(t, orch.requests)
	})

	t.Run("repository selection uses Worktree despite the plugin default", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t,
			&models.ExecutorProfile{ID: "profile-1", Name: "Sole"},
		)
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"hello"}`,
			"user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Empty(t, repo.listProfilesCalls, "repository context must not resolve a plugin profile")
		require.Equal(t, models.ExecutorIDWorktree, repo.task.Metadata[models.MetaKeyExecutorID])
		_, hasProfile := repo.task.Metadata[models.MetaKeyExecutorProfileID]
		require.False(t, hasProfile)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, models.ExecutorIDWorktree, prepare[0].ExecutorID)
		require.Empty(t, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("repository retry clears a stored plugin profile for Worktree", func(t *testing.T) {
		stored := &models.ExecutorProfile{ID: "profile-stored", Name: "Stored"}
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t, stored)
		orch.startCreatedCalled = make(chan struct{}, 1)
		externalID, err := service.NewQuickChatCreationExternalID("user-a", quickChatCreationTestID)
		require.NoError(t, err)
		repo.taskRepos = []*models.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}}
		repo.task = &models.Task{
			ID:          "task-repo-retry",
			WorkspaceID: "ws-1",
			IsEphemeral: true,
			ExternalID:  externalID,
			Metadata: map[string]interface{}{
				models.MetaKeyAgentProfileID:    "profile-1",
				models.MetaKeyExecutorID:        executorID,
				models.MetaKeyExecutorProfileID: stored.ID,
			},
		}

		retry, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"creation_id":"`+quickChatCreationTestID+`","agent_profile_id":"profile-1"}`, "user-a")
		h.httpStartQuickChat(retry)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, models.ExecutorIDWorktree, repo.task.Metadata[models.MetaKeyExecutorID])
		require.Equal(t, "", repo.task.Metadata[models.MetaKeyExecutorProfileID])
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, models.ExecutorIDWorktree, prepare[0].ExecutorID)
		require.Empty(t, prepare[0].ExecutorProfileID)
		require.Zero(t, repo.createTaskCalls)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("worktree binding write failure keeps the receipt", func(t *testing.T) {
		stored := &models.ExecutorProfile{ID: "profile-stored", Name: "Stored"}
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t, stored)
		repo.mergeMetadataErr = errors.New("metadata store unavailable")
		externalID, err := service.NewQuickChatCreationExternalID("user-a", quickChatCreationTestID)
		require.NoError(t, err)
		repo.taskRepos = []*models.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}}
		repo.task = &models.Task{
			ID:          "task-repo-retry",
			WorkspaceID: "ws-1",
			IsEphemeral: true,
			ExternalID:  externalID,
			Metadata: map[string]interface{}{
				models.MetaKeyAgentProfileID:    "profile-1",
				models.MetaKeyExecutorID:        executorID,
				models.MetaKeyExecutorProfileID: stored.ID,
			},
		}

		retry, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"creation_id":"`+quickChatCreationTestID+`","agent_profile_id":"profile-1"}`, "user-a")
		h.httpStartQuickChat(retry)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var retained httpStartQuickChatResponse
		require.NoError(t, jsonUnmarshal(rec.Body.Bytes(), &retained))
		require.False(t, *retained.CreationComplete)
		require.Equal(t, quickChatCreationTestID, retained.CreationID)
		require.Empty(t, quickChatPrepareRequests(orch))
	})

	t.Run("legacy profile binding write failure keeps the receipt", func(t *testing.T) {
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t,
			&models.ExecutorProfile{ID: "profile-resolved", Name: "Resolved"},
		)
		repo.mergeMetadataErr = errors.New("metadata store unavailable")
		externalID, err := service.NewQuickChatCreationExternalID("user-a", quickChatCreationTestID)
		require.NoError(t, err)
		repo.task = &models.Task{
			ID:          "task-older",
			WorkspaceID: "ws-1",
			IsEphemeral: true,
			ExternalID:  externalID,
			Metadata: map[string]interface{}{
				models.MetaKeyAgentProfileID: "profile-1",
				models.MetaKeyExecutorID:     executorID,
			},
		}

		retry, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"creation_id":"`+quickChatCreationTestID+`","agent_profile_id":"profile-1"}`, "user-a")
		h.httpStartQuickChat(retry)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var retained httpStartQuickChatResponse
		require.NoError(t, jsonUnmarshal(rec.Body.Bytes(), &retained))
		require.False(t, *retained.CreationComplete)
		require.Equal(t, quickChatCreationTestID, retained.CreationID)
		require.Empty(t, quickChatPrepareRequests(orch))
	})

	t.Run("plugin executor lookup only happens when the executor is a plugin", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t)
		repo.defaultExecutorID = models.ExecutorIDLocal
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Empty(t, repo.listProfilesCalls)
		waitForQuickChatStartDispatch(t, orch)
	})
}
