---
id: "05-archive-impact"
specification_version: 1
title: "Show what an archive will lose or block"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-ARCHIVE-CONFIRMATION-002
acceptance_criteria:
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.1
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.2
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.3
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.4
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.5
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.6
  - AC-TASKS-ARCHIVE-CONFIRMATION-002.7
system_design:
  - ../../specs/tasks/system-design/archive-confirmation.md
---

# Task 05: Show what an archive will lose or block

## Summary

The archive confirmation lists repositories with uncommitted files and the subtasks that cannot start. It never waits for these details.

## In scope

- The `archive-preflight` read and its service method.
- One predicate for subtasks that depend on the parent workspace.
- The shared details component in every single-task confirmation, and all locales.

## Out of scope

- Bulk archive and cascade details.
- Unpushed commits, which archive does not lose.
- New consent.

## Acceptance

- One unreadable worktree does not hide the others.
- Archive is usable while the request is pending or after it fails.
- The response has no paths or file names.

## UI mocks

UI-04 shows the desktop dialog and UI-05 the phone sheet (002.1, 002.3, 002.5, 002.7). Required: details below the cleanup warning and above the subtask choice, one line per affected worktree, with the branch in parentheses when the response has one (the mock shows single-worktree repositories only), and unchanged actions. Spacing and icons are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/service/archive_preflight.go",
    "apps/backend/internal/task/service/archive_preflight_test.go",
    "apps/backend/internal/task/service/handoff_workspace_orphan.go",
    "apps/backend/internal/task/service/service_tasks.go",
    "apps/backend/internal/worktree/manager_cleanup_dirty.go",
    "apps/backend/internal/worktree/manager_cleanup_dirty_test.go",
    "apps/backend/internal/task/handlers/task_archive_preflight.go",
    "apps/backend/internal/task/handlers/task_archive_preflight_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/web/lib/api/domains/kanban-api.ts",
    "apps/web/lib/api/domains/task-archive-preflight-api.ts",
    "apps/web/hooks/use-archive-preflight.ts",
    "apps/web/hooks/use-archive-preflight.test.ts",
    "apps/web/components/task/task-archive-impact.tsx",
    "apps/web/components/confirmation/mobile-confirmation-content.tsx",
    "apps/web/components/task/task-archive-impact.test.tsx",
    "apps/web/components/task/task-archive-confirmation.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.tsx",
    "apps/web/e2e/tests/task/archive-impact.spec.ts",
    "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task-preview-panel.test.tsx",
    "apps/web/components/task/chat/pr-archive-banners.test.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.test.tsx",
    "apps/web/components/task/task-archive-confirmation.test.tsx",
    "apps/web/components/task/task-management-surface.test.tsx"
  ],
  "scenarios": [
    {
      "id": "service",
      "ac": [
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.1",
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.2",
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.3",
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.5"
      ],
      "owner": "05-archive-impact",
      "setup": "dirty, clean, shared, and unreadable worktrees, two branches of one repository, and started and unstarted subtasks",
      "action": "read the preflight",
      "expected": "dirty counts, one unknown entry, no clean or shared entry, and the same subtasks that archive marks",
      "check": "TestArchivePreflight",
      "surfaces": []
    },
    {
      "id": "route",
      "ac": ["AC-TASKS-ARCHIVE-CONFIRMATION-002.6"],
      "owner": "05-archive-impact",
      "setup": "a user with access and one without",
      "action": "GET the route",
      "expected": "200 no-store without paths or file names, then 404; worktree status is unchanged",
      "check": "TestHTTPArchivePreflight",
      "surfaces": []
    },
    {
      "id": "non-blocking",
      "ac": ["AC-TASKS-ARCHIVE-CONFIRMATION-002.4"],
      "owner": "05-archive-impact",
      "setup": "pending, failed, empty, and late responses, and a changed task",
      "action": "open, close, and reopen the confirmation",
      "expected": "Archive follows the subtask count only, and no old details appear",
      "check": "use-archive-preflight.test.ts and task-archive-impact.test.tsx",
      "surfaces": []
    },
    {
      "id": "confirmations",
      "ac": [
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.1",
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.5",
        "AC-TASKS-ARCHIVE-CONFIRMATION-002.7"
      ],
      "owner": "05-archive-impact",
      "setup": "a task with two repositories, one with uncommitted files, and one unstarted subtask that uses its workspace",
      "action": "open the confirmation, select and clear the subtask option, then cancel",
      "expected": "the repository, file count, and subtask statement; the statement hides while selected; no horizontal scroll",
      "check": "archive-impact.spec.ts and mobile-archive-impact.spec.ts",
      "surfaces": ["desktop/archive-dialog", "phone/archive-sheet"]
    }
  ]
}
```

## Verification

- service (AC-TASKS-ARCHIVE-CONFIRMATION-002.1, AC-TASKS-ARCHIVE-CONFIRMATION-002.2, AC-TASKS-ARCHIVE-CONFIRMATION-002.3, AC-TASKS-ARCHIVE-CONFIRMATION-002.5): dirty, clean, shared, and unreadable worktrees, two branches of one repository, and started and unstarted subtasks; read the preflight; expect dirty counts, one unknown entry, no clean or shared entry, and the same subtasks that archive marks. Check: TestArchivePreflight.
- route (AC-TASKS-ARCHIVE-CONFIRMATION-002.6): a user with access and one without; GET the route; expect 200 no-store without paths or file names, then 404; worktree status is unchanged. Check: TestHTTPArchivePreflight.
- non-blocking (AC-TASKS-ARCHIVE-CONFIRMATION-002.4): pending, failed, empty, and late responses, and a changed task; open, close, and reopen the confirmation; expect Archive follows the subtask count only, and no old details appear. Check: use-archive-preflight.test.ts and task-archive-impact.test.tsx.
- confirmations (AC-TASKS-ARCHIVE-CONFIRMATION-002.1, AC-TASKS-ARCHIVE-CONFIRMATION-002.5, AC-TASKS-ARCHIVE-CONFIRMATION-002.7): a task with two repositories, one with uncommitted files, and one unstarted subtask that uses its workspace; open the confirmation, select and clear the subtask option, then cancel; expect the repository, file count, and subtask statement; the statement hides while selected; no horizontal scroll. Check: archive-impact.spec.ts and mobile-archive-impact.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
go -C apps/backend test -c -trimpath -gcflags='-c=3 -N -l' -o /tmp/task-service.test ./internal/task/service
(cd apps/backend/internal/task/service && /tmp/task-service.test -test.run 'ArchivePreflight|Orphan')
go -C apps/backend test -trimpath ./internal/task/handlers -run 'ArchivePreflight' -count=1
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:pseudo && pnpm run i18n:check)
make build-backend build-web-e2e
(cd apps/web && pnpm e2e:run --project chromium tests/task/archive-impact.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/service/archive_preflight.go`
- `apps/backend/internal/task/service/archive_preflight_test.go`
- `apps/backend/internal/task/service/handoff_workspace_orphan.go`
- `apps/backend/internal/task/service/service_tasks.go`
- `apps/backend/internal/task/handlers/task_archive_preflight.go`
- `apps/backend/internal/task/handlers/task_archive_preflight_test.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/web/lib/api/domains/kanban-api.ts`
- `apps/web/hooks/use-archive-preflight.ts`
- `apps/web/hooks/use-archive-preflight.test.ts`
- `apps/web/components/task/task-archive-impact.tsx`
- `apps/web/components/task/task-archive-impact.test.tsx`
- `apps/web/components/confirmation/mobile-confirmation-content.tsx`
- `apps/web/components/task/task-archive-confirmation.tsx`
- `apps/web/components/task/task-archive-confirm-dialog.tsx`
- `apps/web/e2e/tests/task/archive-impact.spec.ts`
- `apps/web/e2e/tests/task/mobile-archive-impact.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

None.

## Risks

- `git status` can be slow in large repositories. The five-second limit then gives "could not be checked".
- Ignored files are not counted, although archive deletes them. The generic warning still covers them.

## Parallelism

`sequential`

## Inputs

- Design: [archive-confirmation.md](../../specs/tasks/system-design/archive-confirmation.md).
- `service_tasks.go`: `filterSharedWorktreesForTaskCleanup`, which reuses its input slice. Pass a copy.
- `manager_cleanup_dirty.go`: `InspectDirtyWorktrees`.
- `handoff_workspace_orphan.go`: `markOrphanedInheritParentChild`; `service_tasks.go` has a second copy of the rule.
- `task_http_handlers.go`: `httpTaskSubtaskCount`, the access-check pattern.
- `use-subtask-count.ts`: the pattern for discarding stale results.

## Resume

```json
{
  "progress": "Implementation and scenario verification are complete against the current linked inputs.",
  "files": "All scoped work-order inputs and tests are implemented.",
  "evidence": "Current pass receipts, evidence hashes, and required UI captures are recorded in Results.",
  "remaining": "No implementation work remains; the ready-for-review PR is the remaining delivery action.",
  "next": "Run the final implementation handoff check, then commit, push, and open the ready PR."
}
```

## Results

```json
[
  {
    "id": "service",
    "command": "service focused archive preflight and orphan tests",
    "observed": "Archive preflight reported dirty counts for each affected worktree including the lone dirty entry in a two-branch repository, one unreadable entry, and the same blocked-subtask count as archive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log"
    ],
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0bbf357235b31a6b8f467111624706f1d765684fa74bf8853652a0a6685602c0",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-focused-green.log": "e32776c8ba703d56ebca964913ad7f2a541787b83228eae264ae586a59ce8e4e"
    }
  },
  {
    "id": "route",
    "command": "handler focused archive preflight and unarchive tests",
    "observed": "The authorized preflight route returned 200 with no-store and no paths or filenames; an unauthorized request returned 404 and the route left worktree state unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log"
    ],
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0bbf357235b31a6b8f467111624706f1d765684fa74bf8853652a0a6685602c0",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-focused-green.log": "3cc656874c2a872e08bff85c56d46758a1b522ddbbfe17080e1cfc704f3f29e5"
    }
  },
  {
    "id": "non-blocking",
    "command": "focused archive-preflight hook and component web tests",
    "observed": "Pending, failed, empty, late, and changed-task responses did not block Archive; stale impact details were cleared when the confirmation closed or reopened.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log"
    ],
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0bbf357235b31a6b8f467111624706f1d765684fa74bf8853652a0a6685602c0",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log": "6f64b5f94b3d16f0ce02bf7cef3cda0bad185c405b631d6148eeda6b02acca4f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f"
    }
  },
  {
    "id": "confirmations",
    "command": "managed Chromium and mobile-chrome archive impact E2E cases",
    "observed": "Desktop and phone confirmations listed the affected repository and dirty-file count plus the blocked subtask; selecting the cascade option hid the warning, and neither viewport had horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log"
    ],
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repository impact and blocked-subtask information is grouped above the cascade option and primary action.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps the names, count, warning, checkbox, and actions readable and visible, following UI-04’s structure."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/archive-impact-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact details precede the cascade choice and primary action, so the user can decide from one sheet.",
        "visual_verdict": "pass",
        "visual": "The content scrolls within the sheet while Archive and Cancel remain visible; repository names, counts, and the blocked-subtask message remain legible as in UI-05."
      }
    },
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "0bbf357235b31a6b8f467111624706f1d765684fa74bf8853652a0a6685602c0",
    "verdict": "pass",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log": "2f4aa8c3af59aa580f398dfde92ee805bfed8e8b6ed957b51111df3dcc29832f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log": "47eaf99eda36c02e0de8d86e485eb85ce40b9879ed0860c28847f782971c79ca",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png": "4d2a77e3bc89e9283e4eb0adbc0306279284139808d51681b63c90a0b932eb63",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/archive-impact-phone.png": "e1619feaa37077706d02703e2c9b51df9829d2ce0688861ab715f11eb0668c6a"
    }
  },
  {
    "id": "service",
    "command": "service focused archive preflight and orphan tests",
    "observed": "Archive preflight reported dirty counts for each affected worktree including the lone dirty entry in a two-branch repository, one unreadable entry, and the same blocked-subtask count as archive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a0c848a510289ab79e82f6c6ddad3a566dac6e4f292c7f6b82707c0f27d7384a",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/service-final.log": "b848a4be999069984bb1c5f14b4cffba443445011478c549f764d663fe4c3b74"
    }
  },
  {
    "id": "route",
    "command": "handler focused archive preflight and unarchive tests",
    "observed": "The authorized preflight route returned 200 with no-store and no paths or filenames; an unauthorized request returned 404 and the route left worktree state unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a0c848a510289ab79e82f6c6ddad3a566dac6e4f292c7f6b82707c0f27d7384a",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/handlers-final.log": "e34200241f405f7cef9fb3a8f1b2e07c1d17d8c9f733e454767cb9b5eba6bb1c"
    }
  },
  {
    "id": "non-blocking",
    "command": "focused archive-preflight hook and component web tests",
    "observed": "Pending, failed, empty, late, and changed-task responses did not block Archive; stale impact details were cleared when the confirmation closed or reopened.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a0c848a510289ab79e82f6c6ddad3a566dac6e4f292c7f6b82707c0f27d7384a",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log": "3cceb512f6fc4ffecd76ebd2545d6a3688b2426b9a46b23bc0de0fc7262014dd"
    }
  },
  {
    "id": "confirmations",
    "command": "managed Chromium and mobile-chrome archive impact E2E cases",
    "observed": "Desktop and phone confirmations listed the affected repository and dirty-file count plus the blocked subtask; selecting the cascade option hid the warning, and neither viewport had horizontal overflow.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log"
    ],
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repository impact and blocked-subtask information is grouped above the cascade option and primary action.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps the names, count, warning, checkbox, and actions readable and visible, following UI-04’s structure."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/archive-impact-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact details precede the cascade choice and primary action, so the user can decide from one sheet.",
        "visual_verdict": "pass",
        "visual": "The content scrolls within the sheet while Archive and Cancel remain visible; repository names, counts, and the blocked-subtask message remain legible as in UI-05."
      }
    },
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a0c848a510289ab79e82f6c6ddad3a566dac6e4f292c7f6b82707c0f27d7384a",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log": "2731aa052fe3959b12de61dd7a6f0b10004a20c8b5b03d840c1c3ebb448ac6a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log": "a283c5325da1082e854c5647193c0653917964172bcd37330bf2b35264da527d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png": "4d2a77e3bc89e9283e4eb0adbc0306279284139808d51681b63c90a0b932eb63",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/archive-impact-phone.png": "e1619feaa37077706d02703e2c9b51df9829d2ce0688861ab715f11eb0668c6a"
    }
  },
  {
    "id": "service",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "effa64eba1ffe22d55119a279d578d092bfbe44f1e409b5cb0e7c599ee233485",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Archive preflight reported dirty counts for each affected worktree including the lone dirty entry in a two-branch repository, one unreadable entry, and the same blocked-subtask count as archive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-service.log": "96ac87ce118fb0555a6af644f6721e7c473166e3dbdec4c176069d377be77132"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed."
  },
  {
    "id": "route",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "effa64eba1ffe22d55119a279d578d092bfbe44f1e409b5cb0e7c599ee233485",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The authorized preflight route returned 200 with no-store and no paths or filenames; an unauthorized request returned 404 and the route left worktree state unchanged.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-handlers.log": "44bafb0f39094fd269a452bfa0cf1447727e70111692b77b883c8f38e89d50a3"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed."
  },
  {
    "id": "non-blocking",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "effa64eba1ffe22d55119a279d578d092bfbe44f1e409b5cb0e7c599ee233485",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Pending, failed, empty, late, and changed-task responses did not block Archive; stale impact details were cleared when the confirmation closed or reopened. Archive call sites and dependent PR archive banners remained covered by their focused tests.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/pr-archive-banners-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log": "e3593f605e54c9400e70ab49f64b51c5518168224465b0d9dacf24d356aace4c",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/pr-archive-banners-recheck.log": "033dc7e051a938a3d39cfbf8e3d60b0c19a8732b48240bc7a85b6ba2a5384b34"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed."
  },
  {
    "id": "confirmations",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "effa64eba1ffe22d55119a279d578d092bfbe44f1e409b5cb0e7c599ee233485",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Desktop and phone archive confirmation scenarios show repository impact and blocked-subtask details, hide the subtask warning when selected, and remain within their surfaces.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-archive-impact-final.png": "4d2a77e3bc89e9283e4eb0adbc0306279284139808d51681b63c90a0b932eb63",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-archive-impact-final.png": "e1619feaa37077706d02703e2c9b51df9829d2ce0688861ab715f11eb0668c6a"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed.",
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-archive-impact-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "Repository impact and blocked-subtask information is grouped above the cascade option and primary action.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps the names, count, warning, checkbox, and actions readable and visible, following UI-04’s structure."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-archive-impact-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact details precede the cascade choice and primary action, so the user can decide from one sheet.",
        "visual_verdict": "pass",
        "visual": "The content scrolls within the sheet while Archive and Cancel remain visible; repository names, counts, and the blocked-subtask message remain legible as in UI-05."
      }
    }
  },
  {
    "id": "service",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "d4f2d05fcfc8be9abe6b4e2afe47cf1ef23ab238e70182bfe3425865a3a4bed6",
    "command": "Review checks; see the hashed logs.",
    "observed": "Focused preflight and orphan tests passed. A real three-repository task reported dirty counts, omitted the clean one, and marked the unreadable one unknown.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-service.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-real.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-service.log": "7dc0786898d7c78070a90d741413d71a9a7d9d09477795cc6a59aaeb70375808",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-real.log": "77854b003533bf5d30149a987f3ed820e238b089359daebea074e5c5a5060345"
    }
  },
  {
    "id": "route",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "d4f2d05fcfc8be9abe6b4e2afe47cf1ef23ab238e70182bfe3425865a3a4bed6",
    "command": "Review checks; see the hashed logs.",
    "observed": "Route tests passed. A real request returned no-store and an unknown task returned 404.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-handlers.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-real.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-handlers.log": "e7fec70425b70621d1e0752e865b7f849e71b7c633e0938bfbac39e2cec4fe32",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-real.log": "77854b003533bf5d30149a987f3ed820e238b089359daebea074e5c5a5060345"
    }
  },
  {
    "id": "non-blocking",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "d4f2d05fcfc8be9abe6b4e2afe47cf1ef23ab238e70182bfe3425865a3a4bed6",
    "command": "Review checks; see the hashed logs.",
    "observed": "Pending, failed, empty, and late responses did not block Archive. Details use markup that is valid inside a paragraph.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-web-unit.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-web-unit.log": "9ec0ba43f58caf8ab3edb82ccab762c9ed9b7d8fa13c586bb77b8f9fbf26cea3"
    }
  },
  {
    "id": "confirmations",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "d4f2d05fcfc8be9abe6b4e2afe47cf1ef23ab238e70182bfe3425865a3a4bed6",
    "command": "Review checks; see the hashed logs.",
    "observed": "Desktop and phone listed files and the blocked subtask, including short landscape. The dialog description is exposed to assistive technology again.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "Files, blocked subtasks and the option read top to bottom before the action.",
        "visual_verdict": "pass",
        "visual": "Spacing, bold heading and muted unknown entry match UI-04."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same order as desktop, with Archive and Cancel always visible.",
        "visual_verdict": "pass",
        "visual": "Matches UI-05. At 568x320 the actions sit side by side and the details remain readable."
      }
    },
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop.log": "42cb16b9023dc1ab0c6b3e7f4c9617454d26eef37f7c8ba2f98d98981a736a2e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone.log": "d695f9e735d4ada7d43d0ed1d41d77ea6c9b3aa3d0d126d7599113def65b9b8a",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-impact.png": "41bbcb96bae3dbf5cc66d191f8b38d467fe3a879fee03a04631b639aebd9cb48",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-impact.png": "e16028bfebea3194bd31844814bc1728de4b059af35057aabaebb0a471abb23e"
    }
  },
  {
    "id": "service",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "f8222d0b6e1141f1553ea684264533dd4139c3fb8111583fb87ff5ee5336b054",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Preflight counted dirty files per worktree, included a lone dirty worktree from a multi-branch repository, and reported unreadable entries as unknown.",
    "evidence": [
      "apps/backend/internal/task/service/archive_preflight_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/archive_preflight_test.go": "d2a688da7065476372d647b085d7200b981b431c13e737e6ce2d9a14499fe51a"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "route",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "f8222d0b6e1141f1553ea684264533dd4139c3fb8111583fb87ff5ee5336b054",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "The authorized preflight returned no-store counts without paths; unauthorized or unknown-task requests were hidden.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_archive_preflight_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_archive_preflight_test.go": "02766b7e44c60ffa53ad43ba5981988a49ef90353d6a8b1e5944ddd645da0757"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "non-blocking",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "f8222d0b6e1141f1553ea684264533dd4139c3fb8111583fb87ff5ee5336b054",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Pending, failed, empty, late, and task-changed preflight responses did not block Archive or retain stale detail.",
    "evidence": [
      "apps/web/hooks/use-archive-preflight.test.ts",
      "apps/web/components/task/task-archive-impact.test.tsx"
    ],
    "sha256": {
      "apps/web/hooks/use-archive-preflight.test.ts": "0810e1b75c4d69f9bd505fc60424160d00118766e473e359b60d99549a6fa898",
      "apps/web/components/task/task-archive-impact.test.tsx": "d69b9acfb8baebd850aa94337d0f122697005943819072e2f436d47a34540b3d"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "confirmations",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "f8222d0b6e1141f1553ea684264533dd4139c3fb8111583fb87ff5ee5336b054",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Desktop and phone confirmations placed per-worktree impact and blocked-subtask details above the cascade choice; 568x320 kept both actions visible while details scrolled.",
    "evidence": [
      "apps/web/e2e/tests/task/archive-impact.spec.ts",
      "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts",
      "apps/web/components/task/task-archive-confirmation.test.tsx"
    ],
    "sha256": {
      "apps/web/e2e/tests/task/archive-impact.spec.ts": "20f38272c90121e12a0a9b782454b6d47a91463a904ddb01341fbb4508f89ed7",
      "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts": "5dde779ab0de25e278f7beb0c81f807a778b874f69cd0de5c96fa3fd8afc5e10",
      "apps/web/components/task/task-archive-confirmation.test.tsx": "1127a28742d86572ae7b6b0e7048750dd0e7d0b26bde3216aafa209efb90f9c2",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png": "41bbcb96bae3dbf5cc66d191f8b38d467fe3a879fee03a04631b639aebd9cb48",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-archive-impact-phone-archive-sheet-shows-repository-impact-and-blocked-subtasks--phone-archive-impact.png": "e16028bfebea3194bd31844814bc1728de4b059af35057aabaebb0a471abb23e"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence.",
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact details and the blocked-subtask note appear before the cascade choice.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps the counts, unknown state, checkbox, and actions readable in UI-04 order."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-archive-impact-phone-archive-sheet-shows-repository-impact-and-blocked-subtasks--phone-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same details appear before the cascade choice and primary action.",
        "visual_verdict": "pass",
        "visual": "Portrait matches UI-05; short landscape scrolls the details while keeping Cancel and Archive visible."
      }
    }
  },
  {
    "id": "service",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a57d5ace74133f52a48e2ad89461ca3217a99092f70cdb56d28c27298d4877ca",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Preflight counted dirty files per worktree, included a lone dirty worktree from a multi-branch repository, and reported unreadable entries as unknown.",
    "evidence": [
      "apps/backend/internal/task/service/archive_preflight_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/service/archive_preflight_test.go": "d2a688da7065476372d647b085d7200b981b431c13e737e6ce2d9a14499fe51a"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "route",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a57d5ace74133f52a48e2ad89461ca3217a99092f70cdb56d28c27298d4877ca",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "The authorized preflight returned no-store counts without paths; unauthorized or unknown-task requests were hidden.",
    "evidence": [
      "apps/backend/internal/task/handlers/task_archive_preflight_test.go"
    ],
    "sha256": {
      "apps/backend/internal/task/handlers/task_archive_preflight_test.go": "02766b7e44c60ffa53ad43ba5981988a49ef90353d6a8b1e5944ddd645da0757"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "non-blocking",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a57d5ace74133f52a48e2ad89461ca3217a99092f70cdb56d28c27298d4877ca",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Pending, failed, empty, late, and task-changed preflight responses did not block Archive or retain stale detail.",
    "evidence": [
      "apps/web/hooks/use-archive-preflight.test.ts",
      "apps/web/components/task/task-archive-impact.test.tsx"
    ],
    "sha256": {
      "apps/web/hooks/use-archive-preflight.test.ts": "0810e1b75c4d69f9bd505fc60424160d00118766e473e359b60d99549a6fa898",
      "apps/web/components/task/task-archive-impact.test.tsx": "d69b9acfb8baebd850aa94337d0f122697005943819072e2f436d47a34540b3d"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "confirmations",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a57d5ace74133f52a48e2ad89461ca3217a99092f70cdb56d28c27298d4877ca",
    "command": "go -C apps/backend test -trimpath ./internal/task/service -run 'ArchivePreflight' -count=1; go -C apps/backend test -trimpath ./internal/task/handlers -run 'HTTPArchivePreflight' -count=1; pnpm --dir apps/web test -- hooks/use-archive-preflight.test.ts components/task/task-archive-impact.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/archive-impact.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-archive-impact.spec.ts",
    "observed": "Desktop and phone confirmations placed per-worktree impact and blocked-subtask details above the cascade choice; 568x320 kept both actions visible while details scrolled.",
    "evidence": [
      "apps/web/e2e/tests/task/archive-impact.spec.ts",
      "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts",
      "apps/web/components/task/task-archive-confirmation.test.tsx"
    ],
    "sha256": {
      "apps/web/e2e/tests/task/archive-impact.spec.ts": "20f38272c90121e12a0a9b782454b6d47a91463a904ddb01341fbb4508f89ed7",
      "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts": "5dde779ab0de25e278f7beb0c81f807a778b874f69cd0de5c96fa3fd8afc5e10",
      "apps/web/components/task/task-archive-confirmation.test.tsx": "1127a28742d86572ae7b6b0e7048750dd0e7d0b26bde3216aafa209efb90f9c2",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png": "41bbcb96bae3dbf5cc66d191f8b38d467fe3a879fee03a04631b639aebd9cb48",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-archive-impact-phone-archive-sheet-shows-repository-impact-and-blocked-subtasks--phone-archive-impact.png": "e16028bfebea3194bd31844814bc1728de4b059af35057aabaebb0a471abb23e"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed.",
    "review": {
      "desktop/archive-dialog": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/archive-impact-desktop-archive-confirmation-shows-repository-impact-and-blocked-subtasks--desktop-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact details and the blocked-subtask note appear before the cascade choice.",
        "visual_verdict": "pass",
        "visual": "The dialog keeps the counts, unknown state, checkbox, and actions readable in UI-04 order."
      },
      "phone/archive-sheet": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-archive-impact-phone-archive-sheet-shows-repository-impact-and-blocked-subtasks--phone-archive-impact.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same details appear before the cascade choice and primary action.",
        "visual_verdict": "pass",
        "visual": "Portrait matches UI-05; short landscape scrolls the details while keeping Cancel and Archive visible."
      }
    }
  }
]
```
