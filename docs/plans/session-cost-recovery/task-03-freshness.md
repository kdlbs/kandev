---
id: "03-freshness"
specification_version: 1
title: "Trace missing turns and delayed pricing"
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
  - AC-COSTS-SESSION-RECOVERY-001.3
---

# Task 03: Trace missing turns and delayed pricing

## Summary

Accepted usage after a gap shall reach the original session across resume and late delivery. Users shall see when saved totals are stale. A verified historical price may fill a gap exactly once. An unknown price shall stay unknown when no applicable evidence exists.

## In scope

Replay an older saved session, a new completed turn and a delayed response after a newer turn starts. Trace adapter to native ledger to publication to plugin. Repeat after reconnect. Exercise dated price present, unavailable, duplicate and undo. Compare session, Stats and Office totals.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.3 with the named regression and record the result.
- Preserve authorization and deduplication. Use synthetic data only. Rendered behavior is covered in the later UI scenarios.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "freshness",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.3"
      ],
      "owner": "03-freshness",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Replay an older saved session, a new completed turn and a delayed response after a newer turn starts. Trace adapter to native ledger to publication to plugin. Repeat after reconnect. Exercise dated price present, unavailable, duplicate and undo. Compare session, Stats and Office totals.",
      "expected": "Accepted usage after a gap shall reach the original session across resume and late delivery. Users shall see when saved totals are stale. A verified historical price may fill a gap exactly once. An unknown price shall stay unknown when no applicable evidence exists.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.3 \u00b7 server/freshness_recovery_test.go \u00b7 TestSessionFreshness. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Run the freshness scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestSessionFreshness$' -v)
(cd "$PLUGIN" && make test)
```

## Files likely touched

- Plugin · server/canonical_usage.go, server/usage_display.go, server/plugin.go, server/freshness_recovery_test.go
- Core integration · apps/backend/internal/task/repository/sqlite/usage_events.go

## Dependencies

None. Coordinate the shared action response before integration.

## Risks

Do not conflate outdated saved results with missing provider notifications.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.3 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "freshness",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "96c2b1407e4860afd5ed43dc0614286199d4b4e90dbd8794710abc61f508323c",
    "observed": "Fractional timestamps were ordered as strings.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/1.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "freshness",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "96c2b1407e4860afd5ed43dc0614286199d4b4e90dbd8794710abc61f508323c",
    "observed": "Fractional timestamps sorted incorrectly as strings. Parsing RFC3339 fixed the freshness test. Late final, predecessor, restart, native identity and ownership checks passed. Independent correction, rollback, replay, unknown price and Office tests passed. No missing native write was reproduced. No guessed historical rate or ledger change.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/nativefinal.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/repair.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/1.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/nativefinal.log": "a4d0d8e4d4470cdefa0c6d998c4031cc035f8dfac9e2fb5d9523a331ac439fa3",
      "~/.cache/kdev-control/runs/session-recovery-20261222/repair.log": "6a84df00977f2f0e85d1961896ecd31532a3834881fb699d31ce63e00792f4c9",
      "~/.cache/kdev-control/runs/session-recovery-20261222/1.log": "361841f3b4075736516824cea744dacaa560a2d614bb91b77c32f2e74f0cf879"
    },
    "resolution": "Compare parsed times."
  }
]
```
