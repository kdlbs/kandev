---
id: "08-preferences-system"
specification_version: 1
title: "Preferences, system, account, and plugins"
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
  - REQ-UI-SETTINGS-COMPOSITION-002
  - REQ-UI-SETTINGS-COMPOSITION-007
  - REQ-PLATFORM-ROLLOUT-003
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-001.1
  - AC-UI-SETTINGS-COMPOSITION-001.2
  - AC-UI-SETTINGS-COMPOSITION-001.5
  - AC-UI-SETTINGS-COMPOSITION-001.6
  - AC-UI-SETTINGS-COMPOSITION-006.2
  - AC-UI-SETTINGS-COMPOSITION-006.3
  - AC-UI-SETTINGS-COMPOSITION-006.4
  - AC-UI-SETTINGS-COMPOSITION-004.2
  - AC-UI-SETTINGS-FORMS-002.1
  - AC-UI-SETTINGS-FORMS-002.9
  - AC-UI-SETTINGS-FORMS-003.4
  - AC-UI-SETTINGS-COMPOSITION-002.1
  - AC-UI-SETTINGS-COMPOSITION-002.2
  - AC-UI-SETTINGS-COMPOSITION-002.3
  - AC-UI-SETTINGS-COMPOSITION-002.8
  - AC-UI-SETTINGS-COMPOSITION-007.7
  - AC-UI-SETTINGS-COMPOSITION-007.8
  - AC-UI-SETTINGS-COMPOSITION-007.9
  - AC-UI-SETTINGS-COMPOSITION-007.10
  - AC-PLATFORM-ROLLOUT-003.1
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
  - ../../specs/ui/system-design/settings-composition.md
  - ../../specs/ui/system-design/settings-forms.md
---

# Task 08: Preferences, system, account, and plugins

## Summary

Convert the preferences, system, account, and plugin families to the shared frame, rows, dialogs, and errors.

## In scope

- Task Behavior groups, flag rows with details, and the language server table.
- Appearance, Layouts, Terminal & Editors, Notifications, Keyboard Shortcuts, Status, Data & Logs, Storage, Installation controls, Feature Toggles, Updates, About, Changelog, users, organizations, tokens, sign-in policy, and plugins.
- Every dialog listed for Task 08 in the [dialog inventory](dialog-inventory.md).

## Out of scope

- Plugin-owned content and the plugin SDK.

## Acceptance

- No page in the family nests a card in another card.
- Each listed dialog uses the shared shell or records a reason in the inventory.
- A page whose save is blocked by specific fields publishes them as `invalidFields`. `invalidReason` alone remains only for causes without a field, such as permissions or loading.

## UI mocks

`width-b` and `new-err-page`. Required: one group per topic, controls on the right, and an error with Retry in place of a failed section.
The views are described in the [plan](plan.md#ui-mocks).

## Scenarios

```json
{"version":1,"inputs":["apps/web/app/settings/plugins/[pluginId]/page.tsx","apps/web/app/settings/plugins/page.tsx","apps/web/components/settings/account/api-tokens-dialog-shell.tsx","apps/web/components/settings/account/api-tokens-external-fields.tsx","apps/web/components/settings/account/api-tokens-rows.tsx","apps/web/components/settings/account/api-tokens.tsx","apps/web/components/settings/account/security-settings.tsx","apps/web/components/settings/account/sso-account-card.tsx","apps/web/components/settings/appearance-account-sections.tsx","apps/web/components/settings/changelog-settings.tsx","apps/web/components/settings/editors-settings.tsx","apps/web/components/settings/general-settings.tsx","apps/web/components/settings/layouts/layout-editor-toolbar.tsx","apps/web/components/settings/layouts/layout-editor.tsx","apps/web/components/settings/layouts/layout-profile-delete-confirmation.tsx","apps/web/components/settings/layouts/layout-profile-list.tsx","apps/web/components/settings/layouts/layout-settings.tsx","apps/web/components/settings/lsp-language-cards.test.tsx","apps/web/components/settings/lsp-language-cards.tsx","apps/web/components/settings/lsp-language-options.ts","apps/web/components/settings/mcp-task-agent-profile-default-settings.test.tsx","apps/web/components/settings/mcp-task-agent-profile-default-settings.tsx","apps/web/components/settings/notifications-settings.tsx","apps/web/components/settings/plugins/canvas-install-dialog.tsx","apps/web/components/settings/plugins/canvas-marketplace-detail.tsx","apps/web/components/settings/plugins/canvas-marketplace.tsx","apps/web/components/settings/plugins/file-preview-policy.tsx","apps/web/components/settings/plugins/install-plugin-dialog.tsx","apps/web/components/settings/plugins/marketplace-browser.tsx","apps/web/components/settings/plugins/marketplace-entry-row.tsx","apps/web/components/settings/plugins/marketplace-preview-gallery.tsx","apps/web/components/settings/plugins/marketplace-sources-dialog.tsx","apps/web/components/settings/plugins/plugin-capability-approval-audit.tsx","apps/web/components/settings/plugins/plugin-capability-approval-editor.tsx","apps/web/components/settings/plugins/plugin-capability-approval-fields.tsx","apps/web/components/settings/plugins/plugin-capability-approval.tsx","apps/web/components/settings/plugins/plugin-config-form.tsx","apps/web/components/settings/plugins/plugin-detail.tsx","apps/web/components/settings/plugins/plugin-error-diagnostic.tsx","apps/web/components/settings/plugins/plugin-identity-links.tsx","apps/web/components/settings/plugins/plugin-manifest-card.tsx","apps/web/components/settings/plugins/plugin-repo-link.tsx","apps/web/components/settings/plugins/plugin-repository-transport.tsx","apps/web/components/settings/plugins/plugin-row.tsx","apps/web/components/settings/plugins/plugin-shortcuts-card.tsx","apps/web/components/settings/plugins/plugin-status-badge.tsx","apps/web/components/settings/plugins/plugin-update-status.tsx","apps/web/components/settings/plugins/plugins-settings.tsx","apps/web/components/settings/plugins/theme-import-dialog.tsx","apps/web/components/settings/plugins/theme-marketplace.tsx","apps/web/components/settings/plugins/uninstall-plugin-dialog.tsx","apps/web/components/settings/settings-card.tsx","apps/web/components/settings/settings-control.ts","apps/web/components/settings/settings-dialog.tsx","apps/web/components/settings/settings-error.tsx","apps/web/components/settings/settings-floating-save.tsx","apps/web/components/settings/settings-group.tsx","apps/web/components/settings/settings-page-template.tsx","apps/web/components/settings/settings-save-provider.tsx","apps/web/components/settings/settings-typography.tsx","apps/web/components/settings/sso/sso-binding-status.tsx","apps/web/components/settings/sso/sso-coverage-panel.tsx","apps/web/components/settings/sso/sso-create-draft-form.tsx","apps/web/components/settings/sso/sso-links-panel.tsx","apps/web/components/settings/sso/sso-policy-editor.tsx","apps/web/components/settings/sso/sso-policy-panels.tsx","apps/web/components/settings/sso/sso-recovery-panel.tsx","apps/web/components/settings/sso/sso-rule-editor.tsx","apps/web/components/settings/sso/sso-settings.tsx","apps/web/components/settings/system/about-card.tsx","apps/web/components/settings/system/about-settings.tsx","apps/web/components/settings/system/action-button-content.tsx","apps/web/components/settings/system/archived-data-retention-card.tsx","apps/web/components/settings/system/archived-data-retention-fields.tsx","apps/web/components/settings/system/archived-data-retention-results.tsx","apps/web/components/settings/system/backups-table.tsx","apps/web/components/settings/system/bundle-customizer.tsx","apps/web/components/settings/system/cleanup-analysis-panel.tsx","apps/web/components/settings/system/cleanup-custom-ages.tsx","apps/web/components/settings/system/cleanup-dialog-shell.tsx","apps/web/components/settings/system/cleanup-review.tsx","apps/web/components/settings/system/cleanup-run-panel.tsx","apps/web/components/settings/system/cleanup-schedule.tsx","apps/web/components/settings/system/cleanup-selection-controls.tsx","apps/web/components/settings/system/cleanup-storage-summary.tsx","apps/web/components/settings/system/cleanup-test-fixtures.tsx","apps/web/components/settings/system/coordinator-level-setting.tsx","apps/web/components/settings/system/create-user-dialog.tsx","apps/web/components/settings/system/data-logs-settings.tsx","apps/web/components/settings/system/database-cleanup.tsx","apps/web/components/settings/system/database-details.tsx","apps/web/components/settings/system/database-shrink.tsx","apps/web/components/settings/system/database-stats-card.tsx","apps/web/components/settings/system/disk-usage-card.tsx","apps/web/components/settings/system/factory-reset-dialog.tsx","apps/web/components/settings/system/feature-toggle-card.test.tsx","apps/web/components/settings/system/feature-toggle-card.tsx","apps/web/components/settings/system/feature-toggles-route.tsx","apps/web/components/settings/system/feature-toggles-settings.tsx","apps/web/components/settings/system/health-issues-card.tsx","apps/web/components/settings/system/installation-controls-route.tsx","apps/web/components/settings/system/installation-controls-settings.tsx","apps/web/components/settings/system/invite-dialog.tsx","apps/web/components/settings/system/job-progress-indicator.tsx","apps/web/components/settings/system/licenses-list.tsx","apps/web/components/settings/system/log-viewer.tsx","apps/web/components/settings/system/maintenance-progress-section.tsx","apps/web/components/settings/system/message-queue-settings.tsx","apps/web/components/settings/system/organizations/create-org-card.tsx","apps/web/components/settings/system/organizations/delete-org-dialog.tsx","apps/web/components/settings/system/organizations/org-admin-dialog.tsx","apps/web/components/settings/system/organizations/organizations-page.tsx","apps/web/components/settings/system/restart-progress-dialog.tsx","apps/web/components/settings/system/restore-dialog.tsx","apps/web/components/settings/system/retention-settings-card.tsx","apps/web/components/settings/system/retention-shared.tsx","apps/web/components/settings/system/retention-status-card.tsx","apps/web/components/settings/system/runtime-flag-groups.ts","apps/web/components/settings/system/self-update-progress.tsx","apps/web/components/settings/system/session-capacity-grade-editor.tsx","apps/web/components/settings/system/session-capacity-settings.tsx","apps/web/components/settings/system/storage-settings.tsx","apps/web/components/settings/system/storage/storage-action-button.tsx","apps/web/components/settings/system/storage/storage-actions.tsx","apps/web/components/settings/system/storage/storage-adoption-field.tsx","apps/web/components/settings/system/storage/storage-cleanup-review.tsx","apps/web/components/settings/system/storage/storage-confirmation-dialogs.tsx","apps/web/components/settings/system/storage/storage-disk-capacity-card.tsx","apps/web/components/settings/system/storage/storage-docker-rule-details.tsx","apps/web/components/settings/system/storage/storage-go-cache-result.tsx","apps/web/components/settings/system/storage/storage-go-rule-details.tsx","apps/web/components/settings/system/storage/storage-maintenance-settings.tsx","apps/web/components/settings/system/storage/storage-overview-card.tsx","apps/web/components/settings/system/storage/storage-policy-card-root.tsx","apps/web/components/settings/system/storage/storage-policy-card-rules.tsx","apps/web/components/settings/system/storage/storage-policy-card.tsx","apps/web/components/settings/system/storage/storage-policy-disclosure.tsx","apps/web/components/settings/system/storage/storage-policy-fields.tsx","apps/web/components/settings/system/storage/storage-policy-rule-details.tsx","apps/web/components/settings/system/storage/storage-quarantine-card.tsx","apps/web/components/settings/system/storage/storage-run-history.tsx","apps/web/components/settings/system/storage/storage-run-result-details.tsx","apps/web/components/settings/system/storage/storage-setting-help.tsx","apps/web/components/settings/system/storage/storage-temporary-entries.tsx","apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx","apps/web/components/settings/system/system-page-shell.tsx","apps/web/components/settings/system/system-route-shell.tsx","apps/web/components/settings/system/task-memory-settings.tsx","apps/web/components/settings/system/tool-payload-retention-card.tsx","apps/web/components/settings/system/tool-payload-retention-fields.tsx","apps/web/components/settings/system/tool-payload-retention-results.tsx","apps/web/components/settings/system/ui-state-card.tsx","apps/web/components/settings/system/update-channel-control.tsx","apps/web/components/settings/system/updates-card.tsx","apps/web/components/settings/system/users-table.tsx","apps/web/components/settings/system/version-summary-card.tsx","apps/web/components/settings/terminal-editors-settings.tsx","apps/web/components/settings/terminal-settings.tsx","apps/web/components/settings/units/unit-members-dialog.tsx","apps/web/components/settings/units/units-page.tsx","apps/web/e2e/tests/lsp/lsp-file-intelligence.spec.ts","apps/web/e2e/tests/settings/mobile-settings-composition.spec.ts","apps/web/e2e/tests/settings/settings-composition.spec.ts","apps/web/e2e/tests/system/settings-header-tabs.spec.ts","apps/web/src/locales/en/settings.json","apps/web/src/locales/en/system.json","apps/web/src/locales/fr/settings.json","apps/web/src/locales/fr/system.json","apps/web/src/locales/ja/settings.json","apps/web/src/locales/ja/system.json","apps/web/src/locales/ko/settings.json","apps/web/src/locales/ko/system.json","apps/web/src/locales/pseudo/settings.json","apps/web/src/locales/pseudo/system.json","apps/web/src/locales/pt-pt/settings.json","apps/web/src/locales/pt-pt/system.json","apps/web/src/locales/zh-cn/settings.json","apps/web/src/locales/zh-cn/system.json","apps/web/src/locales/zh-hk/settings.json","apps/web/src/locales/zh-hk/system.json","apps/web/src/locales/zh-tw/settings.json","apps/web/src/locales/zh-tw/system.json"],"scenarios":[{"id":"system-family","ac":["AC-UI-SETTINGS-COMPOSITION-001.1","AC-UI-SETTINGS-COMPOSITION-001.2","AC-UI-SETTINGS-COMPOSITION-001.5","AC-UI-SETTINGS-COMPOSITION-001.6","AC-UI-SETTINGS-COMPOSITION-006.2","AC-UI-SETTINGS-COMPOSITION-006.3","AC-UI-SETTINGS-COMPOSITION-006.4"],"setup":"Seeded users, tokens, backups, and plugins","action":"Open each page in the family","expected":"Shared frame, no nested cards, aligned controls","check":"settings-composition.spec.ts family cases","surfaces":["desktop"],"owner":"08-preferences-system"},{"id":"system-phone","ac":["AC-UI-SETTINGS-COMPOSITION-004.2"],"setup":"Pixel 5","action":"Open each page and one table","expected":"No document overflow; tables scroll inside their group","check":"mobile-settings-composition.spec.ts","surfaces":["phone"],"owner":"08-preferences-system"},{"id":"system-confirm","ac":["AC-UI-SETTINGS-FORMS-002.1","AC-UI-SETTINGS-FORMS-002.9","AC-UI-SETTINGS-FORMS-003.4"],"setup":"A failing delete and a failing section load","action":"Confirm a token deletion, tap outside on a phone, and retry the section","expected":"Consequence and error are visible; outside tap does nothing; other sections work","check":"system-confirmation-dialogs.test.tsx and mobile-management-confirmations.spec.ts","surfaces":["desktop","phone"],"owner":"08-preferences-system"},{"id":"task-behavior-groups","ac":["AC-UI-SETTINGS-COMPOSITION-002.1","AC-UI-SETTINGS-COMPOSITION-002.2","AC-UI-SETTINGS-COMPOSITION-002.3","AC-UI-SETTINGS-COMPOSITION-002.8"],"setup":"Default preferences","action":"Open each Task Behavior tab and change the profile for agent-created tasks","expected":"Approved groups in order; one profile selector; the choice persists after reload","check":"mcp-task-agent-profile-default-settings.test.tsx and settings-composition.spec.ts","surfaces":["desktop","phone"],"owner":"08-preferences-system"},{"id":"compact-switches","ac":["AC-UI-SETTINGS-COMPOSITION-007.7","AC-UI-SETTINGS-COMPOSITION-007.8","AC-UI-SETTINGS-COMPOSITION-007.9","AC-UI-SETTINGS-COMPOSITION-007.10","AC-PLATFORM-ROLLOUT-003.1"],"setup":"One locked flag, one pending change, and one failing save","action":"Open flag rows, change a flag, and change a language server","expected":"Closed rows show lock, Restart needed, and save errors; open rows show risk, values, source, and reset; installation details stay visible","check":"feature-toggle-card.test.tsx, lsp-language-cards.test.tsx, and settings-composition.spec.ts","surfaces":["desktop","phone"],"owner":"08-preferences-system"}]}
```

## Verification

- `system-family`: Open each page in the family. Expected: Shared frame, no nested cards, aligned controls. Check: settings-composition.spec.ts family cases.
- `system-phone`: Open each page and one table. Expected: No document overflow; tables scroll inside their group. Check: mobile-settings-composition.spec.ts.
- `system-confirm`: Confirm a token deletion, tap outside on a phone, and retry the section. Expected: Consequence and error are visible; outside tap does nothing; other sections work. Check: system-confirmation-dialogs.test.tsx and mobile-management-confirmations.spec.ts.
- `task-behavior-groups`: Open each Task Behavior tab and change the profile for agent-created tasks. Expected: Approved groups in order; one profile selector; the choice persists after reload. Check: mcp-task-agent-profile-default-settings.test.tsx and settings-composition.spec.ts.
- `compact-switches`: Open flag rows, change a flag, and change a language server. Expected: Closed rows show lock, Restart needed, and save errors; open rows show risk, values, source, and reset; installation details stay visible. Check: feature-toggle-card.test.tsx, lsp-language-cards.test.tsx, and settings-composition.spec.ts.

```bash
(cd apps/web && pnpm exec vitest run components/settings/lsp-language-cards.test.tsx components/settings/mcp-task-agent-profile-default-settings.test.tsx components/settings/system components/settings/account components/settings/plugins)
(cd apps/web && pnpm e2e:run e2e/tests/settings/settings-composition.spec.ts e2e/tests/settings/layout-profiles.spec.ts e2e/tests/system/settings-header-tabs.spec.ts e2e/tests/terminal/terminal-settings.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/settings/mobile-settings-composition.spec.ts e2e/tests/settings/mobile-management-confirmations.spec.ts)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity)
```

## Files likely touched

The scenario inputs above.

## Dependencies

- [Task 03](task-03-pickers.md)
- [Task 04](task-04-dialog-and-errors.md)

## Risks

- Restart and factory reset confirmations have their own close rules. Keep them.
- Layout and log pages size their content from the container width.

## Parallelism

`sequential`

## Inputs

- `system/system-page-shell.tsx`.
- `general-settings.tsx`.
- `system/cleanup-dialog-shell.tsx`.

## Results

Pending.
