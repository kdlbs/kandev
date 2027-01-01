---
id: "08-plugin-subscription-panel"
specification_version: 1
title: "Plugin subscription rows and journey"
status: pending
wave: 5
depends_on:
  - "04-subscriptions-panel"
  - "05-integrated-journey"
  - "07-plugin-sources-host"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-SUBSCRIPTION-SOURCES-005
acceptance_criteria:
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-005.1
  - AC-PLUGINS-SUBSCRIPTION-SOURCES-005.2
system_design:
  - ../../specs/plugins/system-design/agent-subscription-sources.md
---

# Task 08: Plugin subscription rows and journey

## Summary

Show plugin subscriptions in the Subscriptions panel with plugin, source and
target labels, an unavailable badge and the `source_removed` history reason.
Prove the whole plugin path in the browser with the fixture plugin on desktop
and phone.

## In scope

- The `plugin` block in `GET /api/v1/tasks/:id/subscriptions`, computed
  through `PluginSubscriptionSourceReader` injected from
  `backendapp/gateway.go`.
- API client types, slice handling and the plugin variant of
  `subscription-compact-row.tsx` and the phone card.
- `subscriptions.plugin.*` and `subscriptions.endReason.source_removed` in
  every locale's `task.json`.
- A browser journey with the fixture plugin: a mock agent subscribes to a
  `deploy` target, the fixture webhook reports `failed`, the wake appears,
  the row shows the report, disabling the plugin shows the badge, and
  uninstalling moves the row to History.

## Out of scope

- Any other panel change, owned by task 04.

## Acceptance

- Plugin rows render as in UI-06 on desktop and phone, with plain-text
  labels.
- The fixture journey passes on chromium and mobile-chrome.

## ASCII UI preview

From the [plan preview](plan.md#ascii-ui-preview). UI-06 applies; UI-02 and
UI-05 give the surrounding layout.

UI-06: Plugin rows in the Watching tab (desktop and phone). Plugin AC 005.1
and 005.2.

```text
desktop:
|   [plugin] Acme Deploy · Deployment "prod/api"  failed     |
|     last wake 2m ago, last report 2m ago              [x]    |
|   [plugin] Acme Deploy · Deployment "staging/web" succeeded|
|     (!) Acme Deploy is unavailable                    [x]    |

phone card:
| +-------------------------+ |
| | [plugin] Acme Deploy    | |
| | Deployment "prod/api"   | |
| | failed                  | |
| | (!) unavailable         | |
| |              [ Remove ] | |
| +-------------------------+ |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers.go",
    "apps/backend/internal/task/handlers/agent_subscriptions_handlers_test.go",
    "apps/backend/internal/backendapp/gateway.go",
    "apps/backend/internal/plugins/subscription_sources.go",
    "apps/web/lib/api/domains/agent-subscriptions-api.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.ts",
    "apps/web/lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts",
    "apps/web/components/task/subscriptions/subscription-compact-row.tsx",
    "apps/web/lib/plugins/subscription-source-labels.ts",
    "apps/web/lib/plugins/subscription-source-labels.test.ts",
    "apps/web/hooks/use-sidebar-groupings.ts",
    "apps/web/components/task/subscriptions/subscriptions-mobile-area.tsx",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/tests/chat/agent-subscriptions-helpers.ts",
    "apps/web/e2e/tests/chat/plugin-agent-subscriptions.spec.ts",
    "apps/web/e2e/tests/chat/mobile-plugin-agent-subscriptions.spec.ts",
    "apps/backend/cmd/plugin-fixture/subscription_sources.go",
    "apps/backend/cmd/mock-agent/script.go"
  ],
  "scenarios": [
    {
      "id": "plugin-row-model",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-005.1",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-005.2"
      ],
      "owner": "08-plugin-subscription-panel",
      "setup": "A task with an available plugin row whose source and events declare label keys with a registered plugin translation, a row from a binary-only plugin with keys but no catalog, an unavailable one, an ended source_removed row whose plugin is gone, and a target label containing HTML",
      "action": "GET the read, apply it to the slice, and resolve labels in English and the pseudo locale",
      "expected": "Rows carry plugin name, source label, target label, availability and last report time. The gone plugin falls back to its ID. The translated source and event labels follow the locale; the binary-only plugin shows its manifest labels. The plugin name and target label are never translated and stay literal text.",
      "check": "go test ./internal/task/handlers -run TestAgentSubscriptionsHandlersPluginRows and vitest agent-subscriptions-slice.test.ts plugin row cases and subscription-source-labels.test.ts",
      "surfaces": []
    },
    {
      "id": "plugin-journey",
      "ac": [
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-005.1",
        "AC-PLUGINS-SUBSCRIPTION-SOURCES-005.2"
      ],
      "owner": "08-plugin-subscription-panel",
      "setup": "E2E backend with the fixture plugin installed and its capability approved, and a task whose mock agent runs an e2e:mcp:kandev-subscriptions:subscribe_kandev script with target plugin:<fixture id>/deploy, ref env prod and service api, for failed",
      "action": "Open the Subscriptions panel. Post a signed failed report to the fixture webhook. Disable the plugin. Re-enable it. Uninstall it. Repeat on a 375 pixel phone from the views sheet.",
      "expected": "The row appears with plugin, source and target labels. The wake message appears in the subscriber chat and the row shows last wake and last report. Disabled shows the unavailable badge; re-enabled clears it. Uninstall delivers the final notice and moves the row to History with the localized plugin-removed reason. The phone card shows the same states with 44 pixel targets and no horizontal scroll.",
      "check": "Managed Playwright: plugin-agent-subscriptions.spec.ts (chromium) and mobile-plugin-agent-subscriptions.spec.ts (mobile-chrome), with UI review against UI-06",
      "surfaces": [
        "desktop/plugin-row",
        "desktop/plugin-unavailable",
        "desktop/history-source-removed",
        "phone/plugin-row",
        "phone/plugin-unavailable"
      ]
    }
  ]
}
```

## Verification

Plausible failure: the webhook report succeeds but the wake never appears,
because the E2E backend did not approve the capability for the seeded
workspace. The journey asserts the approval before subscribing.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 ./internal/task/handlers -run 'TestAgentSubscriptionsHandlersPluginRows')
bash scripts/lint-go-changed apps/backend/internal/task/handlers/agent_subscriptions_handlers.go apps/backend/internal/backendapp/gateway.go
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web exec vitest run lib/state/slices/agent-subscriptions/agent-subscriptions-slice.test.ts)
(cd apps && pnpm --filter @kandev/web typecheck && pnpm --filter @kandev/web lint)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/plugin-agent-subscriptions.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-plugin-agent-subscriptions.spec.ts)
git diff --check
```

## Files likely touched

See the scenario inputs.

## Dependencies

`04-subscriptions-panel`, `05-integrated-journey` (which creates
`agent-subscriptions-helpers.ts`) and `07-plugin-sources-host`.

## Risks

- The E2E fixture plugin must be built for the host platform before the
  run; reuse `helpers/plugin-fixture.ts` rather than a new install path.

## Parallelism

`sequential`

## Inputs

- Plugin requirement section 005. Plugin system design section Read model
  and frontend. Task system design section Frontend.
- Patterns: `helpers/plugin-fixture.ts`, task 04's row and card components.

## Results

Pending.
