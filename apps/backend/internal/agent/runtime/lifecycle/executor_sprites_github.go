package lifecycle

import (
	"context"
	"errors"
	"strings"
	"time"

	sprites "github.com/superfly/sprites-go"

	"github.com/kandev/kandev/internal/executors/spritelogin"
)

// Probe without credentials. A cached installation is reused only after a
// successful attachment capability check. Installation never edits the image CLI.
const spriteGitHubInstall = `
set -euo pipefail
capable() { "$1" pr comment --help 2>/dev/null | grep -E '^[[:space:]]*--attach([[:space:]]|$)' >/dev/null; }
if capable gh; then printf '%s' "$PATH"; exit 0; fi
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
		return errors.New("Sprite GitHub login is unavailable for this checkout")
	}
	step, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	output, err := r.runSpriteCommandOutput(step, token, sprite, backend, "bash", "-ec", spriteGitHubInstall)
	path := string(output)
	if err != nil || path == "" || strings.ContainsAny(path, "\r\n\x00") {
		return errors.New("could not prepare a verified GitHub CLI with attachment support. Check Sprite network access to GitHub releases and retry")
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
	previous, _ := req.Metadata[MetadataKeySpriteHostLoginUsed].(bool)
	return !isFocusedSpriteExecution(ctx, req.PreviousExecutionID) && (previous || spriteHostLogin(req) || hasManagedGitHubBrokerEnv(req.Env))
}
