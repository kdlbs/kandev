---
status: draft
system: executors
created: 2026-12-27
owners:
  - kandev
---

# SSH Workspace Management Requirements

## Overview

SSH task directories stay on the remote host by default. Operators cannot see
them, their size, or why Kandev kept them. Directories from older tasks need
manual removal, and Windows hosts never remove any.

This capability lists the task directories of one SSH executor, lets an operator
remove one safely, and extends automatic reclamation to Windows hosts. The
executor system owns it because it owns the remote layout and its safety rules.

It uses the terms and safety policy of
[remote task-directory reclamation](remote-task-directory-reclamation.md).

## Terminology

- **Workspace root:** a `<workdir_root>/tasks/` directory that the executor or
  one of its profiles uses, including the default root.
- **Workspace:** one direct child directory of a workspace root.
- **Active workspace:** a workspace used by at least one unarchived task.
- **Unknown workspace:** a workspace with no matching task or cleanup record in
  this Kandev installation. Another installation can own it.
- **Scan:** one read-only inspection of the host's workspace roots.

## Requirements

### REQ-EXECUTORS-SSH-WORKSPACES-001: Workspace visibility

**Intent:** Show what uses disk on the host and why it is still there.

**User story:** As an operator, I want to see the task directories on my SSH
host, so that I know what uses its disk.

#### Acceptance criteria

- **AC-EXECUTORS-SSH-WORKSPACES-001.1:** When an operator scans an SSH executor,
  the system shall list every workspace in its workspace roots with its name,
  size, last modification time, and owner state. The owner state shall be active,
  archived task, deleted task, or unknown. An incomplete removal shall be marked
  separately and shall keep the original workspace name and owner state.
- **AC-EXECUTORS-SSH-WORKSPACES-001.2:** When a matching task exists and the
  operator can read it, the row shall show the task title and link to the task.
  Otherwise, the row shall not disclose the title.
- **AC-EXECUTORS-SSH-WORKSPACES-001.3:** When a cleanup record exists for the
  workspace, the row shall state its last outcome and why the workspace was kept.
- **AC-EXECUTORS-SSH-WORKSPACES-001.4:** When the size cannot be measured within
  the limit, the workspace shall remain listed with its size marked unavailable.
  It shall not be shown as zero.
- **AC-EXECUTORS-SSH-WORKSPACES-001.5:** Opening the executor page shall not
  contact the host for this list. A scan shall start only on request, shall not
  change the host, and shall show when it ran.
- **AC-EXECUTORS-SSH-WORKSPACES-001.6:** When the host or one root cannot be read,
  the system shall name the failure and offer a retry. A failed scan shall be
  distinct from an empty one, and other roots shall still be listed.
- **AC-EXECUTORS-SSH-WORKSPACES-001.7:** Only a user who can manage organization
  configuration shall scan or remove workspaces.
- **AC-EXECUTORS-SSH-WORKSPACES-001.8:** Desktop and phone shall offer the same
  information and actions without horizontal page scrolling. Phone controls shall
  have targets of at least 44px.

### REQ-EXECUTORS-SSH-WORKSPACES-002: Safe manual removal

**Intent:** Let an operator free disk space without losing unpublished work.

**User story:** As an operator, I want to remove an old workspace from Kandev, so
that I do not need to connect to the host and judge it myself.

#### Acceptance criteria

- **AC-EXECUTORS-SSH-WORKSPACES-002.1:** When an operator confirms removal of an
  archived-task or deleted-task workspace and every safety check passes, the
  system shall remove it and confirm the result. The confirmation shall name the
  host and directory and state that removal is permanent and includes ignored files.
- **AC-EXECUTORS-SSH-WORKSPACES-002.2:** Manual removal shall apply the checks in
  REQ-SSH-TASKDIR-RECLAMATION-002 at the time of removal. When a check fails or is
  inconclusive, the system shall keep the workspace and state the reason. It shall
  offer no override.
- **AC-EXECUTORS-SSH-WORKSPACES-002.3:** When an unarchived task uses the
  workspace, including through a shared environment, the system shall refuse
  removal and state that the task must be archived first.
- **AC-EXECUTORS-SSH-WORKSPACES-002.4:** When a Kandev controller process is
  running in the workspace, or that cannot be determined, the system shall refuse
  removal. This applies to processes from any Kandev installation.
- **AC-EXECUTORS-SSH-WORKSPACES-002.5:** For an unknown workspace, the
  confirmation shall state that another Kandev installation can own it and
  require a separate acknowledgement. The system shall refuse a removal request
  without that acknowledgement.
- **AC-EXECUTORS-SSH-WORKSPACES-002.6:** Manual removal shall be available when
  automatic reclamation is disabled and shall not change that setting.
- **AC-EXECUTORS-SSH-WORKSPACES-002.7:** The system shall reject any target that is
  not a direct child of a current workspace root, including one reached through
  a link.
- **AC-EXECUTORS-SSH-WORKSPACES-002.8:** When the page closes during removal, the
  removal shall continue. A second request for the same workspace shall be
  refused while the first runs. A failed removal shall be reported as failed, and
  the next scan shall show the actual state.
- **AC-EXECUTORS-SSH-WORKSPACES-002.9:** When a task launch and a manual or
  automatic removal target the same workspace, one shall finish before the other
  starts. This shall include launches by tasks that share the environment. A
  launch that follows a removal shall prepare a new workspace or report that the
  shared workspace is unavailable. It shall not use a partly removed one.
- **AC-EXECUTORS-SSH-WORKSPACES-002.10:** When the executor's connection or its
  revision differs from the one that was scanned, the system shall refuse removal
  before it runs any remote command. It shall state that the connection changed
  and require a new scan. This shall also apply to incomplete removals.

### REQ-EXECUTORS-SSH-WORKSPACES-003: Windows workspace removal

**Intent:** Give Windows hosts the same automatic and manual cleanup.

**Delivery:** Not implemented. Windows directories stay on disk until a follow-up
with native Windows x64 verification delivers these criteria.

#### Acceptance criteria

- **AC-EXECUTORS-SSH-WORKSPACES-003.1:** When reclamation is enabled for a task on
  a Windows host and that task is archived or deleted, the system shall remove
  its standalone checkout under the same ownership and safety rules as other
  hosts. Manual removal shall also work there.
- **AC-EXECUTORS-SSH-WORKSPACES-003.2:** Removal on a Windows host shall delete
  read-only files. It shall remove junctions and symbolic links without changing
  their targets.
- **AC-EXECUTORS-SSH-WORKSPACES-003.3:** When a process has a file open in the
  workspace and Windows prevents removal, the system shall report the failure and
  retain the checkout intact where possible. When deletion has already started,
  the workspace shall be marked as an incomplete removal.
- **AC-EXECUTORS-SSH-WORKSPACES-003.4:** On a Windows host, linked worktrees and
  other unsupported layouts shall stay on disk with a stated reason.
- **AC-EXECUTORS-SSH-WORKSPACES-003.5:** A retry shall finish an incomplete
  removal, including after a backend restart, only when a durable record proves
  that this installation passed every safety check for that directory on that host
  and then started to delete it. Without that proof, the directory shall receive
  every check as an ordinary workspace, whatever its name. Finishing a removal
  shall not change a new workspace at the original path.

## Out of scope

- Age-based or scheduled removal, and automatic removal of unknown workspaces.
- Removing several workspaces in one action.
- Overriding a failed safety check.
- Fetching, pushing, or repairing a repository to make removal possible.
- Shared `agentctl` helpers, caches, and other files outside workspace roots.
- Workspaces of other executor types.

## System design

See [SSH workspace management](../system-design/ssh-workspace-management.md).
