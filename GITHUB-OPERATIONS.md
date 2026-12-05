### GitHub Operations
Skills use `gh` CLI by default. If a `gh` command fails (not installed, not authenticated, etc.), use whatever GitHub tools are available in the environment (MCP GitHub tools, API tools, etc.) to accomplish the same operation. The goal is the same — the tool may differ.

For multiline Markdown issue or PR bodies, use `gh ... --body-file <path>`; never send escaped
newlines through `--body`. After body edits, verify the live body because `gh pr edit` can no-op with
a Projects-classic warning; use REST PATCH if needed and refresh PR evidence because edits enqueue checks.

For PR review/fixup workflows, prefer the repo helpers before manually querying GitHub/GraphQL: `scripts/pr-await <PR>` to block until CI is terminal and get one report (do not manually poll `pr-state` on a timer in the primary conversation; preserve the documented `pr-poller` fallback when `pr-await` is unavailable), `scripts/pr-state --summary <PR>` for checks and unresolved-thread state, `scripts/pr-state --comment <comment_id>` for a full review-comment body, `scripts/pr-resolve list <PR>` for actionable unresolved review threads, and `scripts/pr-resolve reply <PR> <comment_id> <thread_id> "<body>"` to reply, resolve, and react in one call. In a shared worktree, a stale or locked `refs/remotes/origin/*` is not authoritative; read the remote SHA with `git ls-remote` and use an explicit `--force-with-lease=refs/heads/<branch>:<remote-sha>`.

A branch in GitHub's merge queue cannot be updated; before an authorized fixup
push, dequeue it, push the exact head, wait for required checks, and restore
queue membership. Otherwise report queue membership as a mutation blocker and
load `.agents/skills/pr-fixup/references/merge-queue.md`.

When a Kandev system message references an MCP tool that is not visible in the active tool list, use the runtime's tool discovery mechanism, such as `tool_search` when available, before falling back to a less specific workflow; if discovery exposes a qualified `mcp__kandev__<tool_name>` alias, call that active alias. Some task messaging and platform helpers are exposed on demand.

#### PR workflow event policy

GitHub blocks `pull_request_target` by default in public repositories.
A blocked run reports `startup_failure` before GitHub starts any jobs.
GitHub requires an explicit policy because this event can run with repository
secrets and write permissions.
[GitHub's default event policy](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target#default-policy-for-pull_request_target)

1. As a repository administrator, open **Settings → Actions → Policies** in `kdlbs/kandev`.
2. Create a policy named **Allow existing PR workflow events**. Set enforcement to **Active**.
3. Add each exact path as its own inclusion pattern.
   - `.github/workflows/claude-code-review.yml`
   - `.github/workflows/opencode-code-review.yml`
   - `.github/workflows/pr-docs.yml`
   - `.github/workflows/pr-size-label.yml`
   - `.github/workflows/pr-ui-evidence.yml`
   - `.github/workflows/pr-walkthrough.yml`
   - `.github/workflows/pr-walkthrough-reconcile.yml`
   - `.github/workflows/preview-env.yml`
   - `.github/workflows/revoke-ready-to-merge.yml`
4. Under **Restrict events**, select `pull_request_target`, `pull_request`,
   `merge_group`, and `workflow_dispatch`. Save the policy.

The four events cover all existing triggers in these nine files. Claude review
and previews also use `pull_request`. Documentation coverage also uses
`merge_group`. Documentation coverage and UI evidence also use
`workflow_dispatch`.

Verify the saved scope and any inherited policies with the repository API.
[GitHub Actions policy settings](https://docs.github.com/en/actions/how-tos/administer/control-workflow-execution)

```bash
gh api -H 'X-GitHub-Api-Version: 2026-03-10' --paginate \
  'repos/kdlbs/kandev/actions/policies?has_parents=true&per_page=100'
```

With `PR_WALKTHROUGH_ENABLED` set to `true`, add `generate-pr-walkthrough` to a
non-draft, same-repository pull request using maintainer credentials.
Verify that generation, publication, and linking succeeded for the current PR head.
Fetch the public HTML and compare it with the run's artifact. Verify that the
managed callout links to that same URL.

#### Protected OpenCode review environment

Before enabling trusted OpenCode review, open **Settings → Environments →
opencode-review-trusted**. Under **Deployment branches and tags**, select
**Selected branches and tags**. Add one **Branch** rule for `main`.

Store `OPENCODE_REVIEW_ENV_APP_PRIVATE_KEY` as a secret in that environment.
The same-repository OpenCode review job uses the environment to mint its App
token. Walkthrough generation uses the repository `OPENCODE_API_KEY`.
[Trusted OpenCode review design](docs/decisions/2026-07-23-opencode-review-evidence-trust.md)
