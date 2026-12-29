package handlers

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestHandleCreateTask_UnicodeRemoteContribution(t *testing.T) {
	svc, repo := newTestTaskService(t)
	ctx := context.Background()
	workspaces, err := svc.ListWorkspaces(ctx)
	require.NoError(t, err)
	workflows, err := svc.ListWorkflows(ctx, workspaces[0].ID, false)
	require.NoError(t, err)
	resolution := testRemoteContributionResolution()
	resolution.Binding.Provider = models.RemoteContributionProviderGitLab
	resolution.Binding.Kind = models.RemoteContributionKindMergeRequest
	resolution.Binding.CanonicalURL = "https://gitlab.example.com/acme/widget/-/merge_requests/7"
	resolution.Binding.HeadBranch = "feature/로그인"
	resolution.Binding.BaseBranch = "release/हिन्दी"
	resolution.Binding.SourceRepository.Host = "gitlab.example.com"
	resolution.Binding.SourceRepository.RemoteURL = "https://gitlab.example.com/contributor/widget.git"
	resolution.TargetProvider = models.RemoteContributionProviderGitLab
	resolution.TargetHost = "https://gitlab.example.com"
	resolution.TargetRemoteURL = "https://gitlab.example.com/acme/widget.git"
	remote := &recordingRemoteContributionService{resolution: resolution, resolveErr: errors.New("unsafe refs")}
	h := NewHandlers(svc, nil, nil, nil, nil, repo, repo, nil, nil, nil, nil, nil, testLogger(t))
	h.SetRemoteContributionService(remote)
	request := map[string]interface{}{"workspace_id": workspaces[0].ID, "workflow_id": workflows[0].ID, "title": "Remote contribution", "agent_profile_id": "profile-remote", "start_agent": false, "repositories": []map[string]interface{}{{"github_url": resolution.Binding.CanonicalURL}}}
	before, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	resp, err := h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, request))
	require.NoError(t, err)
	require.Equal(t, ws.MessageTypeError, resp.Type)
	after, err := svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	require.Len(t, after, len(before))
	require.Empty(t, remote.taskID)
	remote.resolveErr = nil
	resp, err = h.handleCreateTask(mcpTestExternalContext(ctx), makeWSMessage(t, ws.ActionMCPCreateTask, request))
	require.NoError(t, err)
	require.NotEqual(t, ws.MessageTypeError, resp.Type, string(resp.Payload))
	after, err = svc.ListTasks(ctx, workflows[0].ID)
	require.NoError(t, err)
	require.Len(t, after, len(before)+1)
	repos, err := repo.ListTaskRepositories(ctx, remote.taskID)
	require.NoError(t, err)
	require.Len(t, repos, 1)
	binding, found, err := models.LoadRemoteContribution(repos[0].Metadata)
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, resolution.Binding.HeadBranch, binding.HeadBranch)
	require.Equal(t, resolution.Binding.BaseBranch, binding.BaseBranch)
	require.Equal(t, resolution.Binding.HeadSHA, binding.HeadSHA)
}
