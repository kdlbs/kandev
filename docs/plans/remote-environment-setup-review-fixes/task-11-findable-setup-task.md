---
id: "11-findable-setup-task"
specification_version: 1
title: "Keep the running setup task easy to find"
status: done
wave: 11
depends_on:
  - "10-round-five-integrated-regression"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.5
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.11
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.12
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 11: Keep the running setup task easy to find

## Summary

Link to the running setup task from the profile section at every stage, from the
task sidebar, from the phone task list and from the board. Update the profile
page in place during a check, and list only reported preparation steps.

## In scope

- A workspace list of active setup tasks with the run visibility rules.
- One shared link component for the sidebar, phone task list and board.
- No executor catalogue invalidation for setup progress.
- Preparation slots without a reported step are left out.

## Out of scope

- Workflow or board card support for setup tasks.
- Listing clean check and agent check tasks.

## Acceptance

- The setup task is one click away while its agent works, its proposal waits
  for review and its clean check runs, on desktop and phone.
- The profile page stays visible and mounted for the whole check.

## Verification

```bash
(cd apps/backend && go test ./internal/environmentsetup ./internal/gateway/websocket)
(cd apps/backend && go test ./internal/task/repository/sqlite -run EnvironmentSetup)
(cd apps/web && pnpm exec vitest run components/task/environment-setup components/settings/environment-setup components/app-sidebar/sections)
(cd apps/web && pnpm e2e:run tests/settings/environment-setup-task-links.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/settings/mobile-environment-setup-task-links.spec.ts)
```

## Files likely touched

- `apps/backend/internal/environmentsetup/setup_tasks.go`
- `apps/backend/internal/environmentsetup/check_preparation.go`
- `apps/backend/internal/gateway/websocket/executor_notifications.go`
- `apps/web/components/task/environment-setup/setup-task-links.tsx`
- `apps/web/components/settings/environment-setup/environment-setup-overview.tsx`

## Dependencies

Task 10.

## Risks

- A member who can read the workspace but not the profile receives no live
  update; the list refreshes when the page returns to the foreground.

## Parallelism

`sequential`
