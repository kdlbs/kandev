---
id: "02-agent-details"
specification_version: 1
title: "One-line row and agent details"
status: done
wave: 2
depends_on:
  - "01-agent-roster"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-002
  - REQ-AGENTS-SUBAGENT-NAVIGATION-003
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-002.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-002.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-002.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-002.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.5
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.6
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 02: One-line row and agent details

## Summary

Replace the expanding subagent card with a one-line row. Opening it shows that agent's messages in a desktop tab or a full-height phone view. This also adds the client roster and the single state function that later orders reuse.

## In scope

- Roster store, hook, live handler and reconnect reload.
- Pure state derivation and workload matching.
- Row, details component, Dockview registration, and phone Back stack.
- Pending permission and question rendering below the row.
- Copy in every locale.

## Out of scope

- Chip, summary and Agents panel.
- Messaging a subagent.

## Acceptance

- One activation opens or focuses the correct agent and never stops it.
- Permissions of a closed agent stay actionable once.
- State is identical for the row and details on every provider fixture.

## ASCII UI preview

```text
UI-02 chat row (running, finished, nothing to open)
 (o) Review auth changes   Reading auth.go     1m 12s  Open >
 [v] Map API callers       Found 14 callers    2m 03s  Open >
 [?] Lint docs             Status unknown

 A pending permission stays directly below its row:
 (o) Review auth changes   Waiting for you     1m 20s  Open >
     | Run "make test"?            [Deny] [Allow] |
```

```text
UI-03 desktop, agent tab beside the chat
+--------+------------------------+------------------+
| Agent  | Review auth changes  x |                  |
+--------+------------------------+                  |
| (o) Running  1m 12s  Explore    [Show in chat][Stop]|
|-----------------------------------------------------|
| > Prompt                                            |
| Read internal/auth/auth.go                          |
| The token check skips expired sessions...           |
| (o) Verify expiry path          Reading      Open > |
+-----------------------------------------------------+
```

UI-05 in the plan shows the phone composition.

Control order, grouping and actions are requirements. Spacing and icons are
illustrative. See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/web/lib/types/subagent-run.ts",
  "apps/web/lib/api/domains/subagent-api.ts",
  "apps/web/lib/subagents/subagent-views.ts",
  "apps/web/lib/subagents/subagent-list.ts",
  "apps/web/lib/subagents/subagent-messages.ts",
  "apps/web/lib/subagents/subagent-api.test.ts",
  "apps/web/lib/state/slices/session-runtime/session-runtime-subagents.ts",
  "apps/web/lib/state/slices/session-runtime/subagents-state.test.ts",
  "apps/web/lib/state/default-state.ts",
  "apps/web/lib/ws/handlers/subagents.test.ts",
  "apps/web/components/task/chat/subagents/open-agent.tsx",
  "apps/web/components/task/chat/subagents/open-agent.test.tsx",
  "apps/web/lib/subagents/subagent-views.test.ts",
  "apps/web/hooks/domains/session/use-subagents.ts",
  "apps/web/hooks/domains/session/use-subagents.test.tsx",
  "apps/web/hooks/domains/session/use-subagent-messages.ts",
  "apps/web/hooks/domains/session/use-subagent-messages.test.tsx",
  "apps/web/lib/types/session-events.ts",
  "apps/web/lib/state/app-state-types.ts",
  "apps/web/lib/ws/handlers/subagents.ts",
  "apps/web/lib/ws/router.ts",
  "apps/web/lib/state/slices/session-runtime/types.ts",
  "apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts",
  "apps/web/components/task/chat/subagents/agent-row-status.tsx",
  "apps/web/components/task/chat/subagents/agent-detail-panel.tsx",
  "apps/web/components/task/chat/subagents/agent-detail-panel.test.tsx",
  "apps/web/components/task/chat/messages/tool-subagent-message.tsx",
  "apps/web/components/task/chat/messages/tool-subagent-message.test.tsx",
  "apps/web/components/task/chat/messages/tool-subagent-message.nested.test.tsx",
  "apps/web/components/task/chat/messages/tool-subagent-provider-compat.test.tsx",
  "apps/web/components/task/chat/messages/tool-subagent-turn-status.test.tsx",
  "apps/web/components/task/chat/message-renderer.tsx",
  "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
  "apps/web/lib/state/dockview-extra-panel-actions.ts",
  "apps/web/lib/state/layout-manager/constants.ts",
  "apps/web/lib/state/layout-manager/renderable-components.ts",
  "apps/web/components/task/dockview-shared.tsx",
  "apps/web/components/task/dockview-panel-content.tsx",
  "apps/web/components/task/mobile/session-mobile-layout.tsx",
  "apps/web/src/locales/en/task.json",
  "apps/web/src/locales/fr/task.json",
  "apps/web/src/locales/ja/task.json",
  "apps/web/src/locales/ko/task.json",
  "apps/web/src/locales/pseudo/task.json",
  "apps/web/src/locales/pt-pt/task.json",
  "apps/web/src/locales/zh-cn/task.json",
  "apps/web/src/locales/zh-hk/task.json",
  "apps/web/src/locales/zh-tw/task.json",
  "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
  "apps/backend/internal/agent/runtime/lifecycle/events.go",
  "apps/backend/internal/agent/runtime/lifecycle/events_permission_run_owner_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_permissions.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/permission_race_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go",
  "apps/backend/internal/agentctl/server/process/manager.go",
  "apps/backend/internal/agentctl/server/process/manager_permission_test.go",
  "apps/backend/internal/agentctl/types/types.go",
  "apps/backend/internal/backendapp/adapters.go",
  "apps/backend/internal/backendapp/adapters_permission_presentation_test.go",
  "apps/backend/internal/orchestrator/background_permission_test.go",
  "apps/backend/internal/orchestrator/event_handlers_context_permission.go",
  "apps/backend/internal/orchestrator/watcher/watcher.go",
  "apps/backend/internal/task/models/models.go",
  "apps/web/components/task/chat/projected-chat.ts",
  "apps/web/components/task/chat/use-chat-panel-state.ts",
  "apps/web/components/task/chat/subagents/agent-detail-header.tsx",
  "apps/web/components/task/chat/subagents/agent-row-status.test.tsx",
  "apps/web/components/task/chat/subagents/agent-row-text.ts",
  "apps/web/components/task/chat/subagents/use-agent-latest-step.ts",
  "apps/web/components/task/chat/subagents/use-agent-latest-step.test.tsx",
  "apps/web/components/task/task-chat-panel.tsx",
  "apps/web/eslint.i18n.options.mjs",
  "apps/web/hooks/domains/session/use-session-timeline.test.ts",
  "apps/web/hooks/processed-message-filtering.ts",
  "apps/web/hooks/processed-message-filtering.test.ts",
  "apps/web/hooks/use-processed-messages.ts",
  "apps/web/lib/state/dockview-subagent-panel.test.ts",
  "apps/web/lib/subagents/agent-requests.ts",
  "apps/web/lib/subagents/agent-requests.test.ts",
  "apps/web/components/task/chat/message-list-native.tsx",
  "apps/web/components/task/chat/message-row-members.ts",
  "apps/web/components/task/chat/message-row-members.test.ts"
 ],
 "deleted": [
  "apps/web/components/task/chat/messages/subagent-meta-row.tsx",
  "apps/web/components/task/chat/messages/subagent-meta.test.ts",
  "apps/web/components/task/chat/messages/subagent-meta.ts"
 ],
 "scenarios": [
  {
   "id": "details-state",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.3"
   ],
   "setup": "provider fixtures with workload, settled, detached, ended-turn and missing-metadata launches",
   "action": "derive state and render row and details",
   "expected": "both agree; unreported outcomes are unknown and missing metadata is omitted",
   "check": "vitest subagent-views and provider-compat tests",
   "surfaces": [],
   "risk": "high",
   "cadence": "early",
   "owner": "02-agent-details"
  },
  {
   "id": "details-row",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-002.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-002.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-002.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-002.4"
   ],
   "setup": "running, finished, detail-less and permission-pending agents",
   "action": "activate by pointer and keyboard, then stream updates",
   "expected": "the right agent opens, no in-place expansion occurs, height is stable, and the permission stays actionable",
   "check": "vitest tool-subagent-message tests with rendered review",
   "surfaces": [
    "desktop/rows",
    "phone/rows"
   ],
   "owner": "02-agent-details"
  },
  {
   "id": "details-content",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.4",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.5",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.6"
   ],
   "setup": "agent with two pages, a nested agent and a failing second page",
   "action": "open twice, load older, retry, open nested, go back, stop, restore a missing agent",
   "expected": "one tab, loaded messages survive the failure, Back returns to the origin, and Stop appears only when supported",
   "check": "vitest agent-detail-panel and use-subagents tests with rendered review",
   "surfaces": [
    "desktop/details",
    "phone/details"
   ],
   "owner": "02-agent-details"
  }
 ]
}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile) && (cd apps/web && CHOKIDAR_USEPOLLING=true pnpm exec vitest run lib/subagents hooks/domains/session/use-subagents.test.tsx components/task/chat/subagents components/task/chat/messages/tool-subagent-message.test.tsx components/task/chat/messages/tool-subagent-message.nested.test.tsx components/task/chat/messages/tool-subagent-provider-compat.test.tsx components/task/chat/messages/tool-subagent-turn-status.test.tsx)
```

## Files likely touched

- `apps/web/lib/types/subagent-run.ts`
- `apps/web/lib/api/domains/subagent-api.ts`
- `apps/web/lib/subagents/subagent-views.ts`
- `apps/web/lib/subagents/subagent-list.ts`
- `apps/web/lib/subagents/subagent-messages.ts`
- `apps/web/lib/subagents/subagent-api.test.ts`
- `apps/web/lib/state/slices/session-runtime/session-runtime-subagents.ts`
- `apps/web/lib/state/slices/session-runtime/subagents-state.test.ts`
- `apps/web/lib/state/default-state.ts`
- `apps/web/lib/ws/handlers/subagents.test.ts`
- `apps/web/components/task/chat/subagents/open-agent.tsx`
- `apps/web/components/task/chat/subagents/open-agent.test.tsx`
- `apps/web/lib/subagents/subagent-views.test.ts`
- `apps/web/hooks/domains/session/use-subagents.ts`
- `apps/web/hooks/domains/session/use-subagents.test.tsx`
- `apps/web/hooks/domains/session/use-subagent-messages.ts`
- `apps/web/hooks/domains/session/use-subagent-messages.test.tsx`
- `apps/web/lib/types/session-events.ts`
- `apps/web/lib/state/app-state-types.ts`
- `apps/web/lib/ws/handlers/subagents.ts`
- `apps/web/lib/ws/router.ts`
- `apps/web/lib/state/slices/session-runtime/types.ts`
- `apps/web/lib/state/slices/session-runtime/session-runtime-slice.ts`
- `apps/web/components/task/chat/subagents/agent-row-status.tsx`
- `apps/web/components/task/chat/subagents/agent-detail-panel.tsx`
- `apps/web/components/task/chat/subagents/agent-detail-panel.test.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-message.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-message.test.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-message.nested.test.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-provider-compat.test.tsx`
- `apps/web/components/task/chat/messages/tool-subagent-turn-status.test.tsx`
- `apps/web/components/task/chat/message-renderer.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/web/lib/state/dockview-extra-panel-actions.ts`
- `apps/web/lib/state/layout-manager/constants.ts`
- `apps/web/lib/state/layout-manager/renderable-components.ts`
- `apps/web/components/task/dockview-shared.tsx`
- `apps/web/components/task/dockview-panel-content.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/backend/internal/agent/runtime/lifecycle/event_types.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/events_permission_run_owner_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_permissions.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/permission_race_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/interactions.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/child_interactions_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/manager_permission_test.go`
- `apps/backend/internal/agentctl/types/types.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/backendapp/adapters_permission_presentation_test.go`
- `apps/backend/internal/orchestrator/background_permission_test.go`
- `apps/backend/internal/orchestrator/event_handlers_context_permission.go`
- `apps/backend/internal/orchestrator/watcher/watcher.go`
- `apps/backend/internal/task/models/models.go`
- `apps/web/components/task/chat/projected-chat.ts`
- `apps/web/components/task/chat/use-chat-panel-state.ts`
- `apps/web/components/task/chat/subagents/agent-detail-header.tsx`
- `apps/web/components/task/chat/subagents/agent-row-status.test.tsx`
- `apps/web/components/task/chat/subagents/agent-row-text.ts`
- `apps/web/components/task/chat/subagents/use-agent-latest-step.ts`
- `apps/web/components/task/chat/subagents/use-agent-latest-step.test.tsx`
- `apps/web/components/task/task-chat-panel.tsx`
- `apps/web/eslint.i18n.options.mjs`
- `apps/web/hooks/domains/session/use-session-timeline.test.ts`
- `apps/web/hooks/processed-message-filtering.ts`
- `apps/web/hooks/processed-message-filtering.test.ts`
- `apps/web/hooks/use-processed-messages.ts`
- `apps/web/lib/state/dockview-subagent-panel.test.ts`
- `apps/web/lib/subagents/agent-requests.ts`
- `apps/web/lib/subagents/agent-requests.test.ts`
- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-row-members.ts`
- `apps/web/components/task/chat/message-row-members.test.ts`
- `apps/web/components/task/chat/messages/subagent-meta-row.tsx` (deleted)
- `apps/web/components/task/chat/messages/subagent-meta.test.ts` (deleted)
- `apps/web/components/task/chat/messages/subagent-meta.ts` (deleted)

## Dependencies

01-agent-roster

## Risks

- Most likely consequential failure: hiding a child permission when the expanded body goes away. The row scenario covers it.
- Search and jump-to-message paths expect nested messages in the chat DOM.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "details-state",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "dcb00810dfc5d26ad0ef751f3ebd9f5fca651d33b79cbdf525cbde568852b34b",
    "observed": "State derivation and provider compatibility tests passed. Unreported outcomes stay unknown and missing metadata is omitted.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt"
    ],
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb"
    },
    "verdict": "pass"
  },
  {
    "id": "details-row",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "dcb00810dfc5d26ad0ef751f3ebd9f5fca651d33b79cbdf525cbde568852b34b",
    "observed": "Row tests passed. The row opens the agent, does not expand, and a pending child request stays actionable below its agent, once.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt"
    ],
    "review": {
      "desktop/rows": {
        "capture": ".kandev/proof/subnav-desktop-rows.png",
        "simplicity": "One line per agent with state, title, latest step and duration.",
        "simplicity_verdict": "pass",
        "visual": "Rows align with the transcript and the request sits below its agent.",
        "visual_verdict": "pass"
      },
      "phone/rows": {
        "capture": ".kandev/proof/subnav-phone-rows.png",
        "simplicity": "The same row with a visible chevron and no extra controls.",
        "simplicity_verdict": "pass",
        "visual": "Titles truncate cleanly, no horizontal overflow, request buttons are touch sized.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-desktop-rows.png": "63802ed9a14fb25a8ae1096f34415899638961f48df69a677fc137a4dadbd90b",
      ".kandev/proof/subnav-phone-rows.png": "f8e3629a36940be944dbc352ee1d6d207f8c80edae0aa56418c108f1dda56577"
    },
    "verdict": "pass"
  },
  {
    "id": "details-content",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "dcb00810dfc5d26ad0ef751f3ebd9f5fca651d33b79cbdf525cbde568852b34b",
    "observed": "Detail panel and message tests passed. Reuse of one tab, retry after a failed page, nested Back and conditional Stop were covered. Browser approval inside the tab cleared the request in every view.",
    "evidence": [
      ".kandev/proof/subnav-web-unit.txt",
      ".kandev/proof/subnav-e2e-desktop.txt",
      ".kandev/proof/subnav-e2e-mobile.txt"
    ],
    "review": {
      "desktop/details": {
        "capture": ".kandev/proof/subnav-desktop-panel.png",
        "simplicity": "Header, collapsed prompt and transcript only.",
        "simplicity_verdict": "pass",
        "visual": "Title, waiting state, request and nested agent are legible in the tab.",
        "visual_verdict": "pass"
      },
      "phone/details": {
        "capture": ".kandev/proof/subnav-phone-details.png",
        "simplicity": "One full-height sheet with Back and Close.",
        "simplicity_verdict": "pass",
        "visual": "Header controls and request actions fit at 390 px without overflow.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-e2e-desktop.txt": "67c7cdadfe266a938b82c0f556fb4af233631f5ad20f64b04e8aa8272c7e24a2",
      ".kandev/proof/subnav-e2e-mobile.txt": "c840047b1648f493b4ed6b3127628df360741bd4ce63ef29b3582a5947a91c28",
      ".kandev/proof/subnav-desktop-panel.png": "d0762a15577e9faacb2f81db95758e304356516c366ca16ec5811ea9ac974e85",
      ".kandev/proof/subnav-phone-details.png": "35758f978f235c7a8e9639e6cdc60e64b28c57f91ff73d6c78bf724665f38643"
    },
    "verdict": "pass"
  }
]
```
