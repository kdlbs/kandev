---
id: "05-secret-and-binding-editing"
title: "Secret and binding editing"
status: done
wave: 4
depends_on:
  - "04-environment-panel-inventory"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-003
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-003.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.3
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 05: Secret and binding editing

## Summary

Edit Workspace secrets and repository bindings in the panel with impact and
conflict warnings, and show the apply notice with Reset environment.

## In scope

- Workspace secret create/rename/value/delete reusing `secret-form.tsx`,
  Shared fields, share confirmation, and `SecretsDeleteDialog` reference
  conflict view (no force).
- Pre-save reference count/names (`listSecretReferences`) and Shared
  confirmation.
- Binding add/replace/remove: build the complete set from latest repository
  data, run the conflict check with the draft, warn, then
  `updateRepositoryAction`; validate with `validateRepositorySecretBindings`.
- Read-only rows with text reasons when unauthorized.
- `environmentApplyPending` UI slice entry keyed by session and task
  environment identity; notice with reset-loss warning, **Reset environment**
  via `useTaskEnvironment` and `TaskResetEnvConfirmDialog`, dismiss.
- Phone bottom-sheet editors.

## Out of scope

Env file editing and promotion (Task 06).

## Preview

[UI-01 apply notice and binding rows; UI-03 sheet](plan.md#ascii-ui-preview).

## Acceptance

1. Saving a binding preserves the repository's other bindings and marks the
   notice pending; reset (new environment identity) clears it.
2. Secret edits show the reference count first; Shared secrets require
   confirmation; deletion of a referenced secret is blocked by the conflict
   dialog.
3. A conflicting draft binding shows the launch-failure warning and still saves.

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- components/task/environment lib/state/slices/ui
cd apps/web && pnpm run typecheck && pnpm run lint
```

## Likely files

- `apps/web/components/task/environment/workspace-secret-editor.tsx`
- `apps/web/components/task/environment/repository-binding-editor.tsx`
- `apps/web/components/task/environment/environment-apply-notice.tsx`
- `apps/web/components/task/environment/save-repository-bindings.ts` (+ test)
- `apps/web/lib/state/slices/ui/` (apply-pending entry + test)
- `apps/web/src/locales/*/task.json`

## Risks

Complete-set binding writes can race a Settings edit; always rebuild from the
latest repository data immediately before save.

## Results

- Editors open in `EditorSurface`: a dialog on desktop and a bottom sheet on
  phone (`environment-editor-surface.tsx`).
- Binding edits go through `save-repository-bindings.ts`, which re-reads the
  repository (`getRepositoryAction`, new) right before the complete-set PATCH.
  The editor runs the conflict check on the draft. If the key conflicts, the
  editor shows the warning and the button changes to **Save anyway**.
- The Workspace secret editor reuses `SecretsOwnershipFields`,
  `SecretDeleteConflictDialog`, and `secretReferenceLabel`. It loads the
  references when it opens. Saving a Shared secret and deleting a secret each
  take a second confirmation click.
- Apply notice: `environmentApplyPending` lives in the UI slice
  (`environment-apply-actions.ts`). The notice opens
  `TaskResetEnvConfirmDialog` through `useTaskEnvironment`.
- Repository bindings are editable when the user has workspace team-resource
  authority (`useWorkspaceResourceManagement().canCreate`). Otherwise the
  panel shows a text reason.
- Phone rows keep separate touch-sized reveal and edit actions instead of one
  overflow menu.
- Checks: `pnpm --filter @kandev/web test -- components/task/environment
  lib/state/slices/ui lib/ws components/task/mobile` (1598 passed);
  typecheck, lint, lint:i18n, i18n:check pass. Acceptance 1 to 3 are
  exercised end to end by the Task 07 Playwright specs.
