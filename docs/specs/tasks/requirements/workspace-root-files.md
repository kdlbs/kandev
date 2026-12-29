---
status: active
system: tasks
created: 2026-11-18
owners:
  - kandev
---

# Workspace Root Files Requirements

## Overview

A multi-repository task places each Git checkout in a shared task workspace
directory. Agents sometimes write files into that shared directory, next to the
checkouts. These files exist on disk and can be opened from chat, but no
repository reports them, so **Changes** omits them. The user then has no
place to find agent output that does not belong to a checkout yet.

This capability shows those files in Changes. The user can open, copy the path
of, download, or delete them. The user can also move a file into a chosen
checkout, where the existing Git actions take over. The tasks system owns the contract because it owns the
multi-repository task workspace layout ([multi-branch tasks](multi-branch.md)).
Per-repository Git status remains owned by
[workspace Git status](../../platform/requirements/workspace-git-status.md).

Source: [kdlbs/kandev#5372](https://github.com/kdlbs/kandev/issues/5372).

## Terminology

- **Task workspace root:** The directory that contains the checkouts of a
  multi-repository task. It is not itself a Git repository.
- **Checkout directory:** A directory under the task workspace root that the
  workspace tracks as a repository scope, plus any other directory under the
  root that contains a `.git` entry.
- **Workspace root file:** A regular file under the task workspace root that is
  not inside a checkout directory and is not excluded by
  `AC-TASKS-WORKSPACE-ROOT-FILES-001.3`.

## Requirements

### REQ-TASKS-WORKSPACE-ROOT-FILES-001: Show workspace root files in Changes

**Intent:** Make agent output that lives outside every checkout visible where
users already review task changes.

**User story:** As a developer running an agent across several checkouts, I
want files created next to the checkouts to appear in Changes, so that I can
find them and decide later whether they belong in a commit.

#### Acceptance criteria

- **AC-TASKS-WORKSPACE-ROOT-FILES-001.1:** When a multi-repository task
  workspace root contains at least one workspace root file, desktop and phone
  Changes shall show an **Outside repositories** group. Each file shall be
  identifiable by its root-relative path. The group shall appear even when
  every checkout is clean.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.2:** When a workspace root file is
  created, modified, renamed, or deleted, an open Changes view shall show the
  updated list without a page reload. The update latency shall be the same as
  for per-repository status polling.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.3:** The list shall exclude checkout
  directories, directories whose name starts with `.`, `node_modules`
  directories, Kandev's workspace ownership marker, recovery-artifact
  exclusions, and symbolic links. Discovery shall not follow a symbolic link.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.4:** The list shall return at most 500
  files. When more eligible files exist, Changes shall say that the list is
  truncated.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.5:** When the task workspace is a single
  checkout or a Git repository, Changes shall not show the group. Its
  existing content and empty state shall stay the same.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.6:** The group shall start expanded
  and use the same header alignment, typography, count style, and disclosure
  control as a repository group. A click, tap, or keyboard activation shall
  toggle the group on its own. The file count shall remain visible when collapsed.
  Group and folder disclosure choices shall survive a file refresh in the
  same workspace view.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.7:** The group shall follow the
  **Changes Panel Layout** preference. Tree shall show files under
  collapsible folders and combine single-child folder chains as repository
  trees do. List shall show the root-relative paths in a flat list. File
  names shall match the font family, size, and weight of repository file
  names in the same layout.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.8:** On phones and with a coarse
  pointer, group, folder, file, and overflow controls shall have touch
  targets at least 44 pixels high. Each file shall have a visible overflow
  control for its available actions.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.9:** With a fine pointer, file rows shall
  have the same height as repository file rows, and the group header shall align
  with repository headers. When the last repository group is collapsed, the
  group header shall follow it without an extra gap.
- **AC-TASKS-WORKSPACE-ROOT-FILES-001.10:** With a fine pointer, hover or
  keyboard focus shall reveal copy-path, delete, and overflow controls at the
  row's right edge without overlapping the file name.

### REQ-TASKS-WORKSPACE-ROOT-FILES-002: Open workspace root files

**Intent:** Let users inspect a workspace root file without affecting Git.

#### Acceptance criteria

- **AC-TASKS-WORKSPACE-ROOT-FILES-002.1:** When the user activates a workspace
  root file in Changes, the system shall open it in the existing file viewer or
  editor at its root-relative path. This is the same viewer that chat's
  **Open file** action uses.
- **AC-TASKS-WORKSPACE-ROOT-FILES-002.2:** Listing or opening workspace root
  files shall not run a Git command that writes. It shall not change any
  checkout's working tree, index, or refs.

### REQ-TASKS-WORKSPACE-ROOT-FILES-003: Move a workspace root file into a checkout

**Intent:** Let the user choose an explicit destination checkout so that
existing Stage, Commit, and Push actions can handle the file.

#### Acceptance criteria

- **AC-TASKS-WORKSPACE-ROOT-FILES-003.1:** A workspace root file shall offer a
  **Move to repository** action. The action shall list the task's checkout
  directories and default to none. It shall move the file only after the user
  selects a checkout and confirms.
- **AC-TASKS-WORKSPACE-ROOT-FILES-003.2:** After a confirmed move, the file
  shall be at `<checkout>/<root-relative path>`. It shall leave the Outside
  repositories group and appear as an untracked file in that checkout's
  Unstaged group. The system shall not stage, commit, or push the file.
- **AC-TASKS-WORKSPACE-ROOT-FILES-003.3:** When the destination path already
  exists, the move shall fail without overwriting anything. Changes shall show a
  localized error, and the source file shall stay unchanged.

### REQ-TASKS-WORKSPACE-ROOT-FILES-004: Manage workspace root files from a menu

**Intent:** Let users act on agent output where they find it, without locating
the same file again in the Files panel.

#### Acceptance criteria

- **AC-TASKS-WORKSPACE-ROOT-FILES-004.1:** A file's context menu and its
  overflow control shall offer the same actions: open, copy relative path, copy
  full path, download, move to repository when a destination exists, and delete.
- **AC-TASKS-WORKSPACE-ROOT-FILES-004.2:** A folder's context menu shall copy
  its relative or full path and toggle the folder. The group header's context
  menu shall copy the task workspace path and, when folders are shown, expand
  or collapse all of them.
- **AC-TASKS-WORKSPACE-ROOT-FILES-004.3:** Full-path and workspace-path actions
  shall be offered only when the task workspace path is known.
- **AC-TASKS-WORKSPACE-ROOT-FILES-004.4:** Delete shall ask for confirmation,
  show the root-relative path, and state that the action cannot be undone.
  Cancelling shall leave the file unchanged. A failed delete shall show a
  localized error and keep the file listed.

## Out of scope

- Copying, rather than moving, a file into a checkout.
- Directory-level moves and deletes, multi-selection, and renaming. The Files
  panel continues to own general file management.
- Diffs for workspace root files. They have no Git base.
- Single-repository tasks and Git-repository task roots. A Git root already
  reports such files as untracked paths.
- Changes to per-repository Git status, staging, commit, or push semantics.
