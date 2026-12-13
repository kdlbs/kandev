---
id: "02-adapter-byte-budget"
title: "Byte-bounded ACP adapter hand-off and SDK bump"
status: done
wave: 2
depends_on:
  - 01-sdk-byte-budget
plan: "plan.md"
requirements:
  - REQ-PLATFORM-BOUNDED-TOOL-DATA-001
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004
acceptance_criteria:
  - AC-PLATFORM-BOUNDED-TOOL-DATA-001.6
  - AC-PLATFORM-BOUNDED-TOOL-DATA-001.7
  - AC-PLATFORM-DURABLE-AGENT-DELIVERY-004.5
system_design:
  - ../../specs/platform/system-design/bounded-tool-delivery.md
  - ../../specs/platform/system-design/durable-agent-delivery.md
---

# Task 02: Byte-bounded ACP adapter hand-off and SDK bump

## Summary

Bump the SDK fork, enable its 32 MiB byte budget, and bound the adapter's `notifQueue` hand-off by the same encoded size.

## In scope

- Update the `replace github.com/coder/acp-go-sdk` line in `apps/backend/go.mod` to the Task 01 commit; run `go mod tidy`.
- Pass `acp.WithMaxQueuedNotificationBytes(acpNotifQueueBytes)` beside `WithMaxQueuedNotifications` in `adapter.go`.
  Do the same in `acpv2/adapter.go` if it constructs the same SDK connection.
- Change `acpclient.UpdateHandler` to receive the encoded size from `acp.InboundMessageBytes(ctx)`.
  Update `acp_executor.go` handlers to ignore it.
- Add `notifBytes *semaphore.Weighted` (`golang.org/x/sync`, already a dependency) and a `weight` field on `notifWork`.
  `enqueueACPUpdate` acquires `min(size, budget)` with `lifetimeCtx`; `runUpdateWorker` releases it after `handleACPUpdate`.
- On a failed `TryAcquire`, log a warning with session ID and budget, at most once per minute per adapter.
- Audit `handleACPUpdate` and its callees: no synchronous agent request may wait for a response on the worker.

## Out of scope

- Changes to `notifQueueCapacity`, `acpNotifQueueDefault`, shell snapshot coalescing, or `PrepareToolEvent`.
- Changes to barrier, Cursor child, or Copilot native items, which carry zero weight.

## Acceptance

1. With `updatesCh` unread, a peer writing 1 MiB `tool_call_update` notifications with object `rawOutput` blocks
   after at most the SDK budget plus the adapter budget plus one in-flight message.
   Reading `Updates()` then delivers every update in order, and the session stays connected.
2. `Close` during a paused enqueue returns and releases the worker. The SDK reader resumes because
   the handler now returns immediately instead of waiting for budget.
3. The warning fires once per pause window and names the session.

## TDD regression

Create `inbound_memory_test.go` in `transport/acp` with `TestACPInboundMemoryBoundedWhileConsumerStalled`.
Count the bytes the peer writes into an `io.Pipe`; it must fail before the fix because all writes complete.
Use small test budgets through an unexported adapter field. Add `TestEnqueueACPUpdateReleasedOnClose`.

## Verification

Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agentctl/server/acp/... ./internal/agentctl/server/adapter/transport/acp/... ./internal/agentctl/server/adapter/transport/acpv2/... ./internal/agentctl/server/utility/...)
(cd apps/backend && git diff --name-only -- '*.go' | sed 's#^apps/backend/##' | xargs -r gofmt -l)
bash scripts/lint-go-changed $(git diff --name-only --diff-filter=ACMR HEAD -- 'apps/backend/*.go')
```

## Files likely touched

- `apps/backend/go.mod`, `apps/backend/go.sum`.
- `apps/backend/internal/agentctl/server/acp/client.go`.
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`, `adapter_updates.go`, `inbound_memory_test.go`.
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/adapter.go` (conditional).
- `apps/backend/internal/agentctl/server/utility/acp_executor.go`.

## Dependencies

Task 01 must be merged and addressable as a Go pseudo-version.

## Risks

- A worker path that calls the agent synchronously would deadlock once the reader pauses. Fix it before enabling budgets.
- Release must happen on every worker path for weighted items, including early returns.

## Results

Completed on 2026-12-01.

- `apps/backend/go.mod` replaces the SDK with
  `github.com/kdlbs/acp-go-sdk v0.13.6-0.20261201143133-f922c82f5a27`;
  `go mod tidy` updated `go.sum` and nothing else.
- `acpclient.UpdateHandler` now carries the SDK-reported encoded size;
  `Client.SessionUpdate` reads `acp.InboundMessageBytes(ctx)`.
  `acp_executor.go` and the ordering tests ignore the size.
- The ACP adapter acquires `min(size, budget)` from
  `semaphore.NewWeighted(deliverylimits.ACPNotificationQueueBytes)` before channel
  admission and releases it after `handleACPUpdate` on every worker path.
  `Initialize` passes the same budget to
  `acp.WithMaxQueuedNotificationBytes`. `acpv2` passes it to its SDK connection.
  The shared value lives in `types/deliverylimits` so the inference and probe
  connections in `server/utility` use it too.
- A failed `TryAcquire` logs `ACP notification byte budget reached; pausing
  provider read` with the session ID and budget, rate-limited to once a minute
  per adapter.
- Audit: no agent request is issued from `handleACPUpdate` or its callees.
  `Initialize`, `Authenticate`, and `Prompt` run on control paths outside the
  update worker, so a paused reader cannot deadlock them.
- `go test -trimpath -race -count=1` passed for `server/acp`,
  `transport/acp`, `transport/acpv2`, and `server/utility`.
- `go test -trimpath -count=1 ./internal/agentctl/...` passed in full.
  `go build ./...` and `bash scripts/lint-go-changed` passed, and the changed
  Go files are gofmt-clean.
- `docs/public/configuration.md` now states that encoded notification bytes are
  separately bounded to 32 MiB per connection.
- The regression test fails with the byte budgets removed (the peer completed
  all 4,248,320 bytes while `updatesCh` had no reader) and passes with them:
  writes stop at 66,380 bytes against a computed bound of 131,916 (both
  budgets plus four unbudgeted lines), draining delivers every update in
  order, and a follow-up notification still arrives. The bound comes from the
  budget and line-size constants, so a regression that only slowed growth
  would fail instead of passing on `wrote < total` alone.
- Review follow-ups: `acpclient.UpdateHandler` keeps only
  `(notification, encodedBytes)`; the context parameter was unused. The
  `enqueueACPUpdate` comment now states the admission-and-release invariant
  instead of arguing the worker drains in microseconds.

### Review follow-ups

- The byte budget constant moved to `types/deliverylimits` as
  `ACPNotificationQueueBytes`, so the inference and probe connections in
  `server/utility` apply the same SDK bound as session adapters.
- The regression tests synchronize on explicit channels: completed peer writes
  feed a progress channel, and an adapter test hook signals the exact moment
  admission waits for budget. Neither test polls shared state.
- Documentation states the bound per queue (32 MiB each, about 64 MiB per
  connection before decoding) instead of a single per-connection ceiling.
- The plan links `REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004` to its owning
  `durable-agent-delivery.md` design, and the audit note names `Prompt` among
  the control-path RPCs.
