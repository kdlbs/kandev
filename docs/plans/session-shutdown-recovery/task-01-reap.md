---
id: "01-reap"
specification_version: 1
title: "Wait for local process cleanup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-SHUTDOWN-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/session-shutdown-recovery.md
acceptance_criteria:
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1
  - AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
---

# Task 01: Wait for local process cleanup

## Summary

Extend the missing-group branch of waitForProcessExit using the existing manager completion channel and two-second grace. Bound all rechecks together and retain private owners on failure.

## In scope

Use one deadline for delayed drain and backoff. Preserve cancellation cleanup, auxiliary failures and mainReapPending. Exercise late teardown under the manager lock.

## Out of scope

Provider RPC retries and session persistence.

## Acceptance

- A delayed drain can succeed within the shared budget without resending signals.
- Cancellation and unresolved work preserve cleanup responsibility.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_killgroup_test.go"
  ],
  "scenarios": [
    {
      "id": "late-drain",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1"
      ],
      "owner": "01-reap",
      "setup": "Inject a missing process group and delay exit worker completion past the first check",
      "action": "Stop once, release the worker within grace and repeat with immediate completion",
      "expected": "Both complete without repeat signals or unnecessary waits",
      "check": "TestWaitForProcessExit_MissingGroupLateDrain with race detector and observed ownership assertions",
      "surfaces": []
    },
    {
      "id": "unresolved",
      "ac": [
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.1",
        "AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4"
      ],
      "owner": "01-reap",
      "setup": "Hold workers or descendants live and inject auxiliary errors separately",
      "action": "Expire grace or cancel, then release work and retry",
      "expected": "Bounded failure preserves cleanup ownership until verified release, without a stale group kill",
      "check": "TestSessionShutdownPendingCleanup with race detector and observed ownership assertions",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. The scenarios above specify the setup, action, check and observable outcome for each criterion. A stale PID may be reused. Prove no repeat signal after confirmed disappearance. Nonvisual boundary. Retain the focused test output, observed ordering and cleanup state.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process -run 'Test(WaitForProcessExit|Stop_|SessionShutdown)' -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/manager_killgroup_test.go`

## Dependencies

None

## Risks

A stale PID may be reused. Prove no repeat signal after confirmed disappearance.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/session-shutdown-recovery.md) and [design](../../specs/tasks/system-design/session-shutdown-recovery.md). Extend the listed fixtures and existing regression cases first. Update scenario inputs to match actual changes before recording evidence.

## Results

```json
[
  {
    "id": "late-drain",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "558f1d63ef5c4255a9c6bcd3ecd3df783e5bebc15330da641b281fb656ac3343",
    "observed": "TestWaitForProcessExit_MissingGroupLateDrain passed both subtests under -race: delayed worker completion was observed while pending, stop waited without returning early, released worker completed in under 1s without sleeping the remaining grace, termination count stayed 1 with no repeat signal, status was Stopped and mainReapPending false; immediate completion returned in under 500ms with termination count 0 and status Stopped.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "fdd2ae980410a4a6bd3de88495711f751f30f0e65a24652ae50a52feb835a987",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "400bfe377058ebe5699ef61617248d8d7f51f57c4a9765de36fc59563d9b3566"
    },
    "verdict": "pass"
  },
  {
    "id": "unresolved",
    "attempt": 1,
    "revision": "be4b7e352d4f-dirty",
    "digest": "558f1d63ef5c4255a9c6bcd3ecd3df783e5bebc15330da641b281fb656ac3343",
    "observed": "TestSessionShutdownPendingCleanup passed all three subtests under -race: held worker, live descendant and auxiliary error cases expired the bounded context with preserved errors, mainReapPending true, private owners retained, and termination count 1; releasing work made retry succeed with owners closable and still termination count 1, showing no stale group signal.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "fdd2ae980410a4a6bd3de88495711f751f30f0e65a24652ae50a52feb835a987",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "400bfe377058ebe5699ef61617248d8d7f51f57c4a9765de36fc59563d9b3566"
    },
    "verdict": "pass"
  },
  {
    "id": "late-drain",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "ce32e2876d1907ccd324fc9181433668f9820bff720444b5e28b1e1fffcb62be",
    "observed": "Re-ran TestWaitForProcessExit_MissingGroupLateDrain under -race after the linked design clarification (process behavior unchanged): delayed worker completion was observed pending, stop waited without early return, release completed in under 1s without sleeping the remaining grace, termination count stayed 1 with no repeat signal, status Stopped and mainReapPending false; immediate completion returned under 500ms with 0 terminations and Stopped.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "4d027e258fc1a0e2e829a7c2e74b4b7c2f9afec7815289dac03737ad176ecf8f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "667e9f3c5dfc77e00f7a45f1655568adc0f6c5584faf7f7e348650567281900a"
    },
    "verdict": "pass",
    "resolution": "Review round refreshed evidence against the updated linked system design and reran the race suite; no Task 01 code change was required and both scenarios pass."
  },
  {
    "id": "unresolved",
    "attempt": 2,
    "revision": "be4b7e352d4f-dirty",
    "digest": "ce32e2876d1907ccd324fc9181433668f9820bff720444b5e28b1e1fffcb62be",
    "observed": "Re-ran TestSessionShutdownPendingCleanup under -race: held worker, live descendant and auxiliary error cases expired the bounded context with preserved errors, mainReapPending true, private owners retained, and termination count 1; releasing work made retry succeed with owners closable and still termination count 1, proving no stale group signal.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "4d027e258fc1a0e2e829a7c2e74b4b7c2f9afec7815289dac03737ad176ecf8f",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "667e9f3c5dfc77e00f7a45f1655568adc0f6c5584faf7f7e348650567281900a"
    },
    "verdict": "pass",
    "resolution": "Review round refreshed evidence against the updated linked system design and reran the race suite; no Task 01 code change was required and both scenarios pass."
  },
  {
    "id": "late-drain",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "422bdce20a63ec940baa2be2ab4c72af31c0f1b3937d66e52be8293124456b02",
    "observed": "Refreshed race run passed TestWaitForProcessExit_MissingGroupLateDrain: delayed worker completion stayed pending without early return, completed in under 1s without sleeping the remaining grace, termination count stayed 1 with no repeat signal, status Stopped and mainReapPending false; immediate completion returned under 500ms with 0 terminations and Stopped. Backend process behavior unchanged this recheck.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "c88fb8365e66cd0209ddd3e722892741cab09fa1978eca634c21375af8176baf",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "e98c50c0c8cff4af177c953e50c0813a3d12a1a2d136ac3b60e6742a526dc66e"
    },
    "verdict": "pass",
    "resolution": "Second review recheck updated linked design wording and refreshed race evidence; no Task 01 code change was required."
  },
  {
    "id": "unresolved",
    "attempt": 3,
    "revision": "be4b7e352d4f-dirty",
    "digest": "422bdce20a63ec940baa2be2ab4c72af31c0f1b3937d66e52be8293124456b02",
    "observed": "Refreshed race run passed TestSessionShutdownPendingCleanup: held worker, live descendant and auxiliary error cases expired boundedly with preserved errors, mainReapPending true, retained private owners and termination count 1; verified release succeeded on retry with owners closable and still 1 termination. Backend process behavior unchanged this recheck.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "c88fb8365e66cd0209ddd3e722892741cab09fa1978eca634c21375af8176baf",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "e98c50c0c8cff4af177c953e50c0813a3d12a1a2d136ac3b60e6742a526dc66e"
    },
    "verdict": "pass",
    "resolution": "Second review recheck updated linked design wording and refreshed race evidence; no Task 01 code change was required."
  },
  {
    "id": "late-drain",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "1c93a7942f36e688c1ecc7a90966b71c25bdca98cf78da7d0c28133d1465640e",
    "observed": "Refreshed race run passed TestWaitForProcessExit_MissingGroupLateDrain: delayed completion stayed pending without early return, completed within grace without repeat signal, termination count stayed 1, status Stopped and mainReapPending false; immediate completion returned under 500ms with 0 terminations. Backend unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "6b6e93008890f9595d96da1f6eb1f6a55aa102cf6402a9846e598e0d5a4e9e0c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "a3aa4cba59f226de5ea9e452668158dcfc401f7b94232d072f2f5773281d1935"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck clarified checking-status menu Refresh in linked design and refreshed race evidence; no Task 01 code change was required."
  },
  {
    "id": "unresolved",
    "attempt": 4,
    "revision": "be4b7e352d4f-dirty",
    "digest": "1c93a7942f36e688c1ecc7a90966b71c25bdca98cf78da7d0c28133d1465640e",
    "observed": "Refreshed race run passed TestSessionShutdownPendingCleanup: held worker, live descendant and auxiliary errors expired boundedly with preserved errors, mainReapPending true, retained private owners and termination count 1; release made retry succeed with owners closable and still 1 termination. Backend unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "6b6e93008890f9595d96da1f6eb1f6a55aa102cf6402a9846e598e0d5a4e9e0c",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "a3aa4cba59f226de5ea9e452668158dcfc401f7b94232d072f2f5773281d1935"
    },
    "verdict": "pass",
    "resolution": "Fourth review recheck clarified checking-status menu Refresh in linked design and refreshed race evidence; no Task 01 code change was required."
  },
  {
    "id": "late-drain",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "1c93a7942f36e688c1ecc7a90966b71c25bdca98cf78da7d0c28133d1465640e",
    "observed": "Refreshed race run on rebased delivery checkout passed TestWaitForProcessExit_MissingGroupLateDrain: delayed worker completion stayed pending without early return, completed within grace without repeat signal, termination count stayed 1, status Stopped and mainReapPending false; immediate completion returned under 500ms with 0 terminations. Backend process code unchanged since review.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "b63d6a5ae14982a64f0a492883554a38adac2a0535672c01e114ece2f638f7ca",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "81c847961741e8baa9fcfd7497844f39e7ad390cac507752c7beea467b10d9a9"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase onto current main and hook-driven non-behavioral refactors; evidence rerun and hashes refreshed."
  },
  {
    "id": "unresolved",
    "attempt": 5,
    "revision": "1effb629207a",
    "digest": "1c93a7942f36e688c1ecc7a90966b71c25bdca98cf78da7d0c28133d1465640e",
    "observed": "Refreshed race run on rebased delivery checkout passed TestSessionShutdownPendingCleanup: held worker, live descendant and auxiliary errors expired boundedly with preserved errors, mainReapPending true, retained private owners and termination count 1; release made retry succeed with owners closable and still 1 termination. Backend process code unchanged since review.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-process-tests.log": "b63d6a5ae14982a64f0a492883554a38adac2a0535672c01e114ece2f638f7ca",
      "~/.cache/kdev-control/runs/session-shutdown-recovery/task-01-observed.md": "81c847961741e8baa9fcfd7497844f39e7ad390cac507752c7beea467b10d9a9"
    },
    "verdict": "pass",
    "resolution": "Delivery refresh after rebase onto current main and hook-driven non-behavioral refactors; evidence rerun and hashes refreshed."
  }
]
```
