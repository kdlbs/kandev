---
created: 2026-12-02
status: done
requirements:
  - REQ-INTEGRATIONS-INBOX-PR-ATTENTION-001
system_design:
  - ../../specs/integrations/system-design/inbox-pr-attention.md
legacy_specs: []
---

# Implementation plan: Inbox PR attention

## Overview

Add human-action PR work directly to Needs you, alongside independently functioning questions. Extend evidence provenance first, then deliver the bounded projection, combined navigation/section UI, and quiet connection/failure disclosure. This sequence keeps status correctness ahead of user-visible readiness claims.

The integration system owns the vertical contract because provider observations determine PR attention. Implementation is based on upstream `7e6535d61ed77c03d6fa1aba9cc341ac7bf15ed3` in the separate `kandev-pr-inbox` checkout on `codex/pr-inbox-attention`. The later Ship request authorized implementation and local verification; the subsequent publication request authorized a non-draft pull request. See [execution review and evidence](review.md#implementation-review-and-verification).

## Inputs and settled decisions

- [Requirements and 16 criteria](../../specs/integrations/requirements/inbox-pr-attention.md) and [technical design](../../specs/integrations/system-design/inbox-pr-attention.md).
- [Maintainer's direction](https://github.com/kdlbs/kandev/issues/5652#issuecomment-7347956397): derive eligibility for every workflow; no `on_pr_merged` gate/latch; closed PRs clear; actionable PRs appear in Needs you with independent reads.
- User accepted inline notices, context-sensitive Settings/Retry, safe error details, session-lifetime hiding of the explanation, and a persistent compact incomplete-status marker. No popups or permanent suppression.
- Supersedes the earlier separate-tab/acknowledgement mockups. The subsequent Ship request authorized local implementation and verification, followed by separate authorization to publish a non-draft pull request. Merge, deployment, and production configuration changes remain outside this execution.
- Existing patterns: `workflow_attention.go` same-head stale retention; `github-pr-discovery-health.tsx` typed reason/deadline; `SessionDeliveryStorageNotice` inline Details/Settings/hide; clarification Inbox local-read error and request fencing.
- Existing clarification-only Inbox specs need a scoped amendment during task 03, not silent contradiction or wholesale replacement. Existing completed plans remain historical evidence; this new package owns new implementation results.
- No new ADR: existing evidence, integration ownership, and UI patterns cover this feature, and this package records the feature-local alternatives and maintainer decision.

## Scope

### In scope

Current GitHub PR observations and URL links; pure conservative action classification; task activity exclusion; local bounded authorized API and provider-refresh request; app-wide known count and incomplete marker; independently usable Questions/PR sections; session-hidden explanation with Settings/Details/Retry; desktop/phone, accessibility/localization, provider-boundary/persistence regressions and user documentation.

### Out of scope

PR mutation controls, all-open-PR tab, GitLab, coordinator work, workflow changes, eligibility or closure ledgers, new provider scheduler or banner framework, permanent preferences, production activation, Stack deployment changes, broad unrelated icon/readiness repairs.

## Implementation shape

Use one provider-owned projection of existing task/PR state. Keep the clarification path independent and compose the two only at the presentation/count boundary. The source inspections supporting this shape are the baseline and review record; proposed contracts and test names are not implemented behavior.

| Boundary | Responsibility and existing owner | Required addition |
| --- | --- | --- |
| Provider observations | Current GraphQL/PAT/gh conversion and canonical GitHub status writers own external facts; the current poller/admission owner owns collection and recovery | Current provider review decision/request count/native auto-merge facts and head/base/scope provenance; additive evidence persistence; extend open URL-only coverage before the monitor's no-watch return |
| Attention projection | GitHub integration owns provider interpretation; task repository owns archive/activity truth | Pure conservative reason classification, a bounded local association read and narrow activity EXISTS query, and a projection endpoint; classification performs no provider reads or writes |
| Explicit provider retry | Existing synchronization, credential fences and rate admission own the operation | A bounded section-level request into that owner, with typed acceptance/deferral; a successful request or elapsed deadline is not recovery |
| Client state and badge | Existing domain slice/boot/generation patterns and independent refresh-coordinator instances own local delivery | PR section state plus one combined known-count/completeness selector for tab/sidebar/phone; independent question and PR errors/cancellation |
| Notice and navigation | Existing UI primitives, Settings routing, sessionStorage helpers and InboxOpenTaskLink own established interactions | Compact status/Details/Settings/Retry composition, explanation-only session hiding, accessible desktop/phone layout and localized copy |

Additive runtime surface: one evidence JSON column in the existing GitHub store, bounded GET and refresh POST contracts, one PR section domain slice/controller, and composed notice UI. No new runtime, package dependency, service, scheduler, rules engine, feature flag, server preference store, or test runner is planned. Existing provider/browser fixtures are extended. Proposed helper names and file paths in work orders identify likely locations, not mandatory abstractions.

## Complexity check

| Mechanism | Simpler alternative considered | Why the planned addition remains necessary |
| --- | --- | --- |
| Evidence provenance and missing provider facts | Reuse TaskPR fields and LastSyncedAt unchanged | Lifecycle-only writes can change head/base while preserving review/check aggregates; historical approval/pending/ever-armed fields cannot supply current review gates or native auto-merge state. Reuse the writers/populated-field guarantees and add only facts/provenance they do not preserve. A single fresh timestamp would certify unobserved fields; an all-or-nothing full snapshot would discard independently valid observations from partial transports. |
| Bounded local projection endpoint | Render existing ListWorkspaceTaskPRs or reuse its GET | That path loads all workspace associations and starts provider refresh. It cannot establish the bounded, local-only read and isolated failure semantics needed by boot/Needs you. Reuse underlying storage/credential mechanisms, not the unbounded entry point. |
| URL-only coverage | Use existing numbered/session watches unchanged | checkPRWatches returns when no watches exist, and orphan lifecycle refresh does not collect full review/check evidence. Extend that owner and preserve retirement; do not create synthetic watches or another inventory scheduler. |
| PR domain state | Put PR rows into clarification bundle types/state | Questions use pending IDs, current-turn predicates and resolution/snooze semantics that PRs do not share. A separate domain contribution is required for independent failures. Reuse coordination/state primitives instead of a general-purpose Inbox framework. |
| Quiet notice/hide/retry | Permanently dismiss the whole notice or reuse a discovery warning unchanged | Permanent dismissal hides incomplete data, while discovery-only health cannot truthfully describe status collection. Compose existing UI/storage/safe-category patterns; retain a small incomplete marker and the provider-owned retry fence. |

Extract shared logic only where the second real caller needs it. The known Go queue-removal classifier has two concrete consumers (orchestrator and Inbox); share that pure helper without broad automation refactoring. Do not pre-extract a generic banner, cache, provider adapter, state framework, or pagination framework.

The response/scan caps in the design are engineering defaults, not additional product commitments. Keep reads bounded and disclose incomplete coverage; if an existing native limit/helper satisfies the same contract with less maintained code, use it and update the design before dependent implementation. Do not reduce supported paths or stale/unknown correctness to make the code smaller.

## Execution sequence and decision boundaries

1. **Observation correctness:** deliver task 01 first, with migration/replay and real PostgreSQL coverage. Before downstream work, demonstrate which fields each transport actually populates and which canonical write atomically records their provenance. If existing guarantees permit a simpler representation, revise the design here; never stamp a group as current without that evidence. Unsupported observations remain unknown rather than receiving a fabricated fallback.
2. **Local projection:** deliver task 02 against those facts. Prove decision-table behavior, current task activity, bounded pagination through large sibling groups, credential authorization and retry admission. Resolve any conflict with canonical writer/retirement ownership before building the UI.
3. **Needs you integration:** deliver task 03 vertically through the local endpoint, boot, app-wide count and independent sections. Test the badge before opening Inbox and question answering during a PR failure; preserve Failed/History isolation.
4. **Status disclosure:** deliver task 04 using the typed health and existing UI primitives. Prove explanation hiding/reopening, Settings routes, deadline-aware retry and actual observed recovery on desktop and phone; update consumer docs and capture focused screenshots.

No product choice is currently blocking planning. Transport coverage, atomic writer guarantees and bounded-read cost remain implementation evidence to verify at steps 1-2. A change requiring a new polling/state owner, broad branch-protection rewrite, or weakened stale/unknown semantics must return to design before dependent work. Refresh the exact upstream base/source before implementation; earlier source review is not proof of then-current behavior.

| Provider/path | Identity/capability | Intended behavior | Evidence | Unsupported fallback |
| --- | --- | --- | --- | --- |
| GitHub active numbered watch | Current credential partition and PR head | Existing batched status sync attests populated groups | Provider/store tests | Same-head stale or unknown |
| GitHub open URL link | Authorized repository, no active watch, not retired | Existing monitor/sync owner collects complete evidence | URL-link/restart tests | Incomplete coverage; never reactivate retired target |
| REST/GraphQL partial reads | Explicit populated groups only | Preserve other fields and their old provenance | Writer parity/head tests | Unknown; never infer ready from nil/zero |
| Legacy stored row | Missing provenance | Existing surfaces unchanged; Inbox conservative | Upgrade replay tests | Unknown until observed |
| Missing/broken credential | Actual selected read scope | Independent connection notice/Settings | HTTP/UI auth fixtures | No questions failure or secret disclosure |
| Other providers | Existing own integration | Existing behavior | Scope exclusion | No GitHub-specific claim |

## Reuse audit constraints

| Responsibility | Existing implementation to reuse/extend |
| --- | --- |
| Queue removal reasons | Extract `ciAutomationQueueRemovalCause`/normalization/conflict/actionable helpers from orchestrator into GitHub owner; both callers share it |
| Observation conversion/application | Existing `prFieldsBlock`, GraphQL/PAT/gh conversion, `PR.AutoMergeEnabled`, `prepareTaskPRSyncStateWithRequiredReviews`, `applyPRWatchStatusResultTx` |
| Open URL-link coverage | `unwatchedTaskPRs` / eligibility seam, `TriggerPRSyncAllPermanentWithOptions`, `checkPRWatches` before no-watch return, retirement admission and existing deferred continuation |
| Safe category/deadline | `ClassifyPRDiscoveryError`; `AdmissionDeferredError`/`AdmissionWaitError`, `RateAdmission.retryBoundary`; no raw auth-writer reuse or quota-refresh-as-recovery |
| Local read and client state | Clarification authorize/deadline shape, `SliceCreator`, current Inbox generation/atomic error/boot guards, independent refresh-coordinator instances |
| Preference and navigation | Existing sessionStorage helpers plus local fallback, `InboxOpenTaskLink` including Quick Chat/modifier keys, current UI primitives |
| Fixtures | Existing MockClient/controller, `mockGitHubAddPRs`, provider merge-queue fixture composition; discovery-only failure fixtures are not status evidence |

New bounded local projection/API is necessary because `ListWorkspaceTaskPRs` is unbounded and starts provider refresh. SQL EXISTS activity is the minimal new reader where existing session-list enrichment is unbounded. The evidence JSON supplies only missing provider facts/provenance, never a second membership owner. No generic scheduler, store/state framework, banner framework, rules engine, or duplicate queue algorithm is planned.

## ASCII UI preview

UI-01: Desktop Needs you, mixed healthy work. Entry: Inbox navigation or badge. Maps to criteria 1-8 and 16.

```text
Inbox [4]                         Needs you [4] | Failed | History

Questions [1]
  Agent question ...                              [Answer]

Pull requests [3]
  Add invoice export                   Review   [Open task]
    billing #142 [Awaiting review]              [Open PR]
  Improve session recovery             Review   [Open task]
    runtime #87  [Changes requested] [Check failed]
    client #31   [Conflict]
  Authentication                       Review   [Open task]
    identity #209 [Awaiting manual merge]
                                               [Show more]
```

The numeric example is one clarification bundle plus three PR tasks. Count remains per actionable row, not per individual PR. The PR section follows Questions; existing clarification actions stay unchanged. Show more exists only for a continuation. Surface scroll follows the current Inbox page; no new nested scroller.

UI-02: Desktop PR section failure, collapsed/expanded. Maps to criteria 8-14.

```text
Inbox [1 !]                       Needs you [1 !]
Questions [1] ...                                 [Answer]

Pull requests [! Status unavailable]             [Details]
  Rate limited. Retry after 14:30.
  Last known status: 14:25.       [Retry (disabled)] [Hide]
```

The compact marker remains when the explanation is hidden. Config/auth state substitutes a context-sensitive Settings action for Retry. Applicable same-head positives and explicitly qualified earlier-head context may still be listed as last known; local PR-list failure clears PR rows/count under this error. Time expiry enables retry but does not declare recovery.

UI-03: Phone Needs you; same actions reflow. Maps to criteria 1, 7-8, 10-13, and 16.

```text
Inbox [1 !]
Needs you [1 !] | Failed | History
Questions [1]
  Agent question ...
  [Answer]
Pull requests [! Status unavailable]
  [Details]
  Rate limited. Retry after 14:30.
  [Retry (disabled)] [Hide]
```

Controls wrap on phone with existing touch sizing. Details expands inline and returns focus to its trigger when hidden. Status text and accessible names accompany icons. Healthy complete zero sources use the existing empty experience; incomplete/unknown sources never do. Placement/count/error distinctions are structural; sample text and spacing are illustrative.

## Tests

All AC suffixes below refer to `AC-INTEGRATIONS-INBOX-PR-ATTENTION-001`. Proposed tests are not results.

| Criteria | Targeted evidence |
| --- | --- |
| 9, 15 | `inbox_evidence_test.go`: `TestInboxEvidenceWriterParity`, `TestInboxEvidenceHeadFence`, `TestInboxEvidenceFailureAndRecovery`, `TestInboxEvidenceUpgradeReplay`, `TestInboxEvidenceNativeAutoMerge`, `TestInboxEvidenceProviderReviewDecision`, `TestInboxEvidenceBaseRetarget`; existing workflow/unwatched regressions; PostgreSQL conformance |
| 2-7, 9 | `inbox_attention_test.go`: `TestInboxAttentionDecisionTable`, `TestInboxAttentionUnknownIsNotReady`, `TestInboxAttentionActivityAndLifecycle`, `TestInboxAttentionSiblingReasons` |
| 7, 10-12, 14-15 | `controller_inbox_attention_test.go`: authorization, limits/cursors/scan continuation, oversized sibling continuation, missing activity, partial coverage vs list error, timeout, credential routing, retry deadline/coalescing |
| 8, 10, 14-15 | `boot_state_pr_attention_test.go`; PR slice/controller/combined-selector tests: app-wide seed, generation/cancellation, reconnect, late replies, independent source errors, atomic count/rows, access loss |
| 1, 7-8, 16 | Inbox page/PR row tests and existing question-answer, Failed and History isolation regressions |
| 11-13, 16 | `pr-attention-status-notice.test.tsx`: categories/Settings capability, show/hide/session reset/storage failure, deadlines, successful request vs actual recovery, no raw provider errors |

## E2E tests

Task 03 adds `apps/web/e2e/tests/chat/inbox-pr-attention.spec.ts` (chromium) and `mobile-inbox-pr-attention.spec.ts` (mobile-chrome). Drive provider fixtures through the canonical writer, not a replacement GET response: agent completion, read/approval retention while manual merge remains, new head invalidation, same-head failure retaining stale positive, closure/merge clearing without workflow mutation, two linked PRs per task, archived/running task exclusion, reload and backend restart, badge before opening Inbox, workspace/auth changes, and question answering while PR reads fail. Provider fixtures and isolated backend have live automation/model triggers disabled.

Task 04 extends those same E2E files for configuration/auth failures, broken PR-section reads, rate limits, inline details/hide/reopen, session reset, accessible keyboard/mobile flow, correct settings route, and no popup/repeated toast. Test deadline advancement using fixture clocks/admission state; no fixed sleeps. Desktop/phone light and dark snapshots capture reviewed states.

## Work orders

- [x] [Task 01: Preserve head-scoped PR evidence](task-01-head-scoped-evidence.md)
- [x] [Task 02: Derive a bounded authorized attention projection](task-02-attention-projection.md)
- [x] [Task 03: Surface PR work in Needs you and its count](task-03-needs-you-integration.md)
- [x] [Task 04: Add quiet connection and recovery disclosure](task-04-status-disclosure.md)

Execute sequentially in this order. Each work order owns exact checks and results. Implementation delegation is not implied by this sequence or the user's request for a plan reviewer.

## Verification results

The original package passed specification catalog validation, all-file specification lint, 36 unchanged linter self-tests, linked work-order coverage preflight, and tracked/new-file whitespace checks. Both independent reviewers agreed with that package; see [review record](review.md) for findings, revisions, and final scores. The subsequent `$plan` pass made responsibilities, simpler alternatives, and implementation decision boundaries explicit without changing the accepted behavior or work-order sequence. Documentation checks were repeated for that revision; this wording pass did not run another subagent review. That was the pre-implementation checkpoint. Completed implementation and local test results are recorded in [execution evidence](review.md#implementation-review-and-verification); task 05 covers subsequent PR review fixes. Planned commands are not passing results. PostgreSQL-backed schema tests require a real isolated DSN and cannot be counted as passing if skipped. No live GitHub credentials/settings or shared-dev tasks are touched by fixtures.

## Risks

- Current native auto-merge and provider review gates need explicit observations; historical approval/pending/ever-armed fields cannot substitute. Head and base identity plus actual observation time must remain attached.
- The existing current-state classifier fallback must not leak into the new eligibility path.
- Candidate pagination must continue past non-actionable prefixes, bound associations even within one task, and merge sibling continuations into one row/count with partial disclosure.
- Retired watches remain retired; URL-link monitoring must not change its consent or credential scope.
- Partial known counts must stay distinguishable from zero or a complete total; Failed/History counts must stay excluded.
- Existing manual refresh helpers can return partial/permanent failures; accepting a retry is not provider recovery.
- All commands are based on the baseline; implementation must rebase/additively update against then-current upstream and refresh changed paths before coding.

## Execution notes

2026-12-02: user invoked Ship and requested an isolated local run of the updated application. Canonical Go evidence/persistence and the web consumer are delegated in disjoint scopes against a fixed API contract; API, projection, monitoring integration, documentation and final verification remain primary-agent owned. Delivery and validation gates remain in work-order order. At that stage, commit, push, PR and deployment were not authorized; subsequent publication authorization is recorded below.


## Execution outcome

Implemented and locally verified on the isolated branch. All four work orders are done. Independent correctness/integration, conformance/evidence and simplicity reviews were completed and their findings repaired; targeted reassessments reported no remaining findings. See [review and verification](review.md#implementation-review-and-verification) for actual checks, contract refinements and external-validation limits. The user subsequently authorized commit and non-draft pull-request publication. Hosted checks remain separate from local validation; deployment and production configuration changes are not part of this result.

## Automated review follow-up

- [x] [Task 05](task-05-review-fixes.md) records the completed implementation/local verification for PR review repairs and the separate hosted/broad-suite verification gaps.
