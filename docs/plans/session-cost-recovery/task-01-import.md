---
id: "01-import"
specification_version: 1
title: "Resume bounded import work"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
acceptance_criteria:
  - AC-COSTS-SESSION-RECOVERY-001.1
---

# Task 01: Resume bounded import work

## Summary

An import exceeding five minutes overall shall keep advancing through durable batches. After an interruption or backend restart, authorized pending work shall resume without recharging any shared or previously committed usage. Exhausted retries shall identify the failed stage and offer Resume.

## In scope

Run shared and distinct synthetic transcripts across multiple batches with aggregate time above five minutes. Stop after a batch and again after commit before acknowledgement. Restart with the same store, inject three timeouts on one unit, resume and compare canonical totals to uninterrupted execution. Cancel and revoke access separately. Verify no later unauthorized writes.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.1 with the named regression and record the result.
- Preserve authorization and deduplication. Use synthetic data only. Rendered behavior is covered in the later UI scenarios.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "import",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.1"
      ],
      "owner": "01-import",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Run shared and distinct synthetic transcripts across multiple batches with aggregate time above five minutes. Stop after a batch and again after commit before acknowledgement. Restart with the same store, inject three timeouts on one unit, resume and compare canonical totals to uninterrupted execution. Cancel and revoke access separately. Verify no later unauthorized writes.",
      "expected": "An import exceeding five minutes overall shall keep advancing through durable batches. After an interruption or backend restart, authorized pending work shall resume without recharging any shared or previously committed usage. Exhausted retries shall identify the failed stage and offer Resume.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.1 \u00b7 server/import_recovery_test.go \u00b7 TestImportCheckpoint. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Run the import scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestImportCheckpoint$' -v)
(cd "$PLUGIN" && make test)
```

## Files likely touched

- Plugin · server/import.go, server/source_reader.go, server/usage_ownership_pending.go, reader-rs/src/main.rs, server/import_recovery_test.go
- Core integration · apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go

## Dependencies

None

## Risks

Lost acknowledgement can cause duplicate charges. Compare against a clean run.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.1 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "import",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "b7e1ef0120b92d0e5fa9becf16c6a38d23b69c707c2478f183a2f525a0dd2ff6",
    "observed": "The restart test initially read step.status instead of the persisted status.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/restart.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "import",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "b7e1ef0120b92d0e5fa9becf16c6a38d23b69c707c2478f183a2f525a0dd2ff6",
    "observed": "The aggregate deadline was replaced by a progress watchdog. Eight simulated minutes advanced, silence expired, and 3,248 synthetic receipts used 243,647 bytes in 103 writes. Three timeouts on source two followed by restart yielded two payload reads and one publication. Independent shared-transcript, pending seal, cancellation, revocation and host snapshot tests passed on applicable stores. Review confirmed that single transcripts still restart from their beginning when they exceed the read budget. Record-level resume remains open.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/pg.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/pg.log": "d966f30e7e355f88331f9800d79727c688c4c81f67981ae14d66f17c6fe2f7d1",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log": "d618bf017db83a4aa664036b9efa60990fc32a6dcddefbf80dc0672b514b6613"
    },
    "resolution": "Assert completion, no step error and the saved status."
  }
]
```
