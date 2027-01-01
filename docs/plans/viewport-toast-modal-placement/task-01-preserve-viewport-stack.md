---
id: "01-preserve-viewport-stack"
title: "Preserve the viewport stack during modals"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-TOAST-INTERACTION-001
acceptance_criteria:
  - AC-UI-TOAST-INTERACTION-001.1
  - AC-UI-TOAST-INTERACTION-001.3
  - AC-UI-TOAST-INTERACTION-001.4
  - AC-UI-TOAST-INTERACTION-001.5
  - AC-UI-TOAST-INTERACTION-001.6
system_design:
  - ../../specs/ui/system-design/toast-interaction.md
---

# Task 01 · Preserve the viewport stack during modals

## Summary

Keep a toast already on the workbench at its corner below any new modal.
Restore its controls when the modal sequence ends. This work order has
no dependencies.

## Scope

- Update `ModalToastProvider` and `ToastList` in
  `apps/web/components/toast-provider.tsx`. Reuse outlet registration and
  the existing stack positions. Keep behind-modal controls inert.
- Update the nested-modal lifetime case in
  `apps/web/components/toast-provider.test.tsx`. Use a timed viewport
  toast and a new toast created with the parent modal open. Check ownership
  through the nested modal and return to the viewport.
- Extend `apps/web/e2e/tests/task/sidebar-immediate-archive-helpers.ts`
  for the existing desktop and phone tests. Hold the request while opening
  Start Task via the desktop create button or reopening the phone Tasks
  picker. Poll rendered bounds after motion. Compare the same corner
  offsets before and during the modal. Verify the toast stays outside the
  modal, does not take pointer or keyboard input, and leaves the modal's
  controls usable. Verify the normal layer and input after close and
  retain the existing request completion and failure checks.
- Check the archive paragraph in `docs/public/tasks-and-workflows.md`
  when implementing. Clarify that a dialog can cover the page toast if
  the current wording promises visibility throughout the pending request.

## Exclusions

Sonner, native notification delivery, artwork, motion changes, and archive
request behavior are outside this work order.

## Acceptance

1. The pending archive toast keeps its rendered corner on desktop and
   phone. Shared modals keep their existing controls and scroll behavior.
2. Nested modals leave one instance of each toast. The viewport stack
   ignores input until the last close. A timed toast expires on its
   original schedule.
3. Toasts created during a modal can still take focus and accept input
   in its outlet. One polite region announces updates from either stack.

## ASCII UI preview

See the [full previews](plan.md#ascii-ui-preview). Both views map to
`AC-UI-TOAST-INTERACTION-001.3` and `AC-UI-TOAST-INTERACTION-001.6`.

```text
UI-01 Desktop: Start Task [Cancel] [Start]
               Page corner: Archiving... (behind dialog)

UI-02 Phone:   Tasks drawer [New], scrolling task rows
               Page corner: Archiving... (behind drawer)
```

## Verification

First run the updated provider test and focused desktop archive test
against the original implementation. The viewport assertion should fail
because the toast becomes a descendant of the modal. Run all commands
below after the fix. On phones, use the existing 320 by 568 archive case.
Check the picker bounds and horizontal overflow during the toast. At any
overlap, hit-test the modal control to check that the viewport toast
cannot intercept it.

```bash
cd apps
pnpm install --frozen-lockfile
pnpm --filter @kandev/web test components/toast-provider.test.tsx
cd web
pnpm run typecheck
pnpm e2e:run --project chromium tests/task/sidebar-immediate-archive.spec.ts tests/task/create-task-attachment-warning.spec.ts tests/chat/question-image-review.spec.ts -- --grep 'sidebar shows archive progress|warns when a pasted image|update toasts keep review actions clear'
pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-sidebar-immediate-archive.spec.ts tests/chat/mobile-question-image-review.spec.ts -- --grep 'phone picker shows archive progress|update toasts keep review actions clear'
```

## Results

- The provider test and desktop archive test failed on the original code
  because Start Task took ownership of the viewport toast.
- The provider suite passed all 11 tests after the change. Type checking,
  specification validation, specification lint, and public docs checks passed.
- All three targeted Chromium tests and both targeted mobile Chromium tests
  passed. The managed runner stopped its test backends. On the Nix host, the
  runner needed the installed Playwright libraries and a shell without the
  inherited service configuration.
- CI shard 8 failed twice when the packaged plugin fixture supplied a
  repository to the remote picker before GitHub loaded. Installing the
  fixture locally reproduced the missing empty-list spinner. The picker
  test now removes the fixture during setup. It passed with the fixture
  installed before setup, and all nine remote picker tests passed locally.
