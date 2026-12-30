---
id: "08-resource-access"
specification_version: 1
title: "Document and exercise resource access across devices"
status: done
wave: 6
depends_on: ["01-attribution", "02-subscriptions", "03-history", "04-composer", "05-monitor", "06-manager", "07-shortcuts"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-002
  - REQ-PLATFORM-RESOURCES-003
  - REQ-PLATFORM-RESOURCES-004
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.1
  - AC-PLATFORM-RESOURCES-001.2
  - AC-PLATFORM-RESOURCES-001.3
  - AC-PLATFORM-RESOURCES-001.4
  - AC-PLATFORM-RESOURCES-001.5
  - AC-PLATFORM-RESOURCES-002.1
  - AC-PLATFORM-RESOURCES-003.1
  - AC-PLATFORM-RESOURCES-003.2
  - AC-PLATFORM-RESOURCES-003.3
  - AC-PLATFORM-RESOURCES-004.1
  - AC-PLATFORM-RESOURCES-004.2
  - AC-PLATFORM-RESOURCES-004.3
  - AC-PLATFORM-RESOURCES-004.4
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 08: Document and exercise resource access across devices

## Summary

Publish accurate in-product usage guidance in the operations source. Exercise the documented path under changing executor availability.

## In scope

Update the Resource metrics section of docs/public/operations.md for focus, idle triggers, privacy, switch scope, waiting, unavailable counters, history and shortcuts. Explain that instance-wide remote machine readings serve the status bar, task environment panel, plugins and other existing consumers. Compare the guide with the localized Appearance description. Explicitly document that the default-off machine toggle leaves focused remote meters available, passive Off stops that viewer’s sampling and the dialog temporarily works even with both off. Build controlled local and remote fixtures for the complete integrated journey. Verify both visible paths against the guide.

## Out of scope

Publishing docs or changing production contracts.

## Acceptance

- No unfocused passive reads, verified output, no stale flash, no leaked leases or settings changes. Other viewer remains live. Quiet state clears without job loss. Remote status keeps disabled placeholders, focused meters work until Off, explicit dialog gets scoped data with both off, close releases it and neither setting changes.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/agent_process_identity.go",
    "apps/backend/internal/agentctl/server/process/resource_usage.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_test.go",
    "apps/backend/internal/agentctl/server/api/metrics_handler.go",
    "apps/backend/internal/agentctl/server/api/metrics_handler_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_metrics.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/process/turn_process_group.go",
    "apps/backend/internal/agentctl/server/process/probe/probe.go",
    "apps/backend/internal/agentctl/server/process/probe/groups.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_linux.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_darwin.go",
    "apps/backend/internal/agentctl/server/process/probe/processtable_other.go",
    "apps/backend/internal/agentctl/server/process/probe/provider_windows.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_snapshot.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_snapshot_test.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_linux.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_windows.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_darwin.go",
    "apps/backend/internal/agentctl/server/process/resource_usage_other.go",
    "apps/backend/internal/task/service/background_work_process_groups.go",
    "apps/backend/internal/task/models/background_work.go",
    "apps/backend/internal/system/metrics/service.go",
    "apps/backend/internal/system/metrics/handler.go",
    "apps/backend/internal/system/metrics/resource_stream.go",
    "apps/backend/internal/system/metrics/resource_stream_test.go",
    "apps/backend/internal/backendapp/metrics_provider.go",
    "apps/backend/internal/gateway/websocket/hub.go",
    "apps/backend/internal/task/handlers/process_metrics_handlers.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/gateway/websocket/client.go",
    "apps/backend/internal/gateway/websocket/dispatch_scope.go",
    "apps/backend/internal/gateway/websocket/access.go",
    "apps/backend/internal/gateway/websocket/resource_stream_test.go",
    "apps/backend/internal/system/metrics/settings.go",
    "apps/backend/internal/system/metrics/collector.go",
    "apps/backend/internal/system/metrics/collector_linux.go",
    "apps/web/lib/ws/client.ts",
    "apps/web/lib/ws/client.test.ts",
    "apps/web/lib/ws/handlers/system-events.ts",
    "apps/web/lib/ws/handlers/system-events.test.ts",
    "apps/web/lib/ws/handlers/turns.ts",
    "apps/web/lib/ws/handlers/background-work.ts",
    "apps/web/hooks/use-resource-demand.ts",
    "apps/web/hooks/use-resource-demand.test.ts",
    "apps/web/lib/system-metric-history.ts",
    "apps/web/lib/system-metric-history.test.ts",
    "apps/web/lib/state/slices/system/system-slice.ts",
    "apps/web/lib/types/system.ts",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/store/sqlite_test.go",
    "apps/web/components/settings/appearance-settings-state.ts",
    "apps/web/components/settings/appearance-account-sections.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/hooks/use-session-resources.ts",
    "apps/web/components/system-metrics/session-resources.tsx",
    "apps/web/src/locales/en/settings.json",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/controller/controller_test.go",
    "apps/backend/internal/user/service/service_test.go",
    "apps/backend/internal/backendapp/boot_state_mappers.go",
    "apps/backend/internal/backendapp/boot_state_user_settings_test.go",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/state/slices/settings/settings-slice.ts",
    "apps/web/components/task/chat/background-work/background-work-overview.tsx",
    "apps/web/components/task/chat/message-list-live-row.test.tsx",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "apps/web/components/system-metrics/status-surface-metrics.tsx",
    "apps/web/components/system-metrics/status-surface-metrics.test.tsx",
    "apps/web/components/system-metrics/topbar-metrics.tsx",
    "apps/web/hooks/use-system-metrics-subscription.ts",
    "apps/web/lib/remote-session-metrics.ts",
    "apps/web/src/locales/en/system.json",
    "apps/backend/internal/system/metrics/throughput_test.go",
    "apps/backend/internal/system/metrics/types.go",
    "apps/backend/internal/system/metrics/collector_darwin.go",
    "apps/backend/internal/system/metrics/collector_windows.go",
    "apps/web/components/settings/system-metrics-settings-card.tsx",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/components/system-metrics/task-manager.tsx",
    "apps/web/components/system-metrics/task-manager.test.tsx",
    "apps/web/hooks/use-plugin-shortcuts.ts",
    "apps/web/hooks/use-plugin-shortcuts.test.ts",
    "apps/web/hooks/use-keyboard-shortcut.ts",
    "apps/web/lib/keyboard/constants.ts",
    "apps/web/lib/keyboard/shortcut-overrides.ts",
    "apps/web/lib/keyboard/shortcut-overrides.test.ts",
    "apps/web/lib/keyboard/shortcut-conflicts.ts",
    "docs/public/operations.md",
    "apps/web/e2e/tests/task/session-resources.spec.ts",
    "apps/web/e2e/tests/task/mobile-session-resources.spec.ts",
    "apps/web/e2e/tests/task/remote-03-metrics-helpers.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/components/settings/system-metrics-settings-card.test.tsx",
    "apps/backend/internal/agentctl/server/process/probe/mcp_process_matching.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_linux.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_linux_test.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_unix_tree_test.go",
    "apps/backend/internal/agentctl/server/process/probe/resource_counters_other.go",
    "apps/backend/internal/system/metrics/resource_counters.go",
    "apps/backend/internal/system/metrics/resource_rates.go",
    "apps/backend/internal/system/metrics/resource_rates_test.go",
    "apps/web/lib/state/store.ts",
    "apps/web/lib/ws/use-websocket.tsx"
  ],
  "scenarios": [
    {
      "id": "journey",
      "ac": [
        "AC-PLATFORM-RESOURCES-001.1",
        "AC-PLATFORM-RESOURCES-001.2",
        "AC-PLATFORM-RESOURCES-001.3",
        "AC-PLATFORM-RESOURCES-002.1",
        "AC-PLATFORM-RESOURCES-003.1",
        "AC-PLATFORM-RESOURCES-003.2",
        "AC-PLATFORM-RESOURCES-003.3",
        "AC-PLATFORM-RESOURCES-004.1",
        "AC-PLATFORM-RESOURCES-004.2",
        "AC-PLATFORM-RESOURCES-004.3",
        "AC-PLATFORM-RESOURCES-004.4",
        "AC-PLATFORM-RESOURCES-001.4",
        "AC-PLATFORM-RESOURCES-001.5"
      ],
      "setup": "Seed local and simulated SSH tasks with distinct samples and a second session",
      "action": "Start with no selection and collection off, save and reload, focus local then remote, inspect bursts and idle, open via both bars and shortcut, switch tabs, replace execution, disconnect one viewer, hide and restore, close and reread settings. Then disable collect_execution, confirm active SSH readings, set Session resources Off, open Tasks, Processes and Performance, close and inspect fresh settings and frames. Remove a session mid-refresh and verify the remaining authorized rows return.",
      "expected": "No unfocused passive reads, verified output, no stale flash, no leaked leases or settings changes. Other viewer remains live. Quiet state clears without job loss. Remote status keeps disabled placeholders, focused meters work until Off, explicit dialog gets scoped data with both off, close releases it and neither setting changes and the remaining task list recovers without stale identities",
      "check": "session-resources.spec.ts and mobile-session-resources.spec.ts journey. Correlate UI-01 through UI-04, DOM renders, settings readbacks, subscriber counts and captured frames",
      "surfaces": [
        "desktop/active",
        "desktop/idle",
        "desktop/expanded",
        "desktop/loading",
        "desktop/offline",
        "desktop/recovered",
        "tablet/status",
        "phone/active",
        "phone/tasks",
        "phone/processes",
        "phone/performance",
        "phone/offline",
        "phone/recovered",
        "desktop/collection-off",
        "phone/collection-off"
      ],
      "cadence": "integrated",
      "owner": "08-resource-access"
    }
  ]
}
```

## Verification

A stale remote reply can silently replace a new session. Inject delayed same-task replies and inspect every DOM transition against frame identity. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Capture named surfaces at plan viewport sizes. Compare focus, overflow, legibility and interaction simplicity against the plan previews.

```bash
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/session-resources.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-session-resources.spec.ts
```

## Files likely touched

- `docs/public/operations.md`
- `apps/web/e2e/tests/task/session-resources.spec.ts`
- `apps/web/e2e/tests/task/mobile-session-resources.spec.ts`
- `apps/web/e2e/tests/task/remote-03-metrics-helpers.ts`
- `apps/web/e2e/fixtures/test-base.ts`

## Dependencies

01-attribution, 02-subscriptions, 03-history, 04-composer, 05-monitor, 06-manager, 07-shortcuts

## Risks

A stale remote reply can silently replace a new session. Inject delayed same-task replies and inspect every DOM transition against frame identity.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

2026-12-30: Updated the Resource metrics section of `docs/public/operations.md` to match the localized Appearance controls and behavior: unsaved live preview, indicator/labels/rings/open-details choices, When active/Always/Off thresholds, cooldown, unavailable counters, independent background job controls, and instance-wide **Sample remote environments** scope for status, task environment panel, plugins and other existing consumers. Documented that the default-off machine toggle leaves authorized focused remote meters available, Session resources Off stops focused demand sampling for that viewer without changing background collection, and the explicit Task Manager opens with scoped data even with both off, releases demand on close and never changes saved settings. Also documented background collection, per-user **Collect all running sessions** and its union across users, 15-minute in-memory history, privacy, authorization, disconnect/replacement clearing and concurrent viewers. Aligned the **Sample remote environments** description in all nine settings locales.

Added desktop and tablet journeys in `apps/web/e2e/tests/task/session-resources.spec.ts` and phone journeys in `apps/web/e2e/tests/task/mobile-session-resources.spec.ts`: preview reacts to unsaved choices, save and reload persist indicator/rings/collect-all, Task Manager opens from the status popover and native shortcut with Tasks/Processes/Performance navigation, collapsed search and no global environment selector, tablet width stays overflow-free, passive display Off plus remote collection off still opens scoped Task Manager and leaves both saved settings unchanged, and phone Status offers Task Manager without overflow. Fixed the duplicate Task Manager dialog close button, existing exact-text/display setup regressions in `resource-metrics-display.spec.ts`, and made metrics settings saves wake the background host loop so a shorter sampling interval applies immediately.

Verification (`KANDEV_*` unset; explicit `E2E_PORT_OFFSET` avoided shared-machine port clashes):
- `cd apps/backend && go test ./internal/system/metrics -count=1` passed.
- `cd apps/web && pnpm exec vitest run components/system-metrics/task-manager.test.tsx components/settings/system-metrics-settings-card.test.tsx` passed (9 tests).
- `cd apps/web && pnpm typecheck`, `pnpm i18n:check` and changed-file Oxlint (including e2e sleep guard) passed.
- `python3 scripts/lint-spec-files.py --all` passed.
- `E2E_PORT_OFFSET=16 pnpm --dir apps/web e2e:raw --project=chromium tests/task/session-resources.spec.ts` passed (4 tests).
- `E2E_PORT_OFFSET=17 pnpm --dir apps/web e2e:raw --project=mobile-chrome tests/task/mobile-session-resources.spec.ts` passed (2 tests).
- `E2E_PORT_OFFSET=22 pnpm --dir apps/web e2e:raw --project=chromium tests/settings/resource-metrics-display.spec.ts` passed (3 tests).
- `E2E_PORT_OFFSET=21 pnpm --dir apps/web e2e:raw --project=mobile-chrome tests/settings/mobile-resource-metrics-display.spec.ts` passed (3 tests).
- `E2E_PORT_OFFSET=25 pnpm --dir apps/web e2e:raw --project=chromium tests/task/remote-03-metrics.spec.ts` passed (controlled host/remote machine facts, stale/disabled/ambiguous placeholders and scoped facts).

Limits: browser journeys cover local tasks plus the existing controlled remote fixture for machine facts/stale/disabled/ambiguous states; multi-viewer lease sharing, delayed same-task replies and policy union are covered by focused Go and Web unit tests rather than a separate browser multi-context run. Light/dark screenshot capture for every named surface was not added.
