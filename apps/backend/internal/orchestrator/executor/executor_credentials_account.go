package executor

import (
	"context"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/githubhost"
	"github.com/kandev/kandev/internal/task/models"
)

func workspaceCredentialHost(policy TaskGitCredentialPolicy) (string, error) {
	raw := policy.WorkspaceHost
	if raw == "" {
		raw = defaultGitHubHost
	}
	host, err := githubhost.Parse(raw)
	if err != nil {
		return "", err
	}
	return host.String(), nil
}

// issueAccountCredentialScope grants a repository task the workspace account for
// repositories it has not attached. It is optional: an ineligible or refused
// grant yields no scope, and only cancellation fails the launch.
func (e *Executor) issueAccountCredentialScope(
	ctx context.Context,
	req *LaunchAgentRequest,
	infos []*repoInfo,
	profile []models.ProfileEnvVar,
	policy TaskGitCredentialPolicy,
) (*githubCredentialScope, error) {
	host, err := workspaceCredentialHost(policy)
	if err != nil || !hasManagedGitHubRepository(req, infos, profile) ||
		hasExplicitGitHubToken(req.Env, host) || hasExplicitGitHubTokenInProfile(profile, host) {
		return nil, nil
	}
	scope, eligible, err := e.scratchCLICredentialScope(ctx, req, policy, host)
	if err == nil && eligible {
		scope.ScratchCLI, scope.AccountScope = false, true
		lease, capability, issueErr := e.issueGitCredentialLease(ctx, scope)
		if issueErr == nil && lease.Token != "" {
			return &githubCredentialScope{
				AccountScope: true, Lease: lease.Token, ReissueCapability: capability.Token,
				TaskID: req.TaskID, SessionID: req.SessionID, Host: host, Protocol: httpsScheme,
			}, nil
		}
		err = issueErr
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		e.logger.Warn("workspace GitHub account access unavailable", zap.String("session_id", req.SessionID), zap.Error(err))
	}
	return nil, nil
}

func hasManagedGitHubRepository(req *LaunchAgentRequest, infos []*repoInfo, profile []models.ProfileEnvVar) bool {
	for _, info := range infos {
		if info != nil && managedGitCredentialProviderForProfile(info.Repository, true, req.Env, profile) == gitHubProviderID {
			return true
		}
	}
	return false
}
