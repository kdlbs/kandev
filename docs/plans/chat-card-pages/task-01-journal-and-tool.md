---
id: "01-journal-and-tool"
specification_version: 1
title: "Card page state and agent tool"
status: pending
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CARDPAGE-001
  - REQ-PLUGINS-CARDPAGE-002
acceptance_criteria:
  - AC-PLUGINS-CARDPAGE-001.2
  - AC-PLUGINS-CARDPAGE-002.1
system_design:
  - ../../specs/plugins/system-design/chat-home-card-pages.md
---

# Task 01 · Card page state and agent tool

## Summary

Store the page flag on a card and let chat change it.

## In scope

`page` and `pageUndo` in the journal, `set_home_card_page_kandev`, the list fields, `POST page` and Undo.

## Out of scope

Web screens. Any change to approval, data reads, recipes or the checker.

## Acceptance

Adding, removing and undoing a page leaves versions, pending changes and approvals as they were. A trial claimed before a page change still confirms. A retried request is replayed, a stale revision is a conflict.

## Verification

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestCard|TestAuthorTools' -count=1
```

## Files likely touched

- `apps/backend/internal/plugins/card_store.go`
- `apps/backend/internal/plugins/card.go`
- `apps/backend/internal/plugins/card_handlers.go`
- `apps/backend/internal/mcp/server/plugin_tools.go`

## Dependencies

Chat plugins task 09. Task 08 is on the shared branch.

## Risks

A revision change must not strand a claimed trial.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-card-pages.md).

## Results

Pending.
