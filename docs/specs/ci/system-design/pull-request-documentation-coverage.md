---
status: current
last_updated: 2026-11-05
system: ci
requirements:
  - REQ-CI-PR-DOCS-001
  - REQ-CI-PR-DOCS-002
  - REQ-CI-PR-DOCS-003
  - REQ-CI-PR-DOCS-004
---

# Pull request documentation coverage system design

## Ownership and mapping

CI owns the contributor coverage policy and its trusted execution. Application systems continue to own their specifications.

| Requirement | Design sections |
| --- | --- |
| REQ-CI-PR-DOCS-001 | Classification; Artifact contract |
| REQ-CI-PR-DOCS-002 | Events and overrides |
| REQ-CI-PR-DOCS-003 | Reporting and consistency; Merge queue; Security |
| REQ-CI-PR-DOCS-004 | Exact-revision requirement lookup; API read strategy; Events and overrides |

## Components

Files:

- `.github/workflows/pr-docs.yml`: trusted orchestration, PR and merge-group entry points.
- `.github/scripts/pr-docs.cjs`: pure classification and reference validation, plus the bounded GitHub API adapter.
- `.github/scripts/pr-docs-git.cjs`: bounded exact-head Git-object fetch and requirement-path lookup.
- `.github/scripts/pr-docs.test.cjs`: Node built-in test runner, with fake GitHub responses.
- `.github/scripts/pr-docs-workflow-contract_test.py`: workflow event, permission, and registration contract tests.

Register tests in `.github/workflows/lint-action-pinning.yml`, following the existing PR size workflow contract test pattern.

## Classification

Use an explicit exemption list. A changed path outside it requires coverage, including unknown roots and runtime configuration.
Evaluate both old and new paths for renames; deleting runtime code still requires coverage.

Initial exemptions:

- `docs/**` and Markdown files, including `AGENTS.md` and `CONTRIBUTING.md`.
- Go `*_test.go`; JS/TS `*.test.*` and `*.spec.*` restricted to JS/TS source extensions; `apps/web/e2e/**`.
- `apps/web/src/locales/<locale>/<namespace>.json`.
- Exact canonical registry source `plugin-registry/plugins.yaml`.
- Exact lock basenames `pnpm-lock.yaml`, `package-lock.json`, `yarn.lock`, `go.sum`, and `Cargo.lock`.
- Recognized non-Markdown harness files: `.codex/agents/*.toml`, `.codex/config.toml`, `.claude/settings.json`, and `.cursor/rules/*.mdc`.
- CI infrastructure paths `.github/workflows/**`, `.github/scripts/**`, and `.github/actions/**`. These change the delivery pipeline, not shipped product behavior, and are already governed by workflow contract tests.
- Architecture-lint tooling under `scripts/architecture_lint/**`, `scripts/architecture_lint_tests/**`, and `config/architecture-lint/**`, plus the exact entrypoints `scripts/lint-architecture.py` and `scripts/lint-architecture.test.py`. This boundary follows the repository-tooling ownership recorded in the [architecture lint decision](../../../decisions/2026-08-01-architecture-lint-budgets.md); it does not cover other `scripts/` or `config/` paths.

Keep other `plugin-registry/**` paths subject to normal coverage. Do not exempt all JSON, YAML, assets, scripts, package manifests, Rust files, workflows, generated directories, or files containing the word `test`.
These can change shipped behavior or repository contracts. The `.github/` CI exemption is a directory-scoped rule; a workflow, script, or action outside `.github/` still requires coverage.
Architecture-lint paths are also explicit and boundary-scoped. A mixed pull request still requires coverage for each unrelated or application path, and a rename into an exempt path retains the original path for classification.
Add exemptions later only with concrete fixtures.
This conservative policy creates false positives for small runtime fixes and refactors. The explicit label is their escape hatch.

## Artifact contract

Select added or modified `docs/plans/<initiative>/task-<NN>-<slug>.md` files from the complete PR diff.
A pure rename with no content change does not qualify. Require at least one qualifying work order.
Read selected work orders and references at the exact PR head through the content API, as bounded text data.

Validate the repository's existing frontmatter fields: `id`, `title`, `status`, `wave`, `depends_on`, `plan`, `requirements`, `acceptance_criteria`, and `system_design`.
Require nonempty requirement, acceptance, and design lists. Resolve `plan` to the sibling `plan.md`; require a link back to the selected work order.
The plan's requirement/design references must cover the selected work order's references.
Resolve each design under `docs/specs/<system>/system-design/`. Each design
owns the subset of work-order requirements that it declares, and the union of
the referenced designs must cover every work-order requirement. Find each
owned requirement and acceptance ID in that design system's requirements
directory.
Check that AC IDs belong to referenced REQ IDs and that the design declares those REQ IDs.
Use a bounded parser for the documented frontmatter subset, not executable YAML tags or PR-supplied parsing code.

Referenced plans and specifications may already exist on the base branch. Require the work order update to record the current delivery scope and results.
Reject empty documents and references to deleted files. Allow pending work during PR development; do not require a completed implementation before a draft PR can pass structural coverage.
Semantic review determines whether changed behavior requires specification updates and whether the selected work order actually covers all changed code.
A handful of unrelated documentation changes does not establish the reference chain.

No PR-body schema is needed. The existing repository frontmatter supplies machine-readable links.
Update the PR template and contributor guide with examples and the distinction between structural coverage and semantic review.

## Exact-revision requirement lookup

The changed-file list determines whether coverage is required and which work
orders changed. It cannot locate requirements that the pull request did not
change. Resolve those definitions from each evaluated member's exact head Git
tree, including for fork pull requests and merge groups. See the
[Git-object lookup decision](../../../decisions/2026-09-27-pr-documentation-git-lookup.md).

Keep the workflow and validator checked out at the trusted workflow or
merge-group base revision. Fetch `refs/pull/<number>/head` only as Git objects;
never check out or execute its files. Compare the fetched commit ID with the
current PR metadata's head SHA before lookup. A mismatch means the PR moved:
refresh and retry the bounded evaluation, or report an infrastructure error.
For a merge-group member, also require that SHA to match the queue entry.
No result from a different head can satisfy the member being evaluated.

For each distinct referenced requirement ID, use Git's own fixed-string search
over `docs/specs/<system>/requirements/` in that head tree to find files
mentioning it. Use argument-array process execution, with no
shell interpolation or text-conversion hooks. Treat returned paths only as
candidates: normalize them, keep regular Markdown files inside the owning
directory, and read each candidate through the existing bounded exact-head
content adapter. The existing parser establishes exact requirement headings,
acceptance criteria, and uniqueness. Thus a new or moved definition can pass,
while an unchanged duplicate, deletion, or missing definition cannot be hidden
by the PR diff. GitHub code search and filename-derived fallback are removed.

Cache the fetched head and each `(head SHA, directory, requirement ID)` lookup
within one exact-head snapshot. Apply finite process time, output-size,
candidate-count, document, and byte limits; an unavailable fetch, incomplete
search, or exceeded bound is
an infrastructure error. A complete search with no matching definition is a
coverage failure. Re-evaluation after metadata changes uses a fresh snapshot.
The evaluator does not rely on GitHub's default-branch search index.

## API read strategy

The stable pull request path has this budget before transient retries:

| Request class | Stable evaluation budget |
| --- | --- |
| Pull request metadata | Two reads: the initial snapshot and the consistency read. |
| Changed files | One request per 100-file page. |
| File contents | At most one read for each `(head revision, path)` pair. |
| Git object lookup | One verified head fetch per PR snapshot and one bounded search per distinct `(head SHA, directory, requirement ID)`. |
| Commit status | One pending write and one terminal write. |

The initial PR snapshot used to choose the pending-status revision is also the
evaluator's first snapshot. Linked work orders, plans, designs, and requirement
candidates reuse content already loaded at the exact head. GitHub REST remains
responsible for PR metadata, changed files, bounded document content, and
status publication; the code-search endpoint is unused.

## Events and overrides

Use `pull_request_target` events `opened`, `reopened`, `synchronize`, `edited`,
`labeled`, and `unlabeled` without path filters.
At the job boundary, admit label events only when the event label is exactly
`no-docs-allow`. Admit an `edited` event only when its `changes.base` field is
present, because GitHub reports base-branch retargets as edited events. Title
and description edits and draft-readiness transitions do not change any
evaluator input, so they do not start the job.
Read current PR metadata and labels, not just the event snapshot. Drafts follow the same policy.
The exact current label `no-docs-allow` returns an override success before expensive file reads.
Failure to read current metadata or labels is still an infrastructure error.
For an exact-label transition, the evaluator also checks affected merge groups.
An explicit `null` merge queue on an otherwise valid repository response means
the target branch has no queue and contributes no groups. A missing repository,
GraphQL error, or malformed queue connection remains an infrastructure error.

GitHub repository permissions control who applies the label. No separate author allowlist or title-based exception exists.
The override is PR-wide and persists across pushes. This is distinct from the revision-specific `ready-to-merge` contract.
Document that label actions made with `GITHUB_TOKEN` may not trigger another workflow; such automation must explicitly arrange a reevaluation.
Provide a `workflow_dispatch` PR-number input for retries, read current metadata, and validate that the PR belongs to this repository.

## Reporting and consistency

Publish the `PR documentation coverage` commit status context on the current PR head using `statuses: write`.
Do not rely on the native `pull_request_target` job check, whose execution identity is the base revision.
Use a distinct job name to avoid a status/check-name collision.
Set pending before evaluation; publish success, failure for missing coverage, or error for incomplete data.
The status target URL points to the run summary, which lists reasons, paths, references, and remediation.
Also fail the workflow job on policy failure or infrastructure error. Do not post PR comments.
For label transitions, complete the queue lookup and affected-group updates
before publishing the PR-head terminal status. Keep the PR's own coverage
decision separate from each group's policy result: a failing group fails the
run and receives its group status, while the PR-head status still reflects the
PR's own result. A failed queue lookup prevents premature PR-head success and
publishes an infrastructure error there. Preserve the pending status until a
terminal result is ready.
Publish affected-group statuses from label-triggered reevaluation under the
separate `PR documentation coverage (merge group reevaluation)` context. This
prevents a group result from replacing the PR result when both refer to the
same commit SHA. The normal `merge_group` event continues to publish the
required `PR documentation coverage` context on its synthetic group SHA.
Show the PR result and each affected-group result separately in the run summary.
Write the result category and a bounded, single-line failure reason to the
runner log when the job fails. Strip control characters and cap untrusted text;
never log tokens, request bodies, document contents, or raw API responses.
On each retry and terminal request failure, write a bounded runner-log
diagnostic. Include the request class, HTTP status or transport category,
attempt count, and selected delay or stop reason. Do not log authorization
headers, raw response bodies, file contents, or query text.

Serialize final PR status writers by PR number with job-level concurrency,
`queue: max`, and `cancel-in-progress: false`. Ordinary PR events and manual
retries use this lane. Filter unrelated labels and metadata before starting any
concurrency job.

For an exact `no-docs-allow` label transition, first publish pending on the
current PR head under the per-PR lane, including a distinct exception-fence
status whose target URL identifies that workflow run. Then reevaluate affected
merge groups under a normalized target-branch lane shared with `merge_group`
jobs. Ordinary PR writers read the latest fence and keep the required PR
status pending while group reevaluation is unfinished. After group publication,
reacquire the per-PR lane, reread the current head, base, and labels, verify the
fence still names this run, and publish its terminal fence before the PR-only
result. A completed group policy failure fails the workflow and the group
status without replacing the PR's own verdict. An operational error or
unconfirmed group result keeps the PR fenced. A group reevaluation never
writes the PR status. A
stale generation cannot publish a terminal fence or PR result. If the snapshot
changes during evaluation, fail without replacing the current generation.
GitHub retains up to 100 pending jobs in each lane; additional jobs can be
canceled when that bound is full. Metadata publication is eventually
consistent, so GitHub does not provide an atomic label-read/status-write
transaction.

Paginate file lists and compare the count to current `changed_files`. Reject results at GitHub's 3,000-file cap and mismatched counts.
Reject truncated responses, invalid encodings, oversized documents, unsupported frontmatter, symlinks, submodules, and ambiguous IDs.
Bound artifact reads to 100 documents, 256 KiB each, and 4 MiB total. Report limits explicitly; never silently discard documents.

The API adapter makes at most three attempts for transient transport failures,
HTTP 408 or 429, and retryable 5xx responses. It also retries HTTP 403 responses
that GitHub identifies as rate limiting and successful merge-queue GraphQL
responses with an error of type `RATE_LIMITED`. Other 4xx responses and other
GraphQL errors fail immediately. A usable `Retry-After` value takes
precedence. A primary limit with no remaining quota uses `X-RateLimit-Reset`.
A secondary limit without usable guidance waits 60 seconds before the second
attempt and 120 seconds before the third. Transport, 408, and 5xx failures use
short exponential backoff. The 180-second sleep budget is shared across all
requests in one client evaluation. A server wait beyond the remaining budget
fails instead of exceeding the job timeout.

Each attempt has its own request timeout. A status retry uses the same revision,
context, state, and target URL. An uncertain response can create a duplicate
status record. It cannot change the intended result. Request retries
do not replace the separate bounded reevaluation used when pull request metadata
changes.

## Merge queue

Handle `merge_group: checks_requested` and publish the same status on `merge_group.head_sha`.
Load only trusted base code. Never evaluate coverage against the combined diff, where one PR could supply another's artifacts.

Resolve members using the paginated GraphQL merge queue entries, including each entry's `baseCommit`, `headCommit`, and `pullRequest`.
Find the entry for the event head and trace the entry commit boundaries back to the event base.
Require a complete, unambiguous chain; unknown membership produces an error, not success.
An absent queue is valid for a label-triggered PR run but cannot satisfy a
`merge_group` event. That event still fails if membership is absent or invalid.
Evaluate each member's own current PR diff, artifact chain, and labels. Confirm queue identities and member heads again before publication.
Use the target-branch job concurrency key shared with queued label reevaluation
and never cancel active group evaluation. Ordinary PR evaluation and final
label-triggered PR status publication use per-PR concurrency. The group status
itself remains on the synthetic group SHA.

Integration must validate the entry-boundary mapping against real GitHub merge-group payloads before requiring this status.
If GitHub cannot supply the expected chain for a supported queue mode, revise the mapping and fixtures before rollout.
Label removal while queued must also reevaluate every active group prefix
containing that PR, through the same group evaluator and serialization key.
These label-triggered group statuses use the group-reevaluation context; the
merge-group event remains authoritative for the required status context.
Do not dequeue, requeue, or automatically merge PRs.

## Security

Permissions are `contents: read`, `pull-requests: read`, and `statuses: write` only.
Use SHA-pinned actions, GitHub-hosted runners, a trusted base checkout, and `persist-credentials: false`.
The public repository's pull-request refs are fetched anonymously. Private-repository
support is outside this workflow contract; unavailable refs fail closed rather
than requiring persisted credentials.
For dispatch, restrict the workflow definition to the default branch. For queue runs, pin consumed scripts to the event base SHA.
The workflow may fetch PR commits into the trusted checkout's object database, but must keep its worktree and executable scripts at the trusted revision. Do not install PR dependencies, execute PR files, enable Git text-conversion hooks, or interpolate PR text into shell or JavaScript source.
Validate PR numbers, commit IDs, system names, and returned paths before using them as process arguments or content requests. Bound Git child processes and their output; fail closed when Git objects cannot be retrieved or searched completely. Normalize artifact paths inside their allowed roots, bind content requests to exact repository/head identities, and escape summary text.

## Rollout and persistence

GitHub stores labels, statuses, and run summaries. No application storage or feature flag is needed.
First merge the workflow and contributor instructions. Exercise pass, failure, override, removal, fork, and merge-group cases.
Then add the status context to the `main` ruleset as a separate administrator action, preserving all existing checks and bypass rules.
Until required, it is a failing PR check but does not itself prohibit merge. Do not report ruleset enforcement as deployed before verification.
Existing open PRs need a supported event or dispatch to receive their first result.

## Related decisions and references

- [Documentation coverage policy](../../../decisions/2026-09-10-pr-documentation-coverage.md)
- [Existing merge queue contract](../../../ci-merge-queue.md)
- [GitHub workflow events](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows)
- [GitHub required status checks](https://docs.github.com/en/pull-requests/how-tos/merge-and-close-pull-requests/troubleshooting-required-status-checks)
- [GitHub merge queue API fields](https://docs.github.com/en/graphql/reference/pulls)
- [GitHub REST API rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api)
- [GitHub REST API best practices](https://docs.github.com/rest/guides/best-practices-for-integrators)
