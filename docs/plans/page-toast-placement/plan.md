---
created: 2026-12-10
status: implemented
requirements:
  - REQ-UI-TOAST-INTERACTION-001
  - REQ-TASKS-REMOVAL-NAVIGATION-004
system_design:
  - ../../specs/ui/system-design/toast-interaction.md
  - ../../specs/tasks/system-design/removal-navigation.md
legacy_specs: []
---

# Implementation plan for page toast placement

## Overview

Keep every shared in-app toast on the Kandev page while a modal is open.
PR #5675 (`f145d350f`) kept existing toast IDs in the page stack while a
modal was open. The provider sends every new toast to the active modal
outlet. This affects app-wide update notices, completed operations, and
feedback raised by modal code.

The archive is one reproduction. Hold a sidebar archive request, open Start
Task, and release the request while the dialog stays open. The loading toast
was already on the page. Archive success creates a different ID and lands in
Start Task. The existing phone archive test already releases the request
with the Tasks drawer open. It asserts the message exists without checking
its location.

## Design

Keep the toast viewport mounted and render all custom-provider toasts there.
Default placement is bottom left. Explicit top placement stays top right.
Use modal registration only to switch the live region and disable page
toast controls behind the backdrop. This removes the per-toast routing
logic. Archive hooks and other toast callers use the same provider API.

Keep dialog errors actionable as inline form feedback. Start Task currently
uses a toast to report oversized attachments and some recoverable submit
errors. Reuse the existing localized reasons and form error patterns there.
Use the same form position on desktop and phone. Global notifications use
no space in the form or drawer.

The separate Sonner renderer already mounts in the app shell at a page
corner. Its existing placement and native notification delivery are outside
this provider change.

## ASCII UI preview

UI-01 and UI-02 show the required visual ownership. The spacing is
illustrative. The page stack remains below the backdrop, and the phone
drawer can cover it. Toasts use no dialog space.

```text
UI-01 Desktop, current                 UI-01 Desktop, planned
+-------------------------------+      +-------------------------------+
|     +-------------------+     |      |     +-------------------+     |
|     | Start Task        |     |      |     | Start Task        |     |
|     | Form              |     |      |     | Form              |     |
|     | Cancel    Start   |     |      |     | Cancel    Start   |     |
|     |   Archived 1 task.|     |      |     +-------------------+     |
|     +-------------------+     |      | Archived 1 task.             |
+-------------------------------+      +-------------------------------+

UI-02 Phone, current        UI-02 Phone, planned
+----------------------+    +----------------------+
| +------------------+ |    | +------------------+ |
| | Tasks        New | |    | | Tasks        New | |
| | Task list        | |    | | Task list        | |
| | Archived 1 task. | |    | +------------------+ |
| +------------------+ |    | Archived 1 task.     |
+----------------------+    +----------------------+

UI-03 Start Task, desktop and phone
[Attachment controls]
[Attachment is too large]
[Prompt]
[Cancel] [Start]
```

UI-01 and UI-02 map to `AC-UI-TOAST-INTERACTION-001.3` and `001.7`.
UI-03 maps to `001.8`. The attachment error scrolls with the form. It
keeps the existing prompt, attachments, and footer available.

## Work orders

- [x] [Task 01. Keep shared toasts on the page](task-01-page-toast-placement.md)

## Verification

Extend the provider tests for toasts created before and during nested
modals. Extend the desktop and phone archive and question review tests.
Use an oversized attachment and a failed create or save to check inline
feedback. The work order lists the exact commands.

## Risks

A full-screen modal can hide a page toast. The active live region still
announces it. Timed notices can expire before dismissal or actions become
available again. Keep input errors visible in the form so the user can
correct them without waiting or closing the dialog.

## Verification results

The provider regression reproduced the original modal routing. After the
fix, 149 focused unit tests and ten browser tests passed. Type checking,
web lint, specification checks, and public documentation checks passed.
