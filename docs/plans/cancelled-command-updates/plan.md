---
created: 2026-12-21
status: done
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
legacy_specs: []
---

# Keep cancelled commands from starting another turn

## Overview

On December 21 (UTC), Codex acknowledged cancellation at 15:16:56.
At 15:41:00 the same native turn reported command completion. Kandev
received running updates then terminal results for two existing shell
records on that cancelled turn. The first update promoted Ready to Running
and opened an empty turn. A second cancellation at 15:41:19 closed it.
The two notices were persisted against different turns.

The 15:41:48 follow-up encountered uncertain delivery after about three
seconds, then waited 30 seconds for readiness. Kandev replaced the execution,
restored the native session and showed text at 15:42:38. The false wake is
confirmed. The reason delivery was uncertain is unproven. Test the complete
sequence before attributing the timeout to the wake.

## Scope

Keep historical output visible without creating foreground work. Prove prompt
admission on the healthy path and preserve safe recovery on the unhealthy path.
No UI changes, history deletion, command termination policy, new timeout,
schema migration or blanket suppression of active tool updates.
Publication is deferred to the assigned PR step.

## Technical approach

Follow the [Tasks requirement](../../specs/tasks/requirements/session-turn-settlement.md)
and [design](../../specs/tasks/system-design/session-turn-settlement.md).
Tasks owns turn creation and follow-up admission. Trace the existing
incremental_shell_projection.go callback into manager_events.go and
event_handlers_streaming.go. Prefer one activity guard using existing
provenance. Confirm the adapter and orchestrator cannot independently
recreate the turn. Keep old output on the same message.

| Input | Handling | Evidence |
| --- | --- | --- |
| Codex ACP durable shell patch with original message | Reconcile only after cancellation | Stored replay and follow-up |
| Other ACP providers using the same patch | Same rule independent of provider | Provider-neutral projection fixture |
| Genuine active update without historical proof | Preserve normal wake eligibility | Existing positive wake tests |
| Missing binding or unresolved delivery | Preserve existing recovery and acknowledgement rules | Uncertain delivery control |

## Tests

One backend journey covers AC-TASKS-SESSION-TURN-SETTLEMENT-002.9 and
AC-TASKS-SESSION-TURN-SETTLEMENT-002.10. Extend incremental_shell_projection_test.go
with TestIncrementalShellCancelledOutput and exercise dispatch through
TestPromptTask_AfterCancelledShellOutput in prompt_idle_session_test.go.
Retain TestWakeup_TurnContentStillFlipsToRunning for
AC-TASKS-SESSION-TURN-SETTLEMENT-002.6.

## E2E tests

Use the real Go projection, lifecycle and session event paths with controlled
agent delivery, persistent reload and a counting prompt receiver. The failure
precedes browser rendering. Desktop and phone consume the same saved history.
No layout, controls or browser-specific logic change.

## Work orders

- [x] [Task 01: Preserve readiness after cancelled command output](task-01-preserve-readiness.md)

## Verification results

- Lifecycle focused suite (`IncrementalShell`, `SettledToolUpdateDoesNotReplaceSuccessorLiveSubmission`,
  `Wakeup_`, `IsAgentReadyForPrompt`, `RecoverAgentPromptStream`) passed,
  including the new cancelled-output, successor, numbered-successor reused-ID,
  replacement, receipt identity/payload stability across settlement and
  successor live-submission protection coverage plus
  `TestWakeup_TurnContentStillFlipsToRunning`.
- Orchestrator focused suite (`LateCancelledShellHistory`,
  `LateTerminalToolUpdate`, `LateSubagentDelivery`, `StatuslessToolUpdate`,
  `SettledToolUpdateBackgroundAccounting`,
  `PromptTask_(AfterCancelledShellOutput|InterruptedUncertainRecoveryDoesNotDuplicateOrReplace|StalePromptStream|ReapsPromptDead)`,
  `EnsureSessionRunning_CancelledContext`) passed; the healthy follow-up
  dispatched once on the original connected execution with no recovery or
  teardown. Historical terminal background frames retired only their matching
  workload and recorded origin evidence without foreground wake or successor
  reuse damage, requiring positive workload matching and preserving successor
  registrations, background holds, and foreground/background ownership under
  same-execution workload-identity mismatches, contradictory monitor task IDs,
  ambiguous plain shell output, and replay while late subagent context
  observations remained recorded against the original turn.
  Intentionally interrupted uncertain recovery preserved
  the prior unresolved submission with zero duplicate dispatch or replacement
  before a bounded second recovery dispatched once. Detailed scenario
  observations and private log hashes are in the work order Results.
- E2E restart-recovery fixture hardening closed the task view before stopping
  the session; local managed-runner replay of `archive-task-redirect` plus
  `claude-background-terminal-exit` passed 3/3.
- ACP focused async-turn and retired-call suite passed, including
  `TestAsyncTurnComplete_RetiredShellOutputDoesNotSynthesizeCompletion`,
  fresh untracked active updates, binding-scoped retirement evidence and reused
  IDs; the full ACP transport package also passed. Exact review reproductions
  `TestReviewFreshActive`, `TestReviewReceiptAcrossSettlement`,
  `TestReviewMonitorAfterSettlement`, `TestReviewSameExecution`,
  `TestReviewLatePlainShell` and `TestReviewMonitorReplayAfterReuse` passed
  from the reviewer overlays; the receipt probe replayed without conflict both
  while the turn was open and after settlement.
- `GOMAXPROCS=4 bash scripts/lint-go-changed <changed Go paths>` reported
  `0 issues.`; `git diff --check`, documentation validation and verification
  formatting passed.
- Publication is deferred to the assigned Draft PR step; hosted CI remains
  pending.

## Risks

A running status may be genuine new activity. Dropping every such event would
hide work. An uncertain recovery result does not establish a dead process.
If admission still stalls with no false wake, record the first failed readiness
condition and isolate it before proposing a separate recovery change.
