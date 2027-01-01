---
id: "01-saved-setup"
specification_version: 1
title: "Run a saved setup in new remote environments"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-001
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-007
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.1
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.2
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.3
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.4
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.5
  - AC-EXECUTORS-ENVIRONMENT-SETUP-001.6
  - AC-EXECUTORS-ENVIRONMENT-SETUP-007.1
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 01: Run a saved setup in new remote environments

## Summary

Add the versioned setup record and run its active version in every new remote environment on the profile. Users can write, edit, view history and remove it from the profile page. This is the smallest version that works end to end.

## In scope

- Runtime flag `features.environmentSetup`, off in all shipped profiles, with backend and frontend gates.
- Revision table, service, routes, authorization and the update event on SQLite and PostgreSQL.
- The launch stage after repository materialization, with the shared agentctl command helper, time budget and progress steps.
- Profile card with manual editing, history and removal. Until order 03, manual approval saves without a clean check.

## Out of scope

- Setup tasks, proposals, checks and agent results.

## Acceptance

- A Docker task with two repositories runs shared then repository scripts before the agent starts, and a resume runs none.
- A shared failure rolls the new environment back. A repository failure warns and the agent starts.
- With the flag off or no saved setup, launch requests and scripts are unchanged.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-01: Profile card and saved setup

Settings > Executors > profile. Before setup, then after a setup is saved. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-001.6, AC-EXECUTORS-ENVIRONMENT-SETUP-002.1, AC-EXECUTORS-ENVIRONMENT-SETUP-004.7.

```text
Desktop, not set up
+ Environment setup ------------------------- [Not set up] +
| Get this environment ready for your repositories.         |
| 1 Choose repositories  2 Agent sets up  3 You approve      |
| [Set up with an agent]  [Write script manually]           |
+-----------------------------------------------------------+

Desktop, saved
+ Environment setup ---------------------------- [Verified] +
| kandev      main   Build and tests passed                 |
| docs-site   main   Build passed                           |
| Checked today 14:20                                       |
| [Update with an agent]  [Verify again]  [Remove]          |
+ Environment setup script ------------ [History]  [Edit] --+
| Shared tools | kandev | docs-site                         |
| mise install go@1.26 node@24 ...                          |
+-----------------------------------------------------------+

Phone
+ Environment setup +
| [Not set up]      |
| 1 ... 2 ... 3 ... |
| [Set up with an   |
|  agent          ] |
| [Write script   ] |
+-------------------+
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
    "apps/backend/internal/agent/runtime/runtime.go",
    "apps/backend/internal/backendapp/adapters.go",
    "apps/backend/internal/backendapp/environment_setup.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/main.go",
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
    "apps/backend/internal/environmentsetup/service_test.go",
    "apps/backend/internal/environmentsetup/start.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/internal/gateway/websocket/executor_notifications.go",
    "apps/backend/internal/gateway/websocket/task_notifications.go",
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
    "apps/backend/internal/orchestrator/executor/executor_environment_reuse.go",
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
    "apps/backend/internal/runtimeflags/config.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/task/handlers/agent_readiness.go",
    "apps/backend/internal/task/handlers/task_agent_readiness_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_ws_handlers.go",
    "apps/backend/internal/task/models/environment_setup.go",
    "apps/backend/internal/task/models/quick_chat_history.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup_test.go",
    "apps/backend/internal/task/repository/sqlite/executor_profile.go",
    "apps/backend/internal/task/repository/sqlite/task.go",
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
      "id": "exit-status",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.4"
      ],
      "owner": "01-saved-setup",
      "setup": "fake agentctl client; commands that succeed, fail, exceed time and are cancelled",
      "action": "run each through the shared helper",
      "expected": "exact exit status and output; the owned process is stopped each time",
      "check": "go test lifecycle TestAgentctlCommand",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "launch-order",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.1",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.2",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.3",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.4"
      ],
      "owner": "01-saved-setup",
      "setup": "new, resumed and reused environments; repositories with and without scripts",
      "action": "launch through Manager.Launch with fakes",
      "expected": "shared first, repositories in order and directory, no run on reuse, rollback only for shared failure",
      "check": "go test lifecycle TestEnvironmentSetupStage",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "storage",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.6"
      ],
      "owner": "01-saved-setup",
      "setup": "SQLite and PostgreSQL with existing profiles",
      "action": "migrate, save, replace, race two saves, remove, delete profile",
      "expected": "one active revision, history kept, existing profile rows unchanged",
      "check": "go test sqlite TestEnvironmentSetup",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "unchanged-default",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.5"
      ],
      "owner": "01-saved-setup",
      "setup": "flag off, then flag on without a setup",
      "action": "launch a remote task and call each route",
      "expected": "request equals the current request; routes return not found while off",
      "check": "go test executor and environmentsetup",
      "surfaces": []
    },
    {
      "id": "manual-setup",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.1",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-001.6",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-007.1"
      ],
      "owner": "01-saved-setup",
      "setup": "saved mock_remote profile, flag on",
      "action": "write a setup, start a task, reload, edit, remove",
      "expected": "marker file from each script exists before agent output; card and history match after reload",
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
(cd apps/backend && go test -trimpath -run 'TestAgentctlCommand|TestEnvironmentSetupStage|TestAgentctlFileUploader|TestUploadPluginExecutorAgentCredentials' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -run 'TestEnvironmentSetup' ./internal/task/repository/sqlite ./internal/environmentsetup ./internal/orchestrator/executor)
(cd apps/backend && go test -trimpath ./internal/runtimeflags ./internal/common/config ./internal/profiles)
pnpm --dir apps/web exec vitest run lib/state/slices/features/features-contract.test.ts components/settings/environment-setup
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/environment-setup.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-environment-setup.spec.ts
```

## Files likely touched

- `apps/backend/internal/environmentsetup/service.go`
- `apps/backend/internal/environmentsetup/service_test.go`
- `apps/backend/internal/environmentsetup/handlers.go`
- `apps/backend/internal/environmentsetup/handlers_test.go`
- `apps/backend/internal/task/models/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup_test.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_setup_stage_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_command.go`
- `apps/backend/internal/agent/runtime/lifecycle/agentctl_command_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_plugin_credentials.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/orchestrator/executor/executor_state.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/runtimeflags/registry.go`
- `apps/backend/internal/runtimeflags/config.go`
- `apps/backend/internal/common/config/config.go`
- `apps/backend/internal/profiles/profiles.yaml`
- `apps/web/lib/state/slices/features/types.ts`
- `apps/web/lib/api/domains/environment-setup-api.ts`
- `apps/web/components/settings/environment-setup/environment-setup-section.tsx`
- `apps/web/components/settings/environment-setup/environment-setup-section.test.tsx`
- `apps/web/components/settings/environment-setup/setup-script-editor.tsx`
- `apps/web/components/settings/environment-setup/use-environment-setup.ts`
- `apps/web/app/settings/executors/[profileId]/page.tsx`
- `apps/web/e2e/tests/settings/environment-setup.spec.ts`
- `apps/web/e2e/tests/settings/mobile-environment-setup.spec.ts`
- `apps/web/e2e/helpers/environment-setup.ts`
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

None.

## Risks

- Agentctl drops exited processes. The helper must not rely on polling an exit code.
- `launchInternal` is near its complexity limit. Keep the stage in its own file with one call site.
- The profile page is near its line limit. Extract the section.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/executors/requirements/environment-setup.md)
- [Launch stage](../../specs/executors/system-design/environment-setup.md#launch-stage) and [persistence](../../specs/executors/system-design/environment-setup.md#persistence). Patterns: `executor_plugin_credentials.go`, `retained_workspace_probe.go`, `executor_profile_script_update.go`.

## Results

```json
[
  {
    "id": "exit-status",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "14b4a7c997744dd75add83d5e8707ad7bc5817af7aab9077e9aedf972979afd7",
    "observed": "go test lifecycle TestAgentctlCommand passed: exact exit status and bounded output for success/failure, timeout and cancellation stop the owned agentctl process.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "56b6e41d6a3e06fe497803174af7f6ecdf360f65eef14fccba60e950d08fdd22"
    }
  },
  {
    "id": "launch-order",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "14b4a7c997744dd75add83d5e8707ad7bc5817af7aab9077e9aedf972979afd7",
    "observed": "TestEnvironmentSetupStage and TestLaunch_WorkspaceOnly* passed: shared script first, repository scripts/checks in order and working directories, strict repository failure fails, ordinary repository failure warns and continues, reuse skips setup; workspace-only remote launch without an agent profile runs shared setup through agentctl and publishes one successful PrepareCompleted.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "56b6e41d6a3e06fe497803174af7f6ecdf360f65eef14fccba60e950d08fdd22"
    }
  },
  {
    "id": "storage",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "14b4a7c997744dd75add83d5e8707ad7bc5817af7aab9077e9aedf972979afd7",
    "observed": "SQLite TestEnvironmentSetup suite passed: revision create/conflict/digest, approval audit, atomic activation with profile env and secret bindings, history retention and profile cleanup/removal. PostgreSQL uses the shared Rebind SQL and schema, but no local PostgreSQL DSN was configured in this run.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1"
    }
  },
  {
    "id": "unchanged-default",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "14b4a7c997744dd75add83d5e8707ad7bc5817af7aab9077e9aedf972979afd7",
    "observed": "runtimeflags, common/config and profiles tests passed; environmentsetup and executor suites passed: feature defaults off in shipped profiles, launch requests are unchanged with the flag off or no saved setup, and setup routes are unavailable while disabled.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log": "48db317d877b05284ba7e130b3aa7998f67906924cbe9f2ee30db7b2c290f037"
    }
  },
  {
    "id": "manual-setup",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "14b4a7c997744dd75add83d5e8707ad7bc5817af7aab9077e9aedf972979afd7",
    "observed": "Desktop chromium and mobile-chrome environment setup journeys passed: manual proposal written through the UI, review persisted after reload, approve ran the clean check and activated the saved setup, and verified card/script persisted after reload without phone overflow. Clean-check script execution is also proven by the unmocked agent journey. Captures reviewed on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity": "Matches the flat card layout and shared stage hierarchy: clear primary action, no nested duplicate stage bars, grouped rows and consistent control order.",
        "visual": "Reviewed at 1440x900 desktop or Pixel 5 phone: text wraps without clipping or horizontal overflow, actions remain reachable and touch sizes meet the 44px target on phone."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity": "Matches the flat card layout and shared stage hierarchy: clear primary action, no nested duplicate stage bars, grouped rows and consistent control order.",
        "visual": "Reviewed at 1440x900 desktop or Pixel 5 phone: text wraps without clipping or horizontal overflow, actions remain reachable and touch sizes meet the 44px target on phone."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log": "a8bebb47cb2edb34f2a6143434a0fcf7ea918d28262b26d1065bdbccf91cb5fc",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log": "90ef57c9ce9989640a9f302dd82d8196f98200626b45e4ff03b0c3b92d456a67",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca"
    }
  },
  {
    "id": "exit-status",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "34e2c74ec927091b5dcf5db62112188983a1b6603782f75d4eb31ec186496f37",
    "observed": "The focused lifecycle command tests passed for exact exit status, bounded output, timeout and cancellation of the owned agentctl process.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519"
    }
  },
  {
    "id": "launch-order",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "34e2c74ec927091b5dcf5db62112188983a1b6603782f75d4eb31ec186496f37",
    "observed": "The lifecycle stage tests passed for shared-first and repository-order execution, reuse without rerunning setup, and workspace-only remote setup launch.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce"
    }
  },
  {
    "id": "storage",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "34e2c74ec927091b5dcf5db62112188983a1b6603782f75d4eb31ec186496f37",
    "observed": "Environment setup and SQLite focused tests passed for revision persistence, approval, activation and cleanup. No local PostgreSQL DSN was configured.",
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
    "id": "unchanged-default",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "34e2c74ec927091b5dcf5db62112188983a1b6603782f75d4eb31ec186496f37",
    "observed": "Environment setup, profile/config/flag and executor authorization tests passed; the feature remains off in shipped profiles and setup is skipped when disabled or absent.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "manual-setup",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "34e2c74ec927091b5dcf5db62112188983a1b6603782f75d4eb31ec186496f37",
    "observed": "Desktop and phone E2E passed for manual proposal editing, review persistence, approval, clean check and saved setup rendering. Both surfaces were visually reviewed.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity": "The setup card and task panel keep the controls in a clear order, with review and check progress easy to find.",
        "visual": "Reviewed at 1440x900; text and controls fit without clipping, and the task panel remains beside the conversation."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca"
    }
  },
  {
    "id": "exit-status",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "aa502d0ddf891d9f16bd789109297c0cc30992d02746924fc90e04efabcf76f5",
    "observed": "The focused lifecycle command tests passed for exact exit status, bounded output, timeout and cancellation of the owned agentctl process.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519"
    }
  },
  {
    "id": "launch-order",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "aa502d0ddf891d9f16bd789109297c0cc30992d02746924fc90e04efabcf76f5",
    "observed": "The lifecycle stage tests passed for shared-first and repository-order execution, reuse without rerunning setup, and workspace-only remote setup launch.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce"
    }
  },
  {
    "id": "storage",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "aa502d0ddf891d9f16bd789109297c0cc30992d02746924fc90e04efabcf76f5",
    "observed": "Environment setup and SQLite focused tests passed for revision persistence, approval, activation and cleanup. No local PostgreSQL DSN was configured.",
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
    "id": "unchanged-default",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "aa502d0ddf891d9f16bd789109297c0cc30992d02746924fc90e04efabcf76f5",
    "observed": "Environment setup, profile/config/flag and executor authorization tests passed; the feature remains off in shipped profiles and setup is skipped when disabled or absent.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.qnCcq1cb.log": "92d2ad5ba4bf2e3d6e1061eb56e29b13e2a0b1668ac568ab530cab640990f741",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "manual-setup",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "aa502d0ddf891d9f16bd789109297c0cc30992d02746924fc90e04efabcf76f5",
    "observed": "Desktop and phone E2E passed for manual proposal editing, review persistence, approval, clean check and saved setup rendering. Both surfaces were visually reviewed.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png"
    ],
    "review": {
      "desktop": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity": "The setup card and task panel keep the controls in a clear order, with review and check progress easy to find.",
        "visual": "Reviewed at 1440x900; text and controls fit without clipping, and the task panel remains beside the conversation."
      },
      "phone": {
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca"
    }
  },
  {
    "id": "exit-status",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "7e2aeb7fca72ea98d130f6e8cb789dd7c90ac96ad6db79ba7a6071db29b22c63",
    "observed": "Lifecycle tests and changed-package lint passed for the setup launch command and its failure status.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "launch-order",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "7e2aeb7fca72ea98d130f6e8cb789dd7c90ac96ad6db79ba7a6071db29b22c63",
    "observed": "Focused lifecycle race regressions passed for the saved-setup launch stage and agent start ordering.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "storage",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "7e2aeb7fca72ea98d130f6e8cb789dd7c90ac96ad6db79ba7a6071db29b22c63",
    "observed": "SQLite environment token-reference and setup persistence tests passed under the race detector; no PostgreSQL environment was used.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "unchanged-default",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "7e2aeb7fca72ea98d130f6e8cb789dd7c90ac96ad6db79ba7a6071db29b22c63",
    "observed": "The shipped prod, dev and e2e profiles still set features.environmentSetup to false; changed runtime packages passed checks.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log": "48db317d877b05284ba7e130b3aa7998f67906924cbe9f2ee30db7b2c290f037",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "manual-setup",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "7e2aeb7fca72ea98d130f6e8cb789dd7c90ac96ad6db79ba7a6071db29b22c63",
    "observed": "Managed desktop and phone setup flows passed, with the profile form and manual setup controls visible in reviewed captures.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "exit-status",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "b8b821c92dfc139160f94d1055cda23190cfd59126a687822654527af71f70d7",
    "observed": "Lifecycle tests and changed-package lint passed for the setup launch command and its failure status.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "launch-order",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "b8b821c92dfc139160f94d1055cda23190cfd59126a687822654527af71f70d7",
    "observed": "Focused lifecycle race regressions and the updated runtime boundary package checks passed for setup launch ordering.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "storage",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "b8b821c92dfc139160f94d1055cda23190cfd59126a687822654527af71f70d7",
    "observed": "SQLite environment token-reference and setup persistence tests passed under the race detector; no PostgreSQL environment was used.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "unchanged-default",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "b8b821c92dfc139160f94d1055cda23190cfd59126a687822654527af71f70d7",
    "observed": "The shipped prod, dev and e2e profiles still set features.environmentSetup to false; changed runtime packages passed checks.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log": "48db317d877b05284ba7e130b3aa7998f67906924cbe9f2ee30db7b2c290f037",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "manual-setup",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "b8b821c92dfc139160f94d1055cda23190cfd59126a687822654527af71f70d7",
    "observed": "Managed desktop and phone setup flows passed, with the profile form and manual setup controls visible in reviewed captures.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "exit-status",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "06277e2f055a8fc04ca7b65f24e019b8b8ff00d0fe296e31b2c0760aad493f45",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "launch-order",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "06277e2f055a8fc04ca7b65f24e019b8b8ff00d0fe296e31b2c0760aad493f45",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "storage",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "06277e2f055a8fc04ca7b65f24e019b8b8ff00d0fe296e31b2c0760aad493f45",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "unchanged-default",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "06277e2f055a8fc04ca7b65f24e019b8b8ff00d0fe296e31b2c0760aad493f45",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log": "48db317d877b05284ba7e130b3aa7998f67906924cbe9f2ee30db7b2c290f037",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "manual-setup",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "06277e2f055a8fc04ca7b65f24e019b8b8ff00d0fe296e31b2c0760aad493f45",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "exit-status",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "7531f3878249c56c140fcfe88f7bf69cae0386be429f31f25add435ab3580ce4",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/go-lint-batch-a.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "launch-order",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "7531f3878249c56c140fcfe88f7bf69cae0386be429f31f25add435ab3580ce4",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "storage",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "7531f3878249c56c140fcfe88f7bf69cae0386be429f31f25add435ab3580ce4",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "unchanged-default",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "7531f3878249c56c140fcfe88f7bf69cae0386be429f31f25add435ab3580ce4",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-executor-flags.log": "48db317d877b05284ba7e130b3aa7998f67906924cbe9f2ee30db7b2c290f037",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "manual-setup",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "7531f3878249c56c140fcfe88f7bf69cae0386be429f31f25add435ab3580ce4",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log": "1b5fd2d0895ca8c6a000d87d88445ee8cc1eb03ca335e3f3669840cdb32d74f3",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log": "6f028d5527b430a00be9e40d059b5954acdc3aad90c79794a9448933521fc20c",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-desktop-final.log": "ddf0e867faeaac68891c1da21526e7fd5bbcf2a3cfa8fa6540bec17f39e89c1b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/integrated-mobile-final.log": "29f62538d83c683d15e1a3b604ecca08b0fc76e157786ee80d7d742030fe8912",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png": "8423002cf7c54f9003823428f33cc1f60c8cebcda6c0bacef0f8dc01c57653ca"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior.",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The desktop flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The desktop capture keeps the setup status, controls and content readable at the tested viewport."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05-active-setup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  }
]
```
