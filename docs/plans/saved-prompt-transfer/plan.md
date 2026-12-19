---
status: draft
created: 2026-12-11
requirements:
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-001
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-002
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-003
  - REQ-TASKS-SAVED-PROMPT-TRANSFER-004
system_design:
  - ../../specs/tasks/system-design/saved-prompt-transfer.md
---

# Saved prompt transfer

## Overview

Give saved prompts the same transfer features as workflows: Export All, a
per-prompt Export, Import, and configuration MCP tools. The backend adds a
`kandev_prompts` YAML document, two export routes, and one import route. Import
creates prompts whose names are new and skips existing names. The frontend adds
two toolbar buttons and a row Export button, reuses the workflow export dialog,
and adds a prompt import dialog. The configuration MCP server adds
`export_shared_prompts_kandev` and `import_shared_prompts_kandev`.

| Workflows | Prompts |
| --- | --- |
| Export All (section toolbar) | Export All (section toolbar) |
| Import (section toolbar, file or paste) | Import (section toolbar, file or paste) |
| Export on each workflow card | Export on each prompt row |
| `export_workflow_kandev` / `import_workflow_kandev` | `export_shared_prompts_kandev` / `import_shared_prompts_kandev` |
| Skip existing names, report created and skipped | Same |
| Import preview for agent profile selection | Not needed: prompts reference no profiles |

## Requirements and design

- [Requirements](../../specs/tasks/requirements/saved-prompt-transfer.md)
- [System design](../../specs/tasks/system-design/saved-prompt-transfer.md)

## Tasks

| Task | Wave | Depends on | Result |
| --- | --- | --- | --- |
| [01 Prompt transfer API](task-01-prompt-transfer-api.md) | 1 | none | Export all, export one, and import over HTTP |
| [02 Prompt transfer MCP tools](task-02-prompt-transfer-mcp-tools.md) | 2 | 01 | `export_shared_prompts_kandev` and `import_shared_prompts_kandev` |
| [03 Prompt transfer settings UI](task-03-prompt-transfer-settings-ui.md) | 2 | 01 | Export All, row Export, and Import in Settings > Prompts, desktop and phone, with E2E |
| [04 Public documentation](task-04-public-documentation.md) | 3 | 02, 03 | Public docs describe Settings transfer and the MCP tools |

Tasks 02 and 03 touch disjoint files and are parallel-safe after Task 01.

## ASCII UI preview

### UI-01: Custom prompts toolbar (Settings > Prompts, idle)

Desktop. The Export All and Import buttons sit before the existing Add button
in the custom prompts section action area. Each row gains an Export icon button
`[v]` before its existing open or edit button. Button order is a requirement;
spacing is illustrative.

```text
+--------------------------------------------------------------------------+
| Custom prompts                    [v Export all] [^ Import] [+ Add prompt] |
|--------------------------------------------------------------------------|
| [ Search prompts...                                                    ] |
| code-review                                          [v] [Edit] [Delete] |
| review-checklist                                     [v] [Edit] [Delete] |
+--------------------------------------------------------------------------+
```

Phone. The action row wraps below the heading. Each toolbar button and row
icon button is at least 44 px high.

```text
+-------------------------------+
| Custom prompts                |
| [v Export all] [^ Import]     |
| [+ Add prompt]                |
|-------------------------------|
| [ Search prompts...         ] |
| code-review   [v] [Edit] [Del]|
+-------------------------------+
```

### UI-02: Export dialog (after Export All or row Export)

Reuses the workflow export dialog. A row export shows a document with one
prompt. Download saves `prompts.yaml`. On phone, the
footer buttons stack and are touch-sized.

```text
+----------------------------------------------------+
| Export prompts                                  [x] |
| +------------------------------------------------+ |
| | version: 1                                     | |
| | type: kandev_prompts                           | |
| | prompts:                                       | |
| |   - name: code-review                          | |
| |     content: |                                 | |
| |       ...                                      | |
| +------------------------------------------------+ |
|                     [Close] [v Download] [Copy]    |
+----------------------------------------------------+
```

### UI-03: Import dialog

Mirrors the workflow import dialog without the profile selection step. Import
is disabled while the YAML is empty or a request is running. A rejected import
keeps the dialog open with its YAML and shows an error toast.

```text
+----------------------------------------------------+
| Import prompts                                  [x] |
| Upload YAML file                                    |
| [Choose file] no file selected                      |
| Or paste YAML                                       |
| +------------------------------------------------+ |
| | version: 1                                     | |
| | type: kandev_prompts                           | |
| | prompts:                                       | |
| |   - name: My prompt                            | |
| |     content: ...                               | |
| +------------------------------------------------+ |
|                               [Cancel] [Import]    |
+----------------------------------------------------+
```

Preview mapping: UI-01 covers AC-001.1, AC-001.6, AC-002.1, AC-002.7, and
AC-003.1. UI-02 covers AC-001.2, AC-001.3, and AC-001.6. UI-03 covers AC-002.1, AC-002.4, and
AC-002.5.

## Verification strategy

- Go unit and handler tests cover the document format, validation, skip
  behavior, the list limit, events, and authorization.
- MCP server and handler tests cover tool registration, catalog membership,
  argument forwarding, results, and the write permission.
- Vitest covers the transfer hook and the API client.
- Playwright covers Export All, row Export, import with one created and one
  skipped prompt, and a rejected import on desktop, plus the phone composition
  and touch targets.

## Risks

- The store has no multi-prompt transaction. A concurrent create of the same
  name during an import can leave earlier prompts created and return `409`. A
  retry skips them. This needs two simultaneous writers.
- A capacity race can occur after the import pre-check. Rollback must preserve
  any imported row that has since been edited or adopted by Prompt Sync.
- The import body limit is 8 MiB. A larger export must be split by hand.

## Exclusions

Selecting a subset in Settings, overwrite or merge on import, sync ownership
transfer, and CLI commands.
