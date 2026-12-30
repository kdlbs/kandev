---
id: "10-display-preview"
specification_version: 1
title: "Preview and choose the display"
status: done
wave: 2
depends_on: ["09-host-trend"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-003
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-003.5
  - AC-PLATFORM-RESOURCES-003.6
  - AC-PLATFORM-RESOURCES-003.7
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 10: Preview and choose the display

## Summary

Let a user see the meters while choosing them, pick icons or labels and pick how session details open.

## In scope

indicator, rings and session_details_trigger preferences with migration from simplified; preview built from the live presentational components; settings controls; hover opening of the session popover; all locales.

## Out of scope

Changing sampling settings, per metric icon choice.

## Acceptance

- The preview matches the live surfaces for every combination without saving.
- Stored simplified users keep the same look.
- Hover mode opens after 300 ms and requests details only once open; touch keeps the drawer.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/service/service.go",
    "apps/web/components/settings/system-metrics-settings-card.tsx",
    "apps/web/components/system-metrics/session-resources.tsx",
    "apps/web/components/system-metrics/usage-graphics.tsx"
  ],
  "scenarios": [
    {
      "id": "preview",
      "ac": [
        "AC-PLATFORM-RESOURCES-003.5",
        "AC-PLATFORM-RESOURCES-003.7"
      ],
      "setup": "Each indicator with rings on and off",
      "action": "Change controls without saving, then save and reload",
      "expected": "Preview and live surfaces match; nothing is stored before save",
      "check": "system-metrics-settings-card.test.tsx and resource-metrics-display.spec.ts",
      "surfaces": [
        "desktop/settings",
        "phone/settings"
      ],
      "owner": "10-display-preview"
    },
    {
      "id": "trigger",
      "ac": [
        "AC-PLATFORM-RESOURCES-003.6"
      ],
      "setup": "Click and hover modes",
      "action": "Pass over, rest on, click and focus the meters",
      "expected": "Passing over does nothing; both modes open by keyboard",
      "check": "session-resources.test.tsx open trigger",
      "surfaces": [
        "desktop/composer",
        "phone/composer"
      ],
      "owner": "10-display-preview"
    }
  ]
}
```

## Verification

A separate preview markup would drift from the real meters. Use each setup and action above. Record actual observations and the exact command per scenario.

```bash
(cd apps/web && pnpm exec vitest run components/system-metrics components/settings)
(cd apps/backend && go test ./internal/user/...)
```

## Files likely touched

- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/service/service.go`
- `apps/web/components/settings/system-metrics-settings-card.tsx`
- `apps/web/components/system-metrics/session-resources.tsx`
- `apps/web/components/system-metrics/usage-graphics.tsx`

## Dependencies

09-host-trend

## Risks

A separate preview markup would drift from the real meters.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [history decision](../../decisions/2026-12-30-resource-history-cache.md).

## Results

2026-12-30: Added `indicator` (labels, icons, none), `rings` and `session_details_trigger` (click, hover) to the persisted display preferences, API patch shape, boot state, SSR parser, Appearance draft/save patch and validation. Legacy `simplified: true` resolves to icons with rings off and keeps the host marker hidden; the collect-all display row is left to order 11. Added a preview row built from the shared session meter/details and machine metrics components with fixed sample data and no subscription. Session details open after 300 ms hover (and still on click or keyboard) when configured, while touch keeps the drawer. Added new settings copy in all locales.

Verified:
- `go test -trimpath ./internal/user/... -count=1` and `go test -trimpath ./internal/backendapp -run TestMapUserSettingsStateIncludesSystemMetricsDisplayPreference -count=1` passed.
- `pnpm exec vitest run components/system-metrics components/settings` passed (382 files, 2874 tests), including new preview, indicator/ring/trigger and migration coverage.
- `pnpm exec vitest run components/settings/appearance-settings-state.test.ts hooks/use-ensure-user-settings.test.ts` passed (21 tests).
- `pnpm typecheck` and `pnpm i18n:check` passed from `apps/web`.

Not yet verified: updated Playwright settings specs (`resource-metrics-display.spec.ts` and `mobile-resource-metrics-display.spec.ts`) were not run in this order; they await the integrated E2E build.
