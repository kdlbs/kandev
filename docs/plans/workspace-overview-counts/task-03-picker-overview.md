---
id: "03-picker-overview"
title: "Show Workspace overview from the workspace picker"
status: done
wave: 3
depends_on:
  - "01-task-owned-counts"
  - "02-split-control-ui"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.5
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Task 03: Show Workspace overview from the workspace picker

## Summary

Deliver UI-02 from the [plan](plan.md#ascii-ui-preview) in #5682, the first
version agreed in [#5683](https://github.com/kdlbs/kandev/issues/5683#issuecomment-7390165726).
The page reads the merged count route from #4628 and the waiting-task read from
#5636. It adds no backend route.

## Scope

- Add a **Workspace overview** entry to the existing desktop and phone workspace picker. Show it when Integrated Control is on and the account can access at least two workspaces.
- Read `GET /api/v1/workspaces/overview/counts` once per refresh. Show one row per workspace and label each count as tasks waiting for input.
- For each ready row, read up to five tasks needing attention from `GET /api/v1/workspaces/:id/overview/tasks?filter=waiting&limit=5` with a fixed concurrency of four. Show a loading state while the read is pending, then show the recorded reason and a direct task link.
- Mark the total **Partial** when a count row is unavailable or a task read fails. Show **Unknown** when no count is available.
- Link the total to the Needs-you Inbox only when `features.needsYouInbox` is on. Otherwise show it as plain text, because the inbox route is unavailable.

## Acceptance

1. The picker entry opens `/control/workspace-overview` on desktop and phone, and is absent when Integrated Control is off.
2. One count request feeds each refresh. The input-wait count label stays distinct from the broader attention-task list. Rows, reasons, and task links match the reads.
3. A failed task read keeps the other rows and marks the total Partial.
4. With Needs-you Inbox off, the total is not a link.

## Verification

```bash
(cd apps/web && pnpm exec vitest run components/integrated-control/workspace-overview.test.tsx hooks/domains/coordinator/use-workspace-overview.test.tsx)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/coordinator/integrated-control.spec.ts -- --retries=0)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0)
```

## Verification results

- `pnpm exec vitest run hooks/domains/coordinator/use-workspace-overview.test.tsx components/integrated-control/workspace-overview.test.tsx` passed (9 tests).
- The hook tests cover an account change with a late task response and workspace deletion. The component test covers a blocked task while the input-wait count is zero and the task read is loading.
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/coordinator/integrated-control.spec.ts --grep 'Workspace overview opens from the picker'` passed (1 test).
- `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts --grep 'Workspace overview opens from the picker'` passed (1 test).
- `pnpm --filter @kandev/web i18n:check` passed after adding the French workspace overview strings.
- `pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/plugins/mobile-file-viewer.spec.ts e2e/tests/task/mobile-list-preview-conformance.spec.ts --retries=0` passed (4 tests). The file-viewer flow now removes its installed fixture plugin, so the following test can install the same package.

## Likely files

- `apps/web/components/app-sidebar/app-sidebar-workspace-picker.tsx`
- `apps/web/components/integrated-control/workspace-overview.tsx`
- `apps/web/hooks/domains/coordinator/use-workspace-overview.ts`
- `apps/web/lib/api/domains/workspace-overview-api.ts`
- `apps/web/e2e/tests/coordinator/integrated-control-helpers.ts`

## Dependencies and risks

Tasks 01 and 02 supply the count route. #5636 supplies the waiting-task read.
Both are merged on `main`.
