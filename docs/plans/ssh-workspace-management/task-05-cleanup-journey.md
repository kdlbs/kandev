---
id: "05-cleanup-journey"
specification_version: 1
title: "Integrated cleanup journey"
status: in_progress
wave: 4
depends_on: ["03-workspace-list"]
finishes_after: ["02-windows-reclamation", "04-workspace-removal"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-WORKSPACES-001
  - REQ-EXECUTORS-SSH-WORKSPACES-002
acceptance_criteria:
  - AC-EXECUTORS-SSH-WORKSPACES-001.1
  - AC-EXECUTORS-SSH-WORKSPACES-001.3
  - AC-EXECUTORS-SSH-WORKSPACES-002.1
  - AC-EXECUTORS-SSH-WORKSPACES-002.2
  - AC-EXECUTORS-SSH-WORKSPACES-002.6
system_design:
  - ../../specs/executors/system-design/ssh-workspace-management.md
---

# Task 05: Integrated cleanup journey

## Summary

Prove the list and removal against a real SSH host with real Git checkouts. Update
public documentation for manual removal and Windows cleanup.

## In scope

- A container journey from archived tasks to removal.
- Public executor, task, security, and Windows documentation.

## Out of scope

- New product behavior. Return defects to their owning order.
- Windows proof, which Task 02 owns.

## Acceptance

- The published checkout is absent on the host after removal, and the checkout with unpushed work remains.
- Documentation states that enabled Windows profiles now remove directories.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/ssh/managed_connections.go","apps/backend/internal/ssh/managed_connections_test.go","apps/backend/internal/sshconnections/executor_probe.go","apps/backend/internal/sshconnections/executor_probe_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_orphan_sweep.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows_exec_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_windows_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_exec_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_guards_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_workspaces.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_workspaces_test.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock_test.go","apps/backend/internal/agent/runtime/ssh_reclaim.go","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/backendapp/ssh_reclaim.go","apps/backend/internal/ssh/handlers.go","apps/backend/internal/ssh/workspace_handlers.go","apps/backend/internal/ssh/workspace_handlers_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/base_schema.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals_test.go","apps/backend/internal/task/service/resource_cleanup_ssh.go","apps/backend/internal/task/service/resource_cleanup_ssh_test.go","apps/backend/internal/task/service/ssh_workspaces.go","apps/backend/internal/task/service/ssh_workspaces_test.go","apps/web/app/settings/executors/ssh/[executorId]/page.tsx","apps/web/components/settings/ssh-workspace-remove-dialog.tsx","apps/web/components/settings/ssh-workspaces-card.tsx","apps/web/e2e/fixtures/ssh-test-base.ts","apps/web/e2e/helpers/ssh.ts","apps/web/e2e/pages/SSHSettingsPage.ts","apps/web/e2e/tests/settings/mobile-ssh-workspaces.spec.ts","apps/web/e2e/tests/settings/ssh-workspaces.spec.ts","apps/web/e2e/tests/ssh/workspaces.spec.ts","apps/web/lib/api/domains/ssh-api.ts","apps/web/lib/types/http-ssh.ts","apps/web/src/locales/en/executors.json","docs/public/executors.md","docs/public/security.md","docs/public/tasks-and-workflows.md","docs/public/windows-support.md","apps/backend/internal/task/models/ssh_workspace_removal.go","apps/backend/internal/persistence/requiredstores/catalog.go","apps/backend/internal/task/models/ssh_workspace.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_workspace_scripts.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_git_test.go","apps/backend/internal/task/service/service.go","apps/backend/internal/task/service/ssh_workspace_service.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_history.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_history_test.go","apps/web/hooks/domains/settings/use-ssh-workspaces.ts","apps/web/hooks/domains/settings/use-ssh-workspaces.test.tsx","apps/web/e2e/helpers/ssh-workspaces.ts","apps/web/src/locales/ja/executors.json","apps/web/src/locales/pseudo/executors.json","apps/web/src/locales/zh-cn/executors.json","apps/web/src/locales/pt-pt/executors.json","apps/web/src/locales/zh-tw/executors.json","apps/web/src/locales/ko/executors.json","apps/web/src/locales/fr/executors.json","apps/web/src/locales/zh-hk/executors.json","apps/web/components/settings/ssh-workspace-row.tsx","apps/backend/internal/task/service/service_access_test.go","apps/web/eslint.i18n.options.mjs","apps/web/e2e/helpers/ssh-workspace-removal.ts","apps/backend/internal/ssh/workspace_remove.go","apps/backend/internal/ssh/workspace_remove_wire_test.go","apps/backend/internal/ssh/workspace_remove_race_test.go","apps/backend/internal/ssh/workspace_route_race_test.go","apps/backend/internal/task/service/ssh_workspace_removal.go","apps/backend/internal/task/service/ssh_workspace_removal_environments.go","apps/backend/internal/task/service/ssh_workspace_removal_test.go","apps/backend/internal/agent/runtime/lifecycle/ssh_reclaim_process.go","apps/backend/internal/agent/runtime/lifecycle/ssh_reclaim_process_test.go","apps/web/e2e/fixtures/ssh-image.ts"],"scenarios":[{"id":"cleanup-journey","ac":["AC-EXECUTORS-SSH-WORKSPACES-001.1","AC-EXECUTORS-SSH-WORKSPACES-001.3","AC-EXECUTORS-SSH-WORKSPACES-002.1","AC-EXECUTORS-SSH-WORKSPACES-002.2","AC-EXECUTORS-SSH-WORKSPACES-002.6"],"setup":"disposable SSH host with automatic removal off, two archived tasks, one with an unpushed commit, and a neighbouring directory","action":"scan and remove both task directories","expected":"the published checkout is gone, the other remains with its reason, the neighbour is unchanged and the setting is still off","check":"containers Playwright project","surfaces":["desktop/journey"],"cadence":"integrated","prerequisites":["Docker daemon for the disposable SSH server"],"owner":"05-cleanup-journey"}]}
```

## Verification

The main risk is a mocked success that leaves or removes the wrong directory.
Check the remote filesystem, not only the page.

```bash
(cd apps/web && pnpm e2e:run --project containers tests/ssh/workspaces.spec.ts tests/ssh/cleanup-reconciliation.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/e2e/tests/ssh/workspaces.spec.ts`
- `docs/public/executors.md`, `tasks-and-workflows.md`, `security.md`, and `windows-support.md`

## Dependencies

- Task 03 before starting. The Linux container journey uses the POSIX removal
  path from Task 04. Tasks 02 and 04 must finish before this order closes.

## Risks

- Without Docker this order remains open. Mocked checks do not replace it.
- `windows-support.md` still says that Windows cannot be an SSH destination. Correct it.

## Parallelism

`sequential`

## Inputs

- `cleanup-reconciliation.spec.ts` and `e2e/helpers/ssh.ts`.

## Results

The isolated Linux container journey passed (one Playwright test). The actual
remote published directory disappeared, the checkout with an unpublished commit
kept its HEAD, the neighbouring marker survived, and the profile config was
unchanged. The reviewed screenshot shows the remaining archived row and its
refusal reason. The combined verification command remains open because the
separate controller-reconciliation fixture failed before its journey could run.

## Resume

```json
{"progress":"The Linux browser journey creates archived task records, seeds actual Git checkouts on the disposable SSH host, confirms removal from Settings, then checks the remote filesystem and unchanged profile. The Alpine fixture now includes procps for the existing controller inventory command.","files":"apps/web/e2e/tests/ssh/workspaces.spec.ts and workspace management plan dependency declarations.","evidence":"The isolated x64 Linux container journey passed. Browser log and reviewed screenshot are under .cache/upgrade/ssh-workspace-proof/removal/linux-journey. The earlier combined runs ended at reconciliation fixture launch/preparation failures (9wrAs2NP and LYYsCrDC).","remaining":"The separate cleanup-reconciliation specs still require verification. Refresh the workspace UI receipts and SSH setup journey receipts after manifest and shared fixture changes. Windows recovery and its documentation remain open.","next":"Diagnose the reconciliation fixture task preparation failure, rerun affected checks and record current receipts. Keep Windows completion gates open."}
```
