---
id: "01-prompt-transfer-api"
title: "Prompt transfer API"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-001
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-002
acceptance_criteria:
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.2
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.5
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.6
  - AC-TASKS-SAVED-PROMPT-TRANSFER-001.7
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.2
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.3
  - AC-TASKS-SAVED-PROMPT-TRANSFER-002.6
system_design:
  - ../../specs/tasks/system-design/saved-prompt-transfer.md
---

# Task 01: Prompt transfer API

## Summary

Add the `kandev_prompts` export document, the service methods that both entry
points use, and the HTTP routes that export all prompts, export one prompt, and
import a document.

## In scope

- `models.PromptExport`, `models.PromptPortable`, and document validation.
- `service.ParsePromptExport`, `service.ExportPrompts(ctx, names)`,
  `service.ExportPrompt(ctx, id)`, and `service.ImportPrompts` with
  whole-document validation, skip-by-name, the list-limit pre-check, and one
  change event.
- Controller methods and the `GET /api/v1/prompts/export`,
  `GET /api/v1/prompts/:id/export`, and `POST /api/v1/prompts/import` handlers.
  Import uses `manageConfig`.

## Out of scope

- Frontend, MCP tools (Task 02), and Prompt Sync changes.

## Acceptance

1. Export returns `version: 1`, `type: kandev_prompts`, and name and content for
   every saved prompt in list order, without other fields. Export by ID returns
   one entry or `404`. `ExportPrompts` with names returns those prompts or
   `ErrPromptNotFound`.
2. Import creates new names as manual prompts, skips existing names without
   changing them, and returns `created` and `skipped` in document order.
3. Invalid documents, duplicate names, and list-limit overflow create nothing
   and return `400` or `422`. A member without `org.config.manage` gets `403`.

## Verification

```bash
cd apps/backend && go test ./internal/prompts/...
cd apps/backend && golangci-lint run ./internal/prompts/...
```

## Likely files

- `apps/backend/internal/prompts/models/export.go` (new)
- `apps/backend/internal/prompts/models/export_test.go` (new)
- `apps/backend/internal/prompts/service/transfer.go` (new)
- `apps/backend/internal/prompts/service/transfer_test.go` (new)
- `apps/backend/internal/prompts/controller/controller.go`
- `apps/backend/internal/prompts/dto/dto.go`
- `apps/backend/internal/prompts/handlers/handlers.go`
- `apps/backend/internal/prompts/handlers/handlers_test.go`
- `apps/backend/internal/prompts/handlers/prompt_org_scope_test.go`

## Dependencies and risks

- Reuse `validPromptFields` and the store create path so limits and unique-name
  translation stay identical to `CreatePrompt`.
- See the plan for the concurrent-create risk.

## Results

- RED: `models/export_test.go` failed on undefined `PromptPortable` and
  `Validate`; `service/transfer_test.go` failed on undefined `ExportPrompts`,
  `ExportPrompt`, and `ImportPrompts`; handler transfer tests failed with 404
  before the routes existed.
- GREEN: document validation, service transfer methods, controller methods,
  and the three HTTP routes. Import reuses the create path via a new
  `persistPrompt` split so limits and unique-name translation match
  `CreatePrompt`, and publishes one `prompts.changed` event only when at
  least one prompt is created. The list-limit pre-check compares existing
  plus creating against `store.MaxPromptListItems` (exported constant).
- Verification: `cd apps/backend && go test -trimpath ./internal/prompts/...`
  passed (models, service, handlers, store, dto). `bash scripts/lint-go-changed`
  on all changed files reported 0 issues; `gofmt -l` clean.
- Deviation: the 413 check reads the body with `io.LimitReader` (workflow
  pattern) instead of `MaxBytesReader`, because `ShouldBindJSON` would surface
  an oversized body as 400. Handler tests live in new files
  (`prompt_transfer_test.go`, `prompt_org_scope_test.go`) per the 800-line
  test-file limit.

### Review correction

- Rollback now uses a store delete guarded by ID, manual ownership, name,
  content, and the original update revision. A row changed during rollback
  survives, appears in the partial result, and triggers `PromptsChanged`.
- The parser accepts exactly one YAML or JSON document. It rejects a second
  valid or malformed YAML document before import starts.
- Regression cases cover a concurrent edit and Prompt Sync adoption during a
  capacity failure, plus trailing YAML through HTTP and MCP with no row writes
  or change events.
- Verification: `cd apps/backend && go test -trimpath ./internal/prompts/service ./internal/prompts/handlers ./internal/mcp/handlers -run '^(TestParsePromptExportRejectsTrailingDocuments|TestImportPromptsLimitRollbackPreservesConcurrentChanges|TestHTTPImportPromptsRejectsTrailingYAMLDocuments|TestPromptTransferImportRejectsTrailingYAMLDocuments)$' -count=1` passed.

### CI portability correction

- The rollback query binds the stored integer flag as a parameter, as other
  prompt writes do. Run `make -C apps/backend sqlguard` when changing the query.
- The PostgreSQL regression checks that rollback preserves built-ins and edited
  prompts and deletes a row when the supplied revision still matches.
- Verification passed with `make -C apps/backend sqlguard` and the prompt store
  and service regression tests under `go test -race`, including
  `TestPostgresRepository_DeletePromptIfUnchanged` with PostgreSQL enabled.
