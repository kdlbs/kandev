---
id: "01-update-office-tasks"
title: "Support scoped Office task updates"
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-OFFICE-TASK-ORGANIZATION-001
acceptance_criteria:
  - AC-OFFICE-TASK-ORGANIZATION-001.1
  - AC-OFFICE-TASK-ORGANIZATION-001.2
  - AC-OFFICE-TASK-ORGANIZATION-001.3
  - AC-OFFICE-TASK-ORGANIZATION-001.4
  - AC-OFFICE-TASK-ORGANIZATION-001.5
system_design:
  - ../../specs/office/system-design/task-organization.md
---

# Rename and reparent Office tasks

Add the three-level permission to the agent editor and check it on each signed task update. Support `--title` and `--parent` individually and together. Reuse the task service's validation and atomic write.

## Verification

From `apps/backend`:

```sh
go test -tags fts5 ./internal/office ./internal/office/shared ./internal/office/runtime ./internal/office/agents ./internal/office/dashboard
go test -tags fts5 ./internal/office/repository/sqlite ./internal/task/repository/sqlite ./cmd/agentctl -run 'TaskUpdate|TaskEdit|EditableOfficeTask|OfficeTaskUpdate'
```

With a freshly built backend and agentctl in `apps/backend/bin`, run the focused browser spec (`apps/web/e2e/tests/office/task-update-permission.spec.ts`) from `apps/web`. On Windows, set `KANDEV_E2E_BIN` to the absolute path of the built backend executable.

```sh
pnpm run build:e2e
pnpm exec playwright test tests/office/task-update-permission.spec.ts --config=e2e/playwright.config.ts --project=chromium --workers=1
```

The five Go package suites and the focused repository and CLI tests passed on Windows. Both Chromium cases passed. They cover permission changes on an existing token, persistence after reload, and the task tree after a CLI move, a rejected move and a detach. The full cross-browser suite was outside this local run.
