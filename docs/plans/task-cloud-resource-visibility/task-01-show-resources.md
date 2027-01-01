---
id: "01-show-resources"
specification_version: 1
title: "Show resources in the task cloud"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-METRICS-001
acceptance_criteria:
  - AC-PLATFORM-REMOTE-METRICS-001.1
  - AC-PLATFORM-REMOTE-METRICS-001.4
system_design:
  - ../../specs/platform/system-design/remote-session-metrics.md
---

# Task 01: Show resources in the task cloud

## Summary

Remote tasks always show the Resource use section. When collection is off, it
says so and links to the setting.

## In scope

- `RemoteResourceMetrics`, its copy, its tests, and public documentation.

## Out of scope

- Changes to the status bar item, metrics settings, or backend sampling.

## Acceptance

- Readings and specifications show with status bar metrics off.
- With collection off, the section shows a notice and a **Turn on** link that
  opens the resource metrics setting.
- Host tasks show no section and start no subscription from it.

## Scenarios

Each scenario names its acceptance criterion, setup, action, observable effect and check.

```json
{"version":1,"inputs":["apps/web/components/task/remote-resource-metrics.tsx","apps/web/components/task/remote-resource-metrics.test.tsx","apps/web/components/settings/system-metrics-settings-rows.tsx","apps/web/components/settings/system-metrics-settings-card.test.tsx","apps/web/e2e/tests/task/remote-metrics-collection-off-flow.ts","apps/web/e2e/tests/task/remote-metrics-collection-off.spec.ts","apps/web/e2e/tests/task/mobile-remote-metrics-collection-off.spec.ts","apps/web/src/locales/en/system.json"],"scenarios":[{"id":"desktop-readings-status-off","ac":["AC-PLATFORM-REMOTE-METRICS-001.1"],"owner":"01-show-resources","setup":"remote task with status bar metrics off and collection on","action":"open the task cloud on desktop","expected":"Resource use shows the remote CPU, memory and disk readings","check":"vitest components/task/remote-resource-metrics.test.tsx and chromium tests/task/remote-metrics-collection-off.spec.ts","surfaces":["desktop"]},{"id":"phone-readings-status-off","ac":["AC-PLATFORM-REMOTE-METRICS-001.1"],"owner":"01-show-resources","setup":"remote task with status bar metrics off and collection on","action":"open the task cloud on a phone","expected":"Resource use shows the remote readings in the phone sheet","check":"mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts","surfaces":["phone"]},{"id":"desktop-collection-off-notice","ac":["AC-PLATFORM-REMOTE-METRICS-001.4"],"owner":"01-show-resources","setup":"remote task with remote collection off","action":"open the task cloud on desktop","expected":"the section says collection is off and links to the setting instead of placeholder readings","check":"vitest components/task/remote-resource-metrics.test.tsx and chromium tests/task/remote-metrics-collection-off.spec.ts","surfaces":["desktop"]},{"id":"phone-collection-off-notice","ac":["AC-PLATFORM-REMOTE-METRICS-001.4"],"owner":"01-show-resources","setup":"remote task with remote collection off","action":"open the task cloud on a phone","expected":"the phone sheet shows the notice and a Turn on link of at least 44px","check":"mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts","surfaces":["phone"]},{"id":"turn-on-focuses-collection-switch","ac":["AC-PLATFORM-REMOTE-METRICS-001.4"],"owner":"01-show-resources","setup":"settings card with collection off","action":"reveal the resource metrics setting target","expected":"keyboard focus lands on the collection switch, not the status bar switch","check":"vitest components/settings/system-metrics-settings-card.test.tsx -t focuses the collection switch","surfaces":[]}]}
```

## Verification

Run from `apps/web`:

```bash
npx vitest run components/task/remote-resource-metrics.test.tsx components/task/executor-settings-button.test.tsx
e2e/scripts/run-raw-e2e.sh --project=chromium tests/task/remote-metrics-collection-off.spec.ts tests/task/remote-03-metrics.spec.ts
e2e/scripts/run-raw-e2e.sh --project=mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts tests/task/mobile-remote-03-metrics.spec.ts
pnpm run lint && pnpm run typecheck && pnpm run i18n:check
```

## Results

- 21 unit tests passed.
- 2 desktop and 2 phone browser tests passed.
- Lint, typecheck and translation checks passed.
- The browser tests use controlled samples. No live remote executor was used.
- Review fix: the Turn on link now focuses the collection switch. A unit test
  in `system-metrics-settings-card.test.tsx` covers it and fails without the fix.
