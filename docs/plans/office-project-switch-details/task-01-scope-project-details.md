---
id: "01-scope-project-details"
title: "Scope editable project details to the selected project"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-OVERVIEW-001
acceptance_criteria:
  - AC-OFFICE-OVERVIEW-001.7
system_design:
  - ../../specs/office/system-design/overview-01.md
---

# Scope editable project details to the selected project

- In `apps/web/app/office/projects/[id]/page.tsx`, use a fetched project only
  when it matches the route and active workspace. Key the details by project
  identity so local form state resets on navigation.
- In `apps/web/e2e/tests/office/project-details-switch.spec.ts`, seed two
  projects, edit the first, switch through the sidebar, and check the URL,
  breadcrumb, fields and Save action. Returning to the first project restores
  its saved values.
- The existing layout, fields and save action stay in place. The fix requires
  no public documentation update.

- In `apps/web/app/office/projects/[id]/project-header.tsx`, use the current
  project values for untouched fields and keep local edits per field. A save
  finishing after a sidebar round trip updates untouched fields without
  dropping newer edits.
- Keep pending project saves in the workspace-scoped Office store so a new
  form stays disabled until the earlier request settles. Apply a successful
  response to the detail-page fallback when the project is absent from the
  workspace list.
- Extend `apps/web/e2e/tests/office/project-details-switch.spec.ts` to cover
  the detail-page fallback and the shared save state after a route change.

## Verification

From the repository root, use the repository's Node and pnpm versions. Install
dependencies with `pnpm -C apps install --frozen-lockfile` for a fresh checkout.

```sh
pnpm -C apps/web e2e:run --host --project chromium -- tests/office/project-details-switch.spec.ts
pnpm -C apps/web run typecheck
pnpm -C apps/web run lint
python scripts/list-docs.py validate
python scripts/lint-spec-files.py --all
git diff --check
```

The managed command builds and starts the test backend. For the focused run on
Windows, use an existing local Kandev test binary with its accompanying
`agentctl.exe` and `mock-agent.exe` on PATH, plus Playwright Chromium installed
via `pnpm -C apps/web exec playwright install chromium`.

1. Set `KANDEV_E2E_BIN` to the local test `kandev.exe`. Build the current web
   assets with `pnpm -C apps/web run build:e2e`.
2. Create temporary `apps/web/e2e/playwright.project-switch.local.ts` with
   `import config from "./playwright.config"; export default { ...config, globalSetup: undefined };`.
   This skips preflight checks for artifacts used by unrelated suites.
3. For the local Windows run, temporarily change the backend spawn option in
   `apps/web/e2e/fixtures/backend.ts` from `detached: true` to `detached: false`
   so the test backend reaches readiness. Restore it and remove the temporary
   config after the run. The normal worker fixture still provisions an isolated
   database.
4. Run from the repository root:

   ```sh
   pnpm -C apps/web exec playwright test -c e2e/playwright.project-switch.local.ts --project=chromium project-details-switch.spec.ts
   ```

The original switch test reproduced stale project fields on the baseline. The
deferred PATCH tests exercise a return to the original project with and without
a new local edit. The follow-up description-only save verifies that the request
includes only the changed field.

On the original PR revision, both deferred PATCH tests failed because the
remounted name stayed stale. With the fix, all three Chromium cases passed in
the focused Windows run. The web build, type check, web lint, documentation
index validation and PR documentation coverage check also passed.

## Maintainer fix follow-up

The focused unit test checks that pending saves are isolated by workspace and
project and that a second save cannot acquire the same project lock.
The Chromium cases cover a successful detail-page save when the workspace list
does not contain the project. They also cover the pending save lock after a
route change.

The focused store test passed with 10 tests. The web typecheck, lint, and
`git diff --check` passed. Two local Chromium attempts stopped before browser
tests. The first backend build ran out of `/tmp` space. The second failed
during linking while another process ran `go clean -cache`.

The GitHub E2E run caught an assertion mismatch. While a save is pending, the
button label is `Saving...`, not `Save`. The spec now checks the pending label
and disabled state. The corrected test passed in the full E2E workflow at
commit `61d3b23979b5f121f6f78fbd665728f57cb70538` ([run 47707668473](https://github.com/kdlbs/kandev/actions/runs/47707668473)).
Across the completed workflow snapshot, 62 checks passed, 25 were skipped, and
none failed.

From the repository root, run these checks:

```sh
pnpm --dir apps --filter @kandev/web test -- --run lib/state/slices/office/office-projects.test.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium e2e/tests/office/project-details-switch.spec.ts
pnpm --dir apps --filter @kandev/web run typecheck
pnpm --dir apps --filter @kandev/web run lint
git diff --check
```
