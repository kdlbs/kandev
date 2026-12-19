---
id: "03-native"
specification_version: 1
title: "Codex turn coverage and late ownership"
status: pending
wave: 3
depends_on: ["01-acceptance"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.3
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 03: Codex turn coverage and late ownership

## Summary

Persist execution bindings on dispatch, start and child spawn. Pass typed candidates from notification dispatch through generation filtering and bus to atomic selection. Preserve ACP estimates. Trace every rejection with redacted reasons.

## In scope

- Omit baseline, reorder completion and totals, inject stale old=110, malformed or partial response, invalid delta, real zero and race response against verified fallback across restart.
- Interrupt, retry and switch session, replay root and child after terminal and before binding, expire or overflow unresolved data. Exercise codex-acp last request separately.

## Out of scope

No changes to OpenCode pricing or transcript import. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- No evidence leaves a gap. Verified late final yields estimated 40 once. Invalid candidates never latch. Partial valid responses remain exclusive. For input 21856508 with cached 21622839 record 233669 uncached, output 31950 includes reasoning 1102. Thread total 21888458 proves no turn or price.
- Reload original task, turn, session, model and step/run with direct and child split once. No unrelated active turn fallback. Missing binding reported. ACP remains partial.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex_test.go"
  ],
  "scenarios": [
    {
      "id": "selection",
      "owner": "03-native",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.3"
      ],
      "setup": "Replay both app-server notification methods using the 100 to 140 control in the plan",
      "action": "Omit baseline, reorder completion and totals, inject stale old=110, malformed or partial response, invalid delta, real zero and race response against verified fallback across restart",
      "expected": "No evidence leaves a gap. Verified late final yields estimated 40 once. Invalid candidates never latch. Partial valid responses remain exclusive. For input 21856508 with cached 21622839 record 233669 uncached, output 31950 includes reasoning 1102. Thread total 21888458 proves no turn or price.",
      "check": "TestNativeUsageRecovery via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "binding",
      "owner": "03-native",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.3"
      ],
      "setup": "Bind analysis, implement, review, correction, child and renewed PR turns on different models",
      "action": "Interrupt, retry and switch session, replay root and child after terminal and before binding, expire or overflow unresolved data. Exercise codex-acp last request separately",
      "expected": "Reload original task, turn, session, model and step/run with direct and child split once. No unrelated active turn fallback. Missing binding reported. ACP remains partial.",
      "check": "TestNativeUsageRecoveryOwnership via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Route both methods through adapter dispatch, lifecycle manager_events.go and
the real orchestrator handler. Replay with generation zero, a missing generation
map and a stale resume. Switch session and model before delayed child completion.
Check the recorded child and root ownership and assert the next turn is untouched.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp ./internal/orchestrator -run 'TestNativeUsageRecovery|TestNativeUsageRecoveryOwnership|TestUsageObservationUsesItsPromptGenerationTurnID|TestDelayedUsageRetains|TestDelayedChildUsageRetains|TestFallbackUsage|TestCodexDialect_(MarksTypedUsageEstimated|LeavesNilUsageAlone)|TestNormalizeRawResponseUsage|TestRawResponsesRemainDistinct|TestTokenUsageReplayBaseline|TestCounterResetDoesNotCreateSpend')
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/native_usage_recovery_test.go`
- `apps/backend/internal/task/usage/validate.go`
- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex_test.go`

## Dependencies

01-acceptance

## Risks

A late child can charge the next Review turn.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

- Added validated per-turn Codex snapshots, ordered stale-frame rejection, invalid-candidate non-latching, verified fallback finality, durable provider turn bindings, and bounded pending observation recovery.
- `go test -trimpath -tags fts5 -count=1 -run 'TestNativeUsageRecovery|TestNativeUsageRecoveryOwnership|TestUsageObservationUsesItsPromptGenerationTurnID|TestDelayedUsageRetains|TestDelayedChildUsageRetains|TestFallbackUsage|TestCodexDialect_|TestNormalizeRawResponseUsage|TestRawResponsesRemainDistinct|TestTokenUsageReplayBaseline|TestCounterResetDoesNotCreateSpend|TestPublishNativeUsageObservationUsesStableProviderIdentity|TestPersistNativeCodexTurnID' ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp ./internal/orchestrator` passed; full Codex app-server package passed.
