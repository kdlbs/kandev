---
status: draft
system: executors
requirements:
  - REQ-EXECUTORS-SSH-WORKSPACES-001
  - REQ-EXECUTORS-SSH-WORKSPACES-002
  - REQ-EXECUTORS-SSH-WORKSPACES-003
---

# SSH Workspace Management System Design

## Purpose and boundaries

This design adds an on-demand workspace list and a manual removal to one SSH
executor, and gives `SSHTaskDirReclaimer` a Windows implementation. The
[reclamation design](remote-task-directory-reclamation.md) keeps ownership of the
safety policy and the automatic cleanup phase. There is no background sweep.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-EXECUTORS-SSH-WORKSPACES-001` | [Scan](#scan), [Web surface](#web-surface) |
| `REQ-EXECUTORS-SSH-WORKSPACES-002` | [Manual removal](#manual-removal) |
| `REQ-EXECUTORS-SSH-WORKSPACES-003` | [Windows removal](#windows-removal) |

## Components and responsibilities

- **`lifecycle` package:** remote inventory, live-process check, and removal.
  `Reclaim` stays the only code that deletes a task directory.
- **`task/service` package:** matches workspaces to tasks and cleanup records and
  decides whether one can be removed.
- **Task repository:** stores open removal records.
- **`internal/ssh` handlers:** routes, authorization, and the managed connection
  from `openExecutor`.
- **Web settings:** one card on the SSH executor page after active sessions.

## Data and contracts

Both routes require `authz.RequireOrgScope(authz.ScopeOrgConfigManage)`, as the
managed connection routes do, and the existing executor access check.

| Route | Body | Result |
| --- | --- | --- |
| `GET /api/v1/ssh/executors/:id/workspaces` | none | `scanned_at`, `connection_stamp`, `roots`, `workspaces` |
| `POST /api/v1/ssh/executors/:id/workspaces/remove` | `expected_stamp`, `root` and `name` or `removal_id`, `acknowledge_unknown` | `removed`, or `reason` and `detail` |

Each root has `path` and an optional `error`. Each workspace has `root`, `name`,
`size_bytes` (null when unavailable), `modified_at`, `state` (`active`,
`archived`, `deleted`, `unknown`), an optional readable `task`, an optional
`last_cleanup`, and an optional `blocked_reason`. An incomplete removal also has
`removal_id`, and its `name` is the original name. The remove request sends
`removal_id` to select that row instead of a new workspace with the same name.

A safety refusal is a normal result with a stable reason. Existing
`SSHReclaimSkipReason` values are reused. New values are `active_task`,
`live_process`, and `acknowledgement_required`. The web client localizes reasons.
`detail` is diagnostic text.

Request errors use a code. A missing or empty `expected_stamp` returns 400. A
changed connection returns 409 with `connection_changed`. A busy workspace returns
409 with `workspace_busy`. The client selects its behavior from the code, not from
the status.

Remote state is the source of truth, and a scan result is not stored.

### Scanned connection

`connection_stamp` is the existing route stamp. It covers the connection ID and
revision, and the bastion ID and revision. Rebinding the executor, or changing an
endpoint, identity, or trust, changes the stamp. The same path on another host
therefore cannot match an earlier scan.

Add an executor open for management that takes an expected stamp. It compares the
stamp inside the `openProbe` transaction that resolves the route to dial. A
comparison before that call would leave a gap for a rebind. The existing open stays
for other callers. A mismatch, including a saved executor stamp that no longer
matches its connection, returns `connection_changed` instead of the current 502.

The scan passes the stamp from the executor configuration that it loaded and
returns that value. Its rows and stamp then always describe one connection.

### Removal record

Add the table `ssh_workspace_removals` to the task repository. A row exists only
while a renamed removal is open.

| Column | Meaning |
| --- | --- |
| `id` | Random operation ID, also part of the renamed directory |
| `host_fingerprint`, `host`, `port`, `ssh_user` | Host that passed the checks |
| `root`, `name` | Physical workspace root and original directory name |
| `task_id` | Matched owner; empty when unknown |
| `phase` | `checked` or `deleting` |
| `created_at`, `updated_at` | UTC times |

The cleanup job snapshot cannot hold this record. Unknown workspaces have no job,
and retention can compact a snapshot.

## Scan

1. Open the [scanned connection](#scanned-connection). Resolve the roots with
   `sshOrphanWorkdirRoots`, which already covers the executor, its profiles, and
   the default. Expand each root on the host and
   deduplicate the physical paths.
2. List direct child directories without following links. Use NUL-delimited
   output on POSIX hosts and JSON on Windows hosts.
3. Measure sizes in a separate command with a 60-second limit. Failure leaves
   sizes null and does not fail the list.
4. Match a renamed directory to an open removal record by host fingerprint, port,
   user, root, and exact renamed name. Use the record's original name and task for
   the next step. A suffixed directory without a record is an ordinary workspace.
5. Match each workspace. Precedence is an exact `ssh_remote_task_dir` in an
   `executors_running` row on the same host, then an exact path in a cleanup job
   snapshot, then a `task-<task id>` name. The last form is the default from
   `sshTaskDirName`.

An existing unarchived task gives `active`, and an archived one gives
`archived`. A cleanup record without a task row gives `deleted`. Everything else
is `unknown`. A name that contains a task ID does not prove that this
installation created the directory. A failed lookup returns an error for the
scan instead of labelling the workspace unknown.

`last_cleanup` comes from the newest matching `task_resource_cleanup_jobs`
snapshot. Data retention can remove that detail, so it is optional. The scan runs
no Git checks, and the UI does not claim that a listed workspace is safe.

## Launch and removal coordination

No existing lock covers this case. `taskRuntimeFences` is keyed by task ID, so it
does not stop a borrower. The agent launch path in `manager_launch.go` does not
take it, and automatic reclamation does not take it either.

Add one in-process lock per workspace directory in the `lifecycle` package. Its
key is the directory name directly below `tasks/`, without case. Hosts and root
aliases can share a key. That only adds waiting and avoids a missed alias.

- **Launch:** `SSHExecutor.CreateInstance` and `ResumeRemoteInstance` hold a
  shared lock. All SSH launch paths pass through them, including borrowers. The
  lock covers the first directory check through a running controller. Waiting
  honors cancellation. A path outside a `tasks/` root needs no lock, because
  removal cannot target it.
- **Removal:** manual and automatic removal take the exclusive lock without
  waiting. If it is held, manual removal returns 409, and the automatic job uses
  its existing retry.

While it holds the exclusive lock, removal reads ownership and claims again,
checks for live controllers, runs the Git probes, deletes, and verifies absence.
Every interleaving then has one result:

| Borrower state | Result |
| --- | --- |
| Session exists but launch has not started | Manual removal refuses the unarchived task |
| Launch holds the shared lock | Removal is busy |
| Controller is running | Removal finds the live process |
| Launch arrives during removal | It waits, then sees no directory |

In the last case, a launch that requires reuse fails through the existing
`ensureReuseRequiredRemoteTaskDirExists` check. Other launches prepare a new
directory. Neither uses a partial one.

Automatic reclamation keeps its ownership policy and adds the lock, the second
ownership read, and the live-process check. A live process is a retryable error
there, because the task's own controller can still be stopping.

An in-process lock is sufficient because one backend owns a database. It cannot
stop another installation. For that case only the live-process and Git checks
apply. A foreign launch that has not started its controller remains a risk, which
the acknowledgement covers.

## Manual removal

The server accepts a root with a name, or a `removal_id`, never a path. It resolves
the roots again and requires an exact match, then applies the existing path guard.

1. Open the executor with `expected_stamp`. A mismatch stops here, before any
   remote command. Every later step uses this one client.
2. Take the exclusive workspace lock. Return `workspace_busy` when it is held.
3. Match the workspace again.
4. Refuse an unarchived task, an `executors_running` claim from another
   unarchived task, or any unarchived task among
   `ListTaskSessionsByTaskEnvironment` results. This check is stricter than the
   automatic one because it also covers idle borrowers. An error refuses removal.
5. Require `acknowledge_unknown` for an unknown workspace.
6. List controllers with the existing orphan inventory commands and compare each
   `--workdir` with the target. A match or an unreadable inventory refuses removal.
7. Call `Reclaim` over the opened client. Do not use the `ReclaimTaskDir` adapter,
   because it opens its own route.

A rebind after step 1 does not move the operation. It finishes on the host that the
operator scanned, and the `probe` reference blocks transport edits to that
connection until the client closes. No second stamp check is necessary.

The profile opt-in is not consulted, because the operator's confirmation replaces
it for this one directory. The profile cleanup script does not run, because it
belongs to the ended session.

The operation runs under a server-owned context with the existing two-minute
limit. A closed browser does not cancel it. Backend shutdown does, and the next
scan shows the actual state.

## Windows removal

`Reclaim` currently returns `unsupported_platform` for a Windows path before any
remote command. Replace that branch with a Windows implementation of the same
steps. Scripts run through `runPowerShell` and quote with `powerShellQuote`. Git
output reuses the existing parsers and verdicts.

- **Path guard:** expand the root with `expandWindowsRemoteHome`. Compare cleaned
  paths without case. Refuse a workspace root or target that is a reparse point.
- **Discovery:** search for `.git` entries without entering reparse points.
- **Probes:** run the standalone-checkout probes from the reclamation design. A
  linked worktree returns `probe_failed` with a layout detail. Default Windows
  preparation creates standalone checkouts.
- **Removal:** after all probes pass, rename the target, then delete the renamed
  directory. Windows normally refuses the rename while a file is open in the
  tree. The checkout is then intact and the attempt fails.

Deletion uses `rd /s /q`. It handles the read-only files in Git object storage
and removes junctions without entering them. `Remove-Item -Recurse` in Windows
PowerShell 5.1 is not used, because its handling of links is not a safe basis for
trees with package-manager junctions. Native tests must prove both properties
before other work relies on this path.

### Interrupted removal

1. Insert a removal record with phase `checked`. If this write fails, stop.
2. Rename `<name>` to `<name>.kandev-removing-<id>` in the same root. Refuse if the
   new name exists. Delete the record only when the host confirms that the original
   is present and the new name is absent. If the connection drops, the rename can
   have succeeded, so keep the record for the next attempt.
3. Set the phase to `deleting`. If this write fails, stop.
4. Delete the renamed directory, verify its absence, then delete the record.

Manual and automatic retries look up open records first. The directory name alone
never grants recovery. The lock uses the original name. Path, ownership, and
live-process checks run in each case.

| Record | Renamed directory | Action |
| --- | --- | --- |
| `checked` | Absent | Delete the record; treat the original as a new target |
| `checked` | Present | Run every Git probe on it, then continue from step 3 |
| `deleting` | Present | Continue deletion; probes cannot run on a partial tree |
| `deleting` | Absent | Delete the record |
| None or other host | Present | Ordinary workspace with every check |

A new directory at the original path is a separate workspace. Recovery deletes only
the exact renamed directory. The original needs its own checks and record. A
changed host key no longer matches the record, so it also requires every check.
A partial tree without a record fails those checks and stays on disk.

Automatic cleanup uses this path when the recorded profile opt-in is enabled. A
Windows profile that already has the setting on starts removing directories after
upgrade. The public documentation must state this change.

## Web surface

`SSHWorkspacesCard` follows `SSHSessionsCard` and its request-sequence guard.

- Before the first scan it shows the purpose and one **Scan host** action.
- After a scan it shows the total of known sizes, the scan time, and rows sorted
  by size. Unavailable sizes come last and are excluded from the total.
- An active row states that its task must be archived first and has no Remove
  action.
- Removal uses the existing `AlertDialog`. An unknown workspace adds a checkbox
  that enables the destructive action. A refusal stays on the row.
- When the connection changed, the dialog closes. The rows stay visible but are
  marked outdated, every Remove action is disabled, and the message offers
  **Scan host**.

Desktop uses the existing table. Phone uses stacked rows with a full-width Remove
action. The settings shell stays the only page scroller. This matches the current
SSH settings cards, and the content is too persistent for a drawer.

## Failure and recovery

An unreachable host, a changed host key, or a disabled connection manager fails
the scan with the existing connection error. One unreadable root does not hide
the others. After every other removal attempt the client scans again. A failed
rescan keeps the previous rows, marks them outdated, and disables Remove. The client
does not scan automatically after `connection_changed`, because the operator must
choose to list the new host.

## Security

Titles pass through the existing task read authorization. Remote names are data:
they are parsed as delimited output, quoted for the shell, and rendered as text.
Unknown workspaces are the main risk because their owner can be another
installation. The acknowledgement, the live-process check, and the Git checks
all apply to them. An idle, fully pushed workspace of another installation can
still be removed after acknowledgement.

## Observability

Manual removal logs the executor, user, host, directory, owner state, outcome, and
reason. It uses the outcome values of the automatic phase and adds
`trigger=manual`. Recovery also logs the removal ID and phase.

## Related decisions

- [User-confirmed SSH workspace removal](../../../decisions/2026-12-27-user-confirmed-ssh-workspace-removal.md)
- [Opt-in SSH reclamation](../../../decisions/2026-08-24-opt-in-ssh-task-directory-reclamation.md)
- [Storage-scoped safety checks](../../../decisions/2026-11-12-scope-ssh-reclamation-to-deleted-storage.md)

## Implementation plan

- [SSH workspace management](../../../plans/ssh-workspace-management/plan.md)
