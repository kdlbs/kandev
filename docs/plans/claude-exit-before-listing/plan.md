---
created: 2026-12-29
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-010
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/acp-v2-preview.md
legacy_specs: []
---

# Implementation Plan: Settle Claude jobs that exit before they are listed

## Overview

Clear a Claude background job when its command exits before Claude lists it.
One adapter correction and its regression tests form a single work order.

## Evidence and root cause

On 2026-12-29 a session showed one running job for over 1h 39m. Its command,
`(make test-web ...) & echo started`, used `run_in_background`, so the tracked
shell exited at once. Raw ACP v2 frames at 19:56:50 UTC show the terminal's
`exitStatus: {}` before the launch call's `completed`. No
`state_update.background` list ever named the terminal. Five other jobs in the
session reported `completed` first and settled normally.

The launch update creates a `running` row in the orchestrator.
`projectBackgroundEntityUpdate` in `acpv2/background_work.go` forwards an exit
only when a background record exists, and only a background list creates one.
The exit is dropped. Later empty lists affect listed records only, so the row
stays at revision 1 until the agent process ends.

A temporary wire test replayed launch then exit and received no background
update. It was removed after the run.

This violates AC-AGENTS-BACKGROUND-WORK-002.2 (reordered observations) and
AC-AGENTS-BACKGROUND-WORK-010.6 (tool-scoped exit). No requirement changes.

## Scope

### In scope

- Settle a launched Claude shell from an exit that precedes listing.
- Prove that the later launch completion does not reopen it.

### Out of scope

- Tracking processes that a command detaches itself with `&`. The bridge reports only its own shell.
- Settling jobs from an empty background list.
- A database repair. Rows already stuck settle when their agent process ends (AC-AGENTS-BACKGROUND-WORK-010.1).
- UI changes.
- Publication is deferred to the assigned PR step.

## Technical approach

In `projectBackgroundEntityUpdate`, when no record exists for a terminal update,
call `projectBackgroundRecord` with `listed=false` if the new helper confirms a
Claude launch: exit set, bound `sourceCallID`, and a retained
`state.toolPayloads` entry whose background work is a detached, open shell.

Persistence needs no change. Exact matching already maps `shell:<call>` to the
launch row, and `applyWorkloadObservationPrecedence` keeps terminal state. This
is simpler than creating records at launch, which would alter activity
reporting for every job.

| Provider | Shape | Behavior | Evidence |
| --- | --- | --- | --- |
| Claude ACP v2 | Detached launch, exit before list | Settle | New wire test |
| Claude ACP v2 | Listed, then exit | Unchanged | Existing wire tests |
| Claude ACP v2 | Foreground or unbound terminal | No job | New negative cases |
| Other ACP v2 agents | Any unlisted exit | No job | New negative case |
| Claude ACP v1 | Exit before launch completion | Already settles | Temporary probe on 2026-12-29 |

On ACP v2, only Claude and the mock agent create a job from the launch call.
Probes for Codex, OpenCode, Copilot, Cursor and OMP created none, so their
jobs come from background lists and cannot be left open by this order. The
rule stays Claude-only because persistence joins a launch row to its terminal
for verified Claude shells alone.

## Tests

- AC-AGENTS-BACKGROUND-WORK-002.2 and 010.6: `TestWireClaudeExitBeforeListing` in `acpv2/updates_test.go`. It must fail before the correction.
- AC-AGENTS-BACKGROUND-WORK-002.2 and 010.6: `TestClaudeExitBeforeLaunchCompletes` in `orchestrator/claude_background_terminal_projection_test.go`, through persistence and publication. This guards existing downstream behavior and is expected to pass before the correction.

## E2E tests

No new browser test. The interface receives the same `ended` row as today, which
`claude-background-terminal-exit.spec.ts` and its mobile counterpart cover for
AC-AGENTS-BACKGROUND-WORK-010.5 and 010.6. The new tests cover the frame order.

## Work orders

- [x] [Task 01: Settle an exit that precedes listing](task-01-settle-early-exit.md)

## Verification results

2026-12-29, all passed:

- `go test -trimpath ./internal/orchestrator/... ./internal/agentctl/server/adapter/...`
- `scripts/lint-go-changed` on the changed Go files
- `python3 scripts/list-docs.py validate`
- `python3 scripts/lint-spec-files.py --all`
- `git diff --check`

## Risks

- An overly broad condition would list foreground commands as jobs. The negative cases guard this.
