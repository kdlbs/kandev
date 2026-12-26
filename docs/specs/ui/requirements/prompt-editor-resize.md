---
status: active
system: ui
created: 2026-12-25
owners:
  - Kandev
---
# Prompt Editor Resizing Requirements

## Overview

Workflow step instructions are often longer than their editor. The editor grows
with its content and lets the user choose a different height.

Saved text, completion, and save behavior remain governed by
[Settings Prompt Editor](settings-prompt-editor.md).

## Requirements

### REQ-UI-PROMPT-EDITOR-RESIZE-001: Step instructions editor height

**Intent:** A user can read and edit step instructions without scrolling a very
small box.

#### Acceptance criteria

- **AC-UI-PROMPT-EDITOR-RESIZE-001.1:** When the step instructions editor opens, the system shall fit its height to the displayed text, including wrapped lines, between 100 and 400 pixels.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.2:** When the text or the editor width changes, the system shall update the fitted height within the same limits. Text beyond 400 pixels scrolls inside the editor.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.3:** When the user drags the resize handle, the system shall set the height between 100 pixels and the larger of 400 pixels and 80% of the viewport height, and shall stop automatic fitting for that editor.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.4:** When the user double-clicks the handle or presses Enter on it, the system shall restore automatic fitting. Selecting another step or reloading also restores it.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.5:** The handle shall be operable by mouse, touch, and keyboard (Up and Down arrows), with a touch target of at least 44 pixels on coarse pointers, and without horizontal page overflow on phones.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.6:** Read-only step instructions shall support the same fitting and resizing.
- **AC-UI-PROMPT-EDITOR-RESIZE-001.7:** Resizing shall not change the instructions text, mark the workflow as unsaved, or start a save.

## Out of scope

- Remembering a manual height across reloads or devices.
- Other Settings prompt editors, including the shared workflow prompt.
- Horizontal resizing.
