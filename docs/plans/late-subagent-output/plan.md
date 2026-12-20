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

PR fixup attempt 8 corrected the Backend Postgres (packages) failure on `4919d216a1`: `TestWorkspaceProfileSlotsNativeSearchAndDataIsolation` failed during temporary-directory cleanup because the direct workspace-slot fixture launch returned before asynchronous agent process startup and stream teardown completed. The failure reproduced in 2/200 race repetitions; setting the direct fixture launch to `StartAgent: false` preserved credential-delivery assertions at executor creation, left asynchronous start/teardown coverage to the background dispatch tests, and passed 200/200 race repetitions plus targeted workspace-slot, maintainer and interrupted-startup tests with changed-Go lint at 0 issues. Exact-head PR CI and renewed independent review were pending when this documentation commit was prepared. The implement handoff returned `action=complete`, base `c3e459f59b6616bded7665788c5b1c403387eddd`, input digest `96ba04d7141c9f264fc333a1e251eac5d15db7d5b407018db3c69a69a93bb70b`, and identity `c71bce35c7507bbdc96315c5934487431b93dc26a608e0c061781600994418e7`.

Attempt 7 (historical): PR fixup attempt 7 passed all required checks on the working tree at `c3e459f59b` with the implementation changes. The reviewer high-severity cross-turn shell mutation was reproduced and fixed with a shared shell owner matcher: parented shell frames require the resolved child turn and parent, unparented frames reject child-owned cards and explicit conflicting TurnIDs before mutation, and valid same-owner incremental updates remain supported. Added unparented conflict/start and same-owner shell regressions; reviewer probes, SQLite repository/foreground/replay/scoped controls, lifecycle callback controls, race orchestrator/native async controls, changed-Go lint, SQL guard, race storeconformance, frozen install, backend build and refreshed desktop/mobile Playwright captures passed. PostgreSQL cases were skipped because `KANDEV_TEST_POSTGRES_DSN` is unset. Earlier failures, lint retries, evidence hashes and separate simplicity/visual verdicts are recorded in the work order Results. The implement handoff returned `action=complete`, base `c3e459f59b6616bded7665788c5b1c403387eddd`, input digest `8f437bae918513d6f8e467dbe11903439485f7fe3598db5696f06713ba4003c7`, and identity `f83607ecad343c37286d5e04515428fdf3b5e8e396048ae12b00bd8540431853`.
## Risks

A broad filter could hide legitimate autonomous turns. A lookup by session
alone could corrupt another execution. A UI check that runs before the last
frame could pass spuriously. Require positive controls and an observed final
child update before checking readiness.
