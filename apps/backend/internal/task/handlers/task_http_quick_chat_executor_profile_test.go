package handlers

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/orchestrator"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
)

const quickChatPluginProviderIdentity = "quick-chat-plugin-executor"

func newQuickChatHandlerForExecutorForTest(
	t *testing.T,
	executor *models.Executor,
	profiles ...*models.ExecutorProfile,
) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo) {
	t.Helper()
	h, orch, repo := newQuickChatHandlerForTest(t)
	repo.executors[executor.ID] = executor
	repo.defaultExecutorID = executor.ID
	repo.profilesByExecutor = map[string][]*models.ExecutorProfile{executor.ID: profiles}
	for _, profile := range profiles {
		profile.ExecutorID = executor.ID
	}
	return h, orch, repo
}

func newPluginQuickChatHandlerForTest(
	t *testing.T,
	profiles ...*models.ExecutorProfile,
) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo, string) {
	t.Helper()
	executorID := models.ExecutorProviderExecutorID(quickChatPluginProviderIdentity)
	h, orch, repo := newQuickChatHandlerForExecutorForTest(t, &models.Executor{
		ID:     executorID,
		Name:   "Plugin executor",
		Type:   models.ExecutorTypePluginRemote,
		Status: models.ExecutorStatusActive,
	}, profiles...)
	return h, orch, repo, executorID
}

func newBuiltInQuickChatHandlerForTest(
	t *testing.T,
	profiles ...*models.ExecutorProfile,
) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo) {
	t.Helper()
	return newQuickChatHandlerForExecutorForTest(t, &models.Executor{
		ID:       models.ExecutorIDLocalDocker,
		Name:     "Docker",
		Type:     models.ExecutorTypeLocalDocker,
		Status:   models.ExecutorStatusActive,
		IsSystem: true,
	}, profiles...)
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

	t.Run("explicit profile binds without repository sources", func(t *testing.T) {
		profile := &models.ExecutorProfile{ID: "profile-explicit", Name: "Explicit"}
		h, orch, repo, executorID := newPluginQuickChatHandlerForTest(t, profile)
		repo.defaultExecutorID = models.ExecutorIDLocal
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","executor_id":"`+executorID+`","executor_profile_id":"`+profile.ID+`","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, repo.task)
		require.Equal(t, executorID, repo.task.Metadata[models.MetaKeyExecutorID])
		require.Equal(t, profile.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, executorID, prepare[0].ExecutorID)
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

	t.Run("repository retry keeps a stored plugin binding", func(t *testing.T) {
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
		require.Equal(t, executorID, repo.task.Metadata[models.MetaKeyExecutorID])
		require.Equal(t, stored.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, executorID, prepare[0].ExecutorID)
		require.Equal(t, stored.ID, prepare[0].ExecutorProfileID)
		require.Zero(t, repo.createTaskCalls)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("worktree binding write failure keeps the receipt", func(t *testing.T) {
		stored := &models.ExecutorProfile{ID: "profile-stored", Name: "Stored"}
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t, stored)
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
				models.MetaKeyAgentProfileID: "profile-1",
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

	t.Run("built-in executor without profiles keeps the normal preparation path", func(t *testing.T) {
		h, orch, repo, _ := newPluginQuickChatHandlerForTest(t)
		repo.defaultExecutorID = models.ExecutorIDLocal
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Equal(t, []string{models.ExecutorIDLocal}, repo.listProfilesCalls)
		waitForQuickChatStartDispatch(t, orch)
	})
}

func TestHTTPStartQuickChatBuiltInExecutorProfileBindsWithoutSources(t *testing.T) {
	profile := &models.ExecutorProfile{ID: "docker-profile", Name: "Docker default"}
	h, orch, repo := newBuiltInQuickChatHandlerForTest(t, profile)
	orch.startCreatedCalled = make(chan struct{}, 1)
	c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
		`{"agent_profile_id":"profile-1","executor_id":"`+models.ExecutorIDLocalDocker+`","executor_profile_id":"`+profile.ID+`","prompt":"hello"}`, "user-a")

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, repo.task)
	require.Equal(t, models.ExecutorIDLocalDocker, repo.task.Metadata[models.MetaKeyExecutorID])
	require.Equal(t, profile.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
	prepare := quickChatPrepareRequests(orch)
	require.Len(t, prepare, 1)
	require.Equal(t, models.ExecutorIDLocalDocker, prepare[0].ExecutorID)
	require.Equal(t, profile.ID, prepare[0].ExecutorProfileID)
	waitForQuickChatStartDispatch(t, orch)
}

func TestHTTPStartQuickChatBuiltInExecutorProfile(t *testing.T) {
	t.Run("uses the sole visible profile for the built-in executor", func(t *testing.T) {
		visible := &models.ExecutorProfile{ID: "profile-visible", Name: "Visible", OwnerUserID: "user-a"}
		private := &models.ExecutorProfile{ID: "profile-private", Name: "Private", OwnerUserID: "user-b"}
		h, orch, repo := newBuiltInQuickChatHandlerForTest(t, visible, private)
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContextForIdentity(t, http.MethodPost,
			"/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`,
			authn.Identity{UserID: "user-a", Role: authn.RoleMember},
		)
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, repo.task)
		require.Equal(t, visible.ID, repo.task.Metadata[models.MetaKeyExecutorProfileID])
		require.Equal(t, []string{models.ExecutorIDLocalDocker}, repo.listProfilesCalls)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, models.ExecutorIDLocalDocker, prepare[0].ExecutorID)
		require.Equal(t, visible.ID, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("built-in executor without profiles prepares an empty profile", func(t *testing.T) {
		h, orch, repo := newBuiltInQuickChatHandlerForTest(t)
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, repo.task)
		_, hasProfile := repo.task.Metadata[models.MetaKeyExecutorProfileID]
		require.False(t, hasProfile)
		require.Equal(t, []string{models.ExecutorIDLocalDocker}, repo.listProfilesCalls)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Empty(t, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("multiple built-in profiles reject before task allocation", func(t *testing.T) {
		h, orch, repo := newBuiltInQuickChatHandlerForTest(t,
			&models.ExecutorProfile{ID: "profile-1", Name: "One", OwnerUserID: "user-a"},
			&models.ExecutorProfile{ID: "profile-2", Name: "Two", OwnerUserID: "user-a"},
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
		require.Empty(t, quickChatPrepareRequests(orch))
	})

	t.Run("chat without a configured executor keeps the normal preparation path", func(t *testing.T) {
		h, orch, repo := newBuiltInQuickChatHandlerForTest(t)
		repo.noDefaultExecutor = true
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","prompt":"hello"}`, "user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.NotNil(t, repo.task)
		_, hasExecutor := repo.task.Metadata[models.MetaKeyExecutorID]
		require.False(t, hasExecutor)
		_, hasProfile := repo.task.Metadata[models.MetaKeyExecutorProfileID]
		require.False(t, hasProfile)
		require.Empty(t, repo.listProfilesCalls)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Empty(t, prepare[0].ExecutorID)
		require.Empty(t, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})

	t.Run("repository selection uses Worktree without resolving a profile", func(t *testing.T) {
		h, orch, repo := newBuiltInQuickChatHandlerForTest(t,
			&models.ExecutorProfile{ID: "profile-1", Name: "Sole", OwnerUserID: "user-a"},
		)
		orch.startCreatedCalled = make(chan struct{}, 1)

		c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
			`{"agent_profile_id":"profile-1","repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"hello"}`,
			"user-a")
		h.httpStartQuickChat(c)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Empty(t, repo.listProfilesCalls)
		require.Equal(t, models.ExecutorIDWorktree, repo.task.Metadata[models.MetaKeyExecutorID])
		_, hasProfile := repo.task.Metadata[models.MetaKeyExecutorProfileID]
		require.False(t, hasProfile)
		prepare := quickChatPrepareRequests(orch)
		require.Len(t, prepare, 1)
		require.Equal(t, models.ExecutorIDWorktree, prepare[0].ExecutorID)
		require.Empty(t, prepare[0].ExecutorProfileID)
		waitForQuickChatStartDispatch(t, orch)
	})
}
