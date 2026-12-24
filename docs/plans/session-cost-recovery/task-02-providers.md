---
id: "02-providers"
specification_version: 1
title: "Restore provider-aware session estimates"
status: in_progress
wave: 2
depends_on: ["01-import"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
acceptance_criteria:
  - AC-COSTS-SESSION-RECOVERY-001.2
---

# Task 02: Restore provider-aware session estimates

## Summary

Claude, OpenCode and Codex sessions shall show authorized saved or native measurements where available and support bounded local estimates for verified sources. Unknown or inaccessible sources shall give accurate guidance without naming another provider or suggesting an enabled setting.

## In scope

Exercise each provider using matching, missing, ambiguous and remote fixtures, flag on and off, saved and unsaved sessions and refresh. Prove no cross-provider reads or unscoped report. Compare cache and output semantics to native fixtures.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.2 with the named regression and record the result.
- Preserve authorization and deduplication. Use synthetic data only. Rendered behavior is covered in the later UI scenarios.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/plugins/live_usage_action.go",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "providers",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.2"
      ],
      "owner": "02-providers",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Exercise each provider using matching, missing, ambiguous and remote fixtures, flag on and off, saved and unsaved sessions and refresh. Prove no cross-provider reads or unscoped report. Compare cache and output semantics to native fixtures.",
      "expected": "Claude, OpenCode and Codex sessions shall show authorized saved or native measurements where available and support bounded local estimates for verified sources. Unknown or inaccessible sources shall give accurate guidance without naming another provider or suggesting an enabled setting.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.2 \u00b7 server/providers_recovery_test.go \u00b7 TestProviderEstimate. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Run the providers scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestProviderEstimate$' -v)
(cd "$PLUGIN" && make test)
```

## Files likely touched

- Plugin · server/usage_estimate.go, server/live_usage_action.go, server/source_preflight.go, reader-rs/src/main.rs, server/providers_recovery_test.go
- Core integration · apps/backend/internal/plugins/live_usage_action.go

## Dependencies

01-import defines the shared Rust reader request and cursor representation used by the provider dispatch.

## Risks

A UUID can exist in two providers. Require authorized provider binding.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.2 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "providers",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "7ddbe6ce68f9500f161f82966b753502170005ef0f72f48d1d94f69a0b97d676",
    "observed": "The runtime snapshot omitted agent_display_name.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/mapred.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "providers",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "7ddbe6ce68f9500f161f82966b753502170005ef0f72f48d1d94f69a0b97d676",
    "observed": "A custom profile lost its agent type in the session DTO. The host now falls back to the captured agent name. Scoped requests selected Claude, OpenCode and Codex. Unknown types made zero reader calls. The packaged reader rejected ambiguous Claude files and returned only the requested OpenCode rows. The live Codex browser tests used synthetic local rollouts with history off.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/mapred.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/mapgreen.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/probes.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/mapred.log": "1b20563808d0d915de6538e1c2fd4824726e297313488b66d54b276873862d08",
      "~/.cache/kdev-control/runs/session-recovery-20261222/mapgreen.log": "4c7a78373928c87403dccdf4f6ae9eb82324af9b2be714614b1f827430fc96a1",
      "~/.cache/kdev-control/runs/session-recovery-20261222/probes.log": "1edb1c0d1ce08ab13de9a74f0eebe450372969a09efe7f40da140eaf3b1aca41",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log": "d618bf017db83a4aa664036b9efa60990fc32a6dcddefbf80dc0672b514b6613"
    },
    "resolution": "Use the captured agent_name fallback."
  }
]
```
