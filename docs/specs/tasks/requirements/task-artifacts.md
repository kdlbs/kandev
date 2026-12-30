---
status: draft
system: tasks
created: 2026-12-29
owners: [cfl]
---

# Task-owned artifacts

## Overview

Agents write test runs, logs, screenshots and build copies into global folders
that no task owns, so disks fill up. Tasks owns this capability because archive
and deletion decide how long those files live.

## Requirements

### REQ-TASKS-ARTIFACTS-001: Task-owned temporary files

**Intent:** Temporary task work is removed with its task, without touching
other data.

#### Acceptance criteria

- **AC-TASKS-ARTIFACTS-001.1:** A worktree-executor agent shall receive `KANDEV_TASK_ARTIFACTS_DIR`, a folder in its task workspace outside every checkout. Other executors shall receive none.
- **AC-TASKS-ARTIFACTS-001.2:** Repository verification tools shall write evidence in that folder when it is set, and in the private `~/.cache/kdev-control` fallback when it is not.
- **AC-TASKS-ARTIFACTS-001.3:** A set but invalid folder shall produce an error, with no fallback write.
- **AC-TASKS-ARTIFACTS-001.4:** Archive shall remove the folder.
- **AC-TASKS-ARTIFACTS-001.5:** Normal task deletion shall remove the folder and shall not newly remove other files beside the checkouts.
- **AC-TASKS-ARTIFACTS-001.6:** Deletion that keeps workspace files shall keep the folder.
- **AC-TASKS-ARTIFACTS-001.7:** A workspace still used by another task shall keep the folder.
- **AC-TASKS-ARTIFACTS-001.8:** Starting an isolated instance shall first reclaim an interrupted one, only when none of its processes is alive.
- **AC-TASKS-ARTIFACTS-001.9:** Files in the folder shall not appear in the Changes panel.
- **AC-TASKS-ARTIFACTS-001.10:** Repository agent guidance shall place temporary work in the folder and require removing builds and working copies when a run ends, keeping logs and screenshots.

## Out of scope

Redirecting `TMPDIR`, `TMP` or `TEMP`; shared caches; other executors;
retaining files after archive; and a command that deletes existing global
folders. Existing folders are cleared once, with the user choosing each one.
