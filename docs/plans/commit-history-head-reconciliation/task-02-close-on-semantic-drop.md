---
id: "02-close-on-semantic-drop"
title: "Close the client WebSocket when a semantic notification is dropped"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001
acceptance_criteria:
  - AC-PLATFORM-BOUNDED-TASK-STATUS-DELIVERY-001.17
system_design:
  - ../../specs/platform/system-design/bounded-task-status-delivery.md
decision: ../../decisions/2026-12-10-close-websocket-on-semantic-notification-loss.md
---

# Task 02: Close on Semantic Notification Loss

## Summary

The gateway silently drops semantic notifications when a client's queue is full and keeps the socket open, so the browser never learns it missed state. Turn that silent loss into a disconnect, so the browser's existing reconnect recovery reconciles it. See [ADR-2026-12-10](../../decisions/2026-12-10-close-websocket-on-semantic-notification-loss.md).

## Scope

- In `apps/backend/internal/gateway/websocket/notification_scheduler.go`, both drop branches call `c.closeSendLocked()` after incrementing `droppedSemantic`:
  - `enqueueSemanticLocked`, when `c.send` is full (the `default` case);
  - `enqueueSemanticBarrierLocked`, when `scheduledSemantic >= cap(c.send)`.
  Both run with `c.mu` held, which `closeSendLocked` requires. Keep the `c.send == nil` zero-value test-client branch non-closing.
- Upgrade the warning to include `queueActionField`, `queueSessionField`, and the drop count. Never log the payload.
- Exclusions: replaceable eviction and rejection, the control lane, the frontend, and the wire format.

## Acceptance

1. A full semantic send channel rejects the frame, counts it, and closes the client. `c.closed` is true and `send` and `controlSend` are closed after draining.
2. A semantic barrier past capacity, with a replaceable backlog for that session, closes the client the same way.
3. Replaceable eviction and rejection under existing pressure tests leave the client open. Existing control-overflow and zero-value tests still pass.

## TDD

Extend `TestClient_SemanticDropsAreCounted` in `client_send_queue_test.go` to assert the close. It must fail first because `c.closed` stays false. Add `TestClient_SemanticBarrierOverflowClosesConnection`. Add an explicit `!c.closed` assertion to `TestClient_ReplaceableQueueBoundsNoisySessionOnly`.

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -race ./internal/gateway/websocket/... -count=1)
bash scripts/lint-go-changed apps/backend/internal/gateway/websocket/notification_scheduler.go apps/backend/internal/gateway/websocket/client_send_queue_test.go
mise exec -- pnpm --dir apps/web exec vitest run lib/ws/client.test.ts lib/ws/connection.test.tsx
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

The vitest run confirms that the existing client reconnect and resubscribe behavior, which this recovery relies on, is unchanged.

## Files and dependencies

- `apps/backend/internal/gateway/websocket/notification_scheduler.go`
- `apps/backend/internal/gateway/websocket/client_send_queue_test.go`
- No new dependencies. Independent of task 01.

## Results

Both semantic drop branches now call `dropSemanticLocked`. It increments `droppedSemantic`, logs the action, session, reason, and drop count without payload content, and closes the client through `closeSendLocked`. The zero-value `c.send == nil` test-client branch still rejects without closing. Replaceable eviction and rejection remain non-closing.

`Hub.sendToClients` now logs an unqueued notification at Debug with the client and action instead of issuing a second, misleading "buffer full" warning. The scheduler remains the single owner of drop and close warnings, including closed clients that have not unregistered yet.

`go test -trimpath -race ./internal/gateway/websocket/... -count=1` passed, including the extended full-send drop test, the new barrier-overflow close test, and the explicit non-closing replaceable-pressure assertion. Backend lint, the web client and connection Vitest suites, documentation validation, specification lint, and `git diff --check` passed.
