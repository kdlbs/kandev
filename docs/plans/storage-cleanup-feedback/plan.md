---
created: 2026-12-20
status: implemented
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
legacy_specs: []
---

# Storage cleanup feedback

## Overview

System page owns [host cleanup controls](../../specs/system-page/requirements/storage-controls.md).
This follow-up to [Go build capacity](../go-build-capacity/plan.md) covers
only the three added criteria. Keep the original package's delivery record.

On Dec 20 at 18:02 UTC the recorded manual Go run completed with 24.37 GB
before and after and zero reclaimed. At 18:04 analysis showed 24.42 GB
eligible against 25 GB. The review state before submission is unknown.
The later fresh state would already have blocked Go. An unknown estimate
or a change since review could explain submission. History records neither
the initial measurement nor the entry point.

## Scope

Improve rule grouping, explain eligibility and report measured zero.
Exclude changes to scheduling, deletion, permissions, storage and APIs.

## Technical approach

Use RuleDisclosure for all six insets. goCacheReviewState already blocks
fresh unowned and at-or-below-trigger rows. Replace storageGoCacheBelowLimit
in review with Within limit and both sizes. Preserve existing estimates.
Use storageRunSummary for a neutral comparison in StorageCleanupOutcome,
History and All disk usage. A resumed pass may work below the trigger.
The transient completion check lacks a policy snapshot and shows no comparison.
See the [design](../../specs/system-page/system-design/storage-controls.md).

## Decisions

Global review and the Go rule share openReview. The overview enters the
same flow when enabled. Keep Unknown selectable because an estimate is
optional and the backend rechecks eligibility. Preserve explicit confirmation.
AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3 reports a resulting zero after refresh.

## Expanded rules

Use the shared settings switch, wrap long paths and localized rule summaries,
keep the Go warning with its switch and align numeric values at the trailing
edge. Suppress invalid goals. Let users reveal the dependency directory list
on demand.

## ASCII UI preview

UI-02: Settings > Storage, expanded Go rule and dependency list.
AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, rules scenario in both browser projects.
Keep risk visible, paths wrapping, help reachable and values readable.
Stack the actions on phones. Spacing and copy are illustrative.

```text
Desktop
v Go build cache
  | Manage Go cache                         [on]
  | Start cleanup above (GB)                [25]
  | Target 18.75 GB when possible.
  | Clean during active builds              [on]
  | Active builds may fail. Cache deletion is permanent.
  | > Advanced options          [Review cleanup]

Phone
v Go build cache
  | Manage Go cache           [on]
  | Start cleanup above (GB)  [25]
  | Target 18.75 GB when possible.
  | Clean during active builds [on]
  | Active builds may fail.
  | Cache deletion is permanent.
  | > Advanced options
  | [Review cleanup]

Both layouts, dependency rule
  | > Folders Kandev will check (12)
  | [Clean workspace dependencies]
```

When the threshold is invalid, show its error in place of the goal.
Keep Review cleanup disabled until the policy is valid and saved or reset.

UI-01: Settings > Storage, expanded Docker rule, review and subsequent result.
Current rule bodies align with their headers. Review uses Unavailable and
the latest outcome hides zero removal.
These excerpts show separate states. Indentation, a leading border, readable
disabled reason and scoped removal are required. Figures are illustrative.

Desktop, scrolling settings and dialog body with fixed actions

```text
v Docker cleanup
  | Dedicated Docker daemon                   [on]
  | Docker build cache                        [on]
> Workspace dependencies

Review cleanup
[ ] Go build cache (disabled)          Within limit
    24.42 GB eligible. Trigger 25 GB.
[ ] Task workspaces
                         [Cancel] [Clean selected]

Go build cache freed 0 GB.              [History >]
Measured 24.37 GB. Trigger 25 GB.
```

Phone, stacked settings and bottom drawer with fixed actions

```text
v Docker cleanup
  | Dedicated Docker daemon [on]
  | Docker build cache      [on]
> Workspace dependencies

Review cleanup
[ ] Go build cache (disabled)
    Within limit
    24.42 GB eligible.
    Trigger 25 GB.
[ ] Task workspaces
[Cancel] [Clean selected]

Go build cache freed 0 GB.
Measured 24.37 GB.
Trigger 25 GB.
[History >]
```

Clean selected stays disabled until another eligible scope is checked.
After Analyze, an above-trigger row shows an estimate and can be selected.
Unknown remains selectable when estimates are stale or missing. Run errors keep their existing warning.
UI-01 maps to AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3, AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3 in the two storage-maintenance browser tests.

## Tests

Cover these cases with Vitest.

- AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3 in storage-run-summary.test.ts and storage-run-history.test.tsx, "shows measured Go zero against the run snapshot". Cover mixed providers, skipped, partial, errors, reason, incomplete or missing bytes, null after, changed measurements, carried goals, absent snapshot and changed live policy. In storage-overview-card-go-cache-result.test.tsx, "matches History for the latest Go run".
- AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4 in storage-policy-card.test.tsx, "retains draft after collapsing Docker", "omits goal until corrected" and "reveals allowed folders without changing consent".
- AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3 in a new storage-review-options.test.ts, "buildStorageReviewOptions preserves Go eligibility" for below, equality, above, stale, missing, unowned and legacy size_bytes. In storage-maintenance-settings.test.tsx, "excludes disabled Go through refresh" from global and rule review.

## E2E tests

Run zero, rules and review respectively for AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.3, AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.4, AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.3
in tests/system/storage-maintenance.spec.ts (chromium) and
tests/system/mobile-storage-maintenance.spec.ts (mobile-chrome).
Intercept writes with the shared storage fixture. Never clean the host.

## Work orders

- [x] [Task 01: Explain cleanup eligibility and results](task-01-cleanup-feedback.md)

## Exploratory QA

Local Chromium with the installed Kandev backend, isolated settings and
scheduling off. Baseline and temporary browser styles only. No storage
writes from the browser. Evidence metadata is proof_environment
`local_simulated`, simulated_provider `true`. No physical device coverage.

- At 1440x900 the active-build switch painted a second 28px track offset
  by 8px. Keyboard activation worked. The preview removed the extra track
  and reduced the Go body height from 398 to 286 CSS pixels.
- At 390x844 the compact Docker fields reduced the expanded body from
  797 to 615 CSS pixels. At 320px the current managed path clipped and
  the preview wrapped. Both layouts retained a 20 GB draft and 15 GB goal
  across collapse. At 820px with touch, help buttons measured 28px wide.
- Zero correctly blocked review but still displayed a 0 GB target.
  Restoring 25 GB cleared the error. Hiding that misleading goal and
  folding the twelve dependency names remain proposed changes.

## Verification results

Local validation passed: 171 focused storage tests, localization checks,
typecheck, lint, formatting, and diff checks. Managed Chromium and mobile
E2E each passed 10 tests. The reviewed desktop, phone, narrow phone, and
820px coarse-touch captures plus command logs are indexed with hashes in
`~/.cache/kdev-control/runs/storage-cleanup-feedback/attempt-20261220T2123/verification-manifest.json`.
The draft [PR #6051](https://github.com/kdlbs/kandev/pull/6051) targets
`main`. Hosted checks remain pending, and `main` has advanced since the
branch's merge base; validate the merge result before marking the PR ready.

## Risks

A fresh measurement can differ from a reviewed estimate. Never promise
reclamation or derive historical explanations from current data.
