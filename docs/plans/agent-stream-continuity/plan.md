---
created: 2026-12-30
status: complete
requirements:
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-001
  - REQ-PLATFORM-AGENT-STREAM-CONTINUITY-002
system_design:
  - ../../specs/platform/system-design/agent-stream-continuity.md
legacy_specs: []
---

# Implementation Plan: Agent stream continuity

## Overview

A session lost its agent stream while idle. The agent then worked at 18:53 and at 19:54, but
nothing appeared until the user sent a message at 21:00, three hours after the drop. The
output then arrived at once, under the new message and with the wrong times.

The work first removes the likely trigger, then recovers every drop, adds a periodic check,
and corrects the history of delayed output. All five orders ship in one pull request,
together with the [OpenCode plugin reload](../opencode-plugin-reload/plan.md) orders.

## Root cause

1. `durableAgentEventIdentity` rejected a frame without a delivery identity, and the stream
   processor closed the connection.
2. `handleUpdatesStreamDrop` does not schedule a re-attach after a processing failure.
3. `handleStreamDisconnectWithAttempt` ignores the drop when the last prompt has settled.
4. The next user message reconnected the stream after it had opened its own turn. Replayed
   rows took that turn and the time of replay.

## Evidence

- Logs at 18:00:31 UTC on 2026-12-30 show the identity error, the disconnect, and
  `ignoring stream disconnect for superseded prompt generation`. No reconnect follows.
- Raw ACP frames show agent activity at 18:53 to 18:59 and at 19:54. The delivery inbox
  received sequence 15911 at 18:00:17 and 15912 at 21:00:13.
- A temporary client test showed that a late reply reaches the event handler as type
  `response` without an identity. The test was removed.
- **Not proven:** the log does not name the frame that was rejected. Task 01 fixes the
  reproduced path and logs the type. Tasks 02 and 03 recover from any other source.

## Scope

### In scope

- Late replies, recovery after any durable stream drop, and the periodic check.
- Original times and separate turns for delayed output.

### Out of scope

- Legacy delivery, existing history, and new UI controls.
- Host overload, which delayed the status checks of many agents at the same time.
- Publication is deferred to the assigned PR step.

## Technical approach

The [system design](../../specs/platform/system-design/agent-stream-continuity.md) defines each boundary. The approach reuses the exclusive
re-attach, journal replay and normal agent-started turns. It adds no table, setting or web
component.

Two simpler options are not sufficient. A periodic check alone would retry a permanently
failing event without end. A new turn assignment rule during replay would be needed in both
the repository and the orchestrator; catching up before the message uses the existing path.

| Delivery | Behavior | Evidence |
| --- | --- | --- |
| Durable, any provider, local | Full behavior | Unit tests and browser journey |
| Durable, remote executor | Same; the executor keeps transport ownership; clock skew is ignored | Unit tests; live executors not tested |
| Durable, older agentctl | Recovers; delayed output uses the receipt time | Unit test |
| Legacy or passthrough | Unchanged | Existing tests |

## ASCII UI preview

UI-01: Conversation after a stream gap. Entry point: a task conversation where the agent
worked during the gap and the user then sent a message. No component or copy changes.

Before:

```text
You          21:00  continue polling the CI
Agent        21:00  Fixed a flaky test, opened a PR
                    Main CI is green
                    Main advanced, CI is running
```

After:

```text
Agent turn   18:53  Fixed a flaky test, opened a PR
Agent turn   19:54  Main CI is green
You          21:00  continue polling the CI
Agent        21:00  Main advanced, CI is running
```

Desktop and phone use the same order. The order, the separate turns and the times are
required by AC 002.1 and 002.2. Spacing and labels are illustrative.

## Tests

| Criteria | Evidence |
| --- | --- |
| 001.1, 001.3, 001.5 | Task 02 lifecycle tests |
| 001.2 | Task 01 client tests |
| 001.4, 001.5 | Task 03 lifecycle tests |
| 002.1, 002.4 | Task 04 server, processor, repository, service and orchestrator tests |
| 002.2 | Task 02 orchestrator test, Task 05 browser journey |
| 002.3 | Task 05 lifecycle, orchestrator and handler tests |

## E2E tests

`stream-gap.spec.ts` (chromium) and `mobile-stream-gap.spec.ts` (mobile-chrome) share one
helper. They cover 001.1, 002.2 and 002.3 with and without a user message.

## Work orders

- [x] [Task 01: Discard late replies](task-01-late-replies.md)
- [x] [Task 02: Recover the stream after any drop](task-02-recover-after-drop.md)
- [x] [Task 03: Check for agents without a stream](task-03-stream-check.md)
- [x] [Task 04: Keep the original event time](task-04-event-time.md)
- [x] [Task 05: Catch up before a user message](task-05-catch-up-and-journey.md)

The orders run in sequence. They share lifecycle files.

## Verification results

Passed: lifecycle (also with the race detector for stream recovery), orchestrator, message
handler, task repository and service Go tests, the Go lint of changed packages, and the
desktop and phone stream gap journeys. Not run: PostgreSQL paths, because no
`KANDEV_TEST_POSTGRES_DSN` is available. Each work order holds the evidence.

## Risks

- **Separate turns during replay.** The code calls subscribers in order, but no test proves
  that two replayed wakes stay separate. Task 02 tests this first. If it
  fails, the design needs a revision.
- **Readers of `created_at`.** Pages after a cursor and unread state can assume arrival
  order. Task 04 must check them.
- **Up to five seconds of wait** when a message is sent during a gap. A connected session
  has no wait.
- **Retry of a bad event.** The limit of three prevents a loop.
