---
id: "05-keep-old-values"
specification_version: 1
title: "Explain the warning and let the user keep old values"
status: done
wave: 5
depends_on: ["04-reset-session"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-002
  - REQ-EXECUTORS-SESSION-ENV-RELOAD-004
acceptance_criteria:
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-002.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-004.1
  - AC-EXECUTORS-SESSION-ENV-RELOAD-004.2
  - AC-EXECUTORS-SESSION-ENV-RELOAD-004.3
  - AC-EXECUTORS-SESSION-ENV-RELOAD-004.4
system_design:
  - ../../specs/executors/system-design/session-environment-reload.md
---

# Task 05: Explain the warning and let the user keep old values

## Summary

Start every chat warning with why it appears, shorten each fix line, and add **Keep old values**.
The choice is stored on the server per session launch and pending-change revision, collapses the
warning to a chat toolbar icon, and comes back when settings change again. See
[Decisions](plan.md#decisions).

## In scope

- A `revision` over the current salted fingerprint, returned with the pending changes.
- `kept_revision` on `task_session_launch_environments`; it matches only the salt it was kept for.
- `revision` and `kept` on `task.environment.pending`; the `task.environment.keep` action.
- Reason line, shorter fix copy, **Keep old values**, and the toolbar icon on desktop and phone.
- Localized copy in every locale; public docs.

## Out of scope

- Telling the agent about the choice (follow-up issue filed with the PR).
- Hiding the Environment panel's apply notice.

## Acceptance

- Every chat warning for a verified pending change starts with the reason line, and each fix line
  matches the approved copy.
- **Keep old values** hides the warning on every device and shows the toolbar icon; selecting the
  icon brings the warning back; a later change, reload, restart, or reset drops the choice.
- A user without task write access cannot store the choice, and no response carries values.

## ASCII UI preview

Structure is required; copy and spacing are illustrative. UI-01, UI-02, and UI-04 in the
[plan](plan.md#ascii-ui-preview) show the updated warning.

### UI-08 · Old values kept

```text
| [Done ->]  (!)                                        [list] [download] |
+-------------------------------------------------------------------------+
| Message the agent...                                                    |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agent/handlers/task_environment_handlers_test.go",
    "apps/backend/internal/agent/handlers/task_environment_keep_test.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint.go",
    "apps/backend/internal/agent/runtime/environment/pending_revision_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_pending_revision_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_environment_reload.go",
    "apps/backend/internal/backendapp/main.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment.go",
    "apps/backend/internal/task/repository/sqlite/session_launch_environment_kept_test.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/service_session_environment_keep.go",
    "apps/backend/internal/task/service/service_session_environment_keep_test.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/components/task/chat/composer-status-notices.test.tsx",
    "apps/web/components/task/chat/composer-status-notices.tsx",
    "apps/web/components/task/environment/environment-kept-chip.test.tsx",
    "apps/web/components/task/environment/environment-kept-chip.tsx",
    "apps/web/components/task/environment/environment-pending.ts",
    "apps/web/components/task/environment/environment-reload-fix.test.tsx",
    "apps/web/components/task/environment/task-environment-freshness.test.ts",
    "apps/web/e2e/tests/task/mobile-task-environment-keep-old-values.spec.ts",
    "apps/web/e2e/tests/task/task-environment-keep-old-values.spec.ts",
    "apps/web/hooks/domains/session/use-keep-old-values.ts",
    "apps/web/lib/state/task-environment-freshness.ts",
    "apps/web/lib/types/task-environment.ts",
    "apps/web/lib/ws/task-environment.test.ts",
    "apps/web/lib/ws/task-environment.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "keep-old-values-backend",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.3"
      ],
      "owner": "05-keep-old-values",
      "setup": "A launch record with pending changes; a second change after keeping; a new launch record; a reader without task write access",
      "action": "Compute revisions, keep and clear through task.environment.keep, and read task.environment.pending",
      "expected": "The revision changes only when the current fingerprint changes; kept is true only for the stored current revision; a new record's salt stops it matching, and a carried record keeps it; keep requires task write access; responses carry no values",
      "check": "go test -tags fts5 ./internal/agent/runtime/environment ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite ./internal/task/service ./internal/agent/handlers -run 'Revision|Kept|Keep|TaskEnvironmentPending|SessionLaunchEnvironment'",
      "surfaces": []
    },
    {
      "id": "keep-old-values-web-units",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-002.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.3"
      ],
      "owner": "05-keep-old-values",
      "setup": "Pending views for each reload reason, kept and not kept",
      "action": "Render the chat warning and the toolbar icon; keep and restore",
      "expected": "The reason line leads every pending warning; Keep old values sends the revision; a kept view hides the warning and shows the named icon; the icon sends keep false",
      "check": "vitest composer-status-notices.test.tsx, environment-kept-chip.test.tsx, environment-reload-fix.test.tsx, task-environment-freshness.test.ts, task-environment.test.ts",
      "surfaces": []
    },
    {
      "id": "keep-old-values-journey",
      "ac": [
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.1",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.2",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.3",
        "AC-EXECUTORS-SESSION-ENV-RELOAD-004.4"
      ],
      "owner": "05-keep-old-values",
      "setup": "A worktree session with a verified pending change; desktop and phone",
      "action": "Keep old values, reload the page, select the toolbar icon",
      "expected": "The warning hides and the icon shows after the page reload; selecting the icon brings the warning back; the phone icon is at least 44px",
      "check": "pnpm e2e:run tests/task/task-environment-keep-old-values.spec.ts and --project=mobile-chrome tests/task/mobile-task-environment-keep-old-values.spec.ts",
      "surfaces": ["desktop/warning-reason", "desktop/kept-icon", "phone/kept-icon"]
    }
  ]
}
```

## Verification

```bash
set -e
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/environment ./internal/agent/runtime/lifecycle ./internal/task/repository/sqlite ./internal/task/service ./internal/agent/handlers -run 'Revision|Kept|Keep|TaskEnvironmentPending|SessionLaunchEnvironment' -count=1)
(cd apps/web && pnpm exec vitest run components/task/chat components/task/environment lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run tests/task/task-environment-keep-old-values.spec.ts)
(cd apps/web && pnpm e2e:run --project=mobile-chrome tests/task/mobile-task-environment-keep-old-values.spec.ts)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/environment/fingerprint.go`
- `apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go`
- `apps/backend/internal/task/repository/sqlite/session_launch_environment.go`
- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/agent/handlers/task_environment_handlers.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/web/components/task/chat/composer-status-notices.tsx`, `chat-status-bar.tsx`
- `apps/web/components/task/environment/environment-kept-chip.tsx` (new)
- `apps/web/lib/ws/task-environment.ts`, `apps/web/lib/types/task-environment.ts`
- `apps/web/src/locales/*/task.json`, `docs/public/executors.md`

## Dependencies

Task 04.

## Risks

- Every device learns of the change on its next freshness check, not instantly.
- The pending check runs for every chat warning; the revision adds one hash per check.

## Parallelism

`sequential`

## Inputs

- [Design: Keep the old values](../../specs/executors/system-design/session-environment-reload.md#keep-the-old-values)
- [Decisions](plan.md#decisions)

## Results

```json
[
  {
    "id": "keep-old-values-backend",
    "attempt": 1,
    "revision": "013df9bccf+worktree",
    "observed": "go test -tags fts5 passed 369 tests across internal/agent/runtime/environment, lifecycle, task/repository/sqlite, task/service, and agent/handlers. The revision is stable for the same settings and changes on a second change, a secret rotation, and a new record salt, with no key or value in it. task.environment.pending reports revision and kept only for a verified record, and kept is true only for the stored current revision. task.environment.keep stores and clears the revision, rejects an empty revision, answers NOT_FOUND for a foreign session without leaking paths, and the service requires task write access. A record write keeps the stored choice, so a warm resume that carries the record keeps it, while a new record's salt stops it matching.",
    "digest": "7f7ab30ee4a04916085c76daf7bec58caabe6d681d6cf3fe23ad7dc670041389",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/go-test.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/go-test.log": "75821deb8fa4a04cbe168a7a6f9f54fa5f1723febe42c7ce8cd60ab9e6e66e6c"
    }
  },
  {
    "id": "keep-old-values-web-units",
    "attempt": 1,
    "revision": "013df9bccf+worktree",
    "observed": "vitest passed 271 files and 3010 tests. The chat warning shows the reason line first, the Reload line or the unavailable reason, and Keep old values only with a revision; a kept warning renders nothing and the toolbar icon shows instead; clicking the icon clears the choice; the keep client sends session_id, revision, and keep; the freshness store keeps kept and revision through a loading recheck for the same identity. Typecheck, oxlint on the changed files, and i18n:check passed.",
    "digest": "7f7ab30ee4a04916085c76daf7bec58caabe6d681d6cf3fe23ad7dc670041389",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/vitest.log": "f3cbcf471c9e856384eabf7b35016aa87b57b36b04f4d9be8bceb6fc3797eb05"
    }
  },
  {
    "id": "keep-old-values-journey",
    "attempt": 1,
    "revision": "013df9bccf+worktree",
    "observed": "chromium passed task-environment-keep-old-values.spec.ts and mobile-chrome passed mobile-task-environment-keep-old-values.spec.ts. The warning states why it appears and that Reload keeps the conversation; Keep old values collapses it to a warning icon in the chat toolbar that survives a page reload; selecting the icon brings the warning back. On the phone the icon measures at least 44x44 with no horizontal overflow.",
    "digest": "7f7ab30ee4a04916085c76daf7bec58caabe6d681d6cf3fe23ad7dc670041389",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-mobile.log"
    ],
    "review": {
      "desktop/warning-reason": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-warning-reason.png",
        "simplicity": "One reason line, one consequence line, and one extra link; no new panel or dialog.",
        "visual": "The reason reads first; Keep old values wraps below the actions, which keeps the primary action visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-kept-icon.png",
        "simplicity": "The warning collapses to one icon in the existing toolbar.",
        "visual": "The amber icon sits with the other toolbar controls and does not shift the composer.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/phone-kept-icon.png",
        "simplicity": "Same icon as desktop in the phone toolbar.",
        "visual": "The icon is touch sized next to Done and the toolbar does not overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-chromium.log": "d55a4eb28da45fbb96deb484796ef899d6f0f0f3729c492161801c12c2a3c320",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-mobile.log": "d69c6b1e5cc1a08cd399c72575abc46bfb57622c6b74dc6b28864a13d0c69e30",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-warning-reason.png": "9f6bfb005c16cd402ca5b183182198aaab4327cc7ef1a7010aeb403db879ab7e",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-kept-icon.png": "bca1145ddbae75e166cbf5ee484c2961c5b1195368153d641e2cd824c2238343",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/phone-kept-icon.png": "a690497715f6d82f1bdf424d131151a92c7dd3307bf7f9b854886936882cbc98"
    }
  },
  {
    "id": "keep-old-values-backend",
    "attempt": 2,
    "resolution": "Inputs changed when Task 06 updated the shared design and lifecycle package; reran the same checks on the current tree.",
    "revision": "ddaf16b7c9+worktree",
    "observed": "go test -tags fts5 passed 369 tests across environment, lifecycle, sqlite, service, and handlers, including revision stability, kept matching, keep authorization, and the kept choice surviving a carried record.",
    "digest": "c069d183420ed1f2684e9d2b7fc9c1ba8372b857d749778e4af87ea0626de450",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/go-test.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/go-test.log": "7fcedcb59f6b527e966d931375eac124e5e3b5b514bdc6b3b30ff230a4dd02ca"
    }
  },
  {
    "id": "keep-old-values-web-units",
    "attempt": 2,
    "resolution": "Inputs changed when Task 06 updated the shared design and lifecycle package; reran the same checks on the current tree.",
    "revision": "ddaf16b7c9+worktree",
    "observed": "vitest passed 271 files and 3010 tests: reason line first, Keep old values with a revision, kept view hidden behind the toolbar icon, icon restores.",
    "digest": "c069d183420ed1f2684e9d2b7fc9c1ba8372b857d749778e4af87ea0626de450",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/vitest.log": "389da1165e59b5a223975150952da1206c8ba9db655cf3d2d03ad6381a494d6e"
    }
  },
  {
    "id": "keep-old-values-journey",
    "attempt": 2,
    "resolution": "Inputs changed when Task 06 updated the shared design and lifecycle package; reran the same checks on the current tree.",
    "revision": "ddaf16b7c9+worktree",
    "observed": "chromium and mobile-chrome passed the keep-old-values specs on the current tree: Keep collapses the warning to the toolbar icon, the icon survives a page reload and brings the warning back; the phone icon is at least 44x44.",
    "digest": "c069d183420ed1f2684e9d2b7fc9c1ba8372b857d749778e4af87ea0626de450",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-mobile.log"
    ],
    "review": {
      "desktop/warning-reason": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-warning-reason.png",
        "simplicity": "Reason, consequence, and one extra link.",
        "visual": "Reason reads first; Keep wraps under the actions.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-kept-icon.png",
        "simplicity": "One icon in the existing toolbar.",
        "visual": "Amber icon sits with the toolbar controls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/phone-kept-icon.png",
        "simplicity": "Same icon in the phone toolbar.",
        "visual": "Touch sized next to Done, no overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-chromium.log": "aa3ae8369c615f5cb011ed4743e869a146f161c7bc8f87db5fd1f223af7f0916",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/e2e-mobile.log": "947dd1b0154bb9b174a1fdd3799744ca7ec6957e189cb52f3fa0236f68d67687",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-warning-reason.png": "509774c0834069e199727b03c40ababee574d7502079d138c74a776e4a5c3674",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/desktop-kept-icon.png": "b2d2e60758656749947061f2ed756e161610753ba598eb03d13de28cc499afb2",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/task-05/phone-kept-icon.png": "a690497715f6d82f1bdf424d131151a92c7dd3307bf7f9b854886936882cbc98"
    }
  },
  {
    "id": "keep-old-values-backend",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "The lifecycle, SQLite, service, handler, and environment runs passed, including revision stability, keep authorization, and a kept choice on a carried record.",
    "digest": "964d93f576d2eb1a8528cbfe4cba12aade5e0d8a8047f76a188f477eec0082ca",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-lifecycle.log": "2334081ca357f3a4868a23e4eb395f0c136da0227dfae6d8d60988c83e90da76",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/go-task.log": "7e795d12c54f7c4725ed9e6e83bf4af697e6400e23a079224da5dadac576ed6a"
    }
  },
  {
    "id": "keep-old-values-web-units",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "vitest passed 311 files and 3464 tests, including the reason line, Keep old values, and the toolbar icon.",
    "digest": "964d93f576d2eb1a8528cbfe4cba12aade5e0d8a8047f76a188f477eec0082ca",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/vitest.log": "69f6f2a15ff5d4659b207add42966b698f3d67c98db344c6d80a756e643c62c0"
    }
  },
  {
    "id": "keep-old-values-journey",
    "attempt": 3,
    "resolution": "The branch was rebased onto main at cfe6b9455b, which changed the shared restart path and other inputs; the checks were rerun on the rebased tree.",
    "revision": "f0023e049c",
    "observed": "chromium and mobile-chrome passed the keep-old-values specs.",
    "digest": "964d93f576d2eb1a8528cbfe4cba12aade5e0d8a8047f76a188f477eec0082ca",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-mobile.log"
    ],
    "review": {
      "desktop/warning-reason": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/desktop-warning-reason.png",
        "simplicity": "The reason comes first; Keep old values is a quiet link.",
        "visual": "Keep wraps under the copy.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/desktop-kept-icon.png",
        "simplicity": "One icon replaces the warning.",
        "visual": "The amber icon sits in the existing toolbar row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/phone-kept-icon.png",
        "simplicity": "The same icon in the phone toolbar.",
        "visual": "Touch sized without overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-chromium.log": "b58f9e037a85e0fac7e1785a1ca39c84364c56826deb85cc185ef0ea65588c84",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/e2e-mobile.log": "9adeabd84b499a953864d041773a46b9b88477359f94941cc86e7660171ca6ee",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/desktop-warning-reason.png": "822e99856e9fe7327fd8a73396b82d3b1886df731ca4eba5b40d7828fc0cee3c",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/desktop-kept-icon.png": "99ff78c499223134482aad571522bb79d7a1880f8a546266e147c27da87d67a1",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-f0023e049c/phone-kept-icon.png": "73fd8b543324a7b0a65f8edf85b438ce461d8d3ce9efa3a391e75c69506792a4"
    }
  },
  {
    "id": "keep-old-values-backend",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "The lifecycle, SQLite, service, handler, and environment runs passed, including revision stability, keep authorization, and a kept choice on a carried record.",
    "digest": "6fe0356e4cc8d4668307612dd7b2ce4216b853bc58cfdb74469e7813b7aa7bab",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-lifecycle.log": "e6311439b57e39360aad8255812dd1e4ad99280a84752e07644ff1bf50a3a816",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/go-task.log": "9b9c1c2e3ee6615edb6c669fff8e530b63deaa12c409dec0e41e5ba460fed8db"
    }
  },
  {
    "id": "keep-old-values-web-units",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "vitest passed 359 files and 3990 tests, including the reason line, Keep old values, and the toolbar icon.",
    "digest": "6fe0356e4cc8d4668307612dd7b2ce4216b853bc58cfdb74469e7813b7aa7bab",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/vitest.log": "26af193aeb48b9d0a66fa47855f84ad02dbc41e52afcb95a800071bc5a5623a8"
    }
  },
  {
    "id": "keep-old-values-journey",
    "attempt": 4,
    "resolution": "PR review fixes changed the reset scope, the pre-reset push, and the shared inputs; the checks were rerun at the fix commit.",
    "revision": "2fce0e0015",
    "observed": "chromium and mobile-chrome passed the keep-old-values specs.",
    "digest": "6fe0356e4cc8d4668307612dd7b2ce4216b853bc58cfdb74469e7813b7aa7bab",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-mobile.log"
    ],
    "review": {
      "desktop/warning-reason": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-warning-reason.png",
        "simplicity": "The reason comes first; Keep old values is a quiet link.",
        "visual": "Keep wraps under the copy.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-kept-icon.png",
        "simplicity": "One icon replaces the warning.",
        "visual": "The amber icon sits in the existing toolbar row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/phone-kept-icon.png",
        "simplicity": "The same icon in the phone toolbar.",
        "visual": "Touch sized without overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-chromium.log": "628bdc053ccb70d418be7bb26b8a5bf7cbbac388acb7938d78a57548695ba89b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/e2e-mobile.log": "c414716474dea6a778a940f23901df6d3c04c5ad38dba6ebf77df3e0705c5af2",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-warning-reason.png": "8d7e6b4e60f08551bbf76794b91b9d107d0c675f296f588444299dfea0326024",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-kept-icon.png": "deefdb5428b8b7891fa5612788635a1c327b5d6eb54e40716213004946404c67",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/phone-kept-icon.png": "ce2a725b7ca602f1681be8335acc6ae55ceb166fa034d828c1365cc732ac8753"
    }
  },
  {
    "id": "keep-old-values-backend",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "The lifecycle, SQLite, service, handler, and environment runs passed, including revision stability, keep authorization, and a kept choice on a carried record.",
    "digest": "2561e16423f2108a8f4dd5d8933ec850f1a25053fafda040d820c817d459c702",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-lifecycle.log": "8806cc8a81ad2a038ac36a5e88ad6028a60622cbadec101d60c4dcffba01f6eb",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/go-task.log": "cca06370654259ae69d4c04133fc1cf4cd03c1a9e00265b20d6507d614aeacd7"
    }
  },
  {
    "id": "keep-old-values-web-units",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "vitest passed 359 files and 3990 tests, including the reason line, Keep old values, and the toolbar icon.",
    "digest": "2561e16423f2108a8f4dd5d8933ec850f1a25053fafda040d820c817d459c702",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/vitest.log"
    ],
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/vitest.log": "26af193aeb48b9d0a66fa47855f84ad02dbc41e52afcb95a800071bc5a5623a8"
    }
  },
  {
    "id": "keep-old-values-journey",
    "attempt": 5,
    "resolution": "A review follow-up scoped the reset's running check to the environment. Go and E2E checks were rerun; checks whose code did not change keep their 2fce0e0015 evidence.",
    "revision": "da5692f492",
    "observed": "chromium and mobile-chrome passed the keep-old-values specs.",
    "digest": "2561e16423f2108a8f4dd5d8933ec850f1a25053fafda040d820c817d459c702",
    "verdict": "pass",
    "evidence": [
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-chromium.log",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-mobile.log"
    ],
    "review": {
      "desktop/warning-reason": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-warning-reason.png",
        "simplicity": "The reason comes first; Keep old values is a quiet link.",
        "visual": "Keep wraps under the copy.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-kept-icon.png",
        "simplicity": "One icon replaces the warning.",
        "visual": "The amber icon sits in the existing toolbar row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/kept-icon": {
        "capture": "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/phone-kept-icon.png",
        "simplicity": "The same icon in the phone toolbar.",
        "visual": "Touch sized without overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-chromium.log": "4889dd32818a8398c44219223de6c37b68ee95ffb65f3cc674e3e6b9ff7d1883",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-2/e2e-mobile.log": "6f2556e4733492dbfb05cf997a8323ce172d96e110093393a3e03b3d9311538b",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-warning-reason.png": "8d7e6b4e60f08551bbf76794b91b9d107d0c675f296f588444299dfea0326024",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/desktop-kept-icon.png": "deefdb5428b8b7891fa5612788635a1c327b5d6eb54e40716213004946404c67",
      "/home/user/.cache/kdev-control/runs/session-environment-reload/pr-fixup-1/phone-kept-icon.png": "ce2a725b7ca602f1681be8335acc6ae55ceb166fa034d828c1365cc732ac8753"
    }
  }
]
```
