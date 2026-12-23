---
id: "01-failed-terminal"
specification_version: 1
title: "Record usage from failed turns"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-007
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-007.1
system_design:
  - ../../specs/costs/system-design/interrupted-turn-usage.md
---

# Task 01: Record usage from failed turns

## Summary

Carry the pending provider sample on every owned failed prompt terminal. Publish it once for the failed turn before lifecycle settles the error.

## In scope

- Shared usage helper for success and failure in the ACP adapter.
- Usage on adapter error events and on returned prompt errors.
- Internal `prompt_usage` stream event and its orchestrator route.

## Out of scope

- Ledger changes. Task 02 owns the restored balance.
- Codex native observations and ACP v2.

## Acceptance

- A failed prompt with a prior update or correlated OpenCode stderr diagnostic produces one ledger row for the failed turn, on both retained and stopped runtimes.
- Success, cancellation, handoff and steering produce the same usage as before.
- A failed prompt without a sample produces no row and no token estimate.
- Typed tokens from a settled response classified as a terminal failure remain provider-reported and are not replaced with context-growth estimates.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/agent_quota_notice.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure_usage_test.go",
    "apps/backend/internal/agentctl/server/api/agent.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_usage_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/failed_prompt_usage_test.go"
  ],
  "scenarios": [
    {
      "id": "failed-usage",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.1"],
      "owner": "01-failed-terminal",
      "setup": "fake OpenCode agent sends 0.50 USD then an RPC error or correlated stderr diagnostic",
      "action": "prompt once for generic, capacity, disconnect and stderr-diagnostic failures",
      "expected": "one error terminal with cumulative 5000 and no synthetic tokens",
      "check": "TestPromptFailureCarriesUsage",
      "surfaces": []
    },
    {
      "id": "failed-publication",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.1"],
      "owner": "01-failed-terminal",
      "setup": "execution with a captured turn and an error event with usage",
      "action": "dispatch through the lifecycle manager",
      "expected": "one prompt_usage event with the captured turn before failure settlement",
      "check": "TestErrorEventPublishesPromptUsage",
      "surfaces": []
    },
    {
      "id": "failed-attribution",
      "ac": ["AC-COSTS-CONVERSATION-USAGE-007.1"],
      "owner": "01-failed-terminal",
      "setup": "failed turn followed by an active successor",
      "action": "deliver the usage event twice",
      "expected": "one admitted event for the failed turn, none for the successor",
      "check": "TestFailedPromptUsageAttribution",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is usage that is attached but never published. `failed-publication` exposes it. Capture each test red before the fix.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/agentctl/server/adapter/transport/acp -run 'TestPromptFailureCarriesUsage|TestOpenCodeCounter|TestOpenCodeCapacityPromptFailureRetainsRuntime')
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/agent/runtime/lifecycle ./internal/orchestrator -run 'TestErrorEventPublishesPromptUsage|TestFailedPromptUsageAttribution')
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_cursor_prompt_error.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/agent_quota_notice.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/native_retry_wait.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_stderr.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_failure_usage_test.go`
- `apps/backend/internal/agentctl/server/api/agent.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/types/streams/agent.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events_usage_test.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/failed_prompt_usage_test.go`

## Dependencies

None

## Risks

- A stopped execution can drop the event before publication. Publish before the state change.
- Consuming the sample twice would turn a real cost into zero.

## Parallelism

`sequential`

## Inputs

- [System design](../../specs/costs/system-design/interrupted-turn-usage.md)
- [Plan root cause and reproduction](plan.md#root-cause)

## Results

The adapter now shares terminal usage extraction across successful and failed
prompts. Error events and returned prompt errors carry provider usage through
the existing persisted terminal path; lifecycle publishes the captured turn's
usage before failure settlement and the orchestrator keeps it on that turn.
`TestPromptFailureCarriesUsage` passed with the capped ACP test command. The
lifecycle test compile was stopped at about 2.8 GiB RSS after it exceeded the
2 GiB Go heap target and continued growing; the orchestrator test was not
started. Keep this work order in progress until both dispatch tests pass in CI
or a larger VM.

Review follow-up: the OpenCode stderr-diagnostic case now passes the focused
ACP test and retains the preceding USD sample after its RPC settles. Typed
usage from a settled response classified as failure is covered by
`TestFailedPromptUsagePreservesTypedResponseTokens`. Lifecycle and orchestrator
dispatch checks remain pending because their prior local compile exceeded the
VM memory budget.

PR review follow-up: the lifecycle test now matches the session-scoped stream
subject used by `PublishAgentStreamEvent`. A focused local rerun was stopped at
about 2.8 GiB compiler RSS with no swap; leave lifecycle and orchestrator
dispatch checks pending until CI or a larger VM runs them.

Durable delivery review follow-up: failed terminal usage is now published
before the terminal projection and acknowledgement. A bus publication error
leaves the terminal replayable, and replay keeps the same usage idempotency key.
The orchestrator routes accounting directly without activity or cancellation
side effects. Regression tests cover publication ordering, replay and failure;
lifecycle and orchestrator dispatch checks remain pending because this VM is
memory constrained.
