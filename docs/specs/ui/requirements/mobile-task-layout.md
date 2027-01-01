---
status: active
system: ui
created: 2026-12-16
updated: 2026-12-31
owners:
  - kandev
---

# Mobile task layout

## Overview

UI owns responsive spacing and the allocation of visible space between scrolling content and persistent actions across List, task creation chat, Files and Changes. A phone layout is any width below 768 CSS pixels, including a narrow desktop window.

## Requirements

### REQ-UI-MOBILE-TASK-LAYOUT-001: Keep task controls within reach

**Intent:** Users can browse tasks, create one and continue its conversation without hunting for clipped controls.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-LAYOUT-001.1:** Opening New Task on a phone fills the available viewport. Cancel and the current primary creation action stay fully visible while the form scrolls, including with advanced settings expanded and the keyboard open. An invalid draft shows the disabled action. A valid submission creates one task, and dismissal without submitting creates none.
- **AC-UI-MOBILE-TASK-LAYOUT-001.2:** In phone task chat, the complete bottom action row and at least one editable line remain visible when usage appears or installed plugins become available. When the latest response is visible before an overlay keyboard opens or resizes, it remains readable above the composer while the composer retains focus. Users can send a draft before dismissing the keyboard and continue typing after resizing or dismissal.
- **AC-UI-MOBILE-TASK-LAYOUT-001.3:** Phone List leaves at least 8 CSS pixels between the visible saved-view tabs and both the header divider and the first result at rest. Selecting another view and returning retains that separation and shows the corresponding results.
- **AC-UI-MOBILE-TASK-LAYOUT-001.4:** These phone controls have unobstructed targets of at least 44 CSS pixels in each dimension without horizontal page scrolling. Wider layouts retain their dialog, toolbar and list interactions.
- **AC-UI-MOBILE-TASK-LAYOUT-001.5:** In phone task chat with the keyboard open, an empty or single-line input at default settings stays compact as more vertical space becomes available. Give that space to the conversation, including a pending question and its custom answer control. Keep the caret and actions reachable for multiline drafts and restore the usual input size and draft on keyboard dismissal.

### REQ-UI-MOBILE-TASK-LAYOUT-002: Compact phone file browsing

**Intent:** Users can scan nested paths and review changes without losing space to repeated panel frames or misaligned actions.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-LAYOUT-002.1:** From Views, Files and Changes show one aligned toolbar and tree with a single 8px outer gutter per side. At default text size ordinary single-line entries occupy contiguous 44px rows with no additional vertical gaps. Folder levels remain distinct, and the trailing menu targets align across levels and measure at least 44px square.
- **AC-UI-MOBILE-TASK-LAYOUT-002.2:** In Changes tree mode short names, counts and status share one line when space permits. Longer entries grow without clipping metadata or displacing the menu. List mode preserves directory context below the name. The last row scrolls fully above review progress.
- **AC-UI-MOBILE-TASK-LAYOUT-002.3:** After scrolling, expanding or resizing, tapping a file opens the intended file or diff. Opening and dismissing its menu leaves the file and staging state unchanged. No horizontal page overflow, blank row gaps or overlapping targets appear. Desktop keeps existing density and inline actions.

### REQ-UI-MOBILE-TASK-LAYOUT-003: Phone writing space and choices

**Intent:** A phone user writes a new task and attaches files while the keyboard is open, without scrolling the form to find the composer actions.

#### Acceptance criteria

- **AC-UI-MOBILE-TASK-LAYOUT-003.1:** When the keyboard is open and the prompt is focused in New Task on a phone, the whole prompt box, including Attach and the other composer actions, is visible between the header and the footer without scrolling the form. This holds when the keyboard overlays the page without resizing it, when the visible area pans, and with attachments present.
- **AC-UI-MOBILE-TASK-LAYOUT-003.2:** The prompt box takes the height left over by the rest of the visible form. It grows when the keyboard closes and shrinks when it opens. A long prompt scrolls inside the box with the caret visible, and the composer actions do not move with the text. When too little height remains, at least one editable line and the composer actions stay usable and the form scrolls.
- **AC-UI-MOBILE-TASK-LAYOUT-003.3:** When repository and workflow sit side by side, both use the same frame: equal height, fill, border and corner radius, with icon and name at the start and the chevron at the end.
- **AC-UI-MOBILE-TASK-LAYOUT-003.4:** The selected executor profile is never shown with a partly clipped type label. A type label equal to the profile name is omitted. When space is short, the profile name truncates first.
- **AC-UI-MOBILE-TASK-LAYOUT-003.5:** While the keyboard is open, the footer adds no bottom device inset below its actions.

## Out of scope

Task creation rules, message delivery, saved-view membership, navigation changes and new copy are excluded.
