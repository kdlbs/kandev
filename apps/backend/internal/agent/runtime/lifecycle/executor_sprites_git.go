package lifecycle

import (
	"context"
	"errors"
	"time"

	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/gitconfigenv"
	"github.com/kandev/kandev/internal/scriptengine"
)

// A retained checkout can predate host login. Supply the helper to each
// authorized child independently of the prepare script and controller.
func spriteGitLoginEnv(env map[string]string) (map[string]string, error) {
	return gitconfigenv.Merge(env, map[string]string{
		"GIT_CONFIG_COUNT":   "2",
		"GIT_CONFIG_KEY_0":   gitHubCredentialHelperConfigKey,
		"GIT_CONFIG_VALUE_0": "",
		"GIT_CONFIG_KEY_1":   gitHubCredentialHelperConfigKey,
		"GIT_CONFIG_VALUE_1": `!f() { if test "$1" = get && test -n "$GH_TOKEN"; then printf 'username=x-access-token\npassword=%s\n' "$GH_TOKEN"; fi; }; f`,
	})
}

func spritePushBranch(req *ExecutorCreateRequest) string {
	if len(req.RemoteContributions) != 0 || len(req.ContributionDestinations) != 0 ||
		getMetadataString(req.Metadata, metadataCheckoutBranch) != "" || selectedCheckoutIsPullRequest(req.Metadata) {
		return ""
	}
	branch := getMetadataString(req.Metadata, MetadataKeyWorktreeBranch)
	base := getMetadataString(req.Metadata, MetadataKeyBaseBranch)
	if base == "" {
		base = getMetadataString(req.Metadata, "repository_branch")
	}
	if branch == scriptengine.RepositoryBranchName(base) {
		return ""
	}
	return branch
}

func (r *SpritesExecutor) prepareSpritePush(
	ctx context.Context, token string, sprite *sprites.Sprite, backend spriteBackend, req *ExecutorCreateRequest,
) error {
	branch := spritePushBranch(req)
	if branch == "" {
		return nil
	}
	step, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	_, err := r.runSpriteCommandOutput(step, token, sprite, backend, "bash", "-ec", spritePushSetup, "kandev-git", spritesWorkspacePath, branch)
	if err != nil {
		return errors.New("could not configure Sprite branch tracking. Check Git configuration and workspace permissions, then retry")
	}
	return nil
}

// Single-branch clones keep the base-only fetch mapping after unshallow.
// Limit additions to standard same-name mappings and default push routing.
const spritePushSetup = `
workspace=$1
branch=$2
test -e "$workspace/.git" || exit 0
cd "$workspace"
git check-ref-format "refs/heads/$branch" || exit 0
test "$(git symbolic-ref -q HEAD)" = "refs/heads/$branch" || exit 0
origin=$(git remote get-url origin) || exit 0
test "$(git remote get-url --push --all origin)" = "$origin" || exit 0
for key in remote.pushDefault remote.origin.push remote.origin.pushurl remote.origin.mirror "branch.$branch.pushRemote"; do
  if git config --get "$key" >/dev/null; then exit 0; fi
done
case "$(git config --get push.default || true)" in
  ""|simple|current|upstream) ;;
  *) exit 0 ;;
esac
test "$(git config --get "branch.$branch.remote" || echo origin)" = origin || exit 0
test "$(git config --get-all "branch.$branch.merge" || echo "refs/heads/$branch")" = "refs/heads/$branch" || exit 0

mappings=$(git config --get-all remote.origin.fetch) || exit 0
covered=false
while IFS= read -r mapping; do
  case "$mapping" in
    '+refs/heads/*:refs/remotes/origin/*'|"+refs/heads/$branch:refs/remotes/origin/$branch") covered=true ;;
    +refs/heads/*:refs/remotes/origin/*)
      ref=${mapping%%:*}
      name=${ref#+refs/heads/}
      test "$mapping" = "+refs/heads/$name:refs/remotes/origin/$name" || exit 0
      git check-ref-format "refs/heads/$name" || exit 0 ;;
    *) exit 0 ;;
  esac
done <<< "$mappings"
if ! "$covered"; then
  git config --local --add remote.origin.fetch "+refs/heads/$branch:refs/remotes/origin/$branch"
fi
if ! git config --get push.autoSetupRemote >/dev/null; then
  git config --local push.autoSetupRemote true
fi
`
