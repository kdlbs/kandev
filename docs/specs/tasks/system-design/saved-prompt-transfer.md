---
status: draft
system: tasks
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-001
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-002
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-003
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-004
---

# Saved Prompt Transfer System Design

## Purpose and boundaries

The prompts service owns saved-prompt names, content, validation, and the list
limit, so it also owns the portable prompt export document and its import.
Settings > Prompts and the configuration MCP server are two entry points to the
same service methods. The design reuses the workflow export dialog, the
existing prompt change event, and the shared prompt MCP permission check. It
does not change Prompt Sync, prompt references, or the existing shared prompt
tools.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-SAVED-PROMPT-TRANSFER-001` | [Data and contracts](#data-and-contracts), [Components and responsibilities](#components-and-responsibilities) |
| `REQ-TASKS-SAVED-PROMPT-TRANSFER-002` | [Control flow](#control-flow), [Failure and recovery](#failure-and-recovery), [Security](#security) |
| `REQ-TASKS-SAVED-PROMPT-TRANSFER-003` | [Components and responsibilities](#components-and-responsibilities) |
| `REQ-TASKS-SAVED-PROMPT-TRANSFER-004` | [MCP tools](#mcp-tools), [Security](#security) |

## Components and responsibilities

Backend, in `apps/backend/internal/prompts`:

- `models.PromptExport` and `models.PromptPortable` define the document and
  its `Validate` method.
- `service.ExportPrompts(ctx, names)` builds the document. A nil `names` list
  exports every saved prompt. A non-nil list exports those exact names in list
  order and returns `ErrPromptNotFound` for an unknown name.
- `service.ExportPrompt(ctx, id)` builds a one-prompt document by ID.
- `service.ImportPrompts(ctx, document)` validates the whole document,
  partitions entries into create and skip sets, checks the list limit, creates
  the new prompts, and publishes one `PromptsChanged` event when it creates at
  least one prompt.
- `service.ParsePromptExport(text)` decodes YAML or JSON (JSON is valid YAML)
  into the typed document for both entry points.
- `handlers` adds `GET /api/v1/prompts/export`, `GET /api/v1/prompts/:id/export`,
  and `POST /api/v1/prompts/import`.

Backend, in `apps/backend/internal/mcp`: see [MCP tools](#mcp-tools).

Frontend, in `apps/web`:

- `lib/api/domains/settings-api.ts` adds `exportPrompts`, `exportPrompt(id)`
  (both return text), and `importPrompts` (JSON result).
- `components/settings/prompt-transfer-actions.tsx` renders the Export All and
  Import buttons in the page header action area, before Add.
- `PromptRowActions` adds an Export icon button for every prompt row, before
  the open or edit button.
- `components/settings/use-prompt-transfer.ts` owns export and import dialog
  state, file reading, requests, toasts, and the prompt list refresh. Export
  All and row Export share one export dialog state.
- `components/settings/prompt-import-dialog.tsx` renders the file input, the
  YAML textarea, Cancel, and Import.
- `WorkflowExportDialog` gains an optional `fileName` prop (default
  `workflows.yaml`) and shows prompt exports with `prompts.yaml`.

All controls reuse `@kandev/ui` `Button`, `Dialog`, and `Textarea`, the
`settingsActionClassName` touch sizing, and the existing row icon-button sizing
(`max-md:size-11`, coarse pointer `size-11`), so phone composition matches the
workflow transfer controls. Copy uses the `settings` locale namespace in every
supported locale.

## Data and contracts

Export document:

```yaml
version: 1
type: kandev_prompts
prompts:
  - name: review-checklist
    content: |
      Check tests, docs, and error handling.
```

- `GET /api/v1/prompts/export` returns `200` with `application/x-yaml` and the
  document. Entries keep the repository list order: built-ins first, then by
  name.
- `GET /api/v1/prompts/:id/export` returns the one-prompt document, or `404`
  when the prompt does not exist.
- `POST /api/v1/prompts/import` accepts JSON `{ "yaml": "<document>" }` up to
  the existing 8 MiB prompt request limit. It returns
  `200 { "created": [names], "skipped": [names] }`. Both lists keep document
  order and are never `null`.

Validation rules match `CreatePrompt`: names and content are trimmed, must be
non-empty, and must respect `MaxPromptNameBytes` and `MaxPromptContentBytes`.
An empty `prompts` list is valid and creates nothing.

## MCP tools

The configuration MCP server registers two tools next to the shared prompt
tools in `internal/mcp/server/config_prompt_writes.go`. Both forward to the
backend over the existing MCP WebSocket actions:

| Tool | Arguments | WebSocket action | Result |
| --- | --- | --- | --- |
| `export_shared_prompts_kandev` | optional `names` (string array) | `ActionMCPExportSharedPrompts` | Document as JSON text |
| `import_shared_prompts_kandev` | `document` (YAML or JSON string) | `ActionMCPImportSharedPrompts` | `{ "created": [...], "skipped": [...] }` |

- The export tool sets the read-only, non-destructive, and idempotent hints.
  The import tool sets non-destructive and non-idempotent hints.
- `internal/mcp/handlers` adds the two handlers. They call the prompts service
  through a narrow `PromptTransfer` interface. The import handler checks
  `canWriteSharedPrompts` first.
- `internal/mcp/profile/builtin_catalog.go` maps both tools to
  `PackageConfiguration`. The Office catalog never includes that package; the
  task and automation catalogs include it only when the effective manifest
  explicitly grants the Configuration package (default policy: available),
  like every other configuration-management tool.
- `config/prompts/config-context.md` and `docs/public/automation-and-mcp.md`
  describe both tools. `docs/public/coverage.json` lists them.

## Control flow

Export All: button -> `exportPrompts()` -> handler -> `ExportPrompts(nil)` ->
`ListPrompts` -> YAML -> export dialog.

Row Export: row button -> `exportPrompt(id)` -> handler -> `ExportPrompt` ->
`GetPromptByID` -> YAML -> export dialog.

Import (HTTP and MCP) -> `ParsePromptExport` -> `ImportPrompts`:

1. Validate `type`, `version`, every entry, and trimmed-name uniqueness.
2. Load the saved prompts once. Mark each entry whose trimmed name exists as
   skipped.
3. Reject when existing count plus created count exceeds the 2,000-prompt list
   limit.
4. Create each remaining entry with the existing create path, then publish one
   change event.

After an HTTP import, the hook lists prompts, replaces the store list, closes
the dialog, and shows the created and skipped names. After an MCP import, open
Settings pages refresh from the existing `PromptsChanged` notification.

## Failure and recovery

- Invalid JSON, invalid YAML, wrong type or version, invalid entry, or
  duplicate name returns `400` (MCP: validation error) with a message that
  names the entry index or name. No prompt is created.
- A list-limit violation returns `422` (MCP: validation error). The service
  removes its new prompts if another writer fills the final slot during import.
  Cleanup matches the original manual row revision and leaves any prompt that a
  user edited or Prompt Sync adopted. Surviving rows appear in the partial
  result and trigger `PromptsChanged` before the limit error is returned.
- A concurrent create of the same name between step 2 and step 4 makes that
  create fail with `409`. Earlier creates remain, and the response is an error.
  A retry of the same document skips the prompts that now exist. The store has
  no multi-prompt transaction, and this race needs two simultaneous writers.
  Any import failure that leaves committed prompts publishes the change event
  so open clients refresh the partial result.
- An HTTP request or MCP document larger than 8 MiB is rejected (`413` over
  HTTP; the MCP handler checks the decoded document size before parsing).
- A row export of a deleted prompt returns `404`. An MCP export with an unknown
  name returns a not-found error.
- Other export failures return `500` and log the error.
- The frontend shows the backend message in an error toast and keeps the
  import dialog and its YAML.

## Persistence

No schema change. Imported prompts use the existing `custom_prompts` rows with
`source = manual`.

## Security

Both export routes use the same route group as `GET /api/v1/prompts` and need
no extra permission. The MCP export tool uses the configuration catalog, as
`get_shared_prompt_kandev` does. HTTP import uses the existing `manageConfig`
middleware (`org.config.manage`). MCP import uses `canWriteSharedPrompts`, the
same check as the other shared prompt writes. Built-in and synced prompts can
never be overwritten because existing names are skipped. Documents are decoded
into typed structs, and their size is bounded.

## Observability

HTTP import logs a rejected request at info level and an unexpected failure at
error level through the existing `logRejection` helper. The service logs
created and skipped counts at info level for both entry points.

## Related decisions

- None. The capability follows the existing workflow import and export pattern.
