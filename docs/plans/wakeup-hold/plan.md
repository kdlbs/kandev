---
created: 2026-12-24
status: in_progress
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-001
  - REQ-AGENTS-WAKEUP-HOLD-002
  - REQ-AGENTS-WAKEUP-HOLD-003
  - REQ-AGENTS-WAKEUP-HOLD-004
  - REQ-AGENTS-COPILOT-BACKGROUND-EVENTS-001
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
  - REQ-AGENTS-BACKGROUND-WORK-008
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
  - ../../specs/agents/system-design/copilot-background-events.md
  - ../../specs/tasks/system-design/session-turn-settlement.md
  - ../../specs/agents/system-design/background-work-opencode.md
legacy_specs: []
---

# Implementation Plan: Keep agents stopped after Stop

## Overview

Stop will keep every managed agent idle until the user continues. Kandev blocks and
explains wakeups, and lets the user end commands that Stop left running.

PR #6174 is in the package base and provides Copilot background-shell tracking.
Task 01 extends that tracking with Copilot native completion events. Task 02 makes
the existing Copilot stop path work for all agents; task 03 uses it to enforce
the hold, which fixes the reported problem. Task 04 adds the controls and task 05
adds command control.

## Evidence

On 2026-12-24 a Copilot session was stopped at 15:32 UTC while `scripts/pr-await`
ran in a background shell. The shell ended at 16:08 and restarted the agent. Stop at
16:27 was acknowledged but ignored, and tool calls continued at 16:28 and 16:29.
The running build predated #6152, which fixes only that second Stop, and only for
Copilot. Main still allows the first wakeup.

A probe of Copilot 1.0.129 reproduced both behaviors. The
[design](../../specs/agents/system-design/wakeup-hold.md#evidence) lists the results.

## Decisions

2026-12-24. The user required one behavior for any ACP client and server, common
background-job records, no wakeup after Stop even for undetected work, and an alert.
The user accepted holding by default on every Stop, including OpenCode. This
supersedes the opt-in choice in
[the OpenCode plan](../opencode-background-stop/plan.md#decisions).

## Scope

### In scope

- Hold, wakeup guard, restart recovery and confirmed Stop for all managed agents.
- Shared controls, alert, command listing and command stop.
- Copilot native shell completion.

### Out of scope

- Terminal passthrough sessions, a setting to disable the hold, and new notifications.
- Upstream agent or ACP changes.
- Publication is deferred to the assigned PR step.

## Technical approach

Enforce the rule once, at `recordActivity` in the lifecycle manager, where every
agent's own turn becomes visible. Persist one session metadata value. Reuse process
retirement from #6152, event buffering from idle suspension, and the existing
background-work action route. This needs no new table, service or polling loop, and
does not depend on detecting work.

| Provider | Hold | Early native block | Stop on its own turn | Resume |
| --- | --- | --- | --- | --- |
| OpenCode with plugin | Guard | Model and tool calls | Native confirmation | Native |
| Claude ACP | Guard | Kandev-scheduled prompts | Reported turn end, else retire | Native |
| Copilot | Guard | None | Retire | Native |
| Custom and other ACP | Guard | None | Reported turn end, else retire | Native where supported |
| Droid | Guard | None | Same | New conversation, stated in the alert |
| ACP v2, Codex app-server | Guard | None proven | Reported turn end, else retire | Prove in task 02 |
| Terminal passthrough | Not covered | None | Unchanged | Unchanged |

## ASCII UI preview

UI-01. Composer after Stop, desktop. AC-AGENTS-WAKEUP-HOLD-004.1, .2.

```text
[2 Background Jobs] [|| Wakeups paused | Allow wakeups]
                     Jobs keep running, but they cannot restart the
                     agent. Send a message to continue.
+--------------------------------------------------------------+
| Message...                                            [Send] |
+--------------------------------------------------------------+
```

UI-02. Composer after a blocked wakeup, desktop. AC-AGENTS-WAKEUP-HOLD-002.3, .4, .6 and 004.3.

```text
+--------------------------------------------------------------+
| (!) Background work tried to restart the agent.              |
|     Kandev stopped it.                                       |
|     Latest finished job: scripts/pr-await 6171 (exit 0)      |
|     Started before it stopped: Read PR checks [Resume agent] |
+--------------------------------------------------------------+
[1 Background Job]
+--------------------------------------------------------------+
| Message...                                            [Send] |
+--------------------------------------------------------------+
```

Unknown cause replaces the job line with "Kandev could not identify the job."
The started line appears only when a tool call began. An agent without resume adds
"Your next message starts a new agent conversation."

UI-03. Phone, held state after a tap, then blocked. AC-AGENTS-WAKEUP-HOLD-004.2, .3, .5.

```text
[2 Jobs] [|| Wakeups paused]      | (!) Background work tried  |
----------------------------      |     to restart the agent.  |
Wakeups paused           [x]      |     Kandev stopped it.     |
Jobs keep running, but they       |     Latest finished job:   |
cannot restart the agent.         |     scripts/pr-await 6171  |
[      Allow wakeups       ]      | [      Resume agent      ] |
```

UI-04. Job detail while held. AC-AGENTS-WAKEUP-HOLD-003.1 to .4. Phone uses the
existing full-height detail with the same action order.

```text
Running   scripts/pr-await 6171                [Stop command]
Not reported by the agent. Output unavailable.
```

When processes cannot be inspected, the overview shows
"Kandev cannot check for other running commands here."

Order, grouping and actions are requirements. Spacing and icons are illustrative.
The chat is the only scroll owner. Phone targets are at least 44px.

## Tests

| Criteria | Evidence |
| --- | --- |
| Copilot events 001.1 to .4 | `apps/backend/internal/agentctl/server/adapter/transport/acp/copilot_native_completion_test.go`: `TestCopilotNativeShellCompletion`; `apps/backend/internal/agent/runtime/lifecycle/copilot_native_completion_test.go`: `TestCopilotNativeShellCompletionSettlesCancelledTurnWithoutStartingNewTurn` |
| Turn settlement 002.12, .13 | `manager_interaction_agent_started_test.go`: `TestAgentStartedCancel`; `TestSendNowAgentStarted` |
| Hold 001.1 to .7, 002.1, .2, .5 | `manager_wakeup_hold_test.go` and `wakeup_hold_test.go`: `TestWakeupHold_*` |
| Hold 002.3, .4, .6 and 004 | `TestWakeupHoldActions`; `wakeup-hold.test.tsx` |
| Hold 003 | `groups_test.go`; `turn_process_group_test.go` |

## E2E tests

| Flow | File | Project |
| --- | --- | --- |
| Stop, blocked wakeup, reload, resume, allow | `tests/task/wakeup-hold.spec.ts` | chromium |
| Same on phone | `tests/task/mobile-wakeup-hold.spec.ts` | mobile-chrome |
| Stop a surviving command | `tests/task/wakeup-hold-commands.spec.ts`, `mobile-wakeup-hold-commands.spec.ts` | both |
| Inspect OpenCode background work | `tests/task/opencode-background-work.spec.ts`, `tests/task/mobile-opencode-background-work.spec.ts` | chromium, mobile-chrome |
| Resume after saved-settings recovery | `tests/session/session-resume-settings-recovery.spec.ts`, `tests/session/mobile-session-resume-settings-recovery.spec.ts` | chromium, mobile-chrome |

## Work orders

- [x] [Task 01: Settle Copilot shells from native events](task-01-copilot-completion.md)
- [x] [Task 02: Confirm Stop for every agent-started turn](task-02-confirm-stop.md)
- [x] [Task 03: Hold sessions after Stop and block wakeups](task-03-hold-guard.md)
- [x] [Task 04: Show the hold and resume the agent](task-04-hold-controls.md)
- [x] [Task 05: List and stop commands left running](task-05-stop-commands.md)

Task 03 has no start dependency and finishes after Task 02; its final evidence
must follow Task 02 because both change the Stop path. Task 05 also has no start
dependency and finishes after Task 04. Implement Task 05 after Task 04 for its UI
and fixture, then refresh both final evidence sets because they share action,
locale, and public-doc files.

## Verification results

The branch is rebased onto `origin/main` at `2d07ee808d`. Tasks 01–05
are implemented with current receipts. Copilot `system.notification` completion
settles only the matching tracked shell once; lifecycle projection keeps the
cancelled turn Ready and held, without adding turn content or releasing the
hold. Stop honors the configured completion path. Automatic `agent_started`
turns, deferred `prompt_ensure`, and SSH recovery cannot restart a held session;
only an accepted user prompt releases the hold. The recovery regressions from
#6201, #6198 and #5812 pass. The process matcher treats versioned and aliased
npx cache binaries as uncertain and excludes orphaned npx-cache processes when
npx-based MCP servers are configured.

The #6174 shard-16 recovery failure was a bootstrap history ownership race: a
delayed identified failure could be committed before a turn owner existed, then
replayed after a successor turn appeared. The repair correctly avoided attaching
that failure to the successor but also skipped persisting its lifecycle history
row. The backend now persists the identified status without a turn owner when
ownership is ambiguous, and the desktop and phone E2E checks still require the
`session-recovery-resolved` row alongside saved-override and ACP-identity
assertions. Fresh builds passed 7 desktop and 5 phone E2E tests, including
wakeup hold, surviving-command stop, OpenCode background work, and recovery.
The reported #6174 lint job was cancelled before its steps and has no lint
diagnostic; local web lint passes. Main run `51862427766` was cancelled without
jobs.

Focused Task 01–05 backend checks, `go vet`, Linux/Windows cross-builds in
Docker, related web Vitest, i18n, lint, typecheck, E2E, `gofmt`, and diff checks
passed. The `make build-cross` host attempt fails because macOS Apple clang
cannot cross-compile Linux cgo; the required Linux and Windows builds passed in
Docker. The full Vitest run had 9 failures (36,470 passed, 4 skipped); those
host-dependent cases were reproduced on clean main. The broad changed-package
sweep had 103 exact test failures in `lifecycle` (30), `agentctl/server/api`
(5), `agentctl/server/process` (6), `backendapp` (13), `task/handlers` (1),
and `task/service` (48). Each failure reproduced on a clean checkout of
`origin/main` and on this branch; `orchestrator` and SQLite passed. There were
no feature-only failures. The full comparison is recorded in
`~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/clean-main-exact-tests-independent/summary.tsv`
and `~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/backend/feature-exact-tests-final/summary.tsv`; Vitest results are in
`~/.cache/kdev-control/runs/wakeup-hold/final/post-rebase/web/main-382/summary.tsv`.
Fresh desktop and phone captures were inspected and are referenced in Tasks 04
and 05. `python3 scripts/lint-spec-files.py --all` and
`python3 scripts/list-docs.py validate` passed (524 decisions and 2,461
specifications validated). The formatter-backed implementation handoff against
`origin/main` returned `action=complete`, identity
`f46422002367503b899d219de4ea41ec0a1bebda0adf3a78f3aa9c1aeb0aeb75`.

## Risks

- Kandev sees a wakeup at its first output, so one tool call can start.
- Stopping an agent process can end its remaining jobs.
- A guard error could block a user's prompt. Task 03 races both paths.
- A wrong process match could end unrelated work. Task 05 refuses any doubt.
- Copilot native event delivery is runtime-qualified; older runtimes continue to
  use shell-result recognition.
