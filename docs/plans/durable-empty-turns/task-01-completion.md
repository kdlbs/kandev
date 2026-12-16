---
id: "01-completion"
title: "Record the reply outcome at completion"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-EMPTY-TURN-NOTICE-001
acceptance_criteria:
  - AC-UI-EMPTY-TURN-NOTICE-001.1
  - AC-UI-EMPTY-TURN-NOTICE-001.2
  - AC-UI-EMPTY-TURN-NOTICE-001.3
  - AC-UI-EMPTY-TURN-NOTICE-001.9
  - AC-UI-EMPTY-TURN-NOTICE-001.10
  - AC-UI-EMPTY-TURN-NOTICE-001.11
  - AC-UI-EMPTY-TURN-NOTICE-001.12
  - AC-UI-EMPTY-TURN-NOTICE-001.13
  - AC-UI-EMPTY-TURN-NOTICE-001.14
  - AC-UI-EMPTY-TURN-NOTICE-001.15
  - AC-UI-EMPTY-TURN-NOTICE-001.17
system_design:
  - ../../specs/ui/system-design/empty-turn-notice.md
---

# Task 01 · Record the reply outcome at completion

## Summary

Normalize terminal dispositions in ACP, ACP v2 and Codex App Server. Keep
the native root status on both Codex completion paths before emitTerminal
loses it. Pass the disposition with stop reason and configuration feedback through the watcher,
orchestrator and turn service. Reject stale generations before settlement.
Share the output predicate with the transaction so completion, metadata and
Core receipt agree. Preserve existing turn metadata and the original outcome
on repeat completion. Update both repository paths.

## In scope

Under `apps/backend/internal/` start with
`task/service/service_turns_output_test.go` extending TestCompleteTurn_PublishesHadOutput
to assert the saved outcome after a fresh read (.1–.3, .9–.12, .15).
Today only the event carries the boolean. Add TestReplyOutcomeReceipt in
`task/repository/sqlite/reply_outcome_test.go` for atomic replay and retry (.3, .15).
Under `agentctl/server/adapter/transport/` add TestReplyDisposition to
`acp/reply_disposition_test.go` (Claude, Codex, Copilot, mock and unknown
dialects), `acpv2/turn_test.go` and `codexappserver/adapter_test.go`.
Assert ordinary success, excluded terminals and generation isolation. Exercise
both Codex paths, child isolation and interruption without an error message.
In the service table feed identical explicit filter events for each agent and
assert identical stored and published outcomes (.14, .17).

## Out of scope

Historical inference, raw provider logs and workflow changes.

## Acceptance

- Any clean empty success saves empty. Only explicit filter evidence saves content_filtered. Neither persistence nor presentation branches on provider identity.
- A mixed turn with thinking plus a tool saves none. Exercise configuration, cancellation, failure, lifecycle and read-error exclusions without saving receipt text.
- A fresh read and the completion receipt agree after retry. Rollback emits nothing. A subsequent prompt cannot inherit a block.

Use the [provider matrix](plan.md#technical-approach) for negative cases.

## Verification

```bash
make -C apps/backend test
git diff --check
```

## Files likely touched

Under `apps/backend/internal/`:
- `agentctl/server/adapter/transport/acp/{adapter_prompt,dialect,dialect_mock}.go`, `agentctl/types/streams/agent.go`
- `agentctl/server/adapter/transport/{acpv2/prompt,codexappserver/adapter}.go`
- `agent/runtime/lifecycle/event_types.go`, `orchestrator/watcher/watcher.go`, `orchestrator/{configuration_command_completion,service}.go`, `backendapp/turn_adapters.go`
- `task/service/service_turns.go`, `task/repository/interface.go`, `task/repository/sqlite/{conversation_receipts,session}.go`

## Dependencies

None.

## Risks

A separate metadata patch can lose the race with a receipt or a crash.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/ui/requirements/empty-turn-notice.md) and
[design](../../specs/ui/system-design/empty-turn-notice.md). Decimal references use REQ-UI-EMPTY-TURN-NOTICE-001.

## Results

Completed.

- Added `streams.ReplyDisposition` and normalized it in ACP (`adapter_prompt.go`
  plus a dialect hook), ACP v2 (`finishTurn`) and Codex App Server (both
  immediate and notification terminal paths).
- Lifecycle now forwards the disposition on the ready payload; the watcher and
  orchestrator bind it to the captured turn and prompt generation.
- New `internal/task/replyoutcome` owns the shared output allowlist, receipt
  validation and outcome resolution. The SQLite repository persists
  `reply_outcome` in the same transaction as `completed_at` for both receipt
  and non-receipt writers, taking the session turn-write authority before the
  reread and preserving the first terminal decision on retries.
  PostgreSQL-gated tests cover lock blocking and concurrent retry plus a
  metadata patch, and pass against a local PostgreSQL container.
- Coverage: `TestReplyDisposition`, ACP v2 turn tests, Codex App Server
  disposition tests, lifecycle payload/generation tests,
  `TestCompleteTurnWithOutcome*`, `TestReplyOutcomeReceipt`, and the mock
  content-filter fixture tests pass.
- Verification: `make -C apps/backend test` passed, and `git diff --check`
  passed.
