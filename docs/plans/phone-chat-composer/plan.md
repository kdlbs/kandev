---
created: 2026-12-20
status: done
requirements:
  - REQ-UI-PHONE-COMPOSER-001
  - REQ-UI-PERSISTENT-STATUS-MOTION-003
  - REQ-UI-MOBILE-TASK-LAYOUT-001
  - REQ-COSTS-CONVERSATION-USAGE-003
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
  - ../../specs/ui/system-design/persistent-status-motion.md
  - ../../specs/ui/system-design/mobile-task-layout.md
  - ../../specs/costs/system-design/conversation-usage.md
legacy_specs: []
---

# Simplify the phone chat composer

## Overview

Keep one action row under the draft. Group plugin commands in More and
put conversation statistics and sharing in the existing task header menu.
Start with the shared composer. Check the full task conversation when the
header and composer are both ready.

## Scope

### In scope

- [Standard phone composer](../../specs/ui/requirements/phone-composer-actions.md)
  in task chat and Quick Chat below 768px, including narrow windows with a mouse.
- [Keyboard clearance](../../specs/ui/requirements/mobile-task-layout.md),
  the [phone glow exception](../../specs/ui/requirements/persistent-status-motion.md)
  and [Usage placement](../../specs/costs/requirements/conversation-usage.md).

### Out of scope

Desktop and tablet redesign, reduced composers, terminal passthrough,
plugin API changes, model policy, billing, queue policy and sharing permissions.
Publication is deferred to the assigned PR step.

## Technical approach

1. Use PhoneToolbar and the existing PhoneComposerTools bottom sheet.
   Keep the same plugin instance and draft across keyboard changes.
   Keep the context ring beside the model. Remove the decorative glow and
   divider only for standard phones. Preserve saved editor height.
2. Use SessionMobileTopBar and AppNavSheet task actions. Keep Usage and
   Share state outside the menu. Retain the status and scroll handlers.
   Preserve archived and headerless placements. No new store or endpoint.

## ASCII UI preview

### UI-01. Task chat and Quick Chat

Phone before, running with extensions (reported screenshot)

```text
[Queue instructions...                    ]
-------------------------------------------
               [context] [mic] [wave] [..]
[clip] [* 6.3 Astra / High v]  [...] [pause]
```

Phone after, keyboard open or closed

```text
Idle
+----------------------------------------+
| Write a message...                     |
| [clip] [* 6.3 Astra / High v] [o] [...] [^] |
+----------------------------------------+
Running, empty
| Queue instructions...                  |
| [clip] [* 6.3 Astra / High v] [o] [...] [#] |
Running, draft at 320px
| Check the tests                        |
| [clip] [* Astra v] [(...)] [#] [^]        |
Cancelling
| [clip] [* Astra v] [o] [...] [busy]       |
More actions                   [Close]
| Plan mode                              |
| [Voice] [Plugin actions]               |
| Session context                        |
| Connections and other available tools  |
| Reset context                          |

Desktop unchanged
[Editor                                      ]
[Attach] [Model] [Mode] [Tools] [o] [Plugins] [Send]
```

The square (#) stops the turn. The arrow (^) sends or queues a draft.
Disable Send when empty. The ring (o) opens context details. If space
is tight, keep the provider (*) and show the ring around More. In that
case More includes context usage. Omit the ring when no data exists.
Keep the shown order, one row at standard size and one rounded editor
surface. The editor scrolls above the row. More
has a fixed header and one scrolling body. The text, spacing and example
plugin names are illustrative. Use localized names and actual model data.
See .1 to .5 and .9 to .11 in REQ-UI-PHONE-COMPOSER-001.
Check the row, turn, plugin and motion scenarios.

### UI-02. Managed task chat

```text
Phone before
[Status] [Threads] [Scroll] [Usage] [Share]
[Editor and toolbars]

Phone after
[Task title]                [Views] [Menu]
| Transcript                             |
[Status]              [Threads] [Scroll]
[Editor and one action row]

Menu > Task actions
[Usage] -> [Usage details | pending | unavailable]
[Share] -> [Share preview] [Close]

Desktop unchanged
[Status] [Threads] [Scroll] [Usage] [Share] [Next step]
[Editor and desktop toolbar]
```

Keep the header and editor outside the scrolling transcript. Show eligible
workflow actions before phone status. The header menu owns both relocated
entries. The next surface replaces the menu. Omit ineligible entries.
Archived Usage stays in the read-only banner. Controls and transitions
are required. Labels and spacing are illustrative. Check header, recovery
and keyboard scenarios for REQ-UI-PHONE-COMPOSER-001 .8 and .12 and
REQ-COSTS-CONVERSATION-USAGE-003 .3 to .5.

## Tests

Extend the existing Vitest cases under `apps/web/components/task/`.
The scenario blocks link the full acceptance IDs and input files.

- `chat/chat-input-toolbar.test.tsx` checks phone controls, busy submission
  and cancellation (.1, .4, .9, .11). In `chat/chat-input-toolbar-composer.test.tsx`
  extend “reaches the slot on mobile” for a single live capability (.3, .5, .10).
- `chat/chat-input-body.test.tsx` checks the phone glow exception and draft
  continuity on resize (.5, .11 and motion .1). Retain desktop pulse tests.
- `mobile/session-mobile-top-bar.test.tsx` checks compact and regular menu
  entries. `chat/chat-status-bar.test.tsx` checks visibility without duplicate
  controls. `chat/conversation-usage-display.test.tsx` checks errors and
  session changes (.12 and Usage .3 to .5).

## E2E tests

Under `apps/web/e2e/tests/`, use mobile-chrome for phone cases and chromium
for wider controls. The work orders list exact paths, commands and evidence.

- UI-01: `chat/mobile-model-selector.spec.ts` and WebKit cover .1, .2 and .4.
  Plugin fixture cases cover .3, .5 and .10 in both chats. Busy admission,
  cancellation and motion cases cover .9, .11 and the glow exception.
- UI-02: `chat/mobile-chat-status-bar.spec.ts`, mobile Usage and Share
  cover .12 and Usage .3 to .5. `chat/mobile-composer-focus-after-send.spec.ts`
  covers .8 and mobile layout .2 on the combined layout.

## Work orders

- [x] [01. One phone action row](task-01-toolbar.md)
- [x] [02. Phone session actions and keyboard clearance](task-02-header.md)

Order 02 follows 01. Its keyboard test relies on the new row and the
relocated Usage entry in the same conversation.

## Decisions

On 2026-12-21 the user requested the original paperclip for Attach after
trying the phone layout. This replaces the plus in AC-UI-PHONE-COMPOSER-001.11.
Keep the same picker and touch target. Recheck the row, motion, plugin,
turn and keyboard scenarios with the paperclip.

## Verification results

The phone toolbar shrank from 91 to 46 CSS pixels in the 393px fixture
with plugins. The transcript gained 29px with the saved composer height.
The single row survived keyboard changes, reply streaming, cancellation
and a switch between sessions. A failed usage read now offers Retry
without showing a pending total. Closing either header action returned
focus to the menu button and preserved the draft.

Both orders passed the focused web checks, including lint, type checking,
documentation validation and the browser reruns recorded in Results.
Tests used isolated mock sessions, simulated keyboard bounds and a
stateful plugin fixture. Physical microphone input was outside the checks.
All heavy commands used the 8 GB systemd limit.

Review the plugin lifecycle in More and the 340px and 350px keyboard
captures. At 393px wide a three-line reply now fits at 350px high.
The test requires full visibility there and checks scrolling at 340px.
See [toolbar evidence](task-01-toolbar.md#results) and
[header and keyboard evidence](task-02-header.md#results) for the initial
failures, fixes, screenshots and input hashes.

After the icon change, the attachment test found the paperclip in the
same control. At 346px wide, opening and closing More with a draft
preserved the text and restored focus to More. The mobile browser runner
stopped twice. The second attempt in Results combines the completed cases
from those runs with a separate run of the remaining cases.

The review rerun covered all 170 focused unit tests, including docked
layout, and both live Usage recovery cases. The background plugin focus
test failed before the fix. It now leaves Session context open and returns
focus to More on dismissal. The first Queue center check ran during sheet
dismissal. The rerun verified the center after dismissal and the edge tap.

CI used a different font width. The keyboard test now seeds three explicit
lines and checks full visibility at 350px and scrolling at 340px on both
phone widths. The status test waits for the PR chip before tapping the
auto-scroll control. Both cases passed together with retries disabled.

The plugin test measured a button while More was opening and checked the
old coordinates in a later browser call. The test now samples bounds and
the hit target together. All four journeys passed three times. This change
only affects the test. The browser evidence for the other scenarios remains
valid because the application and those checks are unchanged.

## Risks

- Closing a drawer can unmount a live voice plugin. Test reopening it
  before relying on the new placement.
- A long model name can displace Queue. Measure the narrowest busy state.
- Moving Usage can cause a second fetch or show the previous session.
  Switch sessions with a pending read and inspect the new disclosure.
