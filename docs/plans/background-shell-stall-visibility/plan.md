---
created: 2026-12-24
status: implemented
requirements:
  - REQ-AGENTS-AGENT-STALL-RECOVERY-001
  - REQ-AGENTS-COPILOT-BACKGROUND-SHELLS-001
  - REQ-AGENTS-BACKGROUND-WORK-002
system_design:
  - ../../specs/agents/system-design/agent-stall-recovery.md
  - ../../specs/agents/system-design/copilot-background-shells.md
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation Plan: Background shell stall visibility

## Overview

Explain why a turn is still running when its agent looks finished. Task 01 makes
the stall notice work after every silence for all agents. Task 02 shows Copilot
background shells and names them in the notice. Task 01 is first because it helps
every provider and does not depend on provider text.

## Evidence and root cause

A Copilot session posted its final message at 13:29:09 and stayed `RUNNING` for
over 40 minutes. A background `git ls-remote` had been stuck since 13:06:59.
Copilot kept the ACP prompt open. The UI showed no job and no notice.

| # | Root cause | Evidence |
| --- | --- | --- |
| 1 | The stall watchdog reports once per prompt generation. An earlier slow command used the only notice. Later activity hid it. | Notice at 13:19:42 and none after 13:29. `stallReported` in `waitForPromptDone` and `reported` in `checkDispatchedPromptStalls` never re-arm. |
| 2 | Copilot has no detached-shell recognizer. | The raw frame at 13:07:41 names shell `394` as still running. The session has zero `task_session_background_work` rows. |

Kandev cannot safely complete the turn. In other local sessions Copilot resumed
the same prompt when its shell ended, once after 71 minutes.

## Scope

### In scope

- One notice per silence for waiting and dispatch-only prompts.
- Copilot background shell launch, settlement, count, and notice copy.

### Out of scope

- Automatic cancellation, process termination, or forced turn completion.
- A Stop control for one Copilot shell, because ACP exposes no such operation.
- Copilot shells started with `detach: true`.
- Changes to Claude, Codex, OpenCode, or Cursor recognizers.

Publication is deferred to the assigned PR step.

## Technical approach

- `session.go`, `manager_dispatched_stall.go`: compare the snapshot's existing
  activity epoch with the last reported epoch. No new timer or setting.
- `dialect_copilot_shell.go`: parse the final status line and track shells by ID.
- `adapter_tools.go`: stamp the launch and settle it from later shell results.
- `opencode_plugin_claims.go`: retire old shell correlations only at a successful
  native-session generation change; scope shell IDs to their session.
- `event_handlers_stall.go`: select background-command copy from `turnActivity`.

This reuses current storage, events, UI, and cancellation. No schema change is needed.

### Provider compatibility

| Provider | Can a job hold the prompt open? | Jobs shown today | Effect of this plan |
| --- | --- | --- | --- |
| Copilot ACP | Yes, observed | Subagents only | Tasks 01 and 02 |
| Claude ACP | Not observed; no local sessions. Existing contracts describe shells that outlive the turn. | Shells, subagents, monitors | Task 01 |
| Codex ACP and app-server | Not observed. None of 145 local `codex-acp` shells outlived its turn. | Shells and subagents | Task 01 |
| OpenCode ACP | Not verified locally | Shells and subagents | Task 01 |
| Cursor ACP | Not verified for shells | Subagents and shell watches | Task 01 |
| Other ACP agents | Unknown | Varies | Task 01 |

Root cause 1 affects every row. Unsupported result shapes keep current behavior.

## ASCII UI preview

### View A: Silent turn with a background shell, desktop

```text
Before                               After
+--------------------------------+   +------------------------------------------+
| Pushed the agreed fixes...     |   | Pushed the agreed fixes...               |
|                                |   | Still waiting on a background command.   |
| Working... 1h 9m               |   |                            [Cancel turn] |
|                                |   | Working... 1h 9m                         |
|                                |   | ( Background 1 )                         |
| [ Queue instructions...      ] |   | [ Queue instructions...                ] |
+--------------------------------+   +------------------------------------------+
```

### View B: Same state, phone

```text
+------------------------------+
| Pushed the agreed fixes...   |
| Still waiting on a           |
| background command.          |
| [Cancel turn]                |
| Working... 1h 9m             |
| ( Background 1 )             |
| [ Queue instructions...    ] |
+------------------------------+
```

### View C: The Copilot shell reports a failure

```text
Desktop and phone, on the original shell card:

Check the remote
Exit code 3
```

The notice and pill are existing components. Structure and copy are required.
Spacing is illustrative. Cancel turn keeps its 44px minimum target.

## Tests

| Criteria | Evidence |
| --- | --- |
| STALL-RECOVERY-001.2, .8, .15 | `stall_acceptance_test.go`, `dispatched_prompt_stall_test.go` |
| STALL-RECOVERY-001.3 | `event_handlers_stall_test.go` |
| COPILOT-BACKGROUND-SHELLS-001.1 to .3 | `copilot_background_shell_test.go` with a sanitized captured fixture |
| COPILOT-BACKGROUND-SHELLS-001.4 | Task 02 browser journey |
| BACKGROUND-WORK-002.2 | `TestCopilotBackgroundShellCorrelationSurvivesFailedTransition` |

## E2E tests

- Repeated silence: `helpers/silent-prompt-stall.ts`, through the existing desktop
  and phone stall specs.
- Copilot shell: `copilot-background-shell.spec.ts` in `chromium` and
  `mobile-copilot-background-shell.spec.ts` in `mobile-chrome`.

## Work orders

- [x] [Task 01: Repeat the stall notice after each silence](task-01-rearm-stall-notice.md)
- [x] [Task 02: Show Copilot background shells](task-02-copilot-background-shells.md)

## Decisions

- 2026-12-24, implementation: Copilot tracking does not use the
  `backgroundlaunch` registry named in the first draft. Settlement arrives through
  a different tool call and needs session state. No criterion changed.

## Verification results

See Results in each work order.

## Risks

- Copilot's status line is text and can change. Unknown text fails closed, and
  Task 01 still shows the generic notice.
- A long turn can store several hidden notices. The rate is at most one per five
  silent minutes.
- Canceling a Copilot turn can leave its shell running. The notice must not
  promise that it stops.
