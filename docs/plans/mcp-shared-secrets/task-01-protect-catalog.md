---
id: "01-protect-catalog"
title: "Protect MCP definitions and validate secret references"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-WORKSPACE-MCP-CONFIGURATION-001
  - REQ-WORKSPACES-SHARED-SECRETS-005
acceptance_criteria:
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.1
  - AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-001.6
  - AC-WORKSPACES-SHARED-SECRETS-005.1
  - AC-WORKSPACES-SHARED-SECRETS-005.10
  - AC-WORKSPACES-SHARED-SECRETS-005.11
system_design:
  - ../../specs/workspaces/system-design/shared-secrets.md
  - ../../specs/agents/system-design/workspace-mcp-resolution-delivery.md
---

# Task 01: Protect MCP definitions and validate secret references

## Summary

Separate catalog read access from configuration authority at the native service boundary. Managers can bind visible personal or same-workspace Shared references, and normal secret deletion reports MCP uses.

## In scope

- Require `secret.manage` on create/update/delete and marketplace installation, including URL/command/plaintext edits and definitions predating this feature. Keep task/session selections under existing authorization.
- Metadata-only validation for changed/new bindings: same workspace and visible ownership, valid destination, duplicate HTTP-header names ignoring case, and literal/secret ambiguity. Preserve unchanged unavailable references on unrelated edits so they can be removed safely.
- Wire every catalog service instance, including HTTP handlers and marketplace. Distinguish trusted startup legacy import from caller-facing mutation; preserve its existing no-new-access contract.
- Include catalog bindings in `secretReferenceChecker`, respecting existing workspace redaction, delete conflicts, and historical usage retention.

## Out of scope

Runtime delivery, UI control gating (Task 04), new secret types, selection-policy redesign, grants, and any credential reveal during save.

## Acceptance

1. Owner succeeds; collaborator/viewer with a valid interlock cannot create/install/delete or mutate any definition field. Denied operations preserve revision and do not reveal values. Auth-disabled personal configuration remains usable.
2. Valid same-workspace Shared bindings save without a use row; changed cross-workspace or ambiguous bindings fail. Existing invalid unchanged references remain diagnosable and removable.
3. A real catalog binding appears in normal secret reference/delete checks with permitted target metadata; force-deletion retains existing task-use rows.

## Verification

Run from repository root. Extend existing named suites; the MCP Shared cases are new expectations.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/mcpconfig ./internal/agent/mcpconfig/registry ./internal/agent/settings/handlers ./internal/secrets ./internal/backendapp -run 'MCP|SecretReference|SharedSecret' -count=1)
git diff --check
```

Reachable prerequisite: create a definition through the ordinary catalog path, patch only its URL as a read-role caller with a valid settings interlock, read it back as owner, and assert unchanged URL/revision. Test marketplace's real catalog writer too; direct invocation of a new guard alone is insufficient.

## Files likely touched

- `apps/backend/internal/agent/mcpconfig/catalog_service.go`, `catalog_test.go`
- `apps/backend/internal/agent/mcpconfig/registry/marketplace.go`
- `apps/backend/internal/agent/settings/handlers/handlers.go`, catalog and marketplace handler tests
- `apps/backend/internal/backendapp/helpers.go`, `main.go`, `secret_references.go`, `secret_references_integration_test.go`
- Existing secrets metadata interfaces; add only the narrow capability needed for validation.

## Dependencies

None. Read the [plan](plan.md) and [MCP design extension](../../specs/workspaces/system-design/shared-secrets.md#mcp-delivery-extension). Existing automation/catalog APIs and authentication interlock are representative patterns, not substitutes for management checks.

## Risks

Changing route authorization alone leaves direct catalog/marketplace writers exposed. Using the management-oriented personal metadata API to look up a Shared row can incorrectly reject valid bindings; use existing Shared metadata ownership paths. Do not weaken runtime scope filtering to make save validation pass.

## Parallelism

`sequential`

## Results

Implemented management authorization and metadata-only changed-reference validation at the catalog service, wired to both catalog instances and marketplace. Added header destination ambiguity checks and MCP reference discovery/deletion protection. Trusted legacy import retains the existing workspace gate.

Focused RED/GREEN cases cover denied catalog mutation with unchanged revision, changed-reference validation, case-insensitive HTTP destinations and case-sensitive stdio inputs, existing invalid-reference preservation, trusted importer, real handler mutation/install denial, reference redaction, and a persisted MCP binding blocking ordinary deletion. `TestSharedMCPCatalogProductionAuthorityRejectsURLOnlyEdit` verifies the actual production authority adapter with owner/collaborator/viewer controls. Saving catalog/selections creates no use row in the SQLite integration.

Completed scoped checks and broader-check limitations are recorded in the plan. Catalog/reference behavior has no outstanding implementation work.
