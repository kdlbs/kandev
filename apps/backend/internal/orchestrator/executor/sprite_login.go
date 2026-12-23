package executor

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/executors/spritelogin"
	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/task/models"
)

var errSpriteHostDenied = errors.New("host GitHub login requires a trusted single-user Sprite and no other GitHub token. Check the executor profile")

func (e *Executor) applySpriteHostLogin(ctx context.Context, req *LaunchAgentRequest, infos []*repoInfo, vars []models.ProfileEnvVar, resolved bool) error {
	login := req.ExecutorProfileConfig[spritelogin.Key]
	if login == "" {
		return nil
	}
	if !req.ExecutorProfileResolved || !resolved || req.WorkspaceID == "" || req.TaskID == "" || req.SessionID == "" ||
		!spritelogin.ValidSpriteLogin(models.ExecutorType(req.ExecutorType), req.ExecutorProfileConfig, vars) ||
		!e.isSpriteHostLoginOwner(ctx, req) || !trustedSpriteCheckout(req, infos) {
		return errSpriteHostDenied
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resolve := e.spriteGitHubLogin
	if resolve == nil {
		resolve = github.ResolveVerifiedGitHubLogin
	}
	token, err := resolve(ctx, login)
	if err != nil || token == "" {
		return errors.New("selected Sprite GitHub login unavailable. Sign in again with gh on the Kandev host or change the profile")
	}
	req.Env[envGHToken] = token
	req.Env[envGitHubToken] = token
	return nil
}

func (e *Executor) isSpriteHostLoginOwner(ctx context.Context, req *LaunchAgentRequest) bool {
	if e.managedRuntimeSingleUserOwner == nil {
		return false
	}
	owner, ok := e.managedRuntimeSingleUserOwner()
	if !ok || owner == "" || req.OwnerUserID != owner {
		return false
	}
	if id, present := authn.IdentityFromContext(ctx); present && (!id.Synthetic || id.UserID != owner) {
		return false
	}
	for k := range req.Env {
		if spritelogin.IsGitHubTokenKey(k) {
			return false
		}
	}
	return true
}

func trustedSpriteCheckout(req *LaunchAgentRequest, infos []*repoInfo) bool {
	if req.RemoteContribution != nil || req.ContributionDestination != nil {
		return false
	}
	if ref, _ := req.Metadata["selected_checkout_ref"].(string); strings.HasPrefix(ref, "refs/pull/") {
		return false
	}
	for _, info := range infos {
		if info == nil || info.RemoteContribution != nil || info.ContributionDestination != nil || info.PRNumber > 0 || strings.HasPrefix(info.CheckoutBranch, "refs/pull/") {
			return false
		}
		if info.Repository == nil {
			continue
		}
		for _, binding := range info.Repository.SecretBindings {
			if spritelogin.IsGitHubTokenKey(binding.Key) {
				return false
			}
		}
	}
	return true
}
