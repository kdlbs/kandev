#!/usr/bin/env bash
set -euo pipefail

# Only trusted workflow files occupy the execution worktree.
case "${REVIEW_DIR:-}" in
  .opencode-review|.claude-review) ;;
  *) echo 'Invalid review output directory' >&2; exit 1 ;;
esac
[[ "${BASE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || { echo 'Invalid BASE_SHA' >&2; exit 1; }
[[ "${HEAD_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || { echo 'Invalid HEAD_SHA' >&2; exit 1; }
VERIFY_CURRENT_HEAD="${VERIFY_CURRENT_HEAD:-0}"
[[ "$VERIFY_CURRENT_HEAD" == 0 || "$VERIFY_CURRENT_HEAD" == 1 ]] || { echo 'Invalid VERIFY_CURRENT_HEAD' >&2; exit 1; }

current_pr_head() {
  [[ "${GITHUB_REPOSITORY:-}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || {
    echo 'Invalid GITHUB_REPOSITORY' >&2
    return 1
  }
  [[ "${PR_NUMBER:-}" =~ ^[1-9][0-9]*$ ]] || {
    echo 'Invalid PR_NUMBER' >&2
    return 1
  }

  local current_head
  if ! current_head="$(gh api "repos/${GITHUB_REPOSITORY}/pulls/${PR_NUMBER}" --jq .head.sha)"; then
    echo 'Unable to verify the current PR head; refusing to prepare review input' >&2
    return 1
  fi
  [[ "$current_head" =~ ^[0-9a-f]{40}$ ]] || {
    echo 'GitHub returned an invalid current PR head SHA' >&2
    return 1
  }
  printf '%s' "$current_head"
}

mark_superseded() {
  local current_head="$1"
  rm -rf "$REVIEW_DIR"
  printf 'review_result=superseded\n' >> "$GITHUB_OUTPUT"
  {
    printf '## Review superseded\n\n'
    printf 'PR #%s advanced from `%s` to `%s` before this review could use its inputs. No review was posted.\n\n' \
      "$PR_NUMBER" "$HEAD_SHA" "$current_head"
    printf 'To review the current head, remove and reapply `safe-to-review` or request `@claude review`. Fork approval rules remain in effect.\n'
  } >> "$GITHUB_STEP_SUMMARY"
  echo "::notice::PR #${PR_NUMBER} review for ${HEAD_SHA} was superseded by ${current_head}; request a fresh authorized review for the current head."
  exit 0
}

if [[ "$VERIFY_CURRENT_HEAD" == 1 ]]; then
  : "${GITHUB_OUTPUT:?GITHUB_OUTPUT is required when verifying the current PR head}"
  : "${GITHUB_STEP_SUMMARY:?GITHUB_STEP_SUMMARY is required when verifying the current PR head}"
  current_head="$(current_pr_head)" || exit 1
  if [[ "$current_head" != "$HEAD_SHA" ]]; then
    mark_superseded "$current_head"
  fi
fi

if [[ "$VERIFY_CURRENT_HEAD" == 1 ]]; then
  if history_output="$(bash .github/scripts/pr-walkthrough-history.sh 2>&1)"; then
    [[ -z "$history_output" ]] || printf '%s\n' "$history_output"
  else
    history_status=$?
    if ! current_head="$(current_pr_head)"; then
      printf '%s\n' "$history_output" >&2
      exit "$history_status"
    fi
    if [[ "$current_head" != "$HEAD_SHA" ]]; then
      mark_superseded "$current_head"
    fi
    printf '%s\n' "$history_output" >&2
    exit "$history_status"
  fi
else
  bash .github/scripts/pr-walkthrough-history.sh
fi
git fetch --no-tags origin "$BASE_SHA"
test "$(git rev-parse HEAD)" = "$TRUSTED_SHA"

rm -rf "$REVIEW_DIR"
mkdir -p "$REVIEW_DIR"
python3 .agents/skills/pr-walkthrough/scripts/pr-walkthrough-context \
  --repo "$GITHUB_WORKSPACE" \
  --base-sha "$BASE_SHA" \
  --head-sha "$HEAD_SHA" \
  --output-dir "$REVIEW_DIR/head-context"

RANGE="$BASE_SHA...$HEAD_SHA"
git diff --no-ext-diff --no-textconv --find-renames --find-copies --unified=80 "$RANGE" > "$REVIEW_DIR/review.patch"
git diff --no-ext-diff --no-textconv --name-only "$RANGE" > "$REVIEW_DIR/files.txt"
{
  printf 'Review mode: full-pr\nDiff range: %s\n' "$RANGE"
  printf 'Workflow definition: %s\n' "${GITHUB_WORKFLOW_REF:-}"
  printf 'Workflow SHA: %s\nCheckout SHA: %s\n' "$TRUSTED_SHA" "$(git rev-parse HEAD)"
  printf 'Prepared head context: %s/head-context/manifest.json\n\n' "$REVIEW_DIR"
  printf 'Changed files:\n'
  sed 's/^/- /' "$REVIEW_DIR/files.txt"
  printf '\nTrusted repository guidelines:\n'
  sed -n '1,220p' AGENTS.md
  printf '\nTrusted code review skill:\n'
  sed -n '1,220p' .agents/skills/code-review/SKILL.md
} > "$REVIEW_DIR/guidelines.md"
if [[ "$VERIFY_CURRENT_HEAD" == 1 ]]; then
  current_head="$(current_pr_head)" || exit 1
  if [[ "$current_head" != "$HEAD_SHA" ]]; then
    mark_superseded "$current_head"
  fi
  printf 'review_result=ready\n' >> "$GITHUB_OUTPUT"
fi
printf 'mode=full-pr\nrange=%s\n' "$RANGE" >> "$GITHUB_OUTPUT"
