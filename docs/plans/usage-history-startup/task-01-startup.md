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
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Core app code is unchanged from the prior verified batch; this batch shortened .changelog/pr-6076.json to 215 characters (retaining independent core recovery and compatible-plugin qualifier), aligned startup/import docs, and validated the changelog and docs. TestUsageHistoryStartupChoice passed on SQLite (11.89s) and PostgreSQL (72.55s) across production, development and E2E profiles and configured true/false with conflicting explicit environment. Effective Settings source, environment lock, runtime value, restart indicator, single worker and both stores agreed in both directions. Correction batch registers idempotent reverse-order cleanup for every successful repository boot while preserving explicit restart closes, and row-count helpers now fail on query errors. Runtime package suites (runtimeflags, common/config, profiles) passed; analytics/plugin usage suites passed; go lint 0 issues and git diff --check clean, and docs/changelog validation passed.",
    "digest": "f40d9cac57755edfb3cfd13ce5132b8179123b2c209fe680e10541d8e236c081",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "93c15d5eaf4c0ffaacc2c5e8d43ebb43fe6f84177e210765950bdac94511821a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "f5e8a985d4517af6e087fcf57b7f7db14f38141b81128bf9e2fc519e758415ce",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "394dbafe76a040ffd7e94e5f1df2089f0f23e33e588d27dd2afefdfbd6a6b517",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "6d834108993fbc01a2eaf26f61db01b43713569c2c0c44ba846b2782c1548815",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "a22fe367efff9447f449b1a6637fc1f49cad1d592af225ad58f4b96c5a547c2b"
    }
  },
  {
    "id": "replay",
    "attempt": 1,
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Core app code is unchanged from the prior verified batch; this batch shortened .changelog/pr-6076.json to 215 characters, aligned startup/import docs, and validated the changelog and docs. TestUsageHistoryStartupReplay passed on SQLite (6.57s) and PostgreSQL (15.58s), including interrupted adoption/between-page cancellation, concurrent new usage, repeated reopen and disable/re-enable without resurrection or duplicate accepted charges. TestUsageHistoryStartupRestartWithoutPriming also passed on both engines with 411 native events, duplicate rejection and erased scope recovered by an ordinary enabled restart with no manual migration priming. Correction batch registered idempotent reverse-order cleanup immediately after every successful boot (including override seeding and explicit closes), and row-count query errors now fail tests. File-length suppression remains removed; startup suite remains split under the 800-line limit. Existing projection/toggle and focused analytics/ownership/live-source suites passed; go lint and git diff --check clean. A synthetic merge of current origin/main with this branch applied cleanly and passed focused SQLite/PostgreSQL startup tests.",
    "digest": "f40d9cac57755edfb3cfd13ce5132b8179123b2c209fe680e10541d8e236c081",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "93c15d5eaf4c0ffaacc2c5e8d43ebb43fe6f84177e210765950bdac94511821a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "f5e8a985d4517af6e087fcf57b7f7db14f38141b81128bf9e2fc519e758415ce",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "394dbafe76a040ffd7e94e5f1df2089f0f23e33e588d27dd2afefdfbd6a6b517",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "6d834108993fbc01a2eaf26f61db01b43713569c2c0c44ba846b2782c1548815",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "a22fe367efff9447f449b1a6637fc1f49cad1d592af225ad58f4b96c5a547c2b"
    }
  },
  {
    "id": "shutdown",
    "attempt": 1,
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Core app code is unchanged from the prior verified batch; this batch shortened .changelog/pr-6076.json to 215 characters, aligned startup/import docs, and validated the changelog and docs. TestUsageHistoryStartupShutdown passed all ten cases: flag-read, reconciliation, validation and cancellation failures clean up and reopen or prevent startup; missing analytics toggle/reconciliation/projection capability fails startup; restore joins the worker before pool close and permanently closes it while paused. Correction batch registers idempotent reverse-order t.Cleanup immediately after each successful direct boot and routes manual cleanup through the same once-only reverse runner so assertion failures cannot leak workers or pools. Full backendapp usage startup/toggle/projection command passed on SQLite and PostgreSQL; lint and diff checks clean.",
    "digest": "f40d9cac57755edfb3cfd13ce5132b8179123b2c209fe680e10541d8e236c081",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-backendapp.txt": "93c15d5eaf4c0ffaacc2c5e8d43ebb43fe6f84177e210765950bdac94511821a",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-runtime.txt": "f5e8a985d4517af6e087fcf57b7f7db14f38141b81128bf9e2fc519e758415ce",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-analytics.txt": "394dbafe76a040ffd7e94e5f1df2089f0f23e33e588d27dd2afefdfbd6a6b517",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-lint.txt": "6d834108993fbc01a2eaf26f61db01b43713569c2c0c44ba846b2782c1548815",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/core-merge.txt": "a22fe367efff9447f449b1a6637fc1f49cad1d592af225ad58f4b96c5a547c2b"
    }
  }
]
```
