---
id: "02-duplicate-api"
specification_version: 1
title: "Duplicate with changed values in one operation"
status: done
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
{"version":1,"inputs":["apps/backend/internal/agent/settings/controller/agent_config.go","apps/backend/internal/agent/settings/controller/claude_exact_model_policy_test.go","apps/backend/internal/agent/settings/controller/controller.go","apps/backend/internal/agent/settings/controller/profile_crud.go","apps/backend/internal/agent/settings/controller/profile_duplicate_test.go","apps/backend/internal/agent/settings/controller/profile_slots.go","apps/backend/internal/agent/settings/controller/profile_slots_test.go","apps/backend/internal/agent/settings/controller/reconciler_test.go","apps/backend/internal/agent/settings/dto/profile_contract.go","apps/backend/internal/agent/settings/handlers/profile_duplicate_changes_handlers_test.go","apps/backend/internal/agent/settings/handlers/profile_duplicate_handlers_test.go","apps/backend/internal/agent/settings/handlers/profile_handlers.go","apps/backend/internal/agent/settings/store/store.go"],"scenarios":[{"id":"copy-changes","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.3","AC-AGENTS-PROFILE-DUPLICATE-001.4","AC-AGENTS-PROFILE-DUPLICATE-001.6","AC-AGENTS-PROFILE-DUPLICATE-001.7","AC-AGENTS-PROFILE-DUPLICATE-001.8","AC-AGENTS-PROFILE-DUPLICATE-002.4","AC-AGENTS-PROFILE-DUPLICATE-002.5"],"setup":"Source with env vars, a workspace secret slot, flags, and MCP config","action":"Duplicate with changed name, model, env vars, and MCP config, then with an empty body","expected":"The copy has the changes and new slot IDs; the source row is byte-equal; the empty body gives an exact copy","check":"Go controller tests on SQLite","surfaces":[],"risk":"high","cadence":"early","owner":"02-duplicate-api"},{"id":"copy-rejects","ac":["AC-AGENTS-PROFILE-DUPLICATE-001.5","AC-AGENTS-PROFILE-DUPLICATE-001.9","AC-AGENTS-PROFILE-DUPLICATE-002.9"],"setup":"Invalid flag, empty name, exact-model conflict, unknown ID, workspace-owned source, and a source edited during the copy","action":"Duplicate each","expected":"400 or 404 with the update message, or a clean retry; no partial row","check":"Go controller and handler tests","surfaces":[],"risk":"high","cadence":"early","owner":"02-duplicate-api"}]}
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

```json
[{"id":"copy-changes","attempt":1,"revision":"e0d63e0270b8c371b8f6469443aea7a2475142c6","digest":"954cc6c7ffddcc496d5fa1f6c54c519c565c8f104ba067b345d7401b1dec70e1","steps":"Unset inherited KANDEV_* variables, then run (cd apps/backend && go test -trimpath ./internal/agent/settings/controller ./internal/agent/settings/handlers -run 'Duplicate|UpdateProfile|WorkspaceSlot|ExactModel' -count=1); run bash scripts/lint-go-changed on the declared Go inputs and verify git diff --check and gofmt -l.","observed":"A duplicate retained the source byte-for-byte, applied the requested name, model, environment and MCP overrides, generated fresh workspace slot IDs, and preserved the empty-body copy behavior. The focused controller and handler suites passed.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-focused-go.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-go-lint.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-code-commit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-fix-commit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/controller/profile_duplicate_test.go","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/handlers/profile_duplicate_changes_handlers_test.go"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-focused-go.log":"b807d45605554b282c3522b4efad9e620e826cebe8414afc04c8741f7e66c4bb","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-go-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-code-commit.log":"13994a15cf36dbd3c2db0bc7a15f08ded3e72d5fb7ea3e76ab80a8de0ebcc03f","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-fix-commit.log":"dbef57cf280d067ceadf3ff207ade808fe05ae2a03dc6d5c90986c3306cb021a","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/controller/profile_duplicate_test.go":"b05bf7358d7ecbfa4a4608243fcfe38772bd9de479e690fda36db2deae0757d1","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/handlers/profile_duplicate_changes_handlers_test.go":"bbd9913e0c1a2502e796b304ef052a0dab83c9799ddf2fe91d0a0a1c9fe221c3"},"verdict":"pass"},{"id":"copy-rejects","attempt":1,"revision":"e0d63e0270b8c371b8f6469443aea7a2475142c6","digest":"954cc6c7ffddcc496d5fa1f6c54c519c565c8f104ba067b345d7401b1dec70e1","steps":"Unset inherited KANDEV_* variables, then run (cd apps/backend && go test -trimpath ./internal/agent/settings/controller ./internal/agent/settings/handlers -run 'Duplicate|UpdateProfile|WorkspaceSlot|ExactModel' -count=1); run bash scripts/lint-go-changed on the declared Go inputs and verify git diff --check and gofmt -l.","observed":"Invalid flag, empty name, exact-model conflict, unknown ID, workspace-owned source and source changes during copy were covered; invalid requests returned the expected client error, missing sources were not copied, and retry used the updated source. The saved failing run caught an invalid CLI flag being returned as HTTP 500; the follow-up classified the validation error and the passing focused run returned HTTP 400.","evidence":["/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-focused-go.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-go-lint.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-code-commit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-fix-commit.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-cli-flag-red.log","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/controller/profile_duplicate_test.go","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/handlers/profile_duplicate_changes_handlers_test.go"],"sha256":{"/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-focused-go.log":"b807d45605554b282c3522b4efad9e620e826cebe8414afc04c8741f7e66c4bb","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-go-lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-code-commit.log":"13994a15cf36dbd3c2db0bc7a15f08ded3e72d5fb7ea3e76ab80a8de0ebcc03f","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-fix-commit.log":"dbef57cf280d067ceadf3ff207ade808fe05ae2a03dc6d5c90986c3306cb021a","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/.kandev-artifacts/runs/settings-consistency-22484/task02-cli-flag-red.log":"0f479a5b5ad08dcc384032cd421b88001b5eac54b6a8f93fec45a9be6f24b6ad","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/controller/profile_duplicate_test.go":"b05bf7358d7ecbfa4a4608243fcfe38772bd9de479e690fda36db2deae0757d1","/home/worker/.kandev/tasks/help-me-improve-the_kerfwfcv/kdlbs-kandev/apps/backend/internal/agent/settings/handlers/profile_duplicate_changes_handlers_test.go":"bbd9913e0c1a2502e796b304ef052a0dab83c9799ddf2fe91d0a0a1c9fe221c3"},"verdict":"pass"}]
```
