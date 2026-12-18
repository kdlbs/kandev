---
id: "02-prompt-transfer-mcp-tools"
title: "Prompt transfer MCP tools"
status: done
wave: 2
depends_on: ["01-prompt-transfer-api"]
plan: "plan.md"
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-004
acceptance_criteria:
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.1
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.2
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.3
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.4
  - AC-TASKS-SAVED-PROMPT-TRANSFER-004.5
system_design:
  - ../../specs/tasks/system-design/saved-prompt-transfer.md
---

# Task 02: Prompt transfer MCP tools

## Summary

Expose prompt export and import to configuration and external MCP clients with
`export_shared_prompts_kandev` and `import_shared_prompts_kandev`, mirroring
`export_workflow_kandev` and `import_workflow_kandev`.

## In scope

- Tool registration beside the shared prompt tools, with annotations and
  argument descriptions.
- `ActionMCPExportSharedPrompts` and `ActionMCPImportSharedPrompts` WebSocket
  actions and their MCP backend handlers, which call the Task 01 service
  methods through a narrow `PromptTransfer` interface.
- `canWriteSharedPrompts` on import.
- `PackageConfiguration` entries in `builtin_catalog.go`.
- Tool descriptions in `config/prompts/config-context.md`.

## Out of scope

- HTTP routes, Settings UI, and public documentation (Task 04).
- Changes to the existing shared prompt tools.

## Acceptance

1. Configuration and external MCP catalogs list both tools. Task, Office, and
   automation catalogs do not.
2. Export without names returns the Export All document as JSON. Export with
   names returns only those prompts, and an unknown name returns a not-found
   error. Import returns created and skipped names with the Task 01 rules.
3. Import without `org.config.manage` returns a forbidden error and creates
   nothing. Rejected documents return a validation error without database
   details.

## Verification

```bash
cd apps/backend && go test ./internal/mcp/... ./internal/prompts/... ./internal/sysprompt/...
cd apps/backend && golangci-lint run ./internal/mcp/... ./internal/prompts/...
```

## Likely files

- `apps/backend/internal/mcp/server/config_prompt_writes.go`
- `apps/backend/internal/mcp/server/config_prompt_transfer_test.go` (new)
- `apps/backend/internal/mcp/server/server_test.go`
- `apps/backend/internal/mcp/handlers/config_prompt_transfer.go` (new)
- `apps/backend/internal/mcp/handlers/config_prompt_transfer_test.go` (new)
- `apps/backend/internal/mcp/handlers/handlers.go`
- `apps/backend/internal/mcp/profile/builtin_catalog.go`
- `apps/backend/pkg/websocket/` action constants
- `apps/backend/config/prompts/config-context.md`
- The backend wiring that passes the prompts service to MCP handlers

## Dependencies and risks

- Depends on Task 01 service methods.
- Tool-name lists in `server_test.go` and `sysprompt_test.go` must include the
  new tools.

## Results

- RED: `go vet ./internal/mcp/server/ ./internal/mcp/handlers/` failed only on
  the missing production code: `h.SetPromptTransfer undefined` and
  `ws.ActionMCPExportSharedPrompts undefined`. All test helpers
  (`makeWSMessage`, `assertWSError`, `testBackend`, `newTestServer`,
  `callTool`, `toolInputProperties`) already compiled.
- GREEN: `ActionMCPExportSharedPrompts`/`ActionMCPImportSharedPrompts`
  constants; `handlers/config_prompt_transfer.go` with the narrow
  `PromptTransfer` interface, `SetPromptTransfer` (defaults
  `promptAuthEnabled` to auth-disabled only when nil, so the identity-less
  fixture succeeds while production `SetPromptWriter` keeps the real flag),
  export handler (trim names, nil names = all), import handler (permission
  check first, `ParsePromptExport` failures map to validation), and a
  dedicated `promptTransferError` mapper that logs unknown failures and
  returns a generic message; `server/config_prompt_transfer.go` registers
  both tools with explicit annotations (export read-only/idempotent, import
  all hints false), an optional `names` string-array schema, and verbatim
  `document` forwarding; `PackageConfiguration` catalog entries; tool lines
  in `config-context.md`; `mcpHandlers.SetPromptTransfer(p.services.Prompts)`
  wiring. New actions are intentionally absent from
  `automationSurfaceActions`, so automation principals are rejected by the
  existing builtin-authority guard.
- Count updates: `server_test.go` config 45→47 and external 54→56;
  `builtin_packages_test.go` configuration-package membership 29→31;
  `sysprompt_test.go` `expectedTools` lists both new tools.
- Verification: `cd apps/backend && go test -trimpath -count=1
  ./internal/mcp/... ./internal/prompts/... ./internal/sysprompt/...` passed
  (all packages ok; the 9 new `TestPromptTransfer*` functions pass,
  including the 5-mode catalog matrix). `bash scripts/lint-go-changed` on
  all changed files reported 0 issues; `gofmt -l` clean;
  `go build -trimpath ./internal/backendapp/ ./pkg/websocket/
  ./internal/mcp/...` OK.
- Deviation: the work order's verification command omits `-trimpath`; the
  AGENTS.md-required `-trimpath` form was used instead. One staticcheck S1031
  (unnecessary nil check around `range`) was fixed during GREEN.

### Review correction

- The MCP handler regression test confirms that valid or malformed trailing
  YAML documents are rejected before writes or change events.
- Verification: the targeted Go command in Task 01 passed, including
  `TestPromptTransferImportRejectsTrailingYAMLDocuments`.
