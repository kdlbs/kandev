---
created: 2026-12-10
status: implemented
requirements:
  - REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001
  - REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002
system_design:
  - ../../specs/integrations/system-design/github-pr-ci-bubble.md
  - ../../specs/integrations/system-design/github-pr-check-results.md
legacy_specs: []
---

# Fix plan for combined GitHub CI status

## Overview

An open PR can have a failed check while other checks still run. Show both
conditions in the task list, topbar, and composer as one red cross inside an
amber progress ring. Use the existing disclosures on desktop and phone.
[GitHub issue #5810](https://github.com/kdlbs/kandev/issues/5810).

## Root cause and reproduction

On baseline `0a85ce8bca65`, a temporary Go test gave `MockClient` two checks on
one head. One completed with failure and one was queued. The feedback helper
returned both selected checks. After
`resolveTaskPRCheckSummary`, the persisted display had `state: failure` and
`failure_records: 1`. Its JSON had no activity evidence. The test
`TestIssue5810SelectedMixedCheckDisplay` failed at that assertion. The
temporary test ran through a Go overlay outside the working tree.

`newPRStatusWithCheckState` writes the failure-first reduction into
`CheckDisplayObservation`. The GraphQL reducer also discards its pending
count. The watch refresh can reuse this failure observation for the same
failure count even after activity changes. `pullRequestCIState` and
`getPRCIState` turn the observation into a failure-only marker.
`PRStatusChip` also uses the failure-first state for its inline glyph.

## Scope

- Selected check evidence, the established status refresh paths, and compact
  task summaries.
- The shared PR glyph, composer status chip, and the localized explanations in
  the current desktop and phone disclosures.
- The CI badge explanation in the public GitHub integration guide.

### Out of scope

- GitLab and plugin-provider badges.
- Provider check selection, credential policy, polling schedules, merge and
  repair eligibility, and per-check bucket totals.

## Requirements and design

- [GitHub PR CI bubble requirements](../../specs/integrations/requirements/github-pr-ci-bubble.md),
  `REQ-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001`. The main additions are
  `AC-INTEGRATIONS-GITHUB-PR-CI-BUBBLE-001.19` through `.21`.
- [Current check results requirements](../../specs/integrations/requirements/github-pr-check-results.md),
  `REQ-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002`. Keep the progress-only
  behavior in `AC-INTEGRATIONS-GITHUB-PR-CHECK-RESULTS-002.8`.
- [CI badge design](../../specs/integrations/system-design/github-pr-ci-bubble.md#failure-with-active-checks)
  and [check refresh design](../../specs/integrations/system-design/github-pr-check-results.md#revalidation-of-check-activity).
- The [CI bubble](../github-pr-ci-bubble/plan.md),
  [conflict corner](../pr-conflict-corner-badge/plan.md), and
  [superseded failures](../github-pr-superseded-failure-display/plan.md)
  plans record earlier deliveries.

## Technical approach

1. Add optional `has_active_checks` to the stored display observation. Derive
   it from the selected records in status and feedback. Keep `checks_state`
   and its action semantics.
2. Use complete same-head batch counters to decide when to confirm or clear
   activity. Reuse bounded detailed reads on the watch and Inbox refresh
   paths. Positive batch counts alone cannot identify the selected jobs.
   The observed time and activity value both follow the existing head and
   write guards. [GitHub GraphQL rollup counters](https://docs.github.com/en/graphql/reference/commits#statuscheckrollupcontextconnection).
3. Keep `ci_state: failed` in the compact payload and add
   `ci_has_active_checks` for the same representative PR. Use one compact or
   full observation for the glyph, name, and details. A mixed PR ranks first
   among CI states. The merge conflict still owns the corner when eligible.
4. Put the combined mark in the current badge slot and the current composer
   failure-glyph position. Animate the ring when motion is allowed. Use
   “Checks failed. CI is still in progress.” in the existing localized
   labels and summary row. Loaded details show the real check buckets.

| Refresh path | Evidence for mixed status | Fallback |
| --- | --- | --- |
| Detailed status or feedback | Selected checks for the PR head | A successful single-state observation replaces the mixed state |
| Watched or URL-linked GitHub.com batch | Complete counters prompt a selected read within the existing refresh | Known zero activity can clear the ring. Unconfirmed positive counts use existing single-state or retained selected evidence |
| GitHub Enterprise batch without counters | Existing detailed reads provide selected checks | The batch uses its existing rollup classification |
| Compact task row | The chosen PR's projected state and activity value | Legacy payloads use the current failure or progress label |

## ASCII UI preview

### UI-01 Desktop task row and composer

Open PR with one failed check and one active check. The first row can render
from the compact task summary.

```text
                         Current             Proposed
Task row PR corner       [PR] x              [PR] (x)
Above the composer       [CI  x]             [CI  (x)]

Hover or focus the task PR control
+----------------------------------------------------+
| PR #42                                             |
| CI  Checks failed. CI is still in progress.        |
+----------------------------------------------------+
```

`(x)` is a red cross inside a single amber ring. The ring and cross have a
visible static shape. The existing topbar glyph uses the same corner mark.
When progress clears, the mark shows `x` alone. When the failure clears, it
shows the amber ring alone.

### UI-02 Phone task picker and composer

```text
Task picker row           [PR] (x)     (tap PR control)
Above the composer        [CI  (x)]    (tap CI control)

Task picker PR drawer
  PR #42
  CI  Checks failed. CI is still in progress.

Composer CI drawer
  PR #42
  Checks in progress                       1
  Failed checks                            1
  Existing actions and dismissal
```

Both drawers keep their header and dismissal controls. Their check content
scrolls in the existing body. The counts above illustrate loaded checks. The whole PR
control is the tap target. The ring takes no separate control or inline
width. The previews cover criteria `.9`, `.12`, `.15`, `.16`, `.19`, and
`.20`.

## Tests

| Behavior | Evidence |
| --- | --- |
| Selection retains both signals on one head and excludes superseded checks | Extend the selected-read fixture in `check_selected_failure_test.go` with `TestGetPRStatusRecordsSelectedMixedChecks` |
| Changes with the same failure count converge without restoring stale activity | Extend the watch escalation tests in `service_pr_watch_batched_failure_escalation_test.go` and the URL-only path in `service_inbox_refresh_test.go` |
| Compact event and rebuild agree on the PR identity and clear | Extend `TestPullRequestDisplayChecksProjection` in `projector_pr_display_test.go` and the adapter fixture in `status_summary_adapter_test.go` |
| Compact and full classifications, disclosures, and names agree | Extend `pr-ci-state.test.ts`, `task-pr-info.test.ts`, and the existing compact disclosure and composer cases |

## E2E tests

Seed current-head check records and persist them through the production PR
feedback read. Then check the compact task row before any browser disclosure.
Use a later provider snapshot to drive updates through the existing event path.

| Project and spec | Observable proof |
| --- | --- |
| `chromium`, `tests/pr/pr-ci-bubble.spec.ts` | Compact row before hover, combined accessible name and details, topbar and composer parity, then failure-only and progress-only transitions |
| `mobile-chrome`, `tests/pr/mobile-pr-ci-bubble.spec.ts` | Compact picker and its summary drawer, composer drawer with both buckets, static mark under reduced motion, and the current touch target |

## Work orders

- [x] [01 Persist and project selected CI activity](task-01-persist-selected-ci-activity.md)
- [x] [02 Render the combined CI badge and disclosures](task-02-render-mixed-ci-badge.md)

Work order 02 depends on 01. The first verifies the selected evidence and
wire payload without the browser. The second verifies how all surfaces use
that payload. Each work order lists its exact verification commands.

## Risks

- A rollup may count both states across superseded attempts. Only a selected
  read can confirm the combined badge. Admission limits and a missing
  selected read can delay that confirmation.
- A newer sample can clear just the activity cue. Check persistence and
  compact/full ordering when failure and the PR head stay the same.
- The badge has a small footprint. The rendered checks cover the inner cross,
  ring, and focus or touch disclosure on both input modes.

## Verification results

Baseline reproduction completed. `TestIssue5810SelectedMixedCheckDisplay`
failed on the missing activity value. The existing rollup, selected-failure,
and settled-batch tests passed in the same run.

The focused Go checks for the GitHub service, task summary, and backend
adapter passed after the fix. The full GitHub and task summary package tests
also passed. Vitest passed 83 tests across the affected frontend modules.

Both new Playwright tests failed on the missing mark with the pre-change web
bundle. The updated bundle passed all seven tests in the desktop spec and
all three in the phone spec. The desktop test verified that a conflict keeps
the corner while the tooltip reports both CI conditions.

Type checking, changed-file lint, localization, the specification catalog,
specification lint, and documentation coverage passed.
