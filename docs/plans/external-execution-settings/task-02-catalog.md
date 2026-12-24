---
id: external-execution-settings-02
title: Manage workspace MCP definitions
status: done
wave: 2
depends_on: [external-execution-settings-01]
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

# Manage workspace MCP definitions

## Summary

Start with `TestExternalMCPCatalogRoundTrip` in backendapp. Confirm the missing behavior through the external API before implementing it.

## In scope

Wire the configured catalog into external handlers. Add scoped list, get, create and patch with typed connection fields, enablement and authorized binding metadata. Update generated bindings, effective capabilities and remote commands with their tests.

## Out of scope

Browser changes, credential lifecycle, new deletion operations and runtime policy changes.

## Acceptance

- Round-trip a local command and remote transport. Preserve ID on patch. A stale expected revision fails without mutation or raw conflict data.
- Exercise revoked access, missing grants, protected and team entries, cross-workspace IDs and a denied Org reference alongside an allowed definition. Reject a destination change that would reuse an unauthorized credential.
- Distinguish an empty catalog from denied or unavailable detail. Assert no inline authorization headers, secret values or opaque native options escape.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestExternalMCPCatalogRoundTrip$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/mcpconfig ./internal/task/handlers ./internal/backendapp ./internal/launcher/remote -run 'External|Management|Profile|MCP|WorkspaceSlot|Remote' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/mcp_catalog_authority.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/external_management_mcp.go`
- `apps/backend/internal/backendapp/external_management_mcp_test.go`
- `apps/backend/internal/launcher/remote/mcp.go`
- `apps/backend/internal/externalagent/apiv1/openapi.yaml`
- `apps/backend/internal/externalagent/apiv1/contract.gen.go`
- `apps/backend/internal/backendapp/external_management_discovery_test.go`

## Dependencies and parallelism

external-execution-settings-01. Execute sequentially against the shared external contract.

## Risks

A newly constructed catalog without the native authority hooks could bypass policy.

## Inputs

[Requirements](../../specs/integrations/requirements/external-management.md) and
[design](../../specs/integrations/system-design/external-management.md#shared-execution-settings).

## Results

Added external `GET` and `POST /workspaces/{workspace_id}/mcp-servers` plus
`GET` and `PATCH /mcp-servers/{server_id}`. Detailed reads and writes require
`workspaces` and `configure_execution`. The adapter shares the native
configured `CatalogService`, including team management and secret binding
authority. Responses expose an allowlisted connection projection and omit
inline headers, environment maps, opaque options, and secret values. Secret
binding references are returned only when currently visible; invisible ones
are concealed and named in `unavailable`. Credential-bearing URLs and
arguments are rejected on writes.

Legacy definitions with native headers, environment maps, or opaque options
remain readable with `unavailable` markers. A connection replacement returns
`409 mcp_connection_unavailable` so hidden settings are not erased; metadata
edits preserve them. PATCH requires `expected_revision`; stale writes return
`409 mcp_revision_conflict` without concurrent definition data. Capabilities
and `kandev remote mcp` commands were updated.

Verified with `TestExternalMCPCatalogRoundTrip` in backendapp, including
revoked access, a mixed visible/restricted definition, hidden-binding
replacement refusal, inline credential rejection, and legacy definitions with
hidden headers/options or credential-bearing arguments. The external OpenAPI
declares the 413 response for each MCP write.
