---
id: "01-overview-rows"
title: "Open jobs directly from overview rows"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-005.3
  - AC-AGENTS-BACKGROUND-WORK-005.4
  - AC-AGENTS-BACKGROUND-WORK-005.7
  - AC-AGENTS-BACKGROUND-WORK-005.10
system_design:
  - ../../specs/agents/system-design/background-work.md
---

# Task 01 for Background Work overview rows

Change the shared overview, its desktop entry, locale strings, and targeted
tests. The composer summary, provider data, and job controls are outside this
work order. The existing phone overview owns navigation and focus return.

## Files

- `apps/web/components/task/chat/background-work/` for the overview and desktop entry.
- `apps/web/src/locales/*/task.json` for the output notices.
- The two Background Work viewer specs in `apps/web/e2e/tests/task/`.
- `docs/public/tasks-and-workflows.md` for the inspection steps.

## Acceptance

1. The dock tab identifies Background Work on desktop. The phone heading and
   Close control stay visible.
2. The whole row opens details by click, keyboard, or touch. Back returns to
   the row on phones. The row contains its title and status at narrow widths.
3. A job without retained output shows the applicable notice in the list.
   The row remains available for details.

## ASCII UI preview

UI-01 in the [plan](plan.md#ascii-ui-preview) shows the desktop dock tab and
phone Panels entry. The phone includes the fixed heading and Close control.

```text
[Active] [History] [Search jobs]
[Icon] Shell         [Running] >
       Output unavailable
```

## Verification

Install Chromium and its system dependencies if the test host needs them. See
the [E2E prerequisites](../../../apps/web/e2e/README.md#quick-start-for-a-fresh-checkout).

```bash
pnpm --dir apps install --frozen-lockfile
make -C apps/backend build build-e2e-delivery-fixture build-e2e-send-now-fixture e2e-plugin-ui e2e-plugin-package
pnpm --dir apps/web run build:e2e
KANDEV_E2E_WS_ASSERT=1 pnpm --dir apps/web e2e:raw --project=chromium --project=mobile-chrome e2e/tests/task/background-work-viewer.spec.ts e2e/tests/task/mobile-background-work-viewer.spec.ts
pnpm --dir apps/web test components/task/chat/background-work
pnpm --dir apps/web run typecheck
pnpm --dir apps/web run i18n:check
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

- The frozen workspace install, backend build, and E2E fixture builds passed.
  `pnpm --dir apps/web run build:e2e` passed and built the bundle for the
  browser tests and captures.
- All 9 desktop and phone Playwright tests passed. The existing snapshot race
  test encountered a newer snapshot on the first run and passed on rerun.
  The desktop test verifies Tab focus after opening the panel by keyboard.
- All 39 Background Work component tests passed. Web typecheck, localization,
  changed-file lint, and formatting checks passed.
- The specification catalog and linter passed. Both public documentation
  validators and `git diff --check` passed.
- Reviewed fresh desktop and Pixel 5 captures against UI-01.
