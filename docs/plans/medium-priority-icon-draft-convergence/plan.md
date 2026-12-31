---
created: 2026-12-31
status: complete
requirements:
  - REQ-TASKS-MEDIUM-PRIORITY-ICON-001
system_design:
  - ../../specs/tasks/system-design/task-priority-visibility.md
legacy_specs: []
---

# Implementation Plan: Reconcile medium icon drafts

## Overview

Clear a stale unsaved choice when a newer saved preference matches it. Keep a
local change made during an active save. One focused work order covers the
settings row and its regression test.

## Scope

### In scope

- Reconcile the medium icon switch's draft with accepted settings values.
- Preserve a distinct local edit made while the switch's save is pending.
- Extend the existing settings component tests for two successive remote values.

### Out of scope

- Changes to other settings rows, the setting API, and the backend.
- Changes to the switch's layout or the task priority icon.
- Publication is deferred to the assigned PR step.

## Technical approach

Update `MediumPriorityIconSettings` to clear a draft when accepted settings
make that choice the saved value. Keep a different draft while a save can still
change its baseline. Reuse the current HTTP response mapper and user settings
store. Add the event sequence to the existing component test.

## ASCII UI preview

UI-01 shows the existing settings row after a remote save matches the draft.
The row has the same composition on desktop and phone. Only the switch value
changes.

```text
Settings > Preferences > Task Behavior > Conversation

Show icon for medium priority                         [ off ]
```

The preview shows the expected final state after another tab saves off. The
existing row label, help text, and switch remain in place.

## Tests

- AC-TASKS-MEDIUM-PRIORITY-ICON-001.6: extend
  `apps/web/components/settings/medium-priority-icon-settings.test.tsx` to
  check draft convergence across two successive remote settings values. Existing
  deferred-save tests continue to check local edit preservation and late HTTP
  response handling.

## E2E tests

No new browser scenario is planned. The correction changes draft reconciliation
inside the existing shared settings row and does not change layout or navigation.
The component test covers remote settings changes. Existing desktop and mobile
browser tests cover the row and saved setting.

## Work orders

- [x] [Task 01: Reconcile medium icon setting drafts](task-01-settings-draft-convergence.md)

## Verification results

- The new two-update remote setting regression failed before the component fix
  and passed after it.
- All six component tests passed, including the deferred local edit during save.
- `git diff --check` passed.

## Risks

- A remote event can arrive while a local save is pending. The fix must keep a
  distinct local edit until the save response has been reconciled.
- The PR base advanced after the reviewed head. Recheck mergeability and current
  checks after implementation before publication.
