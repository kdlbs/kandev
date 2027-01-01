---
status: draft
system: agents
created: 2026-08-11
owners:
  - kandev
---
# Duplicate an Agent Profile Requirements

## Overview

Profiles are the per-agent configuration unit (model, mode, config options, CLI flags, env vars, launcher prefix, auto-approve). Creating a variant of an existing profile means re-entering every field by hand today: there is no way to start from a working configuration. Users need a Duplicate action that copies a profile's full configuration under a new name, so they can tweak the copy (a different model, an extra CLI flag, a sandbox launcher) without touching the source.

## Requirements

### REQ-AGENTS-PROFILE-DUPLICATE-001: Duplicate an Agent Profile

**Intent:** Profiles are the per-agent configuration unit (model, mode, config options, CLI flags, env vars, launcher prefix, auto-approve). Creating a variant of an existing profile means re-entering every field by hand today: there is no way to start from a working configuration. Users need a Duplicate action that copies a profile's full configuration under a new name, so they can tweak the copy (a different model, an extra CLI flag, a sandbox launcher) without touching the source.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DUPLICATE-001.1:** Every profile row on the settings agents page (`/settings/agents`, the "Manage existing profiles by agent" list) gets a **Duplicate** action.
- **AC-AGENTS-PROFILE-DUPLICATE-001.2:** The profile settings page (`/settings/agents/<agent>/profiles/<id>`) gets the same **Duplicate** action in its header.
- **AC-AGENTS-PROFILE-DUPLICATE-001.3:** Duplicating creates a new profile that is a faithful copy of the source's configuration: the chosen name, model, fallback model, auto-fallback, mode, config options, allow-indexing, auto-approve, CLI passthrough, CLI flags, env vars, command prefix, enabled state, and MCP config (enabled flag + servers + meta) when the source has one.
- **AC-AGENTS-PROFILE-DUPLICATE-001.4:** The copy is an independent row: it gets a new ID, `user_modified` is set, and editing or deleting it never affects the source. No session, task, watcher, automation, or routing reference points at the copy.
- **AC-AGENTS-PROFILE-DUPLICATE-001.5:** The copy is committed atomically: the row is inserted with the source's enabled state and the MCP config row is upserted in one repository transaction, so a duplicated profile inherits the source's selection state and a disabled source never becomes briefly selectable. A failure rolls back and leaves no partial copy.
- **AC-AGENTS-PROFILE-DUPLICATE-001.6:** Runtime state is never copied: the copy starts idle with no pause reason, no last-run timestamp, and a zero consecutive-failure count. Office enrichment configuration (workspace, role, budget, permissions, skills, executor preference, …) is copied when present, matching the faithful-copy intent; the settings surface only lists global (non-office) profiles, so in practice those fields are empty on the rows this feature shows.
- **AC-AGENTS-PROFILE-DUPLICATE-001.7:** When a caller does not supply a name, the copy shall be named `<source name> Copy`. This stored name shall not depend on the interface language.
- **AC-AGENTS-PROFILE-DUPLICATE-001.8:** A disabled source shall produce a disabled copy. A source with an active session shall be duplicated without a change to that session.
- **AC-AGENTS-PROFILE-DUPLICATE-001.9:** An unknown, deleted, or workspace-owned source shall return not found. Nothing shall be created.

### REQ-AGENTS-PROFILE-DUPLICATE-002: Duplicate dialog

**Intent:** Users set what makes the copy different before it exists, and the original never changes.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-DUPLICATE-002.1:** Duplicate shall open a dialog from the profile list and from the profile page. No profile shall exist until the user confirms.
- **AC-AGENTS-PROFILE-DUPLICATE-002.2:** The dialog shall offer name, start model, and start mode when the agent supports them. They shall start with the source values, and the name shall start as `<source name> Copy` with its text selected.
- **AC-AGENTS-PROFILE-DUPLICATE-002.3:** The dialog shall state that permissions, flags, variables, and MCP servers are copied too.
- **AC-AGENTS-PROFILE-DUPLICATE-002.4:** Confirming shall create one copy with the chosen values in one operation. Repeated activation while it runs shall not create another copy.
- **AC-AGENTS-PROFILE-DUPLICATE-002.5:** When the profile page has unsaved changes, the copy shall include them, including unsaved MCP changes. The saved source shall not change. The dialog shall state this.
- **AC-AGENTS-PROFILE-DUPLICATE-002.6:** After success from the profile page, the user shall arrive on the page of the copy without a leave warning. After success from the profile list, the list shall stay open and show the copy.
- **AC-AGENTS-PROFILE-DUPLICATE-002.7:** Cancel shall create nothing and keep the unsaved changes on the source page.
- **AC-AGENTS-PROFILE-DUPLICATE-002.8:** An empty name or an invalid value shall show an error at its field. A failed request shall keep the dialog open with its values and create nothing.
- **AC-AGENTS-PROFILE-DUPLICATE-002.9:** A value that is invalid for a saved profile shall also be rejected for a copy, with the same message.
- **AC-AGENTS-PROFILE-DUPLICATE-002.10:** On phones, the dialog shall be a bottom sheet with the same fields and results.

## Out of scope

- Duplication of office workspace agents and of dynamic profiles.
- Bulk duplication, templates, and copies between different agents.

## Related documents

- [System design](../system-design/profile-duplicate.md)
- [Settings forms](../../ui/requirements/settings-forms.md) for dialog and error presentation.
