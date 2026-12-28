---
id: "01-prompt-retry"
specification_version: 1
title: "Ask again and leave on Ctrl+C"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-002
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-002.7
  - AC-EXECUTORS-MACHINE-ENROLL-002.8
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 01: Ask again and leave on Ctrl+C

## Summary

Keep `agentctl connect` running after a rejected secret and ask for it again.
Let Ctrl+C end the helper at both prompts.

## In scope

- The secret and claim loop, both prompts, and terminal state in `connect.go`.
- The container journey and the public guide.

## Out of scope

- Server, bootstrap script, and dashboard changes.

## Acceptance

- A retry reuses the key, `claim_id`, and confirmation of the first attempt.
- Piped input still ends with status 1 after one rejection.
- Every exit from a prompt restores the terminal state.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/cmd/agentctl/connect.go",
  "apps/backend/cmd/agentctl/connect_test.go",
  "apps/backend/cmd/agentctl/connect_retry_test.go",
  "apps/backend/cmd/agentctl/connect_prompt_unix_test.go",
  "apps/web/e2e/tests/remote-machines/containers/bootstrap.spec.ts",
  "docs/public/remote-machines.md"
 ],
 "scenarios": [
  {
   "id": "retry-rejected-secret",
   "ac": ["AC-EXECUTORS-MACHINE-ENROLL-002.7"],
   "owner": "01-prompt-retry",
   "setup": "a real enrollment service and a terminal-style secret reader",
   "action": "enter a wrong secret, confirm, then enter the right one",
   "expected": "one confirmation, one fingerprint, one pending machine, and no exit between attempts; piped input exits 1 after the first rejection",
   "check": "TestConnectAsksAgainAfterRejection and TestConnectRejectedSecret",
   "surfaces": []
  },
  {
   "id": "retry-rate-limit",
   "ac": ["AC-EXECUTORS-MACHINE-ENROLL-002.7"],
   "owner": "01-prompt-retry",
   "setup": "a claim endpoint that answers 429 once",
   "action": "enter a secret twice",
   "expected": "the helper says to wait a minute, asks again, and submits the second secret",
   "check": "TestConnectAsksAgainAfterRateLimit",
   "surfaces": []
  },
  {
   "id": "interrupt-prompts",
   "ac": ["AC-EXECUTORS-MACHINE-ENROLL-002.8"],
   "owner": "01-prompt-retry",
   "setup": "the helper on a real PTY",
   "action": "press Ctrl+C at the first secret prompt, the confirmation, and the secret prompt after a rejection",
   "expected": "the helper exits at once, sends no further claim, and the PTY echoes input again",
   "check": "TestConnectInterruptAtPrompts",
   "surfaces": []
  },
  {
   "id": "container-retry",
   "ac": ["AC-EXECUTORS-MACHINE-ENROLL-002.7"],
   "owner": "01-prompt-retry",
   "setup": "a clean Linux container and an active link",
   "action": "run the copied command, type a wrong secret, then the right one, and approve",
   "expected": "one download message, one machine that comes online, neither secret in the output, and no leftover file",
   "check": "containers/bootstrap.spec.ts",
   "surfaces": []
  }
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./cmd/agentctl -run Connect -count=1)
make -C apps/backend build-mock-agent-linux build-agentctl-linux
(cd apps/web && pnpm e2e:run --project containers tests/remote-machines/containers/bootstrap.spec.ts)
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/cmd/agentctl/connect.go`
- `apps/backend/cmd/agentctl/connect_test.go`
- `apps/backend/cmd/agentctl/connect_retry_test.go` (new)
- `apps/backend/cmd/agentctl/connect_prompt_unix_test.go` (new)
- `apps/web/e2e/tests/remote-machines/containers/bootstrap.spec.ts`
- `docs/public/remote-machines.md`

## Dependencies

None.

## Risks

- `connect.go` also builds for Windows. Use only portable `x/term` calls there,
  and keep the PTY test Unix-only.

## Parallelism

`sequential`

## Inputs

- Design: Helper, and Failure and recovery.
- Pattern: `internal/remotemachines/bootstrap_test.go` for PTY tests.

## Results

```json
[
  {
    "id": "retry-rejected-secret",
    "attempt": 1,
    "revision": "9d5b50ca3ccd90f108571831863a9ed01e98923a+dirty",
    "digest": "2f77b17709e1f468568e74ac81bfab0d6bb255d6a7b500c42f47c226ebd0cb03",
    "command": "cd apps/backend && go test -trimpath -race ./cmd/agentctl -run Connect -count=3 -v",
    "observed": "RED: the helper exited after the rejection. GREEN: a wrong and then the right secret give two claims, one confirmation, one fingerprint, and one pending machine. Piped input exits 1 after one rejection.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log": "2eccefaf422bd1e9c617a96b104474446b9d0e9f29001fb97a6434ae1626b97b"
    },
    "verdict": "pass"
  },
  {
    "id": "retry-rate-limit",
    "attempt": 1,
    "revision": "9d5b50ca3ccd90f108571831863a9ed01e98923a+dirty",
    "digest": "2f77b17709e1f468568e74ac81bfab0d6bb255d6a7b500c42f47c226ebd0cb03",
    "command": "cd apps/backend && go test -trimpath -race ./cmd/agentctl -run Connect -count=3 -v",
    "observed": "RED: the helper exited after the first 429. GREEN: it says to wait a minute, asks again, and submits the second secret with the same claim ID and key.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log": "2eccefaf422bd1e9c617a96b104474446b9d0e9f29001fb97a6434ae1626b97b"
    },
    "verdict": "pass"
  },
  {
    "id": "interrupt-prompts",
    "attempt": 1,
    "revision": "9d5b50ca3ccd90f108571831863a9ed01e98923a+dirty",
    "digest": "2f77b17709e1f468568e74ac81bfab0d6bb255d6a7b500c42f47c226ebd0cb03",
    "command": "cd apps/backend && go test -trimpath -race ./cmd/agentctl -run Connect -count=3 -v",
    "observed": "RED: Ctrl+C left the helper running at both prompts. GREEN: it exits 0 at all three points, sends no further claim, and the PTY echoes input again. Without the terminal restore, the echo check fails.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/go-connect.log": "2eccefaf422bd1e9c617a96b104474446b9d0e9f29001fb97a6434ae1626b97b"
    },
    "verdict": "pass"
  },
  {
    "id": "container-retry",
    "attempt": 1,
    "revision": "9d5b50ca3ccd90f108571831863a9ed01e98923a+dirty",
    "digest": "2f77b17709e1f468568e74ac81bfab0d6bb255d6a7b500c42f47c226ebd0cb03",
    "command": "cd apps/web && pnpm e2e:run --project containers tests/remote-machines/containers/bootstrap.spec.ts",
    "observed": "1 passed on a fresh build. A wrong and then the right secret give one download message, one confirmation, and one machine that comes online. Neither secret is in the output, and no file is left.",
    "evidence": [
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/e2e-container.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/remote-machine-secret-retry/e2e-container.log": "f11742c85827c877355342f3c1cf6f725452839eea9a3a981c2b4ea089316ee3"
    },
    "verdict": "pass"
  }
]
```
