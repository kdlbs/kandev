---
id: "02-duplicate-api"
specification_version: 1
title: "Duplicate with changed values in one operation"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DUPLICATE-001
  - REQ-AGENTS-PROFILE-DUPLICATE-002
acceptance_criteria:
  - AC-AGENTS-PROFILE-DUPLICATE-001.3
  - AC-AGENTS-PROFILE-DUPLICATE-001.4
  - AC-AGENTS-PROFILE-DUPLICATE-001.5
  - AC-AGENTS-PROFILE-DUPLICATE-001.6
  - AC-AGENTS-PROFILE-DUPLICATE-001.7
  - AC-AGENTS-PROFILE-DUPLICATE-001.8
  - AC-AGENTS-PROFILE-DUPLICATE-001.9
  - AC-AGENTS-PROFILE-DUPLICATE-002.4
  - AC-AGENTS-PROFILE-DUPLICATE-002.5
  - AC-AGENTS-PROFILE-DUPLICATE-002.9
system_design:
  - ../../specs/agents/system-design/profile-duplicate.md
---

# Task 02: Duplicate with changed values in one operation

## Summary

The duplicate endpoint accepts optional profile changes and MCP config for the copy. It validates them like an update and never writes the source.

## In scope

- The optional request body and error mapping.
- Extraction of `applyProfileChanges` from `UpdateProfile`.
- Controller and handler tests.

## Out of scope

- Web changes.
- Repository or schema changes.

## Acceptance

- A copy with changes is created in one transaction and the source row is unchanged.
- An empty body returns the same result as before.
- `UpdateProfile` tests pass without changes to their expectations.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/settings/controller/agent_config.go","apps/backend/internal/agent/settings/controller/profile_crud.go","apps/backend/internal/agent/settings/controller/profile_duplicate_test.go","apps/backend/internal/agent/settings/controller/profile_slots.go","apps/backend/internal/agent/settings/controller/profile_slots_test.go","apps/backend/internal/agent/settings/dto/profile_contract.go","apps/backend/internal/agent/settings/handlers/profile_duplicate_handlers_test.go","apps/backend/internal/agent/settings/handlers/profile_handlers.go","apps/backend/internal/agent/settings/store/store.go"],"scenarios":[{"id":"copy-changes","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.3","AC-AGENTS-PROFILE-DUPLICATE-001.4","AC-AGENTS-PROFILE-DUPLICATE-001.6","AC-AGENTS-PROFILE-DUPLICATE-001.7","AC-AGENTS-PROFILE-DUPLICATE-001.8","AC-AGENTS-PROFILE-DUPLICATE-002.4","AC-AGENTS-PROFILE-DUPLICATE-002.5"],"setup":"Source with env vars, a workspace secret slot, flags, and MCP config","action":"Duplicate with changed name, model, env vars, and MCP config, then with an empty body","expected":"The copy has the changes and new slot IDs; the source row is byte-equal; the empty body gives an exact copy","check":"Go controller tests on SQLite","surfaces":[],"risk":"high","cadence":"early","owner":"02-duplicate-api"},{"id":"copy-rejects","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.5","AC-AGENTS-PROFILE-DUPLICATE-001.9","AC-AGENTS-PROFILE-DUPLICATE-002.9"],"setup":"Invalid flag, empty name, exact-model conflict, unknown ID, workspace-owned source, and a source edited during the copy","action":"Duplicate each","expected":"400 or 404 with the update message, or a clean retry; no partial row","check":"Go controller and handler tests","surfaces":[],"risk":"high","cadence":"early","owner":"02-duplicate-api"}]}
```

## Verification

- `copy-changes`: Duplicate with changed name, model, env vars, and MCP config, then with an empty body. Expected: The copy has the changes and new slot IDs; the source row is byte-equal; the empty body gives an exact copy. Check: Go controller tests on SQLite.
- `copy-rejects`: Duplicate each. Expected: 400 or 404 with the update message, or a clean retry; no partial row. Check: Go controller and handler tests.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/settings/controller ./internal/agent/settings/handlers -run 'Duplicate|UpdateProfile|WorkspaceSlot|ExactModel' -count=1)
git diff --check
```

## Files likely touched

The scenario inputs above.

## Dependencies

None.

## Risks

- `UpdateProfile` is long and order-sensitive. Move code without reordering the validation.
- Unset inherited `KANDEV_*` variables before Go tests.

## Parallelism

`sequential`

## Inputs

- `controller/profile_crud.go`: `UpdateProfile`, `DuplicateProfile`, `duplicateClone`.
- `controller/profile_duplicate_test.go`: `TestDuplicateProfile_CopiesFullConfiguration`.
- `handlers/profile_handlers.go`: `httpDuplicateProfile`, `updateProfileMcpConfigRequest`.

## Results

Pending.
