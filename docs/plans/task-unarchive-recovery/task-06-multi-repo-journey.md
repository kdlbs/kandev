---
id: "06-multi-repo-journey"
specification_version: 1
title: "Prove archive and restore across repositories, and update the docs"
status: done
wave: 4
depends_on:
  - "01-reliable-unarchive"
  - "02-branch-recovery"
  - "03-unarchive-feedback"
  - "04-unarchive-in-menus"
  - "05-archive-impact"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-UNARCHIVE-001
  - REQ-TASKS-UNARCHIVE-002
  - REQ-TASKS-UNARCHIVE-003
acceptance_criteria:
  - AC-TASKS-UNARCHIVE-001.1
  - AC-TASKS-UNARCHIVE-001.6
  - AC-TASKS-UNARCHIVE-002.5
  - AC-TASKS-UNARCHIVE-002.6
  - AC-TASKS-UNARCHIVE-003.1
  - AC-TASKS-UNARCHIVE-003.2
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
---

# Task 06: Prove archive and restore across repositories, and update the docs

## Summary

One desktop and one phone journey archive a multi-repository task, restore it at once, and resume its work. The public guide describes the new behavior.

## In scope

- The integrated journeys.
- The archive section of `docs/public/tasks-and-workflows.md`.

## Out of scope

- New product behavior.

## Acceptance

- The resumed session has the earlier commit in each repository.
- The guide no longer tells users to retry by hand as the first step.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/pr-docs.cjs",
    ".github/scripts/pr-docs.test.cjs",
    "apps/backend/internal/task/service/handoff_cascade.go",
    "apps/backend/internal/task/service/handoff_service.go",
    "apps/backend/internal/task/service/handoff_cascade_test.go",
    "apps/backend/internal/task/service/handoff_unarchive_test.go",
    "apps/backend/internal/task/service/handoff_unarchive_wait_test.go",
    "apps/backend/internal/task/service/resource_cleanup_jobs_test.go",
    "apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_http_unarchive.go",
    "apps/backend/internal/task/handlers/errors.go",
    "apps/backend/internal/task/handlers/external_management_tasks.go",
    "apps/backend/internal/task/handlers/task_http_unarchive_workspace_test.go",
    "apps/backend/internal/task/handlers/external_management_resources_test.go",
    "apps/backend/internal/worktree/manager_git.go",
    "apps/backend/internal/worktree/manager_cleanup_dirty.go",
    "apps/backend/internal/worktree/manager_cleanup_dirty_test.go",
    "apps/backend/internal/worktree/manager_cleanup_recovery_test.go",
    "apps/backend/internal/worktree/manager_recreate_recovery_test.go",
    "apps/backend/internal/worktree/branch_cleanup_interruption_test.go",
    "apps/backend/internal/task/service/service_branch_recovery.go",
    "apps/backend/internal/task/service/service_branch_recovery_test.go",
    "apps/backend/internal/orchestrator/session_branch_recovery.go",
    "apps/backend/internal/orchestrator/session_branch_recovery_test.go",
    "apps/web/hooks/use-unarchive-task.ts",
    ".changelog/pr-6609.json",
    "apps/web/components/confirmation/mobile-confirmation-content.tsx",
    "apps/web/hooks/use-unarchive-task.test.tsx",
    "apps/web/lib/tasks/unarchive-feedback.ts",
    "apps/web/lib/tasks/unarchive-feedback.test.ts",
    "apps/web/lib/api/domains/kanban-api.ts",
    "apps/web/lib/api/domains/task-archive-preflight-api.ts",
    "apps/web/components/task/task-unarchive-button.tsx",
    "apps/web/components/task/task-unarchive-button.test.tsx",
    "apps/web/app/tasks/tasks-page-desktop-client.tsx",
    "apps/web/e2e/tests/task/unarchive-detail-topbar.spec.ts",
    "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/tasks.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/fr/tasks.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ja/tasks.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ko/tasks.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pseudo/tasks.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pt-pt/tasks.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-cn/tasks.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/tasks.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/tasks.json",
    "apps/web/lib/kanban/task-actions-menu-entries.ts",
    "apps/web/lib/kanban/task-actions-menu-entries.test.ts",
    "apps/web/hooks/use-task-actions-menu.ts",
    "apps/web/components/kanban-card-menu-items.tsx",
    "apps/web/components/task/task-switcher-row.tsx",
    "apps/web/components/task/task-switcher.tsx",
    "apps/web/components/task/task-switcher-context-menu.tsx",
    "apps/web/components/task/task-switcher-context-menu-items.tsx",
    "apps/web/components/task/task-switcher-action-items.tsx",
    "apps/web/components/task/task-switcher-action-items.test.tsx",
    "apps/web/components/task/task-top-bar-actions-menu.tsx",
    "apps/web/components/task/task-top-bar.tsx",
    "apps/web/components/task/task-session-sidebar.tsx",
    "apps/web/components/task/task-page-content.tsx",
    "apps/web/components/task/task-page-content.test.tsx",
    "apps/web/lib/tasks/task-unarchived-events.ts",
    "apps/web/hooks/domains/task/use-task-details-unarchive-refresh.ts",
    "apps/web/components/task/mobile/mobile-task-list.tsx",
    "apps/web/components/task/mobile/session-task-switcher-sheet-props.ts",
    "apps/web/components/task/mobile/session-task-switcher-sheet-hooks.ts",
    "apps/web/components/task/mobile/mobile-task-switcher-surface-content.tsx",
    "apps/web/app/tasks/mobile-tasks-page-client.tsx",
    "apps/web/e2e/tests/task/unarchive-menus.spec.ts",
    "apps/web/e2e/tests/task/mobile-unarchive-menus.spec.ts",
    "apps/backend/internal/task/service/archive_preflight.go",
    "apps/backend/internal/task/service/archive_preflight_test.go",
    "apps/backend/internal/task/service/handoff_workspace_orphan.go",
    "apps/backend/internal/task/service/service_tasks.go",
    "apps/backend/internal/task/handlers/task_archive_preflight.go",
    "apps/backend/internal/task/handlers/task_archive_preflight_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/web/hooks/use-archive-preflight.ts",
    "apps/web/hooks/use-archive-preflight.test.ts",
    "apps/web/components/task/task-archive-impact.tsx",
    "apps/web/components/task/task-archive-impact.test.tsx",
    "apps/web/components/task/task-archive-confirmation.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.tsx",
    "apps/web/e2e/tests/task/archive-impact.spec.ts",
    "apps/web/e2e/tests/task/mobile-archive-impact.spec.ts",
    "apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts",
    "apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts",
    "apps/web/e2e/helpers/unarchive-multi-repo-scenario.ts",
    "docs/public/tasks-and-workflows.md",
    "apps/web/lib/api/domains/task-unarchive-api.ts",
    "apps/web/app/tasks/tasks-list-view.tsx",
    "apps/web/app/tasks/tasks-page-content.tsx",
    "apps/web/components/toast-provider.tsx",
    "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/backend/internal/worktree/store.go",
    "apps/backend/internal/worktree/store_test.go",
    "apps/backend/internal/worktree/manager.go",
    "apps/backend/internal/worktree/manager_state.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/worktree/manager_lifecycle.go",
    "apps/backend/internal/worktree/recovered_branch_checkout_test.go",
    "apps/web/components/task/mobile/session-task-switcher-sheet.tsx",
    "apps/web/components/task/task-session-sidebar-switcher-props.ts",
    "apps/web/components/task/task-switcher-context-remove-group.tsx",
    "apps/web/components/task/task-switcher-types.ts",
    "docs/specs/tasks/README.md",
    "docs/specs/ui/requirements/sidebar-archived-filter.md",
    "apps/web/components/task-preview-panel.test.tsx",
    "apps/web/components/task/chat/pr-archive-banners.test.tsx",
    "apps/web/components/task/task-archive-confirm-dialog.test.tsx",
    "apps/web/components/task/task-archive-confirmation.test.tsx",
    "apps/web/components/task/task-management-surface.test.tsx"
  ],
  "scenarios": [
    {
      "id": "integrated",
      "ac": [
        "AC-TASKS-UNARCHIVE-001.6",
        "AC-TASKS-UNARCHIVE-002.5",
        "AC-TASKS-UNARCHIVE-002.6",
        "AC-TASKS-UNARCHIVE-003.1",
        "AC-TASKS-UNARCHIVE-003.2"
      ],
      "owner": "06-multi-repo-journey",
      "setup": "a parent with two repositories, a commit on each task branch, and one subtask",
      "action": "archive with subtasks; on desktop wait for cleanup to finish and then unarchive; on a phone unarchive at once, without waiting for or asserting a cleanup state; then resume the session",
      "expected": "in both runs, whatever the cleanup timing, both tasks are active, the response has one named recovery result for each repository, the toast counts one subtask, and each worktree is on its branch with its commit",
      "check": "unarchive-multi-repo.spec.ts and mobile-unarchive-multi-repo.spec.ts",
      "surfaces": [
        "desktop/tasks",
        "desktop/session",
        "phone/tasks",
        "phone/session"
      ],
      "cadence": "integrated"
    },
    {
      "id": "docs",
      "ac": ["AC-TASKS-UNARCHIVE-001.1", "AC-TASKS-UNARCHIVE-003.1"],
      "owner": "06-multi-repo-journey",
      "setup": "the updated guide",
      "action": "read the Archive, unarchive, and delete section",
      "expected": "it covers the wait, the new menu entries, the archive details, and recovery for each branch",
      "check": "inspection and list-docs.py validate",
      "surfaces": []
    }
  ]
}
```

## Verification

- integrated (AC-TASKS-UNARCHIVE-001.6, AC-TASKS-UNARCHIVE-002.5, AC-TASKS-UNARCHIVE-002.6, AC-TASKS-UNARCHIVE-003.1, AC-TASKS-UNARCHIVE-003.2): a parent with two repositories, a commit on each task branch, and one subtask; archive with subtasks; on desktop wait for cleanup to finish and then unarchive; on a phone unarchive at once, without waiting for or asserting a cleanup state; then resume the session; expect in both runs, whatever the cleanup timing, both tasks are active, the response has one named recovery result for each repository, the toast counts one subtask, and each worktree is on its branch with its commit. Check: unarchive-multi-repo.spec.ts and mobile-unarchive-multi-repo.spec.ts.
- docs (AC-TASKS-UNARCHIVE-001.1, AC-TASKS-UNARCHIVE-003.1): the updated guide; read the Archive, unarchive, and delete section; expect it covers the wait, the new menu entries, the archive details, and recovery for each branch. Check: inspection and list-docs.py validate.
- Physical-device validation was unavailable for this simulator-only run; it remains a gate before closing the issue.

```bash
(cd apps && pnpm install --frozen-lockfile)
python3 scripts/list-docs.py validate
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
make build-backend build-web-e2e
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/task/unarchive-multi-repo.spec.ts tests/task/archive-resume.spec.ts tests/task/task-list-archive-navigation.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/task/mobile-unarchive-multi-repo.spec.ts tests/task/mobile-archive-resume.spec.ts tests/task/mobile-task-list-archive-navigation.spec.ts)
```

## Files likely touched

- `apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts`
- `apps/backend/internal/task/handlers/task_http_unarchive.go`
- `apps/backend/internal/task/service/resource_cleanup_archive_reclaim_test.go`
- `apps/backend/internal/task/service/handoff_unarchive_wait_test.go`
- `apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts`
- `docs/public/tasks-and-workflows.md`

## Dependencies

`01-reliable-unarchive`, `02-branch-recovery`, `03-unarchive-feedback`, `04-unarchive-in-menus`, `05-archive-impact`.

## Risks

- "At once" can miss the running cleanup in a browser test. Order 01 proves the wait with a barrier; this journey proves the result.

## Parallelism

`sequential`

## Inputs

- Design: [task-unarchive.md](../../specs/tasks/system-design/task-unarchive.md).
- `e2e/tests/git/local-base-operations.spec.ts`: multi-repository task setup.
- `e2e/tests/task/archive-resume.spec.ts` and `mobile-archive-resume.spec.ts`: resume assertions.
- `docs/public/tasks-and-workflows.md`: "Archive, unarchive, and delete" and its worktree recovery details.

## Resume

```json
{
  "progress": "The desktop and phone multi-repository journeys and the public documentation scenario pass on the final implementation inputs.",
  "files": "The browser journey covers cleanup timing, two named repository branches, task/subtask state, toast count, and resumed commits; the public guide covers restore behavior.",
  "evidence": ".kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log, .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log, and .kandev-artifacts/runs/delivery-6609-20270102/recheck/public-doc-inspection.txt",
  "remaining": "Physical-device validation is unavailable and remains the documented issue-closure gate; independent reviewer recheck and PR Delivery checks remain.",
  "next": "Keep the gate visible while Delivery obtains reviewer recheck, resolves PR feedback, and completes CI."
}
```

## Results

```json
[
  {
    "id": "integrated",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "2170453bb0b76a2fd03ebbf071bfff16041d5aa2e7d78a0f8cf387fb7ef3a9c0",
    "command": "managed Chromium and mobile-chrome multi-repository archive, unarchive, and resume E2E specs",
    "observed": "Desktop passed after waiting for cleanup. Phone passed with unarchive immediately after the archive response and no cleanup-state assertion. Both responses returned one named recovery result per repository; both tasks appeared active, the toast counted one subtask, and each resumed worktree retained its branch and commit.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-order06.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-order06.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result.png",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks.png",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session.png",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result.png",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks.png",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-order06.log": "0713b01e2583ccdaea3f4000d911e20c63ba6c6bc8652c7c511c4936ae308c3f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-order06.log": "8575eb46e2909814cc394fdd76dbefd684061c20f1a26da50aa945cb9f008560",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result.png": "1d772819b7bf605f4572dbda598c36c5d1a73cbcf7eb546920cfa506cf349e0e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks.png": "b45b41b3b6e3bbced789bfb81761276f12d030777ce41720e9a246d80f887c80",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session.png": "6b0b865bf6b98fa59c8940717ff5587f8915df3c883ec4ebe465de3f0cbac6a5",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result.png": "4d48ca08f69fe8fe32fb639a44daf40cc405a78b8953cd8b2037f61d2490ac15",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks.png": "b58ce8c992959690dcbe3c567bef5f76b54b55166590ee1c3a7ed4226bbe01a4",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session.png": "c62b80f6e2c0569f30e24e48bfef2e51666ab01b66498bc731c167750039db2e"
    },
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "verdict": "pass",
    "review": {
      "desktop/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The title and restore sentence match the success structure in UI-01 and fit inside the desktop toast."
      },
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and its restored child are visible together in the task list.",
        "visual_verdict": "pass",
        "visual": "Both rows, their states, and their hierarchy are readable with no clipping or obstructed action."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation is open, and Changes shows one commit under each repository.",
        "visual_verdict": "pass",
        "visual": "Chat and the two repository change groups remain distinct and fit within the desktop workbench."
      },
      "phone/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The toast title, sentence, and close control fit the phone viewport and match the UI-01 success structure."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and nested child appear in one list view.",
        "visual_verdict": "pass",
        "visual": "Both rows and the child relationship are visible without overflow. The deliberately long test title truncates at the phone row width while leaving its distinguishing prefix and row actions visible."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation and composer are visible in the phone session.",
        "visual_verdict": "pass",
        "visual": "The conversation and touch controls fit the viewport, with no overflow or obstruction."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "2170453bb0b76a2fd03ebbf071bfff16041d5aa2e7d78a0f8cf387fb7ef3a9c0",
    "command": "inspect the Archive, unarchive, and delete guide section; python3 scripts/list-docs.py validate",
    "observed": "The guide explains the bounded cleanup wait before retry, the unarchive entry points, restore feedback, and recovery of each recorded branch. The documentation validator passed with 554 decisions and 2,629 specifications.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06.log": "bca20080dd088379170f271af688ef9ee72aadaf19fc6dd4fa16ce522322e0ae"
    },
    "verdict": "pass"
  },
  {
    "id": "integrated",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "8c7104beeae7e85889d158baa44f221dedbc292453108e6615d7ba9b216262f9",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Desktop waited for cleanup and phone unarchived immediately after the archive response. Both runs restored the parent and child, showed one named recovery result per repository and one restored subtask, then resumed each worktree on its original branch and commit.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks-final.png": "8af2e9bcc6ec74fb6fd1df89629b4873a61371f03b0f96fe1922937dfe04b0a7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result-final.png": "1d772819b7bf605f4572dbda598c36c5d1a73cbcf7eb546920cfa506cf349e0e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session-final.png": "fac12e9e02e73401d8cf4642998bd6b9287c7ceb5a577130f9c3c14712fdf1bb",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks-final.png": "8112919c150cc7d98af359504bcc11097915e2ea5b9cc08a96e512b6d53ffbdf",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result-final.png": "4d48ca08f69fe8fe32fb639a44daf40cc405a78b8953cd8b2037f61d2490ac15",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session-final.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed.",
    "review": {
      "desktop/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The title and restore sentence match the success structure in UI-01 and fit inside the desktop toast."
      },
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and its restored child are visible together in the task list.",
        "visual_verdict": "pass",
        "visual": "Both rows, their states, and their hierarchy are readable with no clipping or obstructed action."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation is open and each repository’s branch and commit were verified by the test.",
        "visual_verdict": "pass",
        "visual": "The chat and two repository change groups remain distinct and fit within the desktop workbench."
      },
      "phone/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The toast title, sentence, and close control fit the phone viewport and match the UI-01 success structure."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and nested child appear in one list view.",
        "visual_verdict": "pass",
        "visual": "Both rows and the child relationship are visible without overflow. The deliberately long test title truncates at the phone row width while leaving its distinguishing prefix and row actions visible."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation and composer are visible in the phone session.",
        "visual_verdict": "pass",
        "visual": "The conversation and touch controls fit the viewport, with no overflow or obstruction."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "8c7104beeae7e85889d158baa44f221dedbc292453108e6615d7ba9b216262f9",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The public guide documents cleanup waiting, archived-task menu actions, archive impact details, and per-branch recovery; repository documentation validation passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06-refresh.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/docs/public/tasks-and-workflows.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06-refresh.log": "bca20080dd088379170f271af688ef9ee72aadaf19fc6dd4fa16ce522322e0ae",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/docs/public/tasks-and-workflows.md": "521f54635d0400ae133f04a35012f0ac4d8bfbe06a7bb079fc2191318d741091"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "integrated",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d231355dc8537aae1f4f19c4288b41e5d4da1c8a5b0a823bd30385d5b48de8b",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Desktop waited for cleanup and phone unarchived immediately after the archive response. Both runs restored the parent and child, showed one named recovery result per repository and one restored subtask, then resumed each worktree on its original branch and commit.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks-final.png": "8af2e9bcc6ec74fb6fd1df89629b4873a61371f03b0f96fe1922937dfe04b0a7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result-final.png": "1d772819b7bf605f4572dbda598c36c5d1a73cbcf7eb546920cfa506cf349e0e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session-final.png": "fac12e9e02e73401d8cf4642998bd6b9287c7ceb5a577130f9c3c14712fdf1bb",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks-final.png": "8112919c150cc7d98af359504bcc11097915e2ea5b9cc08a96e512b6d53ffbdf",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result-final.png": "4d48ca08f69fe8fe32fb639a44daf40cc405a78b8953cd8b2037f61d2490ac15",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session-final.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed.",
    "review": {
      "desktop/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-result-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The title and restore sentence match the success structure in UI-01 and fit inside the desktop toast."
      },
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-active-tasks-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and its restored child are visible together in the task list.",
        "visual_verdict": "pass",
        "visual": "Both rows, their states, and their hierarchy are readable with no clipping or obstructed action."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-desktop-resumed-session-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation is open and each repository’s branch and commit were verified by the test.",
        "visual_verdict": "pass",
        "visual": "The chat and two repository change groups remain distinct and fit within the desktop workbench."
      },
      "phone/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-result-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The success title counts the restored subtask in one toast and needs no follow-up choice.",
        "visual_verdict": "pass",
        "visual": "The toast title, sentence, and close control fit the phone viewport and match the UI-01 success structure."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-active-tasks-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active parent and nested child appear in one list view.",
        "visual_verdict": "pass",
        "visual": "Both rows and the child relationship are visible without overflow. The deliberately long test title truncates at the phone row width while leaving its distinguishing prefix and row actions visible."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/multi-repo-phone-resumed-session-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The resumed conversation and composer are visible in the phone session.",
        "visual_verdict": "pass",
        "visual": "The conversation and touch controls fit the viewport, with no overflow or obstruction."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "5d231355dc8537aae1f4f19c4288b41e5d4da1c8a5b0a823bd30385d5b48de8b",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The public guide documents cleanup waiting, archived-task menu actions, archive impact details, and per-branch recovery; repository documentation validation passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06-refresh.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/docs/public/tasks-and-workflows.md"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/docs-validation-order06-refresh.log": "bca20080dd088379170f271af688ef9ee72aadaf19fc6dd4fa16ce522322e0ae",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/docs/public/tasks-and-workflows.md": "521f54635d0400ae133f04a35012f0ac4d8bfbe06a7bb079fc2191318d741091"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current contributor inputs and linked design; all assertions passed."
  },
  {
    "id": "integrated",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "9c8427d576777b1c8af4fdb9fe8770c368746662e2ff9abf28da0cb777115121",
    "command": "Review checks; see the hashed logs.",
    "observed": "Both layouts restored parent and child and resumed each repository on its branch and commit. A separate probe passed two archive cycles with three unpushed branches.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-cycles.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "review": {
      "desktop/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "One toast counts the restored subtask.",
        "visual_verdict": "pass",
        "visual": "Title and sentence match UI-01 and fit the toast."
      },
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and child are listed without another step.",
        "visual_verdict": "pass",
        "visual": "Rows are legible with no clipping."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes ready for a new message.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the viewport."
      },
      "phone/result": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-result.png",
        "simplicity_verdict": "pass",
        "simplicity": "One toast counts the restored subtask.",
        "visual_verdict": "pass",
        "visual": "Title and sentence match UI-01 and fit the toast."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and child are listed without another step.",
        "visual_verdict": "pass",
        "visual": "Rows are legible with no clipping."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes ready for a new message.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the viewport."
      }
    },
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop.log": "42cb16b9023dc1ab0c6b3e7f4c9617454d26eef37f7c8ba2f98d98981a736a2e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone.log": "d695f9e735d4ada7d43d0ed1d41d77ea6c9b3aa3d0d126d7599113def65b9b8a",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-probe-cycles.log": "27ec6c5bd8d2697557e07a9e6fb3606275389c016313a7d3fed311ed2b25b77c",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-result.png": "1d772819b7bf605f4572dbda598c36c5d1a73cbcf7eb546920cfa506cf349e0e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-tasks.png": "10edff607e663a96eef56a2edcffe37ee84d44c8329381c80de2c5f7a9cd7a04",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-session.png": "740455b7db55b9192089f8ae68906ee6a1078c04d0b030c54cfab9b9be3ffa02",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-result.png": "4d48ca08f69fe8fe32fb639a44daf40cc405a78b8953cd8b2037f61d2490ac15",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-tasks.png": "5a768217f2b394b98050cf10f980dc715b251ff4d582216ad2ed26ca68b2b919",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-session.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    }
  },
  {
    "id": "docs",
    "attempt": 4,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "9c8427d576777b1c8af4fdb9fe8770c368746662e2ff9abf28da0cb777115121",
    "command": "Review checks; see the hashed logs.",
    "observed": "Documentation validation passed and the guide needed no change.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-docs.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-docs.log": "bca20080dd088379170f271af688ef9ee72aadaf19fc6dd4fa16ce522322e0ae"
    }
  },
  {
    "id": "integrated",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "1acc6fdfd9c7cbd7ecbb3ccab8d6cc16a1d2b12d63bc38ae036bf763b800587f",
    "command": "pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-multi-repo.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-multi-repo.spec.ts; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all",
    "observed": "Desktop waited for cleanup and phone unarchived as soon as the response was available; both restored all tasks, branches, and commits, then resumed each repository.",
    "evidence": [
      "apps/web/e2e/helpers/unarchive-multi-repo-scenario.ts",
      "apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts",
      "apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts"
    ],
    "sha256": {
      "apps/web/e2e/helpers/unarchive-multi-repo-scenario.ts": "f956d1390006d23925970b558de3b6c3284aaf8af252080747e561d0b80e8eb6",
      "apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts": "21437692770938b6c809d9a680e95d7a9fac0740cd8d26904a7ee72f5ce0ca7b",
      "apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts": "65753230e9de929889e46a8c57e6a383592f6f12b1f3c31896c0913403f49b65",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "6f403e6055ff96c652f1a8ce35565fb3b0abf70a3be23834f0be2fd5d689e72e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "9cc77482edfb0d35b0740d3d4991b5651e97c0040c5d9d33017a69d353717e9b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "e6318c08e8f3c7b424c11d0d3d4fe3f3bde6e16d49cfb5779c5c9ecaefd1910f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence.",
    "review": {
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available without another step.",
        "visual_verdict": "pass",
        "visual": "All task rows fit the desktop view."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the desktop view."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available in the phone list.",
        "visual_verdict": "pass",
        "visual": "Rows remain legible on the phone viewport."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the phone viewport."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 5,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "1acc6fdfd9c7cbd7ecbb3ccab8d6cc16a1d2b12d63bc38ae036bf763b800587f",
    "command": "pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-multi-repo.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-multi-repo.spec.ts; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all",
    "observed": "Public task guidance and specification validation passed on the committed package.",
    "evidence": [
      "docs/public/tasks-and-workflows.md",
      "scripts/list-docs.py",
      "scripts/lint-spec-files.py"
    ],
    "sha256": {
      "docs/public/tasks-and-workflows.md": "66e4e280bbab3e83c0906ed2f22acbc95fb4a6062a8f2b8850f26f8a0610e378",
      "scripts/list-docs.py": "fb2088c2bac80ada31e2a1445b8304fb59ecb2e547abd2b578ffb05069aa495a",
      "scripts/lint-spec-files.py": "d5b49236a19f3a5d28c8023d07d4c77bade57fe7e91c438166adc52a6bb0d609"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "integrated",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "1cc0b7069d3cf62d858e0d2329176225dd7c9c612667303ea1f310ed3be8cd1d",
    "command": "pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-multi-repo.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-multi-repo.spec.ts; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all",
    "observed": "Desktop waited for cleanup and phone unarchived as soon as the response was available; both restored all tasks, branches, and commits, then resumed each repository.",
    "evidence": [
      "apps/web/e2e/helpers/unarchive-multi-repo-scenario.ts",
      "apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts",
      "apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts"
    ],
    "sha256": {
      "apps/web/e2e/helpers/unarchive-multi-repo-scenario.ts": "f956d1390006d23925970b558de3b6c3284aaf8af252080747e561d0b80e8eb6",
      "apps/web/e2e/tests/task/unarchive-multi-repo.spec.ts": "21437692770938b6c809d9a680e95d7a9fac0740cd8d26904a7ee72f5ce0ca7b",
      "apps/web/e2e/tests/task/mobile-unarchive-multi-repo.spec.ts": "65753230e9de929889e46a8c57e6a383592f6f12b1f3c31896c0913403f49b65",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "6f403e6055ff96c652f1a8ce35565fb3b0abf70a3be23834f0be2fd5d689e72e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "9cc77482edfb0d35b0740d3d4991b5651e97c0040c5d9d33017a69d353717e9b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "e6318c08e8f3c7b424c11d0d3d4fe3f3bde6e16d49cfb5779c5c9ecaefd1910f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed.",
    "review": {
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available without another step.",
        "visual_verdict": "pass",
        "visual": "All task rows fit the desktop view."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the desktop view."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available in the phone list.",
        "visual_verdict": "pass",
        "visual": "Rows remain legible on the phone viewport."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the phone viewport."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "1cc0b7069d3cf62d858e0d2329176225dd7c9c612667303ea1f310ed3be8cd1d",
    "command": "pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-multi-repo.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-multi-repo.spec.ts; python3 scripts/list-docs.py validate; python3 scripts/lint-spec-files.py --all",
    "observed": "Public task guidance and specification validation passed on the committed package.",
    "evidence": [
      "docs/public/tasks-and-workflows.md",
      "scripts/list-docs.py",
      "scripts/lint-spec-files.py"
    ],
    "sha256": {
      "docs/public/tasks-and-workflows.md": "66e4e280bbab3e83c0906ed2f22acbc95fb4a6062a8f2b8850f26f8a0610e378",
      "scripts/list-docs.py": "fb2088c2bac80ada31e2a1445b8304fb59ecb2e547abd2b578ffb05069aa495a",
      "scripts/lint-spec-files.py": "d5b49236a19f3a5d28c8023d07d4c77bade57fe7e91c438166adc52a6bb0d609"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "integrated",
    "attempt": 7,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "985fe1758f768ab377128feec3d3ed5413cc499c304937fc2a138ea0f9f400ae",
    "observed": "Desktop waited for cleanup to finish; phone unarchived immediately without asserting cleanup state. Both browser journeys restored the parent and subtask, returned one named branch result per repository, counted the subtask in the toast, and resumed each worktree on its original branch and commit. Desktop passed 12 tests and phone passed 8; physical-device validation remains an issue-closure gate.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log": "d610b9bc896149b5461af862758dcefb39a8f934bff73f0ae0515c5dc5371eb7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log": "492a9c022c784d089d09c753c9074b927db54f58782117e8ae159bd36b6bc8da",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "6f403e6055ff96c652f1a8ce35565fb3b0abf70a3be23834f0be2fd5d689e72e",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "9cc77482edfb0d35b0740d3d4991b5651e97c0040c5d9d33017a69d353717e9b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png": "e6318c08e8f3c7b424c11d0d3d4fe3f3bde6e16d49cfb5779c5c9ecaefd1910f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png": "3a07be8617b650c60cc1ba7268f32a8fd6c25d723b8c970622f977ccb8bec849"
    },
    "verdict": "pass",
    "resolution": "Reran the integrated desktop and phone journeys after the branch-recovery and menu refresh fixes; screenshots cover the unchanged result and session layouts.",
    "review": {
      "desktop/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available without another step.",
        "visual_verdict": "pass",
        "visual": "All task rows fit the desktop view."
      },
      "desktop/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-multi-repo-desktop-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the desktop view."
      },
      "phone/tasks": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-restored-tasks.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored parent and children are available in the phone list.",
        "visual_verdict": "pass",
        "visual": "Rows remain legible on the phone viewport."
      },
      "phone/session": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-multi-repo-phone-archives-and-restores-a-parent-across-repositories-then-resumes-it--multi-repo-resumed-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The session resumes on the restored branches with their commits.",
        "visual_verdict": "pass",
        "visual": "Conversation and controls fit the phone viewport."
      }
    }
  },
  {
    "id": "docs",
    "attempt": 7,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "985fe1758f768ab377128feec3d3ed5413cc499c304937fc2a138ea0f9f400ae",
    "observed": "The public guide now describes the 20-second cleanup wait, current and archived task menu entries, archive impact details, branch-by-branch recovery, and explicit recovery when a branch is unavailable; documentation and specification validators passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/public-doc-inspection.txt",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.docs-receipts.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.specs-receipts.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/public-doc-inspection.txt": "68b257919d89ef038e963319e01279ff6b98b7bc9601fed6f8a3a552a7b6365a",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.docs-receipts.log": "400d213d79658abc2eb6787db5dd3637cc39029b99b6d18e3e1d7a4dc1e71604",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.specs-receipts.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce"
    },
    "verdict": "pass",
    "command": "python3 scripts/list-docs.py validate",
    "resolution": "Reread and validated the final public guide after the documentation correction."
  }
]
```
