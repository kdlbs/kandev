# Screenshot publication

This is step 7 of the [PR skill](../SKILL.md). Step numbers refer to that skill.

**Capture prerequisite:**
- Start repository UI verification with `/playwright-cli` or the managed E2E
  runner, rather than a connected personal browser or in-app browser tool.
  The CLI's default profile is isolated; do not use `--extension` or a user's
  persistent browser profile for disposable repository captures.
- If `pnpm --dir apps exec playwright-cli list` has no local browser, use the
  managed `apps/web` E2E runner with a disposable capture spec instead of
  treating capture as blocked. Name mobile specs `mobile-*.spec.ts`, write
  assets to ignored `apps/web/.pr-assets`, inspect/compress them, then remove
  the temporary spec and confirm `git status` is clean.
- Classify failures against the capability that failed. A connected-browser
  saved-site denial does not prove that the repository Playwright workflow
  cannot capture. Honor that tool's denial and any prohibition on alternate
  routes; do not evade it by changing hosts, ports, profiles, or providers.
  If alternate execution needs authorization, explain the boundary once and
  request it. Filesystem sandbox changes can justify retrying a failed local
  Playwright launch, but do not clear saved browser permissions. Report a
  capture blocker only with evidence from the authorized capture workflow.
- After opening a popover or dialog, assert that the intended surface is
  visible and await finite active CSS animations (`element.getAnimations().finished`)
  before capture; do not publish a mid-transition asset.
- For disposable capture specs, prefer the existing `prCapture` fixture from
  `apps/web/e2e/fixtures/test-base.ts`; it writes the expected filenames and
  manifest for PR assets.
- Keep captures for one spec file in a single test and use that test's one
  shared `prCapture` instance. Each test fixture flushes, and
  `PrAssetCapture.flush()` replaces manifest entries with the same capture
  key, so multiple tests or default-key instances leave only the last
  flush's assets. If multiple instances are necessary, give them distinct
  `captureKey` values or use separate spec files.
- Managed captures move previous assets to `apps/web/.pr-assets-history/`.
  Prefer one invocation. For separate runs, verify inputs and freshness
  before combining selected entries and revalidating the manifest.
  Explicit `pnpm e2e:clean` removes both active and archived captures.
- Reuse only fresh entries from `apps/web/.pr-assets/manifest.json`. After
  every capture, require a non-empty manifest with the intended fresh asset
  entries: `test -s apps/web/.pr-assets/manifest.json`. If it is absent or
  lacks the capture, do not treat the run as successful; rerun with `--host`
  and report the managed-runner gap.
- Start each publication attempt with a fresh PR-scoped capture directory.
  Before publishing, compare the manifest entries with the explicit expected
  viewport/capture list and reject stale files or unexpected entries.
- Before inspecting, compressing, or publishing the assets, verify that every
  manifest entry maps to an existing file under `apps/web/.pr-assets`. If any
  entry is missing, treat the capture as incomplete and restore or recapture
  the asset; revalidate the complete mapping immediately before publication.
- If required assets are missing, run the Playwright capture before
  publication; do not create the PR first.
- For a mobile capture through `pnpm e2e:run`, select the runner project
  before the Playwright separator and use a `mobile-*.spec.ts` filename:
  `pnpm e2e:run --project mobile-chrome e2e/tests/<area>/mobile-<capture>.spec.ts`.
  `--project` after `--` is only a Playwright argument and leaves the
  runner on its default Chromium project.
- In managed Docker E2E, write capture files directly to the mounted
  workspace path `/work/apps/web/.pr-assets/<name>.png`, not
  `testInfo.outputPath(...)`, which is container-local. After the run,
  confirm the host has the files before inspecting or compressing them.
- Reject any asset that exposes secrets, authentication tokens, or personally
  identifiable information and stop for recapture.
- Compress PNGs before embedding. Prefer a system `pngquant`; when it is
  unavailable, use the supported ephemeral fallback rather than skipping
  compression:
  ```bash
  if command -v pngquant >/dev/null 2>&1; then
    pngquant --quality 65-90 --ext .png --force apps/web/.pr-assets/*.png
  else
    (
      cd apps
      pnpm dlx pngquant-bin@9.0.0 --quality 65-90 --ext .png --force web/.pr-assets/*.png
    )
  fi
  ```

**Choose the GitHub publishing route before capture.** Use native attachments
when the authenticated actor can upload to the base repository and the host
supports them. Otherwise, use the fork fallback below when a suitable public
fork is available. The fallback does not require `gh --attach`. See
[GitHub's attachment guide](https://docs.github.com/en/github-cli/github-cli/attaching-files-with-github-cli)
and [the release announcement](https://github.blog/changelog/2026-09-01-github-cli-media-in-issues-pull-requests-and-comments/).

**Native attachments (GitHub only):** Require GitHub CLI **2.99.0 or newer**,
confirm `gh pr comment --help` lists `--attach`, and check authenticated
repository push access. Determine the target hostname from
`git remote get-url origin`. For a custom GitHub hostname, establish its
deployment type and attachment support first; GitHub Enterprise Server is
unsupported. If support cannot be established, use the fork fallback when
available. If installed `gh` is older than 2.99.0, download a current official
release to a temporary directory, verify its published checksum, and use
that binary for upload without replacing the system install. If native upload
prerequisites are unavailable, use the fork fallback when available or
report the blocker.

Keep assets in ignored `apps/web/.pr-assets` for native uploads. Images must
be within GitHub's 10 MB upload limit. Add a
`## Screenshots` section to a PR-scoped upload comment body using Markdown
image embeds with descriptive alt text and matching local paths:
```markdown
![Desktop task dialog](apps/web/.pr-assets/task-dialog-desktop.png)
![Mobile task dialog](apps/web/.pr-assets/task-dialog-mobile.png)
```
Upload before fetching the PR body for its final update. Run from the
repository root and repeat `--attach` once per manifest asset:
```bash
gh pr comment <PR_NUMBER> --body-file /tmp/pr-screenshots-<PR_NUMBER>.md \
  --attach apps/web/.pr-assets/task-dialog-desktop.png \
  --attach apps/web/.pr-assets/task-dialog-mobile.png
```
`gh` uploads each file and rewrites its local reference in place, preserving
Markdown alt text. Unreferenced attachments are appended at the end, so
reference every asset in the owned section. Quote paths containing spaces;
attach each file only once. For issue or PR comments, the same repeatable
flag works with `gh issue comment` and `gh pr comment`; for an unreferenced
image, `--attach 'path/to/shot.png#Descriptive alt text'` supplies its caption.
Read the created comment back through the API and require every expected
embed to contain an uploaded HTTPS URL with its alt text intact. On a
nonzero exit or lost response, inspect the PR's comments before retrying;
do not assume the upload or comment creation failed. Recover verified URLs
and retry only missing assets. Treat the upload comment as temporary.

Only after all uploads finish, fetch the live PR body and merge the
verified uploaded embeds into its owned screenshot section using the
live-body procedure below. Write the merged body with
`gh pr edit <PR_NUMBER> --body-file <merged-file>` **without `--attach`**.
Never combine attachment uploads with a post-creation body replacement:
the upload interval would separate the concurrency check from the write.

`gh pr edit` can fail on this repo (GraphQL touches the deprecated
Projects-classic API), or report success without changing the body. Treat
read-back as authoritative. If the intended section is absent, re-fetch
and merge the already uploaded URLs before falling back to REST. Never
REST PATCH local image paths: REST does not upload attachments. If upload
fails, use the fork fallback below when available, or report the blocker.
For REST, build the payload with
`jq --rawfile`, never by hand-escaping shell strings:
```bash
set -euo pipefail
PAYLOAD="/tmp/pr-body-<PR_NUMBER>-payload.json"
jq -n --rawfile body "<body-file>" '{body: $body}' > "$PAYLOAD"
jq empty "$PAYLOAD"
gh api --method PATCH repos/:owner/:repo/pulls/<PR_NUMBER> --input "$PAYLOAD" --silent
```
For a write-only PATCH, `--silent` prevents `gh` from decoding a response
body that the caller does not consume. Redirecting stdout to `/dev/null`
does not prevent a truncated or empty JSON response from making `gh` report
an error after the mutation succeeds. Read the resource back with a
separate GET and verify the intended change.

After the PR body is verified, delete the temporary upload comment, then
check that every image still loads in an unauthenticated session. If removal
breaks an image, post a replacement comment with the embeds and report that
the duplication remains necessary for anonymous access.
Never leave a duplicate screenshot comment as routine capture evidence.

**Fork fallback:** If the actor cannot upload against the base repository,
use a public fork where the actor has push access. Publish the validated
images on a dedicated media branch in that fork and embed immutable,
commit-pinned raw image URLs in the PR body. Do not add assets to the PR
branch. Verify each URL anonymously and verify the final PR body. If no
suitable public fork is available, report the concrete blocker. Fork-scoped
attachment uploads may be used when available, but verify anonymous image
access after publication; do not assume private or unpublished assets are
accessible to reviewers.

**JSON payloads:** Use `jq` (or an equivalent JSON tool) to build and
validate payloads without interpolating untrusted Markdown into shell
syntax. When command output is redirected, piped, or consumed by `jq` or
another parser, run the command directly and preserve stdout byte-for-byte.
Keep the REST fallback byte-preserving for command substitutions,
`xargs`, and any other consumer that expects unmodified Git or JSON output.

**Preserve the existing PR description:** The PR body is a shared, mutable
document. Preview automation and other bots may add sections after the PR
is created, so never PATCH a body reconstructed from the creation-time
template or a stale `/tmp/pr-body.md`.

This live-body procedure applies to every post-creation body edit, not only
screenshots. For each generated block, use operation-owned markers and
verify that its start and end markers occur exactly once before and after
the update.

1. Complete screenshot uploads first, then fetch the current body from
   GitHub and keep that pristine live response
   as the merge base:
   `gh pr view <PR_NUMBER> --json body | jq -j .body > /tmp/pr-body-<PR_NUMBER>-latest.md`.
2. Change only the section owned by this operation. For screenshots, wrap
   the section in `<!-- kandev-screenshots-start -->` and
   `<!-- kandev-screenshots-end -->` markers (or replace the existing
   `## Screenshots` block if those markers are not present). Preserve every
   byte outside that range, including
   `<!-- kandev-preview-start --> ... <!-- kandev-preview-end -->`.
3. Build a separate merged candidate, then re-fetch the live body immediately
   before `gh pr edit` or REST PATCH and compare the two live snapshots
   (not the candidate with a snapshot). Do not upload assets between this
   check and the write. Use PR-scoped temporary filenames, fail immediately on a
   differing `cmp`, and discard any payload on failure; never reuse a prior
   `/tmp` payload. Extract JSON bodies byte-for-byte with `jq -j .body` before
   `cmp`; `jq -r .body` appends a newline and can report a false mismatch.
   Verify the candidate or payload contains this PR's current body and
   required sentinels before writing. If it changed, re-fetch and merge
   again; do not overwrite the newer body.
4. After writing, read the body back and verify both the intended change and
   all previously present sentinel sections are still present. For edits to
   evidence or validation text, compare claims about files, tests, and
   commands with the latest verification and correct stale counts before
   reporting the PR. A body mutation can start fresh documentation/check
   work and invalidates the prior PR snapshot, so refresh `pr-state` and
   `pr-resolve` and rerun the appropriate `pr-await` wait before treating
   the PR as complete.

The REST PATCH endpoint replaces the complete body and does not provide a
convenient description-level compare-and-swap, so this fetch/merge/check
sequence is required even when the edit appears small.

Before treating screenshot publication as complete, read the submitted body
with `gh pr view <PR_NUMBER> --json body --jq .body`. Require exactly the
expected screenshot entries, each a Markdown image embed pointing to an
uploaded HTTPS asset, with its descriptive alt text intact. Reject unresolved
local paths, bare image links, duplicate entries, or missing viewport assets.

Never commit PR screenshot binaries to the PR branch. If already tracked,
remove them from its tip with `git rm`. `docs/screenshots/` is for product
documentation imagery intended to merge. Preserve legacy media refs still
referenced by existing PRs; deleting them breaks those historical embeds.
