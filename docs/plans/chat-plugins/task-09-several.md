---
id: "09-several"
specification_version: 1
title: "Several cards on Home"
status: done
wave: 6
depends_on: ["08-remove"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-HOMECARD-002
acceptance_criteria:
  - AC-PLUGINS-HOMECARD-002.1
  - AC-PLUGINS-HOMECARD-002.2
system_design:
  - ../../specs/plugins/system-design/chat-home-cards.md
---

# Task 09 · Several cards on Home

## Summary

Let the list from task 08 hold up to six cards.

## In scope

Per-card operations, list identity, the limit, per-card web loading and the column layout.

## Out of scope

Drag and drop, resizing, sharing.

## Acceptance

"That card" changes one card. The seventh is refused with the designed message. Chat does not move vertically and an empty Home is unchanged.

## Presentation

Wide Home keeps live cards in a side column beside the composer. The column scrolls with the Home content so the last card remains reachable at shorter heights. On phone and narrower desktop layouts, live cards become 44px title rows below the composer; pending, failed, and removed states stay inline in list order. Tapping a live row opens that card in the full view. The narrow layout follows the existing Recent Chats row pattern and keeps the controls in a single vertical flow.

## Verification

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestPrivateTrial|TestCard|TestAuthorTools' -count=1
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

## Files likely touched

- `apps/backend/internal/plugins/card_store.go`
- `apps/web/lib/plugins/chat-card.ts`
- `apps/web/components/plugins/chat-card-home.tsx`

## Dependencies

08-remove.

## Risks

One card failing or waiting must not block the others.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-cards.md).

## Results

Web work is complete. Card panels keep stable card IDs through phase changes and close menus directly. Action menus use the card's own live or pending state, so a sibling's pending change cannot expose Remove. Focus returns to the card only when the removed row's Undo button owned focus; an external chat input keeps focus, mouse Undo does not show a card focus ring, and keyboard Undo leaves a visible ring. A failed live module has a Retry action with a 44px phone target. A never-live last-only result does not create a Home panel; an explicit `cards: []` takes precedence over top-level legacy fields.

Reloading with a pending approval keeps the Allow panel visible while the live sibling module loads. Desktop browser coverage sees the sibling's content while Allow remains open; phone coverage verifies the same after opening its row. Declining a pending update restores the previous card module without another reload. Mutation replies invalidate in-flight reads and are followed by a fresh state read; nested per-card pending operations are recognized after a lost confirm reply. Refused trial claims are skipped until a later poll or hint, Undo preserves other removed rows while it cleans up, and missing card IDs never select a sibling.

At 1440×900, the side column contributes to Home's scroll height so the sixth card is reachable. The last card's actions remain reachable at 1440×720, and the 1280×720 compact layout lets the sixth row scroll fully into view without clipping or horizontal overflow. Browser coverage checks that adding and removing cards leaves the composer position and width stable, and that a seventh card is refused in chat without changing Home.

When Undo is in flight, focus returns to the restored panel only if focus is still on the page body or inside that panel. Focusing the chat composer while Undo is pending keeps focus there. Compact card rows use a muted hover surface, retain their text color, and show a focus-visible ring.

Verification passed: 690 Vitest tests across `lib/plugins` and `components/plugins`; web typecheck; changed-file Oxlint; i18n checks; documentation catalog and full specification lint; desktop chat-card browser tests (4 passed); phone chat-card browser tests (3 passed). The i18n check reports 1,162 existing orphan catalog entries. The public-doc coverage validator reports an uncovered `create_home_card_kandev` tool from the backend work. Backend Go tests were not run in this web checkout; they belong to the backend worker.

Inspected light and dark screenshots are in `/root/.cache/kdev-control/runs/workbench/multi-card/real/09/`: desktop long title, Allow beside live content at 1440×900 with normal desktop controls, failed load between live cards, and six rows scrolled to the end at 1280×720 with the sixth row hovered; phone long title, Allow beside the live row, and a failed load between live rows at 390×844 with a 44px Retry target.
