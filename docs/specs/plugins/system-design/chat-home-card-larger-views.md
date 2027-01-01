---
status: draft
system: plugins
requirements:
  - REQ-PLUGINS-CARDLARGE-001
---

# Bigger card views

Requirements: [bigger views](../requirements/chat-home-card-larger-views.md). Paths are relative to
`apps/web/`.

## What exists

| View | Desktop | Phone |
| --- | --- | --- |
| Home card | 320px side column, or stacked when narrow | a row that opens full screen |
| Open larger | dialog up to `sm:max-w-5xl`, task cards | not needed |
| Card page (`/pages/:id`) | any card; full width for task cards | same, one column |

The agent chooses with `set_home_card_page_kandev`; the person with "Open as page". Pi Roam's pane
grid (`plugins/layout`) is left out.

## The gap

A card that writes tasks has `data` equal to `"tasks tasks.write"`, and three places compare it with
`"tasks"`: `components/plugins/chat-card-expand.tsx`, `components/plugins/chat-card-page.tsx`
(`fullWidth`) and `lib/plugins/chat-card-page-nav.ts` (icon). So the board and to-do starters get a
narrow page, no "Open larger" and the wrong icon.

## Change

`lib/plugins/chat-card-data-access.ts`: `cardReadsTasks(data?: string): boolean`, true when `data`
split on spaces contains `tasks`. Use it in the three places.

In the expand dialog body add the classes the phone full view already uses, so the list is not capped
at 32rem: `[&_[data-testid='tasks-frame-scroll']]:max-h-none` and
`[&_[data-testid='tasks-frame-scroll']]:overflow-visible`. The dialog keeps its own `85vh` scroll.

No new text, layout, tool or server change.

## Edge cases and tests

A card waiting for Allow uses `pending.target.data`, through the same function. Status, notes and
summary cards stay as they are, so the existing "only task cards" test keeps passing. Unit tests:
the function, each of the three places with `"tasks tasks.write"`, and the dialog classes. Browser:
the board card has "Open larger" and a page wider than `max-w-2xl`; phone shows no new button.
