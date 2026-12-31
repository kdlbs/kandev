---
id: "08-remove"
specification_version: 1
title: "Upgrade the journal and remove a card"
status: done
wave: 5
depends_on: ["06-solo"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-HOMECARD-001
acceptance_criteria:
  - AC-PLUGINS-HOMECARD-001.1
system_design:
  - ../../specs/plugins/system-design/chat-home-cards.md
---

# Task 08 · Upgrade the journal and remove a card

## Summary

Add Remove from chat and from a card menu, with one Undo. Start only after the approval and tasks-card branch is on the shared branch.

## In scope

First the `cards.json` upgrade with real old-file and crash tests, holding one card. Then journal Remove, the `remove_home_card_kandev` tool, the browser route, the header menu and the removed row, every locale.

## Out of scope

Several cards.

## Acceptance

Old journals keep content, approvals and Undo, including after a crash at each save step. Remove works for a live, failed, waiting and awaiting-approval card. Undo returns it once. A stale confirm after Remove is refused.

## Verification

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestPrivateTrial|TestCard|TestAuthorTools' -count=1
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

## Files likely touched

- `apps/backend/internal/plugins/card.go`
- `apps/web/components/plugins/chat-card-panel.tsx`

## Dependencies

06-solo and the merged approval work.

## Risks

A browser holding a claim must not resurrect a removed card.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-cards.md).

## Results

Done. The `cards.json` version 2 upgrade converts old `card.json` journals once, keeps old
files frozen and writes modules as `.mod` in crash-safe order. Remove moves a live card to
Previous, clears Current, sets Undo, bumps the revision and drops pending of every kind
(approval wait, claimed trial and pending rollback). A never-live card is deleted. Repeating
Remove with the same request id is a no-op. Undo restores a removed card through the normal
browser trial and keeps approvals so an approved version does not ask again. Agent Remove
moves `changed`/`session`; browser Remove does not. The agent tool
`remove_home_card_kandev` and `POST /api/plugins/chat-card/v1/remove` use the same private,
administrator and authorization checks as Undo, and no tool approves data access. Home uses
one shared `DropdownMenu` in the card header (32px visible, 44px touch) with Undo when
available and Remove in live, failed, applying and approval states, disabled offline. The
removed row keeps the normal card border with Undo until dismissed, reloaded or another
change in that tab. All locales and the pseudo locale include the new copy with no em dashes.

Limit for task 08 alone: applying a new card after a card was removed discards the removed
card, so it can no longer be undone. Several cards in task 09 lift this limit. The apply tool
description states this limit.

Covered by Go tests for pending-drop refusals (claim, entry, confirm and allow), restore once,
second-account removal, approval retention, stale selection, sequence ownership and the
browser route; MCP handler and tool tests including no approve/allow tool; web unit tests for
the menu, removed row, controller state and reload dismissal; and both solo browser specs for
menu Remove, Undo, keyboard use and reload. Verified with:

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestPrivateTrial|TestCard|TestAuthorTools' -count=1
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

Screenshots from the real app (card menu open and removed row at 1440 and 390, light and dark)
are in `/root/.cache/kdev-control/runs/workbench/multi-card/real/08/`.
