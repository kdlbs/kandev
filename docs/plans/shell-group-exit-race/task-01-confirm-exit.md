---
id: "01-confirm-exit"
specification_version: 1
title: "Confirm group exit after a signal error"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
---

# Task 01: Confirm group exit after a signal error

## Summary

Let shell and owned interactive process cleanup succeed when a group signal fails but the group exits within the existing grace. Keep failing when the group remains.

## In scope

- `Session.cleanupShellProcessGroup` and its callers' existing error handling.
- The owned-group kill at the end of `InteractiveRunner` stop.

## Out of scope

- Agent process manager, orchestrator, WebSocket and UI changes.
- Any force-delete path for live or unknown work.

## Acceptance

- A signal error followed by confirmed group absence returns success from one stop.
- A group still present at the deadline returns an error that retains the signal cause.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/shell/session.go",
    "apps/backend/internal/agentctl/server/shell/session_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_runner.go"
  ],
  "scenarios": [
    {
      "id": "signal-error-absent",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1"],
      "owner": "01-confirm-exit",
      "setup": "Inject EPERM from the group kill and report the group absent on the following check",
      "action": "Stop once",
      "expected": "Stop succeeds without a second user action",
      "check": "SignalErrorRequiresGroupExit tests in the shell and process packages with race detector",
      "surfaces": []
    },
    {
      "id": "signal-error-present",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"],
      "owner": "01-confirm-exit",
      "setup": "Inject EPERM from the group kill and keep the group present",
      "action": "Stop until the bounded wait ends",
      "expected": "Stop fails and errors.Is still finds EPERM",
      "check": "SignalErrorRequiresGroupExit tests in the shell and process packages with race detector",
      "surfaces": []
    },
    {
      "id": "native-stop-loop",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1"],
      "owner": "01-confirm-exit",
      "setup": "On macOS, use a temporary test that starts 40 default shells and waits 300 ms before each stop",
      "action": "Stop each shell once and count failures, then remove the temporary test",
      "expected": "No stop fails; the uncorrected baseline was 14 of 40",
      "check": "Temporary native shell stop loop, with the recorded failure count",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Confirm that the new tests fail before the correction. The highest-risk failure is hiding live work; `signal-error-present` guards it.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/shell -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process -run 'Test(Interactive|SessionShutdown|WaitForProcessExit)' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/shell/session.go`
- `apps/backend/internal/agentctl/server/shell/session_test.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go`
- `apps/backend/internal/agentctl/server/process/interactive_runner.go`

## Dependencies

None.

## Risks

- The interactive runner has no group injection hooks. Add only the seam its regression needs, matching the shell and process manager pattern.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/session-shutdown-recovery.md) and [design](../../specs/tasks/system-design/session-shutdown-recovery.md), "Bounded cleanup".
- `TestSessionStopRetriesFailedProcessGroupReap` as the shell fixture pattern.

## Results

```json
[
  {
    "id": "signal-error-absent",
    "attempt": 1,
    "revision": "be638727ba72-dirty",
    "digest": "d8853fd2ece4aafdf6f3570a2d017127fafc9dc32811e64380d173813be3828a",
    "observed": "With EPERM injected and the group absent, one stop succeeded in both packages under the race detector. Both cases failed before the correction.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests.log": "be9e6ab683f6ffdac54e13d722fbddf5613ab87c70b24b9d654821c53a7e482b",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests.log": "555d412a1d27c5900bc91fc7c76628c055433a39ebb56eb4787fa34fc33ff9ea"
    },
    "verdict": "pass"
  },
  {
    "id": "signal-error-present",
    "attempt": 1,
    "revision": "be638727ba72-dirty",
    "digest": "d8853fd2ece4aafdf6f3570a2d017127fafc9dc32811e64380d173813be3828a",
    "observed": "With EPERM injected and the group still present, stop failed in both packages and errors.Is found EPERM.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests.log": "be9e6ab683f6ffdac54e13d722fbddf5613ab87c70b24b9d654821c53a7e482b",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests.log": "555d412a1d27c5900bc91fc7c76628c055433a39ebb56eb4787fa34fc33ff9ea"
    },
    "verdict": "pass"
  },
  {
    "id": "native-stop-loop",
    "attempt": 1,
    "revision": "be638727ba72-dirty",
    "digest": "d8853fd2ece4aafdf6f3570a2d017127fafc9dc32811e64380d173813be3828a",
    "observed": "40 default macOS shells stopped once each: 0 failures with 29 EPERM results. The temporary test was removed.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop.log": "87c89181a4a9d12418de074435a2ecb2111e29f1818dcee37a720b8b72a4b14b"
    },
    "verdict": "pass"
  }
]
```
