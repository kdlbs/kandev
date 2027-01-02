---
status: active
system: plugins
created: 2026-12-31
owners:
  - kandev
---

# A card with its own page

## Overview

Kandev can start blank and grow by chatting. A card on Home is small; a task board needs room. A person can give any of their cards a full-width page with its own address and one sidebar entry. It extends [a live view from chat](chat-plugins.md) and [several cards on Home](chat-home-cards.md). Authoring, approval and one-person rules stay as they are.

## Decisions

The user decided these on 31 December 2026.

1. A card with a page stays on Home.
2. The sidebar entry sits in the existing plugin group, under Canvases.
3. Any card can have a page.
4. Removing a card removes its page, and one Undo brings both back.

## Requirements

### REQ-PLUGINS-CARDPAGE-001: Add and remove a page

- **AC-PLUGINS-CARDPAGE-001.1:** The person shall give a card a page by asking chat or by choosing "Open as page" in the card's menu. The card shall stay on Home. The page shall have its own address and one sidebar entry named after the card, on desktop and phone. Choosing "Open as page" shall then show that page; a page made from chat shall not move the person.
- **AC-PLUGINS-CARDPAGE-001.2:** "Remove page" and the chat shall remove the page and leave the card. Undo shall reverse a page change once, like any card change, without losing the Undo the card had before it. Removing the card shall remove its page; Undo of that removal shall bring both back.
- **AC-PLUGINS-CARDPAGE-001.3:** A person shall be able to hide a page-backed card from Home and show it on Home again from its page. Hiding shall leave its page and sidebar entry available. Showing shall be refused when six cards are already visible on Home.

### REQ-PLUGINS-CARDPAGE-002: Same card, same access

- **AC-PLUGINS-CARDPAGE-002.1:** The page shall show the same checked module as the card, at full width. It shall read no data that the card may not read and shall never widen approval. A rename or edit shall update the card, the page and the entry together.
- **AC-PLUGINS-CARDPAGE-002.2:** An address whose page cannot be shown shall say so and offer a way back Home. It shall not show another screen, and shall not say this before the cards have loaded.

### REQ-PLUGINS-CARDPAGE-003: Return to a chosen page

- **AC-PLUGINS-CARDPAGE-003.1:** The person shall be able to choose or clear one card page as the start page from that page's existing menu. The choice shall be private to the person and workspace.
- **AC-PLUGINS-CARDPAGE-003.2:** Opening `/`, choosing the workspace logo, or switching to a workspace shall open its chosen page. The Home navigation entry shall still open real Home, and explicit addresses shall keep their target.
- **AC-PLUGINS-CARDPAGE-003.3:** If the chosen page is removed, disabled, or cannot be accessed, automatic navigation shall quietly fall back to the workspace's normal Home. Restoring the page with Undo shall make it the start page again. Without a chosen page, startup behavior shall not change.

## Out of scope

Choosing an address or icon, sharing a page, arranging several cards on one page, and a page that has no card.
