---
status: current
system: ci
requirements:
  - REQ-CI-PR-TRUST-001
  - REQ-CI-PR-TRUST-002
  - REQ-CI-PR-WALK-003
  - REQ-CI-PR-REVIEW-004
  - REQ-CI-PR-FAIL-005
---

# Unified contributor pull request automation system design

## Purpose and boundaries

This design defines the shared trust contract for base-controlled GitHub
Actions in the `kdlbs/kandev` repository. It covers fork pull request
authorization, event routing, and the boundaries between review, preview,
walkthrough generation, publication, and pull request linking.

The design does not change the review providers, the walkthrough skill, or the
application. It defines the preview command's archive contract for the staged
fork workflow. Those components keep their existing contracts after the
shared authorization gate changes.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-CI-PR-TRUST-001` | [Data and contracts](#data-and-contracts), [Control flow](#control-flow) |
| `REQ-CI-PR-TRUST-002` | [Control flow](#control-flow), [Persistence and migration](#persistence-and-migration) |
| `REQ-CI-PR-WALK-003` | [Walkthrough flow](#walkthrough-flow), [Security](#security) |
| `REQ-CI-PR-REVIEW-004` | [Components and responsibilities](#components-and-responsibilities), [Security](#security) |
| `REQ-CI-PR-FAIL-005` | [Failure and recovery](#failure-and-recovery), [Security](#security) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `.github/workflows/claude-code-review.yml` | Adds the approval label for allowlisted contributors and runs the existing Claude fork review path. |
| `.github/workflows/opencode-code-review.yml` | Runs the existing OpenCode fork review path with durable `safe-to-review` authorization. |
| `.github/workflows/preview-env.yml` | Builds fork input without deployment credentials, packages it with trusted code, and deploys the validated archive. |
| `.github/workflows/pr-walkthrough.yml` | Generates, publishes, and links walkthroughs for authorized fork and same-repository pull requests. |
| `.github/workflows/pr-walkthrough-recovery.yml` | Recovers one interrupted generation attempt through a guarded job rerun after live authorization and attempt checks. |
| `.github/workflows/pr-walkthrough-reconcile.yml` | Repairs an existing stale walkthrough callout after an authorized pull request description edit. |
| `.github/scripts/*workflow_contract_test.py` | Protects job gates, labels, event filters, permissions, and trusted input provenance. |
| `scripts/opencode-code-review.test.sh` | Keeps the standalone OpenCode workflow test aligned with the persistent-label contract. |

## Data and contracts

### Approval and allowlists

`safe-to-review` is the only maintainer approval label for contributor review,
preview, and walkthrough automation. `safe-to-test` is removed from active
authorization expressions and from the automatic label bridge.

The label-based fork gate is:

```text
contains(github.event.pull_request.labels.*.name, 'safe-to-review')
```

The existing direct allowlists remain separate sources. The label bridge uses
`CLAUDE_REVIEW_ALLOWLIST`. The review and preview workflows retain their
existing `OPENCODE_REVIEW_ALLOWLIST`, `CLAUDE_REVIEW_ALLOWLIST`, and
`PREVIEW_ENV_ALLOWLIST` paths. The walkthrough uses
`CLAUDE_REVIEW_ALLOWLIST` directly so an allowlisted opening event remains
authorized even when a label written with `GITHUB_TOKEN` does not emit a new
workflow run.

### Event contract

- The walkthrough workflow keeps `pull_request_target` events for opened,
  ready-for-review, reopened, synchronize, and labeled actions. A separate
  trusted workflow handles `edited` for non-generating reconciliation when the
  current public object is available.
- A `generate-pr-walkthrough` label still requests a same-repository manual
  rerun. It does not authorize a contributor pull request.
- The existing Claude workflow keeps its open and labeled fork review policy.
- The existing OpenCode and preview event sets remain unchanged except for the
  approval label expression.

### PR workflow event admission

GitHub checks the Actions event policy before it evaluates job eligibility.
The repository policy includes the existing `pull_request_target` workflows by
exact path. It allows each event those files declare, including `pull_request`,
`merge_group`, and `workflow_dispatch`. Job-level gates still authorize each
event. See the [administrator setting](../../../../GITHUB-OPERATIONS.md#pr-workflow-event-policy).

### Eligibility-aware concurrency

GitHub applies workflow-level concurrency before it evaluates a job-level
`if`. The walkthrough workflow therefore mirrors the full generation gate when
it selects the per-pull-request concurrency group. The shared
`pr-walkthrough-<number>` group is used only when walkthrough generation is
enabled, the event is non-draft and `pull_request_target`, and the source,
action, label, and contributor allowlist conditions authorize generation.
Events that fail any of those conditions use an `-ineligible` suffix.

This includes unauthorized fork opened, ready-for-review, reopened, and
synchronize events, as well as ineligible label events, draft events, and
events received while generation is disabled. Same-repository
`generate-pr-walkthrough` events and contributor `safe-to-review` events remain
in the shared group. The existing job-level authorization gate remains the
source of permission; group selection does not authorize a job.

The eligible group keeps `cancel-in-progress: true`, so a newer eligible
walkthrough trigger still replaces an older run for the same pull request.
An ineligible event can be skipped independently and cannot cancel an eligible
generation, publication, or linking pipeline. This preserves the
`safe-to-review` authorization boundary.

### Walkthrough artifact contract

The walkthrough keeps the existing provider-neutral contract:

1. Generate `docs/pr-walkthrough/pr-<number>.json` and
   `docs/pr-walkthrough/pr-<number>.html` in the generation job.
2. Upload the files as a CI artifact.
3. Upload only HTML to the R2 bucket in the publication job.
4. Validate the public response and exact HTML bytes.
5. Add or replace the owned callout in the pull request body in the link job.

Generation is advisory. When it produces no verified output pair, the
generation job emits a warning and steps 2 to 5 do not run; the pull request
check stays successful. [The walkthrough design](../../ui/system-design/pr-walkthrough.md#generation-diagnostics)
owns the policy and diagnostics.

The walkthrough link, reconciliation, and short preview-description jobs use
one per-pull-request description-write concurrency group. Long-running preview
deployment and cleanup jobs do not hold that lock. Each description writer
fetches the body again before its PATCH, retries when the body changed, and
reads the result back after the write. This protects the walkthrough and
preview marker blocks from stale full-body updates while preserving contributor
content.

The public object key remains
`pr/<number>/<first-12-lowercase-head-sha>.html`.

## Control flow

### Trusted label path

1. A maintainer applies `safe-to-review` to a non-draft contributor pull
   request.
2. The base-controlled workflows receive the supported pull request event and
   evaluate the label at job level.
3. Review and preview use their existing fork paths. Walkthrough generation
   uses the trusted workflow checkout and the exact contributor head data.
4. Removing the label prevents later label-based runs. A contributor push does
   not remove the label automatically.

### Allowlisted contributor path

1. On an opened fork pull request, the Claude label job checks the author in
   `CLAUDE_REVIEW_ALLOWLIST` without checking out the pull request.
2. It adds only `safe-to-review`.
3. Each workflow keeps a direct allowlist expression where the resulting label
   event cannot be relied on. This includes the walkthrough opening and update
   path through `CLAUDE_REVIEW_ALLOWLIST`.
4. The direct path and the visible label converge on the same maintainer trust
   contract. No second preview label is needed.

### Walkthrough flow

1. The generation job checks out `github.workflow_sha` with credentials
   persisted as false and verifies the checkout is exactly that SHA.
2. It fetches `refs/pull/${PR_NUMBER}/head` into the Git object database and
   verifies that `FETCH_HEAD` resolves to the event `HEAD_SHA`. It does not
   check out that ref.
3. The trusted context helper computes the merge base, patch, manifest, and
   bounded regular UTF-8 files from the immutable head object. The manifest maps
   original paths to neutral blob filenames, so PR instruction files cannot
   become automatically discovered agent policy.
4. The agent reads trusted instructions plus that bounded context, edits only
   `.pr-walkthrough/draft.json`, and invokes the fixed trusted renderer.
5. Publication and linking run in separate jobs with their existing minimal
   permissions and credentials.

### Preview flow

1. The fork gate evaluates `safe-to-review` and the direct preview allowlist.
2. A trusted runner builds the preview command from `github.workflow_sha`.
3. A separate tokenless runner fetches the exact contributor head and builds
   the frontend. It uploads source and static assets as a run-scoped artifact.
4. A fresh tokenless runner downloads both inputs and invokes only the trusted
   preview command. The command builds the backend and writes one archive.
5. The package job writes a SHA-256 file. A fresh deploy job checks the digest
   and archive table, then runs trusted base code with `--artifact` and the
   Sprites credential.
6. The deploy command fails closed when an explicit archive is missing or is
   not a regular file. Build-on-demand remains available only when no archive
   is supplied, such as the same-repository path.

## Failure and recovery

- Missing, malformed, or non-matching allowlists fail closed.
- A missing `safe-to-review` label skips contributor jobs. A stale
  `safe-to-test` label has no authorization effect after migration.
- An event that fails the walkthrough generation gate cannot cancel an eligible
  walkthrough pipeline; it is skipped independently after its separate
  concurrency group is selected.
- A failed label write does not grant access and does not block direct
  allowlist paths.
- A missing or mismatched pull request ref fails walkthrough context
  preparation before the agent starts. The exact SHA check prevents a result
  from being associated with a different head.
- Existing walkthrough retry, artifact, and R2 validation behavior remains
  unchanged. A stale or legacy walkthrough URL is repaired only when the
  current canonical public object is available. Missing or malformed marker
  state fails closed without rewriting the description.
- A description-write race causes a fresh merge and bounded retry. A writer
  reports failure if its post-write readback does not contain its expected
  marker state.
- A missing or non-regular explicit preview archive fails before build
  commands or deployment credentials are used. A missing archive cannot cause
  the deploy command to build contributor source.
- Contract tests fail when the old label appears in an active authorization
  expression or when a privileged job loses its trust or permission boundary.

## Persistence and migration

Approval labels remain until a maintainer removes them. The rollout changes
workflow expressions and the allowlist label bridge first. After the changed
workflows are active, operators remove existing `safe-to-test` labels from open
pull requests and remove the repository label definition when no other active
workflow references it. Existing `safe-to-test` labels are inert before that
cleanup.

The `PR_WALKTHROUGH_ENABLED` variable remains independent. The
`generate-pr-walkthrough` label remains an operational same-repository rerun
trigger.

## Security

- All workflow files, helper scripts, and walkthrough skill files used by the
  secret-bearing generation job come from `github.workflow_sha`.
- The walkthrough generation job fetches contributor data only as Git objects
  and materializes bounded files. It does not execute contributor scripts or
  use contributor-controlled workflow, skill, setup, or link helpers.
- Walkthrough generation receives the existing model credential but no R2
  credentials or pull request write permission.
- The review workflows use the [privileged input design](privileged-workflow-inputs.md)
  for trusted execution checkouts and immutable PR data. They retain read-only
  agent policies and advisory posting boundaries.
- The preview workflow builds contributor input in a tokenless job. A separate
  tokenless package job runs only the trusted preview command from
  `github.workflow_sha` with a restricted environment.
- The deploy job checks out only `github.workflow_sha`, verifies the archive
  digest and table, and passes the archive to the trusted command. Only the
  fork deploy job receives `SPRITES_API_TOKEN` in this flow; it does not receive
  contributor source or run contributor lifecycle scripts.
- Publication receives only the bucket-scoped R2 credentials needed for its
  upload. Linking receives only the existing pull request write permission and
  trusted helper.
- The automatic label job has no checkout and only the issue-label write
  permission it needs.

## Observability

- Existing workflow run status, job summaries, artifact diagnostics, R2 URL
  validation, and PR-body marker behavior remain the operational signals. The
  walkthrough reconciliation summary additionally reports no-op, repair,
  unavailable-object, retry, and readback-failure outcomes.
- Contract tests provide local evidence for every authorization expression,
  event filter, trusted checkout, exact SHA check, and sensitive permission.
- Post-rollout verification must inspect a labeled fork run, an allowlisted
  fork run, an unauthorized fork run, a follow-up push, and a revoked-label
  run.

## Related decisions

- [Use one maintainer approval label for contributor PR automation](../../../decisions/2026-08-24-unified-fork-approval-label.md)
- [Isolate contributor preview builds from deployment credentials](../../../decisions/2026-09-07-isolate-fork-preview-builds.md)
- [Persist Fork Approval Labels Across Pushes](../../../decisions/2026-08-22-persistent-fork-approval-labels.md)
- [Use the Claude Allowlist as a Trusted Preview Gate](../../../decisions/2026-08-07-claude-allowlist-label-bridge.md)
- [Use a Filesystem Contract for PR Walkthrough Runners](../../../decisions/2026-08-22-pr-walkthrough-filesystem-runner.md)
- [Use the workflow SHA for trusted PR walkthrough inputs](../../../decisions/2026-08-23-pr-walkthrough-workflow-provenance.md)
- [Host PR walkthrough HTML in Cloudflare R2](../../../decisions/2026-08-22-pr-walkthrough-r2-hosting.md)
- [Isolate ineligible PR walkthrough triggers](../../../decisions/2026-09-22-pr-walkthrough-eligibility-concurrency.md)
- [Treat PR walkthrough generation as best effort](../../../decisions/2026-10-27-advisory-pr-walkthrough-generation.md)
