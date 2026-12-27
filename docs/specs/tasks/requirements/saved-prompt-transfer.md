---
status: draft
system: tasks
created: 2026-12-11
owners:
  - kandev
---

# Saved Prompt Transfer Requirements

## Overview

Operators need to copy their saved prompts between Kandev instances, back them
up, and share them, the same way they already move workflows with Export All,
per-item Export, Import, and the configuration MCP tools. The task system owns this contract because it owns saved-prompt
authority and [saved prompt delivery](saved-prompt-delivery.md). Prompt Sync
remains the repository-backed reconciliation path; this capability is a
one-shot file copy.

## Terminology

- **Prompt export document:** A YAML document with `version`, `type`, and a
  `prompts` list of `name` and `content` entries.
- **Saved prompt:** A built-in, manual, override, or synced prompt listed in
  Settings > Prompts.

## Requirements

### REQ-TASKS-SAVED-PROMPT-TRANSFER-001: Export saved prompts

**Intent:** Produce a portable document that contains every saved prompt or one
selected prompt.

**User story:** As an operator, I want to export all my prompts or one prompt,
so that I can back them up or import them in another Kandev instance.

#### Acceptance criteria

- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.1:** Settings > Prompts shall offer a
  localized Export All action on desktop and phone.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.2:** Export All shall show a dialog with
  a prompt export document that has `version: 1`, `type: kandev_prompts`, and
  one entry per saved prompt with its current saved name and content, in the
  saved-prompt list order: built-ins first, then by name. The document shall
  not contain IDs, timestamps, sources, alternate versions, or conflict state.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.3:** The export dialog shall offer Copy
  and Download actions. Download shall save the document as `prompts.yaml`.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.4:** When the export request fails, the
  page shall show a localized error toast and no export dialog.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.5:** Export shall be available to every
  user who can list saved prompts and shall not change any prompt.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.6:** Each prompt row shall offer a
  localized Export action on desktop and phone, for built-in, manual, override,
  and synced prompts. It shall open the same export dialog with a document that
  contains only that prompt's current saved name and content.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-001.7:** Exporting a prompt that no longer
  exists shall show a localized error toast and no export dialog.

### REQ-TASKS-SAVED-PROMPT-TRANSFER-002: Import prompts from a document

**Intent:** Create the prompts of an export document without overwriting the
prompts that already exist.

**User story:** As an operator, I want to import a prompts file, so that my
prompts from another instance become available for `@name` references.

#### Acceptance criteria

- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.1:** Settings > Prompts shall offer a
  localized Import action on desktop and phone. It shall open a dialog that
  accepts a `.yml` or `.yaml` file upload or pasted YAML.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.2:** Import shall create one manual
  prompt for each document entry whose trimmed name does not match an existing
  saved prompt. It shall skip each entry whose name already exists, including
  a built-in or synced name, without changing the existing prompt.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.3:** Import shall reject the whole
  document, and create no prompt, when the YAML is invalid, the `type` is not
  `kandev_prompts`, the `version` is unsupported, an entry fails saved-prompt
  name or content validation, two entries share a trimmed name, or the result
  would exceed the saved-prompt list limit.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.4:** After a successful import, the
  dialog shall close and a toast shall list the created and skipped names. The
  prompt list shall show the created prompts without a reload, and they shall
  be available to subsequent `@name` expansion.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.5:** After a rejected import, the dialog
  shall stay open with its YAML and show a localized error toast with the
  backend reason.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.6:** Import shall require the
  configuration-management authority that prompt creation requires.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-002.7:** Export All and Import shall be
  disabled while a prompt is being created, edited, deleted, or saved.

### REQ-TASKS-SAVED-PROMPT-TRANSFER-003: Phone composition

**Intent:** Operators on a phone can export and import prompts.

#### Acceptance criteria

- **AC-TASKS-SAVED-PROMPT-TRANSFER-003.1:** On phone or coarse-pointer devices,
  the Export All, Import, row Export, dialog, file, Copy, Download, and Cancel
  controls shall have hit areas at least 44 pixels high, and the dialogs shall
  fit the viewport without horizontal page overflow.

### REQ-TASKS-SAVED-PROMPT-TRANSFER-004: Configuration MCP transfer tools

**Intent:** A configuration agent can export and import saved prompts with the
same document and rules as Settings.

**User story:** As an operator working with a configuration agent, I want it to
export and import prompts, so that I can move prompts without leaving the
conversation.

#### Acceptance criteria

- **AC-TASKS-SAVED-PROMPT-TRANSFER-004.1:** Configuration and external MCP
  clients shall expose `export_shared_prompts_kandev` and
  `import_shared_prompts_kandev`. Task, Office, and automation catalogs shall
  exclude them, as they exclude the other shared prompt tools.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-004.2:** `export_shared_prompts_kandev` shall
  accept an optional list of exact saved prompt names. Without names it shall
  return the Export All document. With names it shall return a document with
  only those prompts in list order. An unknown name shall fail the call and
  return no document. The result shall be the document as JSON text, and the
  tool shall be read-only.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-004.3:** `import_shared_prompts_kandev` shall
  accept a `document` string in YAML or JSON and apply the same create, skip,
  and rejection rules as Settings import. It shall return the created and
  skipped names.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-004.4:** `import_shared_prompts_kandev` shall
  require `org.config.manage`, as the other shared prompt writes do. A denied or
  rejected call shall create no prompt and return an error without database
  details.
- **AC-TASKS-SAVED-PROMPT-TRANSFER-004.5:** The configuration agent context and
  public MCP documentation shall describe both tools.

## Out of scope

- Selecting a subset of prompts for export in Settings.
- Overwriting, renaming, or merging prompts on import.
- Preserving sync ownership, overrides, alternate versions, or built-in status
  across instances.
- CLI commands for prompt transfer.
- Changes to Prompt Sync.
