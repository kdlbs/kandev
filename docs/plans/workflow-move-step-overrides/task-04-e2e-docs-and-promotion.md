---
id: "04-e2e-docs-and-promotion"
title: "E2E coverage, public docs, and spec promotion"
status: done
wave: 4
depends_on:
  - "03-step-settings-form"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
acceptance_criteria:
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1
  - AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5
system_design:
  - ../../specs/tasks/system-design/workflow-move-step-overrides.md
---

# Task 04: E2E coverage, public docs, and spec promotion

## Summary

Prove the user flow end to end on desktop and mobile, document the new options,
and promote the specs once the implementation matches them.

## Scope

- Desktop scenario in `workflow-step-settings-move.spec.ts`. Open a target's
  options, expand **Step settings**, choose a different profile and model, and
  submit. Through backend polling, assert that the task entered the step on the
  new profile's session, that the session's model is the override, and that
  the workflow step definition did not change.
- Mobile scenario in `mobile-workflow-step-settings-move.spec.ts`. Open the
  same options through the Drawer, set Start agent to Off, and submit. Assert
  that no turn starts and that there is no horizontal overflow.
- Update `docs/public/tasks-and-workflows.md` (one-time step settings) and
  `docs/public/websocket-api.md` (the `entry_options` fields). In
  `docs/public/agent-communication.md`, note that `move_task_kandev` rejects
  them.
- Once every work order is done and the code matches, set the requirements to
  `active`, the system design to `current`, the ADR to `accepted`, and the
  plan to `implemented`.

## Exclusions

- Re-running the earlier move-overrides browser suite beyond the touched specs.

## Implementation acceptance

1. Both scenarios pass with retries disabled, or the environment gate is
   recorded with evidence, and the work order stays `in_progress`.
2. The public docs validator passes.

## Verification

```bash
cd apps/web && pnpm e2e:run -- e2e/tests/workflow/workflow-step-settings-move.spec.ts --retries=0
cd apps/web && pnpm e2e:run -- e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts --project mobile-chrome --retries=0
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

- `apps/web/e2e/tests/workflow/workflow-step-settings-move.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-step-settings-move.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-step-settings-move-helpers.ts`
- `docs/public/tasks-and-workflows.md`, `websocket-api.md`, and
  `agent-communication.md`
- The spec, ADR, and plan frontmatter

## Risks

- A second agent profile in E2E needs the mock agent seeded with two profiles.
  Reuse the existing workflow fixtures where possible.

## Results

Legacy order with unknown evidence. Implemented in 11f9a190bf and 9aa00c3d26. Desktop and mobile E2E specs, public docs, and spec promotion landed.
The work order's verification commands passed when it was committed.
