---
id: "01-page-toast-placement"
title: "Keep shared toasts on the page"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-TOAST-INTERACTION-001
  - REQ-TASKS-REMOVAL-NAVIGATION-004
acceptance_criteria:
  - AC-UI-TOAST-INTERACTION-001.1
  - AC-UI-TOAST-INTERACTION-001.2
  - AC-UI-TOAST-INTERACTION-001.3
  - AC-UI-TOAST-INTERACTION-001.4
  - AC-UI-TOAST-INTERACTION-001.5
  - AC-UI-TOAST-INTERACTION-001.6
  - AC-UI-TOAST-INTERACTION-001.7
  - AC-UI-TOAST-INTERACTION-001.8
  - AC-TASKS-REMOVAL-NAVIGATION-004.1
  - AC-TASKS-REMOVAL-NAVIGATION-004.2
system_design:
  - ../../specs/ui/system-design/toast-interaction.md
  - ../../specs/tasks/system-design/removal-navigation.md
---

# Task 01. Keep shared toasts on the page

## Scope and likely files

- In `apps/web/components/toast-provider.tsx`, use one page viewport for
  all toasts. Remove the captured ID set and modal rendering branch.
  Keep stable toast nodes and the viewport test ID while the viewport is
  inert. Preserve the existing registration lifecycle and timer queue.
  Use the bottom-left default position with the existing status-bar offset
  and width constraint. Preserve explicit top placement and error reporting.
- In `apps/packages/ui/src/modal-toast-outlet.tsx`, remove visual content
  and render only the active announcer. Keep modal registration in
  `dialog.tsx`, `alert-dialog.tsx`, `sheet.tsx`, and `drawer.tsx`.
  Preserve AlertDialog's `asChild` support. In
  `apps/web/components/task/chat/question-review/question-review-dialog.tsx`,
  use DialogContent's regular announcer and remove the special toast row.
- In `apps/web/hooks/domains/task/use-task-create-attachments.ts` and
  `apps/web/components/task-create-dialog-selectors.tsx`, use inline
  validation beside the attachment controls for rejected files. Reuse the
  localized size, count, and clipboard reasons from
  `apps/web/components/task/chat/use-attachment-file-feedback.ts`.
  In `apps/web/components/task-create-dialog-submit.tsx` and
  `task-create-dialog.tsx`, reuse the form's error pattern for submit errors
  that leave it open. Clear stale feedback on retry or draft change and
  preserve existing error reporting and draft ownership checks.
- Extend `apps/web/components/toast-provider.test.tsx`,
  `apps/web/e2e/tests/task/sidebar-immediate-archive-helpers.ts`, and the two
  `question-image-review.spec.ts` variants. Replace assumptions about visible
  modal toast rows. Review the existing browser tests that scope a toast
  locator to a dialog and update selectors where the behavior under test
  still applies. Keep touch and keyboard assertions on toast controls after
  modal close. In the attachment warning test, assert the localized inline
  reason and verify that the dialog still accepts input. Reuse its paste
  steps in a phone Start Task test.
- Update the existing archive feedback paragraph in
  `docs/public/tasks-and-workflows.md` with the bottom-left position and
  possible modal coverage.

This work order has no dependencies. Archive request coordination and
other toast producer calls continue through their existing APIs. No toast
type or caller can select the modal as its location.

## Acceptance

1. A toast created before or during a shared modal remains in the same page
   stack on desktop and phone. The success notice in the held archive case
   and the explicit-top notices in image review cover both placements.
2. The modal stays operable. The one live region follows the active scope.
   Toast controls remain inert until the last modal closes, when any
   remaining actions become usable again. Toast timers keep running.
3. Start Task shows the existing localized reason within the form when it
   rejects an attachment or the requested save or create fails. The modal
   keeps the user's draft and allows correction or retry.

## ASCII UI preview

See [the full previews](plan.md#ascii-ui-preview).

```text
UI-01 Desktop, Start Task   [Cancel] [Start]
      Page bottom left      Archived 1 task. (below backdrop)
UI-02 Phone, Tasks drawer   [New] above the scrolling task list
      Page bottom left      Archived 1 task. (drawer can cover it)
UI-03 Start Task             Attachment controls
                             Inline reason
                             Prompt
```

## Verification

Write the archive and provider placement assertions first. On the baseline,
the new toast has a modal ancestor. Compare the page offsets after removing
the routing branch. Keep the dialog open until the success is announced.
During review tests, verify controlled focus and the input layer even if a
full-screen review covers the underlying notices. Verify a surviving action
or dismiss control after closing review.

```bash
cd apps
pnpm install --frozen-lockfile
pnpm --filter @kandev/web test components/toast-provider.test.tsx components/task-create-dialog-save-retry.test.tsx components/task-create-dialog-submit.test.tsx components/task-create-dialog-creation-retry.test.tsx components/task-create-dialog-selectors-attachment-lifecycle.test.tsx
pnpm --filter @kandev/web test components/task-create-dialog.test.tsx components/task-create-dialog-form-body.test.tsx components/github/github-connection-dialog.test.tsx
cd web
pnpm run typecheck
pnpm run lint
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-sidebar-immediate-archive.spec.ts tests/task/mobile-create-task-attachment-warning.spec.ts tests/chat/mobile-question-image-review.spec.ts tests/mobile-improve-kandev.spec.ts tests/task/mobile-add-workspace-sources.spec.ts -- --grep 'phone picker shows archive progress|warns when a pasted image|update toasts keep review actions clear|reaches the issue-only task option|drawer attaches sources'
pnpm e2e:run --host --shards 1 --no-build --project chromium tests/task/sidebar-immediate-archive.spec.ts tests/task/create-task-attachment-warning.spec.ts tests/chat/question-image-review.spec.ts tests/task/recent-task-switcher.spec.ts tests/improve-kandev.spec.ts -- --grep 'sidebar shows archive progress|warns when a pasted image|update toasts keep review actions clear|keeps page toast controls|retries a failed bootstrap'
cd ../..
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
```

## Review follow-up

Use the existing submit reporter for repository preflight and native retry
failures. Keep creation receipts uncertain when an earlier request still
has an unknown outcome. The mobile agent options test checks that page toast
controls return after the drawer closes.

```bash
cd apps
pnpm --filter @kandev/web test components/toast-provider.test.tsx components/task-create-dialog-fresh-branch-consent.test.tsx components/task-create-dialog-creation-retry.test.tsx components/task-create-dialog-submit.test.tsx components/task-create-dialog-save-retry.test.tsx
cd web
pnpm run typecheck
pnpm run lint
pnpm run build:e2e
pnpm e2e:run --host --shards 1 --no-build --project mobile-chrome tests/task/mobile-sidebar-immediate-archive.spec.ts tests/task/mobile-create-task-attachment-warning.spec.ts tests/chat/mobile-question-image-review.spec.ts tests/settings/mobile-agent-page-options.spec.ts -- --grep 'phone picker shows archive progress|warns when a pasted image|update toasts keep review actions clear|opens the inset drawer'
pnpm e2e:run --host --shards 1 --no-build --project chromium tests/task/sidebar-immediate-archive.spec.ts tests/task/create-task-attachment-warning.spec.ts tests/chat/question-image-review.spec.ts -- --grep 'sidebar shows archive progress|warns when a pasted image|update toasts keep review actions clear'
```

## Results

- The baseline failed both new provider placement assertions and the inline
  save-error assertion for the expected reasons.
- All 149 focused unit tests, five desktop browser tests, and five phone
  browser tests passed. Type checking and web lint passed.
- The specification catalog and lint passed. The public documentation
  validator passed all 63 tests and validated 59 pages.
- The managed browser runs used the installed Nix Playwright libraries.
  The runner shut down the isolated backends after each project.
- The review regressions failed before the follow-up. After the fix,
  97 focused unit tests, three desktop cases, and four phone cases passed.
  The phone coverage included Agent options. Type checking and web lint passed.

- The attachment-removal regression failed before clearing stale validation.
  After the fix, all four attachment lifecycle tests passed. Type checking,
  two desktop cases, and three phone cases also passed.
- CI on the original PR commit found two browser assertions that still
  expected toast feedback. The updated provider and runner rejection cases
  passed and checked that each error stays visible in the open form.

```bash
cd apps/web
pnpm e2e:run --host --shards 1 --no-build --project chromium tests/task/plugin-repository-task-create.spec.ts tests/task/runner-switch.spec.ts -- --grep 'keeps the form open when the provider becomes inactive|a switch rejected after the dialog opened'
```

The later review added a held-save test, a page query for duplicate attachment
warnings, and actual Tab navigation to Dismiss after closing the dialog.
The held-save test failed on the previous code. The revised tests passed,
including 84 focused unit tests, six desktop cases, and four phone cases.
Type checking, web lint, and specification checks passed.

Frontend CI found four older TaskFormInputs assertions that still expected a
toast. They now check inline feedback for count, aggregate size, file size,
and unreadable pasted images. All 52 focused tests passed.

```bash
cd apps
pnpm --filter @kandev/web test components/task-create-dialog-selectors.test.tsx components/task-create-dialog-selectors-attachment-lifecycle.test.tsx components/task-create-dialog-save-retry.test.tsx components/toast-provider.test.tsx
```
