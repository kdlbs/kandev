---
id: "01-link-failed-runs"
title: "Open failed runs from the Office sidebar"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-RUNTIME-001
acceptance_criteria:
  - AC-OFFICE-RUNTIME-001.12
system_design:
  - ../../specs/office/system-design/runtime-01.md
---

# Open failed runs from the Office sidebar

## Scope and acceptance

- One unresolved error links directly to the failed run and its error message.
- Multiple unresolved errors open a menu with a link for each run. Choosing an
  item opens that run and displays its error message.
- The change is limited to navigation. Retry, dismissal, and pause remain
  controlled by the existing Office actions.

## ASCII UI preview

UI-01: [Office desktop agent row](plan.md#ascii-ui-preview)

```text
[1 error]  -> Failed run
[2 errors] -> Pick a run by error summary and short ID
```

## Files and verification

- `apps/web/components/app-sidebar/sections/agents-section.tsx`
- `apps/web/e2e/tests/office/agent-error-handling.spec.ts`
- `docs/public/office-agents.md`

Run the focused Chromium spec from `apps/web` against the E2E build.

```sh
pnpm exec playwright test tests/office/agent-error-handling.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=chromium
```

All four scenarios passed. The browser test checked both menu targets and
opened the older run to verify its error message and the unchanged badge count.
