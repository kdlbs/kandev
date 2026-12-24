---
id: "02-setup-task"
specification_version: 1
title: "Propose a setup from an agent task"
status: done
wave: 2
depends_on:
  - "01-saved-setup"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-002
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-003
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.1
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.2
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.3
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.4
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.5
  - AC-EXECUTORS-ENVIRONMENT-SETUP-002.6
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.1
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.2
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.3
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.4
  - AC-EXECUTORS-ENVIRONMENT-SETUP-003.5
  - AC-EXECUTORS-ENVIRONMENT-SETUP-007.2
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 02: Propose a setup from an agent task

## Summary

Start a setup task from the profile page, let its agent submit a proposal, and let the user review it. Approval saves the exact proposal until order 03 adds the clean check.

## In scope

- Run table, trusted task origin, launch and cancel routes, setup prompt and one active run per profile.
- The `environment-setup` capability and `propose_environment_setup_kandev` with per-call authorization.
- Setup dialog, task panel, script difference, secret selection, request changes and approval by digest.
- Exclusion of the new origin from boards, quick-chat restore and history.

## Out of scope

- Clean checks and running the selected agent tests. The dialog stores the agent selection for order 04.

## Acceptance

- A mock agent submits a proposal that the user approves, and the next task uses it.
- No other task, prompt or client can list or call the tool, and no tool can approve.
- Changed content or a missing secret prevents approval.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-02: Start setup

Set up with an agent on the profile page. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-002.2, AC-EXECUTORS-ENVIRONMENT-SETUP-002.3, AC-EXECUTORS-ENVIRONMENT-SETUP-004.6, AC-EXECUTORS-ENVIRONMENT-SETUP-005.2.

```text
Desktop dialog
+ Set up Cloud dev ------------------------------------ [x] +
| Repositories                                              |
| [kandev v] [main v] [x]                                   |
| [docs-site v] [main v] [x]                                |
| [+ Add repository]                                        |
| Agent that does the setup                                 |
| [Claude Opus v]  Credentials ready                        |
| Agents to test   A test prompt uses a little quota        |
| From workflow: Feature                                    |
| [x] Codex        Ready                                    |
| [x] OpenCode     No credentials      [Add credentials]    |
| Extra instructions (optional)                             |
| [                                                       ] |
|                                 [Cancel]  [Start setup]   |
+-----------------------------------------------------------+

Phone: full height, body scrolls, footer fixed
+ < Set up Cloud dev +
| Repositories       |
| [kandev v]         |
| [main v]       [x] |
| [+ Add repository] |
| Agent for setup    |
| [Claude Opus v]    |
| Agents to test     |
| [x] Codex    Ready |
| ...scrolls...      |
+--------------------+
| [Start setup     ] |
+--------------------+
```

### UI-03: Review a proposal

The Environment setup panel in the setup task. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-003.1, AC-EXECUTORS-ENVIRONMENT-SETUP-003.2, AC-EXECUTORS-ENVIRONMENT-SETUP-003.3, AC-EXECUTORS-ENVIRONMENT-SETUP-003.4, AC-EXECUTORS-ENVIRONMENT-SETUP-004.6.

```text
Desktop: chat on the left, panel on the right
+ Chat ----------+ Environment setup ----------------------+
| I installed Go | Agent setup > Your review > Clean check  |
| and Node, then | > Saved                                  |
| ran tests in   | [Shared tools] [kandev] [docs-site]      |
| both repos.    | + mise install go@1.26 node@24           |
|                | + corepack enable                        |
|                | Check: make test-short                   |
|                | Secret needed: NPM_TOKEN [Choose secret] |
|                | Next: runs in a new sandbox, then saves  |
|                | [Request changes]  [Approve and check]   |
+----------------+------------------------------------------+

Phone: panel is a task view, footer fixed
+ [Chat] [Setup] ... +
| Step 2 of 4        |
| Your review        |
| [Shared tools v]   |
| + mise install ... |
| Secret: NPM_TOKEN  |
| [Choose secret   ] |
+--------------------+
| [Request changes ] |
| [Approve & check ] |
+--------------------+
```

Control order, grouping, primary actions and the fixed phone footers are required.
Names, times and spacing are illustrative. Copy is localized.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/environment_setup_scenario.go",
    "apps/backend/cmd/mock-agent/handler.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_profile_check.go",
    "apps/backend/internal/agent/runtime/lifecycle/agent_profile_check_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/agentctl_command.go",
    "apps/backend/internal/agent/runtime/lifecycle/agentctl_command_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_config_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/env_preparer.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_setup_launch_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_plugin_credentials.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_selected_auth.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch_prepare_events_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/state_layout.go",
    "apps/backend/internal/agent/runtime/lifecycle/types.go",
    "apps/backend/internal/agent/runtime/lifecycle/utility.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/environment_setup.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/backendapp/types.go",
    "apps/backend/internal/backendapp/worktree.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/environmentsetup/agent_checks.go",
    "apps/backend/internal/environmentsetup/checks.go",
    "apps/backend/internal/environmentsetup/checks_test.go",
    "apps/backend/internal/environmentsetup/handlers.go",
    "apps/backend/internal/environmentsetup/launch.go",
    "apps/backend/internal/environmentsetup/prompt.go",
    "apps/backend/internal/environmentsetup/proposals.go",
    "apps/backend/internal/environmentsetup/readiness.go",
    "apps/backend/internal/environmentsetup/recovery.go",
    "apps/backend/internal/environmentsetup/runs.go",
    "apps/backend/internal/environmentsetup/service.go",
    "apps/backend/internal/environmentsetup/service_runs_test.go",
    "apps/backend/internal/environmentsetup/service_test.go",
    "apps/backend/internal/environmentsetup/start.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/executor_notifications.go",
    "apps/backend/internal/gateway/websocket/task_notifications.go",
    "apps/backend/internal/gateway/websocket/task_notifications_test.go",
    "apps/backend/internal/mcp/handlers/environment_setup.go",
    "apps/backend/internal/mcp/handlers/environment_setup_test.go",
    "apps/backend/internal/mcp/handlers/handlers.go",
    "apps/backend/internal/mcp/profile/builtin_catalog.go",
    "apps/backend/internal/mcp/profile/profile.go",
    "apps/backend/internal/mcp/server/core_registration.go",
    "apps/backend/internal/mcp/server/environment_setup.go",
    "apps/backend/internal/mcp/server/environment_setup_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/executor/environment_setup.go",
    "apps/backend/internal/orchestrator/executor/executor.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_setup_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction.go",
    "apps/backend/internal/orchestrator/executor/executor_interaction_test.go",
    "apps/backend/internal/orchestrator/executor/executor_state.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/setup_failure_toast_test.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/task/handlers/agent_readiness.go",
    "apps/backend/internal/task/handlers/task_agent_readiness_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_ws_handlers.go",
    "apps/backend/internal/task/models/environment_setup.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/quick_chat_history.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup_runs.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup_test.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
    "apps/backend/internal/task/service/service_requests.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_task_environments.go",
    "apps/backend/internal/task/service/service_task_environments_test.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/app/settings/executors/[profileId]/page.tsx",
    "apps/web/components/settings/environment-setup/agent-results-table.test.tsx",
    "apps/web/components/settings/environment-setup/agent-results-table.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-actions.ts",
    "apps/web/components/settings/environment-setup/environment-setup-options.ts",
    "apps/web/components/settings/environment-setup/environment-setup-overview.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-section-actions.ts",
    "apps/web/components/settings/environment-setup/environment-setup-section-dialogs.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-section-model.ts",
    "apps/web/components/settings/environment-setup/environment-setup-section-parts.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-section-review.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-section.test.tsx",
    "apps/web/components/settings/environment-setup/environment-setup-section.tsx",
    "apps/web/components/settings/environment-setup/setup-script-editor-fields.tsx",
    "apps/web/components/settings/environment-setup/setup-script-editor.tsx",
    "apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx",
    "apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx",
    "apps/web/components/settings/environment-setup/start-setup-dialog-hooks.ts",
    "apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx",
    "apps/web/components/settings/environment-setup/start-setup-dialog.tsx",
    "apps/web/components/settings/environment-setup/use-agent-credential-states.ts",
    "apps/web/components/settings/environment-setup/use-environment-setup-section-model.ts",
    "apps/web/components/settings/environment-setup/use-environment-setup.ts",
    "apps/web/components/settings/environment-setup/use-setup-script-editor.ts",
    "apps/web/components/settings/profile-edit/profile-runtime-sections.tsx",
    "apps/web/components/settings/profile-edit/remote-credentials-card.tsx",
    "apps/web/components/task-create-dialog-agent-readiness-hook.test.ts",
    "apps/web/components/task-create-dialog-agent-readiness-rows.tsx",
    "apps/web/components/task-create-dialog-agent-readiness.test.ts",
    "apps/web/components/task-create-dialog-agent-readiness.ts",
    "apps/web/components/task-create-dialog-composition.test.tsx",
    "apps/web/components/task-create-dialog-creation-retry.test.tsx",
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-prop-builders.ts",
    "apps/web/components/task-create-dialog-setup.test.ts",
    "apps/web/components/task-create-dialog-setup.ts",
    "apps/web/components/task-create-dialog-submit.test.tsx",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog.test.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task/dockview-desktop-layout.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/components/task/environment-setup/clean-check-progress.tsx",
    "apps/web/components/task/environment-setup/proposal-review.tsx",
    "apps/web/components/task/environment-setup/setup-panel.test.tsx",
    "apps/web/components/task/environment-setup/setup-panel.tsx",
    "apps/web/components/task/environment-setup/setup-stage-progress.tsx",
    "apps/web/components/task/environment-setup/use-environment-setup-task.ts",
    "apps/web/components/task/file-browser-content-area.tsx",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-load-state.test.tsx",
    "apps/web/components/task/file-browser-load-state.tsx",
    "apps/web/components/task/file-browser-parts.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/mobile/mobile-task-view-switcher.tsx",
    "apps/web/components/task/mobile/plugin-panel-picker.tsx",
    "apps/web/components/task/mobile/session-mobile-layout.tsx",
    "apps/web/components/task/passthrough-terminal.tsx",
    "apps/web/e2e/helpers/environment-setup.ts",
    "apps/web/e2e/tests/docker/environment-setup.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-agent-journey.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-agent.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-agents.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-check.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup-journey.spec.ts",
    "apps/web/e2e/tests/settings/environment-setup.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup-agent.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup-agents.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup-check.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup-journey.spec.ts",
    "apps/web/e2e/tests/settings/mobile-environment-setup.spec.ts",
    "apps/web/e2e/tests/task/create-task-agent-readiness.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-agent-readiness.spec.ts",
    "apps/web/lib/api/domains/environment-setup-api.ts",
    "apps/web/lib/session-environment-ended.ts",
    "apps/web/lib/settings-discovery/dynamic-targets.ts",
    "apps/web/lib/settings/environment-setup-errors.ts",
    "apps/web/lib/settings/executor-settings-routes.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/default-state.ts",
    "apps/web/lib/state/dockview-extra-panel-actions.ts",
    "apps/web/lib/state/dockview-layout-builders.ts",
    "apps/web/lib/state/dockview-panel-actions-extra.test.ts",
    "apps/web/lib/state/dockview-panel-actions.ts",
    "apps/web/lib/state/dockview-store.ts",
    "apps/web/lib/state/layout-manager/constants.ts",
    "apps/web/lib/state/layout-manager/renderable-components.ts",
    "apps/web/lib/state/slices/environment-setup/environment-setup-slice.ts",
    "apps/web/lib/state/slices/environment-setup/types.ts",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/lib/state/slices/index.ts",
    "apps/web/lib/state/slices/ui/types.ts",
    "apps/web/lib/state/store.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/ws/handlers/executor-profiles.ts",
    "apps/web/src/locales/en/executors.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/fr/executors.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/executors.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/executors.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/executors.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/executors.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/executors.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/executors.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/executors.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/decisions/2026-12-22-remote-environment-setup-stage.md",
    "docs/public/coverage.json",
    "docs/public/executors.md",
    "docs/specs/executors/requirements/environment-setup.md",
    "docs/specs/executors/system-design/environment-setup.md"
  ],
  "scenarios": [
    {
      "id": "tool-authority",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.6",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.5"
      ],
      "owner": "02-setup-task",
      "setup": "setup task, ordinary task, subtask, cancelled run, external client, user without repository access",
      "action": "list tools and call proposal and approval routes",
      "expected": "only the active setup task proposes, only for its profile; others are refused without details",
      "check": "go test mcp and environmentsetup",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "proposal-integrity",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.2",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.3",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.4"
      ],
      "owner": "02-setup-task",
      "setup": "open proposal, bound secret, concurrent replacement",
      "action": "submit a script containing the secret value, approve an old digest, approve twice",
      "expected": "value rejected and not repeated; old digest refused; one approval wins",
      "check": "go test environmentsetup",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "start-guards",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.3",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.5"
      ],
      "owner": "02-setup-task",
      "setup": "agent without credentials; profile with an active run",
      "action": "start setup",
      "expected": "no task or sandbox is created; the active run is offered",
      "check": "go test environmentsetup",
      "surfaces": []
    },
    {
      "id": "agent-proposal",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.1",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.2",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-002.4",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.1",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.2",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-003.4",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-007.2"
      ],
      "owner": "02-setup-task",
      "setup": "new mock_remote profile, two repositories, scripted mock agent",
      "action": "start setup, request changes, choose a secret, reload, approve, start a task",
      "expected": "second proposal replaces the first; panel survives reload; next task has both markers",
      "check": "managed Playwright and UI review",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run each scenario above and record its observed effect. High-risk scenarios come first.

For scenarios with surfaces, inspect 1440x900 and Pixel 5 for order, wrapping, focus,
keyboard and touch reach. In a fresh checkout, install dependencies first.

```bash
pnpm --dir apps install --frozen-lockfile
(cd apps/backend && go test -trimpath -run 'EnvironmentSetup' ./internal/environmentsetup ./internal/mcp/profile ./internal/mcp/server ./internal/mcp/handlers ./internal/orchestrator/executor ./internal/task/repository/sqlite ./internal/task/models)
(cd apps/backend && go test -trimpath -run 'Catalog|Registration|Packages' ./internal/mcp/server ./internal/mcp/profile)
pnpm --dir apps/web exec vitest run components/settings/environment-setup components/task/environment-setup
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/environment-setup-agent.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-environment-setup-agent.spec.ts
```

## Files likely touched

- `apps/backend/internal/environmentsetup/service.go`
- `apps/backend/internal/environmentsetup/runs.go`
- `apps/backend/internal/environmentsetup/runs_test.go`
- `apps/backend/internal/environmentsetup/proposals.go`
- `apps/backend/internal/environmentsetup/proposals_test.go`
- `apps/backend/internal/environmentsetup/prompt.go`
- `apps/backend/internal/environmentsetup/handlers.go`
- `apps/backend/internal/environmentsetup/handlers_test.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/models/quick_chat_history.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/task.go`
- `apps/backend/internal/task/service/service_requests.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/mcp/profile/profile.go`
- `apps/backend/internal/mcp/profile/builtin_catalog.go`
- `apps/backend/internal/mcp/server/core_registration.go`
- `apps/backend/internal/mcp/server/environment_setup.go`
- `apps/backend/internal/mcp/server/environment_setup_test.go`
- `apps/backend/internal/mcp/handlers/environment_setup.go`
- `apps/backend/internal/mcp/handlers/environment_setup_test.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/backendapp/orchestrator.go`
- `apps/backend/internal/backendapp/environment_setup.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/web/components/settings/environment-setup/environment-setup-section.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog.tsx`
- `apps/web/components/settings/environment-setup/start-setup-dialog.test.tsx`
- `apps/web/components/settings/environment-setup/use-environment-setup.ts`
- `apps/web/components/task/environment-setup/setup-panel.tsx`
- `apps/web/components/task/environment-setup/setup-panel.test.tsx`
- `apps/web/components/task/environment-setup/proposal-review.tsx`
- `apps/web/components/task/dockview-panel-content.tsx`
- `apps/web/components/task/mobile/session-mobile-layout.tsx`
- `apps/web/e2e/tests/settings/environment-setup-agent.spec.ts`
- `apps/web/e2e/tests/settings/mobile-environment-setup-agent.spec.ts`
- `apps/web/e2e/helpers/environment-setup.ts`
- `docs/public/coverage.json`
- `apps/web/src/locales/en/executors.json`
- `apps/web/src/locales/fr/executors.json`
- `apps/web/src/locales/ja/executors.json`
- `apps/web/src/locales/ko/executors.json`
- `apps/web/src/locales/pseudo/executors.json`
- `apps/web/src/locales/pt-pt/executors.json`
- `apps/web/src/locales/zh-cn/executors.json`
- `apps/web/src/locales/zh-hk/executors.json`
- `apps/web/src/locales/zh-tw/executors.json`

## Dependencies

- [01-saved-setup](task-01-saved-setup.md)

## Risks

- Ephemeral tasks normally open in Quick Chat. Confirm first that the full task page and its panels work for one before building the panel.
- A new origin can leak into lists that filter by existing origins. Cover each query that already excludes automation runs.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/executors/requirements/environment-setup.md)
- [Setup run](../../specs/executors/system-design/environment-setup.md#setup-run), [proposal](../../specs/executors/system-design/environment-setup.md#proposal-and-approval) and [security](../../specs/executors/system-design/environment-setup.md#security). Patterns: `publish_review_findings_kandev`, `coordinator_propose.go`.

## Results

```json
[
  {
    "id": "tool-authority",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d6f8418faea87cf029767961f1682c8a9b600193b230587ba47b16a223e16faf",
    "observed": "MCP server TestEnvironmentSetup* and MCP handlers TestProposeEnvironmentSetup* plus the environmentsetup service suite passed: proposal capability is granted only to the authorized active setup run/session/task, other callers and clients are refused without details, and run proposals do not require admin.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1"
    }
  },
  {
    "id": "proposal-integrity",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d6f8418faea87cf029767961f1682c8a9b600193b230587ba47b16a223e16faf",
    "observed": "environmentsetup service tests passed: digest tracks scripts/checks/secret names, secret values are rejected/redacted, stale digest approval is refused, concurrent open replacement is guarded, required secret bindings are validated, and manual script edits/source revisions are refused while a setup run is active.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1"
    }
  },
  {
    "id": "start-guards",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d6f8418faea87cf029767961f1682c8a9b600193b230587ba47b16a223e16faf",
    "observed": "environmentsetup start-run tests passed: missing or invalid agent credentials are rejected before task creation, admin gate remains for restricted executors, an active run is returned as run_active, and the UI replace/cancel flow is covered.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1"
    }
  },
  {
    "id": "agent-proposal",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d6f8418faea87cf029767961f1682c8a9b600193b230587ba47b16a223e16faf",
    "observed": "Unmocked desktop chromium agent journey passed: setup agent proposed first setup, failed clean check exposed output, agent received failure and proposed corrected setup, approval from the setup task page saved it, the setup run finished, its session stopped, its environment was released, and the setup task stayed available with its Saved panel and profile link after reload. Proposal review, start dialog, request-changes visibility and phone layout specs passed; manual proposal reload persisted. Captures reviewed on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-02-start-dialog.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-03-open-proposal.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-02-start-dialog.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-03-open-proposal.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-03-open-proposal.png",
        "simplicity": "Matches the flat card layout and shared stage hierarchy: clear primary action, no nested duplicate stage bars, grouped rows and consistent control order.",
        "visual": "Reviewed at 1440x900 desktop or Pixel 5 phone: text wraps without clipping or horizontal overflow, actions remain reachable and touch sizes meet the 44px target on phone."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-03-open-proposal.png",
        "simplicity": "Matches the flat card layout and shared stage hierarchy: clear primary action, no nested duplicate stage bars, grouped rows and consistent control order.",
        "visual": "Reviewed at 1440x900 desktop or Pixel 5 phone: text wraps without clipping or horizontal overflow, actions remain reachable and touch sizes meet the 44px target on phone."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log": "a8bebb47cb2edb34f2a6143434a0fcf7ea918d28262b26d1065bdbccf91cb5fc",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log": "90ef57c9ce9989640a9f302dd82d8196f98200626b45e4ff03b0c3b92d456a67",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-02-start-dialog.png": "1fbeb1614b4de878ec7eff65172a872d207a4b68f0f9ff632e77a4257778f369",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-03-open-proposal.png": "187b41749ea7d7d6d1cfe2160d1a64505ba6eeebc561428d3e04db5b603aac60",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-02-start-dialog.png": "75efdbc608326475e74dcc10867fc7c39271b9a77676a035e55ee62ceefbe530",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-03-open-proposal.png": "83d9e7438f8715c9da1f4a1fad02ea46a36c7a48ae1b8ec24f496dd8f7544325"
    }
  },
  {
    "id": "tool-authority",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "160ac4620728200a2d7526cda04e9d69f8487ce2e3c045b480bb64528e8321ce",
    "observed": "MCP server/handler and executor authorization tests passed for setup-run scoped proposal access and denial to other tasks or clients.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "proposal-integrity",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "160ac4620728200a2d7526cda04e9d69f8487ce2e3c045b480bb64528e8321ce",
    "observed": "Environment setup and SQLite tests passed for content digests, secret redaction, stale approval refusal, active-run edit guards and required secret bindings.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.MvV3wb6W.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.MvV3wb6W.log": "891736a5d967a146afdf440efd6606fd488bd88776c20f4ecd2cb6c1fc706e82",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "start-guards",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "160ac4620728200a2d7526cda04e9d69f8487ce2e3c045b480bb64528e8321ce",
    "observed": "Backend setup/readiness tests and desktop/mobile E2E passed for credential and active-run start guards, replacement flow and task creation readiness.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "agent-proposal",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "160ac4620728200a2d7526cda04e9d69f8487ce2e3c045b480bb64528e8321ce",
    "observed": "Desktop and phone E2E passed for the setup proposal flow, review actions and request-changes states. Captures were reviewed at both viewport sizes.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity": "The setup card and task panel keep the controls in a clear order, with review and check progress easy to find.",
        "visual": "Reviewed at 1440x900; text and controls fit without clipping, and the task panel remains beside the conversation."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7"
    }
  },
  {
    "id": "tool-authority",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "5ca07ffa43ba7fef7c978ec73a72b27de975e92f8b12264e6a503c88b9d6cc7e",
    "observed": "MCP server/handler and executor authorization tests passed for setup-run scoped proposal access and denial to other tasks or clients.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "proposal-integrity",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "5ca07ffa43ba7fef7c978ec73a72b27de975e92f8b12264e6a503c88b9d6cc7e",
    "observed": "Environment setup and SQLite tests passed for content digests, secret redaction, stale approval refusal, active-run edit guards and required secret bindings.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.MvV3wb6W.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.MvV3wb6W.log": "891736a5d967a146afdf440efd6606fd488bd88776c20f4ecd2cb6c1fc706e82",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "start-guards",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "5ca07ffa43ba7fef7c978ec73a72b27de975e92f8b12264e6a503c88b9d6cc7e",
    "observed": "Backend setup/readiness tests and desktop/mobile E2E passed for credential and active-run start guards, replacement flow and task creation readiness.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "agent-proposal",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "5ca07ffa43ba7fef7c978ec73a72b27de975e92f8b12264e6a503c88b9d6cc7e",
    "observed": "Desktop and phone E2E passed for the setup proposal flow, review actions and request-changes states. Captures were reviewed at both viewport sizes.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity": "The setup card and task panel keep the controls in a clear order, with review and check progress easy to find.",
        "visual": "Reviewed at 1440x900; text and controls fit without clipping, and the task panel remains beside the conversation."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7"
    }
  },
  {
    "id": "tool-authority",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "a386a80fc8d20007f4ea0c9adceafa572081561f5c4d264f31aae6e8b49aa0d8",
    "observed": "Environment setup and MCP handler, profile and server packages passed under the race detector.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "proposal-integrity",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "a386a80fc8d20007f4ea0c9adceafa572081561f5c4d264f31aae6e8b49aa0d8",
    "observed": "Environment setup package race tests passed for proposal validation and save integrity.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "start-guards",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "a386a80fc8d20007f4ea0c9adceafa572081561f5c4d264f31aae6e8b49aa0d8",
    "observed": "Environment setup and MCP package tests passed with the persisted run guards in place.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "agent-proposal",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "a386a80fc8d20007f4ea0c9adceafa572081561f5c4d264f31aae6e8b49aa0d8",
    "observed": "Desktop and mobile setup journeys passed through agent proposal and review.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "tool-authority",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "8c7469fffcbfaf48d81bdf48ae03b867d0fa2e37a53e831e766e1065030d5185",
    "observed": "Environment setup and MCP handler, profile and server packages passed under the race detector.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "proposal-integrity",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "8c7469fffcbfaf48d81bdf48ae03b867d0fa2e37a53e831e766e1065030d5185",
    "observed": "Environment setup package race tests passed for proposal validation and save integrity.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "start-guards",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "8c7469fffcbfaf48d81bdf48ae03b867d0fa2e37a53e831e766e1065030d5185",
    "observed": "Environment setup and MCP package tests passed with the persisted run guards in place.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "agent-proposal",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "8c7469fffcbfaf48d81bdf48ae03b867d0fa2e37a53e831e766e1065030d5185",
    "observed": "Desktop and mobile setup journeys passed through agent proposal and review.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "tool-authority",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "d70cc0f203dd07d6ff19478895648fab678b1d8ca6d98572f5f744205c4aefd2",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "proposal-integrity",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "d70cc0f203dd07d6ff19478895648fab678b1d8ca6d98572f5f744205c4aefd2",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "start-guards",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "d70cc0f203dd07d6ff19478895648fab678b1d8ca6d98572f5f744205c4aefd2",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "agent-proposal",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "d70cc0f203dd07d6ff19478895648fab678b1d8ca6d98572f5f744205c4aefd2",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "tool-authority",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "3c0b9e1da5acb63e7b13f86adc4828981107d3919b21bfc24bd47b30b83ed996",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "proposal-integrity",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "3c0b9e1da5acb63e7b13f86adc4828981107d3919b21bfc24bd47b30b83ed996",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "start-guards",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "3c0b9e1da5acb63e7b13f86adc4828981107d3919b21bfc24bd47b30b83ed996",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "agent-proposal",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "3c0b9e1da5acb63e7b13f86adc4828981107d3919b21bfc24bd47b30b83ed996",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png": "490b6e0618ad08b9d637c9ad9d5c6f7644ac28fe1a942b95364c8a1abaeda75d",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png": "0c0ddce5bf3b7251a9484d731393592a42fc69907227bf0b047686578075a9b7"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/d07-task-panel.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/screenshots/m06-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  }
]
```
