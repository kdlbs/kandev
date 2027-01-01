---
created: 2026-12-15
status: implemented
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
legacy_specs: []
---

# Inline PR mentions in chat

## Overview

Keep the reader's place when GitHub responds. Replace the footer in one work order so both message roles retain navigation and status details throughout the change.

## Scope

### In scope

Inline links, delayed and live status, desktop hover and focus, touch details, and regression coverage for scrolling.

### Out of scope

Scroll correction, provider API changes, task registration, editing stored messages or enriching raw text.

## Technical approach

Follow the [message projection](../../specs/integrations/system-design/chat-pr-links.md#message-projection). First cover delayed responses. Move ChatPrCards lookup ownership above Markdown and reuse the per-message map via context. Compose the chip into the existing anchor renderers. Remove footer mounts and share status details across overlays. Keep the existing task PR observation flow independent of rendering.

## ASCII UI preview

### UI-01 Desktop chat, before and after lookup

```text
Before lookup   [o #5908] is open for review.
After lookup    [* #5908] is open for review.

Hover or focus  +-----------------------------------+
                | kdlbs/kandev #5908                |
                | Slow the Tasks counter pulse      |
                | Open    Checks running            |
                +-----------------------------------+
```

The two lines show successive states of one sentence. The symbols represent a neutral then colored PR glyph in the same slot. Click opens the original destination. The tooltip floats over the scrolling transcript.

### UI-02 Touch chat, after tapping the chip

```text
[* #5908] is open for review.
Both checks passed on retry.

+--------------------------------+
| kdlbs/kandev #5908     [Close] |
| Slow the Tasks counter pulse   |
| Open    Checks running         |
| [Open on GitHub]               |
+--------------------------------+
```

The sheet overlays the transcript. Only long details scroll inside it. In both views the fixed inline geometry, number and absence of a footer are required. Wording and spacing are illustrative. Missing metadata leaves identity and navigation available. Both views cover AC-INTEGRATIONS-CHAT-PR-001.1 through .5.

## Tests

In chat-pr-cards.test.tsx adapt the existing role, streaming and tool cases for inline placement and repeated mentions (.1). Extend the accessible anchor case with descriptive labels, deep links, focus and touch (.2). Move existing live status, fallback and scope assertions to the glyph and open details (.3, .4). Verify stable trigger identity across lookup and status updates (.5).

## E2E tests

Run verifyChatPrCards via chat-pr-cards.spec.ts on chromium and mobile-chat-pr-cards.spec.ts on mobile-chrome. Cover UI-01 and UI-02 in live and replayed chat (.1 through .4). Exercise keyboard dismissal and activation, phone sheet dismissal and navigation, long names and both themes.

For .5 hold the provider response until the neutral chip renders. With the message text fixed, record chip rect, message height, following text position and transcript scrollTop. Release a long title, wait for the icon change, then compare after layout settles. Repeat for live checks and overlay dismissal at bottom and scrolled up with the link visible. Require unchanged geometry within one CSS pixel and no transient scroll jump. Avoid test actions that auto-scroll between samples. Check failure fallback too.

Update task-pr-observations-helpers.ts for inline links and touch disclosure. Run both observation specs to protect unlink and replay (.1, .2).

## Work orders

- [x] [Inline PR mentions and position stability](task-01-inline-mentions.md)

## Verification results

The [work order results](task-01-inline-mentions.md#results) cover desktop and phone. The chat test suite, typecheck, localization checks, production build and four browser scenarios passed. Review remediation also kept focus across first-mention insertion, added a 44px touch trigger target, and verified sequential Tab activation in the desktop flow.

## Risks

Cached Markdown must never retain viewer metadata. Repeated links share a lookup while preserving individual destinations. A drawer can move the transcript through focus restoration.
