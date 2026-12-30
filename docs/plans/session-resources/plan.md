---
created: 2026-12-29
status: draft
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-002
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
system_design:
  - ../../specs/platform/system-design/session-resources.md
legacy_specs: []
---

# Implementation Plan: Session resources and Task Manager

## Overview

Help a developer distinguish an active build from a quiet session and inspect its resource use on the correct executor. [Requirements](../../specs/platform/requirements/session-resources.md) and [design](../../specs/platform/system-design/session-resources.md) own behavior. Prove process ownership before sharing samples. Browser history can start independently. Compose the two entry surfaces before connecting the native dialog.

## Scope

### In scope

Session visibility, local and remote collection, bounded trends, host previews and native inspection. Publication is deferred to the assigned PR step.

### Out of scope

Persistent history, replacing executor lifecycle controls, arbitrary kill actions and retiring plugin packages.

## Decisions

2026-12-29 — User feedback on the second mockup supersedes the Windows layout for AC-PLATFORM-RESOURCES-004.2 through AC-PLATFORM-RESOURCES-004.4 (navigation, journey). Drop the rail and heatmap. Keep search removed. Compact Kandev tabs and an Executor column are proposed. Recheck both layouts. The user chose labels before rings, automatic hiding and browser memory. Thresholds remain initial tuning choices.

2026-12-29 — Focus and temporary collection direction relayed from the user during plan review. AC-PLATFORM-RESOURCES-001.2 through AC-PLATFORM-RESOURCES-001.5 now require viewer-scoped demand instead of gating diagnostics on global collection. Repeat isolation, leases, demand, wake, scope and journey. See [ADR](../../decisions/2026-12-29-session-resource-interest.md).

2026-12-29 — Review correction for AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-003.2, AC-PLATFORM-RESOURCES-003.3 and AC-PLATFORM-RESOURCES-004.2. Distinguish labels from access, exclude agent overhead from activation, restore quiet access and honor core shortcut precedence. Repeat labels, output, activity, bindings and journey. No implementation evidence exists yet.

2026-12-29 — User confirmation relayed during review resolves the focused remote case. Session resources alone controls passive work. The machine switch governs instance-wide remote machine readings for the status bar, task environment panel, plugins and other existing consumers. Explicit Task Manager access is independent of both. AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-001.5 and AC-PLATFORM-RESOURCES-004.1 replace the provisional gate. Repeat demand, wake, preview, scope and journey with the machine switch off and check both saved settings.

2026-12-29 — Follow-up review clarifies AC-PLATFORM-RESOURCES-003.2 and AC-PLATFORM-RESOURCES-004.4. Exclude idle MCP trees from memory activation while retaining measured activity. Recover a denied Tasks page with one fresh authorized read and one replacement. Repeat ownership, activity, isolation and page-recovery.

2026-12-30 — User feedback on the built composer and top bar: user-configurable short labels (AC-PLATFORM-RESOURCES-003.4), percentages beside rings except on phones, a compact machine popover, a wider session popover and the session cost on the usage button. Full commands appear only while details are open, with likely secrets masked in agentctl (AC-PLATFORM-RESOURCES-001.1). Task Manager follows as its own step and will use a search button.

2026-12-30 — User testing of the built UI. Adds a settings preview, a click or hover choice for session details, icons instead of labels, history retained by the backend and confirms the Task Manager is still to be built (AC-PLATFORM-RESOURCES-002.2, 002.3, 003.5 to 003.7). The empty machine trend is a defect: host samples carry a zero observation time and the browser rejects them.

Proposed defaults, open to change: details open on click; Indicator and Rings controls replace Compact; the background rate is the existing frequency setting and the fast rate is 2 s.

2026-12-30 — The user chose an in-memory LRU over database storage because of write contention and database size. Restart survival is dropped.

2026-12-30 — The user chose background collection of the host and all running sessions at the configured frequency, raised while hovered, focused, open or in the Task Manager (AC-PLATFORM-RESOURCES-001.3 to 001.5, 002.3). This supersedes viewer-only sampling.

2026-12-30 — The user asked for a per-user setting: on collects all sessions at the global interval, off collects when the task is focused (AC-PLATFORM-RESOURCES-001.6). It replaces the instance-wide switch drafted earlier.

## Delivery

| Change | Orders | Where |
| --- | --- | --- |
| Empty trend and settings padding | 09 | PR #6434, both are defects in it |
| Preview, icons, rings, open trigger | 10 | follow-up PR |
| History cache | 11 | follow-up PR, after 09 |
| Task Manager, shortcut, docs and journeys | 12, 06, 07, 08 | follow-up PR |

Order 09 goes first. Orders 10, 11 and 12 are independent of each other. 06 needs 12, and 08 comes last.

## Technical approach

- 01 then 02 add a scoped agentctl read beside metrics_handler.go and leased summary/detail delivery in internal/system/metrics. Follow existing session authorization and [source policy](../../decisions/2026-12-18-selected-task-system-metrics.md). Compare plugin sampler behavior without depending on its install.
- 03 adds typed rings next to the system slice. 04 consumes them beside BackgroundWorkChip and extends SystemMetricsDisplaySettings in existing JSON. 05 consumes the 02 lease hook and 03 history and reuses StatusSurfaceMetrics and selectStatusMetrics. 06 binds shared entry actions and one dialog. 07 handles shortcuts and 08 owns the operations guide and cross-device journey. No new database table or graph library.

| Executor | Path and identity | Proof and fallback |
| --- | --- | --- |
| Local or worktree | agentctl process roots plus backend host sample | ownership fixture, omit unverified descendants |
| SSH and remote Docker | authenticated agentctl with exact execution tuple | delayed reply fixture, clear on mismatch |
| Docker, Kubernetes, Sprites | same read with scoped capacities when supported | quota fixture, mark unknown limits |
| Plugin remote or older helper | negotiate read availability | missing endpoint fixture, unavailable detail |

## ASCII UI preview

Control order, scope and recovery are structural. Spacing, sample names and chart styling are illustrative. Use localized Kandev primitives.

### UI-01 Composer and Appearance

```text
Session resources  [When active v]  Always / Off
Busy     3 background    CPU (o)  RAM (o)
Quiet    3 background > Resources
Focus    This session   CPU   RAM   Read   Write
         Top commands              [Processes]
Phone    CPU (o) RAM (o)  ->  This session sheet
                              [Processes] [Close]
```

Labels precede rings. No border. Keep job controls independent. Phone details scroll above fixed actions.

AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-003.1, AC-PLATFORM-RESOURCES-003.2, AC-PLATFORM-RESOURCES-003.3 — preference, activity, wake.

```text
Settings > Resource Metrics
  Preview   composer  C o 12%  M o 30%     bar  C o 42%  M o 64%  D o 12%
  Beside values   [Labels v]  Icons / Nothing
  Labels          CPU [C]  Memory [M]  Disk [D]      (Labels only)
  Rings           [on]
  Open details    [On click v]  On hover or click
  Collect all running sessions [on]   (order 11)
    off: only the task you are looking at
```

The preview follows unsaved choices and opens its sample details the chosen way.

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

### UI-03 Native manager

```text
Desktop   Task Manager                        [search] [x]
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

### UI-04 Shortcut settings

```text
Task Manager       Mod+Shift+Escape    [Change]
Plugin shortcut    Conflict            [Change]
```

Show effective bindings using existing settings controls. Wrap labels and actions on narrow screens.

AC-PLATFORM-RESOURCES-004.2 — bindings.

## Tests

- AC-PLATFORM-RESOURCES-001.1 — resource_usage_test.go TestResourceTreeOwnership and metrics_handler_test.go TestResourceTreeRead, compare exact totals and denied read.
- AC-PLATFORM-RESOURCES-001.1 — resource_usage_test.go TestResourceTreeLabels, assert missing environment, start recheck, stale run and provider proof.
- AC-PLATFORM-RESOURCES-001.3 — probe/resource_snapshot_test.go TestResourceTreeShared and BenchmarkResourceInventory, log hardware, elapsed time, allocations and scan counts. Investigate missed target before closing.
- AC-PLATFORM-RESOURCES-001.2 — gateway/websocket/resource_stream_test.go TestResourceStreamBatch and system/metrics/resource_stream_test.go TestResourceStreamIsolation with read and frame trace.
- AC-PLATFORM-RESOURCES-001.3 — resource_stream_test.go TestResourceStreamLeases and BenchmarkResourceStream, compare single and dual viewer calls and allocations.
- AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-001.5 — TestResourceStreamDemand in resource_stream_test.go and use-resource-demand.test.ts demand transitions with fake timer, client.test.ts leases and system-events.test.ts stale frames.
- AC-PLATFORM-RESOURCES-002.1 — lib/system-metric-history.test.ts bounded history, assert byteLength and compare append allocations before and after wrap.
- AC-PLATFORM-RESOURCES-003.1 — controller_test.go TestSessionResourcePreferencePatch, service_test.go TestSessionResourcePreferenceMerge, sqlite_test.go TestSessionResourcePreference, boot_state_user_settings_test.go TestSessionResourcePreferenceBoot and user-settings.test.ts session visibility.
- AC-PLATFORM-RESOURCES-003.2, AC-PLATFORM-RESOURCES-003.3 — chat-status-bar.test.tsx activity transitions and message-list-live-row.test.tsx resource render counts, UI-01.
- AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-003.2 — chat-status-bar.test.tsx session wake with controlled clock and subscriber trace.
- AC-PLATFORM-RESOURCES-004.1 — throughput_test.go TestMachineThroughput, system-metrics-settings-card.test.tsx collection scope and status-surface-metrics.test.tsx source preview with UI-02 frame inspection.
- AC-PLATFORM-RESOURCES-001.5, AC-PLATFORM-RESOURCES-003.3, AC-PLATFORM-RESOURCES-004.1, AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3, AC-PLATFORM-RESOURCES-004.4 — task-manager.test.tsx scoped navigation and UI-03 sample and focus trace.
- AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-004.3 — task-manager.test.tsx current output, inspect selected run ID.
- AC-PLATFORM-RESOURCES-001.5, AC-PLATFORM-RESOURCES-004.3 — task-manager.test.tsx tab leases, inspect API trace.
- AC-PLATFORM-RESOURCES-004.2 — use-plugin-shortcuts.test.ts manager dispatch and shortcut-overrides.test.ts remapped manager, UI-04.
- AC-PLATFORM-RESOURCES-001.1, AC-PLATFORM-RESOURCES-001.2, AC-PLATFORM-RESOURCES-001.3, AC-PLATFORM-RESOURCES-002.1, AC-PLATFORM-RESOURCES-003.1, AC-PLATFORM-RESOURCES-003.2, AC-PLATFORM-RESOURCES-003.3, AC-PLATFORM-RESOURCES-004.1, AC-PLATFORM-RESOURCES-004.2, AC-PLATFORM-RESOURCES-004.3, AC-PLATFORM-RESOURCES-004.4, AC-PLATFORM-RESOURCES-001.4, AC-PLATFORM-RESOURCES-001.5 — session-resources.spec.ts and mobile-session-resources.spec.ts journey. Correlate UI-01 through UI-04, DOM renders, settings readbacks, subscriber counts and captured frames.

- AC-PLATFORM-RESOURCES-004.4 — task-manager.test.tsx page recovery and use-resource-demand.test.ts bounded retry, count requests and inspect UI-03.

## E2E tests

Order 08 owns journey across all criteria. Run chromium at 1440x900 and 820x1180 plus mobile-chrome at 390x844. Extend controlled metrics fixtures. Compare transient DOM states against incoming execution IDs. Exercise key and touch navigation and inspect light and dark styling. Simulated remote coverage does not certify external providers.

## Work orders

- [ ] [Task 01: Measure a verified session tree](task-01-attribution.md)
- [ ] [Task 02: Share authorized live samples](task-02-subscriptions.md)
- [ ] [Task 03: Bound browser sample retention](task-03-history.md)
- [ ] [Task 04: Reveal activity beside background jobs](task-04-composer.md)
- [ ] [Task 05: Expose machine trends on existing surfaces](task-05-monitor.md)
- [x] [Task 09: Draw the host trend and fix settings padding](task-09-host-trend.md)
- [x] [Task 10: Preview and choose the display](task-10-display-preview.md)
- [x] [Task 11: Cache recent history on the backend](task-11-history-cache.md)
- [x] [Task 12: List running sessions for the manager](task-12-manager-data.md)
- [x] [Task 06: Connect the native Task Manager](task-06-manager.md)
- [x] [Task 07: Route native and plugin shortcuts](task-07-shortcuts.md)
- [x] [Task 08: Document and exercise resource access across devices](task-08-resource-access.md)

## Verification results

Pending. From repo root run `(cd apps && pnpm install --frozen-lockfile)` once in a fresh checkout before web commands. All scenarios block implementation locally. Record focused checks in each order. Keep captures private. Check backend static checks and cross-platform jobs against the actual PR before claiming broader coverage.

## Risks

PID reuse and revoked access are early blockers. Shared memory may inflate totals. Missing counters must stay unavailable. Large task lists need bounded subscriptions. Preserve user remaps and native precedence during coexistence.
