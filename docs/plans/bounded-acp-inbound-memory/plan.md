---
created: 2026-12-01
status: complete
requirements:
  - REQ-PLATFORM-BOUNDED-TOOL-DATA-001
  - REQ-PLATFORM-DURABLE-AGENT-DELIVERY-004
system_design:
  - ../../specs/platform/system-design/bounded-tool-delivery.md
  - ../../specs/platform/system-design/durable-agent-delivery.md
legacy_specs: []
---

# Implementation plan: bounded ACP inbound memory

## Overview

Fix [issue #5597](https://github.com/kdlbs/kandev/issues/5597): agentctl heap grows past 42 GiB under concurrent ACP sessions.
Bound provider notifications held before tool-report preparation by encoded bytes, and pause the provider reader at the bound.
Two sequential work orders: the forked SDK first, then the Kandev adapter and SDK bump.

## Evidence and root cause

- The reporter's heap profile attributes 15.9 of 16.7 GiB sampled in-use memory to
  `SessionToolCallUpdate.UnmarshalJSON` at the `rawOutput` branch of `kdlbs/acp-go-sdk@e577f3eb8764`.
- A second profile adds 4.2 GiB under `json.RawMessage.UnmarshalJSON` from `Connection.receive`.
- `Connection.receive` queues up to `acpNotifQueueDefault` = 131,072 notifications, each line up to 64 MiB.
  Kandev passes that value in `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`.
- `enqueueACPUpdate` queues up to `notifQueueCapacity` = 4,096 decoded notifications in `adapter_updates.go`.
- `streams.PrepareToolEvent` bounds tool display data only in `sendUpdate`, after both queues.
  Tool updates that carry `rawOutput` bypass shell snapshot coalescing (`shell_snapshot.go:shellSnapshotEligible`).
- Each update is also journaled, which can drain slower than a provider emitting large cumulative tool output.

The profile identifies allocation sites, not the reference that retains them.
Both queues are the only unbounded-by-bytes holders of decoded notifications before preparation.
The fix bounds them regardless of which one dominated the incident.

**Reproduction:** an in-memory ACP pipe whose peer writes 1 MiB `tool_call_update` notifications while the adapter consumer is stalled.
Today the peer writes hundreds of megabytes without blocking.

## Requirement classification

The intended behavior was missing: AC-PLATFORM-BOUNDED-TOOL-DATA-001.4 excluded provider decoding from its memory guarantee.
This package adds AC-PLATFORM-BOUNDED-TOOL-DATA-001.6 and 001.7 to
[bounded tool delivery](../../specs/platform/requirements/bounded-tool-delivery.md).
It also restores the "memory remains bounded" clause of AC-PLATFORM-DURABLE-AGENT-DELIVERY-004.5.
The decision is [ADR-2026-12-01-acp-inbound-byte-backpressure](../../decisions/2026-12-01-acp-inbound-byte-backpressure.md).

## Scope

- SDK byte budget, encoded-size context accessor, FORK.md entry, and tests in `kdlbs/acp-go-sdk`.
- Kandev SDK bump, byte-weighted adapter hand-off, size plumbing through `acpclient`, warning log, and regression tests.

## Exclusions

- Heap-profiling documentation for operators (tracked in issue #4505).
- Retention of full `Generic.Output` in `activeToolCalls` for in-flight tool calls; it is one tree per active tool.
- Journal throughput, `GOMEMLIMIT` defaults, and systemd `KillMode` guidance.
- Codex app-server and the ACP v2 preview transport, unless the latter uses the same SDK connection (see Task 02).

## Budgets

| Queue | Budget | Owner |
| --- | --- | --- |
| SDK inbound notifications | 32 MiB encoded params | `Connection.receive` / `processNotifications` |
| Adapter hand-off | 32 MiB encoded params | `enqueueACPUpdate` / `runUpdateWorker` |

Both admit one larger message when nothing else is charged. Count limits stay as they are.

## Work orders

1. [Task 01: SDK byte budget](task-01-sdk-byte-budget.md) in `kdlbs/acp-go-sdk`.
2. [Task 02: Adapter byte budget and SDK bump](task-02-adapter-byte-budget.md), depends on Task 01.

Sequential. No UI change, so no ASCII preview or E2E test.

## Tests

- SDK: `TestConnectionPausesReceiveAtNotificationByteBudget` and `TestConnectionByteBudgetAdmitsOversizedAlone`,
  plus an `InboundMessageBytes` test. `TestConnectionByteBudgetWaiterReleasedOnClose` proves drain-then-EOF only:
  the SDK `Connection` has no external close, so release of a paused reader comes from handler progress.
- Kandev: `TestACPInboundMemoryBoundedWhileConsumerStalled` fails before the fix: the peer completes all writes
  while `updatesCh` has no reader. After the fix, peer writes block near the combined budget, and draining delivers every update in order.

## Risks

- Deadlock if code on the notification path waits for an agent response while the reader is paused.
  Task 02 audits `handleACPUpdate` and its callees for synchronous `conn.*` calls.
- Prompt responses wait behind queued notifications. This matches the existing barrier order.
- Decoded size can exceed encoded size by a constant factor. Budgets bound encoded bytes, as the requirement states.
- The SDK change must land and be tagged before Kandev can bump the `replace` directive.

## Verification

Each work order lists exact commands. After both, run from the repository root:

```bash
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```
