package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/stretchr/testify/require"
)

const quickChatKubernetesExecutorID = "executor-cluster"

func newKubernetesQuickChatHandler(t *testing.T, profiles ...*models.ExecutorProfile) (*TaskHandlers, *captureOrchestrator, *quickChatHandlerRepo) {
	t.Helper()
	return newQuickChatHandlerForExecutorForTest(t, &models.Executor{
		ID: quickChatKubernetesExecutorID, Name: "Cluster", Type: models.ExecutorTypeKubernetes,
		Status: models.ExecutorStatusActive,
	}, profiles...)
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.1
// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.2
func TestQuickChatKubernetesRepositorySelection(t *testing.T) {
	for _, tc := range []struct{ name, explicit, defaultID, repositories, want string }{
		{"workspace default", "", quickChatKubernetesExecutorID, `"repositories":[{"repository_id":"repo-1","base_branch":"main"}]`, quickChatKubernetesExecutorID},
		{"explicit Kubernetes", quickChatKubernetesExecutorID, models.ExecutorIDLocal, `"repositories":[{"repository_id":"repo-1","base_branch":"main"}]`, quickChatKubernetesExecutorID},
		{"legacy singleton", quickChatKubernetesExecutorID, models.ExecutorIDLocal, `"repository_id":"repo-1","base_branch":"develop"`, quickChatKubernetesExecutorID},
		{"legacy Local alias", "local", quickChatKubernetesExecutorID, `"repositories":[{"repository_id":"repo-1","base_branch":"main"}]`, models.ExecutorIDWorktree},
		{"legacy Local PC alias", "local_pc", quickChatKubernetesExecutorID, `"repositories":[{"repository_id":"repo-1","base_branch":"main"}]`, models.ExecutorIDWorktree},
		{"explicit host overrides cluster", models.ExecutorIDLocal, quickChatKubernetesExecutorID, `"repositories":[{"repository_id":"repo-1","base_branch":"main"}]`, models.ExecutorIDWorktree},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, orch, repo := newKubernetesQuickChatHandler(t, &models.ExecutorProfile{ID: "cluster-profile", Name: "Cluster"})
			repo.defaultExecutorID = tc.defaultID
			orch.startCreatedCalled = make(chan struct{}, 1)
			c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat", fmt.Sprintf(`{"executor_id":%q,"prompt":"read context",%s}`, tc.explicit, tc.repositories), "user-a")
			h.httpStartQuickChat(c)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, tc.want, repo.task.Metadata[models.MetaKeyExecutorID])
			prepared := quickChatPrepareRequests(orch)
			require.Len(t, prepared, 1)
			require.Equal(t, tc.want, prepared[0].ExecutorID)
			if tc.want == quickChatKubernetesExecutorID {
				require.Equal(t, "cluster-profile", repo.task.Metadata[models.MetaKeyExecutorProfileID])
				require.Equal(t, "cluster-profile", prepared[0].ExecutorProfileID)
			} else {
				require.Empty(t, prepared[0].ExecutorProfileID)
				require.Empty(t, repo.listProfilesCalls)
			}
			waitForQuickChatStartDispatch(t, orch)
		})
	}
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.2
func TestQuickChatKubernetesRepositoryProfileRejection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		profiles  []*models.ExecutorProfile
		lookupErr error
		status    int
		code      string
	}{
		{name: "missing", status: http.StatusBadRequest, code: quickChatExecutorProfileMissingCode},
		{name: "private profile excluded", profiles: []*models.ExecutorProfile{{ID: "private", OwnerUserID: "other"}}, status: http.StatusBadRequest, code: quickChatExecutorProfileMissingCode},
		{name: "ambiguous", profiles: []*models.ExecutorProfile{{ID: "one"}, {ID: "two"}}, status: http.StatusBadRequest, code: quickChatExecutorProfileAmbiguousCode},
		{name: "lookup unavailable", lookupErr: errors.New("profile storage unavailable"), status: http.StatusInternalServerError, code: quickChatExecutorProfileLookupFailCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, orch, repo := newKubernetesQuickChatHandler(t, tc.profiles...)
			repo.listProfilesErr = tc.lookupErr
			c, rec := quickChatCreationContextForIdentity(t, http.MethodPost, "/workspaces/ws-1/quick-chat", `{"repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"read context"}`, authn.Identity{UserID: "user-a", Role: authn.RoleMember})
			h.httpStartQuickChat(c)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			require.Equal(t, tc.code, decodeQuickChatErrorBody(t, rec.Body.Bytes())["code"])
			require.Zero(t, repo.createTaskCalls)
			require.Empty(t, quickChatPrepareRequests(orch))
		})
	}
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.1
// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.2
func TestQuickChatRepositoryUnavailableExecutorIsRejected(t *testing.T) {
	for _, tc := range []struct {
		name          string
		explicitID    string
		defaultID     string
		lookupErr     error
		wantStatus    int
		wantErrorCode string
		wantCode      string
	}{
		{
			name:          "missing explicit executor",
			explicitID:    "executor-missing",
			lookupErr:     models.ErrExecutorNotFound,
			wantStatus:    http.StatusBadRequest,
			wantErrorCode: quickChatCreationRejectedCode,
			wantCode:      quickChatExecutorUnavailableCode,
		},
		{
			name:          "missing workspace default",
			defaultID:     "executor-missing",
			lookupErr:     models.ErrExecutorNotFound,
			wantStatus:    http.StatusBadRequest,
			wantErrorCode: quickChatCreationRejectedCode,
			wantCode:      quickChatExecutorUnavailableCode,
		},
		{
			name:       "executor lookup failure",
			explicitID: "executor-cluster",
			lookupErr:  errors.New("executor storage unavailable"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   quickChatExecutorProfileLookupFailCode,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, orch, repo := newKubernetesQuickChatHandler(t, &models.ExecutorProfile{ID: "cluster-profile", Name: "Cluster"})
			repo.executorLookupErr = tc.lookupErr
			if tc.defaultID != "" {
				repo.defaultExecutorID = tc.defaultID
			}
			c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat", fmt.Sprintf(
				`{"executor_id":%q,"repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"read context"}`,
				tc.explicitID,
			), "user-a")
			h.httpStartQuickChat(c)

			require.Equal(t, tc.wantStatus, rec.Code, rec.Body.String())
			body := decodeQuickChatErrorBody(t, rec.Body.Bytes())
			if tc.wantErrorCode != "" {
				require.Equal(t, tc.wantErrorCode, body[errorDetailKeyErrorCode])
			}
			require.Equal(t, tc.wantCode, body["code"])
			require.Zero(t, repo.createTaskCalls)
			require.Empty(t, quickChatPrepareRequests(orch))
		})
	}
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.3
// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.5
func TestQuickChatKubernetesIncompleteCreationKeepsBinding(t *testing.T) {
	h, orch, repo := newKubernetesQuickChatHandler(t, &models.ExecutorProfile{ID: "original", Name: "Original"})
	orch.prepErr = errors.New("preparation interrupted")
	body := `{"creation_id":"` + quickChatCreationTestID + `","repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"original prompt"}`
	c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat", body, "user-a")
	h.httpStartQuickChat(c)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Nil(t, repo.task.ExternalIDSettledAt)
	require.Equal(t, "original", repo.task.Metadata[models.MetaKeyExecutorProfileID])
	repo.defaultExecutorID = models.ExecutorIDWorktree
	repo.profilesByExecutor[quickChatKubernetesExecutorID] = append(repo.profilesByExecutor[quickChatKubernetesExecutorID], &models.ExecutorProfile{ID: "new-profile"})
	orch.prepErr = nil
	orch.startCreatedCalled = make(chan struct{}, 1)
	retry, retryRec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat", `{"creation_id":"`+quickChatCreationTestID+`","executor_id":"exec-local","prompt":"changed"}`, "user-a")
	h.httpStartQuickChat(retry)
	require.Equal(t, http.StatusOK, retryRec.Code, retryRec.Body.String())
	prepared := quickChatPrepareRequests(orch)
	require.Len(t, prepared, 2)
	require.Equal(t, quickChatKubernetesExecutorID, prepared[1].ExecutorID)
	require.Equal(t, "original", prepared[1].ExecutorProfileID)
	require.Equal(t, "original prompt", prepared[1].InitialPromptPreview.Content)
	require.Equal(t, 1, repo.createTaskCalls)
	require.Len(t, repo.listProfilesCalls, 1, "retry must not reselect from changed inventory")
	require.Empty(t, repo.mergedMetadata, "recorded binding must not be rewritten")
	waitForQuickChatStartDispatch(t, orch)
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.3
func TestQuickChatKubernetesLegacyProfileRepair(t *testing.T) {
	for _, failWrite := range []bool{false, true} {
		t.Run(fmt.Sprint(failWrite), func(t *testing.T) {
			h, orch, repo := newKubernetesQuickChatHandler(t, &models.ExecutorProfile{ID: "resolved", Name: "Resolved"})
			externalID, err := service.NewQuickChatCreationExternalID("user-a", quickChatCreationTestID)
			require.NoError(t, err)
			repo.taskRepos = []*models.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}}
			repo.task = &models.Task{ID: "older", WorkspaceID: "ws-1", IsEphemeral: true, ExternalID: externalID, Metadata: map[string]interface{}{models.MetaKeyAgentProfileID: "profile-1", models.MetaKeyExecutorID: quickChatKubernetesExecutorID}}
			if failWrite {
				repo.mergeMetadataErr = errors.New("write unavailable")
			} else {
				orch.startCreatedCalled = make(chan struct{}, 1)
			}
			c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat", `{"creation_id":"`+quickChatCreationTestID+`"}`, "user-a")
			h.httpStartQuickChat(c)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			if failWrite {
				require.Nil(t, repo.task.ExternalIDSettledAt)
				require.Empty(t, quickChatPrepareRequests(orch))
				require.Empty(t, repo.task.Metadata[models.MetaKeyExecutorProfileID])
			} else {
				require.Equal(t, "resolved", repo.task.Metadata[models.MetaKeyExecutorProfileID])
				prepared := quickChatPrepareRequests(orch)
				require.Len(t, prepared, 1)
				require.Equal(t, quickChatKubernetesExecutorID, prepared[0].ExecutorID)
				require.Equal(t, "resolved", prepared[0].ExecutorProfileID)
				waitForQuickChatStartDispatch(t, orch)
			}
		})
	}
}

// @covers AC-TASKS-QUICK-CHAT-KUBERNETES-001.3
func TestQuickChatRepositoryProfileOnlyRetryKeepsBinding(t *testing.T) {
	h, orch, repo := newKubernetesQuickChatHandler(t, &models.ExecutorProfile{ID: "recorded", Name: "Recorded"})
	externalID, err := service.NewQuickChatCreationExternalID("user-a", quickChatCreationTestID)
	require.NoError(t, err)
	repo.taskRepos = []*models.TaskRepository{{RepositoryID: "repo-1", BaseBranch: "main"}}
	repo.task = &models.Task{ID: "profile-only", WorkspaceID: "ws-1", IsEphemeral: true, ExternalID: externalID,
		Metadata: map[string]interface{}{models.MetaKeyAgentProfileID: "profile-1", models.MetaKeyExecutorProfileID: "recorded"}}
	orch.startCreatedCalled = make(chan struct{}, 1)
	c, rec := quickChatCreationContext(t, http.MethodPost, "/workspaces/ws-1/quick-chat",
		`{"creation_id":"`+quickChatCreationTestID+`","executor_id":"exec-local"}`, "user-a")
	h.httpStartQuickChat(c)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	prepared := quickChatPrepareRequests(orch)
	require.Len(t, prepared, 1)
	require.Empty(t, prepared[0].ExecutorID, "native admission resolves the recorded profile's parent")
	require.Equal(t, "recorded", prepared[0].ExecutorProfileID)
	require.Empty(t, repo.mergedMetadata)
	waitForQuickChatStartDispatch(t, orch)
}

func TestQuickChatExplicitRepositoryProfile(t *testing.T) {
	for _, tc := range []struct{ executor, profile string }{
		{quickChatKubernetesExecutorID, "second"},
		{quickChatKubernetesExecutorID, "foreign"},
		{quickChatKubernetesExecutorID, "missing"},
		{models.ExecutorIDWorktree, "second"},
		{"", "second"},
	} {
		t.Run(tc.executor+"/"+tc.profile, func(t *testing.T) {
			h, orch, repo := newKubernetesQuickChatHandler(t,
				&models.ExecutorProfile{ID: "first"}, &models.ExecutorProfile{ID: "second"},
				&models.ExecutorProfile{ID: "foreign", OwnerUserID: "other"})
			orch.startCreatedCalled = make(chan struct{}, 1)
			body := fmt.Sprintf(`{"executor_id":%q,"executor_profile_id":%q,"repositories":[{"repository_id":"repo-1","base_branch":"main"}],"prompt":"hello"}`, tc.executor, tc.profile)
			c, rec := quickChatCreationContextForIdentity(t, http.MethodPost, "/workspaces/ws-1/quick-chat", body, authn.Identity{UserID: "user-a", Role: authn.RoleMember})
			h.httpStartQuickChat(c)
			if tc.executor != quickChatKubernetesExecutorID || tc.profile != "second" {
				require.Equal(t, http.StatusBadRequest, rec.Code)
				require.Equal(t, quickChatExecutorUnavailableCode, decodeQuickChatErrorBody(t, rec.Body.Bytes())["code"])
				require.Zero(t, repo.createTaskCalls)
				return
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, tc.profile, repo.task.Metadata[models.MetaKeyExecutorProfileID])
			require.Equal(t, tc.profile, quickChatPrepareRequests(orch)[0].ExecutorProfileID)
			waitForQuickChatStartDispatch(t, orch)
		})
	}
}
