package handlers

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	usermodels "github.com/kandev/kandev/internal/user/models"
	"github.com/stretchr/testify/require"
)

type quickChatLastUsedCapture struct {
	calls     int
	workspace string
	value     usermodels.QuickChatLastUsed
	err       error
}

func (c *quickChatLastUsedCapture) RecordQuickChatLastUsed(_ context.Context, workspaceID string, value usermodels.QuickChatLastUsed) error {
	c.calls++
	c.workspace = workspaceID
	c.value = value
	return c.err
}

func TestBuildQuickChatLastUsedPreservesResolvedBindingAndSourceOrder(t *testing.T) {
	got := buildQuickChatLastUsed(quickChatParams{
		agentProfileID:    "agent-profile",
		executorID:        "executor",
		executorProfileID: "executor-profile",
		repos: []service.TaskRepositoryInput{
			{RepositoryID: "repo-1", BaseBranch: "main"},
			{RepositoryID: "repo-2", BaseBranch: "release"},
		},
	})

	require.Equal(t, "agent-profile", got.AgentProfileID)
	require.Equal(t, "executor", got.ExecutorID)
	require.Equal(t, "executor-profile", got.ExecutorProfileID)
	require.Equal(t, []usermodels.TaskCreateLastUsedSource{
		{Kind: "repository", RepositoryID: "repo-1", BaseBranch: "main"},
		{Kind: "repository", RepositoryID: "repo-2", BaseBranch: "release"},
	}, got.WorkspaceSources)
}

func TestBuildQuickChatLastUsedPreservesMixedWorkspaceSourceOrder(t *testing.T) {
	got := buildQuickChatLastUsed(quickChatParams{
		agentProfileID:    "agent-profile",
		executorID:        "executor",
		executorProfileID: "executor-profile",
		sources: []service.WorkspaceSourceInput{
			{Kind: service.WorkspaceSourceFolder, LocalPath: "/tmp/docs", DisplayName: "docs"},
			{Kind: service.WorkspaceSourceRepository, RepositoryID: "repo-1", BaseBranch: "main"},
		},
	})
	require.Equal(t, []usermodels.TaskCreateLastUsedSource{
		{Kind: "folder", LocalPath: "/tmp/docs", DisplayName: "docs"},
		{Kind: "repository", RepositoryID: "repo-1", BaseBranch: "main"},
	}, got.WorkspaceSources)
}

func TestHTTPStartQuickChatRecordsSuccessfulSetupAfterSettlement(t *testing.T) {
	h, _, repo := newQuickChatHandlerForTest(t)
	recorder := &quickChatLastUsedCapture{}
	h.SetQuickChatLastUsedRecorder(recorder)
	c, rec := quickChatRequestContext(t, "/workspaces/ws-1/quick-chat", `{
		"agent_profile_id":"profile-1",
		"repositories":[
			{"repository_id":"repo-1","base_branch":"main"},
			{"repository_id":"repo-2","base_branch":"release"}
		]
	}`)

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotNil(t, repo.task)
	require.Equal(t, 1, recorder.calls)
	require.Equal(t, "ws-1", recorder.workspace)
	require.Equal(t, "profile-1", recorder.value.AgentProfileID)
	require.Equal(t, repo.task.Metadata[models.MetaKeyExecutorID], recorder.value.ExecutorID)
	require.Equal(t, []usermodels.TaskCreateLastUsedSource{
		{Kind: "repository", RepositoryID: "repo-1", BaseBranch: "main"},
		{Kind: "repository", RepositoryID: "repo-2", BaseBranch: "release"},
	}, recorder.value.WorkspaceSources)
}

func TestHTTPStartQuickChatWritesExplicitEmptySourcesAndIgnoresRecorderFailure(t *testing.T) {
	h, _, _ := newQuickChatHandlerForTest(t)
	recorder := &quickChatLastUsedCapture{err: errors.New("settings store unavailable")}
	h.SetQuickChatLastUsedRecorder(recorder)
	c, rec := quickChatRequestContext(t, "/workspaces/ws-1/quick-chat", `{"agent_profile_id":"profile-1"}`)

	h.httpStartQuickChat(c)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, recorder.calls)
	require.NotNil(t, recorder.value.WorkspaceSources)
	require.Empty(t, recorder.value.WorkspaceSources)
}
