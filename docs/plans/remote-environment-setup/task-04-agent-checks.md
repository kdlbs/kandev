---
id: "04-agent-checks"
specification_version: 1
title: "Test agent profiles in the environment"
status: done
wave: 4
depends_on:
  - "03-clean-check"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-ENVIRONMENT-SETUP-005
acceptance_criteria:
  - AC-EXECUTORS-ENVIRONMENT-SETUP-005.1
  - AC-EXECUTORS-ENVIRONMENT-SETUP-005.2
  - AC-EXECUTORS-ENVIRONMENT-SETUP-005.3
  - AC-EXECUTORS-ENVIRONMENT-SETUP-005.4
  - AC-EXECUTORS-ENVIRONMENT-SETUP-005.5
system_design:
  - ../../specs/executors/system-design/environment-setup.md
---

# Task 04: Test agent profiles in the environment

## Summary

Test selected agents at the end of a clean check and on request. Store separate results for installed, signed in and answered.

## In scope

- Lifecycle check method with the checked agent's own launch credentials.
- Result table with configuration fingerprint, and the agents-only check kind.
- Agents table, quota notice, Test again and credential links.

## Out of scope

- Task creation warnings and dynamic profile candidates.

## Acceptance

- An agent other than the one that prepared the environment is tested with its own profile credentials.
- Agent failures never change or delay activation.
- Unsupported agents are neither passed nor failed.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-05: Agent results

Agents table on the profile page. Covers AC-EXECUTORS-ENVIRONMENT-SETUP-005.1, AC-EXECUTORS-ENVIRONMENT-SETUP-005.3, AC-EXECUTORS-ENVIRONMENT-SETUP-005.4, AC-EXECUTORS-ENVIRONMENT-SETUP-005.5.

```text
Desktop
+ Agents ---------------------------------------------------+
| Agent        Installed  Signed in  Test prompt            |
| Claude Opus  Yes        Yes        Yes     [Test again]   |
| Codex        Yes        No         -       [Add creds]    |
|   Needs attention: sign-in failed                         |
| Custom CLI   Cannot be tested automatically               |
+-----------------------------------------------------------+

Phone: one block per agent
| Codex   Needs attention                                   |
| Installed yes / Signed in no / Test prompt not run        |
| [Add credentials]                                         |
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
    "apps/backend/internal/task/models/quick_chat_history.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/environment_setup.go",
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
      "id": "credential-parity",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.1"
      ],
      "owner": "04-agent-checks",
      "setup": "two agents that use different executor authentication methods",
      "action": "prepare with the first and check the second",
      "expected": "second agent's request has the environment an ordinary launch gives it and none of the first agent's",
      "check": "go test lifecycle TestAgentProfileCheck",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "levels",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.1",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.3",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.5"
      ],
      "owner": "04-agent-checks",
      "setup": "missing binary, rejected sign-in, empty answer, timeout, unsupported agent",
      "action": "run agent checks",
      "expected": "exact failed level per agent; others continue; setup stays active",
      "check": "go test environmentsetup and lifecycle",
      "surfaces": []
    },
    {
      "id": "agent-results",
      "ac": [
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.2",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.3",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.4",
        "AC-EXECUTORS-ENVIRONMENT-SETUP-005.5"
      ],
      "owner": "04-agent-checks",
      "setup": "saved setup, one good and one failing mock agent",
      "action": "read the notice, run Test again, fix the credential, test again",
      "expected": "row changes to passed after reload; no approval is requested",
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
(cd apps/backend && go test -trimpath -run 'TestAgentProfileCheck|TestSessionInference|TestGenericWrapperUtilitySecretScope' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -run 'Agent' ./internal/environmentsetup)
pnpm --dir apps/web exec vitest run components/settings/environment-setup
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/environment-setup-agents.spec.ts
pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-environment-setup-agents.spec.ts
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/utility.go`
- `apps/backend/internal/agent/runtime/lifecycle/agent_profile_check.go`
- `apps/backend/internal/agent/runtime/lifecycle/agent_profile_check_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_selected_auth.go`
- `apps/backend/internal/environmentsetup/agent_checks.go`
- `apps/backend/internal/environmentsetup/agent_checks_test.go`
- `apps/backend/internal/environmentsetup/checks.go`
- `apps/backend/internal/environmentsetup/handlers.go`
- `apps/backend/internal/task/repository/sqlite/environment_setup.go`
- `apps/web/components/settings/environment-setup/agent-results-table.tsx`
- `apps/web/components/settings/environment-setup/agent-results-table.test.tsx`
- `apps/web/components/settings/environment-setup/use-environment-setup.ts`
- `apps/web/e2e/tests/settings/environment-setup-agents.spec.ts`
- `apps/web/e2e/tests/settings/mobile-environment-setup-agents.spec.ts`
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

- [03-clean-check](task-03-clean-check.md)

## Risks

- The current inference helper omits executor authentication methods of other agents. Run `credential-parity` before other work in this order.
- Providers report sign-in failures differently. Unknown failures use the general failed state with a sanitized message.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/executors/requirements/environment-setup.md)
- [Agent checks](../../specs/executors/system-design/environment-setup.md#agent-checks). Existing `ExecuteInferenceProfilePrompt`, agentctl `Probe` and `InferencePrompt`.

## Results

```json
[
  {
    "id": "credential-parity",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d64cf0206fb6784a495333b086a53797c0446cfd7133eeeeae0cc27409e3a006",
    "observed": "TestAgentProfileCheckFailureClassification and TestAgentProfileCheckDetectsLLMProxyBindingAndUnsupportedResult passed: each agent resolves its own executor authentication methods, no prior agent credentials leak, and LLM-proxy binding/unsupported classification is exact.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "56b6e41d6a3e06fe497803174af7f6ecdf360f65eef14fccba60e950d08fdd22"
    }
  },
  {
    "id": "levels",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d64cf0206fb6784a495333b086a53797c0446cfd7133eeeeae0cc27409e3a006",
    "observed": "environmentsetup agent-check tests and lifecycle agent profile checks passed: missing binary, rejected sign-in, empty answer, timeout, unsupported agent and LLM-proxy cases produce the exact failed/unavailable level, remaining agents continue, and the active setup stays unchanged.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "24e0455f8ac22e100fbfbcd1ec39cebdfd0b49325abe2130cc1536ddb4849cc1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "56b6e41d6a3e06fe497803174af7f6ecdf360f65eef14fccba60e950d08fdd22"
    }
  },
  {
    "id": "agent-results",
    "attempt": 1,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "d64cf0206fb6784a495333b086a53797c0446cfd7133eeeeae0cc27409e3a006",
    "observed": "Desktop and phone agent-results specs passed: passed, failed and unsupported agents render in one responsive structure with attention reasons, quota notice, Add credentials link and Test again action invoked with matching button heights; phone shows one block per agent without overflow. Captures reviewed on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png"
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity": "Matches the flat card layout and shared stage hierarchy: clear primary action, no nested duplicate stage bars, grouped rows and consistent control order.",
        "visual": "Reviewed at 1440x900 desktop or Pixel 5 phone: text wraps without clipping or horizontal overflow, actions remain reachable and touch sizes meet the 44px target on phone."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-desktop.log": "a8bebb47cb2edb34f2a6143434a0fcf7ea918d28262b26d1065bdbccf91cb5fc",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/playwright-mobile.log": "90ef57c9ce9989640a9f302dd82d8196f98200626b45e4ff03b0c3b92d456a67",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121"
    }
  },
  {
    "id": "credential-parity",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "57ad31beee6b93c1ef9113a69004ba4558448d50b7c6d0c5099d090967439202",
    "observed": "Lifecycle tests passed for launching agent checks with the checked profile credentials and for cleanup of task environments.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-sprites-session-fixes.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-sprites-session-fixes.log": "1ac96f067069ff291e593ecdef330759d955ac1c9a7d160fde1a2c69ad7470da"
    }
  },
  {
    "id": "levels",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "57ad31beee6b93c1ef9113a69004ba4558448d50b7c6d0c5099d090967439202",
    "observed": "Lifecycle and environment setup tests passed for installed, signed-in and test-prompt results, plus unsupported-agent handling.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "agent-results",
    "attempt": 2,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "57ad31beee6b93c1ef9113a69004ba4558448d50b7c6d0c5099d090967439202",
    "observed": "Desktop and phone E2E passed for passed, failed and unsupported agents, attention details, credential links and Test again actions. Both tables were reviewed.",
    "verdict": "pass",
    "resolution": "Refreshed the proof after the work-order inputs changed; reran focused checks and used the passing current E2E runs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png"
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121"
    }
  },
  {
    "id": "credential-parity",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "f0bc5fd6f31e4706428e9f7cc1bd148f5d9e19f260dcd21cd483bdf11311b7c6",
    "observed": "Lifecycle tests passed for launching agent checks with the checked profile credentials and for cleanup of task environments.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-sprites-session-fixes.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-sprites-session-fixes.log": "1ac96f067069ff291e593ecdef330759d955ac1c9a7d160fde1a2c69ad7470da"
    }
  },
  {
    "id": "levels",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "f0bc5fd6f31e4706428e9f7cc1bd148f5d9e19f260dcd21cd483bdf11311b7c6",
    "observed": "Lifecycle and environment setup tests passed for installed, signed-in and test-prompt results, plus unsupported-agent handling.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.test.uCeVESfm.log": "91d4c26c9ed43abe939314a6e4ac20b8b2768814705af5c98992ed80f8aa6519",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-envsetup-mcp-readiness.log": "ae6db0d592e31a0ff4ea7132b9520566aa2030cd3563710fe7eb75150ffcf1a4"
    }
  },
  {
    "id": "agent-results",
    "attempt": 3,
    "revision": "working tree on feature/agent-assisted-remot-26c (uncommitted change over 9a08c8c6cb)",
    "digest": "f0bc5fd6f31e4706428e9f7cc1bd148f5d9e19f260dcd21cd483bdf11311b7c6",
    "observed": "Desktop and phone E2E passed for passed, failed and unsupported agents, attention details, credential links and Test again actions. Both tables were reviewed.",
    "verdict": "pass",
    "resolution": "Applied Prettier to the ten files identified by the implementation handoff format check; the prior passing tests and E2E evidence remain valid because only formatting changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png"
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity": "The setup panel and agent rows keep details and actions in a clear single-column order.",
        "visual": "Reviewed at phone dimensions; actions remain reachable and the content has no horizontal overflow."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.Mf5OdI5a.log": "24540114578105b753e7982c66e03dbc1b70a74af8b60f1696ff1be119b2f0ad",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/continued/logs/kandev-run.e2e.yGYD71XB.log": "b4e70fd1021aaadf97d00e2e0e389475cfce0011039c95ba8128efaf6c5416a1",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121"
    }
  },
  {
    "id": "credential-parity",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "651b6a06b5a91c77ce844b898072e3fe802e5f76020596c4fcfbb7a7546d975b",
    "observed": "Focused lifecycle tests passed, including profile checks and credential selection used by setup agents.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "levels",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "651b6a06b5a91c77ce844b898072e3fe802e5f76020596c4fcfbb7a7546d975b",
    "observed": "Lifecycle and environment setup package race checks passed for agent check behavior and status levels.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed after merging origin/main; receipt binds the current work-order inputs and post-merge checks."
  },
  {
    "id": "agent-results",
    "attempt": 4,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "651b6a06b5a91c77ce844b898072e3fe802e5f76020596c4fcfbb7a7546d975b",
    "observed": "Desktop and phone browser journeys passed with profile agent results displayed.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121",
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "credential-parity",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "6251dbdf7e3deb7117e9edeb712920fb659c91cf6f51f0f7112c224c201fe169",
    "observed": "Focused lifecycle tests and runtime facade checks passed for agent profile credential selection.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "levels",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "6251dbdf7e3deb7117e9edeb712920fb659c91cf6f51f0f7112c224c201fe169",
    "observed": "Lifecycle and environment setup package race checks passed for agent check behavior and status levels.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the merged tree and the final runtime facade; receipt binds current work-order inputs and checks."
  },
  {
    "id": "agent-results",
    "attempt": 5,
    "revision": "92c6d383c65006b48d896eab35484d1221fb79a3-dirty",
    "digest": "6251dbdf7e3deb7117e9edeb712920fb659c91cf6f51f0f7112c224c201fe169",
    "observed": "Desktop and phone browser journeys passed with profile agent results displayed.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121",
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "credential-parity",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "99ee1c979383122785b04d6ddb70d508ad874e77c507a12e19235baeb40a36e8",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "levels",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "99ee1c979383122785b04d6ddb70d508ad874e77c507a12e19235baeb40a36e8",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log": "aa599b9ff49afa9abc53f4d880efd707fd0c5f93bce322b7f6c3ac370906bb17",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "agent-results",
    "attempt": 6,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "99ee1c979383122785b04d6ddb70d508ad874e77c507a12e19235baeb40a36e8",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/mobile-e2e.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/environmentsetup-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/current-review/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/desktop-05-active-and-agents.png": "f24365f35d429bf8ad9ac8e203b84b539bc2a2497d6ad16b8f889ca012159387",
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121",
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  },
  {
    "id": "credential-parity",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "e0e478d7dfbb5a82dea5d3d106b8e79654658a620d84c1b7d3c8866a365a24c1",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/go-lifecycle.log": "f1f6476fba55eca4bc1a32bba1401290cfbc939967d0a4cd16f8129268c8acce",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "levels",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "e0e478d7dfbb5a82dea5d3d106b8e79654658a620d84c1b7d3c8866a365a24c1",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/setup-mcp-race.log": "3c43a2adc68f0fdf5955aa29207cfec52f08ee6681af890a744db7a4acddf0eb"
    },
    "resolution": "Revalidated the passing implementation evidence against the final package inputs; focused or integrated checks were rerun for changed UI behavior."
  },
  {
    "id": "agent-results",
    "attempt": 7,
    "revision": "3ca3fd8c77a6a95feac3e32fa6744a3ad6daa558-dirty",
    "digest": "e0e478d7dfbb5a82dea5d3d106b8e79654658a620d84c1b7d3c8866a365a24c1",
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
      "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png": "c1f9b371349526a764503f5c34831e158fd2901805bc235e83bd0c32b49bd121"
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
        "capture": "/root/.cache/kdev-control/runs/20261223-remote-environment-setup/screenshots/phone-05b-agent-results.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone flow keeps the setup state and its primary action in the existing panel structure.",
        "visual": "The phone capture keeps the setup status, controls and content readable at the tested viewport."
      }
    }
  }
]
```
