---
id: "01-show-task-activity"
title: "Show exact-task live activity and review status"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASKS-001
acceptance_criteria:
  - AC-OFFICE-TASKS-001.10
  - AC-OFFICE-TASKS-001.11
  - AC-OFFICE-TASKS-001.12
system_design:
  - ../../specs/office/system-design/tasks-01.md
---

# Show exact-task live activity and review status

- Show Live for a running session on the task itself.
- Show In review for a review task without running work.
- Check initial load and start, wait, and stop transitions in place.

This work affects the list and advanced header. Scheduling and workflow
transitions are outside its scope.

## ASCII UI preview

UI-01: [Office task list](plan.md#ascii-ui-preview), with the same badge on phones
and in the advanced task header.

```text
Idle milestone                                    -
Review task with no running session               In review
Review task with a running session                 Live
```

## Verification

The Office dashboard handler batches the existing summaries for list and search.
The shared execution badge uses the same task activity as the row spinner.
Task details do not receive this summary from `getTask`; they use the task
overview and exact-task session state already available in the client store.
Run the following block from the repository root. The workspace install prepares
frontend dependencies in a fresh worktree.

```sh
(
  cd apps && pnpm install --frozen-lockfile
)
(
  cd apps/backend &&
    go test -trimpath -tags fts5 ./internal/office/dashboard ./internal/task/statussummary
)
(
  cd apps/web &&
    pnpm exec vitest run \
      lib/state/slices/office/selectors.test.ts \
      components/task/simple/OfficeSimplePane.test.tsx \
      app/office/components/execution-indicator.test.tsx \
      'app/office/tasks/[id]/task-advanced-mode.test.tsx'
)
(
  cd apps/web &&
    pnpm exec playwright test \
      e2e/tests/office/task-activity-badges.spec.ts \
      e2e/tests/office/mobile-task-activity-badges.spec.ts \
      --config=e2e/playwright.config.ts \
      --workers=1 --project=chromium --project=mobile-chrome
)
```

## Maintainer fixup verification record (2026-12-02)

- Backend handler and status-summary tests passed:
  `go test -trimpath -tags fts5 ./internal/office/dashboard ./internal/task/statussummary`.
- Focused frontend tests passed: 4 files, 19 tests. The command covered the Office
  selector, simple header, execution indicator, and advanced task mode tests.
- `pnpm --filter @kandev/web typecheck` passed.
- `pnpm run i18n:check` passed. It reported 634 existing orphan catalog entries;
  locale keys were complete and the pseudo locale was in sync.
- `python3 scripts/list-docs.py validate` and
  `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.
- Playwright was not rerun. This fix changes task-summary state and data wiring;
  it does not change layout, touch behavior, or responsive composition. The
  existing phone task-list test checks the status badge on the Office list.
