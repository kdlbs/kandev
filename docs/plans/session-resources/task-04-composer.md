---
id: "04-composer"
specification_version: 1
title: "Reveal activity beside background jobs"
status: in_progress
wave: 3
depends_on: ["02-subscriptions", "03-history"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RESOURCES-001
  - REQ-PLATFORM-RESOURCES-003
acceptance_criteria:
  - AC-PLATFORM-RESOURCES-001.4
  - AC-PLATFORM-RESOURCES-003.1
  - AC-PLATFORM-RESOURCES-003.2
  - AC-PLATFORM-RESOURCES-003.3
system_design:
  - ../../specs/platform/system-design/session-resources.md
---

# Task 04: Reveal activity beside background jobs

## Summary

Let users choose when the composer displays session activity. Keep a quiet session discoverable when a new workload starts.

## In scope

Persist and round-trip the optional Appearance key. Implement the shared session subscription, independent meter control, cooldown, hover and touch details. Provide an activation callback for the integrated dialog. Translate changed strings in supported locales. Validate SystemMetricsDisplaySettingsPatch, applySystemMetricsDisplay, boot, SSR and settings state. Include Resources in the job list. Test pressure from the focused source without enabling hidden status. AC-PLATFORM-RESOURCES-003.3 is partial here through callback invocation. Order 06 owns actual navigation.

## Out of scope

Dialog routing belongs to order 06.

## Acceptance

- Modes persist, missing defaults to active, partial update preserves siblings and invalid value fails unchanged.
- Idle agent and MCP trees hidden at rest even under pressure, MCP CPU or disk reveals full totals, control releases without gaps, Resources callback works and unrelated chat rows never rerender.
- Remote meters appear in both enabled modes, prompt probes on transitions, otherwise next quiet probe within 10s, Off releases passive interest and old samples clear.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview)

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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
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
    "apps/web/lib/system-metric-history.ts",
    "apps/web/src/locales/en/settings.json",
    "apps/backend/pkg/websocket/actions.go",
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
    "apps/web/hooks/use-resource-demand.ts",
    "apps/web/components/task/chat/background-work/background-work-overview.tsx",
    "apps/web/components/task/chat/message-list-live-row.test.tsx",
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
      "id": "preference",
      "ac": ["AC-PLATFORM-RESOURCES-003.1"],
      "setup": "Existing user settings with custom host display",
      "action": "PATCH each enum, independently GET, reload boot and SSR, PATCH host field alone then try invalid enum",
      "expected": "Modes persist, missing defaults to active, partial update preserves siblings and invalid value fails unchanged",
      "check": "controller_test.go TestSessionResourcePreferencePatch, service_test.go TestSessionResourcePreferenceMerge, sqlite_test.go TestSessionResourcePreference, boot_state_user_settings_test.go TestSessionResourcePreferenceBoot and user-settings.test.ts session visibility",
      "surfaces": [],
      "owner": "04-composer"
    },
    {
      "id": "activity",
      "ac": ["AC-PLATFORM-RESOURCES-003.2", "AC-PLATFORM-RESOURCES-003.3"],
      "setup": "8 GiB limit, idle 460 MiB agent with wrappers and 600 MiB of idle configured MCP servers and children including an ambiguous match, with and without pressure, hidden monitor and remote collection off",
      "action": "Check quiet agent, exercise MCP CPU then disk independently and cool after each, add memory-heavy child, cool for 10s, start foreground CPU and I/O bursts, inspect, tap Resources then hide tab",
      "expected": "Idle agent and MCP trees hidden at rest even under pressure, MCP CPU or disk reveals full totals, control releases without gaps, Resources callback works and unrelated chat rows never rerender",
      "check": "chat-status-bar.test.tsx activity transitions and message-list-live-row.test.tsx resource render counts, UI-01",
      "surfaces": ["desktop/busy", "desktop/quiet", "phone/details"],
      "owner": "04-composer"
    },
    {
      "id": "wake",
      "ac": ["AC-PLATFORM-RESOURCES-001.4", "AC-PLATFORM-RESOURCES-003.2"],
      "setup": "Focused remote quiet session, collect_execution off, pressure unavailable",
      "action": "Observe qualifying work in When active and Always with collect_execution off. Emit turn and background run start, activate detached work without an event, switch focus and select Off",
      "expected": "Remote meters appear in both enabled modes, prompt probes on transitions, otherwise next quiet probe within 10s, Off releases passive interest and old samples clear",
      "check": "chat-status-bar.test.tsx session wake with controlled clock and subscriber trace",
      "surfaces": ["desktop/wake", "phone/quiet"],
      "owner": "04-composer"
    }
  ]
}
```

## Verification

An idle watcher could occupy the composer forever or hiding the chip could prevent rediscovery. Use each setup and action above. Record baseline, actual observations, exact command and private proof per scenario. Capture named surfaces at plan viewport sizes. Compare focus, overflow, legibility and interaction simplicity against the plan previews.

```bash
(cd apps/backend && go test -trimpath -run '^TestSessionResourcePreference' ./internal/user/store ./internal/user/controller ./internal/user/service ./internal/backendapp)
(cd apps/web && pnpm exec vitest run components/task/chat/chat-status-bar.test.tsx components/task/chat/message-list-live-row.test.tsx lib/ssr/user-settings.test.ts)
```

## Files likely touched

- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/dto/dto.go`
- `apps/backend/internal/user/service/service.go`
- `apps/backend/internal/user/store/sqlite.go`
- `apps/backend/internal/user/store/sqlite_test.go`
- `apps/web/components/settings/appearance-settings-state.ts`
- `apps/web/components/settings/appearance-account-sections.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`

## Dependencies

02-subscriptions, 03-history

## Risks

An idle watcher could occupy the composer forever or hiding the chip could prevent rediscovery.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/session-resources.md), [design](../../specs/platform/system-design/session-resources.md) and [sampling decision](../../decisions/2026-12-29-session-resource-interest.md). The scenario inputs include planned files and shared dependencies. Reconcile all paths before proof.

## Results

2026-12-29: The `session_visibility` preference (validation, boot, SSR, Appearance select, nine locales), the visibility and cooldown rules, and the composer meters with desktop popover and phone drawer are in place. Web typecheck and lint are clean. The full web run passed 36082 tests; 3 in `lib/http-git-server.test.ts` failed because this machine denies access to the Docker socket. Backend user tests pass.

Open: the Resources activation callback and job-list entry, which need the order 06 dialog. Pressure trigger. Render-count check in `message-list-live-row.test.tsx`. No browser, screenshot or phone verification.
