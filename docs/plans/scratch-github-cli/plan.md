---
created: 2026-12-23
status: active
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
system_design:
  - ../../specs/integrations/system-design/github-authentication-01.md
legacy_specs: []
---
# Implementation Plan: Managed GitHub CLI in scratch tasks

## Overview

An empty repository list returns before policy resolution, leaving the
host CLI on PATH. A scratch Worktree returned the work login while a managed
checkout returned the named personal login. Correct launch and resume together.

## Scope

### In scope

Ordinary managed `gh` with full named CLI/PAT permissions, including writes,
and no implicit host fallback. See the [decision](../../decisions/2026-12-23-scratch-github-cli.md).

### Out of scope

Changing host login, agent sign-in, Git transport or sandboxing. Publication
is deferred to the assigned PR step, independent of progress work.

## Technical approach

Extend the existing broker and shim with one explicit CLI purpose, not an
empty repository wildcard. Before issuance, persist a server-resolved executor
change with the launch-state guard; keep strict persisted-session authorization.
Retain a monotonic workspace connection generation across disconnect and
reconnect, and serialize PAT secret changes with resolver reads. The dedicated
generation high-water table stores no credentials.

| Selection | Routing | Proof |
|---|---|---|
| Named CLI/PAT, local or secure remote broker | Configured host, account permissions | Isolated CLI journey |
| App, legacy, unavailable or unsupported host | Deny scratch command, guide recovery | Negative broker and shim cases |
| Explicit profile or executor mode | Existing unmanaged path | Launch and resume controls |
| Attached GitHub or plugin | Existing scoped transport | Reject cross-purpose redemption |

## Tests

Criteria 001.24-26: `TestScratchGitHubCLI` cases in `executor_credentials_test.go`,
`executor_credentials_scratch_test.go`,
`broker_test.go`, `github_cli_shim_test.go`, and
`service_connection_generation_test.go`. Exercise expiry, disconnect/reconnect
and PAT rotation before integration.

## E2E tests

Run the real shim against a local broker and fake CLI from the composed
task PATH, not a browser or a live account. No rendered change.

## Work orders

- [ ] [Task 01: Route scratch commands](task-01-scratch-cli.md)

## Verification results

Passed local broker, provider, executor, CLI process and configuration scenarios.
See the work order for commands and evidence. No real GitHub writes.
The review correction persists a resolved executor change before lease
issuance, preserving the existing strict session-bound authorization check.
The fixup retains a generation high-water mark across disconnect and
serializes PAT updates with resolution; race tests, SQL guard and required-store
conformance pass.
The combined PR implementation handoff remains blocked because session-
preparation changes are outside this package's declared inputs.

## Risks

Shared workspaces must authorize credential use independently of task access.
An old executor must not silently bypass the shim. Keep the executor scope
strict by persisting the effective launch assignment before issuing a lease.
