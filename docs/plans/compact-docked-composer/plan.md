---
created: 2026-12-22
status: implemented
requirements:
  - REQ-UI-MOBILE-TASK-LAYOUT-001
system_design:
  - ../../specs/ui/system-design/mobile-task-layout.md
legacy_specs: []
---

# Implementation Plan: Keep the phone chat input compact

## Overview

In a minimal Chromium and WebKit flex layout using the production allocation and style helpers, set the visible bottom to 470 CSS pixels and transcript top to 46. The dock uses 320 pixels after the 8px gap and 96px transcript reserve. With a 44px status row the empty composer consumes 276px. Raising the bottom to 550 grows it to 356px with no typing. The screenshot shows the pending question competing for this space.

## Scope

### In scope

Managed phone task Chat with an overlay keyboard, with and without a pending question. Extend [mobile task layout](../../specs/ui/requirements/mobile-task-layout.md) under AC-UI-MOBILE-TASK-LAYOUT-001.5.

### Out of scope

Quick Chat, desktop, question semantics, saved preferences and keyboard detection.

## Technical approach

First demonstrate that resolveDockedChatInputLayout sets height equal to maxHeight and the flex editor fills it. Then apply the [task chat design](../../specs/ui/system-design/mobile-task-layout.md#task-chat-2-5) and check the measured footer reservation. Keep the existing viewport budget calculation.

## ASCII UI preview

UI-01. Phone task Chat with a pending question and open keyboard (AC-UI-MOBILE-TASK-LAYOUT-001.5). The question scrolls above the fixed controls. Spacing is illustrative.

```text
Before                     After
[Question clipped]         [Question and options]
[Status / navigation]      [                   ]
[Queue instructions ]      [Custom answer  Send]
[                   ]      [Status / navigation]
[                   ]      [Queue instructions ]
[Attach Model More Stop]   [Attach Model More Stop]
[Keyboard           ]      [Keyboard           ]
```

Desktop retains its resizable editor. In ordinary phone chat the transcript receives the extra space and Send remains available for a draft.

## Tests

For .5 add “uses the dock allocation only as a ceiling” to chat-input-area-docked-layout.test.ts. Assert the maximum remains and no fixed height is emitted.

## E2E tests

For .5 use mobile-chrome with mobile-clarification.spec.ts for the question and mobile-composer-focus-after-send.spec.ts for normal chat and recovery. Capture UI-01 and the restored draft.

## Work orders

- [x] [Task 01: Bound the docked composer](task-01-dock.md)

## Verification results

The focused unit and mobile Chrome suites passed. See [the work order](task-01-dock.md#results) for reproduction, corrections and evidence. Keyboard geometry was simulated.

## Risks

A flex child with a zero basis could collapse when the parent loses its fixed height. Check the caret and toolbar after panning and scrolling long drafts. A stale spacer could still clip the question even with a smaller editor.
