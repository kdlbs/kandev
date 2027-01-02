# Settings dialog inventory

Every first-party file that renders a dialog from a settings page, with its target size and owning work order.
The source is a search for `DialogContent` and `AlertDialogContent` on 2027-01-01. Repeat that search in Task 10.
Sizes are 448px (`confirm`), 512px (`form`), and 896px (`wide`). A file with several dialogs uses the listed size for its main one.
Correct a size when its content shows that another step fits, and record the reason in the work order.

## Task 04

| File in `apps/web/` | Size |
| --- | --- |
| `components/settings/settings-floating-save.tsx` | confirm |
| `components/settings/utility-agent-dialog.tsx` | form |

## Task 05

| File in `apps/web/` | Size |
| --- | --- |
| `components/settings/agent-profile-delete-dialog.tsx` | confirm |

## Task 07

| File in `apps/web/` | Size |
| --- | --- |
| `app/settings/agents/[agentId]/agent-setup-parts.tsx` | confirm |
| `app/settings/agents/agent-options-dialog.tsx` | form |
| `app/settings/executor/[id]/page.tsx` | form |
| `app/settings/executors/k8s/[executorId]/page.tsx` | form |
| `app/settings/executors/page.tsx` | form |
| `components/settings/add-tui-agent-dialog.tsx` | form |
| `components/settings/agent-runtime-update-guidance-surface.tsx` | form |
| `components/settings/agent-runtime-update-overview.tsx` | wide |
| `components/settings/agent-runtime-update-surface.tsx` | form |
| `components/settings/agents/held-profiles-card.tsx` | confirm |
| `components/settings/antigravity-login-dialog.tsx` | wide |
| `components/settings/codex-login-dialog.tsx` | wide |
| `components/settings/environment-setup/setup-script-editor.tsx` | wide |
| `components/settings/environment-setup/start-setup-dialog.tsx` | form |
| `components/settings/executor-profile-dialog.tsx` | form |
| `components/settings/llm-proxy-handle-form.tsx` | form |
| `components/settings/llm-proxy-handle-revoke-confirmation.tsx` | confirm |
| `components/settings/minimax-login-region.tsx` | form |
| `components/settings/plugin-executor-profile-dialog.tsx` | wide |
| `components/settings/profile-capability-helpers.tsx` | form |
| `components/settings/profile-edit/llm-proxy-binding-editor.tsx` | form |
| `components/settings/profile-edit/llm-proxy-conflict-confirmation.tsx` | confirm |
| `components/settings/profile-edit/profile-edit-page-chrome.tsx` | form |
| `components/settings/profile-edit/profile-scripts-group.tsx` | wide |
| `components/settings/prompt-conflict-review-dialog.tsx` | wide |
| `components/settings/prompt-import-dialog.tsx` | wide |
| `components/settings/prompt-sync-dialog.tsx` | form |
| `components/settings/pty-terminal-dialog.tsx` | wide |
| `components/settings/ssh-connections/installation-surface.tsx` | form |
| `components/settings/ssh-workspace-remove-dialog.tsx` | confirm |

## Task 08

| File in `apps/web/` | Size |
| --- | --- |
| `components/settings/account/api-tokens-dialog-shell.tsx` | form |
| `components/settings/plugins/install-plugin-dialog.tsx` | form |
| `components/settings/plugins/marketplace-preview-gallery.tsx` | wide |
| `components/settings/plugins/marketplace-sources-dialog.tsx` | form |
| `components/settings/plugins/theme-import-dialog.tsx` | form |
| `components/settings/sso/sso-links-panel.tsx` | form |
| `components/settings/sso/sso-policy-panels.tsx` | form |
| `components/settings/sso/sso-rule-editor.tsx` | wide |
| `components/settings/system/bundle-customizer.tsx` | wide |
| `components/settings/system/cleanup-dialog-shell.tsx` | wide |
| `components/settings/system/coordinator-level-setting.tsx` | confirm |
| `components/settings/system/create-user-dialog.tsx` | form |
| `components/settings/system/database-shrink.tsx` | confirm |
| `components/settings/system/factory-reset-dialog.tsx` | confirm |
| `components/settings/system/installation-controls-settings.tsx` | confirm |
| `components/settings/system/invite-dialog.tsx` | form |
| `components/settings/system/organizations/delete-org-dialog.tsx` | confirm |
| `components/settings/system/organizations/org-admin-dialog.tsx` | form |
| `components/settings/system/restart-progress-dialog.tsx` | form |
| `components/settings/system/restore-dialog.tsx` | wide |
| `components/settings/system/storage/storage-cleanup-review.tsx` | form |
| `components/settings/system/storage/storage-confirmation-dialogs.tsx` | confirm |
| `components/settings/system/updates-card.tsx` | confirm |
| `components/settings/units/unit-members-dialog.tsx` | form |

## Task 09

| File in `apps/web/` | Size |
| --- | --- |
| `app/settings/workspace/workflow-import-profile-selection.tsx` | wide |
| `app/settings/workspace/workspace-add-remote-repository-dialog.tsx` | form |
| `app/settings/workspace/workspace-edit-client.tsx` | form |
| `app/settings/workspace/workspace-repositories-dialog.tsx` | wide |
| `app/settings/workspace/workspace-repository-set-editor.tsx` | wide |
| `app/settings/workspace/workspace-workflows-dialogs.tsx` | wide |
| `components/automations/automation-credential-choice-controls.tsx` | form |
| `components/automations/automation-delete-confirm-dialog.tsx` | confirm |
| `components/automations/managed-automation-import-dialog.tsx` | form |
| `components/automations/runs-section.tsx` | form |
| `components/automations/webhook-created-dialog.tsx` | form |
| `components/github/github-app-policy-dialog.tsx` | form |
| `components/github/github-connection-dialog.tsx` | wide |
| `components/github/github-permissions-dialog.tsx` | form |
| `components/github/issue-watch-dialog.tsx` | wide |
| `components/github/review-watch-dialog.tsx` | wide |
| `components/gitlab/delete-watch-dialog.tsx` | confirm |
| `components/gitlab/watch-dialog.tsx` | wide |
| `components/jira/jira-issue-watch-dialog.tsx` | wide |
| `components/linear/linear-issue-watch-dialog.tsx` | wide |
| `components/sentry/sentry-issue-watch-dialog.tsx` | wide |
| `components/settings/canvas-lifecycle-dialogs.tsx` | form |
| `components/settings/canvas-release-review.tsx` | wide |
| `components/settings/canvas-rename-dialog.tsx` | form |
| `components/settings/canvas-share-dialog.tsx` | wide |
| `components/settings/copy-move-secret-dialog.tsx` | form |
| `components/settings/plugins/canvas-install-dialog.tsx` | wide |
| `components/settings/repository-branch-policies.tsx` | wide |
| `components/settings/repository-delete-dialog.tsx` | confirm |
| `components/settings/secrets-delete-dialog.tsx` | confirm |
| `components/settings/secrets-share-confirmation.tsx` | confirm |
| `components/settings/secrets-usage-dialog.tsx` | form |
| `components/settings/workflow-card-dialogs.tsx` | form |
| `components/settings/workflow-cycle-diagnostic.tsx` | wide |
| `components/settings/workflow-export-dialog.tsx` | wide |
| `components/settings/workflow-sync-dialog.tsx` | form (kept off the shared shell: it morphs in place through `MobileConfirmationHost` for the remove confirmation and owns enter-to-confirm behavior across that state) |
| `components/settings/workspace-canvases-page.tsx` | confirm |
| `components/settings/workspaces/mcp-assignment-chooser.tsx` | form |
| `components/settings/workspaces/mcp-marketplace.tsx` | wide |
| `components/settings/workspaces/mcp-settings.tsx` | form |
| `components/settings/workspaces/mcp-usage.tsx` | form |
| `components/settings/workspaces/workspace-clone-dialog.tsx` | form |

## Not in scope

These dialogs open from task or integration workbench surfaces, not from settings pages.

- `components/github/my-github/save-preset-dialog.tsx`
- `components/github/pr-ci-automation-prompt-dialog.tsx`
- `components/gitlab/mr-auto-fix-prompt-dialog.tsx`
- `components/gitlab/mr-detail-panel.tsx`
- `components/gitlab/my-gitlab/save-preset-dialog.tsx`
- `components/gitlab/task-mr-link-dialog.tsx`
- `components/jira/jira-ticket-dialog.tsx`
- `components/linear/linear-issue-dialog.tsx`
- `components/sentry/sentry-issue-dialog.tsx`
