---
id: "02-windows-reclamation"
specification_version: 1
title: "Windows reclamation"
status: pending
wave: 2
depends_on: ["01-removal-coordination"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-WORKSPACES-003
acceptance_criteria:
  - AC-EXECUTORS-SSH-WORKSPACES-003.1
  - AC-EXECUTORS-SSH-WORKSPACES-003.2
  - AC-EXECUTORS-SSH-WORKSPACES-003.3
  - AC-EXECUTORS-SSH-WORKSPACES-003.4
  - AC-EXECUTORS-SSH-WORKSPACES-003.5
system_design:
  - ../../specs/executors/system-design/ssh-workspace-management.md
---

# Task 02: Windows reclamation

## Summary

Replace the Windows skip in `Reclaim` with safe removal of standalone checkouts.
The existing profile setting then works on Windows hosts.

## In scope

- Windows path guard, checkout discovery, and Git probes.
- Rename, deletion, and recovery from a durable removal record.
- Native tests with real PowerShell and Git.

## Out of scope

- Workspace list, routes, and UI.
- Linked worktrees on Windows and all POSIX behavior.

## Acceptance

- A clean, published standalone checkout is removed, including read-only Git objects,
  and a junction target outside it keeps every file.
- A name alone never skips a safety check, and recovery never changes a new original.
- An open file leaves the original checkout intact when the rename is refused.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_orphan_sweep.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows_exec_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_exec_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_guards_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock_test.go","apps/backend/internal/agent/runtime/ssh_reclaim.go","apps/backend/internal/backendapp/ssh_reclaim.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/base_schema.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals_test.go","apps/backend/internal/task/service/resource_cleanup_ssh.go","apps/backend/internal/task/service/resource_cleanup_ssh_test.go","apps/backend/internal/task/models/ssh_workspace_removal.go","apps/backend/internal/persistence/requiredstores/catalog.go"],"scenarios":[{"id":"windows-verdicts","ac":["AC-EXECUTORS-SSH-WORKSPACES-003.1","AC-EXECUTORS-SSH-WORKSPACES-003.4"],"setup":"scripted SSH runner with clean, dirty, unpushed, stashed, linked and escaping Windows paths","action":"reclaim each target","expected":"only the clean standalone target reaches rename and delete; every other target keeps its reason and runs no removal","check":"Go test with recorded commands","surfaces":[],"owner":"02-windows-reclamation"},{"id":"windows-native-removal","ac":["AC-EXECUTORS-SSH-WORKSPACES-003.2","AC-EXECUTORS-SSH-WORKSPACES-003.3","AC-EXECUTORS-SSH-WORKSPACES-003.5"],"setup":"real standalone clone with read-only objects, a long path, a junction to an outside directory, and in a second case an open file","action":"reclaim through generated PowerShell scripts, then retry after an interrupted deletion","expected":"the workspace is removed and the outside directory is unchanged; an open file fails without loss; the retry finishes the renamed directory","check":"Native Windows Go test","surfaces":[],"verification_kind":"hosted","prerequisites":["Windows x64 host with PowerShell 5.1, Git and Go"],"owner":"02-windows-reclamation"},{"id":"windows-recovery","ac":["AC-EXECUTORS-SSH-WORKSPACES-003.3","AC-EXECUTORS-SSH-WORKSPACES-003.5"],"setup":"stop after each step of a removal: record, rename with a lost response, phase change and partial delete; also seed an unrelated suffixed directory, a record for another host key, and an original beside its renamed directory","action":"reopen the repository, create a new reclaimer and retry","expected":"a checked tree is probed again, a deleting tree is finished, a directory without a matching record gets every check, and the new original is unchanged","check":"Go test with a scripted runner and a reopened database","surfaces":[],"owner":"02-windows-reclamation","risk":"high","cadence":"early"}]}
```

## Verification

The highest risk is deletion through a junction. A likely fault is recursive
`Remove-Item` entering the link. The native test must compare the outside
directory before and after. Run it before closing this order. Run the first
command on any host and the last one on Windows. CI runs the same test names.

```bash
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run 'TestSSHTaskDirReclaim|TestSSHWindowsReclaim' -count=1)
(cd apps/backend && go test ./internal/agent/runtime/lifecycle -run '^TestSSHWindowsExecReclaim' -count=1 -v)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

- Task 01.

## Risks

- `TestSSHWindowsReclaimPreserves*` asserts the current skip. Replace that expectation.
- The last command matches no test on other systems. That result is not evidence.
- Hosted CI needs an authorized push. Keep this order open until native proof exists.

## Parallelism

`sequential`

## Inputs

- Design sections Windows removal and Interrupted removal.
- `executor_ssh_reclaim_git_test.go` and `executor_ssh_windows_exec_test.go`.

## Results

Pending.

## Resume

```json
{"progress":"Native Windows verification is unavailable; the user declined the host or hosted CI question. No Windows implementation has started.","files":"docs/plans/ssh-workspace-management/task-02-windows-reclamation.md","evidence":"The user declined to provide a Windows host or authorize hosted CI; no native test result exists.","remaining":"Implement and prove native Windows reclamation on an available Windows x64 host.","next":"Complete the independent Linux container journey. Keep Windows removal unavailable until the required native checks pass."}
```
