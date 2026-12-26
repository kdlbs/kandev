---
created: 2026-12-24
status: implemented
requirements:
  - REQ-TASKS-TERMINAL-TARGET-004
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Terminal reconnect readiness

## Overview

A waiting terminal connects soon after its workspace is ready, says "Starting
workspace…", and stops work in hidden pages. Task 01 fixes scheduling in the
browser and is useful alone. Task 02 adds the explicit not-ready outcome, its
label, and the readiness wake, then proves the complete journey.

## Evidence

- **Current loop.** A temporary fake-timer test ran the unmodified
  `ws-reconnect.ts` from `92c6d383c6`. In a hidden page it made 724 attempts in
  one hour. With readiness 14.6 s after mount it connected 4,850 ms later. Both
  assertions failed as intended. The test was not added to the repository.
- **Production log.** Across 322 requests for one terminal, 188 gaps were about
  60 s and 21 were about 5 s. One series grew 6.0, 9.0, 13.4, 20.1, 41.3 s. The
  page timer stops at 5 s, so it cannot produce that series. The 503 responses
  took about 6 ms.
- **Firefox source.** `WebSocketChannel.cpp` delays reconnects per target: 200 to
  399 ms at first, 1.5 times per failure, 60 s maximum. A successful connection
  removes the record. This matches the log. The log has no user agent, so the
  browser is an inference. Hidden-tab timer throttling can also cause 60 s gaps.
- **Close visibility.** In Chromium a 503 handshake produced close code 1006 with
  no reason. An accepted upgrade produced `1013/workspace_not_ready`.

## Scope

### In scope

- Reconnect scheduling for shell and agent terminals in `ws-reconnect.ts`.
- The `workspace_not_ready` outcome for environment terminals.
- "Starting workspace…" feedback on desktop and phone, in every locale.
- Wake on `session.agentctl_ready`.

### Out of scope

- Why an idle workspace is not restarted, and its missing workspace path. The
  sibling task "Terminal 503s until idle task workspace restarts" owns that.
- The main `/ws` connection, Quick Terminal, and login terminals.
- New readiness events, endpoints, settings, or feature flags.
- Publication is deferred to the assigned PR step.

## Technical approach

- `components/task/ws-reconnect.ts`: lower the cap to 2 s. Add the visibility and
  focus listeners inside `startReconnectLoop`. Return a handle with `stop` and
  `wake`. Reuse the listener pattern of `task-navigation-recovery-clock.ts`.
- `terminal_handler.go`: pass the close code to `closeUnavailableTerminal` and use
  it for the two not-ready sources in the design. `startUserShellProcess` must
  keep the error identity instead of only its text.
- `use-passthrough-terminal.ts` and `passthrough-terminal.tsx`: track the waiting
  state and select the readiness observation. Both files have 625 lines, so put
  the new logic in a small focused hook.

This is the smallest sufficient change. A lower cap alone leaves the Firefox
delay. An HTTP readiness probe would add an endpoint and a second polling path.

## ASCII UI preview

### UI-01: Shell pane, workspace not ready

Entry: desktop task terminal panel, or phone task navigation to Terminal.

```text
Desktop, current                 Desktop, proposed
+-----------------------------+  +-----------------------------+
| Terminal 1  +               |  | Terminal 1  +               |
+-----------------------------+  +-----------------------------+
|                             |  |                             |
|  (o) Connecting terminal... |  |  (o) Starting workspace…    |
|                             |  |                             |
+-----------------------------+  +-----------------------------+

Phone, proposed
+---------------------+
| Task header         |
+---------------------+
|                     |
| (o) Starting        |
|     workspace…      |
|                     |
+---------------------+
| existing key row    |
| existing bottom nav |
+---------------------+
```

Required: the same centered loading component, full-pane cover, and stable label
between attempts (AC-TASKS-TERMINAL-TARGET-004.3). Text wrapping is illustrative.
There are no new controls, scroll owners, or touch targets. The phone composition
is unchanged. The nearest shipped exemplar is `PanelLoadingState` in the same
pane. "Connecting terminal..." remains for other failures.

## Tests

| Criteria | Evidence |
| --- | --- |
| 004.1, 004.4, 004.5, 004.7 | `use-passthrough-terminal.test.ts`, `startReconnectLoop scheduling` |
| 004.2, 004.8 | `terminal_not_ready_test.go`, `TestNotReadyTerminalClosesWithReason` |
| 004.3 | `terminal-waiting-state.test.tsx` and both E2E specs |
| 004.6 | `terminal-waiting-state.test.tsx` |

## E2E tests

`terminal-workspace-not-ready.spec.ts` (`chromium`) and
`mobile-terminal-workspace-not-ready.spec.ts` (`mobile-chrome`) share one helper.
It answers terminal sockets with `1013/workspace_not_ready`, then connects them to
the real server. The Go test proves the real gateway frame. The journey covers
the label, no attempts while hidden, and a usable shell on return
(AC-TASKS-TERMINAL-TARGET-004.3, .4, .5).

## Work orders

- [x] [Task 01: Bounded and visible reconnect scheduling](task-01-reconnect-scheduling.md)
- [x] [Task 02: Workspace not-ready outcome](task-02-not-ready-outcome.md)

## Verification results

Both orders are complete. Each order's Results section holds its evidence.

- The focused gateway tests and five focused web test files (61 tests) pass.
- The desktop and phone journeys pass with zero retries.
- The reconnect loop, waiting label, and gateway cases failed first on the
  previous code.
- Format, typecheck, web lint, i18n, and document checks pass. Go lint runs in CI.
- Firefox was not run locally.

## Risks

- The sibling task can edit the same gateway handler. Rebase and rerun the
  gateway tests if it merges first.
- Firefox is not installed on the development host. Its behavior is supported by
  source and logs, not by a local run.
- A readiness event can precede a usable workspace path. The 2 s attempts cover it.
- Failed handshakes during a backend outage stay subject to the Firefox delay.
