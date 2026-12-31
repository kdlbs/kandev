---
id: "05-monitor"
specification_version: 1
title: "Expose machine trends on existing surfaces"
status: pending
wave: 3
depends_on: ["02-subscriptions", "03-history"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-004.1
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 05: Expose machine trends on existing surfaces

## Summary

Add trends to the existing machine indicators. Preserve remote identity across source changes and the phone drawer lifecycle.

## In scope

Reuse the existing source selector, subscriptions and display settings for bar and drawer. Add optional scoped device rates where available, separate from disk capacity. Provide accessible trend previews and manager trigger. Linux machine throughput only in this increment. Keep null on unsupported platforms. Retain the disabled cloud explanation and Appearance route. Verify no focused task creates host-only demand and local Performance works with the status monitor hidden.

In system-metrics-settings-card.tsx use the description “Collects machine readings from all remote environments for the status bar, task environment panel and plugins. Session meters and Task Manager work separately.” Update settings:makesAgentctlValuesAvailableToPlugins or replace its key consistently across all supported locales, including generated pseudo output. Preserve the existing label and switch value. Coordinate the operations guide with 08.

## Out of scope

Session attribution and dialog navigation.

## Acceptance

- One shared subscription, no history fetch, exact source and unknown rates shown correctly plus remote status dashes while disabled even with live scoped data, settings copy naming the status bar, task environment panel and plugins and distinguishing the separate session and dialog controls and fresh status recovery.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-02 Machine monitor

```text
Top or status bar    cloud   CPU (o) %   RAM (o) %
Focus                Updated   CPU trend   RAM trend
                     Storage   Read   Write
Waiting              cloud   --   --
Disabled preview     Collection off   [Appearance]
Appearance           Collect execution environment metrics [Off]
                     Collects machine readings from all remote
                     environments for the status bar, task
                     environment panel and plugins.
                     Session meters and Task Manager work separately.
Phone Status         Resources     [Task Manager]
```

Keep compact limits and selected metric order. The phone drawer scrolls. A visible source label in details explains stale state.

AC-PLATFORM-RESOURCES-004.1 — preview.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/system-metrics/status-surface-metrics.tsx",
    "apps/web/components/system-metrics/status-surface-metrics.test.tsx",
    "apps/web/components/system-metrics/topbar-metrics.tsx",
    "apps/web/hooks/use-system-metrics-subscription.ts",
    "apps/web/lib/remote-session-metrics.ts",
    "apps/web/lib/system-metric-history.ts",
    "apps/web/src/locales/en/system.json",
    "apps/backend/internal/system/metrics/collector.go",
    "apps/backend/internal/system/metrics/collector_linux.go",
    "apps/backend/internal/system/metrics/throughput_test.go",
    "apps/backend/internal/system/metrics/types.go",
    "apps/backend/internal/system/metrics/collector_darwin.go",
    "apps/backend/internal/system/metrics/collector_windows.go",
    "apps/web/hooks/use-resource-demand.ts",
    "apps/web/components/settings/system-metrics-settings-card.tsx",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/components/settings/system-metrics-settings-card.test.tsx",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "preview",
      "ac": ["AC-PLATFORM-RESOURCES-004.1"],
      "setup": "Distinct local and remote samples and unavailable device counters with tighter cgroup quota and missing helper endpoint",
      "action": "Toggle bar location, focus, hover, change source and open phone Status and disable global collection while changing focus with active scoped samples, inspect Appearance and re-enable",
      "expected": "One shared subscription, no history fetch, exact source and unknown rates shown correctly plus remote status dashes while disabled even with live scoped data, settings copy naming the status bar, task environment panel and plugins and distinguishing the separate session and dialog controls and fresh status recovery",
      "check": "throughput_test.go TestMachineThroughput, system-metrics-settings-card.test.tsx collection scope and status-surface-metrics.test.tsx source preview with UI-02 frame inspection",
      "surfaces": [
        "desktop/topbar",
        "tablet/status",
        "phone/status",
        "desktop/stale",
        "desktop/appearance",
        "phone/appearance"
      ],
      "owner": "05-monitor"
    }
  ]
}
```

## Verification

Hover may create another poll or flash local data under a cloud icon. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Capture named surfaces at plan viewport sizes. Compare focus, overflow, legibility and interaction simplicity against the plan previews.

```bash
(cd apps/backend && go test -trimpath -run '^TestMachineThroughput' ./internal/system/metrics)
(cd apps/web && pnpm exec vitest run components/system-metrics/status-surface-metrics.test.tsx components/settings/system-metrics-settings-card.test.tsx)
```

## Files likely touched

- `apps/web/components/system-metrics/status-surface-metrics.tsx`
- `apps/web/components/system-metrics/status-surface-metrics.test.tsx`
- `apps/web/components/system-metrics/topbar-metrics.tsx`
- `apps/web/hooks/use-system-metrics-subscription.ts`
- `apps/web/lib/remote-session-metrics.ts`
- `apps/web/lib/system-metric-history.ts`
- `apps/web/src/locales/en/system.json`
- `apps/backend/internal/system/metrics/collector.go`

## Dependencies

02-subscriptions, 03-history

## Risks

Hover may create another poll or flash local data under a cloud icon.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

Pending.
