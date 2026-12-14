---
status: active
system: ui
created: 2026-12-06
owners:
  - kandev
---

# Board and list controls

## Overview

Users switch between a board for moving work and a list for scanning work.
UI owns this reusable toolbar and its display preferences. Each task surface keeps its existing query and workflow rules.

## Requirements

### REQ-UI-TASK-VIEW-CONTROLS-001: Consistent board and list controls

#### Acceptance criteria

- **AC-UI-TASK-VIEW-CONTROLS-001.1:** Regular and Office task toolbars shall offer icon-only Board, List, Filter, and Display controls with accessible names and tooltips. The active view shall be identifiable without color.
- **AC-UI-TASK-VIEW-CONTROLS-001.2:** When a user switches views in the same workspace, the destination shall retain the search and supported filters. View-specific choices shall restore when the user returns.
- **AC-UI-TASK-VIEW-CONTROLS-001.3:** Filter shall open task inclusion controls. Display shall expose the active view's grouping, ordering, and presentation controls where available. Users shall be able to inspect active selections.
- **AC-UI-TASK-VIEW-CONTROLS-001.4:** On phones, search shall accept readable text. View settings shall open in a bottom sheet with labeled choices. The Office View settings icon shall have an accessible name. Changed toolbar controls shall have at least 44 CSS pixels of touch area.
- **AC-UI-TASK-VIEW-CONTROLS-001.5:** In regular task views, existing saved listing modes, explicit destinations, startup behavior, archive scope, and plugin controls shall remain reachable and retain their behavior.
- **AC-UI-TASK-VIEW-CONTROLS-001.6:** Regular and Office task lists shall use consistent row density, separators, and collapsible group headings with counts. Task titles shall take priority when a list narrows. Each list shall keep its existing task actions available.

### REQ-UI-TASK-VIEW-CONTROLS-002: Readable regular board cards

#### Acceptance criteria

- **AC-UI-TASK-VIEW-CONTROLS-002.1:** A card title shall use up to two lines. Priority, active work indicators, and task actions shall remain visible when the title wraps.
- **AC-UI-TASK-VIEW-CONTROLS-002.2:** Regular Board Display shall offer a single choice to show secondary card details, enabled by default. It shall govern descriptions and repository chips when present.
- **AC-UI-TASK-VIEW-CONTROLS-002.3:** When browser storage is unavailable or invalid, card details shall start enabled. The current page shall still accept a display choice without writing task data.
- **AC-UI-TASK-VIEW-CONTROLS-002.4:** Cards shall retain their existing preview, selection, and move actions. Changes in card height shall keep scrolling and drag targets usable.

## Out of scope

- New task fields, shared saved-view definitions, and individual field ordering.
- Task transition rules and cross-workspace task behavior.
