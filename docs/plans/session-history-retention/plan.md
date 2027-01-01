---
created: 2026-12-31
status: done
requirements:
  - REQ-PLATFORM-RESOURCES-002
system_design:
  - ../../specs/platform/system-design/session-resources.md
legacy_specs: []
---

# Implementation Plan: Keep trends for every watched session

## Overview

The Task Manager "Last 5 min" graphs are empty when more than ten sessions run. Tie browser session history to the sessions the browser is subscribed to instead of a fixed count. One work order covers it, because the cache and its release signal are only useful together.

## Root cause

`SOURCE_LIMIT = 10` in `apps/web/lib/system-metric-history.ts` caps session histories with an LRU. The Tasks tab subscribes to every running session. With eleven or more, readings arrive in turn, so each append evicts a session that is about to be updated. Every history restarts at one point and `Trend` needs two points to draw a line.

A temporary script ran the production class with 5 s readings over 5 minutes. It has been removed.

| Sessions | Points per graph |
| --- | --- |
| 7 | 61 |
| 10 | 61 |
| 11 | 0 or 1 |
| 17 | 0 or 1 |

Seeding retained history first gave the same result. The code violates AC-PLATFORM-RESOURCES-002.3 and AC-PLATFORM-RESOURCES-002.1, which allows discarding inactive sources only. No requirement changes. The system design named the ten-source limit and is corrected in this package.

## Scope

### In scope

- Browser retention of session history and its release.
- Restored history drawn as one line: the spacing the backend reports and the gaps the browser keeps when merging.
- Regression tests and the system design correction.

### Out of scope

- The backend cache's limit of 100 sources, sampling rates and the wire format.
- Layout, copy or settings changes.
- Publication is deferred to the assigned PR step.

## Technical approach

**History, `apps/web/lib/system-metric-history.ts`**

- Hold session histories in their own map, separate from machine execution sources. Add `appendSession(sessionId, executionId, sample)` and make `seedSession` write to the same map. Neither applies a count limit.
- `appendSession` drops other executions of the same session. Without this, removing the limit would let a repeatedly restarted session accumulate histories. `seedSession` does not drop anything, so a late reply for an older execution cannot erase live readings.
- Replace the unused `forget(source)` with `forgetSession(sessionId)`.
- `series`, `disconnect`, `clear` and `allocatedBytes` include the new map. `sessionHistoryKey` and all chart callers stay unchanged.
- `SOURCE_LIMIT` stays for machine execution sources only.

**Release signal, `apps/web/lib/ws/resource-demand.ts` and `client.ts`**

- `ResourceDemandRegistry` reports session IDs that left the demand, once per flush, by comparing with the previous flush. Compute this before the connection check so an offline release also frees memory. Reporting per flush, not per lease, keeps history when React releases and retakes the same lease in one tick.
- `WebSocketClient` dispatches the IDs as a local `system.resources.released` message through the existing `dispatchLocalHistory` path. Add its type in `apps/web/lib/types/session-resource-events.ts`.

**Handler, `apps/web/lib/ws/handlers/system-events.ts`**

- `recordSessionResources` calls `appendSession`. The new handler calls `forgetSession` for each released ID.

`applyResourceDemand` already returns retained history for each session newly added to a connection's demand.

**Restored history, found in review**

Release makes the graphs depend on restored history, which was drawn as gaps while the Task Manager was open. The backend kept samples 5 s apart but reported the current 2 s sampling interval, and the browser treats a distance above twice the interval as a gap.

- `apps/backend/internal/system/metrics/history_recorder.go` reports the slowest sampling interval in the window, and at least one 5 s slot.
- `mergeHistory` in `apps/web/lib/system-metric-history.ts` keeps the gaps already decided between stored readings and otherwise compares with the wider interval of the two neighbors.

Raising the limit to 100 was rejected because the same failure returns above it. Memory is about 22 KB per watched session, so 17 sessions use under 400 KB.

## UI mocks

None. No markup, layout, copy or style changes; the existing graph receives the data it was missing. The user's screenshot shows the defect, and the browser scenario captures the corrected state.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC-PLATFORM-RESOURCES-002.3 | `apps/web/lib/system-metric-history.test.ts`: `keeps a full trend for every watched session above ten`, live only and seeded. Fails before the fix |
| AC-PLATFORM-RESOURCES-002.1 | Same file: `drops earlier executions when a new one reports` and the existing machine source eviction test |
| AC-PLATFORM-RESOURCES-002.1 | `apps/web/lib/ws/resource-demand.test.ts`: `reports released sessions once per flush, also offline`; extend the same-tick reacquire test to expect no report |
| AC-PLATFORM-RESOURCES-002.2 | `apps/backend/internal/system/metrics/history_recorder_test.go`: `TestHistoryRecorderReportsSpacingOfRetainedSamples`; `apps/web/lib/system-metric-history.test.ts`: `keeps joined readings joined and real gaps open when a reconnect reseeds history`. Both fail before the correction |
| AC-PLATFORM-RESOURCES-002.2 | `apps/web/lib/ws/handlers/system-events.test.ts`: `forgets released session history and restores it from a new reply` |

## E2E tests

`apps/web/e2e/tests/task/session-resources.spec.ts`, desktop project: `draws a trend for each of twelve running sessions` (AC-PLATFORM-RESOURCES-002.3). Route the WebSocket and answer the session list and demand requests with twelve synthetic sessions, then send live readings in turn. This avoids starting twelve agents.

## Work orders

- [x] [Task 01: Retain history for watched sessions](task-01-watched-history.md)

## Verification results

All four Implement scenarios passed. Review found and corrected the restored history defect, then repeated every scenario. A temporary probe with twelve real mock-agent sessions kept 40 s or more of drawn trend across expanding, searching, tab changes, reopening, reconnecting and reloading. The focused unit suites, frontend typecheck, changed-file lint and formatter checks, documentation validation, specification lint, and desktop Task Manager browser proof passed.

## Risks

- Requests on one connection are handled concurrently. If a session is released and retaken before the server handles the release, the server can skip the older request and send no history. The graph then fills from live readings. This needs a toggle within one server round trip and is accepted.
- The backend retains 100 sessions. Above that, some graphs start from live readings after opening, but no longer stay empty.
- After a slower background rate, restored history can join a gap shorter than twice that rate for up to 15 minutes.
- Restored history has 5 s resolution, which is sufficient for the 5 minute graph.
