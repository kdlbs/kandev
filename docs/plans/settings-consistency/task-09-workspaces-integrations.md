---
id: "09-workspaces-integrations"
specification_version: 1
title: "Workspaces, workflows, automations, secrets, and integrations"
status: pending
wave: 3
depends_on:
  - "03-pickers"
  - "04-dialog-and-errors"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-006
  - REQ-UI-SETTINGS-COMPOSITION-001
  - REQ-UI-SETTINGS-COMPOSITION-004
  - REQ-UI-SETTINGS-FORMS-002
  - REQ-UI-SETTINGS-FORMS-003
  - REQ-UI-SETTINGS-COMPOSITION-007
  - REQ-AGENTS-BUILTIN-MCP-005
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-001.1
  - AC-UI-SETTINGS-COMPOSITION-001.3
  - AC-UI-SETTINGS-COMPOSITION-001.5
  - AC-UI-SETTINGS-COMPOSITION-006.2
  - AC-UI-SETTINGS-COMPOSITION-006.3
  - AC-UI-SETTINGS-COMPOSITION-006.5
  - AC-UI-SETTINGS-COMPOSITION-004.2
  - AC-UI-SETTINGS-FORMS-002.1
  - AC-UI-SETTINGS-FORMS-002.4
  - AC-UI-SETTINGS-FORMS-003.1
  - AC-UI-SETTINGS-FORMS-003.3
  - AC-UI-SETTINGS-FORMS-003.7
  - AC-UI-SETTINGS-COMPOSITION-007.1
  - AC-UI-SETTINGS-COMPOSITION-007.6
  - AC-UI-SETTINGS-COMPOSITION-007.10
  - AC-AGENTS-BUILTIN-MCP-005.3
  - AC-AGENTS-BUILTIN-MCP-005.4
system_design:
  - ../../specs/agents/system-design/builtin-mcp-management.md
  - ../../specs/ui/system-design/settings-composition.md
  - ../../specs/ui/system-design/settings-forms.md
---

# Task 09: Workspaces, workflows, automations, secrets, and integrations

## Summary

Convert the workspace and integration families to the shared frame, rows, dialogs, and errors. Watch dialogs of all providers get the same structure.

## In scope

- Workspace overview, repositories, workflows, canvases, automations, credentials, secrets, MCP servers, and every integration page.
- Every dialog listed for Task 09 in the [dialog inventory](dialog-inventory.md).
- Workspace rows, one quick action row for GitHub, GitLab, and Jira, and one selector per Kandev tool package.
- Secret creation as a dialog in place of the inline form.

## Out of scope

- Workflow canvas interaction and watch matching rules.

## Acceptance

- The GitHub, GitLab, Jira, Linear, and Sentry watch dialogs share field order, width, and error placement.
- Each listed dialog uses the shared shell or records a reason in the inventory.
- A page whose save is blocked by specific fields publishes them as `invalidFields`. `invalidReason` alone remains only for causes without a field, such as permissions or loading.

## UI mocks

`new-dlg-more` for forms and confirmations, and `new-sel-a` for profile fields. Required: labels above fields, equal heights, and errors at their field or above the footer.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/app/settings/integrations/github/page.tsx","apps/web/app/settings/integrations/gitlab/page.tsx","apps/web/app/settings/integrations/jira/page.tsx","apps/web/app/settings/integrations/linear/page.tsx","apps/web/app/settings/integrations/page.tsx","apps/web/app/settings/integrations/sentry/page.tsx","apps/web/app/settings/workspace/[id]/automations/[automationId]/page.tsx","apps/web/app/settings/workspace/[id]/automations/new/page.tsx","apps/web/app/settings/workspace/[id]/automations/page.tsx","apps/web/app/settings/workspace/[id]/coordinators/[coordinatorId]/page.tsx","apps/web/app/settings/workspace/[id]/coordinators/new/page.tsx","apps/web/app/settings/workspace/[id]/coordinators/page.tsx","apps/web/app/settings/workspace/[id]/mcp-servers/page.tsx","apps/web/app/settings/workspace/[id]/page.tsx","apps/web/app/settings/workspace/[id]/secrets/page.tsx","apps/web/app/settings/workspace/page.tsx","apps/web/app/settings/workspace/repository-discovery-root-controls.tsx","apps/web/app/settings/workspace/workflow-import-profile-selection-mobile-header.tsx","apps/web/app/settings/workspace/workflow-import-profile-selection.tsx","apps/web/app/settings/workspace/workspace-access-settings.tsx","apps/web/app/settings/workspace/workspace-add-local-repository-dialog.tsx","apps/web/app/settings/workspace/workspace-add-remote-repository-dialog.tsx","apps/web/app/settings/workspace/workspace-add-repository-menu.tsx","apps/web/app/settings/workspace/workspace-delete-catalogue.test-helpers.tsx","apps/web/app/settings/workspace/workspace-edit-client.tsx","apps/web/app/settings/workspace/workspace-edit-save.test-helpers.tsx","apps/web/app/settings/workspace/workspace-idle-policy-form-section.tsx","apps/web/app/settings/workspace/workspace-not-found-card.tsx","apps/web/app/settings/workspace/workspace-repositories-client.tsx","apps/web/app/settings/workspace/workspace-repositories-dialog.tsx","apps/web/app/settings/workspace/workspace-repositories-section.tsx","apps/web/app/settings/workspace/workspace-repository-set-delete.tsx","apps/web/app/settings/workspace/workspace-repository-set-editor-members.tsx","apps/web/app/settings/workspace/workspace-repository-set-editor.tsx","apps/web/app/settings/workspace/workspace-repository-sets-section.tsx","apps/web/app/settings/workspace/workspace-workflows-client.tsx","apps/web/app/settings/workspace/workspace-workflows-dialogs.tsx","apps/web/app/settings/workspace/workspace-workflows-list.tsx","apps/web/app/settings/workspace/workspaces-create.test-helpers.tsx","apps/web/app/settings/workspace/workspaces-page-client.tsx","apps/web/components/automations/automation-agent-tools-section.tsx","apps/web/components/automations/automation-builtin-packages.tsx","apps/web/components/automations/automation-continuation-section.tsx","apps/web/components/automations/automation-credential-choice-controls.tsx","apps/web/components/automations/automation-credential-config-section.tsx","apps/web/components/automations/automation-credential-error.tsx","apps/web/components/automations/automation-delete-confirm-dialog.tsx","apps/web/components/automations/automation-editor-groups.tsx","apps/web/components/automations/automation-editor-sections.tsx","apps/web/components/automations/automation-editor.tsx","apps/web/components/automations/automation-mcp-access-fields.tsx","apps/web/components/automations/automation-mcp-access.tsx","apps/web/components/automations/automation-personal-credential-controls.tsx","apps/web/components/automations/automation-plugin-tools.tsx","apps/web/components/automations/automation-target-mode-section.tsx","apps/web/components/automations/automations-export-button.tsx","apps/web/components/automations/automations-list-page.tsx","apps/web/components/automations/automations-table.tsx","apps/web/components/automations/board-move-notice.tsx","apps/web/components/automations/config-section.tsx","apps/web/components/automations/editor-section.tsx","apps/web/components/automations/managed-automation-import-dialog.tsx","apps/web/components/automations/managed-conversation-destination-selector.tsx","apps/web/components/automations/prompt-section.tsx","apps/web/components/automations/required-field-label.tsx","apps/web/components/automations/retry-policy-section.tsx","apps/web/components/automations/runs-section.tsx","apps/web/components/automations/schedule-selector.tsx","apps/web/components/automations/segmented-choice.tsx","apps/web/components/automations/trigger-card.tsx","apps/web/components/automations/trigger-picker.tsx","apps/web/components/automations/triggers-section.tsx","apps/web/components/automations/webhook-created-dialog.tsx","apps/web/components/github/action-presets-section.test.tsx","apps/web/components/github/action-presets-section.tsx","apps/web/components/github/default-queries-section.tsx","apps/web/components/github/github-app-policy-dialog.tsx","apps/web/components/github/github-connection-dialog.tsx","apps/web/components/github/github-permissions-dialog.tsx","apps/web/components/github/issue-watch-dialog.tsx","apps/web/components/github/review-watch-dialog.tsx","apps/web/components/gitlab/action-presets-section.test.tsx","apps/web/components/gitlab/action-presets-section.tsx","apps/web/components/gitlab/delete-watch-dialog.tsx","apps/web/components/gitlab/watch-dialog.tsx","apps/web/components/jira/jira-issue-watch-dialog.tsx","apps/web/components/jira/task-presets-section.test.tsx","apps/web/components/jira/task-presets-section.tsx","apps/web/components/linear/linear-issue-watch-dialog.tsx","apps/web/components/mcp/builtin-package-choice.test.ts","apps/web/components/mcp/builtin-package-choice.ts","apps/web/components/mcp/builtin-package-controls.tsx","apps/web/components/mcp/builtin-package-detail.tsx","apps/web/components/mcp/builtin-package-list.tsx","apps/web/components/sentry/sentry-issue-watch-dialog.tsx","apps/web/components/settings/canvas-lifecycle-dialogs.tsx","apps/web/components/settings/canvas-release-review.tsx","apps/web/components/settings/canvas-rename-dialog.tsx","apps/web/components/settings/canvas-share-dialog.tsx","apps/web/components/settings/copy-move-secret-dialog.tsx","apps/web/components/settings/plugins/canvas-install-dialog.tsx","apps/web/components/settings/repository-branch-policies.tsx","apps/web/components/settings/repository-card.tsx","apps/web/components/settings/repository-delete-dialog.tsx","apps/web/components/settings/secrets-delete-dialog.tsx","apps/web/components/settings/secrets-settings.tsx","apps/web/components/settings/secrets-share-confirmation.tsx","apps/web/components/settings/secrets-usage-dialog.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/workflow-card-dialogs.tsx","apps/web/components/settings/workflow-cycle-diagnostic.tsx","apps/web/components/settings/workflow-export-dialog.tsx","apps/web/components/settings/workflow-sync-dialog.tsx","apps/web/components/settings/workspace-canvases-page.tsx","apps/web/components/settings/workspaces/builtin-workspace-detail.tsx","apps/web/components/settings/workspaces/mcp-arguments-field.tsx","apps/web/components/settings/workspaces/mcp-assignment-chooser.tsx","apps/web/components/settings/workspaces/mcp-config-fields.tsx","apps/web/components/settings/workspaces/mcp-definition-form.tsx","apps/web/components/settings/workspaces/mcp-marketplace-inputs.tsx","apps/web/components/settings/workspaces/mcp-marketplace.tsx","apps/web/components/settings/workspaces/mcp-registration-completion.tsx","apps/web/components/settings/workspaces/mcp-secret-select.tsx","apps/web/components/settings/workspaces/mcp-settings.tsx","apps/web/components/settings/workspaces/mcp-usage.tsx","apps/web/components/settings/workspaces/workspace-actions-menu.tsx","apps/web/components/settings/workspaces/workspace-clone-dialog.tsx","apps/web/components/settings/workspaces/workspace-idle-policy-card.tsx","apps/web/components/settings/workspaces/workspace-placement-card.tsx","apps/web/components/settings/workspaces/workspace-profile-credential-control.tsx","apps/web/components/settings/workspaces/workspace-profile-credentials.tsx","apps/web/components/settings/workspaces/workspace-section-header.tsx","apps/web/components/settings/workspaces/workspace-section-links.tsx","apps/web/components/settings/workspaces/workspace-settings-shell.tsx","apps/web/components/settings/workspaces/workspace-team-access-card.tsx","apps/web/e2e/tests/integrations/jira-settings.spec.ts","apps/web/e2e/tests/integrations/linear-settings.spec.ts","apps/web/e2e/tests/integrations/mobile-linear-watcher-profile.spec.ts","apps/web/e2e/tests/settings/builtin-mcp-management.spec.ts","apps/web/e2e/tests/settings/mobile-builtin-mcp-management.spec.ts","apps/web/e2e/tests/settings/mobile-secrets-edit.spec.ts","apps/web/e2e/tests/settings/secrets-edit.spec.ts","apps/web/e2e/tests/settings/workspace-settings-switcher.spec.ts","apps/web/src/integration-settings-route.tsx","apps/web/src/locales/en/integrations.json","apps/web/src/locales/en/settings.json","apps/web/src/locales/en/workflows.json","apps/web/src/locales/fr/integrations.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/fr/workflows.json","apps/web/src/locales/ja/integrations.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ja/workflows.json","apps/web/src/locales/ko/integrations.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/ko/workflows.json","apps/web/src/locales/pseudo/integrations.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pseudo/workflows.json","apps/web/src/locales/pt-pt/integrations.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/pt-pt/workflows.json","apps/web/src/locales/zh-cn/integrations.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-cn/workflows.json","apps/web/src/locales/zh-hk/integrations.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-hk/workflows.json","apps/web/src/locales/zh-tw/integrations.json","apps/web/src/locales/zh-tw/settings.json","apps/web/src/locales/zh-tw/workflows.json"],"scenarios":[{"id":"workspace-family","ac":["AC-UI-SETTINGS-COMPOSITION-001.1","AC-UI-SETTINGS-COMPOSITION-001.3","AC-UI-SETTINGS-COMPOSITION-001.5","AC-UI-SETTINGS-COMPOSITION-006.2","AC-UI-SETTINGS-COMPOSITION-006.3","AC-UI-SETTINGS-COMPOSITION-006.5","AC-UI-SETTINGS-COMPOSITION-004.2"],"setup":"Workspace with repositories, workflows, and secrets","action":"Open each tab","expected":"Shared frame, workspace tabs that do not move, aligned controls, no overflow","check":"settings-composition.spec.ts family cases and its mobile spec","surfaces":["desktop","phone"],"owner":"09-workspaces-integrations"},{"id":"watch-dialog","ac":["AC-UI-SETTINGS-FORMS-002.1","AC-UI-SETTINGS-FORMS-002.4","AC-UI-SETTINGS-FORMS-003.1","AC-UI-SETTINGS-FORMS-003.3"],"setup":"Configured mock provider and a failing save","action":"Create a watch without a required field, correct it, fail once, and save","expected":"Field error, then operation error with values kept, then a saved watch after reload","check":"jira-settings.spec.ts, linear-settings.spec.ts, and mobile-linear-watcher-profile.spec.ts","surfaces":["desktop","phone"],"owner":"09-workspaces-integrations"},{"id":"secret-dialog","ac":["AC-UI-SETTINGS-FORMS-003.7"],"setup":"Empty secrets page","action":"Create a secret, fail a deletion, and retry","expected":"The secret persists; the failure is visible in the confirmation","check":"secrets-edit.spec.ts and secrets-delete.spec.ts","surfaces":["desktop"],"owner":"09-workspaces-integrations"},{"id":"workspace-compact","ac":["AC-UI-SETTINGS-COMPOSITION-007.1","AC-UI-SETTINGS-COMPOSITION-007.6","AC-UI-SETTINGS-COMPOSITION-007.10"],"setup":"Workspaces with and without resources, and default quick actions","action":"Open the list, then edit a GitLab prompt and a GitHub default query","expected":"Summaries omit empty and failed counts; prompts and queries persist after reload","check":"action-presets-section.test.tsx of GitHub and GitLab, and settings-composition.spec.ts","surfaces":["desktop","phone"],"owner":"09-workspaces-integrations"},{"id":"mcp-package-selector","ac":["AC-AGENTS-BUILTIN-MCP-005.3","AC-AGENTS-BUILTIN-MCP-005.4"],"setup":"Default workspace package policy","action":"Set each state for an optional package and open Configuration and Core","expected":"The three states save as blocked, available, and default; Configuration has two states; Core shows Required; task switches are unchanged","check":"builtin-package-choice.test.ts, builtin-mcp-management.spec.ts, and its mobile spec","surfaces":["desktop","phone"],"owner":"09-workspaces-integrations"}]}
```

## Verification

- `workspace-family`: Open each tab. Expected: Shared frame, workspace tabs that do not move, aligned controls, no overflow. Check: settings-composition.spec.ts family cases and its mobile spec.
- `watch-dialog`: Create a watch without a required field, correct it, fail once, and save. Expected: Field error, then operation error with values kept, then a saved watch after reload. Check: jira-settings.spec.ts, linear-settings.spec.ts, and mobile-linear-watcher-profile.spec.ts.
- `secret-dialog`: Create a secret, fail a deletion, and retry. Expected: The secret persists; the failure is visible in the confirmation. Check: secrets-edit.spec.ts and secrets-delete.spec.ts.
- `workspace-compact`: Open the list, then edit a GitLab prompt and a GitHub default query. Expected: Summaries omit empty and failed counts; prompts and queries persist after reload. Check: action-presets-section.test.tsx of GitHub and GitLab, and settings-composition.spec.ts.
- `mcp-package-selector`: Set each state for an optional package and open Configuration and Core. Expected: The three states save as blocked, available, and default; Configuration has two states; Core shows Required; task switches are unchanged. Check: builtin-package-choice.test.ts, builtin-mcp-management.spec.ts, and its mobile spec.

```bash
(cd apps/web && pnpm exec vitest run components/settings/workspaces components/automations components/mcp components/github/action-presets-section.test.tsx components/gitlab/action-presets-section.test.tsx components/jira components/linear components/sentry)
(cd apps/web && pnpm e2e:run e2e/tests/settings/settings-composition.spec.ts e2e/tests/settings/builtin-mcp-management.spec.ts e2e/tests/settings/secrets-edit.spec.ts e2e/tests/settings/secrets-delete.spec.ts e2e/tests/workflow/workflow-settings.spec.ts e2e/tests/integrations/jira-settings.spec.ts e2e/tests/integrations/linear-settings.spec.ts e2e/tests/automations-settings.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-settings-composition.spec.ts e2e/tests/settings/mobile-builtin-mcp-management.spec.ts e2e/tests/settings/mobile-secrets-edit.spec.ts e2e/tests/integrations/mobile-linear-watcher-profile.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 03](task-03-pickers.md)
- [Task 04](task-04-dialog-and-errors.md)

## Risks

- An open workflow pipeline can be wider than 896px. It scrolls inside its group and does not widen the page.
- Secret creation moves from the page save bar to a dialog action. Values must never enter a retained page draft.
- Watch dialogs hold provider-specific filters that need the full 896px width.

## Parallelism

`sequential`

## Inputs

- `workspace-edit-client.tsx`.
- `secrets-settings.tsx`: `secretDraftInvalidReason`.
- `components/jira/jira-issue-watch-dialog.tsx`, the watch form pattern.

## Results

Pending.
