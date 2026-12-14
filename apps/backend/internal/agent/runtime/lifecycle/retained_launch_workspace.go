package lifecycle

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func reconcileLaunchWorkspace(ctx context.Context, rt ExecutorBackend, req *LaunchRequest, instance *ExecutorInstance) error {
	pluginRemote := req.ExecutorType == string(models.ExecutorTypePluginRemote)
	minimumRepos := 2
	if pluginRemote {
		minimumRepos = 1
	}
	if !rt.RequiresCloneURL() || len(req.RepoSpecs()) < minimumRepos || instance == nil || instance.Client == nil {
		return nil
	}
	// A required-reuse plugin launch authenticated against the recorded
	// environment. Its checkout already exists, so only a fresh launch
	// materializes the primary repository.
	if pluginRemote && req.WorkspaceReuseRequired {
		return nil
	}
	projection, err := remoteWorkspaceProjectionFromLaunch(req, pluginRemote)
	if err != nil {
		return err
	}
	if instance.RuntimeName == agentruntime.RuntimeRemoteDocker && instance.ReusedWorkspace {
		if err := verifyRetainedLaunchWorkspace(ctx, req.SessionID, instance, projection); err != nil {
			return err
		}
		return instance.Client.RescanWorkspace(ctx, "")
	}
	return materializeWorkspaceRepositories(ctx, instance.Client, projection)
}
