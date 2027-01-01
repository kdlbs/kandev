---
id: "06-integrated-journey"
specification_version: 1
title: "Integrated journey and public docs"
status: done
wave: 5
depends_on:
  - "01-agent-roster"
  - "02-agent-details"
  - "03-combined-chip"
  - "04-agents-panel"
  - "05-provider-subagents"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
  - REQ-AGENTS-SUBAGENT-NAVIGATION-002
  - REQ-AGENTS-SUBAGENT-NAVIGATION-003
  - REQ-AGENTS-SUBAGENT-NAVIGATION-004
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
acceptance_criteria:
  - AC-AGENTS-SUBAGENT-NAVIGATION-001.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-002.2
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-003.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.1
  - AC-AGENTS-SUBAGENT-NAVIGATION-004.3
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.4
  - AC-AGENTS-SUBAGENT-NAVIGATION-005.6
system_design:
  - ../../specs/agents/system-design/subagent-navigation.md
---

# Task 06: Integrated journey and public docs

## Summary

Prove the full journey in a browser on desktop and phone, update existing browser tests that expect the expanding card, and update the public docs.

## In scope

- One desktop and one phone journey using the mock agent through its Claude-style path.
- Updates to current subagent and background-work browser tests.
- Public docs for the chip, agent tab, Agents panel, provider coverage and new event.

## Out of scope

- Live provider calls.
- Screenshots committed to the repository.

## Acceptance

- Both journeys pass on the integrated build, including reload.
- Public docs match the shipped labels and provider results from task 05.

## ASCII UI preview

```text
UI-01 desktop, chip open above the composer
+----------------------------------------------------+
| Agents                                    View all |
| (o) Review auth changes   Reading auth.go   1m 12s >|
| (o) Map API callers       Searching         0m 40s >|
| [x] Check migrations      Failed: no access 0m 18s >|
|----------------------------------------------------|
| Background jobs                           View all |
| (o) pnpm test --watch                       3m 05s >|
| (o) make dev                                9m 41s >|
+----------------------------------------------------+
 [ 2 agents · 2 background · ! 1 failed ]
+----------------------------------------------------+
| Message the agent...                               |
+----------------------------------------------------+
```

```text
UI-05 phone: drawer          UI-05 phone: agent details
+------------------------+   +------------------------+
| Activity         Close |   | < Back                 |
| Agents        View all |   | Review auth changes    |
| (o) Review auth chan.. |   | (o) Running  1m 12s    |
|     Reading    1m 12s >|   | [Show in chat] [Stop]  |
| Background    View all |   |------------------------|
| (o) make dev  9m 41s  >|   | > Prompt               |
+------------------------+   | Read auth.go           |
 [2 agents · 1 background]   | The token check skips..|
 | Message...            |   +------------------------+
```

The plan holds UI-02 through UI-04.

Control order, grouping and actions are requirements. Spacing and icons are
illustrative. See the [full preview](plan.md#ascii-ui-preview).

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/task/service/subagent_context.go",
  "apps/backend/internal/task/service/subagent_runs.go",
  "apps/backend/internal/task/service/subagent_runs_test.go",
  "apps/backend/internal/task/repository/interface.go",
  "apps/backend/internal/task/repository/sqlite/message.go",
  "apps/backend/internal/task/service/subagent_context_test.go",
  "apps/backend/internal/task/repository/sqlite/subagent_messages.go",
  "apps/backend/internal/task/repository/sqlite/subagent_messages_test.go",
  "apps/backend/internal/task/handlers/task_handlers.go",
  "apps/backend/internal/task/handlers/subagent_handlers.go",
  "apps/backend/internal/task/handlers/subagent_handlers_test.go",
  "apps/backend/internal/events/types.go",
  "apps/backend/pkg/websocket/actions.go",
  "apps/backend/internal/gateway/websocket/session_notifications.go",
  "apps/backend/internal/gateway/websocket/session_notifications_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools_test.go",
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
  "apps/web/components/task/chat/background-work/background-work-chip.tsx",
  "apps/web/components/task/chat/background-work/background-work-summary.tsx",
  "apps/web/components/task/chat/background-work/background-work-overview.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.tsx",
  "apps/web/components/task/chat/background-work/command-wait-summary.ts",
  "apps/web/components/task/chat/background-work/command-wait-summary.test.ts",
  "apps/web/components/task/chat/background-work/background-work.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-clear-window.test.tsx",
  "apps/web/components/task/chat/subagents/agent-list.tsx",
  "apps/web/components/task/chat/subagents/agent-list.test.tsx",
  "apps/web/components/task/chat/chat-status-bar.tsx",
  "apps/web/components/task/chat/chat-status-bar.test.tsx",
  "apps/web/components/task/chat/subagents/agents-panel.tsx",
  "apps/web/components/task/chat/subagents/agents-panel.test.tsx",
  "apps/web/components/task/dockview-agents-panel-sync.ts",
  "apps/web/components/task/dockview-agents-panel-sync.test.tsx",
  "apps/web/components/task/dockview-desktop-layout.tsx",
  "apps/web/components/task/dockview-add-panel-items.tsx",
  "apps/web/components/task/dockview-add-panel-items.test.tsx",
  "apps/web/lib/local-storage.ts",
  "apps/web/e2e/tests/chat/subagent.spec.ts",
  "apps/web/e2e/tests/chat/mobile-subagent.spec.ts",
  "apps/web/e2e/tests/chat/subagent-background-work-helpers.ts",
  "apps/web/e2e/tests/chat/subagent-navigation.spec.ts",
  "apps/web/e2e/tests/chat/mobile-subagent-navigation.spec.ts",
  "apps/web/e2e/tests/task/background-work-viewer.spec.ts",
  "apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts",
  "docs/public/agents-and-profiles.md",
  "docs/public/tasks-and-workflows.md",
  "docs/public/sessions-and-review.md",
  "docs/public/websocket-api.md",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_antigravity.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/normalize.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt_suggestion.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
  "apps/backend/internal/agentctl/server/adapter/transport/compatibility/testdata/approved.json",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/antigravity_subagent_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-foreground.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/grok-subagents-background.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/antigravity-subagents.jsonl",
  "apps/backend/internal/task/service/service_events.go",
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
  "apps/web/components/task/chat/background-work/activity-summary.ts",
  "apps/web/components/task/chat/background-work/activity-summary.test.ts",
  "apps/web/components/task/chat/background-work/background-work-agent-list-drawer.tsx",
  "apps/web/components/task/chat/background-work/background-work-combined.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-panel-touch-targets.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-subagent.test.tsx",
  "apps/web/components/task/chat/background-work/background-work-summary-surface.tsx",
  "apps/web/components/task/mobile/mobile-plugin-panel-lifecycle.ts",
  "apps/web/components/task/mobile/mobile-task-view-switcher.tsx",
  "apps/web/components/task/mobile/mobile-task-view-switcher.test.tsx",
  "apps/web/components/task/mobile/plugin-panel-picker.tsx",
  "apps/web/components/task/mobile/plugin-panel-picker.test.tsx",
  "apps/web/components/task/mobile/session-mobile-layout.test.tsx",
  "apps/web/lib/agents-panel-storage.ts",
  "apps/web/lib/local-storage.test.ts",
  "apps/web/lib/state/dockview-agents-panel.test.ts",
  "apps/web/lib/state/dockview-store.ts",
  "apps/web/lib/state/slices/ui/types.ts",
  "apps/web/lib/state/store-overrides.ts",
  "apps/web/scripts/vitest-reviewed-projects.json",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/subagent_failure_test.go",
  "apps/backend/cmd/mock-agent/emitter.go",
  "apps/backend/cmd/mock-agent/scenarios.go",
  "apps/web/e2e/helpers/claude-shell-identity.ts",
  "apps/web/e2e/tests/chat/conversation-first-journeys.ts",
  "apps/web/e2e/tests/chat/panel-return.ts",
  "apps/web/e2e/tests/task/background-work-process-end.helpers.ts",
  "apps/web/e2e/tests/task/background-work-snapshot.helpers.ts",
  "apps/web/e2e/tests/task/claude-background-terminal-exit.helpers.ts",
  "apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts",
  "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
  "apps/web/e2e/tests/task/omp-background-work.helpers.ts",
  "apps/web/e2e/tests/task/omp-background-work.spec.ts",
  "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
  "apps/web/e2e/tests/task/wakeup-hold-helpers.ts",
  "apps/backend/cmd/mock-agent/scenarios_agent_team.go",
  "apps/web/components/task/chat/message-list-native.tsx",
  "apps/web/components/task/chat/message-row-members.ts",
  "apps/web/components/task/chat/message-row-members.test.ts",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_frames.go",
  "docs/specs/agents/README.md",
  "docs/specs/agents/requirements/background-work.md",
  "docs/specs/agents/system-design/background-work.md",
  "docs/specs/ui/requirements/compact-chat-activity.md",
  "docs/specs/ui/requirements/subagent-observability.md"
 ],
 "deleted": [
  "apps/web/components/task/chat/messages/subagent-meta-row.tsx",
  "apps/web/components/task/chat/messages/subagent-meta.test.ts",
  "apps/web/components/task/chat/messages/subagent-meta.ts"
 ],
 "scenarios": [
  {
   "id": "subagent-navigation-journey",
   "ac": [
    "AC-AGENTS-SUBAGENT-NAVIGATION-001.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-002.2",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-003.4",
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.1",
    "AC-AGENTS-SUBAGENT-NAVIGATION-004.3",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.4",
    "AC-AGENTS-SUBAGENT-NAVIGATION-005.6"
   ],
   "setup": "mock session with two running agents, one nested agent, one failure, one job and a pending child permission",
   "action": "open from row, chip and panel; answer the permission; close the panel; finish; reload; repeat on a phone",
   "expected": "the same agent and state appear in every view, the closed panel stays closed, no agent is duplicated, and phone Back returns to the origin",
   "check": "Playwright subagent-navigation and mobile-subagent-navigation specs with rendered review",
   "surfaces": [
    "desktop/chip",
    "desktop/details",
    "desktop/panel",
    "phone/drawer",
    "phone/details"
   ],
   "cadence": "integrated",
   "owner": "06-integrated-journey"
  }
 ]
}
```

## Verification

```bash
unset "${!KANDEV_FEATURES_@}"
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/chat/subagent-navigation.spec.ts tests/chat/subagent.spec.ts tests/task/background-work-viewer.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome -- tests/chat/mobile-subagent-navigation.spec.ts tests/chat/mobile-subagent.spec.ts tests/task/mobile-background-work-viewer.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/web/e2e/tests/chat/subagent.spec.ts`
- `apps/web/e2e/tests/chat/mobile-subagent.spec.ts`
- `apps/web/e2e/tests/chat/subagent-background-work-helpers.ts`
- `apps/web/e2e/tests/chat/subagent-navigation.spec.ts`
- `apps/web/e2e/tests/chat/mobile-subagent-navigation.spec.ts`
- `apps/web/e2e/tests/task/background-work-viewer.spec.ts`
- `apps/web/e2e/tests/task/mobile-background-work-viewer.spec.ts`
- `docs/public/agents-and-profiles.md`
- `docs/public/tasks-and-workflows.md`
- `docs/public/sessions-and-review.md`
- `docs/public/websocket-api.md`
- `apps/backend/cmd/mock-agent/emitter.go`
- `apps/backend/cmd/mock-agent/scenarios.go`
- `apps/web/e2e/helpers/claude-shell-identity.ts`
- `apps/web/e2e/tests/chat/conversation-first-journeys.ts`
- `apps/web/e2e/tests/chat/panel-return.ts`
- `apps/web/e2e/tests/task/background-work-process-end.helpers.ts`
- `apps/web/e2e/tests/task/background-work-snapshot.helpers.ts`
- `apps/web/e2e/tests/task/claude-background-terminal-exit.helpers.ts`
- `apps/web/e2e/tests/task/claude-monitor-lifecycle.helpers.ts`
- `apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts`
- `apps/web/e2e/tests/task/omp-background-work.helpers.ts`
- `apps/web/e2e/tests/task/omp-background-work.spec.ts`
- `apps/web/e2e/tests/task/opencode-background-work.spec.ts`
- `apps/web/e2e/tests/task/wakeup-hold-helpers.ts`
- `apps/backend/cmd/mock-agent/scenarios_agent_team.go`
- `apps/web/components/task/chat/message-list-native.tsx`
- `apps/web/components/task/chat/message-row-members.ts`
- `apps/web/components/task/chat/message-row-members.test.ts`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/grok_child_frames.go`
- `docs/specs/agents/README.md`
- `docs/specs/agents/requirements/background-work.md`
- `docs/specs/agents/system-design/background-work.md`
- `docs/specs/ui/requirements/compact-chat-activity.md`
- `docs/specs/ui/requirements/subagent-observability.md`
- `apps/web/components/task/chat/messages/subagent-meta-row.tsx` (deleted)
- `apps/web/components/task/chat/messages/subagent-meta.test.ts` (deleted)
- `apps/web/components/task/chat/messages/subagent-meta.ts` (deleted)

## Dependencies

01-agent-roster, 02-agent-details, 03-combined-chip, 04-agents-panel, 05-provider-subagents

## Risks

- Existing browser tests assert the expanding card and agents inside the background chip. Change only the assertions that this design supersedes.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/agents/requirements/subagent-navigation.md)
- [System design](../../specs/agents/system-design/subagent-navigation.md)

## Results

```json
[
  {
    "id": "subagent-navigation-journey",
    "attempt": 1,
    "revision": "acd8e0c84b3be91f868562d8ef7cc538a88ccfef + working tree",
    "digest": "2cbe3d79e11b44aabc56e32411a9241b91de3cb1fb1c1bdaa4ffde0c2ba799bb",
    "observed": "Desktop and phone Playwright journeys passed on the final build. The same agent and state appeared in every view, approval cleared everywhere, the closed panel stayed closed and reload created no duplicates.",
    "evidence": [
      ".kandev/proof/subnav-e2e-desktop.txt",
      ".kandev/proof/subnav-e2e-mobile.txt",
      ".kandev/proof/subnav-web-unit.txt",
      ".kandev/proof/subnav-go-service.txt"
    ],
    "review": {
      "desktop/chip": {
        "capture": ".kandev/proof/subnav-desktop-rows.png",
        "simplicity": "One chip replaces separate indicators.",
        "simplicity_verdict": "pass",
        "visual": "Counts match the rows.",
        "visual_verdict": "pass"
      },
      "desktop/details": {
        "capture": ".kandev/proof/subnav-desktop-panel.png",
        "simplicity": "Header, prompt and transcript only.",
        "simplicity_verdict": "pass",
        "visual": "Request and nested agent are legible.",
        "visual_verdict": "pass"
      },
      "desktop/panel": {
        "capture": ".kandev/proof/subnav-desktop-panel.png",
        "simplicity": "One tab in the existing right group.",
        "simplicity_verdict": "pass",
        "visual": "List and open tab show the same state.",
        "visual_verdict": "pass"
      },
      "phone/drawer": {
        "capture": ".kandev/proof/subnav-phone-drawer.png",
        "simplicity": "One drawer with two sections.",
        "simplicity_verdict": "pass",
        "visual": "Content fits and targets are touch sized.",
        "visual_verdict": "pass"
      },
      "phone/details": {
        "capture": ".kandev/proof/subnav-phone-details.png",
        "simplicity": "One full-height sheet.",
        "simplicity_verdict": "pass",
        "visual": "Back, Close and request actions fit.",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      ".kandev/proof/subnav-e2e-desktop.txt": "67c7cdadfe266a938b82c0f556fb4af233631f5ad20f64b04e8aa8272c7e24a2",
      ".kandev/proof/subnav-e2e-mobile.txt": "c840047b1648f493b4ed6b3127628df360741bd4ce63ef29b3582a5947a91c28",
      ".kandev/proof/subnav-web-unit.txt": "0a65bf316034223aaa6649f89dbb157ebe214b196e8132c88cb73341137d94cb",
      ".kandev/proof/subnav-go-service.txt": "ca80619b1a9794ab18d2df5ad92d7fa668e8a35495e1f3d7f5e45321b9f0bab8",
      ".kandev/proof/subnav-desktop-rows.png": "63802ed9a14fb25a8ae1096f34415899638961f48df69a677fc137a4dadbd90b",
      ".kandev/proof/subnav-desktop-panel.png": "d0762a15577e9faacb2f81db95758e304356516c366ca16ec5811ea9ac974e85",
      ".kandev/proof/subnav-phone-drawer.png": "96d0c744d4d322bc2bbab7456dd7e7e12a1814316f4981ee2601a0a229c854f9",
      ".kandev/proof/subnav-phone-details.png": "35758f978f235c7a8e9639e6cdc60e64b28c57f91ff73d6c78bf724665f38643"
    },
    "verdict": "pass"
  }
]
```
