---
created: 2026-12-23
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-003
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/acp-v2-preview.md
  - ../../specs/tasks/system-design/session-turn-settlement.md
legacy_specs: []
---

# Implementation Plan: Fix Claude sessions stuck running and background jobs

## Overview

End turns that only compacted context, so idle sessions stop showing as working.
Show each Claude background job once, name it by its description, and let users
stop it. Task 04 is independent and more urgent, so do it first. Tasks 01 to 03
run in order because names and Stop act on the merged row.

## Evidence and root cause

On 2026-12-22 a session showed three running jobs while Claude's own
`state_update.background` listed one. Two launches each had two stored rows:
`toolu_X` and `shell:toolu_X`. One launch row stayed `running` after its
`shell:` row ended at 23:07:13 UTC.

Both jobs were launched in turns that Claude started itself and outlived those
turns. Their events have no prompt generation or submission ID. With no active
turn, `handleBackgroundWorkUpdatedEvent` stores an empty origin.
`claudeShellAliasIDs` then refuses to resolve the pair. The eight other jobs had
an origin on every update and stayed merged.

A temporary service test recorded launch, running and ended updates. With the
launch origin it returned one ended row. With an empty origin it returned a
running launch row and an ended `shell:` row. By inspection, a different active
turn also fails, in `claudeShellObservationOriginMatches`; task 01 proves this.

Read-time repair accepts only `legacy` provenance, so these verified pairs
remain split until the agent process ends.

### Sessions stuck running after compaction

Session `f96b8449` showed "Working" for over two hours. The bridge compacted it
54 minutes after its last request. Raw frames on 2026-12-22 show `running` at
21:41:52, compaction `completed` at 21:42:23, then `idle` with `end_turn`.
Kandev opened a turn from the compaction and never completed it. Session
`26053389` did the same at 00:07:43 on 2026-12-23.

`isUnsolicitedForegroundUpdate` in `acpv2/updates.go` accepts messages and active
tools but not `CompactionUpdate`, so the idle report settles nothing. A temporary
wire test with these frames timed out waiting for the completion. While stuck,
the composer queues messages and the task cannot move to Review.

By inspection, `handleAgentReady` evaluates `on_turn_complete` for these
completions, so arming activity alone could advance an idle task's workflow.

## Scope

### In scope

- Settle compaction-only turns without advancing the workflow.
- Prove that Stop releases sessions that are already stuck.
- Merge exact launch and terminal pairs regardless of the update's origin.
- Repair retained verified pairs on read.
- Use Claude's description as the job name.
- Stop one job from the existing desktop and phone details.

### Out of scope

- Exit codes. The bridge sends an empty exit status; that needs an upstream change.
- Stop for subagents, Monitors, ACP v1 or other providers.
- Disabling or rescheduling the bridge's idle compaction.
- An automatic sweep of stuck sessions; Stop or an agent restart releases them.
- A Stop control in the chip summary or overview rows.
- Publication is deferred to the assigned PR step.

## Technical approach

1. In `task/service/background_work_alias*.go`, reuse
   `claudeShellTerminalMatchesLaunchCall` semantics to recognize an exact match
   before the origin checks. Extend `claudeShellAliasCandidates` to verified pairs.
2. In `acpv2/background_work.go`, read the description from
   `projection.tools[sourceCallID].RawInput`. Keep it over a command-only title
   in `buildBackgroundWorkloadModel`.
3. In `acpv2`, retain the terminal cancel capability, declare `stop`, and
   implement `BackgroundWorkProvider`. The service, receipts, HTTP route and
   Stop buttons already exist for Codex.

4. In `acpv2/updates.go`, arm activity from live compaction and mark cycles that
   had nothing else. Carry the marker through the lifecycle ready payload and take
   the existing no-workflow branch in `handleAgentReady`.

This reuses the current merge writer and action path. It adds no table, setting,
endpoint or component.

| Provider | Identity and capability | Behavior | Evidence |
| --- | --- | --- | --- |
| Claude ACP v2 | `shell:<call>` and `cancel` | Merge, name, Stop | Tasks 01 to 03 |
| Claude ACP v2, cancel absent | `shell:<call>` | Merge and name, no Stop | Task 03 negative case |
| Claude ACP v1 | Launch ID only | Unchanged | Existing adapter tests |
| Other ACP v2 agents | Unverified source | No merge, Stop not declared | Task 03 negative case |
| Codex app-server | Native process | Unchanged | Existing action tests |

### SDK prerequisite

`experimental/v2` in `kdlbs/acp-go-sdk` decodes the capability but has no
`terminal/cancel` request, and its connection is private. Add one typed
`CancelTerminal` method in that Kandev-owned fork and update the `replace` line
in `apps/backend/go.mod`. Bridges 0.109.0, 0.117.1 and 0.119.2 contain the
advertisement; the request handler was read in 0.109.0 and 0.119.2.
Only task 03 depends on this.

## ASCII UI preview

UI-01. Running-work summary, desktop popover and phone drawer.
AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1 and 001.2.

```text
Before                                 After
Running work (3)                       Running work (1)
[Shell] cd /root/.kandev/tas...  >     [Shell] Wait for all checks on f...  >
[Shell] cd /root/.kandev/tas...  >     [View all work]
[Shell] cd /root/.kandev/tas...  >
[View all work]
```

UI-02. Job detail with Stop. AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3.
The error line appears only after a failed Stop.

```text
Desktop tab                            Phone, full height
[Shell] [Running]        [Stop]        [<] Wait for all checks...   [x]
Command: cd /root/... && ...           [Shell] [Running]     [Stop 44px]
(!) Could not stop this job            Command (wrapped)
Output                                 (!) Could not stop this job
poll 14 (+907s): 8 passed ...          Output (scrolls)
```

UI-03. Chat after an idle compaction, desktop and phone.
AC-TASKS-SESSION-TURN-SETTLEMENT-002.11. No new controls.

```text
Before                                 After
Context compacted            [ok]      Context compacted            [ok]
Working... 2h 24m 51s
[Queue instructions...      ] [Stop]   [Continue working...       ] [Send]
```

One row per job, the name order and Stop's placement are required. Spacing and
error wording are illustrative; reuse existing localized copy.

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1 | `TestClaudeShellExactTerminalOwnsLaunchOrigin`, `TestClaudeShellVerifiedPairRepair` in `background_work_identity_test.go` |
| 002.2 | Existing `TestClaudeShellAliasFences` and legacy repair tests stay green |
| 001.2 | `TestWireBackgroundShellUsesLaunchDescription` in `acpv2/updates_test.go` |
| 001.3, 003.1, 003.3 | `TestWireBackgroundShellStop` in `acpv2/background_work_action_test.go` |
| 002.11 adapter | `TestWireCompactionOnlyTurnSettles` in `acpv2/notification_recovery_test.go` |
| 002.11 lifecycle | `TestNativeAsyncCompletionCarriesMaintenanceMarker` in `native_async_turn_identity_test.go` |
| 002.11 workflow, queue, Stop | `TestMaintenanceOnlyCompletion` in `native_async_step_completion_test.go` |

## E2E tests

Extend `acp-v2-notification-recovery.spec.ts` (chromium) and its mobile
counterpart (mobile-chrome) for 002.11.

Extend `apps/web/e2e/tests/session/claude-shell-identity.spec.ts` (Chromium) and
`mobile-claude-shell-identity.spec.ts` (mobile-chrome) through their shared
helper for 001.1 to 001.3.

## Work orders

- [x] [Task 04: End compaction-only turns](task-04-compaction-turns.md) (first, independent)
- [x] [Task 01: Keep one row per Claude shell](task-01-merge-identity.md)
- [x] [Task 02: Name jobs by description](task-02-job-names.md)
- [x] [Task 03: Stop one Claude job](task-03-stop-job.md)

## Verification results

Implemented and verified on `3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2` plus the
current working tree. The SDK fork change is merged on
`kdlbs/acp-go-sdk` main as `6e5770a2bfe2` and pinned as
`v0.13.6-0.20261223003450-6e5770a2bfe2`.

- Focused Go service tests passed for exact-origin merge, verified-pair repair,
  title replay preservation, placeholder fallback, capability withdrawal,
  delisted-target rejection, fences and the full `ClaudeShell|BackgroundWork`
  set (`service-*.log`).
- Focused ACP v2 wire, race and package tests passed for launch descriptions,
  targeted Stop including delisted rejection, compaction classification and
  reply disposition; the compaction ordering rerun passed both reviewer overlay
  probes and cycle-boundary plus armed-activity ordering regressions
  (`review-fix-round3/`: `acpv2-order-overlay.log`,
  `acpv2-leak-overlay.log`, `acpv2-compaction.log`, `acpv2-full.log`,
  `acpv2-race.log`); lifecycle, watcher, orchestrator
  maintenance/settlement/rollback and mock-agent preview tests passed.
- Web background-work Vitest passed 5 files / 63 tests; web typecheck,
  changed-file oxlint `--deny-warnings`, i18n checks and changed Go lint passed.
- Desktop chromium and mobile-chrome Playwright passed the Claude shell
  identity, ACP v2 notification recovery and empty-turn specs on the final
  build, including explicit compaction start gating, phone header title,
  successful/failed Stop, no empty-reply notice live or after reload, and the
  genuine empty-prompt notice. Reviewed desktop/phone captures are retained in
  `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/`;
  the no-UI cycle-scoping and ordering corrections reran focused Go, race, lint
  and plan/doc validation evidence in
  `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix-round3/`.
- Specification catalogs, spec lint, package validation, handoff and
  `git diff --check` passed.

## Risks

- A loose match could settle a sibling. Require full ID equality and keep the fences.
- Stopping a job can make Claude start a follow-up turn. That is normal provider
  behavior and Stop does not suppress it.
- Marking a real turn as maintenance would skip its workflow step. Any other
  activity in the cycle must clear the marker.
- Running agents keep their old agentctl until relaunched, so they can still get
  stuck after an upgrade. Stop remains the recovery.
- The fork change needs a merge in a second repository before task 03 can finish.
