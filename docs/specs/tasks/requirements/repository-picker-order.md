---
status: active
system: tasks
created: 2026-12-17
updated: 2026-12-19
owners:
  - kandev
---

# Repository order in task pickers

## Overview

Users can find repositories by name or by their own usage, even when a search matches many names.
Tasks owns this choice because saved task associations define usage across creation and later attachment.
[Mixed selection](mixed-repository-selection.md) and [attachment](attach-workspace-sources.md) continue to define which choices are available.

[Picker ranking](repository-picker-ranking.md) determines which rows match and groups search results by relevance.
Apply the selected order to the list and within each search group. An exact name match still precedes a path match.
Keep the existing ranking for ties, during loading and when personal history is unavailable.

## Terminology

- **My tasks** are saved tasks attributed to me at creation in the current workspace.
  Assignment changes have no effect. In single-user mode, local tasks belong to the local user.
- **One use** is one of my tasks that currently includes the repository.
  Its date is the first attachment among the current entries for that repository on that task.

## Requirements

### REQ-TASKS-REPO-ORDER-001: Personal repository history

**Intent:** Make existing work count without recording clicks.

#### Acceptance criteria

- **AC-TASKS-REPO-ORDER-001.1:** The picker shall count each of my tasks once per repository across workflows, including archived tasks and subtasks.
  Multiple branches on one task shall count once. The latest use date shall determine recency.
- **AC-TASKS-REPO-ORDER-001.2:** On reopening, a saved creation or attachment shall contribute immediately.
  Removed associations and deleted tasks shall cease to count. Browsing, canceled or failed saves, ephemeral chats and unrelated edits shall have no effect.
- **AC-TASKS-REPO-ORDER-001.3:** Only the current user's accessible tasks in this workspace shall contribute to personal counts and dates.
  In multi-user mode, tasks without reliable attribution shall contribute nothing.

### REQ-TASKS-REPO-ORDER-002: Configurable order

**Intent:** Keep the same choice while browsing, searching and adding repositories.

#### Acceptance criteria

- **AC-TASKS-REPO-ORDER-002.1:** Settings > Preferences > Task Behavior > Tasks shall offer **Repository order** under **Creating and opening tasks**.
  The choices shall be **Most recently used** (default), **Most used** and **Alphabetical**.
  Save changes shall apply the user's choice across workspaces and devices. Reset shall discard the draft.
- **AC-TASKS-REPO-ORDER-002.2:** Most recently used shall show the latest use first.
  Most used shall show the highest task count first, with more recent use first for equal counts.
  Both shall place unused repositories last and preserve existing list order for remaining ties.
  Alphabetical shall order all displayed names A to Z, ignoring case and comparing numbers naturally.
  Include the visible owner or project prefix for remote results. Preserve original order for equal names.
- **AC-TASKS-REPO-ORDER-002.3:** Task creation and attachment shall start with the saved order for Add and editable repository chips.
  The full list and equally relevant matches shall follow that order across local and eligible remote sources together.
  A source filter or tab shall restrict the same order. Clearing search shall restore the ordered list.
  In a single-choice chip with no query, the [current choice](../../ui/requirements/selected-option-picker-prominence.md) stays first. Rank the alternatives.
  Ambiguous matches shall get no history. Sorting shall never introduce a repository or bypass a disabled choice.
- **AC-TASKS-REPO-ORDER-002.4:** Keyboard and phone users shall be able to find Repository order through Settings search and save it.
  Each task repository picker shall offer the three choices through a sort icon before Refresh.
  The menu shall check the active order and label the saved order Default. Highlight the icon while the two differ.
  Apply the choice to this picker only. Preserve it across search, filters and Refresh. Restore the saved order on reopen.
  Choosing the default shall clear the override immediately. Keep Settings unchanged. Keyboard navigation shall follow visible order.
  Reordering shall preserve focus identity, query, source, selections and branches. Choosing a row shall add that exact repository.
- **AC-TASKS-REPO-ORDER-002.5:** In usage modes, results shall remain usable in their original order during history loading or failure.
  Refresh shall retry history. Alphabetical shall work independently of history.
  Failed saves shall show an error in Settings and retain the draft for retry. Pickers shall keep the confirmed order.
  Late responses shall never apply another user's or workspace's history.

## Out of scope

Project, automation, sidebar and settings pickers, folder and repository set lists, provider search coverage,
default repository selection, and reordering repositories already on the task.
