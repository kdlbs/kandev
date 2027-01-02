---
status: active
system: tasks
created: 2027-01-01
owners:
  - kandev
---

# Task Unarchive Requirements

## Overview

Unarchive returns a task, and the subtasks archived with it, to active work.
The user must be able to start it wherever an archived task is listed, trust
the reported result, and learn which earlier work is available. This holds for
tasks with one repository, several repositories, or several branches of one
repository.

The task system owns this contract because it owns archive state. Session
resume after unarchive stays with
[archive recovery](../../agents/requirements/agent-resume-archive-recovery.md).

## Terminology

- **Archive cleanup:** the background removal of a task's worktrees and
  runtimes that starts when the task is archived.
- **Requested task:** the task on which the user chose Unarchive.
- **Task branch:** the branch recorded for one worktree of the task. A
  repository can have several.

## Requirements

### REQ-TASKS-UNARCHIVE-001: Reliable unarchive outcome

**Intent:** The reported result always matches the state of the task.

**User story:** As a user who archived a task by mistake, I want to unarchive it
at once, so that I do not need to understand background cleanup.

#### Acceptance criteria

- **AC-TASKS-UNARCHIVE-001.1:** When the user unarchives a task while its
  archive cleanup is running, the system shall wait up to 20 seconds in total
  for that cleanup to stop, and then restore the task without another action.
- **AC-TASKS-UNARCHIVE-001.2:** When cleanup is still running after that wait,
  the system shall leave every affected task archived, keep its cleanup
  scheduled, and tell the user that cleanup is still running and that they can
  try again.
- **AC-TASKS-UNARCHIVE-001.3:** When the requested task is active after the
  operation but a later restore step failed, the system shall report success,
  show the task as active, and say that some related data was not restored.
- **AC-TASKS-UNARCHIVE-001.4:** When the requested task is still archived after
  a failed restore step, the system shall report a failure that the user can
  retry, and the task shall keep its archived presentation.
- **AC-TASKS-UNARCHIVE-001.5:** When the requested task is already active, the
  system shall report success without changing it or any other task.
- **AC-TASKS-UNARCHIVE-001.6:** After any completed unarchive request,
  successful or not, the surface that started it shall show the current archive
  state without a page reload.
- **AC-TASKS-UNARCHIVE-001.7:** The external management API shall keep its
  documented status codes and response fields for unarchive.

### REQ-TASKS-UNARCHIVE-002: Truthful restore feedback

**Intent:** The user learns which earlier work is available before the next
session starts.

#### Acceptance criteria

- **AC-TASKS-UNARCHIVE-002.1:** When a task branch is not found in local data,
  the feedback shall name it and say that it was not found locally or in the
  last fetched remote state, and that the next session checks the remote. It
  shall not claim that the branch is absent from the remote.
- **AC-TASKS-UNARCHIVE-002.2:** When a compacted task branch exists again with a
  different head, the feedback shall say that the branch changed after the
  archive. It shall not report that branch as missing.
- **AC-TASKS-UNARCHIVE-002.3:** When a branch check fails or times out, the
  feedback shall say that the branch could not be checked. It shall not report
  that branch as missing.
- **AC-TASKS-UNARCHIVE-002.4:** When stored workspace files could not be
  restored, the feedback shall say so. A task that had no stored files shall
  produce no such message.
- **AC-TASKS-UNARCHIVE-002.5:** When a task has more than one repository, each
  reported branch shall include its repository name.
- **AC-TASKS-UNARCHIVE-002.6:** When subtasks were restored with the requested
  task, the feedback shall state how many.
- **AC-TASKS-UNARCHIVE-002.7:** When there is nothing to warn about, the
  feedback shall be one short success message.
- **AC-TASKS-UNARCHIVE-002.8:** Every surface that offers Unarchive shall show
  the same feedback for the same result.

### REQ-TASKS-UNARCHIVE-003: Several repositories and branches

**Intent:** Recovery covers each task branch, not one branch per repository.

#### Acceptance criteria

- **AC-TASKS-UNARCHIVE-003.1:** When a task has several repositories, or several
  branches of one repository, the system shall check and report the newest
  recorded branch for each repository and branch identity.
- **AC-TASKS-UNARCHIVE-003.2:** When a repository is attached once, and its
  branch is available, the next session shall continue on that branch.
- **AC-TASKS-UNARCHIVE-003.3:** When a repository is attached more than once,
  unarchive shall not change the branch assigned to any attachment.
- **AC-TASKS-UNARCHIVE-003.4:** When a session offers to recreate an
  unrecoverable branch, it shall name the base branch of that exact attachment.
  If the attachment cannot be identified, it shall name no base branch.

### REQ-TASKS-UNARCHIVE-004: Unarchive where archived tasks are listed

**Intent:** The user can restore a task without opening it first.

#### Acceptance criteria

- **AC-TASKS-UNARCHIVE-004.1:** When a sidebar row shows an archived task, its
  menu shall offer Unarchive immediately before Delete.
- **AC-TASKS-UNARCHIVE-004.2:** When a phone task list row shows an archived
  task, its action menu shall offer Unarchive immediately before Delete, with a
  touch target of at least 44 CSS px. This covers the Tasks page and the task
  switcher.
- **AC-TASKS-UNARCHIVE-004.3:** When an active task's menu is open, the system
  shall not offer Unarchive.
- **AC-TASKS-UNARCHIVE-004.4:** While a task's unarchive request is pending, its
  Unarchive actions on that surface shall be disabled, and a second request
  shall not be sent.
- **AC-TASKS-UNARCHIVE-004.5:** After a successful unarchive from a list, the
  current page, selection, and open conversation shall not change. The row
  shall leave a list that shows only archived tasks.

[Task actions menu](task-actions-menu.md) owns the order of the archived task
menu on the task detail page.

## Out of scope

- An Undo action after archive. [Removal navigation](removal-navigation.md)
  keeps successful archives quiet.
- Unarchive for several selected tasks at once.
- Contacting the remote during unarchive.
- Changing branch retention, branch compaction, or session resume rules.
- Changing which subtasks are restored with a parent.

## System design

- [Task unarchive](../system-design/task-unarchive.md)
