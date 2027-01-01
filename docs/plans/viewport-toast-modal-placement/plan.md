---
created: 2026-12-02
status: implemented
requirements:
  - REQ-UI-TOAST-INTERACTION-001
system_design:
  - ../../specs/ui/system-design/toast-interaction.md
legacy_specs: []
---

# Keep viewport toasts anchored when modals open

## Overview

Keep a notification in its viewport stack when a modal opens after the
notification appears. Keep the existing modal outlet for notifications
that arrive while a modal is open. The UI system owns this placement rule
because the rule applies across tasks and other notification sources.
[Requirements](../../specs/ui/requirements/toast-interaction.md)

## Evidence

The report shows **Archiving in progress** below the actions in the Start
Task dialog. In the source trace, `use-task-actions.ts` creates a loading
toast for the pending archive. `DialogContent` mounts a
`ModalToastOutlet`. Its layout effect registers the outlet.
`ModalToastProvider` then hides `ToastList` and passes every toast to
`ModalToastContent`, which renders them as a row in the dialog.

To reproduce, hold the archive request open. Wait for the loading toast
at the bottom right. Open Start Task on desktop or the Tasks picker on a
phone. The open modal receives the existing toast. This diagnosis uses
the reported screenshot and a source trace. The work order includes
browser reproduction before implementation.

## Scope

Change viewport placement for existing `ToastProvider` notifications
when a shared modal opens. Keep the shared modal focus scope, toast
timers, and the single polite announcement region. Sonner, operating
system notifications, and archive request handling are outside the scope.

## Technical approach

1. In `apps/web/components/toast-provider.tsx`, capture the committed
   viewport toast IDs when the first outlet registers. Keep that set until
   the last outlet unregisters.
2. Keep the captured toasts in the existing fixed viewport stacks. During
   a modal, lower the stack below the backdrop and make it inert. The
   viewport uses its normal layer and restores input after modal dismissal.
3. Use the existing modal outlet for new notices and all announcements
   while a modal is active. Keep timer and action state in the provider.

## ASCII UI preview

### UI-01 · Desktop Start Task during archive

```text
Current                        Proposed
+-------------------------+    +-------------------------+
| +-------------------+   |    | +-------------------+   |
| | Start Task        |   |    | | Start Task        |   |
| | Prompt            |   |    | | Prompt            |   |
| | Cancel / Start    |   |    | | Cancel / Start    |   |
| | Archiving...  [x] |   |    | +-------------------+   |
| +-------------------+   |    |      Archiving...  [x]  |
+-------------------------+    +-------------------------+
```

### UI-02 · Phone Tasks picker during archive

```text
Current                        Proposed
+-------------------------+    +-------------------------+
| Workbench backdrop      |    | Workbench backdrop      |
| +---------------------+ |    | +---------------------+ |
| | Tasks         [New] | |    | | Tasks         [New] | |
| | Task rows (scroll)  | |    | | Task rows (scroll)  | |
| | Archiving...    [x] | |    | +---------------------+ |
| +---------------------+ |    | Archiving... (behind)   |
+-------------------------+    +-------------------------+
```

The phone picker keeps its inset drawer, following the shipped mobile menu
sheet pattern. The header and New action stay fixed and the task list stays
the scroll owner. Use the existing viewport inset and touch dimensions.
The toast stays at the same corner when the drawer or a full-height phone
dialog covers it. The drawing shows layer order, with illustrative spacing.
Both views map to `AC-UI-TOAST-INTERACTION-001.3` and
`AC-UI-TOAST-INTERACTION-001.6`.

## Tests

Update the existing provider modal lifecycle case. Check a timed viewport
toast and a new modal toast across nested modals in one scenario. Verify
single instances, input restoration, and expiry on the original schedule.

Extend the existing desktop and phone pending-archive flows with viewport
geometry and modal interaction checks. Run the existing attachment warning
and question image review cases to verify notifications created after modal
entry. The work order lists the exact commands.

## Work orders

- [x] [Task 01 · Preserve the viewport stack during modals](task-01-preserve-viewport-stack.md)

## Risks

- On a full-height surface, the dialog can cover the entire background
  toast. Its timer and operation continue while it is covered.
- Nested modals can unmount in sequence. Restore viewport input only after
  the last registered modal closes.
- Classifying an existing toast by a new content update could move it
  mid-operation. Keep its ownership by ID for the entire modal sequence.
