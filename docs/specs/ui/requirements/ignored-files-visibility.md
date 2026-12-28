---
status: active
system: ui
created: 2026-12-28
owners:
  - kandev
---

# Ignored Files Visibility Requirements

## Overview

Agents often write screenshots, reports, and other output to folders that Git
ignores. Changes never lists that output, and Files shows it without any sign
that Git ignores it. People need to choose, per panel, whether ignored files
are visible.

UI owns this contract because it is a reusable presentation preference across
two panels. Workspaces retain filesystem access. Platform retains
[Git status](../../platform/requirements/workspace-git-status.md).

## Terminology

- **Ignored entry:** A file or folder in a task repository that Git reports as
  ignored. Git reports a wholly ignored folder as one entry. A tracked file is
  never an ignored entry, even when an ignore rule matches its path.
- **Panel settings menu:** The menu opened by the settings button in the Files
  or Changes toolbar.
- **Dependency and build folders:** Folders named `node_modules`, `.next`,
  `dist`, or `build`.

## Requirements

### REQ-UI-IGNORED-FILES-VISIBILITY-001: Choose visibility per panel

**Intent:** Let a person reveal or hide ignored files where they are working,
and keep that choice.

#### Acceptance criteria

- **AC-UI-IGNORED-FILES-VISIBILITY-001.1:** The Files and Changes toolbars
  shall each show a settings button that opens a menu with a **Show ignored
  files** checkbox. The checkbox shall reflect the current choice for that panel.
- **AC-UI-IGNORED-FILES-VISIBILITY-001.2:** The two choices shall be
  independent. Changes shall default to off and Files shall default to on,
  including for existing users with no saved choice.
- **AC-UI-IGNORED-FILES-VISIBILITY-001.3:** Each choice shall be saved to the
  user's account settings. It shall apply to every task and survive a reload
  or a different browser.
- **AC-UI-IGNORED-FILES-VISIBILITY-001.4:** When saving fails, the checkbox and
  panel shall return to the last saved choice and show a localized error. The
  checkbox shall be unavailable while its own save is pending. A save in one
  panel shall not change or undo the choice in the other.
- **AC-UI-IGNORED-FILES-VISIBILITY-001.5:** The Files settings menu shall
  contain **Open workspace folder** with its existing availability and busy
  states. The separate three-dot workspace actions button shall be removed.
- **AC-UI-IGNORED-FILES-VISIBILITY-001.6:** On phones the settings button shall
  have a touch target of at least 44 by 44 pixels, and its menu shall use the
  existing bottom-sheet presentation with rows at least 44 pixels high. When
  the Changes toolbar is too narrow for Diff and Walkthrough, this menu shall
  contain them, and no second overflow button shall appear.

### REQ-UI-IGNORED-FILES-VISIBILITY-002: Show ignored files in Changes

**Intent:** Make ignored agent output reachable during review without treating
it as a change.

#### Acceptance criteria

- **AC-UI-IGNORED-FILES-VISIBILITY-002.1:** When the Changes choice is on,
  ignored entries shall appear inside the Unstaged section of their repository,
  merged into the same tree and sort order as unstaged files. They shall not
  have a separate group and shall not appear in the Staged section.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.2:** Ignored rows shall use the muted
  text color and no visible badge or label. Their accessible name shall say
  that Git ignores them.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.3:** Ignored folders shall start
  collapsed and load their contents when expanded. A failed load shall leave
  the folder collapsed, show a localized error, and allow another attempt.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.4:** Activating an ignored file shall
  open it in the existing file viewer or editor.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.5:** Ignored entries shall have no
  stage, unstage, or discard action and shall not be selectable for bulk
  actions. They shall not affect section, repository, or tab counts, **Stage
  all**, commits, Diff, Review, or Walkthrough.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.6:** When a repository has ignored
  entries but no unstaged files, its Unstaged section shall appear with a count
  of zero and without **Stage all**.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.7:** In the flat layout, each ignored
  entry shall be one row after the unstaged files. An ignored folder row shall
  expand in place.
- **AC-UI-IGNORED-FILES-VISIBILITY-002.8:** The Changes file filter shall match
  ignored entries and loaded descendants by path. It shall not load more folders.

### REQ-UI-IGNORED-FILES-VISIBILITY-003: Show ignored files in Files

**Intent:** Let a person distinguish ignored files in the tree, or remove them.

#### Acceptance criteria

- **AC-UI-IGNORED-FILES-VISIBILITY-003.1:** When the Files choice is on, ignored
  files and folders, including dependency and build folders, shall appear in
  their normal tree position with the same muted treatment and accessible name
  as Changes. Existing file actions shall remain available.
- **AC-UI-IGNORED-FILES-VISIBILITY-003.2:** When the Files choice is off, no
  ignored entry or descendant shall appear in the tree or in a range selection.
  Tracked files shall remain visible even under a matching ignore rule.
- **AC-UI-IGNORED-FILES-VISIBILITY-003.3:** Files search shall include ignored
  files when the choice is on and omit them when it is off. It shall never
  include files inside ignored dependency and build folders. Changing the choice
  shall update an active search. One search shall examine at most 10,000 ignored
  files for at most two seconds. When it reaches either limit, the results shall
  say that ignored matches may be missing.
- **AC-UI-IGNORED-FILES-VISIBILITY-003.4:** Files shall classify every row it
  shows, however many ignored entries the repository has. The limit in
  `AC-UI-IGNORED-FILES-VISIBILITY-004.5` shall not apply to the Files tree.

### REQ-UI-IGNORED-FILES-VISIBILITY-004: Keep the view current and safe

**Intent:** Keep the listing trustworthy without slowing the workspace.

#### Acceptance criteria

- **AC-UI-IGNORED-FILES-VISIBILITY-004.1:** An open panel that uses ignored
  entries shall refresh them when its choice turns on, when the connection
  recovers, when the workspace reports a file change, and when the session's
  agent turn ends. Files written to an ignored folder during a turn shall
  therefore appear by the end of that turn without a reload. A refresh signal
  that arrives during an older read shall cause a newer read.
- **AC-UI-IGNORED-FILES-VISIBILITY-004.2:** A refresh shall keep expanded
  folders and scroll position. It shall show additions and removals at the root,
  in expanded ordinary folders, and in expanded ignored folders.
- **AC-UI-IGNORED-FILES-VISIBILITY-004.3:** When ignored entries cannot be read
  for a repository, that repository shall keep its last known ignored entries
  and other repositories shall still update. With none known, Changes shall show
  its normal content and Files shall show the affected rows without muting, even
  when its choice is off. The affected panel shall offer a localized retry in its
  settings menu.
- **AC-UI-IGNORED-FILES-VISIBILITY-004.4:** Reading ignored entries shall not
  write to the repository index, refs, or working tree.
- **AC-UI-IGNORED-FILES-VISIBILITY-004.5:** Changes shall list at most 2,000
  ignored entries per repository. When more exist, it shall say that the list is
  incomplete.

## Out of scope

- Editing ignore rules, or force-adding ignored files.
- Diffs, line counts, or history for ignored files.
- Live updates to ignored files while a turn is still running.
- Files at a multi-repository task root, which belong to
  [workspace root files](../../tasks/requirements/workspace-root-files.md).
- Content search, chat file mentions, and the command palette.
- Per-task or per-workspace overrides, and a duplicate control on the Settings page.
