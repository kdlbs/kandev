---
id: "02-editor-and-preview"
specification_version: 1
title: "Explain and verify restoration in the workflow editor"
status: done
wave: 2
depends_on: []
finishes_after: ["01-session-preferences"]
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-SESSION-SETTINGS-001
  - REQ-TASKS-WORKFLOW-MOVE-PREVIEW-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
system_design:
  - ../../specs/tasks/system-design/workflow-session-settings.md
  - ../../specs/tasks/system-design/workflow-move-preview.md
  - ../../specs/tasks/system-design/workflow-profile-session-lifecycle.md
acceptance_criteria:
  - AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7
  - AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.12
  - AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3
---

# Task 02: Explain and verify restoration in the workflow editor

## Summary

Update localized labels, help, carry warnings and preview notices across all locales. Invalidate preview on preference changes. Preserve `restore_original` and add `restore_user_settings` in the action type, selector and carry analysis. Add `user_session_settings` to SESSION_METADATA_KEYS. Retain originalSessionReference for initial routing only. Verify the preview component maps missing_original_snapshot and existing original and step_rule sources. The pending capture marker is not a preview input. Update tasks-and-workflows.md with the example and compatibility note. Use mock ACP for both browsers.

## In scope

Explain and verify restoration in the workflow editor using the files below.

## Out of scope

No profile routing, provider protocol, permission or schema changes.

## Acceptance

- Desktop and phone show both localized actions and help without overflow. Both tokens round-trip and conflicting or synced edits stay blocked.
- Each prediction matches B in chat with no extra tab or false warning.

## ASCII UI preview

Settings > Workflow > Step, expanded rule (AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7). [Full plan](plan.md#ascii-ui-preview)

```text
[x] Override session options
[Agent family v]
[Operation v]
  Set
  Keep
  Restore original
  Restore user settings (selected)
Use your latest chat choices.
Other settings return to their starting values.
[Save]
```

Shared desktop and phone order. Keep the existing editor scroll area, wrap help on phones and keep the save action reachable. The label and field order matter, spacing is illustrative. A fixed target disables the conflicting choice.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/workflow-session-config-editor.tsx",
    "apps/web/components/settings/workflow-session-config-editor.test.tsx",
    "apps/web/components/settings/workflow-session-config-rule-card.tsx",
    "apps/web/components/settings/workflow-session-config-carry-warning.tsx",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts",
    "apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.test.ts",
    "apps/web/e2e/tests/workflow/workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-move-preview.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts",
    "apps/web/e2e/tests/workflow/mobile-workflow-move-preview.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/tasks-and-workflows.md",
    "apps/web/components/task/workflow-move-preview.tsx",
    "apps/web/lib/types/workflow-actions.ts",
    "apps/web/lib/workflows/session-config-carry-analysis.ts",
    "apps/web/lib/workflows/session-config-carry-analysis.test.ts"
  ],
  "scenarios": [
    {
      "id": "editor-desktop",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.12"
      ],
      "owner": "02-editor-and-preview",
      "setup": "Editable and synced workflows with a saved restore rule",
      "action": "Choose each restore action via selector and carry warning, save, export and import, reload, try conflicting target",
      "expected": "Distinct localized labels and help, both tokens retained, no overflow, synced and conflicting edits blocked",
      "check": "workflow-settings Playwright and editor unit tests",
      "surfaces": [
        "desktop/editor",
        "desktop/disabled"
      ]
    },
    {
      "id": "preview-desktop",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3"
      ],
      "owner": "02-editor-and-preview",
      "setup": "Reuse B with a manual model overwritten by Set",
      "action": "Preview and apply both restores separately, edit a preference, reopen preview, move and reload",
      "expected": "Starting model for original and latest chat choice for user settings match B after move. No extra tab or false warning.",
      "check": "workflow-move-preview Playwright and revision hook test",
      "surfaces": [
        "desktop/preview",
        "desktop/restored"
      ]
    },
    {
      "id": "editor-phone",
      "ac": [
        "AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.7",
        "AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.12"
      ],
      "owner": "02-editor-and-preview",
      "setup": "Editable and synced workflows with a saved restore rule",
      "action": "Choose each restore action via selector and carry warning, save, export and import, reload, try conflicting target",
      "expected": "Distinct localized labels and help, both tokens retained, no overflow, synced and conflicting edits blocked",
      "check": "workflow-settings Playwright and editor unit tests",
      "surfaces": [
        "phone/editor",
        "phone/disabled"
      ]
    },
    {
      "id": "preview-phone",
      "ac": [
        "AC-TASKS-WORKFLOW-MOVE-PREVIEW-001.3"
      ],
      "owner": "02-editor-and-preview",
      "setup": "Reuse B with a manual model overwritten by Set",
      "action": "Preview and apply both restores separately, edit a preference, reopen preview, move and reload",
      "expected": "Starting model for original and latest chat choice for user settings match B after move. No extra tab or false warning.",
      "check": "workflow-move-preview Playwright and revision hook test",
      "surfaces": [
        "phone/preview",
        "phone/restored"
      ]
    }
  ]
}
```

## Verification

The highest risk is restoring another tab’s model. Use distinct starting values and compare both sessions before and after the move. Save desktop and phone screenshots of each named state and the Playwright reports. Repeat editor acceptance on both layouts.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/workflows/session-config-carry-analysis.test.ts components/settings/workflow-session-config-editor.test.tsx hooks/domains/kanban/use-workflow-move-preview-revision.test.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-settings.spec.ts tests/workflow/workflow-move-preview.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-settings.spec.ts tests/workflow/mobile-workflow-move-preview.spec.ts)
node scripts/validate-public-docs.mjs
git diff --check
```

## Files likely touched

- apps/web/components/task/workflow-move-preview.tsx
- apps/web/lib/types/workflow-actions.ts
- apps/web/lib/workflows/session-config-carry-analysis.ts
- apps/web/lib/workflows/session-config-carry-analysis.test.ts
- apps/web/components/settings/workflow-session-config-editor.tsx
- apps/web/components/settings/workflow-session-config-editor.test.tsx
- apps/web/components/settings/workflow-session-config-rule-card.tsx
- apps/web/components/settings/workflow-session-config-carry-warning.tsx
- apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts
- apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.test.ts
- apps/web/e2e/tests/workflow/workflow-settings.spec.ts
- apps/web/e2e/tests/workflow/workflow-move-preview.spec.ts
- apps/web/e2e/tests/workflow/mobile-workflow-settings.spec.ts
- apps/web/e2e/tests/workflow/mobile-workflow-move-preview.spec.ts
- apps/web/src/locales/en/task.json
- apps/web/src/locales/en/workflows.json
- apps/web/src/locales/fr/task.json
- apps/web/src/locales/fr/workflows.json
- apps/web/src/locales/ja/task.json
- apps/web/src/locales/ja/workflows.json
- apps/web/src/locales/ko/task.json
- apps/web/src/locales/ko/workflows.json
- apps/web/src/locales/pseudo/task.json
- apps/web/src/locales/pseudo/workflows.json
- apps/web/src/locales/pt-pt/task.json
- apps/web/src/locales/pt-pt/workflows.json
- apps/web/src/locales/zh-cn/task.json
- apps/web/src/locales/zh-cn/workflows.json
- apps/web/src/locales/zh-hk/task.json
- apps/web/src/locales/zh-hk/workflows.json
- apps/web/src/locales/zh-tw/task.json
- apps/web/src/locales/zh-tw/workflows.json
- docs/public/tasks-and-workflows.md

## Dependencies

Local copy work can start independently. Browser verification requires 01-session-preferences.

## Risks

Mixed runtime state can hide lost manual choices. Check the restored option as well as the model.

## Parallelism

sequential

## Inputs

See the linked design and the existing tests in the scenario inputs.

## Results

Updated all localized workflow labels, help copy, carry-forward actions, and move-preview wording for both restore operations. Added `restore_user_settings` to workflow action types, carry analysis, and the editor selector with per-operation help text. Fixed targets and fixed profiles disable the conflicting conditional toggle. Added `user_session_settings` to preview revision inputs while excluding the pending capture marker. Updated the public task/workflow guide with the example and compatibility note.

Verification passed:

- Frontend unit tests for carry analysis, editor, carry warning, preview revision, and preview localization (42 tests).
- Playwright chromium: workflow editor and move preview cases passed (4 tests), including selecting, saving, and reloading `restore_user_settings`.
- Playwright mobile-chrome: mobile workflow editor and move preview cases passed (2 tests), including touch-sized restore selection, fallback help, and no horizontal overflow.
- `pnpm run i18n:check` and pseudo locale regeneration.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check`.
