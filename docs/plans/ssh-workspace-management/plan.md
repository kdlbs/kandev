---
created: 2026-12-27
status: draft
requirements:
  - REQ-EXECUTORS-SSH-WORKSPACES-001
  - REQ-EXECUTORS-SSH-WORKSPACES-002
  - REQ-EXECUTORS-SSH-WORKSPACES-003
system_design:
  - ../../specs/executors/system-design/ssh-workspace-management.md
legacy_specs: []
---

# Implementation Plan: SSH workspace management

## Overview

Show the task directories on an SSH host, let an operator remove one safely, and
make reclamation work on Windows hosts. Coordination comes first because every
removal depends on it, and it closes an existing race in automatic reclamation.
Windows deletion follows early because only a native host can prove it. The list, POSIX removal, and the Linux container journey can proceed before
that proof. Workspace removal and the integrated journey close after Windows
recovery is verified.

## Delivery status

Windows reclamation (Task 02) is deferred to a follow-up because no native Windows
x64 host was available. Tasks 04 and 05 stay open for their Windows criteria.
The first delivery covers Linux and macOS removal. The two
`cleanup-reconciliation` container specs did not pass locally: task preparation
failed before their assertions ran.

## Scope

### In scope

- One lock for launches and removals, and durable removal records.
- Windows support in the existing reclaimer.
- An on-demand workspace list with owner state, size, and last cleanup outcome.
- Confirmed removal of one workspace through the existing safety checks.
- Desktop, phone, all supported locales, and public documentation.

### Out of scope

- Age limits, sweeps, bulk removal, and forced removal.
- Shared helpers, caches, and other executor types.
- Publication is deferred to the assigned PR step.

## Technical approach

- **Coordination:** new `ssh_workspace_lock.go` in `lifecycle`, used by
  `SSHExecutor.CreateInstance`, `ResumeRemoteInstance`, and every removal. New
  `ssh_workspace_removals` table in the task repository.
- **Windows:** replace the early skip in `executor_ssh_reclaim.go` with a call to
  new `executor_ssh_reclaim_windows.go`. Reuse the Git parsers, `runPowerShell`,
  and the existing Windows path helpers.
- **Inventory:** new `executor_ssh_workspaces.go` lists and measures directories.
  It reuses `sshOrphanWorkdirRoots` and the orphan process inventory.
- **Ownership:** new `ssh_workspaces.go` in `internal/task/service` matches
  directories and decides removal. It reuses the snapshot types.
- **Routes:** new `workspace_handlers.go` in `internal/ssh`, wired in
  `internal/backendapp/helpers.go`. A stamp-checked executor open in
  `executor_probe.go` ties each removal to the scanned connection.
- **Web:** new `ssh-workspaces-card.tsx` and its removal dialog, `ssh-api.ts`, and
  `http-ssh.ts`.

No setting or background job is added. The one table holds only open removals. It
is needed because a directory name cannot prove that checks passed before a
restart. The existing task fence was rejected because it covers one task ID and
the agent launch path does not take it. A stored inventory was rejected because it
would become outdated.

| Host | Layout | Automatic and manual removal |
| --- | --- | --- |
| Linux, macOS | Standalone or linked worktree | Existing checks and commands |
| Windows | Standalone | New commands and recovery, native test |
| Windows | Linked worktree or other | Kept with a reason |

## ASCII UI preview

Order, states, and actions are required. Spacing and exact copy are illustrative.

### UI-01: Workspace list

Entry: SSH executor page, after Active sessions. Covers AC-001.1 to 001.6 and
002.3. Before the first scan, the card has only its description and Scan host.

```text
Task directories on this host                              [Scan host]
Scanned 1 minute ago. 4 directories, 6.1 GB known.

Directory            Task                    Status       Size
fix-login_a1b2       Fix login redirect      Archived     3.2 GB   [Remove]
                     Kept: unpushed commits
ssh-setup_c3d4       Improve SSH setup       In use       2.4 GB
                     Archive the task first
task-9f8e...         Deleted task            Deleted      0.5 GB   [Remove]
old-api_77aa         Not known here          Unknown      Unavailable [Remove]
```

Phone: rows stack. Remove is full width.

```text
fix-login_a1b2
Fix login redirect
Archived        3.2 GB
Kept: unpushed commits
[ Remove                 ]
--------------------------
ssh-setup_c3d4
Improve SSH setup
In use          2.4 GB
Archive the task first
```

Failed scan:

```text
Could not read this host. Connection refused.            [Try again]
```

### UI-02: Remove dialog

Entry: Remove. Covers AC-002.1, 002.2, and 002.5. The checkbox appears only for an
unknown directory. Phone stacks the same content and actions.

```text
Remove old-api_77aa from windows worker vm?
C:\Users\worker\.kandev\tasks\old-api_77aa

This permanently deletes the directory, including ignored files. Kandev checks
for unpublished work first and keeps the directory if it finds any.

[ ] I understand that another Kandev installation may own this directory.

                                   [Cancel]  [Remove (disabled)]
```

An incomplete removal keeps its row name and owner and adds `Removal incomplete`.

After a refusal, the row reads: `Not removed: uncommitted changes in api`.

### UI-03: Connection changed

Entry: confirm Remove after the executor connection changed. Covers AC-002.10. The
dialog closes. Rows stay visible without an available Remove action. Phone stacks
the message above a full-width Scan host action.

```text
Task directories on this host                              [Scan host]
! The connection changed after this scan. Nothing was removed.
  Scan again before you remove a directory.

Outdated list
fix-login_a1b2       Fix login redirect      Archived     3.2 GB   [Remove (disabled)]
```

## Tests

| Criteria | Evidence |
| --- | --- |
| 002.9, 003.5 | New `ssh_workspace_lock_test.go` and `ssh_workspace_removals_test.go`; extended `resource_cleanup_ssh_test.go` |
| 003.1 to 003.5 | New `executor_ssh_reclaim_windows_test.go` (scripted runner) and `executor_ssh_reclaim_windows_exec_test.go` (`TestSSHWindowsExecReclaim*`, native) |
| 001.1, 001.4, 001.6 | New `executor_ssh_workspaces_test.go` (real shell under a temporary directory) |
| 001.2, 001.3, 002.3 to 002.6, 002.9, 003.5 | New `ssh_workspaces_test.go` in `internal/task/service` |
| 001.7, 002.7, 002.8, 002.10 | New `workspace_handlers_test.go` in `internal/ssh` |
| 002.10 | Extended `executor_probe_test.go` in `internal/sshconnections` |

## E2E tests

| Flow | Criteria | File and project |
| --- | --- | --- |
| List states and dialog | 001.1 to 001.6, 001.8, 002.1, 002.5, 002.10 | `settings/ssh-workspaces.spec.ts` (chromium), `settings/mobile-ssh-workspaces.spec.ts` (mobile-chrome) |
| Real scan, refusal, and removal | 001.1, 001.3, 002.1, 002.2, 002.6 | `ssh/workspaces.spec.ts` (containers) |

## Work orders

- [x] [Task 01: Removal coordination](task-01-removal-coordination.md)
- [ ] [Task 02: Windows reclamation](task-02-windows-reclamation.md)
- [ ] [Task 03: Workspace list](task-03-workspace-list.md)
- [ ] [Task 04: Workspace removal](task-04-workspace-removal.md)
- [ ] [Task 05: Integrated cleanup journey](task-05-cleanup-journey.md)

Tasks 02 and 03 need Task 01. Tasks 04 and 05 can start after Task 03.
Task 04 closes after Task 02, and Task 05 closes after Tasks 02 and 04.

## Verification results

Pending.

## Risks

- Windows deletion that follows a junction would destroy data outside the
  workspace. Only the native test can rule this out.
- A launch path that bypasses the workspace lock could lose a borrower's files.
  Task 01 forces both orders with two tasks.
- A rebound executor can expose the same path on another host. Task 04 checks the
  scanned stamp in the transaction that selects the route.
- Task 02 needs a Windows x64 host. Hosted CI requires a push, which needs the
  user's authorization. A Windows machine with Go and Git can run the same command.
- Windows profiles with the setting already on start removing directories after
  upgrade. Release notes and documentation must say so.
- Size measurement can be slow on large trees. It has a limit and can be absent.
- Retained cleanup records can be compacted, so some directories read Unknown.
