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

## Scope and acceptance

- Both surfaces show Live from actual activity scoped to the task. An idle
  parent stays quiet when an agent works on a child.
- An inactive Review task shows the localized In review badge. Live occupies
  the badge position while a reviewer or developer is running on that task.
- The badge appears for an already running session after a cold load and
  follows start, wait, and stop transitions. The phone retains readable text.

The task workflow, board, agent sidebar, and scheduling/Routine behavior are
outside this work order.

## ASCII UI preview

UI-01: Office Tasks list and advanced task header

Before, the list could report activity from workflow status alone:

```text
KAN-9   Project Lead - WildStar           Live
KAN-29  Package and playtest both jobs    Ready
```

Proposed examples with no active sessions:

```text
KAN-9   Project Lead - WildStar
KAN-29  Package and playtest both jobs    In review
```

When a session starts on KAN-29:

```text
KAN-9   Project Lead - WildStar
KAN-29  Package and playtest both jobs    Live
```

The phone uses the same inline status treatment with a shorter visible title.
The same badge appears in the advanced header. This view covers
AC-OFFICE-TASKS-001.10 through AC-OFFICE-TASKS-001.12.

See [the plan](plan.md#ascii-ui-preview) for the combined view.

## Files and verification

- Seed running evidence in the existing Office task-list response in
  `apps/backend/internal/office/dashboard/handler.go` using the task summary
  reader and the existing DTO.
- Consume the revision-aware overview and session state in
  `apps/web/app/office/tasks/task-row.tsx` and
  `apps/web/app/office/tasks/[id]/task-advanced-mode.tsx`.
- Update `apps/web/app/office/components/execution-indicator.tsx` and the
  existing focused tests. Seed sessions through the Office test harness to
  prove list activity before navigation and over the existing WebSocket.
- Add a rendered check covering the phone list route.

Run these from the stated directories after implementation.

```sh
# apps/backend
go test -tags fts5 ./internal/office/dashboard ./internal/task/statussummary

# apps/web
pnpm exec vitest run app/office/components/execution-indicator.test.tsx "app/office/tasks/[id]/task-advanced-mode.test.tsx"

# Repository root, full E2E build and suite
make test-e2e
```

Targeted browser specs from `apps/web` with the harness built:

```sh
pnpm exec playwright test tests/office/task-activity-badges.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=chromium
pnpm exec playwright test tests/office/mobile-task-activity-badges.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=mobile-chrome
```

## Results

The dashboard and task summary Go packages passed. All five focused Vitest
tests passed. The desktop and phone Playwright cases passed on the native
Windows backend and fresh test bundle. The full make test-e2e suite was not run.
