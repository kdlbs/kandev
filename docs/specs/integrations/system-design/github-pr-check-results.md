---
status: current
system: integrations
created: 2026-09-30
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
owners:
  - kandev
---

# GitHub Pull Request Check Results System Design

## Purpose and boundaries

The integration selects current provider checks before it derives feedback,
task status, and automation input. The web application consumes those results.
This design repairs selection and cancellation handling within the existing
GitHub integration. It does not create another source of task or merge readiness.

The design reuses the
[workflow attention collector and cache](github-workflow-attention.md),
[task PR synchronization](github-task-pr-sync-coordination.md), and existing
[automation guards](../../ui/system-design/ci-pr-automation-02.md).

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-001` | Provider identity; Current check selection; Collection and refresh; Failure behavior |
| `REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002` | Conclusion policy; Display reconciliation; Status and automation; Desktop and phone presentation |

## Components and responsibilities

| Boundary | Responsibility |
| --- | --- |
| `gh_client.go`, `pat_client.go`, `client_helpers.go` | Decode identity and preserve it through transport conversion and merging |
| New `check_selection.go` in `internal/github` | Select retained checks from PR, raw checks, and workflow evidence |
| `workflow_attention.go`, `workflow_attention_cache.go` | Share workflow reads, matching primitives, ordering, cache scope, and invalidation |
| `getPRFeedback`, `getPRStatus`, `service_pr_feedback_sync.go` | Select checks before deriving or persisting result state |
| `graphql.go`, `service_pr_watch_batched.go` | Read the native rollup and bounded check evidence for the PR head |
| `check_summary.go`, `prepareTaskPRSyncStateWithRequiredReviews` | Reconcile display evidence and selected check counts before publishing a task PR update |
| `service_pr_status.go`, `client_helpers.go` | Apply cancellation semantics to the existing reducers and issue predicate |
| Orchestrator `event_handlers_github_ci_automation.go` | Consume retained checks and exclude cancellation from repair deltas |
| Web `check-buckets.ts`, `pr-ci-popover.tsx`, PR details | Share selected results while preserving provider-specific presentation |

## Provider identity

Extend `ghCheckRun` and `CheckRun` with optional provider identity:
`id`, `app_id`, `app_slug`, and `check_suite_id`.
Extend `ghWorkflowRun` and `WorkflowRun` with `check_suite_id`.
The shared raw shapes serve both GH CLI and PAT clients, including App-backed PAT clients.
Retain these fields in mock fixtures and the corresponding TypeScript `CheckRun`.

The workflow reader already supplies run ID, attempt, workflow ID, event,
source repository, branch, head SHA, and creation time.
Join checks to workflow runs through check-suite identity, not an HTML job URL.
Carry optional `workflow_id`, `workflow_name`, and `workflow_run_id` on selected
checks for grouping. Include event and source identity in the internal group key.
The frontend groups known checks by application and selected workflow-run ID,
which also separates events and source identities with equal display names.
Display labels remain provider data.

GitHub documents check-suite identity on both
[check runs](https://docs.github.com/en/rest/checks/runs#list-check-runs-for-a-git-reference)
and [Actions runs](https://docs.github.com/en/rest/actions/workflow-runs#list-workflow-runs-for-a-repository).
These fields permit the join without a request for every job.

New JSON fields are optional. This repair needs no database migration.
The existing TaskPR summary fields and populated flags retain their meanings.
Add optional `checks_state` to `PRFeedback` for the status of its selected snapshot.
Use presence to distinguish an observed empty state from a legacy omitted field.
It is derived evidence, not an independent merge-readiness rule.

## Current check selection

Use one pure selector with the PR, check runs/status contexts, and the available
workflow snapshot as inputs. Do not discard suite identity before this selector.

1. Preserve distinct check-suite/application/name entries through `ListCheckRuns`.
   Keep status contexts distinguishable from check runs.
2. Match Actions runs to the current PR head. Reuse explicit PR-association
   and repository-identity conflict checks from `workflow_attention.go`.
3. For unassociated `pull_request_target` runs, require exact head SHA, source
   repository identity, and branch. The check selector adds this event-specific
   fallback without changing the attention classifier's fork-approval rule.
4. Group matched runs by workflow ID, event, source repository, and branch.
   Reuse `workflowRunGroupKey` and `workflowRunNewer` where their identity is complete.
   Order distinct runs by creation time, then run ID. Order attempts of one run
   by attempt number. Late `updated_at` changes cannot supersede newer runs.
5. For distinct runs with different suites, remove checks joined to an older
   matched suite. Remove the whole superseded suite before job-name reduction.
   The replacement suite does not need to contain every dependent job yet.
6. Within each selected logical job, choose the newest check-run ID when both
   IDs are present. Use start time only for legacy rows without comparable IDs.
   A queued newer ID can replace a completed older ID without `started_at`.
7. Within one run/suite, retain observed results for jobs absent from a partial
   rerun. Do not assume that absence means cancellation or supersession.
8. Preserve independent workflows and applications through the final merge.
   Legacy rows keep existing name-based behavior only within their unknown
   identity partition; they cannot replace a known different application/workflow.
   Preserve existing check-run/status-context shadowing for the same logical
   check. Equal names alone cannot shadow known distinct producers.

Third-party checks without a matched Actions workflow use latest-job selection
within their application. Their suite IDs alone do not establish a workflow lineage.
An unknown workflow, missing suite ID, unsupported event, or conflicting identity
does not authorize removal of that check.

## Collection and refresh

Selection and workflow attention consume one Actions snapshot per feedback or
status read. Expose the existing cached workflow reader through a narrow context
hook, following `withWorkflowAttentionCollector`; avoid a second cache or client.
Direct client tests can use the uncached reader once for the same request.

`getPRFeedback` and `getPRStatus` perform selection before `newPRStatus`,
`hasFailingChecks`, or feedback publication. Keep the same observation available
for workflow-attention classification.
Derive snapshot state from retained checks. A selected active workflow with no
concrete retained check result keeps an otherwise empty reduction pending, even
before any job exists. Once check results are present, derive the state from
those results; cached active workflow metadata must not override a fresh
completed check state. A retained failure still takes precedence. This changes
summary state without adding a check or incrementing running counts.
Carry that state through `PRFeedback.checks_state` and its persistence path;
legacy feedback without the field retains the existing reduction fallback.

Batch reads preserve the native GraphQL `statusCheckRollup`. Detailed reads
update counts from retained checks. Both can contribute display evidence as
described below.

Preserve existing Actions cache lifetimes, credential generations, singleflight,
and explicit-refresh invalidation. The selected result is scoped to the supplied
PR head. Never store it under a different head or credential namespace.
No job fan-out is required to repair distinct-run suite supersession.

## Display reconciliation

This section implements `AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8`.
The provider rollup and the display state describe different facts. Merge
eligibility uses the existing provider state, head and branch protection gates.

For GitHub.com, request the last commit OID and
`statusCheckRollup.contexts(first: 0)` in the existing watch queries. Request
`totalCount`, `checkRunCount`, `statusContextCount`, `checkRunCountsByState`, and
`statusContextCountsByState`. This adds bounded counters to each existing query.
It uses the same batch sizes, cadence, and rate coordinator. Keep the existing
query shape for GitHub Enterprise through the host-specific GraphQL selection.

When a failing aggregate has complete counts for the same head, check whether
any check run or status context reports a failure. Validate both sets of counts
against their reported totals and validate their combined total. A missing or
unknown state with a positive count makes the evidence incomplete. A failed
or error status context, or a failing check conclusion, preserves failure.
When all counts are known and no failures exist, apply the detailed reducer's
conclusion policy. Queued and running checks yield `pending`. Passing checks
yield `success` after checks settle. Ignored outcomes alone yield the empty
state. The returned counters describe status and supply no selected job counts.

Carry this display state on `PRStatus` separately from `ChecksState`. Full
status and feedback use the state from `selectCurrentPRChecks` and
`selectedPRChecksState`. Other valid batch observations use their normal
rollup state. A failing aggregate with incomplete counters keeps the
conservative rollup fallback. GitHub Enterprise uses its existing rollup and
selected detail evidence.

Persist the effective display observation in an optional `display` object
within `TaskPR.check_summary`. Use the summary's existing `head_sha`, a closed
set of states, and a provider observation time. Stamp a batch observation with
the provider read start time before its request, not with the decode time, so a
delayed response cannot masquerade as newer evidence. An explicit empty state
differs from an absent observation. Keep `observed` and `skipped` tied to
selected details. A display-only summary uses zero for both counts until details
arrive. The same-head merge preserves selected counts during a batch observation
and compares display samples independently of the selected-count update. Older
samples cannot replace newer display evidence. Clear prior display evidence on
head change. Legacy rows fall back to `checks_state` until a successful refresh.
Publish semantic changes through `github.task_pr.updated`.

### Superseded failures in batch counters

Batch counters cannot identify superseded executions. A failed run that a
newer run of the same workflow replaced still counts as a failure there. A
counter-derived failure is therefore not authoritative over selected evidence
for the same head.

Each display observation records its `source` (`selected` or `rollup`) and
`failure_records`. For `selected`, `failure_records` counts the failing check
runs and status contexts the provider returned before selection. For `rollup`,
it counts the failing check runs and status contexts in complete batch
counters; an incomplete counter set leaves the count unknown. Both use the
failure classification in `check_display.go`.

A same-head rollup failure is covered when the stored display came from
selection and the positive rollup failure count is at most the number of raw
failures that selection already examined. For a pending selection, also
require a known positive active count from complete current-head counters.
This keeps a superseded failure from turning ongoing CI red between detailed
reads. Zero or unknown activity cannot extend pending status. Raw activity
alone cannot establish pending status or a combined failure badge.

At the storage boundary, keep the covered selection and its original timestamp
when validation is capped, deferred or unsuccessful. A repeated observation
alone causes no display change. A larger or unknown failure count retains
the existing failure fallback. A newer detailed result always wins, including
a real failure with the same count. Keep the active validation interval below
so equal counts cannot suppress revalidation.

A rollup failure with a positive counter-derived count validates the selection
once for its watch, head, and count before it is persisted. The count comparison
does not replace that validation because a new failure can replace a superseded
one without changing the count. The numbered batch phase runs the existing full
status read for that watch (`checkPRWatchWithClient`, with the shared Actions
cache) and copies the selected check evidence onto the batch status, preserving
fields the read does not observe such as the merge-queue entry. Only failures
with a positive count escalate; an unknown count is persisted without a read. At
most `maxBatchedFailureEscalations` PRs escalate per workspace cycle. A
completed read settles that watch, head, and count for one hour, so identical
later rollups reuse the selected display even when the selection legitimately
counted fewer records after provider-level deduplication. A failed or deferred
attempt retries after `PRSyncFreshnessWindow`, and a higher failure count
validates again. Counters identify a failure count but not the failing records,
so a new failing check that replaces a superseded one can leave the count
unchanged. The numbered phase validates the first observation of each watch,
head, and count; during that settlement the stored selected display stays
authoritative, and the next validation, a hover refresh, or a backend restart
updates it. This bounded staleness is the accepted cost of not running a full
status read on every poll. When escalation is skipped or fails, apply the coverage
rule above. Missing evidence never erases a failure.
Provider `checks_state` and merge and automation eligibility are unchanged.

### Confirmation admission

A selected status read makes several sequential REST requests. The PR monitor
uses non-blocking background admission, which allows one paced request at a
time and refuses the next. A confirmation under that context would always
defer itself after its first request, so a retry could never succeed.

Confirmation reads therefore wait for background admission between requests.
They keep the background work class, so interactive requests retain priority
and provider reserves and retry boundaries still apply. The batch query and
all other monitor reads keep non-blocking admission. This rule covers the
numbered watch phase and the Inbox pass.

One `batchedFailureConfirmationBudget` of 20 seconds bounds all confirmations
in a phase. The Inbox pass also keeps its earlier apply-reserve deadline. When
the budget expires, start no further confirmation and record no attempt for
targets that did not start. They keep their priority for the next cycle.
Cancellation of the monitor cancels the wait.

A read that outlives its budget is incomplete, even when it returns a status.
The status read tolerates a failed Actions request, and without Actions
evidence a superseded failure looks current. Never settle such a result.
Apply the coverage rule and retry after `PRSyncFreshnessWindow`.

The numbered phase applies every group that needs no confirmation before it
starts the first confirmation. Waiting cannot withhold a finished update for
an unrelated PR. Log an unsuccessful confirmation at debug level with its
repository, PR number, and error.

### Revalidation of check activity

The [CI badge design](github-pr-ci-bubble.md#failure-with-active-checks)
uses selected checks to establish concurrent failure and activity.
`convertBatchedCheckDisplay` also reports the known active count from
complete, current-head counters. This count guides refresh and supplies a
definite zero when every check has settled. Positive raw counts can include
superseded checks. The batch cannot use them to set `has_active_checks`.

The numbered watch phase uses its existing selected-read budget. Include the
active count in the latest settlement for a watch and head. A change to that
count warrants validation even if the failure count stays the same. Invalidate
settlement on a head change or a complete observation with no failure. An
earlier signature must not suppress validation when that signature recurs.
For raw failure with ongoing activity, reuse a successful validation only
within `PRSyncFreshnessWindow`. An unchanged count can conceal replacement
jobs. Use the existing poll cycle and give the oldest eligible validation
attempts priority within the cap. A failure-only observation uses the
settlement interval above.

The existing full Inbox refresh uses the same bounded validation for batched
URL-only associations with evidence of failure and activity. Key its
settlement by the admitted workspace, credential scope, provider target, and
head. The lifecycle-only sweep stays on the lightweight read. A validation
added for the badge copies display evidence alone. Normal failing-rollup
escalation continues to apply its existing check fields. Both paths accept
the selected result only if its PR head matches the batch.

Inbox confirmation leaves time on the refresh deadline to apply the batch.
When confirmation times out, apply the returned observations using the
parent context. Later targets in the batch can still reuse eligible evidence.

A newer, complete zero-active count clears a retained mixed indicator even
when the detailed read is deferred. The existing failure coverage rules
still determine the single-state display in that case. Apply the clear in the
same head and timestamp comparison that protects display writes. Each covered
zero count advances the observation time for a selected failure, including when
it is already inactive. This prevents a delayed selected sample from restoring
activity that a later batch cleared. A later positive batch count cannot
restore it. Missing or invalid counters use the
normal rollup fallback if there is no eligible selected observation.
GitHub Enterprise batches that omit counters depend on existing detailed reads
for combined evidence.

Use the same validated display state for the compact task projection and the
hydrated sidebar, topbar, composer, and status disclosures. The compact
projector reads it during source hydration and event updates. Display-only
evidence can classify pending or passed checks. Ready-to-merge indicators,
merge actions, and automation use the existing eligibility inputs. A known
empty display state takes precedence over counts from an older observation.
The disclosure uses actual selected check rows as they load. If only a display
state is available, show the existing state label without an inferred count.

Workflow reasons follow the [workflow attention design](github-workflow-attention.md#incomplete-pr-association-in-rest).
The existing amber warning can coexist with running checks. An independent
real failure still has priority in the existing indicator rules.

## Conclusion policy

Cancellation is excluded from the three hover buckets and completed-check counts.
`groupChecksByWorkflow` omits groups with zero counted jobs.
Retained cancellations remain available to PR details with their raw conclusion.

| Observation | Hover | REST rollup/counts | Feedback/repair |
| --- | --- | --- | --- |
| Queued or running current check | Running | Pending; outside completed denominator | Wait under existing settled-check gate |
| Current `failure` or `timed_out` | Failed | Failure; completed failed count | Issue and eligible repair evidence |
| Retained `cancelled` | Omitted | Ignored; zero completed count | No failure or repair delta |
| Cancellation-only result | Existing non-success empty copy | No derived success | No cancellation-only merge or repair |
| `action_required` | Preserve existing check/attention behavior | Preserve existing attention gate | Preserve non-cancellation repair policy |
| Success, neutral, skipped, stale | Preserve existing policy | Preserve existing policy | Preserve existing policy |

Introduce a small exported Go cancellation/failure predicate if needed so
`hasFailingChecks` and the orchestrator agree on eligible terminal conclusions.
This predicate does not replace the separate pending, attention, or merge guards.
Update existing tests that currently assert cancellation equals failure.

## Status and automation

`computeOverallCheckStatus` and `countCheckResults` skip cancellations before
their existing reductions. A list containing only cancellations cannot derive
`success`. A genuine retained failure still wins over running or cancelled siblings.

Remove `cancelled` from `ciAutomationCheckConclusionNeedsFix` and ensure existing
checkpoint refresh removes resolved/superseded cancellation entries. Do not rewrite
stored historical prompts or increment repair rounds for a prompt-free refresh.
Independent review comments, conflicts, and current failures still contribute deltas.

Keep `ciAutomationReadyToMerge`, fresh provider reads, expected-head validation,
workflow-attention blockers, review gates, and GitHub mergeability authoritative.
Ignoring cancelled rows is not a replacement for those guards. A cancellation-only
REST snapshot has no success state. Required cancelled checks remain subject to
GitHub's fresh rollup and mergeability policy.

## Desktop and phone presentation

Use provider workflow identity for `WorkflowGroup` keys when available. Keep
the legacy name split as a fallback. Row IDs must distinguish equal display names
from independent workflows/events. No new overlay or check-state enum is needed.

The desktop surface remains the anchored `PRCIPopover`. The phone entry remains
the tap-open `PRStatusChipDrawer` using the existing `useTouchDrawer` branch.
Both share the same buckets, progress bar, and selected feedback.
The nearest mobile exemplar is `pr-status-chip.tsx` with
`ChangeRequestStatusDrawerContent`: fixed header, internal vertical scroller,
safe-area clearance, and existing dismissal/focus behavior.

When counted checks are absent but retained cancellations exist, use the existing
localized `github:checksNotSuccessful` empty label. Do not show “No checks have
started” or fabricate a running group. The existing details action exposes the
retained checks and their cancelled conclusions.
Normal loading and unavailable-feedback fallbacks remain in place.
Loaded feedback with an empty check array is a populated zero-count observation.
Do not fall back to inferred aggregate bucket counts merely because it is empty.
Use aggregates while feedback is absent, and keep snapshot state distinct from
the number of observed running jobs.

No new product copy is planned. Any changed copy uses `t()` and all required catalogs.
Do not change shared GitLab pipeline interpretation or touch-target geometry.

## Failure behavior

- An Actions read error preserves unclassified raw checks. It does not prove
  that a suite is superseded or that checks passed.
- Missing positive identity prevents suite removal. Real retained failures remain
  visible. Cancellation semantics still apply to raw `cancelled` conclusions.
- An incomplete check-page read fails the existing strict feedback/status read.
  It cannot publish a successful empty list.
- Cache errors do not become cached absence. Existing same-head attention
  preservation and credential-denial behavior remain effective.

## Verification boundaries

Provider transport tests cover pagination and identity. Selector tests cover
different suites, equal timestamps, late cancellation, nil start time,
independent producers, missing identity, and partial reruns.
Reducer and automation tests cover cancellation-only and mixed-state collections.
Rendered desktop/phone tests use raw mock provider data through the real feedback
path. They verify current links, counts, real failures, refresh, and reload.

## Related delivery records

- [Repair plan](../../../plans/github-pr-check-results/plan.md)
- [Stable PR check status plan](../../../plans/github-pr-status-stability/plan.md)
- [Background check confirmation plan](../../../plans/github-pr-confirmation-admission/plan.md)
- [Completed workflow-attention package](../../../plans/github-workflow-attention/plan.md)

This repair uses existing integration ownership and provider-evidence boundaries.
The paired contract and this selection design contain its rationale; no new ADR is required.
