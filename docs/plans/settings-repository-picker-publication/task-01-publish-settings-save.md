---
id: "01-publish-settings-save"
title: "Publish acknowledged repository saves"
status: done
wave: 1
depends_on: []
plan: ./plan.md
requirements:
  - REQ-WORKSPACES-REPOSITORY-SAVE-001
acceptance_criteria:
  - AC-WORKSPACES-REPOSITORY-SAVE-001.5
system_design:
  - ../../specs/workspaces/system-design/local-repositories.md
---

# Task 01: Publish confirmed Settings repository saves to New Task

## Outcome

The same-client task picker offers the newly saved local repository on desktop and phone.

## Inputs

Use the proposed amendment to `docs/specs/workspaces/system-design/local-repositories.md` and the [plan](plan.md). Confirm implementation base against main and check any overlapping change in PR #3656.

## Acceptance

1. A successful local create or edit publishes the canonical record by persisted workspace and repository IDs. Failed metadata writes and unsaved draft cards publish nothing. A script write error keeps its existing retry state and does not erase the accepted metadata.
2. A late list response started before the mutation cannot remove or regress the accepted record. Complete current reads still establish cold inventory, and other workspaces preserve their inventory.
3. In a single page instance, a user can open the warm picker, save a repository in Settings, return through in-app navigation, select the saved row, and enable Start task on desktop and phone without refresh.

## Steps and likely files

1. Extend `apps/web/e2e/tests/settings/repository-add-local-helpers.ts` and its desktop/mobile callers. Warm the task picker before saving. Use SPA links in both directions. Assert the canonical new option and enabled Start task after a valid prompt before the existing reload persistence assertion. Configure the normal mobile project and assert its interactive picker. Prevent the test from warming the picker through a full navigation immediately before saving. Preserve the existing disposable fixture and validate canonical path coverage.
2. Extend `apps/web/app/settings/workspace/workspace-repositories-save.test.tsx` for publication on acknowledged save and failure behavior. Extend `apps/web/lib/state/slices/workspace/workspace-slice.test.ts` and a focused repository hook case for a delayed list and cold-list recovery. Implement the authorized write in `workspace-repositories-client.tsx` with `workspace-repositories-save.ts` if needed. Reuse `upsertRepository` and the existing shared read fencing pattern. Protect complete-list publishers in `use-repositories.ts`, `spa-routes.tsx`, `kanban-route.tsx`, and task-route hydration.
3. Apply the approved amendments and record exact results. Publish the PR after authorized implementation and verification.

## ASCII UI preview

UI-01 matches the [plan](plan.md).

```text
Desktop popover:  [Search repositories]
                  desktop  /.../repos/desktop

Phone picker:     [Search repositories]
                  desktop
                  /.../repos/desktop
```

## Verification

From `apps/web`:

```sh
pnpm exec vitest run app/settings/workspace/workspace-repositories-save.test.tsx app/settings/workspace/workspace-repositories-client.test.tsx lib/state/slices/workspace/workspace-slice.test.ts hooks/domains/workspace/use-repositories.test.ts hooks/journey-metadata-resources.test.ts lib/ssr/session-page-state.test.ts src/spa-routes.workspace.test.tsx src/kanban-route-startup.test.tsx
pnpm run typecheck
CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/settings/repository-add-local.spec.ts
CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --host --project mobile-chrome e2e/tests/settings/mobile-repository-add-local.spec.ts
```

From the repo root:

```sh
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

The isolated browser walkthrough reproduced the stale picker twice. Before the
corresponding fixes, three Settings publication cases, the deferred list
case, and the task hydration cases failed on the missing or stale inventory.

The scoped eight-suite Vitest run passed all 138 tests. Web typecheck,
targeted Oxlint, specification catalog validation, specification lint, and
`git diff --check` passed. One Chromium test and one Pixel 5
`mobile-chrome` test passed. Both tests opened the picker after a same-page
Settings save, selected the canonical row, and reached an enabled Start task
action. Both captured screenshots through the PR asset fixture.

Hosted E2E also exercised the existing Reset context test with a collapsed
composer toolbar. The test now opens More toolbar actions when needed. The
previous test timed out with the toolbar constrained to 280 CSS pixels. The
updated test passed with the constrained toolbar and with the standard layout.
