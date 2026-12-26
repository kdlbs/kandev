---
id: "02-idle-reclaim"
specification_version: 1
title: "Settle work after verified idle release"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.1
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Settle work after verified idle release

## Summary

[#6204](https://github.com/kdlbs/kandev/issues/6204) · [AC-AGENTS-BACKGROUND-WORK-010.1](../../specs/agents/requirements/background-work.md)

When cleanup returns (false, nil), releaseIdleRuntime repairs a dead row and returns before noteIdleRuntimeReleased. The tracked branch reaches settlement.

## In scope

In reconcile_liveness.go expose an applied boolean from the existing repair logic while preserving the error-only wrapper for other callers. Only a committed RepairExecutorRunningDeadIfCurrent qualifies for the skipped-cleanup path. Keep missing, rotated and pending recovery outcomes distinct from success. Reuse noteIdleRuntimeReleased under the held lock and retain the final process probe and tracked path.

On a partial release, retry settlement from the reaper for the same stopped execution. A replaced execution invalidates the retry.

## Out of scope

Other transports, UI changes, historical repair and changes to session admission.

## Acceptance

- For verified release read back stopped, cleared PID, retained token and both jobs ended with unknown outcome. Observe one publication per changed job. Repeat reclaim without duplicate effects. Preserve completed history and never settle successor or uncertain work.
- Demonstrate the original failure with `TestIdleReclaimSettlesOpenBackgroundWork` before the correction and retain passing control cases.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/reconcile_liveness.go",
    "apps/backend/internal/orchestrator/idle_session_reaper.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/task/repository/sqlite/background_work_settlement.go",
    "apps/backend/internal/orchestrator/background_work_settlement_paths_test.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/reclaim_lifecycle_test.go",
    "apps/backend/internal/task/repository/sqlite/executor.go"
  ],
  "scenarios": [
    {
      "id": "idle-reclaim",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-010.1"
      ],
      "owner": "02-idle-reclaim",
      "setup": "Extend TestIdleReclaimSettlesOpenBackgroundWork with a waiting session, resume token, real task repository, two open jobs and one finished job. Stub cleanup tracking and independent row liveness.",
      "action": "Reclaim with tracked and untracked dead owners. Repeat after rotating the execution or touching its timestamp during cleanup. Cover live, unknown, pending remote recovery, repair failure and probe error.",
      "expected": "For verified release read back stopped, cleared PID, retained token and both jobs ended with unknown outcome. Observe one publication per changed job. Repeat reclaim without duplicate effects. Preserve completed history and never settle successor or uncertain work.",
      "check": "(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestIdleReaperRetriesBackgroundSettlement|TestIdleReclaimSettlesOpenBackgroundWork|TestReclaimIdleSessionRefusesLiveRuntime|TestReclaimIdleSessionFailsClosedOnLivenessProbeError)$' ./internal/orchestrator)",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Run from the repository root. Save the failing and passing verbose test output
and verify the named cases actually ran. Record the scenario assertions in Results.
This check covers the backend boundary without layout changes.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestIdleReaperRetriesBackgroundSettlement|TestIdleReclaimSettlesOpenBackgroundWork|TestReclaimIdleSessionRefusesLiveRuntime|TestReclaimIdleSessionFailsClosedOnLivenessProbeError)$' ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/reconcile_liveness.go`
- `apps/backend/internal/orchestrator/background_work_settlement_paths_test.go`

## Dependencies

None. Use local Go fixtures without provider credentials.

## Risks

A nil repair error can mean a skipped compare-and-set. Treating that as release can close work owned by a successor.

## Results

```json
[
  {
    "id": "idle-reclaim",
    "attempt": 1,
    "revision": "7a331d2f9594 + local changes",
    "digest": "159d5991d65d4b1df1fcc565de1f17939dc9c17999bcb718a0d1178a2085e408",
    "observed": "The untracked dead case initially left both jobs running. Both release paths now stop the row, retain resume data and emit one update per open job across repeated reclaim. Completed history survives. Rotation, timestamp change, recovery, repair failure and uncertain or live owners preserve work. Verification command above and git diff --check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/red",
      "~/.cache/kdev-control/runs/eab79eba/02"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/red": "ea7b5dae588f87e5b16005c93f993bf95f00100410e4a73ae236d8d1b340fed1",
      "~/.cache/kdev-control/runs/eab79eba/02": "4f4a5b7ea24e825e26f26177736774aac02d1af22071a3599a777a183aa61cd3"
    },
    "verdict": "pass"
  },
  {
    "id": "idle-reclaim",
    "attempt": 2,
    "revision": "581a3e177add + fixup changes",
    "digest": "fcf8291225ac033fa75adb0eb38c6b35633a3e5483e2d8325e6069dc1abc071a",
    "observed": "The retry regression initially left the stopped owner’s job running. After the fix, the reaper settled a job after the transaction recovered and published exactly once. A successor with a different execution ID kept its job open. The original idle-reclaim cases also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/eab79eba/fixup-02",
      "~/.cache/kdev-control/runs/eab79eba/fixup-red"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/eab79eba/fixup-02": "085a4b76aaefd0118b14a2bc73238dcfa36c7f9b06ba6b02d3c84e9964a97c90",
      "~/.cache/kdev-control/runs/eab79eba/fixup-red": "0ffca832ad42124f0a15a1ea6b6633ae0cde96ef69272a3bcd58b92874ca644f"
    },
    "verdict": "pass",
    "resolution": "Rechecked against current main with the idle settlement retry."
  }
]
```
