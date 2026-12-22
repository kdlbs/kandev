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
bash scripts/lint-go-changed apps/backend/internal/backendapp/{main,storage,usage_history_startup_test}.go
git diff --check
```

## Files likely touched

apps/backend/internal/backendapp/{main.go,storage.go,usage_history_startup_test.go}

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
    "observed": "TestUsageHistoryStartupChoice passed on SQLite (11.51s) and PostgreSQL (62.58s) across production, development and E2E profiles and configured true/false with conflicting explicit environment. Effective Settings source, environment lock, runtime value, restart indicator, single worker and both stores agreed in both directions. Runtime package suites (runtimeflags, common/config, profiles) passed; analytics/plugin usage suites passed; go lint 0 issues and git diff --check clean.",
    "digest": "2b3a55aba047a7bed9b37bd689d5ce165b10129779f05cd40e1d488c173395b9",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "3ce78152fdb0e630b39a10f54e6df931d0c8997e30892a3b576ed2b26cfd24a5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "976f1c6712a9a36b48ddd3c0cc99383e8ebb0faf1ca4ac824c49a409f90157c9",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "73a4fb0f1cbec0afe764c88f1791fd29d2aa70bcec3d6c89a003885de9acf752",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1"
    }
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "core 3907ce20af09 + implement checkout (source hashes in revision.txt)",
    "observed": "TestUsageHistoryStartupReplay passed on SQLite (7.43s) and PostgreSQL (20.60s), including interruption during adoption and between committed pages, concurrent new usage, repeated reopen and disable/re-enable without resurrection or duplicate accepted charges. Existing projection/toggle tests and focused analytics, ownership and live-source suites passed; go lint and git diff --check clean.",
    "digest": "2b3a55aba047a7bed9b37bd689d5ce165b10129779f05cd40e1d488c173395b9",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "3ce78152fdb0e630b39a10f54e6df931d0c8997e30892a3b576ed2b26cfd24a5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "976f1c6712a9a36b48ddd3c0cc99383e8ebb0faf1ca4ac824c49a409f90157c9",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "73a4fb0f1cbec0afe764c88f1791fd29d2aa70bcec3d6c89a003885de9acf752",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1"
    }
  },
  {
    "id": "shutdown",
    "attempt": 1,
    "revision": "core 3907ce20af09 + implement checkout (source hashes in revision.txt)",
    "observed": "TestUsageHistoryStartupShutdown passed all ten cases: flag-read, reconciliation, validation and cancellation failures clean up and reopen or prevent startup; missing analytics toggle/reconciliation/projection capability fails startup; restore joins the worker before pool close and permanently closes it while paused. Full backendapp usage startup/toggle/projection command passed on SQLite and PostgreSQL; lint and diff checks clean.",
    "digest": "2b3a55aba047a7bed9b37bd689d5ce165b10129779f05cd40e1d488c173395b9",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "3ce78152fdb0e630b39a10f54e6df931d0c8997e30892a3b576ed2b26cfd24a5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "976f1c6712a9a36b48ddd3c0cc99383e8ebb0faf1ca4ac824c49a409f90157c9",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "73a4fb0f1cbec0afe764c88f1791fd29d2aa70bcec3d6c89a003885de9acf752",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "b0358cb9e2a54f5e5dedea5beda9b3185b97831955512db8640443044066db27",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1"
    }
  }
]
```
