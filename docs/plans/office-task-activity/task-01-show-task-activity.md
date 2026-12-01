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

```sh
# apps/backend
go test -tags fts5 ./internal/office/dashboard ./internal/task/statussummary

# apps/web, with the E2E harness built
pnpm exec vitest run app/office/components/execution-indicator.test.tsx "app/office/tasks/[id]/task-advanced-mode.test.tsx"
pnpm exec playwright test task-activity-badges.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=chromium --project=mobile-chrome
```

Go tests, five Vitest cases, and two browser cases passed on Windows. The
full make test-e2e suite was not run.
