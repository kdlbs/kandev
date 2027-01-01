---
status: current
system: integrations
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
---

# Inbox PR attention design

## Boundary and source baseline

Baseline: upstream `7e6535d61ed77c03d6fa1aba9cc341ac7bf15ed3`, 2026-12-02. The GitHub integration owns observations, credential routing, classification, and its additive API; the frontend composes independent sections. No external writes, new scheduler, workflow gate, tracking latch, or closure disposition is introduced.

Existing owners to extend:

- `internal/github`: `TaskPR`, `PRStatus`, `SyncTaskPR`, `applyPRWatchStatusResult`, `reconcileTaskPRLifecycle`, the poller and its admission/continuation machinery.
- `internal/task`: task archival and session activity; consume current state through a narrow reader, not workflow-step inference.
- `internal/clarification`: existing bundle endpoint and boot seed stay independently callable.
- `internal/backendapp`: optional, isolated PR boot count; never await GitHub transport while building boot.
- `apps/web`: app-wide bridge/controller and domain slice, independent PR section, one combined attention selector for navigation and tab counts.

The existing `workflow_attention` resolver retains same-head positive observations and marks them stale after provider failure. `HasActiveWorkflowAttention` still treats such positives as blockers. A changed head or fresh `none` clears that reason. This is the precedent for provider evidence, not a precedent for remembered Inbox membership. Local list errors instead clear rows/count and show an unavailable state.

## Mapping

| Criteria (AC suffix) | Design section |
| --- | --- |
| 1 | [Client composition and counts](#client-composition-and-counts) |
| 2, 3, 5-7 | Classification and bounded reads |
| 4 | [Classification and bounded reads](#classification-and-bounded-reads) |
| 8, 10, 15 | Client composition and counts |
| 9, 15 | Observation provenance and existing polling |
| 11-13 | Connection, failure, and retry disclosure |
| 14 | Authorization and scoping |
| 16 | Responsive presentation and documentation |

## Observation provenance and existing polling

The bounded URL-only inventory belongs to `service_pr_unwatched.go` and runs on the existing monitor tick. Unlike the cheap lifecycle sweep used by ordinary reads, this Inbox path collects full status evidence through the existing refresh owner. Watched target results are delivered to all admitted linked task associations, including those without a live session. Provider reads remain deduplicated by target.

`TaskPR.LastSyncedAt` is not a readiness timestamp: `service_pr_unwatched.go` can replace the head/lifecycle while preserving review/check aggregates. Never infer readiness from `statussummary`'s open-to-ready display fallback.

Add one additive JSON column, `inbox_evidence`, to the GitHub store's `github_task_prs` schema, using the existing workflow-attention encode/decode and table-rebuild pattern. Store observation provenance and only current provider facts missing from existing persisted fields; never store an attention classification or remembered membership. Reuse `prepareTaskPRSyncStateWithRequiredReviews`/`prepareTaskPRSyncFromRowWithRequiredReviews` and the narrow workflow-attention update pattern for atomic application. Do not create another PR-status writer.

Each independently updated group carries its original `{head_sha, base_branch, base_sha, observed_at, stale}` identity and existing credential cache-scope fingerprint (internal only, never credential material). Maintain the current provider-observed base identity even on lifecycle-only reads so retargeting invalidates old groups. Groups are provider review decision, explicit requested-review count, complete review-thread count, checks rollup plus explicit no-checks observation, mergeability, native auto-merge state, and independent same-head Actions workflow provenance. Actions provenance does not depend on base-sensitive mergeability. Reuse existing attested aggregate fields for values already persisted. The JSON carries `review_decision`, `requested_review_count`, `checks_observed_none`, and current `native_auto_merge_enabled` only where no equivalent current persisted fact exists. Unknown is distinct from explicit false, zero, null-with-field-observed, or no checks. Preserve actual cache/provider observation time, never replace it with the time a cached value was copied. REST/feedback status uses the enclosing provider read's original start as a conservative observation bound rather than later assembly or persistence time.

Extend the existing GraphQL `prFieldsBlock`/decoder with provider `reviewDecision` (APPROVED, CHANGES_REQUESTED, REVIEW_REQUIRED, or observed null); retain its existing `reviewRequests.totalCount`, `mergeStateStatus`, head/base OIDs and `autoMergeRequest` decoding. The gh path uses the same explicit provider fields where supported. Reuse the already decoded `PR.AutoMergeEnabled` on full PAT/GraphQL responses. `TaskPR.AutoMergeObservedAt` is historical ever-armed attribution and must not represent current native state. The legacy `ReviewState` and `PendingReviewCount` are historical display aggregates (including COMMENTED reviews), not policy/request truth; leave them unchanged for existing consumers.

A successful read attests only groups it actually populated. A lifecycle/partial read updates current identity but preserves other groups' original head/base/time. Full versus partial transport flags must not certify unobserved threads or requested reviewers. A provider failure retains applicable groups as stale through the existing owner. Local admission deferral does not manufacture failure. A changed head invalidates prior groups; a changed base branch/OID also invalidates policy/mergeability/check-context groups. CAS against the current association identity prevents delayed observations from replacing successor head/base evidence. Fresh explicit negative replaces old evidence. Legacy rows are unknown without fabricated backfill. Rehydrate after restart; age relative to the existing freshness window qualifies display, never creates a membership timeout. Malformed timestamps cannot produce readiness.

Use provider `reviewDecision` and `mergeStateStatus` to avoid a second branch-rules engine. An observed null review decision is not independently proof of no review requirement. For advisory manual merge, it is acceptable only together with current CLEAN merge status and the other positive gates in the table. Never derive policy satisfaction from historical approvals, `RequiredReviews == nil`, or a cached protection absence. This feature does not modify `BranchProtectionFetcher`, PAT 403/404 treatment, or its cache. Unsupported/partial transports leave the provider gate unknown; they cannot report manual readiness. Provider field meanings are documented in [GitHub's pull-request GraphQL reference](https://docs.github.com/en/graphql/reference/pulls).

Use the current one-minute poller, batched provider reads, credential partitions, rate admission, and deferred continuation. Extend `poller.checkPRWatches` and its existing unwatched reconciliation seam before the no-watches early return: include open URL-linked rows requiring Inbox evidence even when no session watch exists; deduplicate targets with active numbered watches. Obtain complete status through the current status-application owner, not a second writer or an ephemeral synthetic watch. Preserve retirement consent: excluded/retired targets remain unknown and disclose incomplete coverage; do not reactivate them. Do not change closed-PR monitoring policy solely for this feature. Polling resumes normal provider discovery of reopened PRs; a URL-only closed PR is reconsidered when explicitly relinked/refreshed through supported lifecycle paths. Do not promise continuous closed-PR monitoring.

Maintain SQLite/PostgreSQL schema parity, table-rebuild copy lists, upgrade replay tests, and required-store conformance. No new store descriptor is needed for an additional column in the existing GitHub owner.

## Classification and bounded reads

Implement a pure Go classifier in `internal/github/inbox_attention.go`; consume `TaskPR`, applicable provenance, workflow attention, current task activity, and existing automation options/queue facts. Return reasons plus `incomplete`, never perform I/O. It is a human-work projection and confers no mutation authority.

Apply lifecycle/activity/draft exclusions first. Then collect independent positive reasons using the table below; no workflow step is consulted. All evidence is applicable to its head/base and principal scope. A stale positive remains an advisory last-known reason; unknown evidence never creates a positive reason. A missing sibling group qualifies completeness without erasing a known reason. A manual-merge reason derived from applicable retained gates is explicitly last known when any required gate is stale; it never claims freshly checked readiness. Any fresh contradictory gate suppresses it, and any absent required gate leaves it unknown.

| Applicable inputs after exclusions | Output | Forbidden shortcut |
| --- | --- | --- |
| Explicit provider requested-review count > 0 | `review_requested` | Do not use legacy PendingReviewCount; COMMENTED is not a new request |
| Provider reviewDecision = REVIEW_REQUIRED | `review_required` | Do not compare a truncated approval history with RequiredReviews |
| Provider reviewDecision = CHANGES_REQUESTED | `changes_requested` | Historical latest-review summary alone is not a current policy gate |
| Complete current review-thread collection with unresolved count > 0 | `unresolved_threads` | Partial/truncated thread enumeration is unknown, not zero |
| Check rollup FAILURE/ERROR or fully observed failing terminal check | `checks_failed` | Unknown future conclusions are not success; ACTION_REQUIRED uses existing workflow-attention classifier |
| Current nullable HasMergeConflicts = true, or provider mergeability explicitly CONFLICTING | `merge_conflict` | Nil/UNKNOWN or stale old-base results cannot mean conflict-free |
| Existing applicable WorkflowAttention says approval_required/action_required | `workflow_approval` / `workflow_action` | Keep its existing selection/head/stale rules |
| Existing normalized merge-queue removal is checks_failed/checks_timed_out/conflict on the current removal/head | Merge queue action required until reentry; independent current check/conflict facts keep their own reasons | Manual, stale/unknown removal or branch_protection text alone cannot create a new blocker |
| Requested reviews = 0; reviewDecision APPROVED or observed null; review threads complete and 0; checks SUCCESS or explicitly observed empty rollup/no checks; mergeStateStatus CLEAN and mergeable MERGEABLE; current native auto-merge observed false; Kandev auto-merge false; no active queue or other human reason; all gate observations applicable and no fresh contradiction | `awaiting_manual_merge` (last known/stale if any supporting gate is stale) | CLEAN is the provider's positive aggregate gate; null reviewDecision/no rollup is acceptable only when explicitly observed with these other gates |
| Draft, or any task session STARTING/RUNNING, or task archived/deleted/ephemeral, or PR closed/merged/detached | Excluded | Do not revive a task or require a workflow event to clear |
| Pending CI, active merge queue, or native/Kandev auto-merge enabled, with no independent human reason | No attention | These conditions suppress manual-merge reason only; an independent approval/conflict still surfaces |
| Unobserved/truncated provider gate, required counts, thread page, or no applicable head/base | No invented reason; page incomplete | No fallback from open/missing data to ready |

A reviewDecision covers policy without enumerating all reviews. Truncated historical `reviews(last:100)` therefore does not by itself invalidate a separately fetched decision, and cannot supply one when absent. Explicitly observed empty check rollup must be distinguished from a missing/failed commit field. Other merge states (BLOCKED, BEHIND, UNSTABLE, HAS_HOOKS, UNKNOWN) do not establish manual readiness; surface any separately established reason and qualify unavailable supporting evidence. The Inbox classifier and CI automation use the GitHub package's shared queue-removal causes and normalization.

Add `GET /api/v1/github/inbox-attention?workspace_id=...&limit=...&cursor=...` under the existing controller and authorizer. Default 50 task groups, maximum 200; malformed/zero/negative limit or cursor is 400. Authorize first; enforce a 10-second local read deadline. It reads persisted data and existing health only; no provider transport or task/session mutation occurs in the GET.

Failed task/activity/automation enrichment makes the affected candidate unknown and the section incomplete; it must not default a task to idle/unarchived or automatic merge to false. Reuse `GetTasksByIDs` for bounded identity reads, but add a narrow SQL EXISTS activity projection instead of `BatchGetSessionsForTasks` when histories would be unbounded.

Use a bounded GitHub-store association query, not the unbounded `ListWorkspaceTaskPRs` read/refresh entry point. Keyset order is `(task_id, github_host, owner, repo, pr_number, association_id)`; cursor denotes the last scanned association. Scan at most 1,000 association rows per request, enrich in bounded batches, emit at most 200 PR entries or the requested number of distinct task groups. Bounded display fields use existing validation/text helpers; do not serialize oversized raw provider records. A single overlong URL is omitted with incomplete disclosure rather than truncated into a broken link. Include at least the bounded association identity so continuation always progresses.

Do not hydrate session histories: the narrow task reader returns task title/archive/ephemeral flags and `EXISTS(session state IN STARTING,RUNNING)` for the bounded candidate task-ID set. All other enrichment, including automation options, uses bounded batch readers, not per-row queries. A task with more sibling PRs than the PR count limit continues at the next association cursor. Its `prs_incomplete` flag is visible; subsequent pages merge into the same task ID and deduplicate association IDs, incrementing task count only for newly displayed tasks. The API's page count remains distinct task IDs in that page. This supersedes the original requirement to keep arbitrary sibling groups whole: bounded continuation preserves one visible task row without unbounded reads or payloads.

`has_more`/`next_cursor` denote either a result beyond the page or an unfinished bounded scan; an empty scanned page with a cursor is explicitly partial, never All caught up. The boot seed uses the same projection with a scan of at most 200 candidates and a 200 ms deadline. Boot reports unfinished enumeration through `hasMore`. If the boot read times out, the app-wide Inbox controller loads the count through its normal API read. Background invalidation discards old continuation before a fresh first page, avoiding mixed snapshots. Cursor malformed/identity scope mismatch is rejected. Pagination follows changing current state and does not promise snapshot isolation; the client reconciles by task/association identity and refreshes after events.

Response proposal:

```text
{ tasks: [{ task_id, task_title, prs: [{ association_id, github_host,
    owner, repo, number, url, head_sha,
    reasons: [{ kind, stale, observed_at }] }], prs_incomplete }],
  count, has_more, next_cursor?, complete,
  health: { state, category?, retry_at?, observed_at? } }
```

`count` is returned task groups, not a workspace total. `complete` describes evidence/health completeness of the scanned page; `has_more` independently expresses unfinished enumeration. The client ANDs intrinsic completeness across appended pages and retains earlier failures, so a healthy final page cannot erase unknown evidence in a preceding page. Overall completeness also requires `has_more=false`. Health states are `ready`, `not_configured`, `auth_required`, `degraded`, or `unknown`; `unknown` means that evidence is missing without a problem the user can act on. Evidence is current for three minutes, which spans several one-minute polls; the 30-second sync window of other GitHub features does not apply. An `unavailable` failure becomes `degraded` only when no status evidence of an eligible PR was refreshed in that time, or when it never had any. Time before the backend started does not count. Authorization and rate-limit failures are reported at once. Categories are credential-safe enums (`rate_limited`, `unavailable`, `invalid_query`). The client owns localized copy. Reuse `ClassifyPRDiscoveryError` for safe categories while keeping status-collection health separate from branch-discovery health. Reuse the status/code mapping of `githubAuthErrorResponse`, but do not invoke `writeGitHubAuthError` wholesale because its current body includes `err.Error()`. No raw token/provider response is serialized. A page with healthy local reads but provider degradation may return applicable cached rows with `complete=false`. A local storage/query failure is an error response, not `{tasks:[]}`. Use standard 404 for inaccessible workspace, 403 for reachable scope denial, 503 plus Retry-After for retriable local timeout, and 500 for other storage failure.

Retry uses `POST /api/v1/github/inbox-attention/refresh?workspace_id=...` with the same read authorization: this triggers external reads only. Return 202 and optional `retry_at`; return 429/Retry-After if admission is deferred. Route a bounded, deduplicated batch of existing candidates to the existing sync/admission owner (`batchedUnwatchedFetch`, the cached REST Actions collector, and canonical `SyncTaskPR`), extending URL-only full status coverage at that owner. Never launch one client request per row or bypass provider cooldown. The endpoint requests recovery; 202 is not evidence of completed refresh. Canonical `github.task_pr.updated` and the normal section reread establish recovery. Rate-limit deadlines use backend provider state; quota/auth refresh alone does not clear PR-status failure. Surface status-collection health, not merely branch-discovery health under a misleading label.

Status health retains outcomes by the existing provider-target identity and connection fingerprint. An unrelated target's successful refresh cannot clear another target's failure or retry deadline. Same-target timestamps fence delayed older outcomes. Current candidate/task/retirement reads prune irrelevant failures and successful ordering records; GET reuses its bounded candidate batch. This runtime health bookkeeping records observation outcomes, never Inbox membership.

## Client composition and counts

Use the existing `SliceCreator` type and Inbox page/generation/boot pattern; do not introduce a generic domain-state framework. Add `lib/types/pr-attention.ts`, a domain API module and `pr-attention` Zustand slice with its own workspace/auth generation, page, count, completeness, typed error, and retry state. Keep clarification bundle types/pending IDs and their sidecars unchanged. A combined selector returns the sum of displayed clarification bundles and distinct displayed PR-task groups, source-known flags, and independent truncation/incompleteness flags; it does not reinterpret the clarification-only selector used by existing resolution code. Clarification and PR task counts are intentionally different units of actionable rows; do not deduplicate a question against a PR row on the same task.

Mount an app-wide PR bridge beside `NeedsYouInboxBridge`, gated by `features.needsYouInbox`. Reuse the refresh-coordinator implementation through composition for coalescing/minimum spacing/cancellation; keep independent coordinator instances and budgets for the two source reads. A PR read/retry never gates a question request. Existing passive 60-second visible refresh, foreground/reconnect, `github.task_pr.updated`/deletion and task/session activity events invalidate the PR page. Coalesce bursts and avoid adding another polling timer. A shared triggering timer can notify the independent owners; no client-triggered GitHub transport on each passive local read.

Extend boot with a separately isolated `prAttentionBoot` count/completeness seed, built only from local stores and keyed to authorized workspace/auth scope. A PR seed failure leaves clarification boot intact. Late boot cannot overwrite a newer read; pre-mount badge and mounted first-page rows reconcile from the same projection. Show-more append uses cursor/generation fencing and task-ID deduplication. Background invalidation resets to a fresh first page and its corresponding count, rather than blending pages from different candidate snapshots. Known rows/count update atomically. Counts show only a number. Capped enumeration (`has_more`) adds a `+` suffix, and Load more distinguishes remaining enumeration. Zero is not shown.

On local PR list failure, atomically clear PR rows/count, keep `complete=false`, and show Retry/unavailable. Existing question failure behavior remains unchanged. The tab/sidebar show the sum of known source counts without a warning marker; the Needs you list explains a failure. Loading before an authoritative seed/read is not healthy empty. An empty list with `unknown` health says that some status is still unknown. Missing GitHub configuration reports `not_configured` with `complete=false` (showing connection guidance) when open linked GitHub pull requests exist, and `complete=true` (quiet, with no banner) when the workspace has no open linked GitHub pull requests.

Authorization/workspace changes abort obsolete requests, clear now-inaccessible data and scoped notice preferences, and reject stale responses. No preserved provider cache or dismissed notice bypasses current authorization. A caller cancelling a local list request cancels only that request; existing shared provider work continues under its poller/admission owner. Reconnect rereads local truth before any explicit provider retry.

## Connection, failure, and retry disclosure

Reuse `Alert`/`AlertDescription` and the quiet `PRMergeAccessNotice`/`SessionDeliveryStorageNotice` composition, not toast/popups or a new banner framework. `NotAuthenticatedNotice` on My GitHub supplies the settings route: `/settings/workspaces/${workspaceId}/integrations/github` (legacy fallback `/settings/integrations/github`). Resolve the current workspace read credential first; missing personal identity alone is not a problem when that route uses a healthy workspace connection. Link Settings only when the user can reach the relevant settings surface; otherwise show a non-actionable connection instruction without inventing settings permissions.

Show a compact status marker in the Needs you list for `auth_required`, `degraded`, a failed local read, or `not_configured` with open linked pull requests. Show none for `unknown`. Details shows category, last-known time, and a future retry time; avoid repeating a message for every failed target. Retain the marker until a successful observation establishes recovery. Rate-limited Retry is disabled until the deadline; auth/configuration problems offer Settings instead. Store the provider `retry_at` in section status independently of local-list coordinator cooldown. Recheck it before every refresh POST, including manual/reopened/remounted paths, and enforce it again at the server admission owner. A successful local GET cannot clear this provider deadline. This is an admission fence, not another timer; the existing trigger schedule drives recovery. Successful retry request shows refresh-in-progress and awaits observed recovery. Details may include bounded safe error codes, never arbitrary raw upstream error bodies.

Compose existing `getSessionStorage`, `setSessionStorage`, and `removeSessionStorage` helpers plus mount-local state; no storage wrapper framework is needed. Hide stores only the explanation preference in `sessionStorage`, using the existing storage helper/fallback style with an Inbox-specific key scoped by authenticated identity, workspace, and notice class. It does not reuse the per-task key. Reload/remount in the same tab retains hiding; a new tab session or a changed auth/workspace scope does not inherit it. Keep the marker with an accessible Show details control after hiding. Missing sessionStorage uses mount-local state. This is presentation state only; no server preference or new persistent settings owner is introduced.

## Responsive presentation and documentation

Reuse `InboxOpenTaskLink` for task/Quick Chat destinations and existing provider links for PRs. Use `@kandev/ui` primitives, existing icons/tokens, and all supported locales. [Inbox triage](../../ui/system-design/inbox-triage.md) owns row placement, tabs, the combined count, snooze, and row actions; keep the bounded Show more control after the pull request rows. On phone, row controls and notice actions wrap; details expand inline, not into a new popup. Preserve focus after hiding/reopening details. Use polite status announcements for actual state changes, not every timer tick. History remains isolated from live operational subscriptions and counts.

During implementation amend the clarification-only row/count wording in the existing UI Inbox specs to reference this integration-owned PR contribution; preserve bundle-only guarantees within Questions. Update `docs/public/integrations.md` and the relevant Inbox/task explanation. The native Go/TypeScript contracts and provider-owned design remain authoritative; extend the existing contract documentation without introducing another API documentation stack.

## Verification boundaries

Work orders name proposed tests, commands, and lifecycle scenarios. Validate real SQLite and PostgreSQL upgrade/replay/conformance, positive-to-stale-to-negative transitions, field-level/head mismatch invalidation, credential partitioning, bounded pagination, app-wide boot/count agreement, partial-source failures, auth/workspace fencing, and desktop/phone flows. Extend the current `MockClient`/mock controller and `mockGitHubAddPRs` API fixture; use `pr/pr-merge-queue.spec.ts` for provider lifecycle composition. `integrations/github-rate-limit-fixture.ts` mocks discovery health and is a UI reference only, not proof of status recovery. Provider-boundary fixtures must drive observations through the canonical writer; component-only mocks cannot prove persistence or head freshness. No live shared-dev settings, credentials, schedules, or tasks are changed for development.

## Earlier-head continuity

Before replacing a head, retain one bounded provider-evidence snapshot in `inbox_evidence.previous_head`, including original head/base, times, credential provenance and workflow observation. Current groups still reject mismatched heads. While current evidence cannot resolve a prior action, projection can derive the previous reason from that snapshot and mark it stale with `previous_head_sha`; counts remain incomplete. Applicable current negative observations clear the corresponding historical context, including CI-only, queue-only and automatic-merge waiting. Current positive reasons take precedence. Terminal, detached, draft and unauthorized associations never gain membership from history. This is evidence retention, not a membership latch or history log.
