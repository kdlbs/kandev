---
id: "01-recover"
specification_version: 1
title: "Recover a previously updated conversation"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-MCP-APPLY-002
  - REQ-AGENTS-MCP-APPLY-003
acceptance_criteria:
  - AC-AGENTS-MCP-APPLY-002.3
  - AC-AGENTS-MCP-APPLY-003.2
  - AC-AGENTS-MCP-APPLY-003.6
system_design:
  - ../../specs/agents/system-design/task-mcp-application.md
---

# Recover a previously updated conversation

## Summary

Reproduce the seed failure after a host restart. An earlier applied change coincided with a configure conflict that reported a pending provider replacement.

## In scope

- Trace the receipt, SQL owner, stream and harness generation through an authorized Resume. Identify the first inconsistent value before editing code.
- Compare a fresh owner with retained adoption and an unresolved operation. Correct only the path that supplies or reconciles the owner.
- Read the queue and provider submission log independently after recovery. Keep the existing stale-owner checks.

## Out of scope

Deleting receipts, bypassing admission, resetting history or automatically resending uncertain input.

## Acceptance

- A completed update allows the same conversation to resume after helper loss. Its permitted tools match current policy.
- An invalid owner stays blocked. A matching live owner cannot start a second provider.
- An unsent queued item reaches the recovered conversation exactly once.

## Scenarios

```json
{"version":1,"inputs":[
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
  "apps/backend/internal/agent/runtime/lifecycle/delivery_recovery_without_execution.go",
  "apps/backend/internal/agent/runtime/lifecycle/resumed_delivery_checkpoint.go",
  "apps/backend/internal/orchestrator/executor/executor_delivery_identity.go",
  "apps/backend/internal/orchestrator/executor/fresh_start_delivery_identity_test.go",
  "apps/backend/internal/agentctl/server/process/provider_recovery.go",
  "apps/backend/internal/agentctl/server/process/provider_recovery_test.go",
  "apps/backend/internal/agentctl/server/process/provider_admission.go",
  "apps/backend/internal/agentctl/server/api/provider_admission.go",
  "apps/backend/internal/orchestrator/builtin_mcp_queue_test.go"
],"scenarios":[
  {"id": "cold-resume", "ac": ["AC-AGENTS-MCP-APPLY-003.6", "AC-AGENTS-MCP-APPLY-002.3"], "owner": "01-recover", "setup": "Commit a replacement and close the helper with a queued unsent item", "action": "Restart the service and request Resume twice", "expected": "Same native ID and one submission with the original queue ID. Configure succeeds without a replacement conflict.", "check": "TestBuiltinApplicationDispatchBarrierKeepsInputQueued checks SQL. TestProviderResumeAfterAppliedUpdate checks the reopened journal and the provider submission count", "surfaces": []},
  {"id": "stale-owner", "ac": ["AC-AGENTS-MCP-APPLY-003.2", "AC-AGENTS-MCP-APPLY-003.6", "AC-AGENTS-MCP-APPLY-002.3"], "owner": "01-recover", "setup": "Repeat with an older owner, a retained owner and an uncertain submission", "action": "Reconnect and replay a late receipt", "expected": "Only the current owner can dispatch. No duplicate provider, prompt or obsolete scope.", "check": "TestProviderResumeAfterAppliedUpdate and TestProviderReplacementRecoveryRequiresFreshAuthenticatedOwner", "surfaces": []}
]}
```

## Verification

Run from the repository root under the [plan's resource limits](plan.md#work-orders).
Use the scenarios above to compare observed effects with expected results. A skipped case provides no proof.

```bash
(cd apps/backend && go test -race -count=1 ./internal/orchestrator/executor ./internal/agentctl/server/process ./internal/orchestrator -run 'TestApplyDeliveryIdentityProcessReplacementKeepsGeneration|TestProviderResumeAfterAppliedUpdate|TestProviderReplacementRecovery|TestBuiltinApplicationDispatchBarrier')
```

## Files likely touched

The scenario inputs list the source files and tests for this order.

## Dependencies

None

## Risks

A completed receipt and an interrupted replacement require different recovery. Do not assume the observed error proves the cause.

## Parallelism

sequential

## Inputs

Use the linked design, the [coverage matrix](plan.md#coverage-at-the-starting-commit) and the evidence inputs above.

## Results

```json
[
  {"id": "cold-resume", "attempt": 1, "verdict": "fail", "observed": "A completed change blocked the new helper with provider replacement is in progress.", "revision": "1011f4cefc with PR 5360 provider changes", "digest": "pre-fix", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recover-red.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/recover-red.log": "0e482bf95d166597a7eaa0b27deb1a5d54cc11dfe1aeba6860c829654ed40a43"}},
  {"id": "cold-resume", "attempt": 2, "verdict": "pass", "observed": "The new execution reopens the accepted stream. Two dispatch requests for the item stored before shutdown invoke the provider once. The SQL queue barrier releases after acceptance.", "revision": "c3b72fdf37 with PR 5360 platform and project changes", "digest": "06895c37055a3e17e79ad91472b80b7ac53cf2617a70d81ccf1fc6b845944b51", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/platform-final1.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/safety4.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/platform-final1.log": "6f925288a375432a881285cd9ce03b1fb19fdbaf3b53d23a93337aaa87ebb5cf", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/safety4.log": "c8a777c6cbb0eebedf8bf2ab8c592ccae39ae11f33f2417649d92ea4646676d3"}, "resolution": "The new execution reopens the accepted stream. Two dispatch requests for the item stored before shutdown invoke the provider once. The SQL queue barrier releases after acceptance."},
  {"id": "stale-owner", "attempt": 1, "verdict": "pass", "observed": "An active replacement, old execution, wrong owner, stream, workspace, task, session, generation or inherited scope cannot reopen admission. A dispatch with an uncertain result is never repeated.", "revision": "c3b72fdf37 with PR 5360 platform and project changes", "digest": "06895c37055a3e17e79ad91472b80b7ac53cf2617a70d81ccf1fc6b845944b51", "evidence": ["~/.cache/kdev-control/runs/mcp-5360-provider-coverage/platform-final1.log", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/safety4.log"], "sha256": {"~/.cache/kdev-control/runs/mcp-5360-provider-coverage/platform-final1.log": "6f925288a375432a881285cd9ce03b1fb19fdbaf3b53d23a93337aaa87ebb5cf", "~/.cache/kdev-control/runs/mcp-5360-provider-coverage/safety4.log": "c8a777c6cbb0eebedf8bf2ab8c592ccae39ae11f33f2417649d92ea4646676d3"}}
]
```
