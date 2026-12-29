---
created: 2026-12-29
status: complete
requirements:
  - REQ-TASKS-WORKSPACE-ROOT-FILES-001
  - REQ-TASKS-WORKSPACE-ROOT-FILES-004
system_design:
  - ../../specs/tasks/system-design/workspace-root-files.md
legacy_specs: []
---

# Outside repositories spacing and file actions

## Outcome

**Outside repositories** uses the same row height, inset, and collapsed spacing
as the repository groups above it. Users can copy paths, download, move, or
delete a file from its row, without locating it again in the Files panel.

## Scope

- Row and header spacing, file sizes, and hover actions.
- Context menus for files, folders, and the group heading.
- Delete confirmation on desktop and phone.
- The **Files outside repositories** section in
  [Git operations](../../public/git-operations.md).

## Out of scope

File discovery, workspace APIs, folder deletion, multi-selection, and renaming.

## Technical approach

Follow [File actions](../../specs/tasks/system-design/workspace-root-files.md#file-actions)
and [Frontend](../../specs/tasks/system-design/workspace-root-files.md#frontend).
Reuse the existing file operations, path copy hook, and confirmation components.

## Work order

- [x] [Task 01 Add spacing and file actions](task-01-spacing-and-file-actions.md) — complete

## Risks

- A deleted file is not in Git and cannot be restored. Every delete path asks
  for confirmation and shows the full root-relative path.
- A listing can hold 500 files. The section shares one context menu so that
  expanding it does not mount one menu per row.
