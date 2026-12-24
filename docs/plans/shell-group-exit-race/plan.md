---
created: 2026-12-24
status: completed
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
legacy_specs: []
---

# Implementation Plan: Shell group exit race

## Overview

Deleting a session on macOS fails with "Could not confirm shutdown." although its agent and shell have exited. Treat a process-group signal error as inconclusive and wait briefly for the group to disappear.

This is an implementation defect against AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1. The requirement does not change. The system design gains the missing signal-error rule.

## Root cause

`Session.cleanupShellProcessGroup` in `apps/backend/internal/agentctl/server/shell/session.go` sends SIGKILL to the shell's process group after the leader exits. Shell prompt helpers such as `starship`, `mise` and `atuin` can still be exiting in that group. macOS then returns EPERM instead of success or ESRCH. The function returns that error at once and never reaches its existing two-second absence check.

The error propagates through `Manager.stopShellAndProcesses`, instance deletion (HTTP 500), `StopAgentWithReason` and `quiesceSessionExecutionBeforeDeletion`. The orchestrator maps it to `SESSION_SHUTDOWN_UNCONFIRMED` and keeps the session.

Linux is unaffected: signaling such a group succeeds, and the liveness probe ignores zombies.

### Evidence

- Host logs for the reported session, 2026-12-24T14:18:14.826Z to 14:18:15.084Z: shell group cleanup failed within 1 ms, the agent then stopped gracefully, and the delete failed with `operation not permitted`.
- Retained host logs: all 4 failed `session.delete` requests carry the same error. The shell reap failure was logged 31 times.
- Temporary macOS test with real shells stopped after 300 ms: 14 of 40 stops failed, all with EPERM. All 14 succeeded on a later retry.
- Observed leftover groups disappeared within 1.4 ms.
- With the proposed correction: 0 of 40 stops failed, although EPERM occurred 20 times.

## Scope

### In scope

- Embedded and terminal shell group cleanup.
- The matching early return in `InteractiveRunner` for processes that own their group. This one was found by code inspection and has not been observed failing.
- Add the PR-specific release note for this user-visible fix.

### Out of scope

- Force-deleting a session while work is confirmed live or its state is unknown. AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4 requires retention.
- UI, protocol, persistence and retry changes.
- Publication is deferred to the assigned PR step.

## Technical approach

- In `cleanupShellProcessGroup`, keep the kill error instead of returning it, then run the existing `waitGroupExitFn` or polling wait. Return nil on absence. On timeout, join the kill error with the existing "remains alive" error.
- In `interactive_lifecycle.go`, after a kill error other than a missing group, call the existing `waitForProcessGroupExit` bounded by `processGroupTerminateGrace` and the caller context when the platform can verify absence. Preserve the error when it cannot.
- Unix and Linux support group-exit probes; Windows does not, so failed `taskkill` requests remain errors.
- Add `.changelog/pr-6171.json` and validate its summary against the PR base and head.

This reuses the current waits and probes. It needs no platform branch, new configuration or retry layer. Ignoring EPERM outright would be shorter but could hide live work.

## Tests

- .1 and .4 in `apps/backend/internal/agentctl/server/shell/session_test.go` `TestSessionStopSignalErrorRequiresGroupExit`: the signal fails with EPERM; the group is then absent or remains.
- .1 and .4 in `apps/backend/internal/agentctl/server/process/interactive_lifecycle_test.go` `TestInteractiveStopSignalErrorRequiresGroupExit` and `TestInteractiveStopSignalErrorWithoutGroupProbeIsPreserved`: confirm absence on Unix; preserve the error when a platform cannot verify it.
- Validate the PR-specific release note with `node scripts/release/pr-changelog.mjs validate`.

## E2E tests

No new browser flow. `apps/web/e2e/tests/task/session-shutdown.spec.ts` already covers real deletion and the failure states. The race needs macOS process semantics, so Linux browser CI cannot reproduce it.

## Work orders

- [x] [Task 01: Confirm group exit after a signal error](task-01-confirm-exit.md)

## Verification results

Completed on macOS. Logs are under `~/.cache/kdev-control/runs/shell-group-exit-race/`.

- Before the correction, the "group exits" case of both new tests failed with `operation not permitted`.
- `go test -race` passed for the full shell package and for the listed process tests.
- Native stop loop: 0 of 40 stops failed while EPERM occurred 21 times. The temporary test was removed.
- Windows keeps failed `taskkill` errors when group absence cannot be verified; the no-probe regression passed, and `GOOS=windows go vet` passed for both packages.

## Risks

- A process that cannot be signaled now takes up to two seconds to report failure. It still fails.
- Windows cannot verify descendant absence after a `taskkill` error; preserve the error and fail closed.
- Unit tests inject EPERM because the native race is timing dependent; the temporary macOS stop loop passed with 0 failures in 40 attempts.
