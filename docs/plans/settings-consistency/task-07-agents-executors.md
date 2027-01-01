---
id: "07-agents-executors"
specification_version: 1
title: "Agents, executors, utility agents, and prompts"
status: pending
wave: 4
depends_on:
  - "05-profile-page"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-006
  - REQ-UI-SETTINGS-COMPOSITION-001
  - REQ-UI-SETTINGS-FORMS-002
  - REQ-UI-SETTINGS-FORMS-003
  - REQ-UI-EXECUTOR-SETTINGS-CARD-SPACING-001
  - REQ-UI-SETTINGS-COMPOSITION-007
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-001.1
  - AC-UI-SETTINGS-COMPOSITION-001.2
  - AC-UI-SETTINGS-COMPOSITION-001.3
  - AC-UI-SETTINGS-COMPOSITION-006.3
  - AC-UI-SETTINGS-FORMS-002.1
  - AC-UI-SETTINGS-FORMS-002.11
  - AC-UI-SETTINGS-FORMS-003.3
  - AC-UI-SETTINGS-FORMS-003.4
  - AC-UI-SETTINGS-FORMS-003.7
  - AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.1
  - AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.2
  - AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.3
  - AC-UI-SETTINGS-COMPOSITION-007.2
  - AC-UI-SETTINGS-COMPOSITION-007.3
  - AC-UI-SETTINGS-COMPOSITION-007.4
  - AC-UI-SETTINGS-COMPOSITION-007.5
  - AC-UI-SETTINGS-COMPOSITION-007.10
system_design:
  - ../../specs/ui/system-design/settings-composition.md
  - ../../specs/ui/system-design/settings-forms.md
---

# Task 07: Agents, executors, utility agents, and prompts

## Summary

Convert the agent and executor families to the shared frame, rows, dialogs, and errors. This includes the environment setup dialog from the original report.

## In scope

- Agents list, agent setup, dynamic profiles, executors and their profiles, SSH, Kubernetes, utility agents, external MCP, and prompts.
- Every dialog listed for Task 07 in the [dialog inventory](dialog-inventory.md).
- The branch selector and credential errors in the setup dialog.
- Visible errors for utility actions that only log failures today.

- Install agents list, External MCP agent selector, allowed-state executor policy, and the short credential list.

## Out of scope

- Executor runtime behavior and diagnostics content.

## Acceptance

- Each listed page and dialog uses shared primitives or records a reason in the inventory.
- A failed utility agent action shows an error.
- The saved executor policy format does not change.
- A page whose save is blocked by specific fields publishes them as `invalidFields`. `invalidReason` alone remains only for causes without a field, such as permissions or loading.

## UI mocks

`new-dlg-a`, `new-dlg-err`, `new-phone-dlg`, `final-executor`, and `final-utility`. Required in the setup dialog: Workspace, Repositories with a branch selector, Setup agent, Agents to test, then actions.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/app/settings/agents/[agentId]/agent-setup-parts.tsx","apps/web/app/settings/agents/[agentId]/page.tsx","apps/web/app/settings/agents/[agentId]/profile-mcp-config-card.tsx","apps/web/app/settings/agents/[agentId]/profile-mcp-selection-card.tsx","apps/web/app/settings/agents/[agentId]/profiles/[profileId]/command-preview-card.tsx","apps/web/app/settings/agents/[agentId]/profiles/[profileId]/page.tsx","apps/web/app/settings/agents/agent-options-dialog.tsx","apps/web/app/settings/agents/browse/page.tsx","apps/web/app/settings/agents/hide-disabled-agent-profiles-setting.tsx","apps/web/app/settings/agents/page.tsx","apps/web/app/settings/executor/[id]/executor-delete-catalogue-publication.test-helpers.tsx","apps/web/app/settings/executor/[id]/executor-policy-catalogue-publication.test-helpers.tsx","apps/web/app/settings/executor/[id]/page.tsx","apps/web/app/settings/executor/new/executor-create-catalogue-publication.test-helpers.tsx","apps/web/app/settings/executor/new/page.tsx","apps/web/app/settings/executors/[profileId]/page.tsx","apps/web/app/settings/executors/k8s/[executorId]/page.tsx","apps/web/app/settings/executors/new/[type]/create-profile-catalogue-publication.test-helpers.tsx","apps/web/app/settings/executors/new/[type]/kubernetes-create-page.tsx","apps/web/app/settings/executors/new/[type]/page.tsx","apps/web/app/settings/executors/new/[type]/remote-docker-create-page.tsx","apps/web/app/settings/executors/new/[type]/ssh-create-page.tsx","apps/web/app/settings/executors/page.tsx","apps/web/app/settings/executors/ssh/[executorId]/page.tsx","apps/web/app/settings/external-mcp/page.tsx","apps/web/app/settings/prompts/page.tsx","apps/web/app/settings/utility-agents/page.tsx","apps/web/components/settings/add-tui-agent-dialog.tsx","apps/web/components/settings/agent-runtime-update-guidance-surface.tsx","apps/web/components/settings/agent-runtime-update-overview.tsx","apps/web/components/settings/agent-runtime-update-surface.tsx","apps/web/components/settings/agents/agent-install-catalog.tsx","apps/web/components/settings/agents/agent-profiles-section.tsx","apps/web/components/settings/agents/agent-readiness-list.tsx","apps/web/components/settings/agents/held-profiles-card.tsx","apps/web/components/settings/antigravity-login-dialog.tsx","apps/web/components/settings/codex-login-dialog.tsx","apps/web/components/settings/dynamic-agent-profile-editor.tsx","apps/web/components/settings/environment-setup/agent-results-table.tsx","apps/web/components/settings/environment-setup/environment-setup-overview.tsx","apps/web/components/settings/environment-setup/environment-setup-section-dialogs.tsx","apps/web/components/settings/environment-setup/environment-setup-section-parts.tsx","apps/web/components/settings/environment-setup/environment-setup-section-review.tsx","apps/web/components/settings/environment-setup/environment-setup-section.tsx","apps/web/components/settings/environment-setup/saved-setup-summary.tsx","apps/web/components/settings/environment-setup/setup-multi-select.tsx","apps/web/components/settings/environment-setup/setup-script-editor-fields.tsx","apps/web/components/settings/environment-setup/setup-script-editor.tsx","apps/web/components/settings/environment-setup/start-setup-dialog-body.tsx","apps/web/components/settings/environment-setup/start-setup-dialog-fields.tsx","apps/web/components/settings/environment-setup/start-setup-dialog.tsx","apps/web/components/settings/executor-policy-settings.test.tsx","apps/web/components/settings/executor-policy-settings.tsx","apps/web/components/settings/executor-profile-dialog.tsx","apps/web/components/settings/external-mcp-settings.tsx","apps/web/components/settings/install-agent-card.tsx","apps/web/components/settings/llm-proxy-handle-form.tsx","apps/web/components/settings/llm-proxy-handle-revoke-confirmation.tsx","apps/web/components/settings/minimax-login-region.tsx","apps/web/components/settings/plugin-executor-profile-dialog.tsx","apps/web/components/settings/profile-capability-helpers.tsx","apps/web/components/settings/profile-edit/docker-network-card.tsx","apps/web/components/settings/profile-edit/docker-sections.tsx","apps/web/components/settings/profile-edit/docker-storage-limits-card.tsx","apps/web/components/settings/profile-edit/env-vars-card.tsx","apps/web/components/settings/profile-edit/env-vars-group.tsx","apps/web/components/settings/profile-edit/git-identity-card.tsx","apps/web/components/settings/profile-edit/git-identity-fields.tsx","apps/web/components/settings/profile-edit/inline-secret-select.tsx","apps/web/components/settings/profile-edit/llm-proxy-agent-row.tsx","apps/web/components/settings/profile-edit/llm-proxy-binding-editor-choices.tsx","apps/web/components/settings/profile-edit/llm-proxy-binding-editor-fields.tsx","apps/web/components/settings/profile-edit/llm-proxy-binding-editor.tsx","apps/web/components/settings/profile-edit/llm-proxy-conflict-confirmation.tsx","apps/web/components/settings/profile-edit/llm-proxy-credentials-context.tsx","apps/web/components/settings/profile-edit/mcp-policy-card.tsx","apps/web/components/settings/profile-edit/portable-config-bundles.tsx","apps/web/components/settings/profile-edit/profile-connection-settings-action.tsx","apps/web/components/settings/profile-edit/profile-credentials-groups.tsx","apps/web/components/settings/profile-edit/profile-details-card.tsx","apps/web/components/settings/profile-edit/profile-edit-catalogue-publication.test-helpers.tsx","apps/web/components/settings/profile-edit/profile-edit-page-chrome.tsx","apps/web/components/settings/profile-edit/profile-env-vars-section.tsx","apps/web/components/settings/profile-edit/profile-general-groups.tsx","apps/web/components/settings/profile-edit/profile-runtime-sections.tsx","apps/web/components/settings/profile-edit/profile-scripts-group.tsx","apps/web/components/settings/profile-edit/profile-settings-tab-panel.tsx","apps/web/components/settings/profile-edit/provider-section.tsx","apps/web/components/settings/profile-edit/remote-auth-section.tsx","apps/web/components/settings/profile-edit/remote-credentials-card-body.tsx","apps/web/components/settings/profile-edit/remote-credentials-card.tsx","apps/web/components/settings/profile-edit/script-card.tsx","apps/web/components/settings/profile-edit/script-editor.tsx","apps/web/components/settings/profile-edit/sprite-host-login.tsx","apps/web/components/settings/profile-edit/sprite-resources-card.tsx","apps/web/components/settings/profile-edit/sprites-api-key-card.tsx","apps/web/components/settings/profile-edit/sprites-sections.tsx","apps/web/components/settings/prompt-conflict-review-dialog.tsx","apps/web/components/settings/prompt-import-dialog.tsx","apps/web/components/settings/prompt-sync-dialog.tsx","apps/web/components/settings/prompts-settings.tsx","apps/web/components/settings/pty-terminal-dialog.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/ssh-connections/access-primitives.tsx","apps/web/components/settings/ssh-connections/binding-picker.tsx","apps/web/components/settings/ssh-connections/confirmation.tsx","apps/web/components/settings/ssh-connections/connection-access-layout.tsx","apps/web/components/settings/ssh-connections/connection-access.tsx","apps/web/components/settings/ssh-connections/connection-collection.tsx","apps/web/components/settings/ssh-connections/connection-details.tsx","apps/web/components/settings/ssh-connections/connection-fields.tsx","apps/web/components/settings/ssh-connections/connection-test-result.tsx","apps/web/components/settings/ssh-connections/connection-trust.tsx","apps/web/components/settings/ssh-connections/diagnostic-issues.tsx","apps/web/components/settings/ssh-connections/enrollment-methods.tsx","apps/web/components/settings/ssh-connections/enrollment-panel.tsx","apps/web/components/settings/ssh-connections/enrollment-review.tsx","apps/web/components/settings/ssh-connections/enrollment-status.tsx","apps/web/components/settings/ssh-connections/executor-editor.tsx","apps/web/components/settings/ssh-connections/host-trust-review.tsx","apps/web/components/settings/ssh-connections/identity-dependencies.tsx","apps/web/components/settings/ssh-connections/identity-details.tsx","apps/web/components/settings/ssh-connections/identity-form.tsx","apps/web/components/settings/ssh-connections/installation-surface.tsx","apps/web/components/settings/ssh-connections/managed-binding.tsx","apps/web/components/settings/ssh-connections/manager-detail.tsx","apps/web/components/settings/ssh-connections/manager-header.tsx","apps/web/components/settings/ssh-connections/operation-feedback.tsx","apps/web/components/settings/ssh-connections/picker.tsx","apps/web/components/settings/ssh-connections/prerequisite-panel.tsx","apps/web/components/settings/ssh-connections/public-key-details.tsx","apps/web/components/settings/ssh-connections/resource-actions.tsx","apps/web/components/settings/ssh-connections/settings.tsx","apps/web/components/settings/ssh-connections/setup-continuation.tsx","apps/web/components/settings/ssh-connections/setup-return-actions.tsx","apps/web/components/settings/ssh-connections/status-badge.tsx","apps/web/components/settings/ssh-workspace-remove-dialog.tsx","apps/web/components/settings/utility-agents-section.tsx","apps/web/components/settings/utility-sections.tsx","apps/web/e2e/tests/auth/host-execution-policy.spec.ts","apps/web/e2e/tests/auth/mobile-host-execution-policy.spec.ts","apps/web/e2e/tests/settings/agent-install-streaming.spec.ts","apps/web/e2e/tests/settings/environment-setup-agents.spec.ts","apps/web/e2e/tests/settings/environment-setup.spec.ts","apps/web/e2e/tests/settings/executor-profile-spacing.spec.ts","apps/web/e2e/tests/settings/mobile-environment-setup-agents.spec.ts","apps/web/e2e/tests/settings/mobile-executor-profile-spacing.spec.ts","apps/web/e2e/tests/settings/mobile-settings-composition.spec.ts","apps/web/e2e/tests/settings/settings-composition.spec.ts","apps/web/src/locales/en/agents.json","apps/web/src/locales/en/executors.json","apps/web/src/locales/en/settings.json","apps/web/src/locales/fr/agents.json","apps/web/src/locales/fr/executors.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/ja/agents.json","apps/web/src/locales/ja/executors.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ko/agents.json","apps/web/src/locales/ko/executors.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/pseudo/agents.json","apps/web/src/locales/pseudo/executors.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pt-pt/agents.json","apps/web/src/locales/pt-pt/executors.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/zh-cn/agents.json","apps/web/src/locales/zh-cn/executors.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-hk/agents.json","apps/web/src/locales/zh-hk/executors.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-tw/agents.json","apps/web/src/locales/zh-tw/executors.json","apps/web/src/locales/zh-tw/settings.json"],"scenarios":[{"id":"setup-dialog","ac":["AC-UI-SETTINGS-FORMS-002.1","AC-UI-SETTINGS-FORMS-002.11","AC-UI-SETTINGS-FORMS-003.3"],"setup":"Remote executor profile, two repositories, one agent without credentials, and a failing start","action":"Choose branches, type an unlisted branch, start, and retry","expected":"Equal field heights, credential error under Setup agent, start error above the footer, values kept","check":"environment-setup-agents.spec.ts and its mobile spec","surfaces":["desktop","desktop/error","phone/error"],"owner":"07-agents-executors"},{"id":"agents-family","ac":["AC-UI-SETTINGS-COMPOSITION-001.1","AC-UI-SETTINGS-COMPOSITION-001.2","AC-UI-SETTINGS-COMPOSITION-001.3","AC-UI-SETTINGS-COMPOSITION-006.3","AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.1","AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.2","AC-UI-EXECUTOR-SETTINGS-CARD-SPACING-001.3"],"setup":"Seeded agents, executors, and prompts","action":"Open each page in the family","expected":"Shared frame, no nested cards, 24px gaps, and the same available actions","check":"settings-composition.spec.ts family cases and executor-profile-spacing.spec.ts","surfaces":["desktop","phone"],"owner":"07-agents-executors"},{"id":"utility-failure","ac":["AC-UI-SETTINGS-FORMS-003.4","AC-UI-SETTINGS-FORMS-003.7"],"setup":"Intercepted failures for load and save","action":"Open Utility Agents, retry, and change a profile","expected":"Section error with Retry, then a visible save failure","check":"utility-agents-section-save.test.tsx","surfaces":[],"owner":"07-agents-executors"},{"id":"agents-compact","ac":["AC-UI-SETTINGS-COMPOSITION-007.2","AC-UI-SETTINGS-COMPOSITION-007.3","AC-UI-SETTINGS-COMPOSITION-007.4","AC-UI-SETTINGS-COMPOSITION-007.5","AC-UI-SETTINGS-COMPOSITION-007.10"],"setup":"Uninstalled agents, a saved restriction on one executor type, and one detected credential","action":"Search for an agent, show its script, switch the External MCP agent, allow the restricted type, and add a credential","expected":"The script is readable before installation; the snippet matches the agent; the switch is on only for allowed types and persists after reload; every credential type is offered","check":"executor-policy-settings.test.tsx, host-execution-policy.spec.ts, settings-composition.spec.ts, and their mobile specs","surfaces":["desktop","phone"],"owner":"07-agents-executors"}]}
```

## Verification

- `setup-dialog`: Choose branches, type an unlisted branch, start, and retry. Expected: Equal field heights, credential error under Setup agent, start error above the footer, values kept. Check: environment-setup-agents.spec.ts and its mobile spec.
- `agents-family`: Open each page in the family. Expected: Shared frame, no nested cards, 24px gaps, and the same available actions. Check: settings-composition.spec.ts family cases and executor-profile-spacing.spec.ts.
- `utility-failure`: Open Utility Agents, retry, and change a profile. Expected: Section error with Retry, then a visible save failure. Check: utility-agents-section-save.test.tsx.
- `agents-compact`: Search for an agent, show its script, switch the External MCP agent, allow the restricted type, and add a credential. Expected: The script is readable before installation; the snippet matches the agent; the switch is on only for allowed types and persists after reload; every credential type is offered. Check: executor-policy-settings.test.tsx, host-execution-policy.spec.ts, settings-composition.spec.ts, and their mobile specs.

```bash
(cd apps/web && pnpm exec vitest run components/settings/environment-setup components/settings/utility-agents-section-save.test.tsx components/settings/utility-sections.test.tsx components/settings/executor-policy-settings.test.tsx)
(cd apps/web && pnpm e2e:run e2e/tests/settings/environment-setup.spec.ts e2e/tests/settings/environment-setup-agents.spec.ts e2e/tests/settings/executor-profile-spacing.spec.ts e2e/tests/settings/executor-profile-tabs.spec.ts e2e/tests/settings/settings-composition.spec.ts e2e/tests/settings/prompts-settings.spec.ts e2e/tests/settings/agent-install-streaming.spec.ts e2e/tests/auth/host-execution-policy.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-environment-setup-agents.spec.ts e2e/tests/settings/mobile-executor-profile-spacing.spec.ts e2e/tests/settings/mobile-settings-composition.spec.ts e2e/tests/auth/mobile-host-execution-policy.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 05](task-05-profile-page.md)

## Risks

- Executor policy switches now show the inverse of the stored value. A missed inversion would allow a restricted type.
- Terminal dialogs need a stable size before the PTY connects.
- Plugin executor dialogs contain plugin content that must not inherit host field styles.

## Parallelism

`sequential`

## Inputs

- `environment-setup/start-setup-dialog-fields.tsx`: `RepositoriesField`, `SetupAgentField`.
- `components/branch-selector.tsx`.
- `utility-agents-section.tsx`: callers of `console.error`.

## Results

Pending.
