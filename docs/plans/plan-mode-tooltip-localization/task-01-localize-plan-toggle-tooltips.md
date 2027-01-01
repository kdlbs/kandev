---
id: "01-localize-plan-toggle-tooltips"
title: "Localize the plan toggle tooltips"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-I18N-001
acceptance_criteria:
  - AC-PLATFORM-I18N-001.1
  - AC-PLATFORM-I18N-001.3
system_design:
  - ../../specs/platform/system-design/i18n.md
---

# Task 01: Localize the Plan Toggle Tooltips

## Scope

Translate the shared composer button's plan-mode and plan-layout tooltips
through i18next. Keep the existing binding, layout, and agent capability
detection. Agent behavior and public docs are outside this change.

## Acceptance

- In Portuguese, the tooltip describes either collaborating on a plan or
  viewing and editing the plan, according to the agent's MCP capability.
- Both messages display the configured shortcut.
- All shipped catalogs contain the two keys, and pseudo is in generated sync.

## ASCII UI preview

UI-01: Hover the existing plan toggle in the desktop task composer. See the
[plan](plan.md#ascii-ui-preview) for the corresponding before state.

~~~text
[Plan toggle] -> Portuguese tooltip (Shift+Tab)
~~~

The available mode determines the tooltip text. The mobile toolbar keeps its
existing placement and touch interaction.

## Verification

~~~bash
pnpm --dir apps install --frozen-lockfile
cd apps/web
pnpm run i18n:check
pnpm exec vitest run components/task/chat/chat-input-area.test.tsx components/task/chat/chat-input-body.test.tsx
pnpm exec playwright test e2e/tests/task/plan-toolbar-implement.spec.ts --grep "localizes the composer"
~~~

The focused Playwright case needs the repository's E2E build prerequisites.
For the browser demo, select Portuguese and hover the plan toggle. Repeat
with a demo agent fixture whose MCP capability is disabled.

## Files and dependencies

- `apps/web/components/task/chat/chat-input-toolbar-primitives.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/plan-toolbar-implement.spec.ts`

This work uses the existing task namespace and shortcut formatter.

## Results

The catalog checks and 59 composer unit tests passed. Chromium showed
Portuguese with the same shortcut in both capability states. The focused
Playwright test could not start locally because the built backend was absent.
