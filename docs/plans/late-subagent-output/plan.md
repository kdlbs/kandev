---
created: 2026-12-18
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Prevent late subagent output from reopening a session

## Overview

A finished conversation should remain ready for the next prompt while its
subagent finishes. Agents owns the association between child observations and
the turn that launched the child. Tasks persists it and Platform continues to
derive busy state from the session. See the [requirement](../../specs/agents/requirements/background-work.md)
and [provider-neutral contract](../../decisions/2026-09-27-provider-neutral-background-work.md).

### Reproduction and diagnosis

The incident's ordered delivery stream contained a terminal root completion
at sequence 69738. Five seconds later, reasoning at 69739 had no submission
or turn but did carry a parent tool call. That call matched a persisted
invocation in the same execution and session with a closed origin turn.
Kandev opened a turn named for sequence 69739. Text followed, then two
completed updates for the launch call around a background update. Both
native turns finished. The delivery cursor reached 69962 with the extra
turn open and the session still running.

In task/repository/sqlite/agent_delivery_projection.go,
persistCanonicalAgentMessageTx asks canonicalDeliveryTurnWithCreationTx for
an active or new turn before checking for an existing message. This loses
child ownership even on an append. In orchestrator/event_handlers_streaming.go,
persistToolUpdateMessage can then take that open turn as permission to wake
the session. A terminal-only test misses the preceding write.

## Scope

Cover normalized child reasoning, text, nested tools and launch reconciliation
across delivery, replay and streaming. Preserve genuine autonomous turns,
workload inspection and ordinary foreground tools. No schema, provider wire,
admission policy, timeout, UI layout or copy changes. Existing stuck records
require separate investigation of live ownership before any repair. No sweep.

## Technical approach

1. Reproduce the sequence with synthetic identities through the real repository
   and stream consumer. Assert the turn count immediately after reasoning.
2. Resolve child origin before generic turn selection in the projection
   transaction. Reuse the write-once task_session_subagents binding from
   subagent_context.go, keyed by session, execution and parent call. Validate
   turn membership. Keep missing or conflicting ownership unresolved and
   preserve the event. Never infer ownership from the latest turn. Distinguish
   lookup errors from absence and roll back failed projection with its cursor.
3. Preserve parent metadata, keep batches and append identities separate across
   owners, and use the same rule for nested shell and fallback writes. Keep
   canonical publication single-write. Only genuine foreground activity may
   open a turn or restore running state. Recognize a launch update by its own
   tool ID even without parent metadata. Continue card and workload updates.
4. Verify the persisted session, live publication, reload and next prompt
   together. There is no new rendered surface.

| Provider and transport | Evidence of ownership | Expected behavior and proof |
| --- | --- | --- |
| Codex app-server via durable delivery | ParentToolCallID and scoped invocation, launch update by ToolCallID | Replay the observed event shape in Go, including a duplicate terminal |
| ACP or other normalized streams | Tagged nested tool or child content with a verified origin | Exercise fallback in Go and nested tool delivery in mock ACP browser tests |
| Any transport with incomplete identity | Known child without unique origin | Preserve unresolved evidence without waking or selecting a successor, covered by repository tests |
| Untagged root activity | No child evidence | Preserve native async completion tests. No heuristic based on timing or missing submission |

## Tests

Under apps/backend/internal, add TestLateSubagentProjection in
task/repository/sqlite/agent_delivery_subagent_test.go for 002.1, 002.2 and
002.4. Add TestLateSubagentDelivery in orchestrator/late_subagent_delivery_test.go
for 002.1 and 002.2 alongside TestLateTerminalToolUpdateDoesNotCreateTurnOrWakeWaitingSession.
Use TestNativeAsyncStepCompletionAdvancesOnce as a positive control.

## E2E tests

For 002.1, extend apps/web/e2e/tests/chat/subagent.spec.ts (chromium) and
mobile-subagent.spec.ts (mobile-chrome) with the same late child scenario.
Confirm the session stays ready live and after reload, then send another
prompt. The browser fixture exercises the observable consequence. The Go
trace proves the precise Codex reasoning and text sequence.

## Work orders

- [x] [Task 01: Preserve child ownership through delivery and settlement](task-01-child-ownership.md)

## Verification results

PR fixup attempt 6 passed all required checks on the working tree at `c3e459f59b` with the implementation changes. The CI foreground shell-projection regression was reproduced and fixed; review corrections now persist fallback parent metadata, keep child durable frames off pending successors, block unresolved child shell mutations, stabilize child protocol IDs, update existing root protocol messages after completion, and preserve root assistant anchors. Changed-Go lint reported 0 issues after splitting complexity-heavy helpers; SQLite repository tests, lifecycle fallback/race controls, backend adapter metadata tests, race orchestrator and native async controls, SQL guard, race storeconformance, frozen install, backend build, and desktop/mobile Playwright late-subagent tests passed. PostgreSQL cases were skipped because `KANDEV_TEST_POSTGRES_DSN` is unset. Earlier failures, lint retries, evidence hashes and separate simplicity/visual verdicts are recorded in the work order Results. The implement handoff returned `action=complete`, base `c3e459f59b6616bded7665788c5b1c403387eddd`, input digest `6b122e90f20a1e842037946033b7c8f28ada06aa485061d8f8022805ac83369f`, and identity `0ba31193f176c0be35bdadee042d69b4e963f5b6169710ba7ea037ba08718473`.
## Risks

A broad filter could hide legitimate autonomous turns. A lookup by session
alone could corrupt another execution. A UI check that runs before the last
frame could pass spuriously. Require positive controls and an observed final
child update before checking readiness.
