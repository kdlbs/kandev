---
created: 2026-12-17
status: draft
requirements:
  - REQ-SYSTEM-PAGE-GO-RETENTION-001
  - REQ-SYSTEM-PAGE-GO-RETENTION-002
  - REQ-PLATFORM-GO-SCRATCH-001
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
  - ../../specs/system-page/system-design/go-cache-retention.md
  - ../../specs/platform/system-design/go-build-scratch.md
legacy_specs: []
---

# Go build capacity and Storage settings

## Overview

Keep common packages warm as many local Kandev builds compete for disk.
System page owns [cache policy](../../specs/system-page/requirements/go-cache-retention.md).
Platform owns [repository scratch](../../specs/platform/requirements/go-build-scratch.md).
The observed shared cache reached 84 GiB against a 25 GiB trigger. Six of nine
runs exhausted an entry budget. A budget exit can represent useful partial work.
A path embedded in an archive alone does not establish avoidable duplication.

## Scope

Cover repository flag composition, controlled artifact comparison, selective
cache removal, scheduled continuation and opt-in scratch ownership. Exclude
live host edits, cache clearing, arbitrary temporary paths, package restructuring,
remote executors and new persisted settings. Include the Host storage UI,
automatic cleanup presets and a manual selection review on desktop and phone.
See the [operator requirements](../../specs/system-page/requirements/storage-controls.md)
and [control design](../../specs/system-page/system-design/storage-controls.md).

## Technical approach

Keep the existing opt-in provider, direct unlink safety, busy gate and history.
Extend cleanupSession.discoverEntry and Scheduler.run in place. Preserve
goCacheCleanupProvider snapshot handling and historical results. No schema change.
Use a 75 percent target and one hour protection as proposed internal defaults.
A 60 GiB trigger would aim at 45 GiB. Keep the installed schedule and threshold
under operator control. Critical capacity changes only candidate protection.
The completed [original package](../go-cache-reclamation/plan.md) and
[scan repair](../storage-cleanup-recovery/plan.md) retain their historical proof.
Maintain the [temporary ownership boundary](../../decisions/2026-08-08-owned-temp-artifact-cleanup.md)
by keeping contributor scratch separate from service cleanup.

## Decisions

2026-12-18 · The user requested the demonstrated Storage layouts in this
package. The original scope excluded rendered changes. Add the three
STORAGE-CONTROLS requirements and UI-01 through UI-03 below, preserving
orders 01 through 05. Run all new scenarios in the E2E matrix. The six linked
PNGs are proposed design references with simulated values, never test proof.
The plan uses the supported one-hour minimum for Aggressive and the existing
75 percent Go target for every preset. No preset silently changes consent.
Use an estimate label because a whole archive can cross the target.

## ASCII UI preview

The hierarchy, action order and disclosure boundaries are required.
Illustrative sizes, labels and values follow existing settings tokens and
localization. The page owns scrolling except inside the review overlay.
The three views map in order to criteria 001, 002 and 003 below.

### UI-01 · Storage overview

Settings > System > Storage > Host. A recent failure appears beside History.
The current view places Run now above tall capacity cards and history below policy.

```text
Desktop 1440 x 900
Storage                                 [Analyze] [Review cleanup]
Main disk         85% used             Temporary disk     81% used
[=================---]                 [================----]
80 GB free of 542 GB                   36 GB free of 187 GB
(!) Last cleanup failed.                                [History >]
Automatic cleanup                                             [on]
[Conservative] [Balanced *] [Aggressive] [Custom]
Checks hourly after 10 idle minutes. Quarantine lasts 7 days.
Cleanup rules                                     [All disk usage >]
(six collapsed rows in UI-02)

Phone 390 x 844
Storage
[Analyze] [Review cleanup]
Main disk                85% used
[=================---]
80 GB free of 542 GB
Temporary disk           81% used
[================----]
36 GB free of 187 GB
(!) Last cleanup failed [History]
Automatic cleanup            [on]
[Conservative] [Balanced *]
[Aggressive]   [Custom]
Checks hourly after 10 idle minutes.
Cleanup rules    [All disk usage]
Go build cache           84 GB >
```

Alternates occupy the same slots. Show Checking, Unavailable or Last measured
with a time per volume. Show No cleanups yet, Incomplete or Failed in the
strip. Keep policy available during analysis. Preserve accessible storage
pressure warnings. UI-02 supplies the policy controls and UI-03 the review.

[Desktop mockup](design/desktop-after.png) · [Phone mockup](design/phone-after.png)

### UI-02 · Rules and expanded Go cache

From Automatic cleanup choose a preset or expand a rule. The current view
exposes all timing inputs, paths and dependency names together.

```text
Desktop
Automatic cleanup                                             [on]
[Conservative] [Balanced *] [Aggressive] [Custom]
Checks hourly after 10 idle minutes. Quarantine lasts 7 days.
Cleanup rules                                    [All disk usage >]
Go build cache                        Clean above 60 GB    84 GB v
  Manage Go cache                                            [on]
  Start cleanup above                                    [60 GB v]
  Remove older entries first. Stop at 45 GB when possible.
  Clean during active builds                                [off]
  Active builds may fail. Cache deletion is permanent.
  [Advanced options v]                            [Review cleanup]
Task workspaces                           After 3 days     2.4 GB >
Docker                                 Build cache only   2.52 GB >
Workspace dependencies              Archived workspaces           >
Temporary files                                     Off     64 MB >
Quarantine                              Keep for 7 days   0.28 GB >

Phone
Automatic cleanup             [on]
[Conservative] [Balanced *]
[Aggressive]   [Custom]
Go build cache             84 GB v
Clean above 60 GB
  Manage Go cache             [on]
  Start cleanup above    [60 GB v]
  Target 45 GB when possible.
  Clean during active builds [off]
  Active builds may fail.
  Cache deletion is permanent.
  [Advanced]      [Review cleanup]
Task workspaces           2.4 GB >
After 3 days
(other rows continue vertically)

Custom or dirty, both layouts
Check every [1 hour]   Require idle [10 min]
Unsaved changes             [Reset] [Save]
Invalid interval: Choose 1 to 168 hours.
```

Use the shared settings save bar. Reveal invalid rows and retain edits.
Disabled rules keep their values. Advanced holds the path and adoption flow.
Phone stacks custom inputs and places each summary under its label.

[Desktop mockup](design/desktop-expanded.png) · [Phone mockup](design/phone-expanded.png)

### UI-03 · Review cleanup

Open from the header or a resource. Replace immediate Run now with review.
Show only eligible or clearly disabled choices. The sample starts from Go.

```text
Desktop dialog
Review cleanup                                             [x]
[x] Go build cache                         Estimated 39 GB
    Remove older entries first.
[ ] Task workspaces                                 928 MB
    Move orphaned workspaces to quarantine for 7 days.
[ ] Temporary files                                  44 MB
    Quarantine inactive Kandev files.
(!) Cache deletion is permanent. Go can rebuild these files.
                                  [Cancel] [Clean selected]

Phone bottom drawer
Review cleanup                 [x]
[x] Go build cache      Est. 39 GB
    Remove older entries first.
[ ] Task workspaces         928 MB
    Quarantine for 7 days.
[ ] Temporary files          44 MB
    Quarantine inactive files.
(!) Cache deletion is permanent.
[Cancel]          [Clean selected]

Both layouts
No selection       [Cancel] [Clean selected disabled]
Unsaved settings   Save or reset to review cleanup.
Busy               [Cancel] [Run anyway] (only if permitted)
Pending            [Cleaning...]
Partial or failed  [View history] [Close]
```

Keep title and footer visible around one scrolling list. Use the existing
phone drawer and safe areas. Return focus to the invoker. An unknown
estimate reads Unknown. Omit misleading totals. Keep independent destructive
confirmations and show recovery status after dismissal.

[Desktop mockup](design/desktop-review.png) · [Phone mockup](design/phone-review.png)

## Work orders

Wave one contains flags, retention and scratch. Wave two depends on the
corresponding first-wave result. Execute sequentially on constrained hosts.
The scratch and tooling orders share TOOLING-GUIDANCE.md. Preserve earlier edits.

- [x] [Preserve Go flags across local checks](task-01-flags.md)
- [x] [Keep recently used cache entries](task-02-retain.md)
- [x] [Resume only eligible scheduled Go work](task-03-resume.md)
- [x] [Measure large package variants](task-04-variants.md)
- [x] [Isolate and recover repository build scratch](task-05-scratch.md)

- [x] [Bring disk health and cleanup results to the top](task-06-overview.md)
- [x] [Simplify automatic cleanup and resource settings](task-07-rules.md)
- [x] [Review selected cleanup before running it](task-08-review.md)

06 can start independently. 07 starts after 06 and must finish after 02. 08 follows 06 and 07
and owns the integrated manual journey. Until 08, retain current manual
actions. Reconcile existing storage tests and policy presentation wording
with the final layout before promotion.

## Tests

Orders 01 through 05 are nonvisual. Each linked order contains the exact shell block.
The checks below are proposed test cases unless already present.

| Criterion | Test file and evidence |
| --- | --- |
| AC-SYSTEM-PAGE-GO-RETENTION-002.1 | [Flags](task-01-flags.md) covers ChangedGoLintTest.test_effective_flags in scripts/lint-go-changed.test.py and the two-tree scripts/go-cache-reuse.test.sh probe. |
| AC-SYSTEM-PAGE-GO-RETENTION-001.1 | [Retention](task-02-retain.md) uses TestCleanupRetention in direct_cleanup_test.go with a trigger equality control. |
| AC-SYSTEM-PAGE-GO-RETENTION-001.2 | [Retention](task-02-retain.md) uses TestCleanupHotProtection in cleanup_session_recovery_test.go with replacement and capacity fixtures. |
| AC-SYSTEM-PAGE-GO-RETENTION-001.3 | [Continuation](task-03-resume.md) uses TestSchedulerGoContinuation in scheduler_test.go, TestGoCacheContinuationAdmission in runner_go_cache_test.go and TestStorageMaintenanceGoCacheContinuation in storage_maintenance_test.go to read back run history. |
| AC-SYSTEM-PAGE-GO-RETENTION-002.2 | [Comparison](task-04-variants.md) checks duplicate and changed exports in scripts/go-cache-variants.test.py with VariantTest.test_compare. |
| AC-PLATFORM-GO-SCRATCH-001.1 and AC-PLATFORM-GO-SCRATCH-001.2 | [Scratch](task-05-scratch.md) exercises ScratchTest.test_exit and ScratchTest.test_orphan in scripts/go-scratch.test.py with a live Linux scope. |

## E2E tests

Use chromium and mobile-chrome with the desktop and mobile- counterparts
under apps/web/e2e/tests/system. The work orders contain the exact commands.

| Acceptance criteria | Scenarios and focused tests | Browser evidence |
| --- | --- | --- |
| AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.1 and .2 | health and sources in storage-maintenance-settings.test.tsx and storage-disk-capacity-card.test.tsx | storage-actions-layout.spec.ts and analysis, temporary and database regressions |
| AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.1 through .3 | preset, rule and invalid in storage-presets.test.ts and storage-policy-card.test.tsx | storage-maintenance.spec.ts with save, reload, reset and focus recovery |
| AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.1 and .2 | no-dispatch and scoped in storage-confirmation-dialogs.test.tsx and use-storage-maintenance.test.tsx | storage-actions-layout.spec.ts and storage-maintenance.spec.ts, including storage-journey with isolated disk readback |

## Verification results

All eight orders are implemented and verified on the final inputs.

- Orders 01 through 05: script tests, Go cache reuse, scheduler/runner and backend composition tests, variant comparison plus real serial sample across three packages, and live Linux user-scope scratch integration all pass after the review corrections (attempt 2; attempt 3 for orders 01 through 04; attempt 4 for orders 02 and 03 after parent-directory mutation detection). The completed-discovery directory validation, `TestCleanupValidatesDirectoriesDiscoveredAfterResume`, and state-predicate `TestCleanupDetectsShardReplacementBeforeDeletionAuthority` regressions pass; the reviewer `TestReviewDuringValidation`, `TestReviewLateReplacement` and `TestReviewRecoverCapacity` fixtures pass three repeats with zero reclaimed and clean 90-byte readback. `bash scripts/lint-go-changed <changed Go files>` reports `0 issues.`
- Orders 06 through 08: focused storage tests, `i18n:zh-hant`, `i18n:pseudo`, `i18n:check`, `typecheck`, auth member gating, container cleanup review, and the required Chromium and mobile-chrome browser runs pass for desktop and phone. Attempt 2 captures were inspected at 1440 x 900 and 390 x 844, including light, dark, and pseudo-locale states; each scenario has separate simplicity and visual verdicts in its work order Results JSON. The corrected phone storage journey performs real backend cleanup with isolated cache readback on both surfaces.
- Documentation and plan checks: `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `python3 scripts/plan.py validate docs/plans/go-build-capacity` pass. Private proof and command logs are retained under `/root/.cache/kdev-control/runs/ez7-corrections-1`, `/root/.cache/kdev-control/runs/ez7-corrections-2`, and `/root/.cache/kdev-control/runs/ez7-corrections-3` and hashed in each work order Results JSON. Heavy-lift directory-pruning budget cursor and janitor budget-before-open follow-ups remain documented dispositions with no correctness failure.

## Risks

A coarse use timestamp cannot guarantee a cache hit. Heavy churn can prevent
convergence. Builds may fail during permitted busy deletion. A protected-only
cache can remain over budget. Hosts without user scopes cannot use the optional
scratch helper. Existing unregistered scratch remains outside its authority.
