---
id: "03-unarchive-feedback"
specification_version: 1
title: "Share one unarchive action and show the full result"
status: done
wave: 1
depends_on: []
finishes_after: ["01-reliable-unarchive", "02-branch-recovery"]
plan: "plan.md"
requirements:
  - REQ-TASKS-UNARCHIVE-001
  - REQ-TASKS-UNARCHIVE-002
acceptance_criteria:
  - AC-TASKS-UNARCHIVE-001.2
  - AC-TASKS-UNARCHIVE-001.6
  - AC-TASKS-UNARCHIVE-002.1
  - AC-TASKS-UNARCHIVE-002.2
  - AC-TASKS-UNARCHIVE-002.3
  - AC-TASKS-UNARCHIVE-002.4
  - AC-TASKS-UNARCHIVE-002.5
  - AC-TASKS-UNARCHIVE-002.6
  - AC-TASKS-UNARCHIVE-002.7
  - AC-TASKS-UNARCHIVE-002.8
system_design:
  - ../../specs/tasks/system-design/task-unarchive.md
---

# Task 03: Share one unarchive action and show the full result

## Summary

The detail button and the Tasks page use one hook. The toast covers files, branches, repositories, and subtasks.

## In scope

- `useUnarchiveTask` with pending state by task ID.
- Response types, toast builder, error text, and all locales.
- Refresh after success and failure.

## Out of scope

- New menu entries (order 04).
- Undo after archive.

## Acceptance

- Both existing surfaces show the same toast for the same response.
- A failed request refreshes the list or detail state.
- Raw server messages for workspace files are never shown.

## UI mocks

UI-01 shows the result toasts (002.1 to 002.7) and the retry message (001.2). Required: one toast, the title first, and one line per warning kind in the design order. Colors and icons are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-unarchive-task.ts",
    "apps/web/hooks/use-unarchive-task.test.tsx",
    "apps/web/lib/tasks/unarchive-feedback.ts",
    "apps/web/lib/tasks/unarchive-feedback.test.ts",
    "apps/web/lib/api/domains/kanban-api.ts",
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
    "apps/web/app/tasks/tasks-list-view.tsx",
    "apps/web/app/tasks/tasks-page-content.tsx",
    "apps/web/components/toast-provider.tsx",
    "apps/web/lib/api/domains/task-unarchive-api.ts",
    "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts",
    "apps/web/src/locales/pseudo/chat.json"
  ],
  "scenarios": [
    {
      "id": "toast",
      "ac": [
        "AC-TASKS-UNARCHIVE-002.1",
        "AC-TASKS-UNARCHIVE-002.2",
        "AC-TASKS-UNARCHIVE-002.3",
        "AC-TASKS-UNARCHIVE-002.4",
        "AC-TASKS-UNARCHIVE-002.5",
        "AC-TASKS-UNARCHIVE-002.6",
        "AC-TASKS-UNARCHIVE-002.7"
      ],
      "owner": "03-unarchive-feedback",
      "setup": "responses with each branch status, failed files, subtasks, one or two repositories, and five branches",
      "action": "build the toast",
      "expected": "the design order, names only when needed, three branches then a count",
      "check": "extend unarchive-feedback.test.ts",
      "surfaces": []
    },
    {
      "id": "hook",
      "ac": [
        "AC-TASKS-UNARCHIVE-001.2",
        "AC-TASKS-UNARCHIVE-001.6",
        "AC-TASKS-UNARCHIVE-002.8"
      ],
      "owner": "03-unarchive-feedback",
      "setup": "success, already active, 409, 503, and two quick calls",
      "action": "run the hook",
      "expected": "one request, onSettled each time with the right state, mapped error text",
      "check": "use-unarchive-task.test.tsx",
      "surfaces": []
    },
    {
      "id": "detail-toast",
      "ac": ["AC-TASKS-UNARCHIVE-001.6", "AC-TASKS-UNARCHIVE-002.4"],
      "owner": "03-unarchive-feedback",
      "setup": "an archived task whose stored files cannot be restored",
      "action": "select Unarchive in the detail top bar",
      "expected": "the file warning is shown and the archived controls disappear",
      "check": "extend unarchive-storage-recovery.spec.ts and run unarchive-detail-topbar.spec.ts plus mobile-unarchive-detail-toast.spec.ts",
      "surfaces": ["desktop/detail", "phone/detail"]
    }
  ]
}
```

## Verification

- toast (AC-TASKS-UNARCHIVE-002.1, AC-TASKS-UNARCHIVE-002.2, AC-TASKS-UNARCHIVE-002.3, AC-TASKS-UNARCHIVE-002.4, AC-TASKS-UNARCHIVE-002.5, AC-TASKS-UNARCHIVE-002.6, AC-TASKS-UNARCHIVE-002.7): responses with each branch status, failed files, subtasks, one or two repositories, and five branches; build the toast; expect the design order, names only when needed, three branches then a count. Check: extend unarchive-feedback.test.ts.
- hook (AC-TASKS-UNARCHIVE-001.2, AC-TASKS-UNARCHIVE-001.6, AC-TASKS-UNARCHIVE-002.8): success, already active, 409, 503, and two quick calls; run the hook; expect one request, onSettled each time with the right state, mapped cleanup-retry and restore-failure text. Check: use-unarchive-task.test.tsx.
- detail-toast (AC-TASKS-UNARCHIVE-001.6, AC-TASKS-UNARCHIVE-002.4): an archived task whose stored files cannot be restored; select Unarchive in the detail top bar; expect the file warning is shown and the archived controls disappear. Check: extend unarchive-storage-recovery.spec.ts and run unarchive-detail-topbar.spec.ts plus mobile-unarchive-detail-toast.spec.ts.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CHOKIDAR_USEPOLLING=true pnpm test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run i18n:pseudo && pnpm run i18n:check)
for name in $(env | sed -n 's/^\(KANDEV_[A-Z0-9_]*\)=.*/\1/p'); do unset "$name"; done
make build-backend build-web-e2e
(cd apps/web && pnpm e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts tests/task/unarchive-detail-topbar.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts)
```

## Files likely touched

- `apps/web/hooks/use-unarchive-task.ts`
- `apps/web/hooks/use-unarchive-task.test.tsx`
- `apps/web/lib/tasks/unarchive-feedback.ts`
- `apps/web/lib/tasks/unarchive-feedback.test.ts`
- `apps/web/lib/api/domains/kanban-api.ts`
- `apps/web/lib/api/domains/task-unarchive-api.ts`
- `apps/web/components/task/task-unarchive-button.tsx`
- `apps/web/app/tasks/tasks-page-desktop-client.tsx`
- `apps/web/components/toast-provider.tsx`
- `apps/web/app/tasks/tasks-page-content.tsx`
- `apps/web/app/tasks/tasks-list-view.tsx`
- `apps/web/e2e/tests/task/unarchive-detail-topbar.spec.ts`
- `apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts`
- `apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/en/tasks.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/fr/tasks.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ja/tasks.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/ko/tasks.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pseudo/tasks.json`
- `apps/web/src/locales/pseudo/chat.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/pt-pt/tasks.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-cn/tasks.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-hk/tasks.json`
- `apps/web/src/locales/zh-tw/task.json`
- `apps/web/src/locales/zh-tw/tasks.json`

## Dependencies

None to start. Build against the response contract in the
[system design](../../specs/tasks/system-design/task-unarchive.md#data-and-contracts).
Completion follows `01-reliable-unarchive` and `02-branch-recovery`, so check the
client types against their final responses, and run the browser scenario on them.

## Risks

- Existing tests assert the exact title "Task unarchived". Keep it when no subtasks were restored.

## Parallelism

`sequential`

## Inputs

- Design: [task-unarchive.md](../../specs/tasks/system-design/task-unarchive.md).
- `unarchive-feedback.ts`: `unarchiveToastPayload`.
- `task-unarchive-button.tsx` and `tasks-page-desktop-client.tsx`: the two handlers to replace.
- `lib/api/client.ts`: `ApiError.errorCode`.

## Resume

```json
{
  "progress": "All toast, shared-hook, and detail-refresh scenarios pass on the final implementation commit.",
  "files": "The response types, toast builder, locale copy, shared hook, and task-detail refresh handler are covered by current unit and browser runs.",
  "evidence": ".kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log, .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log, and .kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log",
  "remaining": "Independent reviewer recheck and PR Delivery checks remain.",
  "next": "Keep this order done while Delivery completes reviewer recheck, CI, and thread resolution."
}
```

## Results

```json
[
  {
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "551e87973ec7c5cdc8a052836e7d95ce57b42c861dabd4b0d4d36d2219f01013",
    "verdict": "pass",
    "id": "toast",
    "observed": "The toast builder kept the title first and emitted localized warnings in the specified order; it omitted the workspace path, only prefixed names when needed, and capped branch details at three.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-unit-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-frontend-checks-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-unit-resumed.log": "2e5b58794bb441bb9f479ef8bbc60a800f10dd996a53e19d5713e48a9f424ca0",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-frontend-checks-resumed.log": "e2b3d8c88a2d0e4d86d0bd3c24641901b11a7e8bbfe1a484c012925b938bcb00"
    }
  },
  {
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "551e87973ec7c5cdc8a052836e7d95ce57b42c861dabd4b0d4d36d2219f01013",
    "verdict": "pass",
    "id": "hook",
    "observed": "The shared hook deduplicated two requests by task ID, reported settled state to each caller, and mapped already-active and server errors to the expected localized messages.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-unit-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-unit-resumed.log": "2e5b58794bb441bb9f479ef8bbc60a800f10dd996a53e19d5713e48a9f424ca0"
    }
  },
  {
    "attempt": 1,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "551e87973ec7c5cdc8a052836e7d95ce57b42c861dabd4b0d4d36d2219f01013",
    "verdict": "pass",
    "id": "detail-toast",
    "observed": "Desktop passed 3/3 tests and phone passed 1/1. Both detail surfaces showed the stored-file warning after unarchive; the phone assertion verified viewport containment and no horizontal overflow. The simulated phone response contained a failed restore path, which remained hidden.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-desktop-e2e-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-mobile-e2e-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-build-resumed.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-frontend-checks-resumed.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-desktop-e2e-resumed.log": "890dbc29819b27a2a0cfbdc81a0583c201c6235f01faa234c6badffec4cef7e9",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-mobile-e2e-resumed.log": "01cab236727d936f869e62f1eb32044eaaeb9f9ec0ced7d0cce2f46d4d015f52",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-build-resumed.log": "54f2dc26d3b857755741751fefc1cbdeabf970ef1e7376332be9ec3ba88cb34a",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270101/order-03-frontend-checks-resumed.log": "e2b3d8c88a2d0e4d86d0bd3c24641901b11a7e8bbfe1a484c012925b938bcb00",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity": "The toast contains one title and one warning line, matching the required single-toast hierarchy.",
        "visual": "The warning is legible below the title and the desktop toast remains within its container.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity": "The same title and single warning line fit the phone detail surface without adding controls.",
        "visual": "The toast is readable and contained in the phone viewport with no path exposed.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "toast",
    "command": "focused web tests for unarchive feedback and archive confirmation",
    "observed": "Toast output kept the title and warning order, omitted workspace paths, prefixed repository names only when needed, and capped branch details at three.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/i18n-check-final.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "474f915e8e93f5f11ce643109671c0ab1fca63a1af8631a458f6bbeb9bd7a194",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/i18n-check-final.log": "d107c8affdbf7a3f12d723acc0465b99fbe7beb48cb84973ff3b33a2425e6c8d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log": "6f64b5f94b3d16f0ce02bf7cef3cda0bad185c405b631d6148eeda6b02acca4f"
    }
  },
  {
    "id": "hook",
    "command": "focused web tests for use-unarchive-task and task action entries",
    "observed": "The shared hook deduplicated quick requests by task ID, reported settled state to both callers, and mapped already-active and server errors to localized messages.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log"
    ],
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "474f915e8e93f5f11ce643109671c0ab1fca63a1af8631a458f6bbeb9bd7a194",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-focused-green.log": "6f64b5f94b3d16f0ce02bf7cef3cda0bad185c405b631d6148eeda6b02acca4f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-typecheck-final-rerun.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f"
    }
  },
  {
    "id": "detail-toast",
    "command": "integrated Chromium and mobile-chrome focused E2E batches",
    "observed": "Desktop and phone detail flows showed the stored-file warning after unarchive and removed archived controls; the warning did not expose a path and fit the phone viewport.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log"
    ],
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One title and one warning line communicate the restore result without adding another decision.",
        "visual_verdict": "pass",
        "visual": "The warning is legible under the title and the desktop toast stays inside its container, matching the UI-01 toast hierarchy."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same single warning is visible without adding controls or a navigation step.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the phone viewport; no stored-file path is shown, matching the UI-01 hierarchy."
      }
    },
    "attempt": 2,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "474f915e8e93f5f11ce643109671c0ab1fca63a1af8631a458f6bbeb9bd7a194",
    "verdict": "pass",
    "resolution": "Reran this scenario against the current work order and shared design inputs after the recovery contract updates.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium.log": "2f4aa8c3af59aa580f398dfde92ee805bfed8e8b6ed957b51111df3dcc29832f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome.log": "47eaf99eda36c02e0de8d86e485eb85ce40b9879ed0860c28847f782971c79ca",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.xvzvlyMb/assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    }
  },
  {
    "id": "toast",
    "command": "focused web tests for unarchive feedback and archive confirmation",
    "observed": "Toast output kept the title and warning order, omitted workspace paths, prefixed repository names only when needed, and capped branch details at three.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/i18n-check-final-revalidated.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a6f4e48751acc3902c53a6135825b0464baf3eb5e347dfbc698b0c2244872a7f",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/i18n-check-final-revalidated.log": "d107c8affdbf7a3f12d723acc0465b99fbe7beb48cb84973ff3b33a2425e6c8d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log": "3cceb512f6fc4ffecd76ebd2545d6a3688b2426b9a46b23bc0de0fc7262014dd"
    }
  },
  {
    "id": "hook",
    "command": "focused web tests for use-unarchive-task and task action entries",
    "observed": "The shared hook deduplicated quick requests by task ID, reported settled state to both callers, and mapped already-active and server errors to localized messages.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log"
    ],
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a6f4e48751acc3902c53a6135825b0464baf3eb5e347dfbc698b0c2244872a7f",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/typecheck-final.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/web-unit-final.log": "3cceb512f6fc4ffecd76ebd2545d6a3688b2426b9a46b23bc0de0fc7262014dd"
    }
  },
  {
    "id": "detail-toast",
    "command": "managed Chromium and mobile-chrome focused E2E batches",
    "observed": "Desktop and phone detail flows showed the stored-file warning after unarchive and removed archived controls; the warning did not expose a path and fit the phone viewport.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log"
    ],
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One title and one warning line communicate the restore result without adding another decision.",
        "visual_verdict": "pass",
        "visual": "The warning is legible under the title and the desktop toast stays inside its container, matching the UI-01 toast hierarchy."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same single warning is visible without adding controls or a navigation step.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the phone viewport; no stored-file path is shown, matching the UI-01 hierarchy."
      }
    },
    "attempt": 3,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "a6f4e48751acc3902c53a6135825b0464baf3eb5e347dfbc698b0c2244872a7f",
    "verdict": "pass",
    "resolution": "Reran the affected checks after the plan formatter canonicalized the scenario blocks; implementation files were unchanged.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-chromium-final.log": "2731aa052fe3959b12de61dd7a6f0b10004a20c8b5b03d840c1c3ebb448ac6a3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-mobile-chrome-final.log": "a283c5325da1082e854c5647193c0653917964172bcd37330bf2b35264da527d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets-history/run.1pZN0upp/assets/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/kdlbs-kandev/apps/web/.pr-assets/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    }
  },
  {
    "id": "toast",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "58676438d7a4d7d6182d3cf76804eebb8e85422559e02b77d9a787bc16f2dea8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The toast builder reports file, repository branch, partial recovery, and subtask counts from the documented response contract.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log": "e3593f605e54c9400e70ab49f64b51c5518168224465b0d9dacf24d356aace4c"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "hook",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "58676438d7a4d7d6182d3cf76804eebb8e85422559e02b77d9a787bc16f2dea8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "The shared hook handles successful and failed unarchive outcomes and updates the task list as expected.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-typecheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-typecheck.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/order-recheck-web-unit.log": "e3593f605e54c9400e70ab49f64b51c5518168224465b0d9dacf24d356aace4c"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed."
  },
  {
    "id": "detail-toast",
    "attempt": 4,
    "revision": "87889d6ca89b71799e2ae66aa1874bded5d3dfb5+dirty",
    "digest": "58676438d7a4d7d6182d3cf76804eebb8e85422559e02b77d9a787bc16f2dea8",
    "command": "Focused scenario checks listed in this work order; see hashed evidence logs.",
    "observed": "Desktop and phone detail scenarios show the storage warning and preserve the detail context.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-storage-warning-final.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-desktop-recheck.log": "f1c2a414ae8157c66412a4d7190fcc4ed872277499f4bd90ac71cd0746f52691",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/integrated-phone-recheck.log": "428c4b79e8dc90b46296acb87e9aed8f8e67a2250651c8f4ae5512ff3a7c7d95",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-storage-warning-final.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "verdict": "pass",
    "resolution": "Re-ran this scenario against the current linked design and work-order contract; all assertions passed.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/desktop-storage-warning-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "One title and one warning line communicate the restore result without adding another decision.",
        "visual_verdict": "pass",
        "visual": "The warning is legible under the title and the desktop toast stays inside its container, matching the UI-01 toast hierarchy."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/phone-storage-warning-final.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same single warning is visible without adding controls or a navigation step.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the phone viewport; no stored-file path is shown, matching the UI-01 hierarchy."
      }
    }
  },
  {
    "id": "toast",
    "attempt": 5,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "a8f3e0780b35f889d155aa57e19618937a50ba7e118dffde183cf070d0e1886f",
    "command": "Review checks; see the hashed logs.",
    "observed": "Warning order, names, and the three-branch limit passed. Warnings stay for ten seconds.",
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
    "id": "hook",
    "attempt": 5,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "a8f3e0780b35f889d155aa57e19618937a50ba7e118dffde183cf070d0e1886f",
    "command": "Review checks; see the hashed logs.",
    "observed": "One request per task, settled state, and the approved cleanup message passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-web-unit.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-typecheck.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-i18n.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-web-unit.log": "9ec0ba43f58caf8ab3edb82ccab762c9ed9b7d8fa13c586bb77b8f9fbf26cea3",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-typecheck.log": "d0ed09c97be8ae181a6aea34ee2ac12a304270fdb426d5c0f34706cff356ef7f",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-i18n.log": "a0e4b0b1c3f4786731ff8d42a0da308e1374ae5c9b0f9e06b4bb25c4924b3a79"
    }
  },
  {
    "id": "detail-toast",
    "attempt": 5,
    "revision": "82e6a4fa93db5845b197b3d9ee84eaede9c0a2e3+dirty",
    "digest": "a8f3e0780b35f889d155aa57e19618937a50ba7e118dffde183cf070d0e1886f",
    "command": "Review checks; see the hashed logs.",
    "observed": "Desktop and phone showed the file warning and removed the archived controls.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-toast.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-toast.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked after the review corrections to this package.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "One title and one warning line.",
        "visual_verdict": "pass",
        "visual": "The warning is legible and stays inside the toast."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-toast.png",
        "simplicity_verdict": "pass",
        "simplicity": "One title and one warning line.",
        "visual_verdict": "pass",
        "visual": "The warning is legible and stays inside the toast."
      }
    },
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-toast.log": "9b19cad9379d44480e318312055e564f27687b684f1185bb9feb418d3b7699f6",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-toast.log": "87f553f95c187334abf61ebb9f2b361bfda227ec683daf83f595aaf3d8a6565d",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-desktop-toast.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/task-unarchive-recovery-20270102/review-phone-toast.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    }
  },
  {
    "id": "toast",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "61fd9c32ee8ca33831adac284632d7b0186f17f1c9e9f8b793bc941b7bf089fe",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "Result copy kept the title first, warning order, repository names, three-branch limit, and ten-second warning duration.",
    "evidence": ["apps/web/lib/tasks/unarchive-feedback.test.ts"],
    "sha256": {
      "apps/web/lib/tasks/unarchive-feedback.test.ts": "3f77c6919c36ac94ccf955bd5ea08f9e35e68b759ef8a9dcc21add8a8767c6ed"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "hook",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "61fd9c32ee8ca33831adac284632d7b0186f17f1c9e9f8b793bc941b7bf089fe",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "The shared hook deduplicated task requests and only signaled active restored tasks to callers.",
    "evidence": ["apps/web/hooks/use-unarchive-task.test.tsx"],
    "sha256": {
      "apps/web/hooks/use-unarchive-task.test.tsx": "6e5aa54eaf899ce717582ccfb93baa1373c194f5bcae072ff6347783049d846e"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence."
  },
  {
    "id": "detail-toast",
    "attempt": 6,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "61fd9c32ee8ca33831adac284632d7b0186f17f1c9e9f8b793bc941b7bf089fe",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "Desktop and phone detail flows showed the stored-file warning without exposing a host path and retained the detail context.",
    "evidence": [
      "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts",
      "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts"
    ],
    "sha256": {
      "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts": "6378f33984f24c1d5f208cabe1b1af0344bdbcaf7be9ed8a2e256f3f61f0123a",
      "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts": "693fa789cc350155ac4a331f031f596098d5aba8cb416122125e0b3dce617810",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "verdict": "pass",
    "resolution": "Rebound the passing receipt to committed head aeecae09a57cd25bd480675cc39ab4471882507a with repository-accessible test evidence.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning follows the result title and stays inside the detail surface.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the desktop container; the host path stays hidden."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same warning is visible without adding controls or navigation.",
        "visual_verdict": "pass",
        "visual": "The text and close control fit the phone viewport; the host path stays hidden."
      }
    }
  },
  {
    "id": "toast",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a69c68f4266a7b643143593fe7469a54c92b62806f590cd8915f44fac696b679",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "Result copy kept the title first, warning order, repository names, three-branch limit, and ten-second warning duration.",
    "evidence": ["apps/web/lib/tasks/unarchive-feedback.test.ts"],
    "sha256": {
      "apps/web/lib/tasks/unarchive-feedback.test.ts": "3f77c6919c36ac94ccf955bd5ea08f9e35e68b759ef8a9dcc21add8a8767c6ed"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "hook",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a69c68f4266a7b643143593fe7469a54c92b62806f590cd8915f44fac696b679",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "The shared hook deduplicated task requests and only signaled active restored tasks to callers.",
    "evidence": ["apps/web/hooks/use-unarchive-task.test.tsx"],
    "sha256": {
      "apps/web/hooks/use-unarchive-task.test.tsx": "6e5aa54eaf899ce717582ccfb93baa1373c194f5bcae072ff6347783049d846e"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed."
  },
  {
    "id": "detail-toast",
    "attempt": 7,
    "revision": "aeecae09a57cd25bd480675cc39ab4471882507a",
    "digest": "a69c68f4266a7b643143593fe7469a54c92b62806f590cd8915f44fac696b679",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts hooks/use-unarchive-task.test.tsx; pnpm --dir apps/web e2e:run --project chromium tests/task/unarchive-storage-recovery.spec.ts; pnpm --dir apps/web e2e:run --project mobile-chrome tests/task/mobile-unarchive-detail-toast.spec.ts",
    "observed": "Desktop and phone detail flows showed the stored-file warning without exposing a host path and retained the detail context.",
    "evidence": [
      "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts",
      "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts"
    ],
    "sha256": {
      "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts": "6378f33984f24c1d5f208cabe1b1af0344bdbcaf7be9ed8a2e256f3f61f0123a",
      "apps/web/e2e/tests/task/mobile-unarchive-detail-toast.spec.ts": "693fa789cc350155ac4a331f031f596098d5aba8cb416122125e0b3dce617810",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "verdict": "pass",
    "resolution": "Refreshed the passing receipt for the declared inputs at committed code head aeecae09a57cd25bd480675cc39ab4471882507a; the implementation and scenarios are unchanged, and the affected focused checks passed.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning follows the result title and stays inside the detail surface.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the desktop container; the host path stays hidden."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same warning is visible without adding controls or navigation.",
        "visual_verdict": "pass",
        "visual": "The text and close control fit the phone viewport; the host path stays hidden."
      }
    }
  },
  {
    "id": "toast",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "10967c9cb942e0a0a73f3b124f4027d0c4245cc98eaa1eec1c1c2e08a10b6277",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts",
    "observed": "The toast title and warning order stayed correct; workspace paths remained hidden and branch details stayed capped.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.i18n-final.WsJK6Zs1.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.i18n-final.WsJK6Zs1.log": "6a9d2a0703600d1712a48458e61a4a96978e27e08232d83b8a18b81709496727"
    },
    "verdict": "pass",
    "resolution": "Rechecked current web behavior after the sidebar and phone switcher detail-refresh paths were added; the UI layout and copy remain unchanged."
  },
  {
    "id": "hook",
    "attempt": 8,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "10967c9cb942e0a0a73f3b124f4027d0c4245cc98eaa1eec1c1c2e08a10b6277",
    "command": "pnpm --dir apps/web test -- hooks/use-unarchive-task.test.tsx lib/kanban/task-actions-menu-entries.test.ts",
    "observed": "The hook deduplicated calls by task ID and returned settled state; active and server errors mapped correctly.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf"
    },
    "verdict": "pass",
    "resolution": "Rechecked current web behavior after the sidebar and phone switcher detail-refresh paths were added; the UI layout and copy remain unchanged."
  },
  {
    "id": "detail-toast",
    "attempt": 8,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "10967c9cb942e0a0a73f3b124f4027d0c4245cc98eaa1eec1c1c2e08a10b6277",
    "command": "pnpm e2e:run (desktop and mobile unarchive detail scenarios)",
    "observed": "Desktop and phone browser scenarios passed; the warning stayed visible, private paths stayed hidden, and archived controls disappeared after successful detail unarchive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log": "d610b9bc896149b5461af862758dcefb39a8f934bff73f0ae0515c5dc5371eb7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log": "492a9c022c784d089d09c753c9074b927db54f58782117e8ae159bd36b6bc8da",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "verdict": "pass",
    "resolution": "Rechecked current web behavior after the sidebar and phone switcher detail-refresh paths were added; the UI layout and copy remain unchanged.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning follows the result title and stays inside the detail surface.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the desktop container; the host path stays hidden."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same warning is visible without adding controls or navigation.",
        "visual_verdict": "pass",
        "visual": "The text and close control fit the phone viewport; the host path stays hidden."
      }
    }
  },
  {
    "id": "toast",
    "attempt": 9,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "f1c7ead7e76e96a4a190902164313a53f527b306982110e5ffd18b5dbd856f56",
    "command": "pnpm --dir apps/web test -- lib/tasks/unarchive-feedback.test.ts",
    "observed": "The toast title and warning order stayed correct; workspace paths remained hidden and branch details stayed capped.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.i18n-final.WsJK6Zs1.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.i18n-final.WsJK6Zs1.log": "6a9d2a0703600d1712a48458e61a4a96978e27e08232d83b8a18b81709496727"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged."
  },
  {
    "id": "hook",
    "attempt": 9,
    "revision": "f289992222c89e1d19b6810579f401f656a86ed1",
    "digest": "f1c7ead7e76e96a4a190902164313a53f527b306982110e5ffd18b5dbd856f56",
    "command": "pnpm --dir apps/web test -- hooks/use-unarchive-task.test.tsx lib/kanban/task-actions-menu-entries.test.ts",
    "observed": "The hook deduplicated calls by task ID and returned settled state; active and server errors mapped correctly.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.web-unit-final.8FgrSh19.log": "25da3ea7bd24d09578c3b19d8c117224d8a2f02555ade6cde66a49e613437daf"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged."
  },
  {
    "id": "detail-toast",
    "attempt": 9,
    "revision": "de76ab648df1b46b7fe88a0d19a9bd43956a0b76+dirty",
    "digest": "f1c7ead7e76e96a4a190902164313a53f527b306982110e5ffd18b5dbd856f56",
    "command": "pnpm e2e:run (desktop and mobile unarchive detail scenarios)",
    "observed": "Desktop and phone browser scenarios passed; the warning stayed visible, private paths stayed hidden, and archived controls disappeared after successful detail unarchive.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.xlchLDmm.log": "d610b9bc896149b5461af862758dcefb39a8f934bff73f0ae0515c5dc5371eb7",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/recheck/kandev-run.e2e.bjbWrEeM.log": "492a9c022c784d089d09c753c9074b927db54f58782117e8ae159bd36b6bc8da",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png": "8937894db4287ff9847f9d4a99f80d1a319d84817fc368a3b533f91765dd138b",
      "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png": "c4ae1ef7bce456f7a789a618115d5129862284d454d54ee661ad4e4a886d606a"
    },
    "verdict": "pass",
    "resolution": "Prettier normalized the work-order scenario JSON only; reusing the latest pass because product and test inputs are unchanged.",
    "review": {
      "desktop/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/desktop/unarchive-storage-recovery-unarchive-warns-when-a-quarantined-workspace-cannot-be-restored--task-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning follows the result title and stays inside the detail surface.",
        "visual_verdict": "pass",
        "visual": "The toast text and close control fit the desktop container; the host path stays hidden."
      },
      "phone/detail": {
        "capture": "/home/worker/.kandev/tasks/check-the-kandev-exp_icrf6epp/.kandev-artifacts/runs/delivery-6609-20270102/screenshots/phone/mobile-unarchive-detail-toast-phone-unarchive-shows-the-stored-file-warning-without-exposing-its-path--phone-unarchive-storage-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same warning is visible without adding controls or navigation.",
        "visual_verdict": "pass",
        "visual": "The text and close control fit the phone viewport; the host path stays hidden."
      }
    }
  }
]
```
