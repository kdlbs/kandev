# Kandev release highlights

For each PR targeting `kdlbs/kandev`, decide whether someone upgrading would
benefit from knowing about the change. Highlight significant new capabilities,
important fixes and noticeable performance improvements. Always explain a
breaking change and any action needed. Skip routine fixes, polish, maintenance,
CI, tests and internal refactors unless the effect warrants an upgrade note.
Every merged PR is indexed automatically. No skip file is needed.

1. Before opening the PR, draft one specific user outcome in plain English
   (up to 280 characters). Avoid implementation details and title repetition.
2. Once GitHub assigns a number, verify the base repository, head repository,
   branch and current head SHA. When a highlight is warranted and the branch
   is writable, add `.changelog/pr-<number>.json` on that same branch. For example:
   ```json
   {"schemaVersion": 2, "summary": "Find a file by name in the Changes panel."}
   ```
   Use `category: "breaking"` or `"warning"` for upgrade notices. Optional
   `media` needs a supported URL and descriptive alt text. Follow
   `scripts/release/pr-changelog.schema.json`. Preserve existing author edits
   and media. Never guess a number or add entries for other PRs.
3. Commit with the normal hooks, then run
   `node scripts/release/pr-changelog.mjs validate "$PR_NUMBER" "$BASE_SHA" HEAD`
   against the fetched PR base. Correct failures and validate again. Push
   normally and verify the remote PR head before handoff or enabling merge.
   If the head moved, reconcile first. Report missing write access and the
   proposed text instead of silently omitting a wanted highlight.
