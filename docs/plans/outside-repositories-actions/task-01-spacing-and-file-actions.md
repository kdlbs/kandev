---
id: "01-spacing-and-file-actions"
title: "Add spacing and file actions"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-ROOT-FILES-001
  - REQ-TASKS-WORKSPACE-ROOT-FILES-004
acceptance_criteria:
  - AC-TASKS-WORKSPACE-ROOT-FILES-001.9
  - AC-TASKS-WORKSPACE-ROOT-FILES-001.10
  - AC-TASKS-WORKSPACE-ROOT-FILES-004.1
  - AC-TASKS-WORKSPACE-ROOT-FILES-004.2
  - AC-TASKS-WORKSPACE-ROOT-FILES-004.3
  - AC-TASKS-WORKSPACE-ROOT-FILES-004.4
system_design:
  - ../../specs/tasks/system-design/workspace-root-files.md
---

# Task 01 Add spacing and file actions

## Summary

Match the **Outside repositories** spacing to the repository groups, and add
file, folder, and group actions on desktop and phone.

## In scope

- `changes-panel-root-files.tsx` and its row, menu, and delete modules.
- The bottom padding after a collapsed repository in the Changes timeline.
- The `expand` label in every supported locale.

## Out of scope

Backend and agentctl changes, folder deletion, multi-selection, and renaming.

## Acceptance

1. Outside file rows match repository file rows in height, and the group header
   follows a collapsed repository without an extra gap.
2. The context menu and overflow control of a file offer the same actions.
3. Delete changes nothing until it is confirmed. A failed delete shows an error
   and keeps the row.

## Verification

Run from `apps/`:

```bash
pnpm --filter @kandev/web exec vitest run components/task/changes-
pnpm --filter @kandev/web e2e:run --host --project chromium tests/git/workspace-root-files.spec.ts
pnpm --filter @kandev/web e2e:run --host --project mobile-chrome tests/git/mobile-workspace-root-files.spec.ts
```

| Criteria | Evidence |
| --- | --- |
| `001.9` | `workspace-root-files.spec.ts` compares header alignment, row height, and the collapsed gap. |
| `001.10`, `004.1`–`004.3` | `changes-panel-root-files.test.tsx` covers row controls and menu actions. |
| `004.4` | Component tests cover cancel and confirm. The desktop and phone specs delete a file on disk. |

The identifiers in this table use the `AC-TASKS-WORKSPACE-ROOT-FILES-` prefix.

## Results

The component tests and the desktop and phone browser specs pass. Browser checks
also covered failed deletes, clipboard contents, keyboard use, focus return, and
a 500-file listing.
