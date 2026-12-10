---
created: 2026-12-10
status: complete
requirements:
  - REQ-TASKS-CREATE-RECOVERY-001
system_design:
  - ../../specs/tasks/system-design/task-create-recovery.md
legacy_specs: []
---

# Implementation plan for discarding an unresolved task submission

## Overview

GitHub issue #5809 reports a New Task dialog that stayed locked to an
earlier unconfirmed submission. The user edited the prompt for a different
task, but the only submit action was Retry submission, which resends the
earlier payload. Check status did not clear the state. The only exit was
deleting `kandev.taskCreationReceipt.v1.*` from sessionStorage while the
dialog was closed, then reloading.

## Root cause

The receipt design has no explicit exit from recovery without a task:

- `isRecoverySubmitBlocked` in
  `apps/web/components/task-create-dialog-recovery.ts` blocks ordinary
  create actions for every receipt state except `submitting`.
- A lookup miss or read failure only re-marks the receipt `unknown`
  (`applyLookupMiss` in `task-creation-receipt-resolution.ts`). This is
  intentional, because a miss cannot prove the earlier request did not
  allocate, so Check status can never clear an `unknown` receipt.
- `retire` is reached only by a proven first-attempt rejection or by
  acknowledging an `accepted` receipt through Open task
  (`task-create-dialog-native-handoff.ts`,
  `task-create-dialog-native-recovery.ts`). `unknown` without a task ID and
  `unavailable` receipts therefore stay forever within the tab session.
- While the dialog is mounted, `memoryReceiptsRef` in
  `task-creation-receipt-store.ts` re-saves the in-memory receipt, which is
  why deleting the storage key with the dialog open did not help.

Classification: missing intended behavior. `AC-TASKS-CREATE-RECOVERY-001.15`
was added. It keeps `.6` and `.12` intact: no lookup miss or rejection
releases the identity automatically, and ordinary create actions still
cannot bypass recovery silently. Discard is an explicit, warned user choice.
It only forgets the browser receipt. The server identity is not released.

## Design

Follow [Explicit discard](../../specs/tasks/system-design/task-create-recovery.md#explicit-discard).
Add Discard submission to the recovery footer for every blocked state. It is
disabled while a recovery operation is busy. Activating it swaps the status
region body for an inline confirmation with Keep recovery and a destructive
Discard submission button. Confirming calls the existing
`recovery.retire(receipt)` and logs the discard reason. The draft remains
untouched, so ordinary create actions return with the visible draft. The
next submission receives a new receipt and identity.

## ASCII UI preview

UI-01 shows the desktop footer and status region. The status region scrolls
with the form, and the footer is fixed. Spacing is illustrative.

```text
UI-01 Desktop, current (unknown, no task)
| Task creation is unconfirmed.                                  |
| Retry uses the earlier submission. Changes stay in this draft. |
+----------------------------------------------------------------+
|                  [Close] [Retry submission] [Check status*]    |

UI-01 Desktop, planned (unknown, no task)
| Task creation is unconfirmed.                                  |
| Retry uses the earlier submission. Changes stay in this draft. |
+----------------------------------------------------------------+
| [Close] [Discard submission] [Retry submission] [Check status*]|

UI-02 Desktop, discard confirmation
| Discard the earlier submission?                                |
| It may already have created a task. A new submission can       |
| create a separate task.                                        |
|                       [Keep recovery] [Discard submission!]    |
+----------------------------------------------------------------+
| [Close] [Discard submission-] [Retry submission-] [Check-]     |

UI-03 Phone, planned (stacked, 44px targets, safe-area footer)
+----------------------+
| status / confirm     |
| [Check status*]      |
| [Retry submission]   |
| [Discard submission] |
| [Close]              |
+----------------------+
```

`*` is the primary action, `!` destructive, and `-` disabled while the
confirmation is open. On phones, the confirmation buttons stack full width
inside the status region. UI-01 to UI-03 map to
`AC-TASKS-CREATE-RECOVERY-001.13` and `.15`.

## Work orders

- [x] [Task 01. Discard an unresolved submission](task-01-discard-submission.md)

## Verification

The work order adds a hook regression that fails before the fix: a
`retire` after a lookup miss must clear the receipt, reopen without a
receipt, and allow `beginSubmission` to create a new identity. Component
and E2E checks cover the confirmation, cancellation, and draft-preserving
fresh submission on desktop and phone.

## Risks and exclusions

- An earlier request can still allocate after discard. The confirmation
  warns about this, and a later submission can create a duplicate task.
- No server identity release, task deletion, or cross-tab sync.
- Accepted receipts keep their existing Open task acknowledgement path.
  Discard adds an explicit alternative.

## Results

Completed on 2026-12-10.

- Every blocked receipt state shows Discard submission. The inline confirmation warns
  according to whether a task ID is known.
- Cancelling keeps recovery unchanged. Confirming removes only the in-memory and
  sessionStorage receipt, keeps the draft, and sends no server request.
- Closing the dialog through any path closes the confirmation; reopening the
  same receipt does not restore it.
- The next submission uses the visible draft with a new external ID. Attachments
  claimed by the earlier task are uploaded again instead of being reused.
- Unit, component, typecheck, lint, i18n, desktop Chromium, phone Chrome, and
  documentation checks passed. See the
  [work-order results](task-01-discard-submission.md#results).
