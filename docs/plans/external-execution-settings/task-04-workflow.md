---
id: external-execution-settings-04
title: Prove the two-workspace workflow
status: pending
wave: 4
depends_on: [external-execution-settings-01, external-execution-settings-02, external-execution-settings-03]
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.4
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.5
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Prove the two-workspace workflow

## Summary

Start with `TestExternalSharedExecutionWorkflow` in backendapp. Confirm the missing behavior through the external API before implementing it.

## In scope

Exercise the composed workflow through bearer HTTP with the existing workspace slot receiver fixture. Document the same flow in the portable skill and public guide.

## Out of scope

Browser changes, credential lifecycle, new deletion operations and runtime policy changes.

## Acceptance

- Provision a shared Codex ACP profile, two workspace bindings with different keys and two separately selected definitions referencing one permitted Org credential. Assert a second comparison makes no writes and setup creates no runs or schedule changes.
- Explicitly launch repository-free tasks as a member without personal keys. Capture the shared Kubernetes executor request with a test double. Check each receives only its own provider key and selected server with the permitted MCP credential. Revoke a binding and verify no fallback or cross-workspace delivery.
- Check CLI JSON against HTTP output. Document grants, safe comparison, unavailable fields, conflict rereads and explicit launch using placeholders. Verify no fixture credential appears in client output or logs.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestExternalSharedExecutionWorkflow$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers ./internal/backendapp ./internal/launcher/remote -run 'External|Management|Profile|MCP|WorkspaceSlot|Remote' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/backendapp/workspace_profile_slots_integration_test.go`
- `apps/backend/internal/backendapp/external_shared_execution_test.go`
- `apps/backend/internal/launcher/remote/management_test.go`
- `docs/public/external-agent-access.md`
- `skills/kandev-external/SKILL.md`

## Dependencies and parallelism

external-execution-settings-01, external-execution-settings-02, external-execution-settings-03. Execute sequentially against the shared external contract.

## Risks

A successful settings read alone does not establish runtime isolation.

## Inputs

[Requirements](../../specs/integrations/requirements/external-management.md) and
[design](../../specs/integrations/system-design/external-management.md#shared-execution-settings).

## Results

The external profile create and selected MCP settings are verified. The profile
is created through bearer HTTP and its committed provider workspace slot is
bound to different workspace secrets. Two workspaces select separate MCP
definitions that reference one permitted Org secret. A test double resolves
each member's provider and MCP configuration and confirms isolated delivery plus
revocation without fallback.

Production-launch acceptance remains pending. The current test calls the
workspace slot and MCP resolvers through a test double with synthetic task and
session IDs; it does not exercise the production launcher or a real
repository-free task launch. A real-controller/profile and production launch
proof remains required before this work order can be marked done. No live
Kubernetes cluster run was performed.

Verification results:

- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run
  '^TestExternalSharedExecutionWorkflow$' -count=1 -v)` passes for the current
  resolver-level proof.
- `(cd apps/backend && go test -trimpath -tags fts5 ./internal/task/handlers
  ./internal/backendapp ./internal/launcher/remote -run
  'External|Management|Profile|MCP|WorkspaceSlot|Remote' -count=1)` passes.
- `make -C apps/backend check-external-openapi` reports no diff.

Updated `docs/public/external-agent-access.md`,
`skills/kandev-external/SKILL.md`, and
`skills/kandev-external/references/api.md` with grants, reconciliation,
conflict recovery, unavailable fields, CLI usage, and the detailed-read and
hidden-settings boundaries.
