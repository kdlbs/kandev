---
id: "05-integrated-journey"
specification_version: 1
title: "Integrated subscription journey"
status: pending
wave: 4
depends_on:
  - "02-mcp-tools"
  - "04-subscriptions-panel"
finishes_after:
  - "03-change-request-events"
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
acceptance_criteria:
  - AC-TASKS-AGENT-SUBSCRIPTIONS-001.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-002.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.1
  - AC-TASKS-AGENT-SUBSCRIPTIONS-004.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.2
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.3
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.4
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.5
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.7
  - AC-TASKS-AGENT-SUBSCRIPTIONS-005.8
system_design:
  - ../../specs/tasks/system-design/agent-subscriptions.md
---

# Task 05: Integrated subscription journey

## Summary

Prove the full user-visible journey with the mock agent on desktop and phone.
A coordinator session subscribes to a worker session through MCP. The worker
settles and the coordinator receives the wake. The user sees the rows, the
bell and history, and removes a subscription.

## In scope

- Two Playwright specs that share one helper.
- Any mock-agent script support needed to call `subscribe_kandev` with a
  runtime session ID.

## Out of scope

- Change-request wakes in the browser. Task 03 proves them at the backend
  boundary with provider update events.

## Acceptance

- On desktop and phone the journey passes end to end on the integrated
  candidate, including persisted readback after reload.

## ASCII UI preview

See [plan UI-02 through UI-05](plan.md#ascii-ui-preview). This order checks
the populated Watching, Watched by and History tabs, removal and the bell
indicators against those structures.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/chat/agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/mobile-agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "apps/backend/cmd/mock-agent/script.go",
    "apps/backend/internal/orchestrator/agent_subscriptions.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/web/components/task/subscriptions/subscriptions-panel.tsx",
    "apps/web/components/task/subscriptions/subscriptions-panel-primitives.tsx",
    "apps/web/components/task/subscriptions/subscription-lists.tsx",
    "apps/web/components/task/subscriptions/subscription-row.tsx",
    "apps/web/components/task/subscriptions/subscription-bell-count.tsx",
    "apps/web/components/task/subscriptions/subscriptions-mobile-area.tsx",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/hooks/domains/task/use-task-subscriptions.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.ts",
    "apps/web/lib/ws/handlers/agent-subscriptions.ts",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/task_change_request_read.go",
    "apps/backend/internal/backendapp/task_change_request_read_test.go",
    "apps/web/components/task/mobile/mobile-task-view-switcher.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.test.tsx",
    "apps/web/components/task/task-page-inner.tsx",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/default-state.ts",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/lib/state/store-overrides.ts",
    "apps/web/lib/state/store.ts",
    "apps/web/lib/types/agent-subscription-events.ts",
    "apps/web/lib/ws/handlers/agent-subscriptions.test.ts",
    "apps/web/e2e/tests/chat/subscriptions-panel-helpers.ts",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/tool_argument_validation.go",
    "apps/backend/internal/mcp/server/builtin_catalog_test.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/profile/builtin_packages.go",
    "apps/backend/internal/mcp/profile/builtin_packages_test.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors.go",
    "apps/backend/internal/mcp/server/builtin_registration.go",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/sysprompt/builtin_packages_test.go",
    "apps/backend/config/prompts/kandev-context.md",
    "apps/backend/internal/agent/mcpconfig/builtin_policy.go",
    "apps/backend/internal/agent/mcpconfig/builtin_policy_test.go",
    "apps/backend/internal/agent/mcpconfig/builtin_policy_view_test.go",
    "apps/web/src/locales/en/settings.json",
    "apps/web/lib/types/builtin-mcp.ts",
    "apps/web/lib/state/slices/session-runtime/builtin-mcp-validation.ts",
    "apps/web/lib/state/slices/session-runtime/builtin-mcp-validation.test.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-mcp-view-model.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-provider-binding.ts",
    "apps/web/components/task/chat/messages/kandev/parse.ts",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/handlers/agent_subscriptions_test.go",
    "apps/backend/internal/mcp/scope/principal.go",
    "apps/backend/pkg/websocket/actions.go",
    "docs/public/agent-communication.md",
    "docs/public/automation-and-mcp.md",
    "docs/public/coverage.json",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/agent_subscription_notifications_test.go",
    "apps/web/lib/api/domains/agent-subscriptions-api.ts",
    "apps/web/lib/api/domains/agent-subscriptions-api.test.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts",
    "apps/web/lib/state/slices/index.ts",
    "apps/web/hooks/domains/task/use-task-subscriptions.test.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/components/task/dockview-add-panel-items.tsx",
    "apps/web/components/task/mobile/plugin-panel-picker.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/components/task/mobile/mobile-plugin-panel-lifecycle.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/chat/subscriptions-panel.spec.ts",
    "apps/web/e2e/tests/chat/mobile-subscriptions-panel.spec.ts",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_change_request_test.go",
    "apps/backend/internal/orchestrator/event_handlers_github.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab.go",
    "apps/backend/internal/github/models.go",
    "apps/backend/internal/github/service_pr_unwatched.go",
    "apps/backend/internal/github/service_pr_unwatched_test.go",
    "apps/backend/internal/gitlab/models.go",
    "apps/backend/internal/gitlab/poller.go",
    "apps/backend/internal/gitlab/poller_lifecycle_test.go",
    "apps/backend/internal/gitlab/store_mr_automation.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/task/models/agent_subscription.go",
    "apps/backend/internal/task/repository/sqlite/agent_subscriptions_test.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_eval_session_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_delivery_test.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_reconcile_test.go",
    "apps/backend/internal/orchestrator/event_handlers_lifecycle_dispatch.go",
    "apps/backend/internal/orchestrator/event_handlers_github_pr_automation.go",
    "apps/backend/internal/backendapp/notification_webpush.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/parked_projection.go",
    "apps/backend/internal/orchestrator/event_handlers_turn_failure.go",
    "apps/backend/internal/orchestrator/agent_subscriptions_metrics.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "docs/agent-observability.md",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_ci_automation.go",
    "apps/backend/internal/orchestrator/event_handlers_gitlab_mr_automation.go",
    "apps/backend/internal/github/check_summary.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/github/service_inbox_refresh.go",
    "apps/backend/internal/github/service_task_pr_detach.go",
    "apps/backend/internal/gitlab/store.go",
    "apps/backend/internal/gitlab/service_task_mr_link.go",
    "apps/backend/internal/gitlab/service_mr_automation_auth.go",
    "apps/backend/internal/gateway/websocket/task_notifications.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/web/lib/ws/router.ts",
    "apps/web/lib/state/slices/ui/types.ts",
    "apps/web/lib/state/layout-manager/constants.ts",
    "apps/web/lib/state/layout-manager/renderable-components.ts",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/backend/internal/common/mcpurl/builtin.go",
    "apps/backend/internal/common/mcpurl/builtin_test.go",
    "apps/backend/internal/mcp/profile/builtin_descriptors_test.go",
    "apps/backend/internal/mcp/server/builtin_packages_test.go",
    "apps/web/components/task/chat/mcp-explorer/builtin-mcp-view-model.test.ts",
    "apps/web/components/task/chat/mcp-explorer/builtin-provider-catalog.test.ts",
    "apps/web/components/task/chat/messages/kandev/parse.test.ts",
    "apps/web/e2e/helpers/automation-mcp.ts",
    "apps/web/e2e/tests/automations-mcp-selection.spec.ts",
    "apps/web/e2e/tests/settings/mobile-automations-mcp-selection.spec.ts",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json",
    "docs/public/builtin-mcp-packages.md"
  ],
  "scenarios": [
    {
      "id": "subscription-journey",
      "ac": [
        "AC-TASKS-AGENT-SUBSCRIPTIONS-001.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-002.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.1",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-004.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.2",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.3",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.4",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.5",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.7",
        "AC-TASKS-AGENT-SUBSCRIPTIONS-005.8"
      ],
      "owner": "05-integrated-journey",
      "cadence": "integrated",
      "setup": "Mock-agent task T1 with coordinator session A and worker session B, and a linked mock PR with one per-PR automation switch enabled. A second task T2 whose session C subscribes to B.",
      "action": "A runs an e2e:mcp:kandev-subscriptions:subscribe_kandev script for B settled. Before opening any panel, check A's tab or row. Open the Subscriptions panel on T1 and follow the PR automation row's link. B runs a short turn and settles. Reload. Remove C's subscription from T1's Watched by and confirm. Navigate to T2 and open its History.",
      "expected": "A's bell shows 1 live, before the panel opens. Watching shows A watching B and the PR automation row opens the existing PR menu. Watched by lists C from T2. After B settles, A's chat shows exactly one wake naming B, the settled event, the subscription ID and the occurrence ID, and last wake updates live. State survives reload. The removed row disappears from T1 and appears in T2's History with removed_by_user.",
      "check": "Managed Playwright: agent-subscriptions.spec.ts (chromium) and mobile-agent-subscriptions.spec.ts (mobile-chrome), with UI review against UI-02 to UI-05",
      "surfaces": [
        "desktop/populated",
        "desktop/history",
        "phone/populated",
        "phone/history"
      ]
    }
  ]
}
```

## Verification

The highest-risk part of the journey is the settled wake. A plausible
failure is that the wake is delivered while B still has a queued message, or
never arrives because A is watching B. A is the watcher, not the target, so
A's own watch must not delay B's settled event. The spec asserts the wake
appears exactly once.

```bash
(cd apps/backend && go test -trimpath -count=1 ./cmd/mock-agent -run 'Script')
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/agent-subscriptions.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-agent-subscriptions.spec.ts)
(cd apps/web && pnpm e2e:sleep-ratchet)
git diff --check
```

## Files likely touched

See the scenario inputs.

## Dependencies

`02-mcp-tools` and `04-subscriptions-panel`. It finishes after
`03-change-request-events` so the journey runs on the complete candidate.

## Risks

- Mock-agent turn timing can make the wake assertion flaky. Wait on the
  persisted wake message, not on time.

## Parallelism

`sequential`

## Inputs

- Plan E2E section and UI preview.
- Patterns: `apps/web/e2e/tests/chat/mcp-*.spec.ts`, the mock-agent
  `e2e:mcp:` script command, and `/e2e`.

## Results

Pending.
