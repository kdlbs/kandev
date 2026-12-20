---
created: '2026-12-15'
status: implemented
requirements:
  - REQ-COSTS-TOKEN-USAGE-004
  - REQ-COSTS-USAGE-IMPORT-002
  - REQ-COSTS-USAGE-IMPORT-003
  - REQ-COSTS-USAGE-IMPORT-004
  - REQ-COSTS-USAGE-IMPORT-005
  - REQ-COSTS-USAGE-IMPORT-006
system_design:
  - ../../specs/costs/system-design/token-usage.md
  - ../../specs/costs/system-design/usage-history-import.md
legacy_specs: []
---

# Usage reporting, incremental collection and optional imports

## Overview

Repair the released chart first, then verify repeated imports and polish reporting. Keep 01–03 independent. Start source feasibility in 05, then 06. Join 02 and 06 before 07, then run 08 and 09. Resume 04 after the [Codex replay correction](../codex-usage-ownership/plan.md) to measure the integrated result. Work stays in the primary session.

## Scope

Core owns statistics and visible workspace context. The separate [Session Cost repository](https://github.com/kdlbs/kandev-plugin-session-cost) owns scoped source reads, scheduled collection, import classification, reconciliation and settings. Preserve the [adoption boundary](../../decisions/2026-11-01-usage-source-adoption.md). No live instance changes, release or attribution expansion.

## Technical approach

On core ae3dde58af96 a direct probe of the aggregation functions returned 316412 numeric subcents in both orders. The consumer read 9945 or 306467 depending on the first row. Fix the complete representation before formatting. Projection metadata currently derives HasUndated from any lifetime fact. Verify overlap separately from chart calculations.

On Session Cost 0.9.0 the first run imported three adopted sessions. The repeat reported three unsafe skips. Establish the rejection stage with real and adopted controls before changing the worker. Follow the [reporting](../../specs/costs/system-design/token-usage.md) and [import](../../specs/costs/system-design/usage-history-import.md) designs.

Collection starts without import. Read only eligible active or changed sources, then backfill older data only by explicit request. Check the last seven covered dates daily and imported history weekly. Keep a separate manual rebuild. Prove supported scoped access before committing to a reader. Defer index removal, encoding migrations and new settings for maintenance intervals.

## ASCII UI preview

UI-01 Desktop and phone, Token Usage. Keep one point per compatible period. Show unavailable values explicitly.
```text
Desktop   [All time] [Cost | Tokens] [Daily | Weekly | Monthly]
          Dec 15   $31.6412     145,487,766 tokens
Phone     [All time v]
          [Cost | Tokens]
          [Daily | Weekly | Monthly]
          Dec 15   $31.6412
```

UI-02 Desktop and phone, settings. Show one action for each state. Explain blocked actions in place.
```text
Desktop  Workspace [Research v]      Last imported Dec 15, 9:57 PM
         Enable Collect statistics and save changes. [Import disabled]
         Adding daily history    2 of 4 days         [Cancel import]
         3 sessions up to date                       [Import again]
Phone    Workspace [Research v]
         3 sessions up to date
         Last imported Dec 15, 9:57 PM
         [Import again]
```

UI-03 Statistics. Allow controls to wrap before clipping. Keep genuine coverage notices near the summary.
```text
Desktop   Token Usage   [Last week] [Last month] [All time] [Copy stats]
          Effective cost / 1M tokens   $0.2175
Phone     Token Usage             [Copy stats]
          [Last week] [Last month] [All time]
          Effective cost / 1M tokens
          $0.2175
          Some usage has no date. (only where supported by evidence)
```

UI-04 Collection and backfill. These are separate states of the same workspace card.
```text
Desktop  Collecting since Dec 15     Last sync 10:05
         Earlier history not imported      [Import history]
         Imported Jul 11 to Dec 14 · 2 days missing
         Last checked today 03:15          [Reconcile now] [Rebuild history]
Phone    Collecting since Dec 15
         Last sync 10:05
         Earlier history not imported
         [Import history]
         Imported Jul 11 to Dec 14
         2 days missing
         Last checked today 03:15
         [Reconcile now]
         [Rebuild history]
```
Keep Reconcile now available for collected coverage before import. Rebuild confirmation shows the selected workspace and covered periods. Preserve cancel and resume in UI-02.

## Tests

Extend token-usage-utils.test.ts for AC-COSTS-TOKEN-USAGE-004.13 and token-usage-sections.test.tsx for .14. Exercise repeat classification in import_engine_test.go and import_lifecycle_test.go and collection guidance in bundle.test.mjs. Scenario blocks specify cases and independent checks.

## E2E tests

Run the layout specs on Chromium and mobile Chrome for trends, coverage and header controls. Run both historical-import-smoke projects against the rebuilt archive for AC-COSTS-USAGE-IMPORT-003.8 and .9. A changed label must still target the original authorized ID.

## Work orders

- [x] [Task 01: Reconcile exact trend amounts](task-01-trends.md)
- [x] [Task 02: Explain repeat imports and guide collection setup](task-02-repeat.md)
- [x] [Task 03: Clarify coverage, rates and phone controls](task-03-coverage.md)
- [x] [Task 05: Read authorized usage in one pass](task-05-source.md)
- [x] [Task 06: Collect from activation without historical import](task-06-collect.md)
- [x] [Task 07: Backfill days while live collection continues](task-07-backfill.md)
- [x] [Task 08: Recheck covered sources on schedule](task-08-reconcile.md)
- [x] [Task 09: Show coverage and reconciliation controls](task-09-settings.md)
- [x] [Task 04: Measure isolated import on larger local history](task-04-scale.md)

## Verification

Run commands from the core root. In a fresh checkout run `(cd apps && pnpm install --frozen-lockfile)` first. Use PLUGIN_ROOT for the separate checkout. Record its diff, selected SDK, package digest and core revision. Build matching host assets and fixtures per the plugin README. Keep QA_HOME private and disposable. TOKSCALE_BIN points at the verified 4.23.0 executable. Record actual changed files before each order closes. Run the existing Go, frontend and installed browser checks named in the orders. Follow the web localization guide.

## Verification results

### Installed QA, December 18

A disposable Host and Session Cost package imported 323 of 324 selected sources. One source had no verifiable usage. The 1,206,745,107-byte sample included replay and pricing fixtures. The resumed import took 113.3 seconds and repeat took 6.1 seconds. Five unchanged daily checks and one weekly check opened no transcripts. Appending 34 tokens caused only the changed file to reopen. Kandev and the independent report agreed on 7,040,422,036 tokens. See [the scale work order](task-04-scale.md) for the comparison and its limits.

SQLite used 162,672,640 bytes after import, 163,389,440 after repeat and 164,818,944 after unchanged checks, including the rest of the test database. The fact count and maximum revision stayed at 670 until the changed source advanced the revision to 671. A new source incurs separate validation and parsing reads. Publication holds the SQLite writer. A 2 MiB plugin checkpoint limit protects the state transport and can reject a large roster, including the fully populated 6,000-target test. The complete 43 GiB history remains untested.

### Planning measurements

Planning observations only. A low-priority isolated Linux CLI probe on Dec 15 used Tokscale 4.23.0 with two Rayon threads on private copies of Dec 1–14 rollouts. Six files (37,552,228 bytes) returned nine rows in 2.65 s then 0.25 s. 136 files (1,107,221,762 bytes) returned 188 rows in 4.71 s then 0.62 s. Child peak RSS high-water marks were 77,720 and 138,080 KiB respectively. First runs used fresh home directories, with no attempt to flush OS caches. Both samples were removed. These are source-command measurements only. Full import and production-scale behavior remain unverified.

### December 15 baseline

In a low-priority offline test on 43 GiB of read-only Codex sessions, the initial report took about 242 seconds against a 120-second plugin timeout. Two warm dated reports took 54–56 seconds and each read about 10.5 GiB logically. The isolated released plugin kept 78 facts across five controlled ticks and added about 2 MB including indexes. These separate probes guide 04 and do not establish end-to-end performance.

## Risks

The prior sample used seeded associations. A skip may be justified by scope evidence. A full copy of the previously observed 43 GB exceeds current free space on the temporary volume. Preserve live service capacity and never extrapolate from a subset.
