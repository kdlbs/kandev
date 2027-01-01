---
status: draft
system: office
created: 2026-12-15
owners:
  - jcfs
requirements:
  - REQ-OFFICE-AUTOMATION-NAV-001
---

# Automation creation navigation system design

## Purpose and boundaries

Office owns automation navigation. The web client reuses the workspace settings
editor, shared buttons and existing routing. No server contract changes.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| REQ-OFFICE-AUTOMATION-NAV-001 | [Control flow](#control-flow) |

## Components and responsibilities

- AutomationsSection renders its definition rows, Open automations and a
  permanent labelled creation link in that order. Replace EmptyRow to avoid
  duplicates. Preserve counts, collapsed state and existing fetch gates.
- RunsListPage adds a primary link beside Refresh using PageTopbar actions.
  Retain empty guidance and route any empty creation link to the same editor.
- Use the existing localized New Automation label as the accessible name.
  Below the desktop breakpoint display a localized New with a decorative plus.
  Center a 28 px painted span in a transparent 44 px minimum link. Give Refresh
  its own touch target and preserve keyboard focus on the actual controls.
- ManagedAutomationImportDialog drops the trigger's unconditional minimum
  height. The shared Button supplies responsive sizing. Keep dialog controls intact.

## Data and contracts

Use workspaceSettingsHref(workspaceId, "automations") with the existing
`/new` suffix. Definition and run counts do not determine availability.

## Control flow

Resolve the live workspace in the sidebar and use the overview's effective
workspace ID, which prefers the live selection over boot data. Recompute links
on selection changes. Follow the link through the client router to the existing
blank editor. Keep Open automations and row navigation unchanged.

## Failure and recovery

Omit workspace-specific shortcuts until an ID resolves. List failures retain
Refresh and creation for a known workspace. Preserve editor error handling.

## Persistence

Opening the editor writes nothing. Existing save behavior owns persistence.

## Security

Keep existing workspace access checks and editor permissions. Navigation grants
no new rights.

## Observability

Existing route and editor diagnostics suffice. No new telemetry.

## Related decisions

[Workspace-scoped integration settings](../../../decisions/0030-workspace-scoped-integration-settings.md)
provides context for workspace navigation.
