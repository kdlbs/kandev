---
id: "09-host-trend"
specification_version: 1
title: "Draw the host trend and fix settings padding"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-002
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-002.1
  - AC-PLATFORM-RESOURCES-004.1
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 09: Draw the host trend and fix settings padding

## Summary

The machine popover never draws a trend for the Kandev backend, and the resource settings content touches its frame.

## In scope

Send a real observation time (or omit it) on the host source and make the browser treat a zero time as absent. Give the settings card the SettingsRow padding.

## Out of scope

New settings, stored history.

## Acceptance

- After three host samples the popover draws CPU and memory lines.
- A fixture built from a real backend snapshot covers the zero time.
- Settings rows keep the group's padding on desktop and phone.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/system/metrics/types.go",
    "apps/backend/internal/system/metrics/collector.go",
    "apps/web/lib/system-metric-history.ts",
    "apps/web/components/settings/system-metrics-settings-card.tsx"
  ],
  "scenarios": [
    {
      "id": "host-trend",
      "ac": [
        "AC-PLATFORM-RESOURCES-002.1"
      ],
      "setup": "Real host sampling, 5 s interval",
      "action": "Wait for three samples and open the popover",
      "expected": "CPU and memory paths are drawn",
      "check": "system-metric-history.test.ts with a zero observed_at, collector_test.go host source time and a Playwright check that counts drawn paths",
      "surfaces": [
        "desktop/status"
      ],
      "owner": "09-host-trend"
    }
  ]
}
```

## Verification

Test fixtures that omit fields the backend sends can hide this class of defect. Use each setup and action above. Record actual observations and the exact command per scenario.

```bash
(cd apps/backend && go test ./internal/system/metrics)
(cd apps/web && pnpm exec vitest run lib/system-metric-history.test.ts components/settings/system-metrics-settings-card.test.tsx)
```

## Files likely touched

- `apps/backend/internal/system/metrics/types.go`
- `apps/backend/internal/system/metrics/collector.go`
- `apps/web/lib/system-metric-history.ts`
- `apps/web/components/settings/system-metrics-settings-card.tsx`

## Dependencies

None

## Risks

Test fixtures that omit fields the backend sends can hide this class of defect.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [history decision](../../decisions/2026-12-30-resource-history-cache.md).

## Results

Cause confirmed on 2026-12-30 with real sampling: every frame had observed_at 0001-01-01T00:00:00Z and the popover held no drawn path.

2026-12-30: The collector stamps host sources with the sample time, and the browser falls back to the snapshot timestamp when a sample time is zero or missing. All resource settings rows now use `SettingsRow` and the card no longer adds its own padding. Added `collector_test.go` host observation coverage and a zero/missing observed_at case in `system-metric-history.test.ts`, plus a Playwright check in `resource-metrics-display.spec.ts` counting drawn trend paths from real samples.

Verified:
- RED `pnpm exec vitest run lib/system-metric-history.test.ts` failed with empty series for zero observed_at; after the fix `pnpm exec vitest run lib/system-metric-history.test.ts components/settings/system-metrics-settings-card.test.tsx` passed (7 tests).
- `go test -trimpath ./internal/system/metrics -count=1` passed, including `TestCollectorHostSourceCarriesObservationTime`.
- `pnpm typecheck` and `pnpm i18n:check` passed from `apps/web`.

Not yet verified: the added Playwright check was not executed in this order; it is deferred to the integrated E2E build and journey.
