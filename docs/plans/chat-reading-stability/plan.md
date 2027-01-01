---
created: 2026-12-15
status: done
requirements:
  - REQ-UI-TRANSCRIPT-AUTO-SCROLL-001
system_design:
  - ../../specs/ui/system-design/transcript-auto-scroll.md
legacy_specs: []
---

# Keep chat reading positions stable

## Overview

Correct input ownership first so the native list can distinguish bottom following from paused reading before it compensates for layout changes.

## Scope

Cover multiline submission, nested input and the loss of a visible reading position at turn completion. Keep current navigation, mobile controls, motion preferences and pagination semantics. No backend, storage or copy changes.

## Technical approach

In `chat-scroll-motion.ts` and `message-list-native-scroll.ts`, share the nested input decision before updating reader intent. In `message-list-native.tsx`, preserve a visible row across preparation item changes using the existing native row lookup. Follow the [design](../../specs/ui/system-design/transcript-auto-scroll.md) and [requirements](../../specs/ui/requirements/transcript-auto-scroll.md).

## ASCII UI preview

UI-01 covers criteria .19, .21 and .22. UI-02 covers .20 and .23. The required change is position stability. Existing controls and labels remain.

UI-01. Task chat at latest, after reading the expanded desktop preview or a phone tool result.

```text
Desktop                    Phone
[Prompt preview     ^]     [Tool output    ^]
[Sent line 1         ]     [Sent line 1     ]
[Sent last line      ]     [Sent last line  ]
[Running             ]     [Running         ]
[Composer       Send]      [Composer   Send]
```

The composer stays fixed. The nested surface consumes its own movement.
Today a reply can land below view. Keep the final line and then the newest
output visible. A taller prompt may extend above the viewport.

UI-02. Task chat on desktop and phone, reading history while a later turn finishes.

```text
Before completion     After completion
[Check           ]    [Check           ]
[Step 27         ]    [Step 27         ]
[Step 28         ]    [Step 28         ]
[Jump to latest  ]    [Jump to latest  ]
[Composer    Send]    [Composer    Send]
```

The old behavior shifts Step 27 upward when the offscreen status disappears.
Keep the same text at the same height. Both layouts retain their fixed composer
and existing Jump to latest control. Labels and spacing are illustrative.

## Tests

- AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21 in `chat-scroll-motion.test.ts` with case inner-input.
- AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22 in `message-list-native.test.tsx` with cases inner-input, send-lines.
- AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23 in `message-list-native.test.tsx` with cases hold-row, resume.

## E2E tests

- AC-UI-TRANSCRIPT-AUTO-SCROLL-001.19, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.21, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.22 in `last-prompt-scroll.spec.ts`, `auto-scroll-toggle.spec.ts` (chromium) and their mobile- prefixed counterparts (mobile-chrome).
- AC-UI-TRANSCRIPT-AUTO-SCROLL-001.20, AC-UI-TRANSCRIPT-AUTO-SCROLL-001.23 in `auto-scroll-toggle.spec.ts`, `message-pagination.spec.ts`, `unread-divider.spec.ts`, `jump-to-latest.spec.ts` (chromium) and their mobile- prefixed counterparts (mobile-chrome).

## Work orders

- [x] [Keep follow active through nested scrolling and multiline sends](task-01-nested-follow.md)
- [x] [Hold the reading position through turn completion](task-02-reading-anchor.md)

In a fresh checkout run `cd apps && pnpm install --frozen-lockfile` in a subshell first. Each order lists its exact verification commands.

## Verification results

Implemented and verified. Nested wheel, touch, and keyboard input is classified at the
transcript boundary before changing reader intent, including contained overscroll and
re-evaluated touch moves at chaining edges. Viewport height changes reuse the bounded
resize-follow path without resuming paused readers, disabled transcripts, or locked
placements. The native list preserves a visible stable row across preparation-row
structural transitions using a before-paint snapshot boundary with clamped scroll
correction and silent internal-scroll bookkeeping.

Focused unit suites: `chat-scroll-motion.test.ts`, `message-list-native-scroll.test.ts`,
`message-list-native.test.tsx`, `use-chat-scroll-motion.test.tsx`, and
`transcript-viewport-resize.test.ts` passed (205 tests). Typecheck and scoped lint passed.

Browser verification passed on fresh desktop and mobile builds:

- Desktop new scenarios `inner-input`, `send-lines`, and `hold-row` passed; the
  preparation-row removal probe kept the sampled row within 1 CSS px across painted frames,
  with the stream grown and the preparation row removed.
- Mobile new scenarios `inner-input`, `send-lines`, and `hold-row` passed, including touch
  consumption, delayed replies, disabled follow retention, and frame sampling.
- Desktop pagination, unread divider, jump-to-latest, last-prompt-scroll, and
  auto-scroll-toggle suites passed (36 tests) after restoring the older-page resync guard.
- Mobile pagination, unread divider, jump-to-latest, last-prompt-scroll, and
  auto-scroll-toggle suites passed (26 tests).

Final correction verification: passive nested-edge input now pauses only after the
transcript itself moves upward, so a child consuming its final step keeps follow; the
isolated Chromium probe settles with a 1 px gap for 60, 120, and 240 px final steps.
Delayed-reply and hold-row checks now wait for exact assistant message bodies, chat idle
where applicable, and final gap or frozen-offset assertions. Fresh managed runs passed
43 focused task-01 unit tests, 166 task-02 unit tests, 36 desktop and 26 mobile browser
tests, typecheck, scoped lint/formatting, docs validation, and spec lint.

PR review follow-up: `captureVisibleReadingAnchor` now builds one row index per capture
instead of rescanning rows for every item, and `useChatScrollMotion` clears a queued
resize follow when reading is paused, hidden, or disabled while keeping the loading-release
path. Follow-up verification passed 44 task-01 unit tests, 167 task-02 unit tests, focused
desktop and mobile E2E regressions after a fresh web build, typecheck, scoped lint, and
formatting.

Second review follow-up: nested-edge chaining compares against the last observed
transcript position, records follow-frame writes, and ignores layout clamps at the bottom;
viewport resize follows only from a pre-resize bottom state; row probes sample synchronously;
reply/selector waits stay unique; and mobile held-turn tests use causal WebSocket waits.
Final verification passed 46 task-01 unit tests, 169 task-02 unit tests, focused desktop
and mobile E2E reruns, typecheck, scoped lint, and formatting; two unrelated E2E shard
failures passed locally with retries disabled.

Third follow-up fixed the unique assistant-reply matcher for grouped mock-agent bodies
and added the multiline unit suite to task-01 verification. Verification passed 203
task-01 unit tests, 169 task-02 unit tests, full desktop auto-scroll and full mobile
auto-scroll plus last-prompt E2E suites, typecheck, scoped lint, and formatting.

Pre-fix observations were a 304 px gap after nested upward input and a 32 px shift when
the preparation row disappeared. The exact clipped prompt and repeated oscillation remain
unconfirmed; no backend, storage, or copy changes were needed.

## Risks

Respect native scroll chaining and avoid compensating twice during prepends. A stable scroll offset can conceal visible movement. Keep layout measurements off the ordinary streaming path.
