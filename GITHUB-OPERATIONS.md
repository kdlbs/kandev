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
   - `.github/workflows/full-ci-gate.yml`
   - `.github/workflows/full-ci-review-signal.yml`
   - `.github/workflows/opencode-code-review.yml`
   - `.github/workflows/pr-docs.yml`
   - `.github/workflows/pr-size-label.yml`
   - `.github/workflows/pr-ui-evidence.yml`
   - `.github/workflows/pr-walkthrough.yml`
   - `.github/workflows/pr-walkthrough-reconcile.yml`
   - `.github/workflows/preview-env.yml`
   - `.github/workflows/revoke-ready-to-merge.yml`
4. Under **Restrict events**, select `pull_request_target`, `pull_request`,
   `pull_request_review`, `workflow_run`, `merge_group`, and
   `workflow_dispatch`. Save the policy.

The six events cover all triggers in these workflows. Claude review
and previews also use `pull_request`. Documentation coverage also uses
`merge_group`. Documentation coverage and UI evidence also use
`workflow_dispatch`.

`full-ci-gate.yml` uses `pull_request_target` only to publish a status from
trusted code after reading PR and workflow metadata. It does not check out PR
files or execute candidate artifacts. Review events run
`full-ci-review-signal.yml` with no repository permissions; it relays only a
PR number and source-head SHA as an artifact. The trusted `workflow_run`
publisher validates the signal workflow identity, cross-checks the captured
SHA against any available PR association and the live PR head, re-reads review
history, and serializes the status write by the current source-head SHA with
`queue: max`. It never uses the review run's own base SHA as the PR head, and a
delayed signal for an old head cannot write status on the new head. A workflow
run's PR association is not a substitute for the event-time artifact because it
is not guaranteed to preserve the reviewed head. The artifact is only an
identity locator, never a verdict or executable input.

The status publisher has `actions: read` and `statuses: write`; it cannot
cancel workflows. Only the separate trusted `pull_request_target` synchronize
cleanup job has `actions: write`, and it cancels only obsolete Full CI runs
after rechecking the live PR head. Review-signal runs are processed only after
completion, never while requested or in progress.

The optional `KANDEV_PR_CLEANUP=observe` repository variable enables a
separate read-only inventory on close and synchronize. Leave it unset
to disable observation. All proposed expansion modes remain disabled.
The existing synchronize cancellation still runs independently. Compare
each proposed run and attempt in the observer log with its workflow,
source repository, branch, head, commit associations and current PR state.
A proposal is a snapshot. A rerun or reopen can invalidate it immediately.
On a mismatch disable observation, let queued observations drain and
recheck the PR and attempt history. For any lost current work restore
quick evidence and obtain explicit authorization before retrying Full CI.
Never treat a proposal as permission to cancel or as proof of saved time.
Keep the GitHub App-bound `Full CI Gate` status required on `main` alongside
the six existing required contexts. Direct PR workflows always use the quick
route; only `run-full-ci` admits the expensive PR suites. The existing required
full-wrapper names stay stable and appear as skipped jobs before admission;
GitHub treats skipped jobs as successful required checks. They do not publish
suite verdicts. Only admitted full wrappers publish those verdicts.

#### Merged direct cleanup rollout

`.github/workflows/obsolete-pr-cleanup.yml` is not included in the active
`pull_request_target` event policy by this change. It also requires the exact
repository variable `KANDEV_PR_CLEANUP=merged-direct`. A maintainer must
approve the rollout separately, add only this workflow path to the event
policy, and set the variable before the writer can receive eligible closes.
Keep the gate, draft checks, `run-full-ci` starter and existing synchronize
cancellation available during the rollout.

Review every structured run receipt from the first natural merged PRs.
Distinguish queued jobs from assigned runner time and confirm the exact run
attempt after each request. If an outcome is unknown, the writer reports
conflict or unknown state, stops later writes for that delivery and does not
retry. Disable the variable and remove the workflow's event-policy entry to
roll back. Drain or stop only queued/running instances of this workflow under
maintainer authority, then inspect their exact run attempts and preserve the
other cleanup and required check paths. For a suspected false cancellation,
pause affected delivery and use the current-candidate recovery above.

A completed failed review signal whose event-time artifact matches one current
PR head publishes `pending`, invalidating any earlier green status until a
maintainer reconciles it. Unrelated same-head CI completions do not clear this
hold; only an explicit trusted manual dispatch can clear it. If hold status
cannot be read, the publisher keeps the gate pending. If the artifact is
missing, even a unique PR association cannot prove the reviewed head; the
trusted resolve job fails and provides a manual recovery notice. Reconcile from
a trusted checkout on `main`:

```bash
gh workflow run full-ci-gate.yml --ref main -f pull_number=<PR>
```

Confirm the resulting status targets the current open main PR head. Keep
independent review protection: a missing artifact can leave an older status
visible until a maintainer reconciles it.

An advance of `main` alone does not trigger a write to every open PR. A
previously published PR-head status can remain visible until the next trusted
event or manual reconciliation. Before relying on it, reconcile the PR and
confirm the gate evaluated the current merge revision. Keep current-revision
and merge-group checks independently enforced during rollout.

A PR that changes `.github/workflows/` needs a current-head approval from
another repository member. A person's PR from a `kdlbs/kandev` branch does not,
if no other open PR shares its head, so agent-written workflow changes opened
that way merge without a second review. Fork and bot PRs still need one. A
change request blocks every PR, even after a push, until that reviewer approves
or it is dismissed.

#### Requesting Full CI

Add `run-full-ci` once, after review. It stays active: every later push or
reopen requests Full CI for the new candidate. Remove it to stop that.

Admission requires all six quick checks to have passed for the current test
merge. A request made earlier is refused, and `Full CI Gate` re-runs that exact
run once the last check passes. Do not remove and re-add the label, and do not
re-run an active, failed or cancelled set this way.

If nothing starts after six green checks:

- A newer `main` tip alone does not block. If GitHub has recomputed the test
  merge, the earlier checks no longer cover it: update the PR branch.
- A fork run held for approval needs a maintainer.
- Otherwise check the `Find a labeled PR's waiting Full CI run` step of the
  latest `Full CI Gate` run, then re-run the refused `Full CI Request` run by
  hand. Admission decides again.

#### Label-only verification on Kandev PRs

1. Keep the six existing required contexts and `Full CI Gate` required on
   `main`. Every direct PR runs applicable quick checks regardless of draft
   state, fork status or repository variables. The direct suite contexts are
   `Backend quick checks`, `Frontend quick checks` and `E2E quick checks`.
   `Run Backend Tests`, `Frontend Tests Passed` and `E2E Tests Passed` keep
   their required names and are skipped as placeholders until Full CI is
   admitted. `Full CI Request` runs on PR open, label, synchronize and reopen
   events to report those names. Skipped jobs satisfy required contexts but
   provide no suite verdict. Without `run-full-ci`, Full CI Gate succeeds only
   after all six quick contexts pass. With the label, the gate waits for full
   wrapper and child evidence.
2. After review, add the exact `run-full-ci` label to request expensive PR
   verification. `safe-to-review` and other labels do not request Full CI.
   Admission starts one full set once all six exact quick checks pass on the
   current tested merge. A label added early stays active until those checks
   finish.
3. Keep the label for later pushes if each new candidate should receive Full
   CI automatically. A labeled push can start Full CI as soon as its six quick
   checks pass, before renewed review finishes. Remove the label to stop future
   sets. A push invalidates old quick and full evidence; the new candidate must
   pass its own six checks.
4. A fork run held for approval needs a maintainer's ordinary GitHub approval.
   Do not use privileged events to bypass the hold. If admission or status
   publication is ambiguous, reconcile from the trusted `main` workflow and
   confirm the current source head and tested merge SHA before relying on it.

Use `gh api repos/kdlbs/kandev/rules/branches/main` and
`scripts/pr-state --summary <PR>` to compare the live rules and candidate.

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
