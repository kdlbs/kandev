---
created: 2026-12-17
status: implemented
requirements:
  - REQ-UI-PHONE-COMPOSER-001
system_design:
  - ../../specs/ui/system-design/phone-composer-actions.md
legacy_specs: []
---

# Keep the phone chat controls inside the composer

## Overview

Open an idle task in WebKit at 390 x 844 with a default-height composer.
When the context usage ring appears, the toolbar grows to two rows. On
`ebeb80d072`, the editor needs 48 CSS pixels and the toolbar needs 91.
WebKit keeps the shell at 110 despite its `min-height: min-content` rule.
The inner flex column clips the bottom 29 pixels. Chromium already allocates
139 pixels. The defect occurs with the keyboard closed.

## Scope

UI owns this reusable layout in task Chat and running Quick Chat under
[REQ-UI-PHONE-COMPOSER-001](../../specs/ui/requirements/phone-composer-actions.md).
Restore reachable controls under .4 and preserve the ordinary row under .1.
Leave workflow actions, safe-area and keyboard handling, reduced toolbars,
desktop sizing, storage, plugin eligibility and send behavior unchanged.

## Technical approach

In `apps/web/components/task/chat/chat-input-body.tsx`, use
`style={phone.context.compact ? { minHeight: height } : { height }}`
on the editor shell. The existing `usePhoneContext` predicate selects the
standard phone toolbar. In `apps/web/app/globals.css`, retire the shell's
intrinsic minimum rule and give the existing phone editor field rule
`flex-basis: 0px`. Keep its size containment and 3rem minimum. See the
[design](../../specs/ui/system-design/phone-composer-actions.md#row-composition).

This keeps the familiar inline Quick Chat composition and the same controls
within one tap while writing. Let the transcript give up space when actions
arrive. Keep the existing editor scroller for long drafts. No row counting,
height observer, new breakpoint or hard-coded two-row height is needed.

## ASCII UI preview

UI-01. Task Chat and running Quick Chat on a phone, from an idle conversation.
The first view reproduces task Chat in WebKit. The next views show the
required action order and full containment. Labels and spacing are illustrative.

```text
Before with usage       Proposed with usage       Proposed without usage
[Write a message   ]    [Write a message     ]    [Write a message     ]
[             Usage]    [               Usage]    [Attach Model ... Send]
[  clipped controls]    [Attach Model ... Send]
```

UI-02. Desktop task Chat stays in its dock panel.

```text
[Transcript scrolls                                ]
[Draft                                             ]
[Existing desktop tools and model]     [Usage] [Send]
```

The composer stays above the bottom inset. Additional actions or enlarged
text may wrap. Keep each phone target at least 44 x 44. UI-01 maps to
AC-UI-PHONE-COMPOSER-001.1 and AC-UI-PHONE-COMPOSER-001.4. UI-02 checks
the scope of the same change.

## Tests

Use browser geometry for this engine-dependent failure. Existing model
picker checks cover width and text scaling in Chromium. They cannot expose
the WebKit cutoff. A mocked toolbar cannot prove the rendered height.

## E2E tests

- For .4 extend `apps/web/e2e/tests/chat/mobile-context-window-source.spec.ts`,
  case `context ring keeps touch layout while its arc crosses a color threshold`.
  Keep the original clipping check in `mobile-composer-webkit.spec.ts`
  using the WebKit browser and the same geometry assertions as Chromium.
- For .1 use `mobile-model-selector.spec.ts` and `mobile-quick-chat-entry.spec.ts`
  under the same directory on mobile-chrome. Use `chat-input-font-size.spec.ts`
  in chromium to verify desktop resizing.

## Work orders

- [x] [Task 01. Size the phone composer to its controls](task-01-height.md)

## Verification results

WebKit reproduced 28.72 CSS pixels of clipping at 390 x 844 before the
fix. The extended case passed in WebKit and mobile Chromium after the
fix, including large text, internal draft scrolling and a single saved
message. All 14 mobile Chromium cases and the desktop Chromium case
passed. Quick Chat geometry checks now wait for the opening animation.
See the [work order](task-01-height.md#results) for evidence and local
test discovery details.

## Risks

A minimum height alone allowed the WebKit editor to grow behind the toolbar.
Check both the scrollable editor and the shell. A locator tap can scroll a
clipped target into view, so measure before interacting.
