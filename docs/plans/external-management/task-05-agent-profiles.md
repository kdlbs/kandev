---
id: external-management-05
title: Agent profiles
status: done
wave: 5
depends_on:
  - external-management-04
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.2
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Agent profiles

## Summary

Expose profile discovery and management for the agent profile grant.
Distinguish installation-wide settings from Office configuration tied to
a workspace.

## In scope

- Add agent and profile discovery and profile CRUD through native
  organization or Office workspace authorization. For installation-wide
  operations, explicitly check `authz.ScopeOrgConfigManage` in the external
  adapter before calling the controller.
- Share provider and model validation, agent settings interlock, profile
  version or reference checks, and existing notifications. Verify the
  stored agent and profile relationship on updates and deletes.
- Project supported fields and permitted references. Keep raw credential
  and environment secret values out of the contract. Regenerate the API
  and use the shared event attribution.
- Enforce the external field allowlist and require `configure_execution`
  on execution-affecting profile changes. Require `delete` for profile
  deletion.

## Out of scope

- New runtime installation or credential disclosure operations.
- Changing how workflows choose an effective agent profile.

## Acceptance

1. An authorized client can list, create, and edit a profile and assign
   its ID to a workflow when it has the execution configuration grant
   for that workflow. It can delete the profile with the additional
   deletion grant. Office operations use that workspace's authority.
2. A workspace manager without organization configuration scope cannot
   mutate installation-wide profiles. A different agent ID or workspace ID
   cannot retarget a profile mutation.
3. A basic profile grant preserves existing execution settings and uses
   native defaults on creation. A granted execution settings change still
   uses native validation, in-use checks, redacted DTOs, and notifications.

## Verification

Use an organization administrator, a workspace-only manager, and a
separate-workspace profile in the production route fixture. Exercise
create, update, stale or invalid references, non-forced in-use deletion,
and sanitized reads. Include a native UI or service update in the edit
interlock case and verify the external call observes the same conflict
and broadcasts only a successful change.

In the production route fixture, give an otherwise authorized token only
`agent_profiles`. Verify it can create a basic profile and is denied
explicit writes to flags, passthrough, permission modes, approvals, tool
selection, environment and provider routing, and executor bindings.
Include false, empty, and null payload fields and verify the profile
and notifications show no mutation. With `configure_execution`,
verify an allowed native change using inert fixture values. Test 403
without `delete` and preserved in-use validation with it. An Office
profile grant from a workspace-only manager must receive 403 before the
installation-wide controller is called.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^(TestExternalManagementProfiles.*|TestExternalAgentAPIMatchesOpenAPI)$' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/settings/controller ./internal/agent/settings/handlers ./internal/office/agents -run 'Test.*(Profile|AgentInstance)' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/agent/settings/{dto,controller,handlers}/`
- `apps/backend/internal/office/agents/`
- `apps/backend/internal/backendapp/external_management_profiles_test.go`
  and the external HTTP composition.
- `apps/backend/internal/externalagent/apiv1/`

## Dependencies and risks

Follows workspace and workflow configuration so the profile and workflow
reference can be exercised together. The same profile ID can be used by
several consumers. Keep native in-use and runtime capability checks on the
mutation path and review response field selection.

## Inputs

- [Agent profile design](../../specs/integrations/system-design/external-management.md#agent-profiles)
- `agent/settings/controller.Controller` profile CRUD and
  `office/agents.AgentService` for workspace-owned profile configuration.

## Results

The focused profile service and production-route tests passed for live
organization and Office workspace permissions, native create defaults,
execution and delete opt-ins, safe response fields, and mutation audit
records. The production fixture verified profile discovery alongside the
original task-options projection. It also checked that a created profile
could be assigned to a workflow step only with the execution opt-in. The
composed route and OpenAPI checks passed.
