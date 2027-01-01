---
status: draft
system: plugins
created: 2027-01-01
owners:
  - kandev
---

# Bigger card views

## Overview

A task board needs room. The views already exist: a card's own full-width page
([card pages](chat-home-card-pages.md)), "Open larger" on desktop, and a full-screen view on phone.
Cards that create or move tasks miss the first two.

## Requirements

### REQ-PLUGINS-CARDLARGE-001: Boards and to-do lists get room

#### Acceptance criteria

- **AC-PLUGINS-CARDLARGE-001.1:** A card that shows tasks, whether or not it can change them, shall
  have a full-width page, "Open larger" on desktop and the task sidebar icon.
- **AC-PLUGINS-CARDLARGE-001.2:** In "Open larger" the task list shall use the dialog's height
  instead of the small card's scroll area.

## Out of scope

New card sizes on Home, dragging to resize, several cards on one page or pane grids as in Pi Roam,
and a size argument for the agent: "open it as a page" already works.
