---
id: "10-display-preview"
specification_version: 1
title: "Preview and choose the display"
status: pending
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

Pending.
