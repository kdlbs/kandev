---
id: external-execution-settings-03
title: Reconcile direct profile selections
status: done
wave: 3
depends_on: [external-execution-settings-02]
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.4
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Reconcile direct profile selections

## Summary

Start with `TestExternalMCPProfileSelections` in backendapp. Confirm the missing behavior through the external API before implementing it.

## In scope

Add workspace-qualified profile selection reads and conditional replacements. Reuse native selection snapshots and validate current owner access. Update generated bindings, effective capabilities and remote commands with their tests.

## Out of scope

Browser changes, credential lifecycle, new deletion operations and runtime policy changes.

## Acceptance

- Select from a known empty set, read back, replace and clear. Require an explicit expected set. Two competing replacements from the same snapshot yield one conflict.
- Reject missing grants, revoked membership, foreign definitions and ineligible owners. A change in one workspace preserves the other workspace and inherited settings.
- Verify unchanged comparisons issue zero writes and that failures leave the prior membership intact.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestExternalMCPProfileSelections$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/mcpconfig ./internal/task/handlers ./internal/backendapp ./internal/launcher/remote -run 'External|Management|Profile|MCP|WorkspaceSlot|Remote' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/task/handlers/external_management_mcp.go`
- `apps/backend/internal/backendapp/external_management_mcp_test.go`
- `apps/backend/internal/launcher/remote/mcp.go`
- `apps/backend/internal/launcher/remote/management_test.go`
- `apps/backend/internal/externalagent/apiv1/openapi.yaml`
- `apps/backend/internal/externalagent/apiv1/contract.gen.go`
- `apps/backend/internal/backendapp/external_management_discovery_test.go`

## Dependencies and parallelism

external-execution-settings-02. Execute sequentially against the shared external contract.

## Risks

Comparing a session revision or resolved union would miss direct membership races.

## Inputs

[Requirements](../../specs/integrations/requirements/external-management.md) and
[design](../../specs/integrations/system-design/external-management.md#shared-execution-settings).

## Results

Added external `GET` and `PUT
/workspaces/{workspace_id}/agent-profiles/{profile_id}/mcp-selections`. Reads
and replacement require `workspaces`, `agent_profiles`, and
`configure_execution`. Replacement requires explicit
`expected_definition_ids`. It validates a global profile owner and delegates
writes to the native conditional selection path. Unchanged snapshots return
without a write.
Competing snapshots return `409 mcp_selection_conflict` without mutation.
Selections remain limited to one profile in one workspace, and picking a
definition from another workspace or an Office profile returns an error.

Verified with `(cd apps/backend && go test -trimpath -tags fts5
./internal/backendapp -run '^TestExternalMCPProfileSelections$' -count=1 -v)`
and the broader external/task-handler/remote suite. `make -C apps/backend
check-external-openapi` reports no diff.
