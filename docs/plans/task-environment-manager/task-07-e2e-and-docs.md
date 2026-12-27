---
id: "07-e2e-and-docs"
title: "E2E and public docs"
status: done
wave: 5
depends_on:
  - "05-secret-and-binding-editing"
  - "06-env-file-editing-and-promotion"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-001
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
  - REQ-WORKSPACES-TASK-ENV-MANAGER-006
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-001.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-006.1
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 07: E2E and public docs

## Summary

Prove the user flows in Playwright on desktop and phone, and document the
panel in the public docs.

## In scope

- Desktop spec: open panel, add a binding to a new Workspace secret, see the
  apply notice; edit a worktree `.env` value; promote an entry and verify the
  binding and the removed line.
- Phone spec: open from Panels, edit a binding in the sheet, no horizontal
  overflow.
- `docs/public/executors.md` "Repository environment secrets": add a task
  Environment panel section via `/docs-maintainer`.
- Promote the requirement to `active`, the system design to `current`, and
  the plan to `implemented` after all work orders pass.

## Out of scope

New behavior.

## Acceptance

1. Both specs pass against the production build.
2. Public docs describe sources, impact labels, the reset requirement, and
   promotion.

## Verification

```bash
cd apps/web && pnpm e2e:run tests/task/task-environment-panel.spec.ts
cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Likely files

- `apps/web/e2e/tests/task/task-environment-panel.spec.ts`
- `apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts`
- `apps/web/e2e/tests/task/task-environment-panel-helpers.ts`
- `apps/web/e2e/helpers/api-client.ts`
- `docs/public/executors.md`

## Risks

E2E seeding needs a repository with a gitignored `.env`; reuse existing
repository seeding helpers.

## Results

- `tests/task/task-environment-panel.spec.ts` (chromium, 1 test, passed):
  checks group order and masked values, binds a Workspace secret and sees the
  apply notice, edits a worktree `.env` value on disk, promotes an entry
  (binding created, line removed), and confirms the binding after reload.
- `tests/task/mobile-task-environment-panel.spec.ts` (mobile-chrome, 1 test,
  passed): opens the panel from **Panels**, adds a binding in the bottom
  sheet with the save action in view, and checks for no horizontal overflow.
- Both specs restore the seeded repository bindings, delete created secrets,
  and remove the `.env` in `finally`. No `api-client.ts` change was needed.
- The panel shipped before these specs, so they passed on the first run and
  were not a RED gate. Unit tests from tasks 01 to 06 cover the failure paths.
- Public docs: "Manage the environment from a task" under
  "Repository environment secrets" in `docs/public/executors.md`.
