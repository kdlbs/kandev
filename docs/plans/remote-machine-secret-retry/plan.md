---
created: 2026-12-28
status: implemented
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-002
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
legacy_specs: []
---

# Implementation Plan: Remote machine secret retry

## Overview

Two helper fixes from the second test round of
[link usability](../remote-machine-link-usability/plan.md). A mistyped secret no
longer costs another download, and Ctrl+C works at the prompts. Requirements:
[remote-machine-enrollment.md](../../specs/executors/requirements/remote-machine-enrollment.md).
Design: [Helper](../../specs/executors/system-design/remote-machine-enrollment.md).

## Root cause

- **Retry:** `submitClaim` in `cmd/agentctl/connect.go` returns exit code 1 for
  HTTP 401 and 429. The bootstrap script then removes its temporary directory,
  so the next attempt downloads the helper again.
- **Ctrl+C:** `runConnectCommand` installs `signal.NotifyContext` before the
  prompts. That stops SIGINT from ending the process, but the blocking reads in
  `secret` and `confirmed` never look at the context. Reproduced on commit
  `9d5b50ca3c`: Ctrl+C on a PTY at `Enrollment secret:` leaves the helper running.

## Scope

### In scope

- Asking for the secret again after a rejection or a rate limit at a terminal.
- Leaving either prompt on Ctrl+C or SIGTERM, with terminal echo restored.
- The public guide and the container journey.

### Out of scope

- Telling a wrong secret from an ended link. The server hides that on purpose.
- Retrying after other failures, such as an unreachable server.
- Any server, database, dashboard, or bootstrap script change.

## Technical approach

Loop over the secret prompt and the claim in `runConnect`, and keep the same key
and `claim_id`. `readSecret` is already set only for a terminal, so it decides
whether to ask again. A small prompt function runs each blocking read in a
goroutine and waits for it or the context. `runConnectCommand` saves the
terminal state and restores it on return. No new dependency is needed.

## Terminal preview

This change has no rendered web UI. Exact wording is illustrative:

```text
Enrollment secret:
Connect this machine to https://kandev.example? [y/N]: y
kandev: enrollment was rejected. Check the secret, or ask for a new link.
Enter the secret again, or press Ctrl+C to stop.
Enrollment secret:
Waiting for approval in Kandev. Fingerprint: SHA256:...
```

After too many attempts:

```text
kandev: too many rejected attempts. Wait a minute, then try again.
Enter the secret again, or press Ctrl+C to stop.
Enrollment secret:
```

## Tests

| AC | Evidence |
| --- | --- |
| 002.7 | `TestConnectAsksAgainAfterRejection`, `TestConnectAsksAgainAfterRateLimit`, existing `TestConnectRejectedSecret` for piped input |
| 002.8 | `TestConnectInterruptAtPrompts` on a real PTY |

## E2E tests

| Flow | AC | Spec and project |
| --- | --- | --- |
| The real command with a wrong secret, then the right one, and one download | 002.7 | `containers/bootstrap.spec.ts`, `containers` |

## Work orders

- [x] [Task 01: Ask again and leave on Ctrl+C](task-01-prompt-retry.md)

## Verification results

All four scenarios pass. Task 01 names each command and its evidence. The
desktop and phone enrollment journeys also pass unchanged.

Typecheck, lint, format, and the CLI suite pass. The full backend, web, and
script suites report only the failures that the
[link usability plan](../remote-machine-link-usability/plan.md#verification-results)
lists as unrelated. The SQLite repository package passes with a longer limit.

## Risks

- A person with an expired link can keep trying. The message names that case,
  and the existing rate limit still applies.
- An abandoned `term.ReadPassword` leaves echo off unless the saved state is
  restored. The PTY test checks this.
