---
id: "01-discard-submission"
title: "Discard an unresolved submission"
status: complete
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CREATE-RECOVERY-001
acceptance_criteria:
  - AC-TASKS-CREATE-RECOVERY-001.12
  - AC-TASKS-CREATE-RECOVERY-001.13
  - AC-TASKS-CREATE-RECOVERY-001.15
system_design:
  - ../../specs/tasks/system-design/task-create-recovery.md
---

# Task 01. Discard an unresolved submission

## Scope and likely files

- `apps/web/components/task-creation-receipt-store.ts`: give `retire` an
  optional reason (`"discarded"`) for the existing `receipt.retired`
  debug event. Keep the scoped memory and storage removal.
- `apps/web/components/task-create-dialog-recovery.ts`: add
  `discard: () => void` and `canDiscard: boolean` to
  `TaskCreateRecoveryView`.
- `apps/web/components/task-create-dialog-submit.tsx`: wire `discard` to
  retire the current receipt when the guard is idle. Use `getReceipt()`,
  and do not start a lookup or create request. Set `canDiscard` when
  `isRecoverySubmitBlocked(receipt)` holds.
- `apps/web/components/task-create-dialog-recovery-panel.tsx`: add the
  outline Discard submission footer button
  (`data-testid="task-create-recovery-discard"`), disabled while busy or
  confirming. Add an inline confirmation inside the status region with
  `task-create-recovery-discard-cancel` and
  `task-create-recovery-discard-confirm`. Choose the warning by whether
  `receipt.taskId` is set. Share the confirming state between panel and
  footer through `task-create-dialog.tsx`, or lift it into the view. Reset
  it when the receipt identity changes. Keep phone targets at 44px and
  stack them full width.
- Locales: add `taskCreationDiscardSubmission`,
  `taskCreationDiscardTitle`, `taskCreationDiscardUnknownWarning`,
  `taskCreationDiscardKnownTaskWarning`, and `taskCreationKeepRecovery` to
  `apps/web/src/locales/*/task.json` for every supported locale.
  Use no em dashes.
- Tests:
  - `apps/web/components/task-create-dialog-recovery.test.tsx`: add the
    regression first. After a lookup miss leaves `unknown`, `retire` clears
    the receipt and storage. A close/reopen restores nothing, and
    `beginSubmission` returns `retrying: false` with a new `externalId`.
  - `apps/web/e2e/tests/task/task-create-recovery.spec.ts` and
    `mobile-task-create-recovery.spec.ts`: reuse the lost-response setup.
    Cancel the confirmation and verify recovery remains. Then confirm, edit
    the prompt, submit, and assert the new task uses the edited prompt and
    a different external ID. Assert that discard itself added no task.
- `docs/public/`: check with `/docs-maintainer` whether task creation
  recovery is documented. If so, add one sentence about Discard submission.

## UI preview

See [plan UI-01 to UI-03](plan.md#ascii-ui-preview).

```text
| Discard the earlier submission?                                |
| It may already have created a task. A new submission can       |
| create a separate task.                                        |
|                       [Keep recovery] [Discard submission!]    |
+----------------------------------------------------------------+
| [Close] [Discard submission-] [Retry submission-] [Check-]     |
```

## Acceptance

1. Every blocked receipt state shows Discard submission. It is disabled
   while a recovery read or POST is pending.
2. Confirmation warns according to whether a task ID is known. Keep
   recovery leaves the receipt and actions unchanged.
3. Confirming sends no network request, preserves the draft, removes the
   stored receipt, and restores ordinary create actions. A reload or reopen
   does not restore recovery.
4. The next submission sends the visible draft with a new `external_id`.
5. Desktop and phone expose the same actions with accessible, localized
   labels.

## Commands

```bash
cd apps && pnpm --filter @kandev/web exec vitest run components/task-create-dialog-recovery.test.tsx
cd apps/web && pnpm run typecheck && pnpm run lint
cd apps/web && pnpm exec playwright test e2e/tests/task/task-create-recovery.spec.ts e2e/tests/task/mobile-task-create-recovery.spec.ts
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Results

Completed on 2026-12-10.

- `retire` accepts an optional `"discarded"` reason and records it on the existing
  `receipt.retired` debug event while keeping scoped memory and storage removal.
- The recovery view owns the discard confirmation intent keyed by submission
  identity. Begin, cancel, and confirm send no lookup, create, delete, or
  external-ID release request.
- Discard submission appears for every blocked state, is disabled while a recovery
  operation is pending or confirming, and re-enables ordinary create actions.
  The confirmation shows the no-task-ID or known-task warning.
- Added the five locale keys to every supported locale and regenerated the pseudo
  catalog from `en`. The Traditional Chinese catalogs add only those five keys;
  review follow-up reverted unrelated converter drift.
- Review follow-up bound the confirmation intent to the recovery generation, so
  closing the dialog through any path closes the confirmation for the restored
  receipt.
- Review follow-up releases claimed attachment IDs from the draft and uploads
  fresh copies for the next submission. The earlier task keeps its attachment
  ownership, and the new task cannot reuse IDs the server rejected.
- Added hook and component regressions. Desktop Chromium and phone Chrome
  scenarios cancel the confirmation, confirm without adding a task, edit the
  prompt, submit, and observe a new external ID and the edited opening prompt.
  Desktop also covers a lost response with an uploaded attachment: the next
  submission claims a different attachment ID and creates the task.
- Added the public recovery guidance in `docs/public/tasks-and-workflows.md`.

Verification passed:

- `cd apps && pnpm --filter @kandev/web exec vitest run components/task-create-dialog-recovery.test.tsx components/task-create-dialog-recovery-panel.test.tsx components/task-create-dialog-submit.test.tsx hooks/domains/task/use-task-create-attachments.test.tsx components/task-create-dialog-selectors-attachment-lifecycle.test.tsx`: 92 tests passed.
- `cd apps/web && pnpm run typecheck`: passed.
- `cd apps/web && pnpm run lint`: passed.
- `cd apps/web && pnpm run i18n:check`: passed; every locale complete and pseudo in sync.
- `cd apps && pnpm --filter @kandev/web exec vitest run components/task-create-dialog`: 803 tests passed.
- Desktop Chromium `tests/task/task-create-recovery.spec.ts`: 7 passed, including the discard and uploaded-attachment scenarios.
- Phone `mobile-chrome` `tests/task/mobile-task-create-recovery.spec.ts`: 2 passed, including the new discard scenario.
- `node --test scripts/validate-public-docs.test.mjs`: 63 passed.
- `node scripts/validate-public-docs.mjs`: 59 pages validated.
- `python3 scripts/list-docs.py validate`: 495 decisions and 2264 specifications validated.
- `python3 scripts/lint-spec-files.py --all`: passed.
