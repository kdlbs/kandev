---
id: "03-control-connection"
title: "Control connection and presence"
status: done
wave: 3
depends_on: ["02-pairing"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-MACHINE-ENROLL-003
  - REQ-EXECUTORS-MACHINE-ENROLL-004
  - REQ-EXECUTORS-MACHINE-ENROLL-006
acceptance_criteria:
  - AC-EXECUTORS-MACHINE-ENROLL-003.3
  - AC-EXECUTORS-MACHINE-ENROLL-004.4
  - AC-EXECUTORS-MACHINE-ENROLL-004.5
  - AC-EXECUTORS-MACHINE-ENROLL-006.1
  - AC-EXECUTORS-MACHINE-ENROLL-006.2
  - AC-EXECUTORS-MACHINE-ENROLL-006.3
  - AC-EXECUTORS-MACHINE-ENROLL-006.4
  - AC-EXECUTORS-MACHINE-ENROLL-006.5
system_design:
  - ../../specs/executors/system-design/remote-machine-enrollment.md
---

# Task 03: Control connection and presence

## Summary

Accept the machine's outbound WebSocket at `/api/v1/remote-machines/connect`,
authenticated by an Ed25519 challenge and response. The server pushes state
changes and tracks heartbeat presence. Revocations, closures, and expiry close
the connections they affect on every backend process.

## In scope

- `connect.go`: the upgrade, the challenge, signature verification over the
  design's message, and acceptance of the `pending` and approved states only
  (close code 4403 otherwise).
- `hub.go`: per-process connections by `machine_id`, where a newer connection
  replaces an older one, expiry timers for pending connections, and the
  `remote_machines.machine_state` bus subscription.
- Presence columns, the 45-second online window, `goodbye`, which sets the
  state to `ended`, and the `remote_machines.changed` broadcast with
  `Hub.Broadcast` in the gateway.
- The `isDeferredPath` entry.

## Out of scope

- The helper client (Task 04). Tests use a Go WebSocket client with a test key.
- Sending any command to machines. Machines never become executors.

## Acceptance

- A signature with the wrong key, a replayed nonce, or a revoked machine gets
  4403 and leaves the presence fields unchanged.
- Revoking an online machine closes its socket within 5 seconds in a test that
  uses the memory bus.
- A reconnect with the same key after the hub restarts returns the machine to
  `online`, and the row count stays the same.

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/remotemachines/... ./internal/auth/httpmw/... ./internal/gateway/websocket/... -run 'Remote|Machine|Deferred' -count=1)
```

## Files likely touched

- `apps/backend/internal/remotemachines/{connect,hub,presence}.go` and tests
- `apps/backend/internal/events/types.go`
- `apps/backend/internal/gateway/websocket/remote_machine_notifications.go`
- `apps/backend/internal/auth/httpmw/middleware.go`

## Dependencies

Task 02.

## Risks

- Goroutine ownership: each connection needs one reader and one writer with
  context cancellation. Follow `CONVENTIONS.md` and assert no leaks in tests.

## Parallelism

`sequential`

## Inputs

- Design sections: Control connection, Presence, Failure and recovery.

## Results

Done on 2026-12-14.

- `go test -trimpath -race ./internal/remotemachines/... ./internal/auth/httpmw/... ./internal/gateway/websocket/... -run 'Remote|Machine|Deferred' -count=1`: ok.
- The deferred-path rows are covered by `TestEnabledModeAllowlistMatrix`, which the Task 02 command runs.
- Deviations: the hub re-reads machine state from the database on each state event. `goodbye` from a pending machine also ends it.
