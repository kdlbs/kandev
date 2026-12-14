---
created: 2026-12-14
status: in_progress
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007
system_design:
  - ../../specs/integrations/system-design/external-management.md
legacy_specs: []
---

# Reconcile profiles and workspace MCP through external management

## Overview

[Issue #5875](https://github.com/kdlbs/kandev/issues/5875) extends the
[external contract](../../specs/integrations/requirements/external-management.md)
using the [existing management design](../../specs/integrations/system-design/external-management.md#shared-execution-settings).

## Evidence and scope

Reproduce by tracing a global profile create with both grants and an
`env_vars` entry. The external schema lacks that field and the profile
service rejects non-nil environment input even before native dispatch.
The execution classifier recognizes provider slot intent but the accepted
field sets omit it. Direct provider references already map into native
requests. The read projection excludes them. The external OpenAPI document
has no workspace MCP catalog or profile assignment paths. Browser writes
use InterimSettingsInterlock by design. This is a source trace only.

## Technical approach

Extend generated HTTP operations and the existing remote client. Reuse
native authorization, slot identity, catalog and conditional selection
writes. Keep browser routes, Office profiles, resource deletion, OAuth,
secret creation and rotation, and runtime scheduling unchanged.

## Work orders

| Order | Outcome | Depends on | Status |
| --- | --- | --- | --- |
| [01](task-01-profiles.md) | Profile configuration round trip | None | done |
| [02](task-02-catalog.md) | Workspace catalog edits | 01 | done |
| [03](task-03-selections.md) | Conditional profile assignment | 02 | done |
| [04](task-04-workflow.md) | Two-workspace proof and client guidance | 01–03 | pending |

Implement sequentially. The first three orders share the generated interface
and discovery tests. Each ships its own routes, client mapping and tests.

## Tests and verification

Start with the named failing route test in each order. Run each order's
commands from the repository root. Regenerate after each schema edit with
`(cd apps/backend/internal/externalagent/apiv1 && go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml openapi.yaml)`.

## E2E tests

Use authenticated HTTP and the runtime receiver fixture in order 04.
Record simulated executor evidence separately from any live cluster run.

## Risks and open questions

Legacy text may contain credentials. Fail closed where classification
is ambiguous. Preserve native recipient changes even when an old slot ID
is supplied. Treat selections as direct profile membership per workspace.
No individual tool registry or repository-specific override is required.

## Verification results

Implemented. The external schema exposes profile execution settings, the
workspace MCP catalog, and conditional profile selections. Generated bindings,
capabilities, remote commands, the portable skill, and the public guide were
updated.

- `TestExternalProfileExecutionRoundTrip`, `TestExternalMCPCatalogRoundTrip`,
  `TestExternalMCPProfileSelections`, and `TestExternalSharedExecutionWorkflow`
  pass in `internal/backendapp`.
- The full `internal/backendapp` suite passes, as do the profile, MCP catalog,
  settings store and controller, task-handler, external-agent, and remote
  command suites.
- `make -C apps/backend check-external-openapi` reports no diff.
- `(cd apps/backend && go build -trimpath ./...)` and
  `bash scripts/lint-go-changed` pass for the changed packages.
- Security coverage includes detailed-read grant enforcement, revoked access,
  mixed visible/restricted definitions, credential-shaped environment keys and
  CLI flags, inline credential rejection, hidden connection/binding replacement
  guards, nested environment source validation, empty-legacy projection, and
  null selection-ID rejection. The external OpenAPI declares the 400 and 413
  responses those write and detail paths can return.
- The two-workspace proof creates the profile through bearer HTTP and binds its
  returned provider workspace slot, then verifies per-workspace provider and
  MCP resolution with a test double. Production-launch evidence for a
  repository-free member task remains pending; the double does not call the
  production launch path, and no live cluster run was performed.
