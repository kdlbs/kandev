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
- A group still present at the deadline returns an error that retains the signal cause.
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
- `.changelog/pr-6171.json`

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
    "revision": "e28ea53443b4-dirty",
    "digest": "3678ff15703891b0a6c951d990349b6cce99dc3797a3309ae707c706aa118849",
    "observed": "TestSessionStopSignalErrorRequiresGroupExit passed in both packages under -race: after EPERM, confirmed group absence lets one stop succeed.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-pr6171.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-pr6171.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-pr6171.log": "9a64a425336f4cd2ccf95a120c069162aba40b12a698af28388a71c9ca71bbc1",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-pr6171.log": "917f86fe79725f0ea810b0b5c5f51f182a7542e81c5fede3c7bf30b4e86d829f"
    },
    "verdict": "pass"
  },
  {
    "id": "signal-error-present",
    "attempt": 1,
    "revision": "e28ea53443b4-dirty",
    "digest": "3678ff15703891b0a6c951d990349b6cce99dc3797a3309ae707c706aa118849",
    "observed": "Both tests kept EPERM when the process group remained live; errors.Is retained the original signal cause.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-pr6171.log",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-pr6171.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/shell-tests-pr6171.log": "9a64a425336f4cd2ccf95a120c069162aba40b12a698af28388a71c9ca71bbc1",
      "~/.cache/kdev-control/runs/shell-group-exit-race/process-tests-pr6171.log": "917f86fe79725f0ea810b0b5c5f51f182a7542e81c5fede3c7bf30b4e86d829f"
    },
    "verdict": "pass"
  },
  {
    "id": "native-stop-loop",
    "attempt": 1,
    "revision": "e28ea53443b4-dirty",
    "digest": "3678ff15703891b0a6c951d990349b6cce99dc3797a3309ae707c706aa118849",
    "observed": "40 default macOS shells stopped once each: 0 failures with 26 EPERM results. The temporary test was removed.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop-pr6171.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/native-loop-pr6171.log": "fa6a12a8783afbe3bbf4d9a7f4b3cd69c707497ced5b518dde90baed44302da1"
    },
    "verdict": "pass"
  },
  {
    "id": "release-highlight",
    "attempt": 1,
    "revision": "e28ea53443b4-dirty",
    "digest": "3678ff15703891b0a6c951d990349b6cce99dc3797a3309ae707c706aa118849",
    "observed": "PR 6171 release note passed schema and provenance validation against base be638727ba725440400ce9ee274c7046d9f3c379 and head e28ea53443b4530a712f0beb72272c1b7d9d3403.",
    "evidence": [
      "~/.cache/kdev-control/runs/shell-group-exit-race/pr-changelog-6171.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/shell-group-exit-race/pr-changelog-6171.log": "8e836d6d0daca140b219b734999ec31d0fa5eba8df9e62a49539a514e3516546"
    },
    "verdict": "pass"
  }
]
```
