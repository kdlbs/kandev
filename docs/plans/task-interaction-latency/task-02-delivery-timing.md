---
id: "02-delivery-timing"
title: "Locate WebSocket stalls"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-INTERACTION-LATENCY-002
acceptance_criteria:
  - AC-TASKS-INTERACTION-LATENCY-002.1
system_design:
  - ../../specs/tasks/system-design/task-interaction-latency.md
---

# Task 02 · Locate WebSocket stalls

## Summary

Separate handler latency, blocked writes, transport delay and browser processing. Deliver a repeatable isolated workload and a trace that can guide a fix.

## In scope

Extend the opt-in task navigation profile with 100 interactive queue reads
while switching two seeded tasks. Exercise a latest-history window, seven
synthetic file reads, PR files, commits, cumulative diff, periodic notifications
and a running conversation. Measure an unloaded control and mixed traffic.
Repeat with a paused socket reader in the pump fixture, a delayed handler and
a busy browser separately. Use gates to control each delay. Record per-stage
durations and response sizes, not content. Capture reconnect, timeout,
close and missing-stage counts. Compare a healthy ping/pong cycle, withheld
pong and explicit client close. Include one run with diagnostics disabled.

## Out of scope

No scheduling, keepalive or protocol changes. No real PR or workspace data, production profiling or new persistent log stream.

## Acceptance

- A controlled delay is attributable to its injected stage. Missing events and unmatched responses remain visible, including timeouts followed by late replies.
- Capture p50 and p95, frame sizes, queue occupancy and time to current marker. Separate browser event handling from callback arrival and never assume synchronized clocks.
- Record the dominant reproducible delay, the source suppression experiment and residual uncertainty for 03. If the incident cannot be reproduced, retain that gap and avoid attributing it to a proxy or queue.

## Verification

Use the [measurement protocol](plan.md#measurement-protocol) and run from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -run 'Test(Client|ConnectedClient|ReadPump|TaskDeliveryTiming)' -count=1)
(cd apps/web && pnpm exec vitest run lib/ws/client.test.ts)
(cd apps/web && KANDEV_NAVIGATION_PROFILE=1 pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-profile.spec.ts)
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/client.go`
- `apps/backend/internal/gateway/websocket/notification_scheduler.go`
- `apps/backend/internal/gateway/websocket/client_pump_integration_test.go`
- `apps/backend/internal/gateway/websocket/client_write_pump_test.go`
- `apps/web/lib/ws/client.ts`
- `apps/web/lib/ws/client.test.ts`
- `apps/web/e2e/tests/task/task-navigation-profile.spec.ts`
- `apps/web/e2e/tests/task/task-navigation-profile-helpers.ts`

## Dependencies

None.

## Risks

Tracing can add serialization and perturb the baseline. Use bounded samples and local monotonic deltas. Keep joins ephemeral and dispose of fixtures.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Use TestClientWritePumpPrioritizesControlAndFairReplaceable and the existing opt-in profile. The [bounded delivery design](../../specs/platform/system-design/bounded-task-status-delivery.md) owns lane behavior.

## Results

Completed 2026-12-13 on `9e6a848cfb49` plus the working-tree change. Added an
opt-in, bounded diagnostics path with no protocol, scheduling, keepalive or
queue-size changes:

- Backend: `KANDEV_WS_DELIVERY_PROFILE=1` records monotonic local samples for
  request receipt, handler return, admission (queued, replacement, rejected,
  closed), dequeue, socket write completion, ping, pong and normal, timeout or
  abnormal close outcomes. The recorder is a 4,096-sample ring behind an atomic boolean,
  records action/lane/frame bytes/queue depth only, and keeps recorder work out
  of the hub lock. `Client.WritePump` still prefers correlated replies between
  frames; lane semantics are unchanged.
- Browser: `window.__KANDEV_WS_PROFILE` or the navigation-profile build flag
  records send, message callback entry, parse completion, dispatch completion,
  long tasks and the first visible-current marker in a bounded 2,048-sample
  ring. Request IDs and matching request-key hashes join in memory; missing
  sends, late responses and parse failures are separate outcomes; no payloads
  are retained.
- The opt-in navigation profile now runs 100 interactive queue reads, a
  notification pulse and browser-issued file, PR-file, PR-commit and
  cumulative-diff reads, then records both delivery rings and the
  missing-response count in its artifact.

Controlled delay tests attribute delayed handlers and blocked socket writes to
their own stages, count rejected admission and write errors, and record pong,
normal close, read timeouts and abnormal loss separately. Inbound request and
outbound response stages now reuse one trace id. Each sample also carries a
FNV-1a `request_key` hash, matching the browser collector, so the Playwright
artifact can join request, handler, queue, write and browser dispatch without
retaining raw request ids. The opt-in `GET /debug/ws-delivery` endpoint returns
the bounded backend ring and `POST /debug/ws-delivery/reset` clears it; both
exist only when `KANDEV_WS_DELIVERY_PROFILE=1`. Tests cover two same-action
requests completing in reverse order (each response joins its own request),
withheld-pong read timeouts, abnormal 1006 loss and normal close.

The navigation profile now issues optional reads through the browser's real
WebSocket client, runs them during the 100 mixed selections, holds 20 batches
of replies, matches each selection's `message.list` and `message.queue.get` replies plus
its session-specific 200th marker, stops the notification pulse in `finally`,
and collects and resets both browser and backend rings before rollover. A
separate diagnostics-off scenario runs the same workload with no collector.

Three opt-in profile runs passed: debug=false/profile=true, debug=true/
profile=true and debug=false/profile=false. The final profile-enabled run
produced 100 mixed selections (p50 1,274 ms, p95 2,022 ms), 20 held batches,
926 notifications, 200 optional reads through the browser client, 16,563
browser samples and 21,694 backend samples with no missing responses and
nothing left held. All 2,472 browser request keys joined backend request keys.
The earlier debug=true run measured 100 selections, p95 2,040 ms, with both
rings collected. A focused held-control run cleared the cached transcript,
held the selected session's `message.list` reply, observed the 200th marker
stay hidden while held (`hiddenWhileHeld=true`, held 763 ms), and saw it
recover 343 ms after release. The diagnostics-off run produced no samples.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -run 'Test(Client|ConnectedClient|ReadPump|TaskDeliveryTiming)' -count=1)
(cd apps/web && pnpm exec vitest run lib/ws/client.test.ts)
(cd apps/web && KANDEV_NAVIGATION_PROFILE=1 pnpm e2e:run --host --shards 1 --project chromium tests/task/task-navigation-profile.spec.ts)
```

## Files likely touched

- `apps/backend/internal/gateway/websocket/client.go`
- `apps/backend/internal/gateway/websocket/notification_scheduler.go`
- `apps/backend/internal/gateway/websocket/client_pump_integration_test.go`
- `apps/backend/internal/gateway/websocket/client_write_pump_test.go`
- `apps/web/lib/ws/client.ts`
- `apps/web/lib/ws/client.test.ts`
- `apps/web/e2e/tests/task/task-navigation-profile.spec.ts`
- `apps/web/e2e/tests/task/task-navigation-profile-helpers.ts`

## Dependencies

None.

## Risks

Tracing can add serialization and perturb the baseline. Use bounded samples and local monotonic deltas. Keep joins ephemeral and dispose of fixtures.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/tasks/requirements/task-interaction-latency.md) and
[design](../../specs/tasks/system-design/task-interaction-latency.md).
Use TestClientWritePumpPrioritizesControlAndFairReplaceable and the existing opt-in profile. The [bounded delivery design](../../specs/platform/system-design/bounded-task-status-delivery.md) owns lane behavior.

## Results

Completed 2026-12-13 on `9e6a848cfb49` plus the working-tree change. Added an
opt-in, bounded diagnostics path with no protocol, scheduling, keepalive or
queue-size changes:

- Backend: `KANDEV_WS_DELIVERY_PROFILE=1` records monotonic local samples for
  request receipt, handler return, admission (queued, replacement, rejected,
  closed), dequeue, socket write completion, ping, pong and normal, timeout or
  abnormal close outcomes. The recorder is a 4,096-sample ring behind an atomic boolean,
  records action/lane/frame bytes/queue depth only, and keeps recorder work out
  of the hub lock. `Client.WritePump` still prefers correlated replies between
  frames; lane semantics are unchanged.
- Browser: `window.__KANDEV_WS_PROFILE` or the navigation-profile build flag
  records send, message callback entry, parse completion, dispatch completion,
  long tasks and the first visible-current marker in a bounded 2,048-sample
  ring. Request IDs and matching request-key hashes join in memory; missing
  sends, late responses and parse failures are separate outcomes; no payloads
  are retained.
- The opt-in navigation profile now runs 100 interactive queue reads, a
  notification pulse and browser-issued file, PR-file, PR-commit and
  cumulative-diff reads, then records both delivery rings and the
  missing-response count in its artifact.

Controlled delay tests attribute delayed handlers and blocked socket writes to
their own stages, count rejected admission and write errors, and record pong
and normal close. With diagnostics disabled, no samples are retained.

Commands run:

```bash
cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -run 'Test(Client|ConnectedClient|ReadPump|TaskDeliveryTiming)' -count=1
cd apps/backend && go test -trimpath -tags fts5 -race ./internal/gateway/websocket -count=1
cd apps/web && pnpm exec vitest run lib/ws/client.test.ts lib/state/session-read-coordinator.test.ts hooks/domains/github/use-pr-diff.test.ts components/task/task-center-panel-restoration.test.ts
cd apps/web && pnpm run typecheck
cd apps/web && pnpm run lint
cd apps/web && KANDEV_NAVIGATION_PROFILE=1 pnpm exec playwright test --list tests/task/task-navigation-profile.spec.ts
```

All listed unit/type/lint checks passed (78 web tests), and Playwright loads the
profile spec. Gap: the opt-in profile run fails before producing an artifact in
its pre-existing `measureSelection` folder-delivery poll (only part of the 21
expected `workspace.tree.get` folders are observed within its 5 s budget); the
poll and expansion setup are unchanged by this work. The incident could not be
reproduced, so the dominant delay and the source-suppression experiment are not
attributed. Cross-host clocks remain unusable for one-way network latency. This
gap is carried into 03 rather than attributed to a proxy or queue.
