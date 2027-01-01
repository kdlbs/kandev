package lifecycle

import (
	"context"
	"errors"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/executors/spritelogin"
	"github.com/kandev/kandev/internal/task/models"
)

// Probe without credentials. A cached installation is reused only after a
// successful attachment capability check. Installation never edits the image CLI.
const spriteGitHubInstall = `
set -euo pipefail
capable() { "$1" pr comment --help 2>/dev/null | grep -E '^[[:space:]]*--attach([[:space:]]|$)' >/dev/null; }
if capable gh; then printf '%s:%s' "$(dirname "$(command -v gh)")" "$PATH"; exit 0; fi
case "$(uname -m)" in
  x86_64) arch=amd64; digest=09e70fd99387e52be0194131aafbac111d3404970ccc0a936f77654bba5f691e ;;
  aarch64|arm64) arch=arm64; digest=46bb1b078dc84ce817b6a14dc1eeb3e1d7c7e6c16f61a84b73ed8a2f4466df02 ;;
  *) exit 1 ;;
esac
umask 077
name="gh_2.108.0_linux_$arch"
dir="$HOME/.local/share/kandev/tools/$name"
mkdir -p "$dir"
if ! capable "$dir/gh"; then
  tmp=$(mktemp -d "$dir/.install.XXXXXXXX")
  trap 'rm -rf "$tmp"' EXIT
  curl -fsSL --proto '=https' --max-time 90 "https://github.com/cli/cli/releases/download/v2.108.0/$name.tar.gz" >"$tmp/archive"
  printf '%s  %s\n' "$digest" "$tmp/archive" | sha256sum --check --status
  tar -xzf "$tmp/archive" -C "$tmp" "$name/bin/gh"
  mv -f "$tmp/$name/bin/gh" "$dir/gh"
fi
export PATH="$dir:$PATH"
capable gh
printf '%s' "$PATH"
`

func spriteHostLogin(req *ExecutorCreateRequest) bool {
	return req.ExecutorProfileResolved && req.ExecutorProfileConfig[spritelogin.Key] != ""
}

func (r *SpritesExecutor) prepareSpriteGitHub(ctx context.Context, sprite *sprites.Sprite, req *ExecutorCreateRequest, backend spriteBackend, token string) error {
	if !spriteHostLogin(req) {
		return nil
	}
	if req.Env["GH_TOKEN"] == "" || req.Env["GH_TOKEN"] != req.Env["GITHUB_TOKEN"] || selectedCheckoutIsPullRequest(req.Metadata) {
		return errors.New("GitHub login is unavailable for this Sprite checkout")
	}
	step, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	output, err := r.runSpriteCommandOutput(step, token, sprite, backend, "bash", "-ec", spriteGitHubInstall)
	path := string(output)
	if err != nil || path == "" || strings.ContainsAny(path, "\r\n\x00") {
		return errors.New("could not prepare a verified GitHub CLI with attachment support. Check Sprite network access to GitHub releases and retry")
	}
	if configured := req.Env["PATH"]; configured != "" {
		first, rest, _ := strings.Cut(path, ":")
		path = first + ":" + configured + ":" + rest
	}
	req.Env["PATH"] = path
	return nil
}

func spriteCloneURL(url string, _ map[string]string) string {
	if https := rewriteGitHubSSHToHTTPS(url); https != "" {
		return https
	}
	return url
}

// A retained instance keeps its original environment even when the profile
// no longer selects a login. The historical bit only forces replacement.
func shouldRefreshSpriteCredentials(ctx context.Context, req *ExecutorCreateRequest) bool {
	return !isFocusedSpriteExecution(ctx, req.PreviousExecutionID) && (spriteHadHostLogin(req) || spriteHostLogin(req) || hasManagedGitHubBrokerEnv(req.Env))
}

func spriteHadHostLogin(req *ExecutorCreateRequest) bool {
	previous, _ := req.Metadata[MetadataKeySpriteHostLoginUsed].(bool)
	return previous
}

func (m *Manager) resolveRecoveredSpriteLogin(ctx context.Context, info *WorkspaceInfo, req *ExecutorCreateRequest) error {
	if !spriteHostLogin(req) {
		return nil
	}
	if m.spriteGitHubLogin == nil || !m.recoveredSpriteLoginAllowed(ctx, info, req) {
		return errors.New("host GitHub login requires a trusted single-user Sprite and no other GitHub token. Check the executor profile")
	}
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := m.spriteGitHubLogin(timeout, req.ExecutorProfileConfig[spritelogin.Key])
	if err != nil {
		return errors.New("selected Sprite GitHub login unavailable. Sign in again with gh on the Kandev host or change the profile")
	}
	if req.Env == nil {
		req.Env = make(map[string]string)
	}
	req.Env["GH_TOKEN"] = token
	req.Env["GITHUB_TOKEN"] = token
	return nil
}

func (m *Manager) recoveredSpriteLoginAllowed(ctx context.Context, info *WorkspaceInfo, req *ExecutorCreateRequest) bool {
	if m.managedRuntimeSingleUserOwner == nil || req.WorkspaceID == "" || req.TaskID == "" || req.SessionID == "" ||
		!spritelogin.ValidSpriteLogin(models.ExecutorType(req.ExecutorType), req.ExecutorProfileConfig, nil) ||
		len(req.RemoteContributions) != 0 || len(req.ContributionDestinations) != 0 || selectedCheckoutIsPullRequest(req.Metadata) {
		return false
	}
	owner, ok := m.managedRuntimeSingleUserOwner()
	if !ok || owner == "" || info.OwnerUserID != owner {
		return false
	}
	if actor, ok := authn.IdentityFromContext(ctx); ok && (!actor.Synthetic || actor.UserID != owner) {
		return false
	}
	return trustedRecoveredSpriteCheckout(info.WorkspaceRepositories, req)
}

func trustedRecoveredSpriteCheckout(repositories []WorkspaceRepositorySpec, req *ExecutorCreateRequest) bool {
	for _, repo := range repositories {
		if repo.PRNumber != 0 || strings.HasPrefix(repo.CheckoutBranch, "refs/pull/") {
			return false
		}
	}
	for key := range req.Env {
		if spritelogin.IsGitHubTokenKey(key) {
			return false
		}
	}
	for _, key := range req.ApprovedSecretEnvKeys {
		if spritelogin.IsGitHubTokenKey(key) {
			return false
		}
	}
	return true
}
