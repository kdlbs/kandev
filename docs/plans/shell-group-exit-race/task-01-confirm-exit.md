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
- Add and validate the PR-specific release note.

## Out of scope

- Agent process manager, orchestrator, WebSocket and UI changes.
- Any force-delete path for live or unknown work.

## Acceptance

- A signal error followed by confirmed group absence returns success from one stop.
- A group still present or a platform without a reliable group probe returns an error that retains the signal cause.
- The PR release note describes the macOS fix and retained live-work guard.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6171.json",
    "apps/backend/internal/agentctl/server/shell/session.go",
    "apps/backend/internal/agentctl/server/shell/session_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle.go",
    "apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go",
    "apps/backend/internal/agentctl/server/process/interactive_runner.go",
    "apps/backend/internal/agentctl/server/process/procattr_linux.go",
    "apps/backend/internal/agentctl/server/process/procattr_unix.go",
    "apps/backend/internal/agentctl/server/process/procattr_windows.go"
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
      "setup": "Inject EPERM with the group live, then simulate a platform without a reliable group probe",
      "action": "Stop until the bounded wait ends",
      "expected": "Stop fails and errors.Is still finds EPERM for live and unverified groups",
      "check": "TestInteractiveStopSignalErrorWithoutGroupProbeIsPreserved plus shell and process signal-error tests with race detector",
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
    },
    {
      "id": "release-highlight",
      "ac": ["AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1"],
      "owner": "01-confirm-exit",
      "setup": "Add the schema-v2 release note for PR 6171",
      "action": "Validate the note against the PR base and head",
      "expected": "The PR-specific note passes schema and provenance checks",
      "check": "node scripts/release/pr-changelog.mjs validate 6171 be638727ba725440400ce9ee274c7046d9f3c379 HEAD",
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
(cd apps/backend && GOOS=windows go vet -tags fts5 ./internal/agentctl/server/shell ./internal/agentctl/server/process)
node scripts/release/pr-changelog.mjs validate 6171 be638727ba725440400ce9ee274c7046d9f3c379 HEAD
```

## Files likely touched

- `apps/backend/internal/agentctl/server/shell/session.go`
- `apps/backend/internal/agentctl/server/shell/session_test.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle.go`
- `apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go`
- `apps/backend/internal/agentctl/server/process/interactive_runner.go`
- `apps/backend/internal/agentctl/server/process/procattr_linux.go`
- `apps/backend/internal/agentctl/server/process/procattr_unix.go`
- `apps/backend/internal/agentctl/server/process/procattr_windows.go`
- `.changelog/pr-6171.json`

## Dependencies

None.

## Risks

- Windows cannot probe process-tree absence after `taskkill` fails; preserve the error and fail closed.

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
    "revision": "1cdbfd52af22-dirty",
    "digest": "27c9f8f7067a5b8c8d32af92b7871702650c6b54ead300dd2b614c604c3b4729",
    "observed": "The shell and interactive tests passed under -race: after EPERM, a stop succeeds once group absence is confirmed.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-final.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-final.log": "34f29bc1e8b76ffd71adcd59bf1217594417487155b17c8140e9e84af53c9c87",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-final.log": "6fa5db1008ae4d590ddd162b869354e33dcb246d442525f2b6486a3dd0a740c5"
    },
    "verdict": "pass"
  },
  {
    "id": "signal-error-present",
    "attempt": 1,
    "revision": "1cdbfd52af22-dirty",
    "digest": "27c9f8f7067a5b8c8d32af92b7871702650c6b54ead300dd2b614c604c3b4729",
    "observed": "The live-group case and unverified-probe case preserve EPERM. The new test was red before the guard; after it, the wait probe is not called when unsupported. Windows vet and process-test compilation pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-final.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-final.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/windows-guard-red.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/windows-vet-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-final.log": "34f29bc1e8b76ffd71adcd59bf1217594417487155b17c8140e9e84af53c9c87",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-final.log": "6fa5db1008ae4d590ddd162b869354e33dcb246d442525f2b6486a3dd0a740c5",
      "~/.cache/kdev-control/runs/shell-group-exit-race/windows-guard-red.log": "470c17e3ed868344fa31df57943bbedaa5932594b9280e3d8da0f0a32f29fed2",
      "~/.cache/kdev-control/runs/shell-group-exit-race/windows-vet-final.log": "14fa1b9afb36f37f208f334ef2e7a7846ed95f063e8e89d3e1eac6a903ad3053"
    },
    "verdict": "pass"
  },
  {
    "id": "native-stop-loop",
    "attempt": 1,
    "revision": "1cdbfd52af22-dirty",
    "digest": "27c9f8f7067a5b8c8d32af92b7871702650c6b54ead300dd2b614c604c3b4729",
    "observed": "40 default macOS shells stopped once each: 0 failures with 21 EPERM results. The temporary test was removed.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop-final.log": "807a7ad794eddf45801f2a9feba5d61f0d8eb2860881a0c86a941158bb3ac045"
    },
    "verdict": "pass"
  },
  {
    "id": "release-highlight",
    "attempt": 1,
    "revision": "1cdbfd52af22-dirty",
    "digest": "27c9f8f7067a5b8c8d32af92b7871702650c6b54ead300dd2b614c604c3b4729",
    "observed": "PR 6171 release note passed schema and provenance validation against base be638727ba725440400ce9ee274c7046d9f3c379 and head 1cdbfd52af2278da79c3d52d1d465111ac1799c2.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/pr-changelog-6171-final.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/pr-changelog-6171-final.log": "bd47a03a7ca78d888b070c4cf8a27b60e77c01f04896c630a53aea5a2e2ccf79"
    },
    "verdict": "pass"
  }
]
```
