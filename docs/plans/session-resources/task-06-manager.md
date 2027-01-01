---
id: "06-manager"
specification_version: 1
title: "Connect the native Task Manager"
status: done
wave: 4
depends_on: ["04-composer", "05-monitor", "12-manager-data"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.1
  - AC-PLATFORM-RESOURCES-001.5
  - AC-PLATFORM-RESOURCES-003.3
  - AC-PLATFORM-RESOURCES-004.1
  - AC-PLATFORM-RESOURCES-004.2
  - AC-PLATFORM-RESOURCES-004.3
  - AC-PLATFORM-RESOURCES-004.4
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 06: Connect the native Task Manager

## Summary

Connect the native dialog to session and machine entry points. Keep each view scoped to its current selection.

## In scope

Implement compact desktop tabs and stacked mobile rows, a search button that reveals a filter, session selection, output links, manager entry points and per-tab lease replacement. After denial refresh the authorized page once and replace with a new generation. Cancel recovery on exit. Keep Tasks usable with global collection off. Performance owns only the selected machine. No global setting mutations.

## Out of scope

Plugin removal, an environment picker and administrative process control.

## Acceptance

- One dialog, bounded recovery of accessible rows, stable selection and correct scope, keyboard focus restored.
- Only the current authorized run opens. A stale selection clears without opening another output.
- Cold rates wait, one active view lease, no status leak or settings write and scoped remote readings work in all three views even with passive Off. Closing restores no passive demand.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

### UI-03 Native manager

```text
Desktop   Task Manager                              [x]
          [Tasks]  Processes  Performance   [Hide idle]
          Task             Executor   CPU v  RAM   Disk
          v Storage tests  SSH build   ...   ...   ...
             Session > go test             [Open task]
          Processes | command  PID  CPU  RAM  [Output if linked]
          Performance | SSH build   [1m] [5m] [15m]
                      CPU trend   RAM trend   Disk trend

Phone     Task Manager                         [Close]
          [Tasks] Processes Performance
          Storage tests                     SSH build
          CPU   RAM   Disk                 [Expand]
          > Session                         [Output]
          Performance > SSH build > stacked trends

States    Waiting... | No active tasks | Offline --
          Multiple executors > Choose session
          Could not refresh tasks          [Retry]
```

Use a fixed title and tab strip with a scrolling body. Each tab replaces the body. Keep actions reachable on phone. Preserve readable values without heatmap fills.

AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-001.5, AC-PLATFORM-RESOURCES-003.3, AC-PLATFORM-RESOURCES-004.1, AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3, AC-PLATFORM-RESOURCES-004.4 — navigation, output, scope, page-recovery.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/system-metrics/task-manager.tsx",
    "apps/web/components/system-metrics/task-manager.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/system-metrics/status-surface-metrics.tsx",
    "apps/web/components/system-metrics/session-resources.tsx",
    "apps/web/hooks/use-resource-demand.ts",
    "apps/web/lib/system-metric-history.ts",
    "apps/web/components/task/chat/background-work/background-work-overview.tsx",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/hooks/use-resource-demand.test.ts"
  ],
  "scenarios": [
    {
      "id": "navigation",
      "ac": [
        "AC-PLATFORM-RESOURCES-001.5",
        "AC-PLATFORM-RESOURCES-003.3",
        "AC-PLATFORM-RESOURCES-004.1",
        "AC-PLATFORM-RESOURCES-004.2",
        "AC-PLATFORM-RESOURCES-004.3",
        "AC-PLATFORM-RESOURCES-004.4"
      ],
      "setup": "Mixed executor task, global collection off, host hidden, empty and offline sources",
      "action": "Open each entry, sort, choose a session, inspect processes, switch to Performance and dismiss",
      "expected": "One dialog, bounded recovery of accessible rows, stable selection and correct scope, keyboard focus restored",
      "check": "task-manager.test.tsx scoped navigation and UI-03 sample and focus trace",
      "surfaces": [
        "desktop/tasks",
        "desktop/processes",
        "desktop/performance",
        "phone/empty"
      ],
      "owner": "06-manager"
    },
    {
      "id": "output",
      "ac": ["AC-PLATFORM-RESOURCES-001.1", "AC-PLATFORM-RESOURCES-004.3"],
      "setup": "Unique active run and ambiguous or stale process labels",
      "action": "Open output then replace the run and retry",
      "expected": "Only the current authorized run opens. A stale selection clears without opening another output",
      "check": "task-manager.test.tsx current output, inspect selected run ID",
      "surfaces": ["desktop/output", "phone/output"],
      "owner": "06-manager"
    },
    {
      "id": "scope",
      "ac": ["AC-PLATFORM-RESOURCES-001.5", "AC-PLATFORM-RESOURCES-004.3"],
      "setup": "Both settings off, remote status visible with disabled placeholders, a second pass with status hidden",
      "action": "Open Tasks, Processes and Performance for local then SSH and close",
      "expected": "Cold rates wait, one active view lease, no status leak or settings write and scoped remote readings work in all three views even with passive Off. Closing restores no passive demand",
      "check": "task-manager.test.tsx tab leases, inspect API trace",
      "surfaces": ["desktop/waiting", "phone/performance"],
      "owner": "06-manager"
    },
    {
      "id": "page-recovery",
      "owner": "06-manager",
      "ac": ["AC-PLATFORM-RESOURCES-004.4"],
      "setup": "50 authorized sessions, one removed or revoked before replace",
      "action": "Deny replacement and deliver stale frames. Repeat with empty refresh, repeated denial, refresh failure and close during refresh",
      "expected": "One refresh and at most one new generation retry restores remaining rows, never leaks the revoked identity, empty page stops, persistent error offers Retry, closed view stays released",
      "check": "task-manager.test.tsx page recovery and use-resource-demand.test.ts bounded retry, count requests and inspect UI-03",
      "surfaces": ["desktop/refreshed", "desktop/retry", "phone/retry"]
    }
  ]
}
```

## Verification

Selection may outlive a run. Revalidate before opening output. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Capture named surfaces at plan viewport sizes. Compare focus, overflow, legibility and interaction simplicity against the plan previews.

```bash
(cd apps/web && pnpm exec vitest run components/system-metrics/task-manager.test.tsx hooks/use-resource-demand.test.ts)
```

## Files likely touched

- `apps/web/components/system-metrics/task-manager.tsx`
- `apps/web/components/system-metrics/task-manager.test.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/components/system-metrics/status-surface-metrics.tsx`
- `apps/web/components/system-metrics/session-resources.tsx`
- `apps/web/hooks/use-resource-demand.ts`
- `apps/web/lib/system-metric-history.ts`
- `apps/web/components/task/chat/background-work/background-work-overview.tsx`

## Dependencies

04-composer, 05-monitor, 12-manager-data

## Risks

Selection may outlive a run. Revalidate before opening output.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

2026-12-30: Added one native Task Manager dialog with fixed header, compact Tasks/Processes/Performance tabs, a collapsible search button, Hide idle toggle, sortable task columns, expandable session rows and Open task navigation. The page consumer uses `system.resources.list`, leases the visible page or selected session per tab, refreshes the authorized page once after a generic access denial with a new generation and shows Retry after recovery fails; closing, hiding or switching tabs cancels recovery. Processes follows the selected session with command, PID, CPU, RAM, elapsed time and an output button that resolves only a unique current actionable workload with readable output. Performance identifies the execution, offers 1/5/15 minute windows and shows CPU/RAM/Disk trends, waiting states and the disabled remote collection note with an Appearance link; opening Performance temporarily subscribes to host metrics without changing settings. Entry points open Tasks from the machine metrics popover and phone Status drawer, and Processes from session resource details and background jobs (Resources). Focus returns to the opener on close.

Verified:
- `pnpm exec vitest run components/system-metrics/task-manager.test.tsx hooks/use-resource-demand.test.ts components/system-metrics/session-resources.test.tsx components/system-metrics/status-surface-metrics.test.tsx components/system-metrics/topbar-metrics.test.tsx components/app-status-bar/app-status-surface-provider.test.tsx components/app-status-bar/app-status-drawer.test.tsx lib/ws/client-history.test.ts lib/ws/handlers/system-events.test.ts` passed (53 tests in the first run after the topbar expectation update; focused task-manager/topbar rerun passed 9 tests).
- `pnpm typecheck` and `pnpm i18n:check` passed from `apps/web`; changed-file Oxlint passed.

Not yet verified: no Playwright coverage was run for the dialog, phone layout, focus return or multi-viewer recovery; those journeys are owned by order 08. The Performance remote source currently uses retained session readings rather than a separate machine throughput stream.
