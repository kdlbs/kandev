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
