---
status: draft
system: agents
created: 2027-01-01
owners:
  - Kandev frontend
---

# Agent Profile Settings Page Requirements

## Overview

The agent profile page mixes common and rare options in large cards with long explanations.
Users need to see the few values that matter on one page and open the rare ones only when they need them.

## Requirements

### REQ-AGENTS-PROFILE-PAGE-001: One-page profile settings

**Intent:** Users can read and change a profile without tabs, nested cards, or hidden state.

#### Acceptance criteria

- **AC-AGENTS-PROFILE-PAGE-001.1:** The page shall show, in order: the name, Model, Permissions, and Launch options. It shall have no tabs and no nested cards.
- **AC-AGENTS-PROFILE-PAGE-001.2:** The heading shall show the agent logo and profile name. Its actions shall be the Enabled switch, Duplicate, and a menu that contains Delete.
- **AC-AGENTS-PROFILE-PAGE-001.3:** Model shall contain start model, start mode, and one choice for an unavailable model. Options that the agent does not support shall not appear.
- **AC-AGENTS-PROFILE-PAGE-001.4:** The choice for an unavailable model shall offer: use the executor default, use another model, choose automatically, and stop with an error. "Use another model" shall show a model picker. Each option shall produce the existing launch outcome.
- **AC-AGENTS-PROFILE-PAGE-001.5:** Changing that choice shall keep a previously chosen alternative model, except that "use the executor default" clears it. Returning to "use another model" shall restore a kept model.
- **AC-AGENTS-PROFILE-PAGE-001.6:** Launch options shall list MCP servers, environment variables, CLI flags, AI provider, command prefix, and the command preview as rows, plus the terminal mode switch. Each row shall show its current value or count.
- **AC-AGENTS-PROFILE-PAGE-001.7:** Activating a launch option row shall open its editor in place below the row. Several rows can be open. Opening or closing a row shall not change or discard a draft.
- **AC-AGENTS-PROFILE-PAGE-001.8:** A closed row with an unsaved change or an error shall show that state. A blocked save shall open the row with the first invalid field.
- **AC-AGENTS-PROFILE-PAGE-001.9:** Every setting that the previous page offered for an agent shall remain available, including agent-specific options, login and warning notices, and available commands.
- **AC-AGENTS-PROFILE-PAGE-001.10:** A settings search result or direct link shall open the row that owns its target.
- **AC-AGENTS-PROFILE-PAGE-001.11:** The page for a new profile shall use the same order and controls. Duplicate, Enabled, and Delete shall appear only for a saved profile.
- **AC-AGENTS-PROFILE-PAGE-001.12:** On phones, Duplicate and Delete shall be in the heading menu, and Enabled shall be a row below the name. Fields shall stack and editors shall open in place without horizontal scrolling.

## Out of scope

- Changes to profile fields, launch behavior, or fallback resolution.
- The dynamic profile editor's routing and tier behavior. It adopts the shared page frame, pickers, and dialogs.
- The Agents list page.

## Related documents

- [System design](../system-design/profile-settings-page.md)
- [Model fallback](no-silent-model-fallback.md)
- [Duplicate a profile](profile-duplicate.md)
