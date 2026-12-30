---
id: "09-titles"
specification_version: 1
title: "Forward explicit local labels once"
status: done
wave: 9
depends_on: ["08-settings"]
plan: "plan.md"
requirements: ["REQ-AGENTS-ACP-SESSION-EVENTS-010"]
acceptance_criteria: ["AC-AGENTS-ACP-SESSION-EVENTS-010.4"]
system_design: ["../../specs/agents/system-design/acp-session-events.md"]
---

# Forward explicit local labels once

## Summary

Rename with a long Unicode label, clear, race two names and simulate remote failure.

## In scope

Use authorized local RenameSession and an existing capable process. Keep provider metadata separate from tab names. Preserve live owner task-title eligibility for order 15 and quarantine rename echoes. Cover both protocol versions and MCP spawn.

## Out of scope

Queued synchronization and provider ownership of local labels.

## Acceptance

- Local 120-rune policy wins. Eligible labels forward once. Clears stay local and no provider update echoes or starts a process.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/orchestrator/task_operations.go", "apps/backend/internal/mcp/handlers/spawn_session.go", "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go", "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go", "apps/backend/internal/orchestrator/native_task_title_test.go", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "titles", "ac": ["AC-AGENTS-ACP-SESSION-EVENTS-010.4"], "owner": "09-titles", "setup": "Disconnected, inactive, active and unsupported targets with delayed normalized echoes.", "action": "Rename with a long Unicode label, clear, race two names and simulate remote failure.", "expected": "Local 120-rune policy wins. Eligible labels forward once. Clears stay local and no provider update echoes or starts a process.", "check": "(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/mcp/handlers ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run \"Rename|Title|SpawnSession|SessionInfo\")", "surfaces": []}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator ./internal/mcp/handlers ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/adapter/transport/acpv2 -run "Rename|Title|SpawnSession|SessionInfo")
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/mcp/handlers/spawn_session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go`
- `apps/backend/internal/orchestrator/native_task_title_test.go`

## Dependencies

Kandev PR, group E. Requires 08-settings.

## Risks

Stale responses could overwrite a later local name.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

Review of the first version found that the production orchestrator adapter did not expose the rename call, so no label ever reached an agent. The adapter now forwards it and a compile-time check pins the method. The local name is saved first. Forwarding waits at most 2 s and never changes the local result. Tests cover the orchestrator, agentctl client and route, and both transports.
