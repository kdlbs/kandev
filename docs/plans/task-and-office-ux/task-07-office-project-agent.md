---
id: "07-office-project-agent"
title: "Put project tasks and common agent settings first"
status: done
wave: 3
depends_on:
  - "01-office-task-detail"
plan: "plan.md"
requirements:
  - REQ-OFFICE-SETTINGS-LAYOUT-003
acceptance_criteria:
  - AC-OFFICE-SETTINGS-LAYOUT-003.1
  - AC-OFFICE-SETTINGS-LAYOUT-003.2
  - AC-OFFICE-SETTINGS-LAYOUT-003.3
system_design:
  - ../../specs/office/system-design/settings-layout.md
---

# Task 07 Put project tasks and common agent settings first

## Summary

Lead Office projects with their work. Lead agent configuration with identity and execution.

## In scope

- Move the project task list above repository and executor settings.
- Use the shared settings group and row primitives for agent identity and execution.
- Show effective capability information and link to the existing Permissions route when available.

## Out of scope

- Moving project or agent URLs, changing allowed capabilities, and changes to executor defaults.

## Acceptance

- A project shows and opens its tasks before presenting repository and executor settings.
- Agent identity and execution appear first. Existing permissions remain reachable and authorized.
- On phones, an operator can reach both pages' controls and save an eligible setting.

## ASCII UI preview

See [UI-07 Office project and agent](plan.md#ui-07-office-project-and-agent) and the acceptance IDs above.

```text
Project: Tasks (7) > Repositories > Executor
Agent:   Identity > Execution > Can do [Permissions]
Phone:   Same order in one column
```

## Verification

Run from the repository root with the dependencies in the plan.

```bash
pnpm --dir apps/web exec vitest run 'app/office/agents/[id]/components/agent-configuration-tab.test.tsx'
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/office/project-repository-picker.spec.ts tests/office/agent-subroutes.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project mobile-chrome tests/office/mobile-project-create-dialog.spec.ts tests/office/mobile-agent-execution-profile.spec.ts
```

## Files likely touched

- `apps/web/app/office/projects/[id]/page.tsx`
- `apps/web/app/office/projects/[id]/project-tasks-section.tsx`
- `apps/web/app/office/agents/[id]/components/agent-configuration-tab.tsx`
- `apps/web/e2e/tests/office/project-repository-picker.spec.ts`
- `apps/web/e2e/tests/office/mobile-project-create-dialog.spec.ts`
- `apps/web/e2e/tests/office/mobile-agent-execution-profile.spec.ts`

Update the relevant English and translated labels in the existing locale namespaces.

## Dependencies

[01-office-task-detail](task-01-office-task-detail.md).

## Risks

- Reordering project sections must keep existing repository and executor forms. A permissions link must respect access.

## Parallelism

Sequential in the primary session.

## Inputs

- Read Projects and agents in the system design. Use Office project and agent routes as the test entry points.

## Results

Desktop and phone checks passed for project task order, repository settings, and agent configuration. The agent permissions route remained reachable.
