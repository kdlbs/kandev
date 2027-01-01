---
created: 2026-12-26
status: implemented
requirements:
  - REQ-PLATFORM-AGENTCTL-INSTANCE-STOP-001
system_design:
  - ../../specs/platform/system-design/agentctl-instance-stop.md
legacy_specs: []
---

# Implementation Plan: Clean up detached OpenCode servers on Linux

## Overview

A failed OpenCode startup can leave a private server running after Kandev
reports successful teardown. Platform owns this repair because agentctl
decides when a stop has finished and the instance may be released.
One work order covers the regression, ownership checks and stop retry.

## Scope

### In scope

- Extend [instance stop criteria .11 and .12](../../specs/platform/requirements/agentctl-instance-stop.md)
  through the [process manager](../../specs/platform/system-design/agentctl-instance-stop.md#private-opencode-servers).
- Exercise Linux provider-only and full teardown, isolation and failure recovery.

### Out of scope

- Changing workspace idle suspension, limits, OpenCode watcher settings or
  session creation timeouts. Idle sessions retained by policy are separate
  from leaked servers. A new launch can still fail if the watch quota is full.
- Discovering previous orphans, recovery after agentctl itself dies, or
  changing durable delivery proofs, other providers, UI or storage.

## Technical approach

In an isolated OpenCode 2.3.2 run, injecting EMFILE on inotify_init1
stalled ACP session creation. The server called setsid and outlived its
launcher under PID 1. In the control run the server exited. The live
failure also left the server running after agentctl removed the instance.

Use the [ownership decision](../../decisions/2026-12-26-opencode-server-ownership.md)
in `apps/backend/internal/agentctl/server/process/`. Capture the server
before adapter closure in `provider_stop.go` and during protocol fallback in `acp_preview.go`.
Use a Linux-specific helper
and a no-op counterpart. Keep pending ownership with the manager in
`manager.go` across a failed stop. Reuse the serialized retry and instance
lease paths. No daemon, periodic scan or change to group signaling is needed.

| Provider and transport | Identity | Stop behavior | Evidence |
| --- | --- | --- | --- |
| OpenCode ACP on Linux | Direct private server of the live generation | Confirm exit or retain cleanup for retry | Detached process and retry tests |
| OpenCode ACP with another launcher shape | No verified direct match | Existing group stop only | Negative ownership cases |
| Other agents or platforms | Outside the Linux OpenCode check | Existing lifecycle | Provider guard, group regressions and build |

## Tests

In `process/opencode_server_linux_test.go`, first show that
`TestOpenCodeServerStop` leaves a detached helper alive before the fix
(.11). Prove isolation with `TestOpenCodeServerOwnership` and recovery
with `TestOpenCodeServerRetry` (.12). Run the existing process and
instance retention tests listed in the work order. The observable result
is OS process lifetime. No rendered surface or browser journey changes.

## Work orders

- [x] [Task 01: Reap the private OpenCode server](task-01-reap-server.md)

## Verification results

All three scenarios in the [work order](task-01-reap-server.md#results)
passed on Linux. The process, instance, API and Sprite retry checks, race detector,
agentctl build and diff checks passed. An isolated run with OpenCode 2.3.2
also confirmed that teardown removed the server after a simulated failure
to create a file watcher.

## Risks

A recycled PID or a different task with identical arguments could cause
data loss if selected. A successful group wait could hide a surviving
server. Both risks require process-level assertions before delivery.
