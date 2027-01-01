---
status: draft
system: ui
created: 2027-01-01
owners:
  - Kandev frontend
---

# Settings Forms Requirements

## Overview

Users choose agents and models, complete dialogs, and recover from errors on many settings pages.
The same action must look and behave the same on each page.
UI owns this reusable interaction contract. Domain systems keep their data, validation rules, and permissions.

Page layout is defined by [settings composition](settings-composition.md).
Control heights are defined by [control sizing](control-sizing.md).

## Terminology

- **Settings dialog:** A dialog opened from a settings page, including integration watch dialogs.
- **Operation error:** A failure of the submitted action, not of one field.
- **Simple list:** A short list with fixed options, such as a shell or a start mode.

## Requirements

### REQ-UI-SETTINGS-FORMS-001: Agent profile and model pickers

**Intent:** Users find and recognize an agent profile or model in the same way everywhere.

#### Acceptance criteria

- **AC-UI-SETTINGS-FORMS-001.1:** Every agent profile field on a settings page or in a settings dialog shall use the same picker, including workflow, automation, watch, workspace default, and plugin configuration fields.
- **AC-UI-SETTINGS-FORMS-001.2:** The closed picker shall show the agent logo, the profile name, and the agent name in muted text. Long names shall truncate without changing the field height.
- **AC-UI-SETTINGS-FORMS-001.3:** The open picker shall show a search field and one line per profile. Each line shall show the logo and name on the left, and the agent and model on the right when they add information.
- **AC-UI-SETTINGS-FORMS-001.4:** Search shall match the profile, agent, and model names. A search without results shall show a message.
- **AC-UI-SETTINGS-FORMS-001.5:** A profile that is listed but cannot be used in the current field shall be disabled and show the reason. Existing rules shall still decide which profiles are hidden.
- **AC-UI-SETTINGS-FORMS-001.6:** A saved profile that no longer exists shall remain visible as unavailable until the user chooses another value. Opening the picker shall not change the value.
- **AC-UI-SETTINGS-FORMS-001.7:** When a field permits no profile or an inherited profile, that choice shall be the first line.
- **AC-UI-SETTINGS-FORMS-001.8:** Model pickers shall use the same field, search, and line design. Effort and other model options shall remain reachable in the same popup below the models.
- **AC-UI-SETTINGS-FORMS-001.9:** Profile, model, and simple-list fields shall have the same height, padding, text size, and arrow icon. Simple lists shall not show a search field.
- **AC-UI-SETTINGS-FORMS-001.10:** The popup shall be at least as wide as its field and at most 384px wide, and it shall scroll internally. On phones it shall stay inside the viewport.
- **AC-UI-SETTINGS-FORMS-001.11:** Arrow keys, Enter, and Escape shall operate the picker. Closing it shall return focus to the field.

### REQ-UI-SETTINGS-FORMS-002: Settings dialogs

**Intent:** Users recognize the structure of every settings dialog and can always reach its actions.

#### Acceptance criteria

- **AC-UI-SETTINGS-FORMS-002.1:** A settings dialog shall have a header with a 16px title and optional one-sentence description, a body, and a footer. All three shall use 16px side padding.
- **AC-UI-SETTINGS-FORMS-002.2:** On desktop, a settings dialog shall use one of three widths: 448px for confirmations, 512px for forms, and 896px for editors, terminals, logs, comparisons, and multi-column content.
- **AC-UI-SETTINGS-FORMS-002.3:** Form fields shall have their label above them and shall be 16px apart. Full-width fields shall share both edges.
- **AC-UI-SETTINGS-FORMS-002.4:** Inputs, selectors, chips, and buttons in a dialog shall have equal heights: 28px on desktop and a 32px face with a 44px target on phones. Multiline fields are excluded.
- **AC-UI-SETTINGS-FORMS-002.5:** The footer shall align its actions to the right, with Cancel before the primary action. The primary action shall name its result, for example "Create agent".
- **AC-UI-SETTINGS-FORMS-002.6:** When content exceeds the available height, only the body shall scroll. The header and footer shall remain visible.
- **AC-UI-SETTINGS-FORMS-002.7:** On phones, a settings dialog shall open as a bottom sheet no taller than the viewport. Its two footer actions shall share the full width and clear the safe area.
- **AC-UI-SETTINGS-FORMS-002.8:** While the action runs, the primary action shall show progress and reject a second activation. Existing rules for closing a running operation shall remain.
- **AC-UI-SETTINGS-FORMS-002.9:** A destructive confirmation shall name the affected item, state the consequence, and use the destructive action style. A tap outside the sheet shall not confirm or dismiss it.
- **AC-UI-SETTINGS-FORMS-002.10:** Opening a dialog shall focus its first field, or Cancel for a destructive confirmation. Closing it shall return focus to the control that opened it.
- **AC-UI-SETTINGS-FORMS-002.11:** In the environment setup dialog, each repository shall offer its known branches in a searchable selector and shall still accept a typed branch name.

### REQ-UI-SETTINGS-FORMS-003: Error placement

**Intent:** Users see an error beside the thing that failed and know how to continue.

#### Acceptance criteria

- **AC-UI-SETTINGS-FORMS-003.1:** An error that belongs to one field shall appear directly below that field, with an error icon and an error border. Assistive technology shall associate the message with the field.
- **AC-UI-SETTINGS-FORMS-003.2:** A required-field error shall appear after the user leaves the field or tries to save, not when an empty form opens.
- **AC-UI-SETTINGS-FORMS-003.3:** When a dialog action fails, the dialog shall stay open, keep the entered values, and show the operation error at the end of the body, directly above the footer. It shall be visible without scrolling.
- **AC-UI-SETTINGS-FORMS-003.4:** When a section cannot load, its error shall replace that section's content and offer Retry. Other sections shall remain usable.
- **AC-UI-SETTINGS-FORMS-003.5:** When invalid fields block a page save, the save bar shall state how many fields need attention. Activating that text shall move focus to the first invalid field, including one in an inactive tab or closed row.
- **AC-UI-SETTINGS-FORMS-003.6:** When a page save fails without a field cause, the save bar shall show the failure and its cause. Drafts shall remain.
- **AC-UI-SETTINGS-FORMS-003.7:** A failed action shall always show an error. A failure toast shall be used only when the action has no visible place on the screen, for example when its row was removed or its menu closed.
- **AC-UI-SETTINGS-FORMS-003.8:** One failure shall not appear in two places. Changing the affected value or a successful retry shall remove its error.
- **AC-UI-SETTINGS-FORMS-003.9:** An error shall state what failed and, when known, what the user can do. It shall be announced once to assistive technology.

## Out of scope

- Changes to validation rules, permissions, persistence, or which profiles and models are eligible.
- Task surfaces outside settings, such as the Start Task dialog and chat model menu, beyond the components they already share.
- Dialogs owned by external plugins.
- Success toasts and warning notices.

## Related documents

- [System design](../system-design/settings-forms.md)
- [Dialog content containment](dialog-content-containment.md)
- [Manual saving](settings-manual-save.md)
