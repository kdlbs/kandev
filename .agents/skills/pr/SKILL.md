---
name: pr
description: Open a pull request from a verified, pushed branch. Run /pr-fixup for ready PRs.
---

# PR

## Planner Entry

Use the assigned delivery session or the primary conversation by default.
Create the PR after commit, task-defined checks and push. Continue ready
PR monitoring via `/pr-fixup` unless the workflow assigns it to a later step.

> **Host detection:** This skill works on GitHub, GitLab, and Azure Repos. Detect the host before publication by inspecting `git remote get-url origin`:
> - URL contains `dev.azure.com`, `visualstudio.com`, or `ssh.dev.azure.com` → use the **Azure Repos flow** below.
> - URL contains `github.com` (or any host you have configured for GitHub) → use the **GitHub flow** below.
> - URL contains `gitlab` (e.g. `gitlab.com`, `gitlab.acme.corp`) → use the **GitLab flow** at the bottom of this file.
> - For self-managed hosts, the user's repository configuration determines the host.
>
> **GitHub tool selection:** The GitHub flow uses `gh` CLI by default. If `gh` is unavailable or fails, including a 401 authentication error, use structured GitHub connector/API tools for PR, check, and review data; authentication failure is unknown state, never clean state.
> **GitLab tool selection:** The GitLab flow prefers `glab` CLI when available; otherwise it shells `curl` against the REST v4 API using `$GITLAB_TOKEN` (which the agent runtime injects from the user's secrets store).
> **Azure Repos tool selection:** The Azure flow prefers `az repos pr create` with the Azure DevOps extension. Auth can come from an existing `az login` session or `AZURE_DEVOPS_EXT_PAT`.

## Available skills

- **`/commit`** — Creates the artifact after task-defined checks pass.
- **`/pr-fixup`** — Wait for CI checks and CodeRabbit, Greptile, Claude, OpenCode, and cubic review feedback, fix any failures or valid comments, and push.

## Options

- `--draft` — create the PR as draft and skip the fixup step. Use when the work is not ready for review.
- Default (no flag) — create as ready-for-review and continue with `/pr-fixup` in the same conversation.

**Publishing-state precedence:** explicit user state (`--draft` or an explicit
ready-for-review request) wins. When a workflow explicitly calls for a
pre-review draft, use `--draft` without reconfirmation and leave promotion
to the assigned delivery step. If the `github:yeet` plugin is explicitly
selected, follow its draft default only when the user did not request either
state; otherwise `/pr` defaults to ready-for-review. Always report the result.

## Steps

Track these steps with an internal todo/checklist and mark them complete as you go.
Do not create, update, or delete Kandev subtasks for this workflow unless the user
explicitly requests task tracking.

1. **Uncommitted changes:** If there are dirty or staged changes, stop: commit
   and the affected task checks are required first.

2. **Branch:** If on `main` or `master`, stop and ask the user for a feature
   branch. Otherwise use the current feature branch as-is.

3. **Remote state:** Confirm the branch has an upstream and the remote contains
   the local `HEAD`. If not, run `/push` before creating the PR.

   **CI artifact bootstrap:** If the diff introduces a CI-consumed registry tag
   or artifact that a workflow on this branch must publish first, follow that
   publisher's documented bootstrap path before rerunning consumer checks.
   Request explicit user approval before a `workflow_dispatch` or other action
   writes a shared registry, and verify the target tag/digest exists.

4. **Screenshots — capture and validate before publication.** For GitHub UI
   changes, choose the publication route in step 7 before capture. Check native
   attachment prerequisites only when using native uploads. For
   every host, capture fresh screenshots for every affected viewport of a
   UI-visible change before creating the PR. For repository UI, use
   `/playwright-cli` with an isolated headless
   session or the managed `apps/web` E2E runner. See step 7 for capture routing
   and blocker classification. When the changed surface is structurally absent
   on another viewport, record that rationale instead of capturing an unrelated
   screen.
   Use synthetic or redacted data, validate the assets, and compress PNGs using
   the recipe in step 7. If capture is impossible, document the concrete
   blocker in the PR description and continue publication. The screenshot check
   will fail until evidence is added or a maintainer applies
   `no-screenshots-allow`. UI candidate PRs should include a fresh HTTPS
   Markdown image with descriptive alt text in `## Screenshots` when capture is
   possible.
   The `UI screenshots` status applies to fork PRs too and checks presence;
   reviewers assess freshness, visibility, relevance, and affected viewport
   coverage. Only a maintainer can apply the exact `no-screenshots-allow` label
   for a false positive or explained capture limitation. For non-UI changes,
   record that screenshots are not required and continue.

5. **Create the PR.** Before creating, check open PRs for the current branch and
   inspect task-linked PR metadata. Reuse an existing PR; create a duplicate only
   when the user explicitly requests separate PRs. Use `--draft` if requested,
   otherwise create as ready-for-review.

   **Architecture and scope gate:** Before running any PR creation command, verify
   the authenticated actor's repository permission. Do not treat a user statement
   as proof of maintainer status. On GitHub, query
   `gh api repos/{owner}/{repo}/collaborators/{login}/permission`; `push`,
   `maintain`, and `admin` permissions are write-authorized, so those actors may
   open large or architectural PRs directly. On other hosts, use the equivalent
   repository permission check. When the host confirms write access, the
   permission itself satisfies this gate and no linked issue is required solely
   for this purpose. If permission cannot be verified, or the actor has no write
   access, require a linked issue with maintainer discussion before opening a
   large or architectural PR. If that issue or discussion is missing, stop and
   report the blocker. Do not create an issue or open a PR solely to start the
   discussion. Prefer one logical change and the smallest practical diff; split
   unrelated cleanup, refactoring, and feature work into separate PRs.

   **PR title** must follow Conventional Commits format (see `/commit` for full rules). CI validates via `pr-title.yml` — the PR title becomes the squash-merge commit used for release notes.

   **PR body** must be built from `.github/pull_request_template.md`; fail fast if it is missing. Read the whole template before writing the body. Treat HTML comments as authoring instructions for the agent, not as output:
   - Fill the template's required sections from the actual diff, commits, and verification performed.
   - Remove optional sections that add no value for this change.
   - Preserve static required sections such as checklists exactly as the template provides them; do not pre-fill unchecked boxes.
   - For docs-only PRs, keep code-centric checklist items unchanged when they do not apply, and list the docs-safe validation commands actually run.
   - Include related issue closing text only when an actual issue number is known.
   - Remove all HTML comments/placeholders from the final body.
   - Do NOT add tool attribution footers.
   - Before creating the PR, self-check that the final body has no `<!--`, no empty required sections, and no placeholder text.
   - If the diff touches user-visible UI, add the already captured assets under the template's `## Screenshots` heading after the PR is created (step 7).
   ```bash
   test -f .github/pull_request_template.md
   # Build /tmp/pr-body.md from the template, using comments as instructions
   # and removing them from the final file.
   gh pr create [--draft] --title "type: description" --body-file /tmp/pr-body.md
   ```

   Do not fall back to hand-composed `--body` prose. If creation fails, surface the exact stderr, fix the template/body-file problem, and retry with `--body-file`.

   If `gh pr create` fails after the branch is pushed with a credential-lease
   or repository-scope error, use the REST fallback with the same template body.
   Build the payload with `jq --rawfile` and submit it with
   `gh api --method POST repos/<owner>/<repo>/pulls --input <payload-file>`;
   preserve the validated title, head, base, and body, and never hand-escape
   Markdown or JSON.

   After creating the PR through `gh pr create` or the REST fallback, fetch it
   with `gh pr view <number> --json url,state,headRefName,baseRefName,headRefOid`.
   Verify it is open and its head/base match the intended branch and target
   before reporting the URL. Register each confirmed work URL using
   [task registration](references/task-registration.md).

   For every new or existing Kandev PR, [evaluate release highlights](references/release-highlights.md) and commit a note for standout changes before handoff.

6. **Ready PRs** — Finish required screenshots, then hand off to assigned QA
or use [batched fixup](../pr-fixup/references/waiting.md#initial-review-window) directly.

7. **Screenshots — publish already captured assets.** If the diff touches
   user-visible UI (typically under `apps/web/`, excluding e2e-only or
   backend-only edits), read and follow
   [screenshot publication](references/screenshot-publication.md) before
   treating the PR as complete. Do not wait to be asked.

8. **Report the PR URL** after task registration and applicable steps. For a ready GitHub PR, continue with `/pr-fixup` when requested.

## Other hosts

- Azure Repos remote: read [the Azure Repos flow](references/azure-repos.md).
- GitLab remote: read [the GitLab flow](references/gitlab.md).
