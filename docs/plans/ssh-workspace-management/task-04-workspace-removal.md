---
id: "04-workspace-removal"
specification_version: 1
title: "Workspace removal"
status: in_progress
wave: 3
depends_on: ["03-workspace-list"]
finishes_after: ["02-windows-reclamation"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SSH-WORKSPACES-001
  - REQ-EXECUTORS-SSH-WORKSPACES-002
  - REQ-EXECUTORS-SSH-WORKSPACES-003
acceptance_criteria:
  - AC-EXECUTORS-SSH-WORKSPACES-001.8
  - AC-EXECUTORS-SSH-WORKSPACES-002.1
  - AC-EXECUTORS-SSH-WORKSPACES-002.2
  - AC-EXECUTORS-SSH-WORKSPACES-002.3
  - AC-EXECUTORS-SSH-WORKSPACES-002.4
  - AC-EXECUTORS-SSH-WORKSPACES-002.5
  - AC-EXECUTORS-SSH-WORKSPACES-002.6
  - AC-EXECUTORS-SSH-WORKSPACES-002.7
  - AC-EXECUTORS-SSH-WORKSPACES-002.8
  - AC-EXECUTORS-SSH-WORKSPACES-002.9
  - AC-EXECUTORS-SSH-WORKSPACES-002.10
  - AC-EXECUTORS-SSH-WORKSPACES-003.5
system_design:
  - ../../specs/executors/system-design/ssh-workspace-management.md
---

# Task 04: Workspace removal

## Summary

Add confirmed removal of one listed directory. The server repeats every ownership
and safety check when it removes the directory.

## In scope

- Removal route, exclusive workspace lock, ownership, and live-process check.
- Removal of an incomplete row through its removal ID.
- The stamp-checked executor open, the scan's `connection_stamp`, and the required
  `expected_stamp`.
- Call to `Reclaim` without the profile opt-in.
- Dialog, acknowledgement, result, and rescan.

## Out of scope

- Changes to Git safety rules.
- Bulk or forced removal.

## Acceptance

- A stale list cannot remove a directory whose task or borrower became active.
- A list scanned through one connection cannot remove a directory through another.
- Every inconclusive check keeps the directory, and the client never sends a full
  path to delete.

## ASCII UI preview

[UI-02](plan.md#ui-02-remove-dialog), AC-002.1, 002.2, and 002.5.

```text
Remove old-api_77aa from windows worker vm?
This permanently deletes the directory, including ignored files.
[ ] I understand that another Kandev installation may own this directory.
                                   [Cancel]  [Remove (disabled)]
```

Phone stacks the actions with targets of at least 44px.

[UI-03](plan.md#ui-03-connection-changed), AC-002.10.

```text
! The connection changed after this scan. Nothing was removed.       [Scan host]
  Scan again before you remove a directory.
fix-login_a1b2       Archived     3.2 GB   [Remove (disabled)]
```

Phone stacks the message above a full-width Scan host action.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_ssh.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_orphan_sweep.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_reclaim_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_windows_scripts.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_workspaces.go","apps/backend/internal/agent/runtime/lifecycle/executor_ssh_workspaces_test.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock.go","apps/backend/internal/agent/runtime/lifecycle/ssh_workspace_lock_test.go","apps/backend/internal/agent/runtime/ssh_reclaim.go","apps/backend/internal/backendapp/helpers.go","apps/backend/internal/backendapp/ssh_reclaim.go","apps/backend/internal/ssh/handlers.go","apps/backend/internal/ssh/workspace_handlers.go","apps/backend/internal/ssh/workspace_handlers_test.go","apps/backend/internal/task/repository/interface.go","apps/backend/internal/task/repository/sqlite/base_schema.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals.go","apps/backend/internal/task/repository/sqlite/ssh_workspace_removals_test.go","apps/backend/internal/task/service/resource_cleanup_ssh.go","apps/backend/internal/task/service/resource_cleanup_ssh_test.go","apps/backend/internal/task/service/ssh_workspaces.go","apps/backend/internal/task/service/ssh_workspaces_test.go","apps/web/app/settings/executors/ssh/[executorId]/page.tsx","apps/web/components/settings/ssh-workspace-remove-dialog.tsx","apps/web/components/settings/ssh-workspaces-card.tsx","apps/web/e2e/pages/SSHSettingsPage.ts","apps/web/e2e/tests/settings/mobile-ssh-workspaces.spec.ts","apps/web/e2e/tests/settings/ssh-workspaces.spec.ts","apps/web/lib/api/domains/ssh-api.ts","apps/web/lib/types/http-ssh.ts","apps/web/src/locales/en/executors.json","apps/backend/internal/task/models/ssh_workspace_removal.go","apps/backend/internal/persistence/requiredstores/catalog.go","apps/backend/internal/sshconnections/executor_probe.go","apps/backend/internal/sshconnections/executor_probe_test.go","apps/backend/internal/ssh/managed_connections.go","apps/backend/internal/ssh/managed_connections_test.go","apps/web/hooks/domains/settings/use-ssh-workspaces.ts","apps/web/hooks/domains/settings/use-ssh-workspaces.test.tsx","apps/backend/internal/ssh/workspace_remove.go","apps/backend/internal/ssh/workspace_remove_wire_test.go","apps/backend/internal/ssh/workspace_remove_race_test.go","apps/backend/internal/ssh/workspace_route_race_test.go","apps/backend/internal/task/service/ssh_workspace_removal.go","apps/backend/internal/task/service/ssh_workspace_removal_environments.go","apps/backend/internal/task/service/ssh_workspace_removal_test.go","apps/backend/internal/task/service/ssh_workspace_service.go","apps/backend/internal/task/models/ssh_workspace.go","apps/backend/internal/agent/runtime/lifecycle/ssh_reclaim_process.go","apps/backend/internal/agent/runtime/lifecycle/ssh_reclaim_process_test.go","apps/web/components/settings/ssh-workspace-row.tsx","apps/web/e2e/helpers/ssh-workspaces.ts","apps/web/e2e/helpers/ssh-workspace-removal.ts","apps/web/eslint.i18n.options.mjs","apps/web/src/locales/fr/executors.json","apps/web/src/locales/ja/executors.json","apps/web/src/locales/ko/executors.json","apps/web/src/locales/pseudo/executors.json","apps/web/src/locales/pt-pt/executors.json","apps/web/src/locales/zh-cn/executors.json","apps/web/src/locales/zh-hk/executors.json","apps/web/src/locales/zh-tw/executors.json"],"scenarios":[{"id":"removal-guards","ac":["AC-EXECUTORS-SSH-WORKSPACES-002.2","AC-EXECUTORS-SSH-WORKSPACES-002.3","AC-EXECUTORS-SSH-WORKSPACES-002.4","AC-EXECUTORS-SSH-WORKSPACES-002.5","AC-EXECUTORS-SSH-WORKSPACES-002.6","AC-EXECUTORS-SSH-WORKSPACES-002.7","AC-EXECUTORS-SSH-WORKSPACES-002.8"],"setup":"targets with an active task, idle shared environment, live or unreadable controller list, failed Git check, unknown owner, traversal name and concurrent request","action":"request removal of each, then cancel the client during a valid removal","expected":"each refusal has a stable reason and issues no delete; a valid removal finishes after the client leaves, with the profile setting off and unchanged","check":"Go service, lifecycle and handler tests with recorded commands","surfaces":[],"owner":"04-workspace-removal"},{"id":"removal-host-changed","ac":["AC-EXECUTORS-SSH-WORKSPACES-002.10"],"setup":"two scripted hosts with an identical root and name, an executor bound to host A, and an incomplete removal on A; scan A","action":"rebind to host B and remove by root and name, then by removal ID; repeat after a connection edit, a trust change, a missing stamp, and a rebind at a barrier between request load and open; separately rebind after the checked open; also rebind at a barrier during a scan","expected":"changed connections return 409 connection_changed and a missing stamp returns 400, with no remote command on either host and the directory on B unchanged; a rebind after the open completes on A only; a scan never returns rows from B with the stamp of A","check":"Go race, service and handler tests with explicit barriers and recorded commands","surfaces":[],"owner":"04-workspace-removal","risk":"high","cadence":"early"},{"id":"removal-borrower-race","ac":["AC-EXECUTORS-SSH-WORKSPACES-002.3","AC-EXECUTORS-SSH-WORKSPACES-002.9"],"setup":"an archived owner and an unarchived borrower of the same environment; barriers before the final ownership read and before delete","action":"start the borrower launch at each barrier during manual removal","expected":"an earlier launch gives busy or an active-task refusal with no delete; a later launch waits and never uses a partial directory","check":"Go race test with explicit barriers","surfaces":[],"owner":"04-workspace-removal","risk":"high","cadence":"early"},{"id":"removal-incomplete","ac":["AC-EXECUTORS-SSH-WORKSPACES-002.3","AC-EXECUTORS-SSH-WORKSPACES-002.5","AC-EXECUTORS-SSH-WORKSPACES-003.5"],"setup":"incomplete rows whose original owner is archived, active or unknown, plus a new workspace at the original path","action":"remove by removal ID after a repository reopen","expected":"archived is finished, active is refused, unknown needs acknowledgement, and the new workspace is unchanged","check":"Go service and handler tests","surfaces":[],"owner":"04-workspace-removal"},{"id":"removal-ui","ac":["AC-EXECUTORS-SSH-WORKSPACES-001.8","AC-EXECUTORS-SSH-WORKSPACES-002.1","AC-EXECUTORS-SSH-WORKSPACES-002.2","AC-EXECUTORS-SSH-WORKSPACES-002.5","AC-EXECUTORS-SSH-WORKSPACES-002.8","AC-EXECUTORS-SSH-WORKSPACES-002.10"],"setup":"mock removed, refused, busy, failed and connection-changed results","action":"confirm removal for archived and unknown rows","expected":"the unknown row needs its checkbox, refusal stays on the row, failure is not success, and a rescan follows; a changed connection closes the dialog, marks the rows outdated, disables every Remove and sends no scan until Scan host is selected","check":"managed Playwright","surfaces":["desktop/dialog","desktop/refused","phone/dialog","phone/refused","desktop/connection-changed","phone/connection-changed"],"owner":"04-workspace-removal"}]}
```

## Verification

The highest risk is a borrower that starts after the final check. Force the launch
at each barrier and assert command order. A state change between scan and request
is a separate, weaker case.

The second high risk is a rebind to a host with the same path. Compare the stamp in
the transaction that selects the route. Assert that no command reaches either host.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/... ./internal/task/service ./internal/ssh ./internal/backendapp -run 'SSHWorkspace|SSHTaskDirReclaim' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/sshconnections -run 'Executor(Probe|Connection)|SSHWorkspace' -count=1)
(cd apps/web && pnpm exec vitest run hooks/domains/settings/use-ssh-workspaces.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium tests/settings/ssh-workspaces.spec.ts)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome tests/settings/mobile-ssh-workspaces.spec.ts)
```

## Files likely touched

- The scenario inputs above and `apps/web/src/locales/*/executors.json`.

## Dependencies

- Task 03, which includes Task 01, before starting. Task 02 before completion,
  because removal by ID needs Windows recovery.

## Risks

- The lock orders launches, but it does not find an idle borrower. Keep the session check.
- Windows removal returns the existing skip until Task 02 is present.
- The scan field changes a Task 03 input. Run Task 03's scan handler and hook tests
  again after it lands.

## Parallelism

`sequential`

## Inputs

- Design sections Scanned connection, Launch and removal coordination, Manual
  removal, and the related ADR.
- `resource_cleanup_ssh.go` and `storage-confirmation-dialogs.tsx`.

## Results

POSIX removal, connection binding, launch coordination and desktop/phone outcomes pass the focused checks below. The earlier failed owner-shutdown HTTP assertion was fixed before these passing runs. Hook, route and lock regressions started with failing checks; later wire/barrier coverage was added after implementation and is not claimed as test-first. Browser artifacts remain applicable after the later Go test-only additions. The removal-incomplete scenario has not passed: Windows recovery is unimplemented and native proof is unavailable. This order remains open.

```json
[{"id":"removal-guards","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"d2085eba1cf88437140852a7984f9058690434898e2abb25cbc52ca0714290b5","observed":"POSIX removal checks preserve active/borrowed, busy and inconclusive workspaces. Real SSH/Git HTTP fixtures preserve an unacknowledged unknown directory, refuse active ownership, stop on backend shutdown, and complete eligible removal after browser cancellation. Current and transferred environment owners and idle borrowers are re-read; existing Git/controller checks pass. Windows remains unsupported.","evidence":[".cache/upgrade/ssh-workspace-proof/removal/coordination-refresh.log",".cache/upgrade/ssh-workspace-proof/removal/http-races.log",".cache/upgrade/ssh-workspace-proof/removal/ownership.log"],"review":{},"verdict":"pass","sha256":{".cache/upgrade/ssh-workspace-proof/removal/coordination-refresh.log":"9891e6eb61e489f279d345d47555f63399ca7e799d44285566b1c94990e36d2c",".cache/upgrade/ssh-workspace-proof/removal/http-races.log":"85fabe98354824fcfb28fef9b48290aa5a2ded61462c3cbd71ce9badb2235075",".cache/upgrade/ssh-workspace-proof/removal/ownership.log":"b3e99fcfe421e7b0a447f6d1bf1aeb6c1f90b2cfb9ad917e478e951ce1166cd8"}},{"id":"removal-host-changed","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"d2085eba1cf88437140852a7984f9058690434898e2abb25cbc52ca0714290b5","observed":"Wire tests reject old stamps before authentication after executor rebind, endpoint edit and trust change; an actual command after rebind stays on the already-open original client. HTTP plus the real connection service/database rejects scan, root/name removal and removal-ID requests when rebind occurs at a channel barrier between handler load and open. Missing stamps return 400; conflicts carry connection_changed.","evidence":[".cache/upgrade/ssh-workspace-proof/removal/route-revisions.log",".cache/upgrade/ssh-workspace-proof/removal/http-races.log"],"review":{},"verdict":"pass","sha256":{".cache/upgrade/ssh-workspace-proof/removal/route-revisions.log":"4931d3ad69c2a9d472e4a36db41b06a5a582d7e898bc61f6a95be9e9da67899c",".cache/upgrade/ssh-workspace-proof/removal/http-races.log":"85fabe98354824fcfb28fef9b48290aa5a2ded61462c3cbd71ce9badb2235075"}},{"id":"removal-borrower-race","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"d2085eba1cf88437140852a7984f9058690434898e2abb25cbc52ca0714290b5","observed":"Actual CreateInstance and ResumeRemoteInstance calls wait while manual HTTP removal is held at final ownership and remote delete barriers; cancellation joins both waiting launches without touching the directory. Earlier-launch exclusion and missing-directory reuse behavior pass in the shared lifecycle tests. Real Git removal finishes and confirms absence after release.","evidence":[".cache/upgrade/ssh-workspace-proof/removal/manual-race.log",".cache/upgrade/ssh-workspace-proof/removal/coordination-refresh.log"],"review":{},"verdict":"pass","sha256":{".cache/upgrade/ssh-workspace-proof/removal/manual-race.log":"72b88f64573ad1b67f161b5dc5e47c265473455107f62a3f10bbc496ba26ee65",".cache/upgrade/ssh-workspace-proof/removal/coordination-refresh.log":"9891e6eb61e489f279d345d47555f63399ca7e799d44285566b1c94990e36d2c"}},{"id":"removal-ui","attempt":1,"revision":"8999931fd77f580b8f8fae75fd9012e868e2348c+dirty","digest":"d2085eba1cf88437140852a7984f9058690434898e2abb25cbc52ca0714290b5","observed":"Desktop and phone browser journeys pass with unknown-owner acknowledgement, archived confirmation, refusal/busy/failure feedback, explicit rescan after connection_changed, disabled outdated rows and successful row removal. Five hook tests pass, including executor-switch cancellation and ignored late completion. Rendered dialog, refusal and changed-connection surfaces were reviewed.","evidence":[".cache/upgrade/ssh-workspace-proof/removal/desktop/browser.log",".cache/upgrade/ssh-workspace-proof/removal/phone/browser.log",".cache/upgrade/ssh-workspace-proof/removal/hook.log",".cache/upgrade/ssh-workspace-proof/removal/typecheck.log",".cache/upgrade/ssh-workspace-proof/removal/i18n.log"],"review":{"desktop/dialog":{"capture":".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-dialog.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."},"desktop/refused":{"capture":".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-refused.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."},"desktop/connection-changed":{"capture":".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-connection-changed.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."},"phone/dialog":{"capture":".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-dialog.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."},"phone/refused":{"capture":".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-refused.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."},"phone/connection-changed":{"capture":".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-connection-changed.png","simplicity_verdict":"pass","simplicity":"The confirmation names host and directory; unknown ownership needs acknowledgement. Refusal remains beside the row. Changed connections keep rows disabled and offer an explicit scan.","visual_verdict":"pass","visual":"Reviewed current capture: long text wraps, controls remain visible, desktop columns are readable and phone actions use full-width touch targets without horizontal clipping."}},"verdict":"pass","sha256":{".cache/upgrade/ssh-workspace-proof/removal/desktop/browser.log":"3fc7825b2ba5cd24afd3be1c8894874487b37f822a2d911e38cb564031615ac8",".cache/upgrade/ssh-workspace-proof/removal/phone/browser.log":"fbc3332ad3fd57788a5c8028459168cfb706c5f6ffff6ae4e890a1d0f9f17b6a",".cache/upgrade/ssh-workspace-proof/removal/hook.log":"671e460e22df2c91ce68f327c54473f3ba43e7b397b873eed604a7c1b60d835d",".cache/upgrade/ssh-workspace-proof/removal/typecheck.log":"21de4e99431b171314f334033bafca68fb74d54894a89bd08b8d0bc7b388f74d",".cache/upgrade/ssh-workspace-proof/removal/i18n.log":"288e87e93ae569730413b40a6c7636e59a97d58596c2785fd2095ac1888179b3",".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-dialog.png":"b9e4deb47a20c7459543e550db5b3ae22a4552187397201f56ec8b367342315d",".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-refused.png":"7175c0ca9937623b346be4b2b50f626d8af46e9fcfaa6a927576d4882a31866d",".cache/upgrade/ssh-workspace-proof/removal/desktop/captures/settings-ssh-workspaces-SS-6b0fb-al-failed-and-empty-results-chromium/workspace-connection-changed.png":"094f43fb4af24ae1ad3b521c8212955e6b52c0cda75929c0064461c5fce6474a",".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-dialog.png":"84922017ea5268c0b8134bfb53ad1e6e4505430d38cc7e0ce6a4e8619b34680c",".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-refused.png":"4d529e72705d2d4727789375d9394003c52101727ea5485d960eabfbbfd3ee3d",".cache/upgrade/ssh-workspace-proof/removal/phone/captures/settings-mobile-ssh-worksp-26448-rve-rows-and-fit-long-names-mobile-chrome/workspace-connection-changed.png":"3ae5246745ab43d49c30b186e50bdfeef85ff9a1cc4ed4cc9b9ccae2818eaed6"}}]
```

## Resume

```json
{"progress":"Implemented POSIX manual removal with current owner/environment/session rechecks, exclusive launch/removal coordination, one transaction-bound SSH connection stamp, browser-detached cancellation bounded by backend lifetime, result feedback and confirmation on desktop/phone. Windows and removal-ID recovery currently return unsupported_platform.","files":"See the updated Scenarios inputs; new HTTP route/race/wire tests, task removal service/environment helpers, hook/dialog/row UI and shared browser helper are included.","evidence":".cache/upgrade/ssh-workspace-proof/removal: coordination-refresh.log, http-races.log, manual-race.log, route-revisions.log, ownership.log, hook.log, typecheck.log, i18n.log, desktop/browser.log, phone/browser.log and both capture directories.","remaining":"removal-incomplete is not implemented: archived recorded Windows removal cannot finish after reopen until Task02 exists and has native Windows proof. The user declined the Windows host/hosted-CI question. No native Windows host or CI approval is available. Original planner was asked to reconcile the recovery completion dependency without weakening the native gate. Task05 real container journey is not started.","next":"Resolve the original planner recovery/dependency assessment. Keep Task04 open; preserve unsupported_platform until native Windows proof. After Windows implementation and verification, add actual removal-ID recovery and its reopen/ownership/new-path checks, then finish the real cleanup journey. No PR or completion signal yet."}
```
