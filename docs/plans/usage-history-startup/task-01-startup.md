---
id: "01-startup"
specification_version: 1
title: "Activate retention from resolved startup flags"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-STARTUP-001
  - REQ-COSTS-USAGE-STARTUP-002
system_design:
  - ../../specs/costs/system-design/usage-history-startup.md
acceptance_criteria:
  - AC-COSTS-USAGE-STARTUP-001.1
  - AC-COSTS-USAGE-STARTUP-001.2
  - AC-COSTS-USAGE-STARTUP-002.1
  - AC-COSTS-USAGE-STARTUP-001.3
---

# Task 01: Activate retention from resolved startup flags

## Summary

Move resolution once and preserve the original defaults snapshot. Reuse the production constructor and existing toggle fixtures.

## In scope

Keep startup, Settings, retention and plugin selection consistent through both toggle directions.

## Out of scope

No live data, real provider homes, workflow analytics, release, merge or unrelated refactoring.

## Acceptance

- Keep startup, Settings, retention and plugin selection consistent through both toggle directions.
- Prove durable progress, correct accounting and cleanup on both engines.


## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/storage.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/usage_history_projection.go",
    "apps/backend/internal/backendapp/usage_history_projection_test.go",
    "apps/backend/internal/backendapp/usage_history_toggle_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_replay_test.go",
    "apps/backend/internal/backendapp/usage_history_startup_shutdown_test.go",
    "apps/backend/internal/runtimeflags/config.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/analytics/service/usage_history_worker.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_migration.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_accounting_state_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage_test.go",
    ".changelog/pr-6076.json"
  ],
  "scenarios": [
    {
      "id": "choice",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-001.1",
        "AC-COSTS-USAGE-STARTUP-001.2"
      ],
      "setup": "Fresh configs per boot, disposable SQLite and PostgreSQL. Save both values via SetOverride and reset to nil.",
      "action": "Restart through provideRepositories with prod, dev and E2E profiles, configured true/false and conflicting explicit env both ways.",
      "expected": "Settings source, lock, runtime, restart indication, worker and both stores agree. Off writes only native events.",
      "check": "TestUsageHistoryStartupChoice logs effective state, binding and observation deltas and worker starts. Compare before and after restart.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high",
      "owner": "01-startup"
    },
    {
      "id": "replay",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-002.1",
        "AC-COSTS-USAGE-STARTUP-001.2"
      ],
      "setup": "Off boot, over 200 eligible native events, duplicate, correction, overlapping source and erased scope. Persist on with no explicit env.",
      "action": "Restart, interrupt during adoption and between committed pages, write concurrently, reopen twice then disable and re-enable.",
      "expected": "One enabled worker, adoption and native cursor progress, completed high water, published scopes, one accepted charge per contribution. No resurrection or new disabled retention.",
      "check": "TestUsageHistoryStartupReplay on both engines. Capture cursor snapshots and authorized canonical totals plus deletion, erasure, gap and cross-tenant negatives.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high",
      "owner": "01-startup"
    },
    {
      "id": "shutdown",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-001.3"
      ],
      "setup": "Inject flag read, reconciliation and later startup failure. Hold an active batch.",
      "action": "Cancel construction and worker, pause, restore, resume late and repeat cleanup.",
      "expected": "No admission on unresolved boot, no leaked writer or restart after restore, pool reopens.",
      "check": "TestUsageHistoryStartupShutdown uses synchronized start/stop counts and joined exit before close.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high",
      "owner": "01-startup"
    }
  ]
}
```

## Verification

First reproduce the opposite preference leak and stalled saved read on main with the new tests. Require red assertions on actual admission and cursor or readback. Never preapply config in the test. Use isolated subprocesses for profile state, a newly provisioned local PostgreSQL cluster and per-case databases. Fail on skips. Record lifecycle results by scenario, including cancellation, concurrent replay and ownership changes.

```bash
set -eu
: "${KANDEV_TEST_POSTGRES_DSN:?set only to a disposable test cluster}"
(cd apps/backend && go test -trimpath -count=1 -v ./internal/backendapp -run 'TestUsageHistory(Startup|Toggle|Projection)')
(cd apps/backend && go test -trimpath -count=1 ./internal/runtimeflags ./internal/common/config ./internal/profiles)
(cd apps/backend && go test -trimpath -count=1 -v ./internal/analytics/repository/sqlite ./internal/analytics/service ./internal/plugins -run 'UsageHistory|UsageOwnership|NativeUsageAccounting|LiveUsageSource')
bash scripts/lint-go-changed apps/backend/internal/backendapp/{main,storage,usage_history_startup_test,usage_history_startup_replay_test,usage_history_startup_shutdown_test}.go
git diff --check
```

## Files likely touched

apps/backend/internal/backendapp/{main.go,storage.go,usage_history_startup_test.go,usage_history_startup_replay_test.go,usage_history_startup_shutdown_test.go}

## Dependencies

None.

## Risks

Direct boolean fixtures miss the bug. A second flag pass can corrupt Settings reset defaults.

## Parallelism

parallel-safe

## Inputs

[Activation and recovery](../../specs/costs/system-design/usage-history-startup.md), scenario files and [shared isolation rules](plan.md#tests).

## Results

```json
[
  {
    "id": "choice",
    "attempt": 1,
    "revision": "core 3907ce20af09 + implement checkout (source hashes in revision.txt)",
    "observed": "TestUsageHistoryStartupChoice passed on SQLite (11.87s) and PostgreSQL (68.46s) across production, development and E2E profiles and configured true/false with conflicting explicit environment. Effective Settings source, environment lock, runtime value, restart indicator, single worker and both stores agreed in both directions. Runtime package suites (runtimeflags, common/config, profiles) passed; analytics/plugin usage suites passed; go lint 0 issues and git diff --check clean.",
    "digest": "ebd22510aa5e3920a31d2889066add752564f7c8f7f8651a3042cbf70189edfd",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "4d0c3860244b5ab995b4c46c3a6227e8bc873a7321855d6d2e1ceddb0097f038",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "762949c9dab4bba4f127eea9d6b0d09646b876eab796161987dadc52134c7e2f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "32c1d27fb541c1d3b9ff924861950556e0a5e15ca12423a9f6a02db833294b12",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "3d31ba7f157b3494c83b275102a248ae53f0284f48838a876ab23b5eb9765d37",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "f5e385c16d4403c24f2ec4bc4d841ec1740c8fe13170d05f7f978b841bd6473e"
    }
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "core 3907ce20af09 + implement checkout (source hashes in revision.txt)",
    "observed": "TestUsageHistoryStartupReplay passed on SQLite (7.99s) and PostgreSQL (15.61s), including interrupted adoption/between-page cancellation, concurrent new usage, repeated reopen and disable/re-enable without resurrection or duplicate accepted charges. TestUsageHistoryStartupRestartWithoutPriming also passed on both engines with 411 native events, duplicate rejection and erased scope recovered by an ordinary enabled restart with no manual migration priming. File-length suppression was removed; the regression suite is split across test files under the 800-line limit. Existing projection/toggle and focused analytics/ownership/live-source suites passed; go lint and git diff --check clean. A synthetic merge of the current origin/main with this branch applied cleanly and passed focused SQLite/PostgreSQL startup tests.",
    "digest": "ebd22510aa5e3920a31d2889066add752564f7c8f7f8651a3042cbf70189edfd",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "4d0c3860244b5ab995b4c46c3a6227e8bc873a7321855d6d2e1ceddb0097f038",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "762949c9dab4bba4f127eea9d6b0d09646b876eab796161987dadc52134c7e2f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "32c1d27fb541c1d3b9ff924861950556e0a5e15ca12423a9f6a02db833294b12",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "3d31ba7f157b3494c83b275102a248ae53f0284f48838a876ab23b5eb9765d37",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "f5e385c16d4403c24f2ec4bc4d841ec1740c8fe13170d05f7f978b841bd6473e"
    }
  },
  {
    "id": "shutdown",
    "attempt": 1,
    "revision": "core 3907ce20af09 + implement checkout (source hashes in revision.txt)",
    "observed": "TestUsageHistoryStartupShutdown passed all ten cases: flag-read, reconciliation, validation and cancellation failures clean up and reopen or prevent startup; missing analytics toggle/reconciliation/projection capability fails startup; restore joins the worker before pool close and permanently closes it while paused. Full backendapp usage startup/toggle/projection command passed on SQLite and PostgreSQL; lint and diff checks clean.",
    "digest": "ebd22510aa5e3920a31d2889066add752564f7c8f7f8651a3042cbf70189edfd",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "4d0c3860244b5ab995b4c46c3a6227e8bc873a7321855d6d2e1ceddb0097f038",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "762949c9dab4bba4f127eea9d6b0d09646b876eab796161987dadc52134c7e2f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "32c1d27fb541c1d3b9ff924861950556e0a5e15ca12423a9f6a02db833294b12",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "3d31ba7f157b3494c83b275102a248ae53f0284f48838a876ab23b5eb9765d37",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "f5e385c16d4403c24f2ec4bc4d841ec1740c8fe13170d05f7f978b841bd6473e"
    }
  }
]
```
