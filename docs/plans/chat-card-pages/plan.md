---
created: 2026-12-31
status: approved
requirements:
  - REQ-PLUGINS-CARDPAGE-001
  - REQ-PLUGINS-CARDPAGE-002
system_design:
  - ../../specs/plugins/system-design/chat-home-card-pages.md
legacy_specs: []
---

# Implementation plan · A card with its own page

## Overview

Read the [requirements](../../specs/plugins/requirements/chat-home-card-pages.md) and [design](../../specs/plugins/system-design/chat-home-card-pages.md). Two work orders, in order. Both start after several cards (task 09 of the chat plugins plan) is on the shared branch. Card removal (task 08) is already there.

## Scope

A second place to show an existing card. No new recipe, data access, approval, package or sidebar component.

## Tests

| AC suffix | Evidence |
| --- | --- |
| 1.1 | Page tool and route tests, then the solo browser specs open the entry on desktop and phone |
| 1.2 | `TestCardPage` covers add, remove, Undo, the earlier Undo kept, removal and restore |
| 2.1 | `TestCardPage` asserts approvals and data reads are unchanged; browser spec renames and sees card, page and entry agree |
| 2.2 | Page component tests cover not loaded, unknown, removed and other workspace |

## Work orders

- [x] [Task 01 · Page state and agent tool](task-01-journal-and-tool.md)
- [ ] [Task 02 · Page, sidebar entry and menus](task-02-page-and-entry.md)

## Verification results

Pending implementation.
