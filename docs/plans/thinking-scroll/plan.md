---
created: 2026-12-18
status: implemented
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
legacy_specs: []
---

# Keep Thinking steady during expansion

## Overview

Reproduce the loss of reading position in the browser, then coordinate the
Thinking toggle with native transcript follow and verify return to latest.
UI owns this behavior because the transcript controls reading position across
providers. See the [requirement](../../specs/ui/requirements/transcript-auto-scroll.md).

## Scope

Cover inline agent Thinking on desktop and phone. Preserve Markdown, compact
rows, other disclosures, session preferences and transport. No layout redesign.

## Technical approach

At the bottom of an overflowing chat, open a multiline Thinking row above
a short reply. ThinkingMessage toggles local state without interrupting
useChatScrollMotion. Its ResizeObserver follows the new bottom. With motion
off, the browser can independently anchor to TranscriptAutoScrollAnchor.

A temporary Chromium fixture mounted ThinkingMessage, ExpandableRow and the
real motion hook with simplified styling and a fixed-line Markdown substitute.
With a 400px scroller and 41 lines, the header moved from y=229 to -509.
Pausing follow alone held it with motion on. With motion off the browser
still moved it. Disabling native anchoring as well held y=229 in both runs.
This isolated a jump. Repeated oscillation in a full session remains unverified.

Use the existing pause path in message-list-native-scroll.ts and
use-chat-scroll-motion.ts. Provide a local pre-toggle callback from
message-list-native.tsx to messages/thinking-message.tsx. Gate anchoring
during inspection and release at bottom. This avoids a second scroll writer.

## ASCII UI preview

UI-01: Task Chat, desktop and phone, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24

```text
Collapsed           Current jump        Proposed open       After collapse
> Thinking ...      | late detail       v Thinking ...      > Thinking ...
  Reply               Reply             | first detail        Reply
                                        | more detail
[Composer]          [Composer]          [Composer]          [Composer]
```

The header keeps its vertical position. Text and spacing are illustrative.
Keep the desktop panel and the existing full-height phone Chat tab from
TaskLayout. Tap or click the same inline header to read in context. Keep
one scrolling transcript, native touch interaction, existing targets, fixed
composer and safe-area clearance. Verify UI-01 in both auto-scroll suites.

## Tests

For AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24 add "inspection interrupts queued
resize follow" in use-chat-scroll-motion.test.tsx. Retain the ThinkingMessage
expansion and compact text tests.

## E2E tests

For AC-UI-TRANSCRIPT-AUTO-SCROLL-001.24 add "Thinking stays still through
expansion and recovery" to auto-scroll-toggle.spec.ts (chromium) and
mobile-auto-scroll-toggle.spec.ts (mobile-chrome). Record intermediate frames.

## Work orders

- [x] [Task 01: Preserve reading position](task-01-preserve-position.md)

## Verification results

The [targeted checks](task-01-preserve-position.md#verification) passed on
2026-12-18 at 5c7be37b66 plus the working tree. Frozen dependency installation
and 13 focused tests passed. The wider five-file Vitest run passed 186 tests,
including those 13. Both managed browser suites passed 13 tests each. The
first combined invocation received SIGTERM during phone testing after three
passes. The standalone phone rerun completed. Type checking, changed-file
lint and formatting, specification validation, linter tests and diff checks passed.

Before implementation the filtered desktop run moved the Thinking row
1111 CSS pixels in all three motion modes. After implementation all 30
desktop and emulated phone traces had zero displacement. Inspection of UI-01
confirmed that the first lines appear below the header and the composer
remains reachable. The original repeated reversals were not independently
reproduced. See the [work order](task-01-preserve-position.md#results) for proof.

## Risks

A final screenshot can miss a reversal. Leaving follow paused after collapse
can strand the reader at the old end. Check both with streamed updates.

## Delivery verification

The first commit hook found a function over the line limit. After moving
the callback into the inspection helper, changed-file lint, type checking,
all 186 unit tests and both complete browser suites passed again. In an
isolated Mock Fast chat the header stayed at 486.75 CSS pixels for 50 frames
each on open, close and reopen. A second client sent a new turn and the
first retained that position. Jump to latest reduced the 858px gap to zero.

## Preference round trip

PR review identified a second jump when turning auto-scroll off and back on
without new output. The extended desktop test reproduced 1111px displacement.
Inspection now survives preference changes. Only measured bottom arrival
resumes following. Both managed suites passed 13 tests each, including 36
frame traces with zero displacement. All 186 related unit tests and web type
checking passed. An interactive check held a visible header at 352.75px
through open, disable, enable, close and reopen over 250 frames.

## Decisions

2026-12-18. A second reproduction held the header steady but five snippets
grew by a combined 60px during highlighting. Include code height in the
expansion check and share layout rules across both Shiki rendering states.

## Code rendering verification

The wrapped TypeScript browser case moved the following paragraph by 15px.
Matching the padding and line height alone still allowed a 5px shift on font
load. Giving the code its own block avoids mixing font baselines. On a cold
reload, five six-line snippets held at 124px each on desktop and 340px each
at a 390px viewport through all 90 sampled frames per run in which they were
visible. Ten more toggles held the phone header steady over 240 frames.
