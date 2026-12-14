---
id: external-execution-settings-01
title: Round-trip global profile settings
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007
acceptance_criteria:
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.2
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.1
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.3
  - AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.4
system_design:
  - ../../specs/integrations/system-design/external-management.md
---

# Round-trip global profile settings

## Summary

Start with `TestExternalProfileExecutionRoundTrip` in backendapp. Confirm the missing behavior through the external API before implementing it.

## In scope

Extend the profile schema, field checks, native mapping and opt-in list projection. Preserve default reads and basic edits. Update generated bindings, effective capabilities and remote commands with their tests.

## Out of scope

Browser changes, credential lifecycle, new deletion operations and runtime policy changes.

## Acceptance

- Create and reread literal, direct and workspace sources. Verify empty literal, omitted patch, explicit removal, stable IDs on rename of the profile and a fresh slot on provider destination change.
- Reject foreign or invented IDs, mixed sources, forbidden secrets, dynamic slots and private executor violations. Without the execution grant even null or false execution input fails before dispatch.
- Exercise existing projection tests with stale text on a referenced entry. Assert no value leakage through success, errors or logs and no new Office fields.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestExternalProfileExecutionRoundTrip$' -count=1 -v)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/externalagent/profiles ./internal/agent/settings/controller ./internal/task/handlers ./internal/backendapp ./internal/launcher/remote -run 'External|Management|Profile|MCP|WorkspaceSlot|Remote' -count=1)
make -C apps/backend check-external-openapi
```

## Files likely touched

- `apps/backend/internal/externalagent/profiles/service.go`
- `apps/backend/internal/externalagent/profiles/service_test.go`
- `apps/backend/internal/task/handlers/external_management_profiles.go`
- `apps/backend/internal/backendapp/external_management_profiles_test.go`
- `apps/backend/internal/launcher/remote/profiles.go`
- `apps/backend/internal/externalagent/apiv1/openapi.yaml`
- `apps/backend/internal/externalagent/apiv1/contract.gen.go`
- `apps/backend/internal/backendapp/external_management_discovery_test.go`

## Dependencies and parallelism

No prerequisite. Execute sequentially against the shared external contract.

## Risks

A missing removal acknowledgement can silently disconnect workspace bindings.

## Inputs

[Requirements](../../specs/integrations/requirements/external-management.md) and
[design](../../specs/integrations/system-design/external-management.md#shared-execution-settings).

## Results

Added `env_vars`, provider workspace-slot intent, and
`removed_workspace_secret_slot_ids` to the external profile schema. Global
profile reads accept `include_execution=true` and return a nonsecret
`execution` projection. Create and patch return the same projection when they
touch execution settings. Bound environment entries never repeat literal text,
while unbound empty literals emit `value:""`. Null nested members, mixed
sources, unknown fields, inline credentials, and execution writes without
`configure_execution` fail before native dispatch.

Detailed reads check current secret-reference visibility. Invisible references
and credential-bearing legacy literals, environment keys, CLI flags, command
prefixes, or provider URLs are omitted and named in `execution.unavailable`.
External writes reject the same inline credentials before native dispatch and
reject removal-only updates without an environment replacement.

Verified with `TestExternalProfileExecutionRoundTrip` in backendapp plus the
profile service execution tests, and `make -C apps/backend
check-external-openapi`.
