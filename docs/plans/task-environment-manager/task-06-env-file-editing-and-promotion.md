---
id: "06-env-file-editing-and-promotion"
title: "Env file editing and promotion"
status: done
wave: 4
depends_on:
  - "04-environment-panel-inventory"
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-002
  - REQ-WORKSPACES-TASK-ENV-MANAGER-004
  - REQ-WORKSPACES-TASK-ENV-MANAGER-005
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-002.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-004.4
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.5
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.6
  - AC-WORKSPACES-TASK-ENV-MANAGER-005.7
system_design:
  - ../../specs/workspaces/system-design/task-environment-manager.md
---

# Task 06: Env file editing and promotion

## Summary

Add, change, and remove env file keys from the panel, and promote an entry to
a Workspace secret plus repository binding.

## In scope

- Env file row editor and add-key form calling `workspace.env_files.edit` with
  the listed `sha256`; stale-hash reload flow keeping the draft visible.
- Shared env file confirmation; post-save note that running processes keep
  old values (no reset offered).
- `promote-env-entry.ts` orchestration with refusal on existing binding,
  compensation delete on binding failure, and partial-success report on file
  failure; marks the apply notice pending.
- Promotion dialog (UI-02) on desktop and phone sheet.

## Out of scope

Multiline editing, external file targets.

## Preview

[UI-01 env files group; UI-02 promotion dialog](plan.md#ascii-ui-preview).

## Acceptance

1. Orchestration tests cover success, existing-binding refusal (no secret
   created), binding failure (secret deleted), and file failure (partial).
2. Edits send the listed hash; a `conflict` response shows reload.
3. Shared file saves require confirmation.

## Verification

```bash
cd apps && pnpm --filter @kandev/web test -- components/task/environment
cd apps/web && pnpm run typecheck && pnpm run lint
```

## Likely files

- `apps/web/components/task/environment/env-file-group.tsx`
- `apps/web/components/task/environment/env-file-entry-editor.tsx`
- `apps/web/components/task/environment/promote-env-entry.ts` (+ test)
- `apps/web/components/task/environment/promote-env-entry-dialog.tsx`
- `apps/web/src/locales/*/task.json`

## Risks

Promotion is not transactional across services; the compensation path must
run before reporting binding failure.

## Results

- `env-file-entry-editor.tsx` and `use-env-file-editor.ts` send every edit
  with the listed `sha256`. A `conflict` response keeps the draft and offers
  **Reload**. Renaming a key sends `remove` then `set` in one request.
  Shared files take a second confirmation click.
- After a save, the file shows a note that running processes keep their old
  values until they restart. No reset is offered.
- `promote-env-entry.ts` checks for an existing binding and validates the key
  before creating anything. If the binding write fails, it deletes the new
  secret before reporting. If only the file edit fails, it returns
  `file_failed`, and the dialog keeps the secret and binding and reports the
  partial result.
- The promotion dialog (`promote-env-entry-dialog.tsx`) reuses the ownership
  fields and asks for confirmation before creating a Shared secret.
- Checks: `pnpm --filter @kandev/web test -- components/task/environment`
  (21 passed); typecheck, lint, lint:i18n, i18n:check pass.
