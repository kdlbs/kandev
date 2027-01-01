---
created: 2026-12-30
status: implemented
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
legacy_specs: []
---

# Implementation Plan: Read remote status when the connection opens

## Overview

Fixes [#6457](https://github.com/kdlbs/kandev/issues/6457). On the start page a
Remote Docker icon is red and crossed out until it is hovered or 90 seconds
pass, although the container runs. One work order covers the shared status
resource and its desktop and phone proof.

## Root cause

1. `WebSocketConnector` creates the client and calls `connect()`. The start page
   renders its task cards while the client is still `connecting`.
2. `requestRemoteStatus` in `remote-executor-status-resource.ts` returns `null`
   for every state other than `connected`.
3. `load` treats `null` as a failed read. It publishes `remote_status_error`,
   which `getCloudState` maps to the red glyph, and schedules the next read
   90 seconds later.
4. Nothing observes the connection opening. Only that schedule or a hover, which
   forces a read, corrects the icon.

SSH tasks take the same path and show "Unknown" instead of red. Sprites use the
same transport. Kubernetes reads use HTTP and are unaffected.

Evidence: a source trace on `4035c5e018`, and the reporter's five Firefox loads
on `8c3c89b04` (red in 5 of 5, no status request in 8 seconds). The browser
reproduction was not repeated during planning. Task 01 starts with it.

## Scope

### In scope

- Loading instead of failure while the connection is opening.
- One immediate read per visible scope when the connection opens, both on first
  load and after an offline period.
- An immediate unavailable status when the connection attempt fails.

### Out of scope

- A read already in flight when the connection drops. It keeps its timeout and
  the existing schedule.
- The 90-second schedule, SSH retry budget, Kubernetes reads and backend.
- Glyphs, copy and layout. Existing localized strings are reused.

Publication is deferred to the assigned PR step.

## Technical approach

The issue includes a patch by its reporter. Its structure is sound and is the
starting point, with one correction.

**Correction.** The patch waits only for `connected`. If the first attempt
fails, the snapshot stays loading until the 90-second schedule, which conflicts
with the design rule that a lost connection is unavailable immediately. Observe
the next status other than `connecting` instead.

- `apps/web/lib/ws/connection.ts`: add `onNextWebSocketStatus(listener)`. It
  calls the listener once, on the next active-client status other than
  `connecting`, follows a client replaced through `setWebSocketClient`, removes
  its handlers after firing and returns a cancel function. It builds on
  `subscribeWebSocketClient` and `WebSocketClient.onConnectionStatus`.
- `apps/web/hooks/domains/session/remote-executor-status-resource.ts`: keep a
  set of skipped scopes with one shared observation. When it fires, clear the
  set and call `refresh.settled(scope, 0)` for each scope. In the `!pending`
  branch of `load`, remember the scope. If the client is `connecting`, set
  `loading: true` on the existing snapshot, call `refresh.settled(scope)` and
  notify. Otherwise keep `settle(null)`.

Only subscribed scopes are remembered. The last unsubscribe forgets the scope,
cancels the observation when none remain and prunes unused entries. The existing
scheduler defers hidden documents and forces the read, so no new timer or request
queue is needed. A
status other than `connected` re-enters `load`, publishes unavailable and
remembers the scope again.

| Transport | Behavior | Proof |
| --- | --- | --- |
| Remote Docker, Sprites (WebSocket) | Loading, then a read when connected | Transport tests, E2E for Remote Docker |
| SSH (WebSocket) | Same, with the retry budget unchanged | Transport tests, existing SSH tests |
| Kubernetes (HTTP) | Unchanged, never skipped | Existing resource tests |
| External status or invalid scope | Unchanged, no read | Existing component tests |

## ASCII UI preview

UI-01: Remote Docker icon on the start page, before any pointer interaction.
AC .8. Same glyph position in the Kanban card, sidebar and phone board.

```text
                    Connecting         Connected
Before   Task A     [x] red            [x] red until hover or 90 s
After    Task A     [D] neutral        [D] green
```

UI-02: Details opened while connecting. Desktop tooltip or phone drawer.

```text
Before                                  After
Status  Executor environment            Status  Loading status...
        is unavailable.                      -> running
Error   Remote executor status          Last check  just now
        is unavailable.
```

If the attempt fails, both views show today's unavailable state. The glyph
states and text are required. Spacing and names are illustrative. The phone
drawer, its 44 px target and its scroll owner do not change.

## Tests

| Criterion | Evidence |
| --- | --- |
| AC .8 loading, then one read | `remote-executor-status-transport.test.ts`: "stays loading while connecting and reads once when connected" |
| AC .8 failed attempt | same file: "reports unavailable as soon as the connection attempt fails" |
| AC .8 after offline | same file: "replaces an offline error when the connection returns" |
| AC .1, .2 no consumer | same file: "does not read on connection after the last indicator is gone" |
| Status observation | `lib/ws/connection.test.tsx`: "follows a replaced client and fires once", "stops when cancelled" |

## E2E tests

AC .8 on the start page with a held WebSocket, using a new shared helper
`apps/web/e2e/tests/kanban/remote-status-connection-helpers.ts`:

- `tests/kanban/remote-status-connection.spec.ts` in `chromium`
- `tests/kanban/mobile-remote-status-connection.spec.ts` in `mobile-chrome`

The nearest shipped phone surface is the existing status drawer proved by
`mobile-ssh-task-status.spec.ts`.

## Work orders

- [x] [Task 01: Read skipped statuses when the connection opens](task-01-read-on-connection-open.md)

## Verification results

All work order commands passed on `4035c5e018` plus the uncommitted change:
119 focused unit tests at first, lint, the new start-page journey on `chromium` and
`mobile-chrome`, specification validation and the diff check. The journey and
five unit cases failed on the old code. The existing SSH status journeys also
passed on both projects. A review then found that departed scopes were retained.
Three cases reproduced it, and after the correction 121 unit tests, lint and all
four journeys passed. See the [work order](task-01-read-on-connection-open.md#results).

## Risks

- Many visible remote tasks read at once when the connection opens. This is one
  read per scope, the same load as mounting them on an open connection.
- During an outage each reconnect status refreshes the unavailable snapshot. No
  request is sent and the client limits the number of attempts.
