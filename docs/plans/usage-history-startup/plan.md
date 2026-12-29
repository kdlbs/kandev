---
created: 2026-12-21
status: in_progress
requirements:
  - REQ-COSTS-USAGE-STARTUP-001
  - REQ-COSTS-USAGE-STARTUP-002
  - REQ-COSTS-USAGE-STARTUP-003
system_design:
  - ../../specs/costs/system-design/usage-history-startup.md
legacy_specs: []
---

# Implementation Plan: Usage history at restart

## Overview

Costs owns recovery because it controls retained admission and publication.
See [requirements](../../specs/costs/requirements/usage-history-startup.md)
and [design](../../specs/costs/system-design/usage-history-startup.md). Core can recover saved usage independently.
The separate plugin change covers what users see during genuine preparation.
Integrate both after their focused checks.

## Scope

Include restart, retention, recovery and toolbar availability. Exclude #6029,
schema changes, accounting changes, automatic import and live installations.
Publication is deferred to the assigned PR step. Keep core and plugin changes
separately reviewable. No merge or release.

## Technical approach

At main 3907ce20af09 backendapp/storage.go consumes cfg.Features.UsageHistory
before main.go calls applyStartupRuntimeFlags. A saved true over false reopens
migration as disabled and skips projection while services.go selects retained
reads. False over true can admit retained data against user preference.
Move the one resolution and validation to the repository completion boundary,
capture defaults first and retain the existing cleanup chain. The existing
usage_history_toggle_test.go directly sets the flag and misses both divergences.
These are source findings awaiting runtime reproduction.

At plugin 5a575f8 sessionUsage exits through savedUsageReadOnly even on Refresh.
ui/bundle.js replaces data on pending and has a 130-second timeout. Verify
expiration in a real panel before attributing an indefinite spinner to timers.
Preserve existing saved read validation. No new Host API.

| Contract | Expected behavior | Proof |
| --- | --- | --- |
| Core without plugin | Native accounting and Stats independent of collector | native |
| Existing plugin, authenticated session-usage | Off uses LiveUsageSource, on converges to canonical publication | restart compatibility pass |
| Updated plugin, same action | Authorized scoped estimates during preparation, saved generation wins | toolbar and restart |
| Unavailable target or unsupported host | Explain absence or upgrade, never broaden discovery | toolbar |

## ASCII UI preview

UI-01, composer cost details, desktop and phone. Covers AC-COSTS-USAGE-STARTUP-003.1 and AC-COSTS-USAGE-STARTUP-003.2 in toolbar and restart scenarios.

```text
Before   Saved usage is preparing.      [Refreshing...]
After    Live estimate   $0.12          Saved usage is preparing
         Last saved      $0.10          Updating
         Amount unavailable             Checking eligibility
         Last saved      $0.10          Update timed out [Retry]
         Saved usage unavailable        Could not load   [Retry]
         Saved           $0.15          [Refresh]
Off      Live estimate   $0.12          [Refresh]

Phone    Live estimate   $0.12
         Saved usage is preparing
         ------------------------
         [Retry]  (after timeout)
```

Rows are alternative states. Require basis before amount, then status and one action.
Keep the existing panel and pin control. Wrap on phone within a single scrolling
body, keep the action reachable by touch and keyboard. Copy and amounts are illustrative.
Keep attribution rejection explicit. Never show a placeholder zero.

## Tests

From core root follow each order's Verification block. Use fresh private HOME,
provider roots, config and data directories, synthetic mock sessions, loopback
ephemeral ports and isolated browser profiles. Never inherit provider credentials
or production DSNs. Preserve sanitized logs and captures privately under
~/.cache/kdev-control/runs/ with attempt digests. No real paths, identifiers,
transcripts or secrets in evidence. Require all scenarios locally. Broad CI is
supplementary. Require independent review after implementation.

- 001.1–3 and 002.1 use backendapp/usage_history_startup_test.go,
  TestUsageHistoryStartupChoice, Replay and Shutdown (same prefix).
- 003.1–2 and 001.2 use the sibling canonical_cursor_test.go preparing refresh
  case and test/bundle.test.mjs pending timer and access cases.

## E2E tests

001.1–2, 002.1–2 and 003.1–2 use tests/layout/usage-history-startup.spec.ts
in chromium and mobile-usage-history-startup.spec.ts in mobile-chrome.
Record a baseline with unchanged Session Cost, then verify the candidate.
Do not pass a skipped project or an unverified plugin binary.

## Work orders

- [x] [Task 01: Activate retention from resolved startup flags](task-01-startup.md)
- [x] [Task 02: Keep estimates and saved usage distinct](task-02-toolbar.md)
- [x] [Task 03: Exercise Settings restart and recovery](task-03-restart.md)

## Verification results

All three work orders passed implement verification with evidence hashes recorded in their Results blocks under `~/.cache/kdev-control/runs/usage-history-startup-20261221/`.

- Core: `TestUsageHistoryStartupChoice`, `Replay`, `RestartWithoutPriming` (411 events with no manual migration priming), and `Shutdown` plus existing toggle/projection tests passed on SQLite and PostgreSQL. Core app code is unchanged from the prior verified batch; this batch shortened `.changelog/pr-6076.json` to 215 characters while retaining independent core recovery and the compatible-plugin qualifier, aligned startup/import source guidance, and validated the changelog and docs. Correction batch registers idempotent reverse-order `t.Cleanup` immediately after every successful repository boot (shared helper, override seeding, child and direct shutdown boots), keeps explicit restart closes once-only, and makes row-count helpers fail on query errors. Runtime/config/profile and focused analytics/plugin suites passed; `lint-go-changed` reported 0 issues and `git diff --check` passed. The startup regression suite remains split under the 800-line limit without revive suppressions. A synthetic merge with current `origin/main` applied cleanly and passed focused startup tests on both engines.
- Plugin: `make check-format preview-check` passed with the pinned Kandev preview SDK: 15 Rust tests, Go server tests, 99 Node tests, package/release negative verifiers and vet. Candidate host package verified SHA-256 `3597499cdbf7f20c2ac04af61e24330ec843e02596b0415f1b3d8c0677cb805b`. Correction batch routes every live, responsive and manual toolbar path only through matching cached results or verified target-scoped reader requests with target revalidation; missing, non-Codex, unsupported and read-failed sources return safe `source_missing`, `source_unsupported` or `source_read_failed` guidance with aligned README/design docs/UI and never start a broad toolbar or CLI command. Cold and refresh regressions using the packaged reader prove no broad command starts. Prior fixes remain: discovery fails closed at the explicit 200k entry limit; incomplete price coverage preserves tokens with `cost_known=false` and no fake zero; configured commands do not disable scoped Codex estimates; duplicate/cap safety and tooltip/unique refresh accessibility remain intact. Reviewer probes passed: custom command `live=true scoped_reads=1`; unknown model `live=true known=false cost=0 tokens=15`; missing/non-Codex packaged probes return `source_missing`/`source_unsupported` with no report; duplicate discovery including 200001 decoy files returned unsupported with empty aggregates. Host action live smoke passed on desktop and mobile with synthetic Codex rollouts, configured command not invoked, cached read, refresh after appended usage, and touch overflow menu; the fixture now settles startup metadata and reapplies synthetic transcript bindings to avoid a live-source race. The unchanged 5a575f8 package baseline remains recorded.
- E2E: desktop chromium spec passed both tests; phone mobile-chrome spec passed both tests in three consecutive stability runs (6/6 phone cases) with the final candidate package, including bounded reload recovery and strict unique visible refresh control checks. Refreshed captures cover all scenario surfaces with no clipping, overlap or stuck busy state. The unchanged 5a575f8 package baseline remains recorded.
- Feature-contract web tests passed (13 tests). Public docs and changelog qualify improved pending Session Cost UX on a compatible plugin release while core saved-history recovery remains independent; changelog and docs validators passed. Review correction batch is pushed for independent re-review; merge/release remain deferred.

## Recovery after upgrade

With the corrected core, restart once with Usage history enabled in Settings.
Check for an explicit environment lock if the effective setting differs.
Allow background work to finish and reopen cost details or retry after timeout.
No database edit, toggle cycle, plugin reinstall or historical import should
be needed for surviving eligible native events. The toolbar improvements ship
separately. Missing source data and erased records cannot be reconstructed.

## Risks

A disabled marker can remain during valid adoption. Check progress and publication.
A skipped PostgreSQL run, unbounded source access or uncaptured sibling changes
block completion. Keep prior accounting and adoption evidence separate from
fresh results. Review both repositories at their tested revisions.

## Follow-up contract amendment (2026-12-29)

[Workflow usage consistency](../workflow-usage-consistency/plan.md) owns the
new plus-menu entry, production/collection defaults, eligible hover persistence
and selected task/workflow totals. Its work orders and fresh integrated proof
supersede this package only for those changed boundaries. Existing results and
unrelated pending work retain their original scope; they do not prove the new
behavior. Reconcile overlapping edits before implementation.
