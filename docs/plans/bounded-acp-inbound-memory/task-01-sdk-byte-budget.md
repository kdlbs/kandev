---
id: "01-sdk-byte-budget"
title: "Byte-bounded inbound notification queue in the ACP SDK fork"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BOUNDED-TOOL-DATA-001
acceptance_criteria:
  - AC-PLATFORM-BOUNDED-TOOL-DATA-001.6
system_design:
  - ../../specs/platform/system-design/bounded-tool-delivery.md
---

# Task 01: Byte-bounded inbound notification queue in the ACP SDK fork

## Summary

In `kdlbs/acp-go-sdk`, pause `Connection.receive` when queued notification bytes reach a configured budget.
Expose each inbound message's encoded size to handlers.

## In scope

- `WithMaxQueuedNotificationBytes(n int64) ConnectionOption`. Zero keeps today's unbounded-by-bytes behavior.
- In `receive`, charge `len(msg.Params)` before sending to `notificationQueue`.
  Wait on the existing `notifyCond` while charged bytes are non-zero and the new total would exceed the budget.
- In `processNotifications`, release the charge after `handleInbound` returns and broadcast.
- Wake and return from the wait when the connection context ends (`c.ctx` done).
  Only `receive` cancels that context, so handler progress is the practical
  release path; an adapter that returns promptly on shutdown drains the queue.
- `InboundMessageBytes(ctx context.Context) int`, set by `handleInbound` next to `withInboundRequestContext`.
- A FORK.md entry under the bounded queue section.

## Out of scope

- Changing count overflow, the 64 MiB line limit, request or response handling, or `$/cancel_request` handling.

## Acceptance

1. With a blocked handler, the peer's writes block once queued bytes reach the budget. No overflow close occurs.
   Releasing the handler delivers every notification in order.
2. One notification larger than the budget is processed when no other bytes are charged.
3. A paused receiver has no external close path. Releasing the handler drains the queue, and the following
   peer EOF then ends the connection without a goroutine leak. Callers that must stop a paused reader do so
   by making their handler return, which is how Kandev's adapter shutdown releases it.

## TDD regression

Add to `connection_queue_test.go`: `TestConnectionPausesReceiveAtNotificationByteBudget`,
`TestConnectionByteBudgetAdmitsOversizedAlone`, and `TestConnectionByteBudgetWaiterReleasedOnClose`.
Add `TestInboundMessageBytesReportsParamsSize`. Use `io.Pipe` and counted writes, not sleeps.

## Verification

From the SDK checkout:

```bash
go test -race -count=1 ./...
go vet ./...
```

Then tag a pseudo-version commit on `main` for Task 02.

## Files likely touched

- `connection.go`, `connection_queue_test.go`, `FORK.md`.

## Dependencies

None. Task 02 consumes the published commit.

## Risks

- `notifyMu` already guards sequence numbers. Reuse it; a second lock invites ordering mistakes.
- The wait must not hold `notifyMu` while sending on the channel.

## Results

Completed on 2026-12-01.

- `github.com/kdlbs/acp-go-sdk` commit `f922c82` adds
  `WithMaxQueuedNotificationBytes` and `InboundMessageBytes(ctx)`.
  `receive` charges encoded params bytes and waits on `notifyCond` at the
  budget; `processNotifications` releases the charge after the handler returns.
  Published on `main` as pseudo-version
  `v0.13.6-0.20261201143133-f922c82f5a27`.
- Coverage: `TestConnectionPausesReceiveAtNotificationByteBudget`,
  `TestConnectionByteBudgetAdmitsOversizedAlone`,
  `TestConnectionByteBudgetWaiterReleasedOnClose`, and
  `TestInboundMessageBytesReportsParamsSize`.
- `TestConnectionByteBudgetWaiterReleasedOnClose` proves drain-then-EOF: it
  releases the blocked handler and then closes the peer, which ends the
  connection without leaving the writer behind. It does not prove release on
  close, because `Connection` has no external close and `receive` is the only
  path that cancels the connection context. Follow-up for the next SDK change:
  rename it to state the drain-and-EOF behavior, or add a close path if a
  caller ever needs one.
- `go test -race ./...` passed. `go vet ./...` reports only the pre-existing
  unreachable-code findings in generated `types_gen.go`, unchanged by this
  task.
