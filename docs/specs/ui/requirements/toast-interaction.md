---
status: active
system: ui
created: 2026-11-26
owners:
  - kandev
---

# Toast interaction requirements

## Overview

Users can dismiss a notification while they work, even when the notification
has an action or reports a pending operation. Open dialogs keep their controls
visible while notifications appear.

UI owns this shared interaction. Release and agent runtime updates use it, as
does feedback from in-app operations. [Issue #5533](https://github.com/kdlbs/kandev/issues/5533)
reports the overlap during question image review.

## Requirements

### REQ-UI-TOAST-INTERACTION-001: Page toasts and accessible announcements

**Intent:** Keep notifications in the page and preserve usable dialogs and
drawers.

#### Acceptance criteria

- **AC-UI-TOAST-INTERACTION-001.1:** Each shared in-app toast shall show a
  dismiss button with a localized accessible name and a visible keyboard
  focus indicator. Keyboard, pointer, and touch activation shall dismiss that
  toast alone. The target shall measure at least 44 by 44 CSS pixels on phones
  and on devices with a coarse pointer. This includes loading toasts and
  toasts with actions. A modal suspends input to page toast controls for
  the time it is open.
- **AC-UI-TOAST-INTERACTION-001.2:** A toast with an action shall present the
  action alongside Dismiss. Selecting a callback action shall run it once
  and dismiss its toast on completion. A link action shall navigate to its
  target. Dismiss shall remove only the toast.
- **AC-UI-TOAST-INTERACTION-001.3:** When a shared modal dialog or drawer is
  open, its primary actions and close controls shall stay visible and operable.
  Toasts shall use no space in the overlay. In question image review, this includes Submit and
  Close with two simultaneous update notices. Phone users shall also retain
  access to the review controls and answer form within the viewport.
- **AC-UI-TOAST-INTERACTION-001.4:** Toast arrival shall leave focus where it is.
  The active accessibility scope shall announce messages politely in arrival
  order, including consecutive messages with identical text. Modal
  transitions shall preserve a single instance of each toast with its
  content, action, and remaining lifetime.
- **AC-UI-TOAST-INTERACTION-001.5:** Without a modal, a default toast shall use
  the bottom-left page stack. A toast with explicit top placement shall use
  the top-right page stack. Timed toasts shall expire at their configured
  duration. Toasts created in the loading state shall stay until dismissed or
  updated to a timed state.
- **AC-UI-TOAST-INTERACTION-001.6:** A toast already displayed at a viewport
  corner shall stay at that corner beneath a newly opened modal dialog or
  drawer. The modal may cover the toast. While a modal is open, the background
  toast shall stay outside its focus order and ignore pointer input. After the
  last modal closes, any remaining background toast shall accept input again.
  This applies to desktop and phone layouts.
- **AC-UI-TOAST-INTERACTION-001.7:** A shared toast created while a modal is
  open shall appear in the same page stack as it would without the modal.
  This applies to every toast type and origin on desktop and phone. Use the
  layer and input rules in criterion 001.6.
- **AC-UI-TOAST-INTERACTION-001.8:** When Start Task rejects an attachment or
  leaves a requested create or save incomplete, the open form shall show the
  reason. Place an attachment explanation beside the attachment controls.
  This applies on desktop and on phones where the form covers the page.
  A submit failure that arrives after its form closes shall use the page
  stack and leave any new form unchanged.

## Related contracts

- [Toast theme](toast-theme.md) defines color behavior for both in-app toast renderers.
- [Question image review](../../tasks/requirements/question-image-review.md)
  defines the review controls, the answer form, and focus return.
- [Platform notifications](../../platform/requirements/notifications.md)
  defines notification delivery beyond this shared in-app surface.
