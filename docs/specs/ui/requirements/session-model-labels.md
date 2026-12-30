---
status: active
system: ui
created: 2026-12-28
owners:
  - kandev
---

# Model labels for named task sessions

## Overview

People reusing a named session need to see which model is selected while retaining
the session's purpose. UI owns this shared navigation label across task views.

## Requirements

### REQ-UI-SESSION-MODEL-LABELS-001: Distinguish the selected model from the session name

**Intent:** Make a model switch clear even when an agent gave the session a name.

#### Acceptance criteria

- **AC-UI-SESSION-MODEL-LABELS-001.1:** Desktop task and preview tabs, the phone session picker and active label, and the task session reopen menu shall show the known model first, followed by a middle dot and the custom name. Switching models shall update only that session's model including after reopening. While the model is unknown, named sessions shall show the saved name alone and unnamed sessions shall show the existing agent-profile label. Both shall recover automatically when the model becomes available.
- **AC-UI-SESSION-MODEL-LABELS-001.2:** Given a recognized model prefix followed by ' · ' and a nonempty description, the label shall replace that prefix once. For example, switching from Opus 5.6 to Sonnet 5.6 shall show 'Sonnet 5.6 · Mobile UX alternatives'. Unknown prefixes, embedded separators and Unicode text shall survive. Rename shall edit the saved name without adding the displayed model. Switching, cancelling and reloading shall leave saved names intact.
- **AC-UI-SESSION-MODEL-LABELS-001.3:** Agents naming a new session shall receive guidance to supply a purpose without a model prefix. Existing callers shall still be able to submit arbitrary valid names.
- **AC-UI-SESSION-MODEL-LABELS-001.4:** An unnamed session with a known current model shall show that model's label on every surface listed in .1 from the first render of its row or tab, including before the session is opened after a page load. Focusing, opening or resuming a session shall not change its label unless its selected model changes. For example, a session started from the profile "6.2 Sol Max" and later switched to 6 Luna shall read "6 Luna" both before and after its tab is focused.

## Out of scope

Model selection, session routing, chat content identity, transcript and queue attribution, and automatic renaming of saved sessions remain unchanged.
