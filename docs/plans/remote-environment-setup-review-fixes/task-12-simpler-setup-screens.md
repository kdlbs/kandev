---
id: "12-simpler-setup-screens"
specification_version: 1
title: "Simplify the setup screens and keep failed setup tasks"
status: done
wave: 12
depends_on:
  - "11-findable-setup-task"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-SPRITE-RESOURCES-001
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.7
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.10
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.13
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.14
  - AC-EXECUTORS-SPRITE-RESOURCES-001.4
system_design:
  - ../../specs/executors/system-design/environment-setup.md
  - ../../specs/executors/system-design/sprite-resources.md
---

# Task 12: Simplify the setup screens and keep failed setup tasks

## Summary

Reduce the profile section, both setup dialogs, the running check and the
sidebar links to what the user needs. Keep the task of a failed launch so its
conversation can be read. Continue with a warning when the provider creates a
Sprites 1 Sprite for a Sprites 2 profile.

## In scope

- Saved setup summary with scripts and history on request.
- Wider dialogs with selectors and one script tab at a time.
- Profile link on the setup task and task link on a failed launch.
- No empty-conversation message during or after failed preparation.
- Failed launch releases its environment and the next setup deletes its task.
- The failed conversation links to the profile instead of retrying the session.
- Deleting a profile stops its setup and removes its task.

## Out of scope

- Detecting or changing the Sprites version of an organization.
- Keeping the task of a run that failed during a backend restart.

## Acceptance

- A failed setup is explained on the profile and its conversation is one click
  away, on desktop and phone.
- The setup dialogs use the shared selectors and settings control sizes.
- A Sprites 1 result shows a warning and the task starts.

## Verification

```bash
(cd apps/backend && go test ./internal/environmentsetup)
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run Sprite)
(cd apps/web && pnpm exec vitest run components/task/environment-setup components/settings/environment-setup components/task/chat/message-list-shared.test.tsx)
(cd apps/web && pnpm e2e:run tests/settings/environment-setup-launch.spec.ts tests/settings/environment-setup-agent-journey.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/settings/mobile-environment-setup-launch.spec.ts)
```

## Files likely touched

- `apps/backend/internal/environmentsetup/runs.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resources.go`
- `apps/web/components/settings/environment-setup/saved-setup-summary.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx`
- `apps/web/components/settings/environment-setup/setup-script-editor-fields.tsx`
- `apps/web/components/task/environment-setup/setup-panel-notices.tsx`

## Dependencies

Task 11.

## Risks

- A failed setup task stays until the next setup starts or its profile is deleted.

## Parallelism

`sequential`
