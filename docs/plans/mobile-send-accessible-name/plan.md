---
created: 2026-12-03
status: implemented
requirements:
  - REQ-UI-COMPOSER-SEND-A11Y-001
system_design:
  - ../../specs/ui/system-design/composer-send-accessibility.md
legacy_specs: []
---

# Implementation Plan for Mobile Send Accessibility

## Overview

Give the existing icon-only Send button a localized accessible name on the
mobile task composer. One work order delivers the component change and
extends the existing browser flow.

## Scope

The mobile presentation of the native Send button and its targeted tests.
The editor, Plan mode toggle, message routing, desktop tooltip, and layout
are outside this work order.

## Technical approach

Set the mobile native button's accessible name in
`chat-input-toolbar-primitives.tsx` from the existing action state. Reuse the
shipped names “Send,” “Queue message,” and “Request plan changes,” with the
current queue-before-plan precedence. Extend the existing mobile component
and Pixel 5 browser cases.

## ASCII UI preview

UI-01. Mobile task Chat, with a nonempty draft. The transcript scrolls above
the composer. The following preview shows the fixed lower action row.

```text
+----------------------------------+
| Draft text                       |
| [Composer controls]          [^] |
+----------------------------------+
| Chat   Plan   Changes   Files    |
+----------------------------------+
  [^] native button name
  Current   (empty)
  Proposed  Send [ordinary action]
```

The same native button is named “Queue message” while the agent is busy and
“Request plan changes” for the plan action. The position and glyph are
illustrative. The existing touch target and focus behavior are required.
The named native button fulfils
`AC-UI-COMPOSER-SEND-A11Y-001.1` and the existing touch send fulfils
`AC-UI-COMPOSER-SEND-A11Y-001.2`. Desktop retains its current controls.

## Tests

Extend `chat-submit-touch.test.tsx` to resolve the enabled target by its
accessible name. Cover ordinary, queue, and plan actions, including queue
precedence when both queue and plan conditions apply. Keep the existing
readiness and submit assertions.

## E2E tests

Extend `mobile-composer-focus-after-send.spec.ts` in `mobile-chrome` to
resolve the named button within the active chat before tapping the second
draft. Its existing message and focus assertions cover the outcome.

## Work orders

- [x] [Task 01. Name the mobile Send button](task-01-name-mobile-send.md)

## Verification results

Four component assertions reproduced the missing names before the change.
All five component cases and the scoped Pixel 5 browser case passed after
the change. The browser case captured the draft and Send control for the PR.
The [work order](task-01-name-mobile-send.md#results) records the commands.

## Risks

A label on the wrapper does not name the button. Locating and tapping the
button by role and name guards against that regression. Native phone screen
reader interaction is outside the browser evidence.
