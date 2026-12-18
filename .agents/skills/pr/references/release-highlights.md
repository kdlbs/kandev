# Kandev release highlights

For each PR targeting `kdlbs/kandev`, decide whether someone upgrading would
benefit from knowing about the change. Highlight significant new capabilities,
important fixes and noticeable performance improvements. Always explain a
breaking change and any action needed. Skip routine fixes, polish, maintenance,
CI, tests and internal refactors unless the effect warrants an upgrade note.
Every merged PR is indexed automatically. No skip file is needed.

1. Before opening the PR, write one short sentence in plain English
   (up to 280 characters). Speak directly to the reader. For a new capability,
   explain what they can now do and where to find it. For a fix, explain what
   now works and when it matters. For warnings, explain the risk. For
   breaking changes, state what stops working and how to adapt. Include
   relevant security risks, data loss and eligibility limits.
2. Once GitHub assigns a number, verify the base repository, head repository,
   branch and current head SHA. When a highlight is warranted and the branch
   is writable, add `.changelog/pr-<number>.json` on that same branch. For example:
   ```json
   {"schemaVersion": 2, "summary": "You can now use Kandev in French by choosing Français in Settings > General > Appearance."}
   ```
   Use `category: "breaking"` or `"warning"` for upgrade notices. Optional
   `media` needs a supported URL and descriptive alt text. Follow
   `scripts/release/pr-changelog.schema.json`. Preserve existing author edits
   and media. Never guess a number or add entries for other PRs.
3. Commit with the normal hooks. From the PR branch, fetch the exact base
   commit and validate the entry before pushing. If GitHub CLI cannot infer
   the PR from a fork, pass its verified URL to `gh pr view`.

   ```bash
   set -e
   PR_NUMBER=$(gh pr view --json number,url --jq 'select(.url | startswith("https://github.com/kdlbs/kandev/pull/")) | .number')
   test -n "$PR_NUMBER"
   BASE_SHA=$(gh api "repos/kdlbs/kandev/pulls/$PR_NUMBER" --jq .base.sha)
   git fetch --no-tags https://github.com/kdlbs/kandev.git "$BASE_SHA"
   node scripts/release/pr-changelog.mjs validate "$PR_NUMBER" "$BASE_SHA" HEAD
   ```

   Correct failures and validate again. Push normally and verify the remote
   PR head before handoff or enabling merge. If the head moved, reconcile
   first. Report missing write access and the proposed text if blocked.
