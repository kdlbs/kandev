---
created: 2026-12-21
status: draft
requirements:
  - REQ-PLATFORM-PLAYWRIGHT-COVERAGE-001
system_design:
  - ../../specs/platform/system-design/playwright-source-coverage.md
legacy_specs: []
---

# A1 · Observational Playwright source coverage

## Overview

The original A1 delivery extended the [Change-aware CI plan](../change-aware-ci/plan.md).
The original baseline was ce1d68a28be9cee19cbdb1ecbf98771cb3d03fa6.
Prove attribution on a local build first. Then transport and reconcile those
observations with the real inventory. Platform owns repository verification
evidence. The parent rollout and its six completed orders remain unchanged.

## Correction on 2026-12-22

Pause automatic profiling in both cohorts and skip candidate generation and
upload. Preserve map generation, lookup verification and explicit local use.
Base the correction on current main, retaining the pnpm destinations added in
ad857d5. Keep all test inventory, draft coverage, gates, retries, shard counts,
runner settings and time limits. No A2 work or replacement collector.

[Merge attempt 1](https://github.com/kdlbs/kandev/actions/runs/51007123300/attempts/1)
ended cancelled with ten failed normal shards. Across 4,535 matched first passes
the median duration ratio was 1.452 against
[earlier main](https://github.com/kdlbs/kandev/actions/runs/50915223418).
Two managed Chromium journeys passed in all four local runs on the merge SHA.
Mean pair time rose from 26.9 to 49.2 seconds. These results support material
overhead. Prior flakes, variable host load and duplicate locator matches prevent
attributing all failures to profiling. State this limitation in the PR.

Reopen 01 for verification only because its generated lookup receipt no longer
matches. Then correct 02. Retain prior results as history. Record new evidence
against current inputs, without relying on a generated lookup surviving checkout.

## Scope

### In scope

The [requirements](../../specs/platform/requirements/playwright-source-coverage.md)
and [design](../../specs/platform/system-design/playwright-source-coverage.md)
cover opt-in collection, safe full-main artifacts and reproducible measurement.

### Out of scope

A2/A3 prediction and selection, A6 Go instrumentation, feature rules, activation,
journey or required gate changes, new jobs, Nx, extra capacity, paid services, automatic
bursts, host concurrency changes and merge. Publication is deferred to the
assigned PR step. This change has no rendered UI or viewport review.

## Technical approach

Use KANDEV_E2E_SOURCE_MAPS=1 for the E2E build and E2E_SOURCE_COVERAGE=1
for explicit local runtime collection only. Keep these separate to compare the same bytes with
the profiler off and on. Reuse Vite output, backendFixture, planned-processes.ts,
native catalog snapshots and blob metadata. The existing E2E Tests Passed job
continues mandatory checks and skips both optional candidate steps. Keep
the original ZIP, lineage and deadline checks in the dormant publication path.

## Tests

All AC suffixes below refer to AC-PLATFORM-PLAYWRIGHT-COVERAGE-001.
Test names match scenario IDs. Paths under e2e are relative to apps/web.

| AC | Scenario | Owning check |
| --- | --- | --- |
| .1, .4 | ranges | e2e/scripts/source-map.test.ts |
| .1, .2 | pages | e2e/scripts/source-coverage.test.ts |
| .3, .4 | lineage | e2e/scripts/source-index.test.ts |
| .3, .4, .6 | gates | .github/scripts/e2e-tests-workflow-contract_test.py test_coverage_gates |
| .1, .2, .5, .6 | paired | Managed storage analysis, two-tab sidebar reloads and task workflow previews, then mobile storage |

Install once with `(cd apps && pnpm install --frozen-lockfile)` before package
commands. Use repository Node, Python with PyYAML and managed Chromium.
Existing E2E Tests covers broad normal and container shards on applicable PRs
and main. PR jobs cannot establish successful main publication. Record hosted
timings, costs, artifact transfer and whole-catalog completeness as unmeasured
until independently observed. No savings target or hosted pass is inferred.

## Work orders

- [x] [Task 01 · Collect mapped execution](task-01-collect.md)
- [x] [Task 02 · Pause automatic profiling and index publication](task-02-index.md)

## Post-merge comparison

Use the next ordinary complete main pushes without retries initiated for this
study. Verify the SHA, attempt, unchanged inventory and absence of coverage
sidecars and candidate steps executing. Match project and test ID across
shards against both linked baselines. Compare first-pass pairs separately
from recoveries, failures and missing cases. Report sample sizes, median
paired ratios and tail durations. Separate job creation-to-start queue time,
build, planned execution, before hooks, residual test time, after hooks and
upload. Check resource snapshots and host differences. Report unavailable
measurements explicitly. Performance recovery remains unverified until then.

## Verification results

The 2026-12-22 correction passed local checks on ad857d5 with the working
changes. The workflow contract failed first on the missing default, both
shard overrides and both report guards. After the correction, actionlint,
45 Python tests, 5 Node tests, 85 Vitest tests and changed-file lint passed.
The [mapped build](evidence/collector-refresh.txt), [gate checks](evidence/ci-pause.txt)
and [paired browser checks](evidence/paired-refresh.txt) cover the five scenarios.
All four desktop journeys passed off and on. All three mobile journeys passed
with local collection enabled. No hosted recovery measurement exists yet.

During PR review, the measurement instructions were corrected to prime the
managed build receipt before either sample. The warm recheck recorded 19.7s
off and 41.0s on with identical lookup hashes. The local sample remains
order-sensitive. [Recheck evidence](evidence/pr-fixup-build-reuse.txt).

Before this correction, [the second main run](https://github.com/kdlbs/kandev/actions/runs/51014632326)
finished with 17 failed normal shards and no candidate. Its retry summary
shows 99 recoveries and 42 final failures including 16 timeouts. Ten of the
23 final failures observed on the cancelled merge run also failed here.

The following results describe the original delivery.

Completed on 2026-12-21 and re-verified after review corrections and lifecycle follow-up on 2026-12-22: targeted Vitest (8 files / 97 tests), Python workflow/downloader/CI gate contracts (44 tests), shared lookup verifier Node tests (5), mapped E2E build (620 assets, 4917 paths, 527492-byte lookup, no raw maps in dist), ordinary rebuild stale-lookup removal and host receipt verification, typecheck and targeted Oxlint passed; the source-index ZIP fixture is self-contained without an external `zip` utility (CI frontend shards lack `zip`). Real Chromium lifecycle checks: built-in-page cross-step case complete pages 1 with positive execution; cross-context plugin case complete pages 2 with increased execution; API-only case complete pages 0 with zero execution; sidebar two-page, pre-reload workflow-preview hits (startup 0, post-load 1909), desktop 4 and mobile 3 flows complete; impossible `counts.pages=0` with positive execution/sources/postings is rejected. Paired local measurement: disabled 4 passed 16.9s with no output; enabled desktop 4 passed 34.0s (4/4 complete, pages 1/1/2/1, mapped fraction 41.79%, 4484 paths, 590796 attempt bytes, 361115 compacted bytes); enabled mobile 3 passed 13.8s (3/3 complete, mapped fraction 44.78%, 4432 paths). Local readback remains untrusted and reports per-project/per-journey overlap after removing common startup (desktop post-load Jaccard 0.411911, mobile 0.996516, storage-vs-workflow pair 0.013382). Synthetic full-catalog replay proved 202 cases per normal shard compact to at most 5,885,663 bytes (<8 MiB) and the 5832-case index is 7,922,865 bytes (<16 MiB, complete). Hosted timings, transfer cost and whole-catalog completeness remain unmeasured. Publication is deferred to the assigned PR phase.

## Risks

Minified top-level evaluation can swamp feature signals. Early page close can
lose execution. Optional work can consume test or report time. Preserve reason
counts, apply time and byte limits, and disable observation if it changes
outcomes. A trusted run can still contain individual unknown cases.

## Decisions

On 2026-12-21 the A1 assignment retained all checks and limited delivery to
observation. Design assumptions for review are full main pushes only for
trusted production, same-attempt lineage in v1, and a load boundary plus
cross-journey prevalence as an approximation of startup and shared activity.

On 2026-12-22 the user in Improve CI Speed authorized the investigation
child to pause automatic main profiling after the measured slowdown. This
changes the activation expectation for criteria .1 to .4 and adds .6.
Previously full main enabled collection and could publish after full success.
Now the build still creates maps but neither cohort collects and the report
skips both optional steps. Explicit local use under .5 remains available.
Refresh ranges and pages first, then repeat lineage, gates and paired with
fresh evidence. Preserve the earlier attempts and keep A2 on hold.
