---
id: 03-repository-rejection-ui
title: Explain safe repository transfer refusals
status: done
wave: 3
depends_on:
  - 02-repository-write-fence
plan: plan.md
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-001
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-005
acceptance_criteria:
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.9
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.2
  - AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.3
system_design:
  - ../../specs/tasks/system-design/cross-workspace-task-transfer.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-repository-bindings.md
  - ../../specs/tasks/system-design/cross-workspace-task-transfer-web-recovery.md
---

# Task 03: Explain safe repository transfer refusals

## Summary

Show safe, actionable repository conflict reasons in the existing workspace-move
form. Desktop and phone use the same domain state and result-check rules.

## In scope

- Localize missing/ambiguous mapping, busy/unverified activity, and unsupported
  repository context. Reuse the existing cleanup notice and operation state.
- Extend the existing transfer browser tests and update transfer eligibility in
  `docs/public/tasks-and-workflows.md` and `docs/public/automation-and-mcp.md`
  with the implementation, not before.

## Out of scope

New layout, recovery buttons, Office/reset/launch UI, or new API endpoints.

## Acceptance

1. Desktop and phone show the specific next action without paths or credentials.
   On a recorded, lost-response conflict, a retryable result leaves the same
   check and key intact. A terminal result follows the existing rejection rule.
2. The real move form rejects unsafe repository context on both surfaces and
   leaves the task in its source after reload. The desktop positive case moves
   unmaterialized attachments with the same task and destination registration.
   Work order 02 owns checkout, resumed conversation and broker verification.

## ASCII UI preview

[Full preview and action behavior](plan.md#ascii-ui-preview).

**UI-01: Existing workspace-move form, repository work still active**

```text
Desktop dialog                 Phone inset drawer (task menu)
+--------------------------+   +--------------------------+
| Existing destination    |   | Existing destination    | scroll body
| Stop sessions and wait   |   | Stop sessions and wait   |
| for pending work.        |   | for pending work.        |
| Existing action footer   |   +--------------------------+
+--------------------------+   | Existing action footer   | fixed, safe area
                               +--------------------------+
```

Illustrative localized alert. The existing destination controls, dismissal,
focus and operation-specific footer actions stay in place. The existing move
drawer is the phone exemplar: visible task actions, one scrolling body, and
no desktop geometry changes. Covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.2/.3.

## Verification

For a fresh workspace run `(cd apps && pnpm install --frozen-lockfile)` first.
Run from the repo root on verified cache-backed scratch/build paths:

```sh
(cd apps/web && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run test lib/kanban/task-workspace-move-operation.test.ts)
(cd apps/web && pnpm e2e:run --host --project chromium --retries=0 tests/kanban/task-workspace-move.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome --retries=0 tests/kanban/mobile-task-workspace-move.spec.ts)
node scripts/validate-public-docs.mjs
```

Use `--no-build` only after a green desktop build of the same tree. Verify
the alert and unchanged drawer/footer in the actual desktop and phone surfaces.

## Files likely touched

- `apps/web/components/task/task-workspace-move-form-sections.tsx`, locale
  `task.json` files, `lib/kanban/task-workspace-move-operation.ts` and its test.
- `apps/web/e2e/tests/kanban/{task,mobile-task}-workspace-move.spec.ts`
  and `apps/web/e2e/helpers/workspace-move.ts` as needed.
- Public tasks/workflows and automation/MCP transfer documentation.

## Dependencies and risks

After 02. An ordinary conflict is not proof that an earlier uncertain
operation failed. Keep the existing desktop dialog and phone drawer semantics.

## Results

Implemented on `feature/implement-repository-oax`, on upstream main `472190ae32`.

- The form names the next action for all three repository codes in every
  supported locale. A retryable code on a result check keeps the same check and
  key, and shows the reason below the check notice. The form notice now says
  that a running task can move only without repositories.
- Two existing running-task browser tests now use repository-free tasks, which
  is the only running shape that can still move.
- Transfer eligibility is updated in both public documents.

Verification:

- `i18n:check`, the i18n ratchet, web typecheck and Oxlint on the changed files
  passed, as did `validate-public-docs` (62 pages). The operation unit test
  passed 12 of 12.
- Desktop Chromium passed 9 of 9 without retries. `mobile-chrome` passed 6 of 6
  before the final rebase and 5 of 6 after it; the failure is the upstream
  defect below.
  The busy alert, the mapping check and the unchanged drawer and dialog footers
  were inspected in the captures.
- Known upstream defect, not changed here: on a phone, an open workflow list
  closes by itself when the step list finishes loading. This fails the unchanged
  catalog-retry test in some runs. With a delayed steps response it failed 4 of
  22 runs on this branch and 3 of 20 with the upstream form, with the same
  event order: the tap opened the list and it closed about 20 to 50 ms later.
