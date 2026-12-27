---
id: "01-stop-cause"
specification_version: 1
title: "Identify low-disk stops"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1
system_design:
  - ../../specs/platform/system-design/delivery-storage-auto-resume.md
---

# Task 01: Identify low-disk stops

## Summary

Attach the disk cause to the real terminal of a turn stopped by the disk guard.

## In scope

- Capture the cause per submission and attach it on normal and drain paths.

## Out of scope

- Backend resume, thresholds, and cancellation timing.

## Acceptance

- Physical guard, `ENOSPC`, and `EDQUOT` stops carry their typed reason on exactly one terminal.
- User cancellations, logical limits, and successor turns carry no disk cause.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/journal/pressure.go","apps/backend/internal/agentctl/server/process/delivery_pressure.go","apps/backend/internal/agentctl/server/process/delivery_failure.go","apps/backend/internal/agentctl/server/process/offline_budget.go","apps/backend/internal/agentctl/server/process/manager.go","apps/backend/internal/agentctl/server/process/delivery_pressure_cause_test.go"],"scenarios":[{"id":"guard-cause","ac":["AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1"],"owner":"01-stop-cause","setup":"journal with injected physical capacity guard and an accepted active submission","action":"cancel the turn and commit its actual terminal through normal and drain paths","expected":"one terminal carries the captured disk_space_low evidence for that submission","check":"TestLowDiskStopCauseGuard|TestLowDiskStopCauseTerminalPaths","surfaces":[]},{"id":"no-false-cause","ac":["AC-PLATFORM-DELIVERY-STORAGE-DIAGNOSTICS-005.1"],"owner":"01-stop-cause","setup":"logical limit, user cancellation, successor turn, ENOSPC and EDQUOT cases","action":"settle each terminal","expected":"logical pressure and user cancellation carry no low-disk cause; a successor stays unlabelled; filesystem and quota failures keep their typed reasons","check":"TestLowDiskStopCauseExclusions|TestLowDiskStopCauseStorageErrors|TestLowDiskStopCauseRetainsActualAppendError","surfaces":[]}]}
```

## Verification

Run from the repository root. Use injected readings and never fill a real disk.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/journal/pressure.go`
- `apps/backend/internal/agentctl/server/process/delivery_pressure.go`
- `apps/backend/internal/agentctl/server/process/delivery_failure.go`
- `apps/backend/internal/agentctl/server/process/offline_budget.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/delivery_pressure_cause_test.go`

## Dependencies

None.

## Risks

- A late cancellation must not label a successor turn.

## Parallelism

`sequential`

## Inputs

- [Automatic resume design](../../specs/platform/system-design/delivery-storage-auto-resume.md).

## Resume

```json
{
  "code_complete": true,
  "progress": "Typed low-disk stop causes and exclusion regressions are implemented. The previous focused race receipt is stale because Task 02 changed manager.go for the E2E capacity fixture.",
  "files": "See declared inputs, especially process/delivery_pressure.go, process/manager.go, process/offline_budget.go, and process/delivery_pressure_cause_test.go.",
  "evidence": "The earlier focused race suite passed on its recorded digest. Current local formatting and diff checks pass; the race suite was not rerun in this 8 GB VM.",
  "remaining": "Current-digest process race coverage in CI.",
  "next": "Run the exact Verification command in CI, append current-digest evidence, then mark Task 01 done and check its plan item."
}
```

## Results

The exact focused race suite passed on the earlier work-order input digest.
Task 02 changed `manager.go` to add the E2E-only capacity reader, which makes
that receipt stale for the current package inputs. The suite is deferred to CI
because this VM has 8 GB RAM; keep this order in progress until CI reruns the
command below.

The initial TDD run failed with the expected missing terminal cause. After the
implementation, the exact focused command passed for both scenarios.

```json
[
  {
    "id": "guard-cause",
    "attempt": 1,
    "command": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure' -count=1)",
    "revision": "954139563 + dirty working tree",
    "digest": "88c0e11025ac68bc764132f9b9e6c277d2eb607b5a497c23d678ca86b0e1317c",
    "observed": "The physical guard cancelled the active submission. Normal and drained terminal commits each replayed exactly one terminal carrying the captured disk_space_low reason and one-byte availability.",
    "evidence": ["~/.cache/kdev-control/runs/low-disk-auto-resume.WwCeRE/task-01-focused.log"],
    "sha256": {"~/.cache/kdev-control/runs/low-disk-auto-resume.WwCeRE/task-01-focused.log": "71abbcfbe938483846c0feb07fcf7b07f8b577602010ba152d30880403963b83"},
    "verdict": "pass"
  },
  {
    "id": "no-false-cause",
    "attempt": 1,
    "command": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure' -count=1)",
    "revision": "954139563 + dirty working tree",
    "digest": "88c0e11025ac68bc764132f9b9e6c277d2eb607b5a497c23d678ca86b0e1317c",
    "observed": "Logical pressure and explicit user cancellation carried no low-disk cause, a successor terminal did not inherit its predecessor's cause, and ENOSPC and EDQUOT retained filesystem_full and disk_quota_exceeded.",
    "evidence": ["~/.cache/kdev-control/runs/low-disk-auto-resume.WwCeRE/task-01-focused.log"],
    "sha256": {"~/.cache/kdev-control/runs/low-disk-auto-resume.WwCeRE/task-01-focused.log": "71abbcfbe938483846c0feb07fcf7b07f8b577602010ba152d30880403963b83"},
    "verdict": "pass"
  },
  {
    "id": "guard-cause",
    "attempt": 2,
    "command": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure' -count=1)",
    "revision": "954139563 + dirty working tree",
    "digest": "a499f54430af2df54e49ccbeccad9256d2699d3253e374cd5319cc1d0fe1a5cf",
    "observed": "The finalized work-order manifest passed: normal and drained commits each replayed one terminal with captured disk_space_low evidence.",
    "evidence": ["~/.cache/kdev-control/runs/low-disk-auto-resume.W4g7PD/task-01-final.log"],
    "sha256": {"~/.cache/kdev-control/runs/low-disk-auto-resume.W4g7PD/task-01-final.log": "e94786358ec32d9a33243cfe80ec39e9c121ce207638b0c1f9eab21d35cca50e"},
    "verdict": "pass",
    "resolution": "Re-ran the work-order check after finalizing the package manifest; the earlier result became stale when the plan item text changed."
  },
  {
    "id": "no-false-cause",
    "attempt": 2,
    "command": "(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/process -run 'TestLowDiskStopCause|TestDeliveryPressure|TestDeliveryStorage|TestLatePressure' -count=1)",
    "revision": "954139563 + dirty working tree",
    "digest": "a499f54430af2df54e49ccbeccad9256d2699d3253e374cd5319cc1d0fe1a5cf",
    "observed": "The finalized work-order manifest passed: logical pressure and user cancellation stayed unqualified, successor turns stayed isolated, and ENOSPC and EDQUOT retained their typed causes.",
    "evidence": ["~/.cache/kdev-control/runs/low-disk-auto-resume.W4g7PD/task-01-final.log"],
    "sha256": {"~/.cache/kdev-control/runs/low-disk-auto-resume.W4g7PD/task-01-final.log": "e94786358ec32d9a33243cfe80ec39e9c121ce207638b0c1f9eab21d35cca50e"},
    "verdict": "pass",
    "resolution": "Re-ran the work-order check after finalizing the package manifest; the earlier result became stale when the plan item text changed."
  }
]
```
