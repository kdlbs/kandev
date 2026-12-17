---
id: "01-source-aware-cleanup-copy"
specification_version: 1
title: "Preflight scope summary and source-aware consequences"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-MIXED-REPOSITORIES-004
  - REQ-TASKS-DELETE-RECOVERY-003
acceptance_criteria:
  - AC-TASKS-MIXED-REPOSITORIES-004.9
system_design:
  - ../../specs/tasks/system-design/mixed-repository-selection.md
  - ../../specs/tasks/system-design/task-delete-recovery.md
---

# Task 01: Preflight scope summary and source-aware consequences

## Summary

The delete preflight returns a bounded, server-computed `scope` summary for
the exact deletion scope. Delete consequences use it to state that host
folders are not deleted and to stop claiming worktree removal for folder-only
host tasks. A physical cleanup test proves that selected folders
survive.

## In scope

- `TaskDeletePreflightResult.scope`, as specified in the design:
  - location switch;
  - in-memory `filepath.Clean` deduplication with a cap of 10, and no filesystem or remote access;
  - repository display names;
  - `inherit_parent` exclusion;
  - `cleanup_executor_counts`, using the live per-task worktree inventory
    across all environments, including live worktrees whose task repository
    attachment has been cleared and excluding soft-deleted rows.

  Aggregates cover all resolved targets, including cascade descendants.
  `task` describes the single selected root even when cascade adds
  descendants. Retain-mode preflight returns the same scope.
- HTTP handler DTO passthrough, the web API type in `kanban-api.ts`, and the
  `use-task-delete-preflight.ts` summary, cached per scope key across keep-files toggles.
- `task-cleanup-summary.ts`: optional summary input. Effects come from
  `cleanup_executor_counts`, for single and bulk deletes. The folder note is
  keyed on folders, independent of executor type (`local_pc` and unknown types
  included). With no summary, output is unchanged.
- `TaskDeleteConfirmDialog` passes the summary to the consequences.
- Locale keys `task:cleanupFoldersKept` and `task:cleanupBulkFoldersKept_one`/`_other` in all locales.
- Physical regression in `resource_cleanup_task_owned_test.go`.

## Out of scope

- Heading, context panel, keep-files explanation, folder-only callout and
  checkbox hiding (order 02). Archive dialogs, Quick Chat, and store hydration.

## Acceptance

- The preflight summary matches the design for every case in `scope-matrix`.
  The existing preflight fields and Quick Chat consumers are unchanged.
- Consequences follow the summary: a folder note when folders are present, no
  worktree effect only for folder-only host tasks, and unchanged output
  without a summary.
- One-folder and multi-folder tasks, on Local and Worktree, in normal and
  retain mode, leave every selected folder and a seeded file unchanged after
  physical cleanup.

## ASCII UI preview

UI-03 from [the plan](plan.md#ascii-ui-preview), repository + folder task on Worktree:

```text
|  * The task's git worktree and its branch will be    |
|    deleted.                                          |
|  * Any running agent sessions will be stopped.       |
| Your main repo and other branches are not affected.  |
| Folders used by this task are not deleted. Their     |
| files stay where they are.                           |
| [ ] Keep workspace files                             |
```

A folder-only task temporarily shows only the session effect and this grey
note. Order 02 replaces that state with the folder-only callout (UI-01).

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/task/handlers/config_chat_restart_test.go","apps/backend/internal/task/handlers/process_handlers_test.go","apps/backend/internal/task/handlers/task_delete_authz_test.go","apps/backend/internal/task/handlers/task_delete_child_conflict_test.go","apps/backend/internal/task/handlers/task_delete_jira_watch_test.go","apps/backend/internal/task/handlers/task_delete_preflight.go","apps/backend/internal/task/handlers/task_delete_preflight_test.go","apps/backend/internal/task/handlers/task_delete_retained_postcommit_test.go","apps/backend/internal/task/handlers/task_http_lifecycle_test.go","apps/backend/internal/task/handlers/task_ws_handlers_test.go","apps/backend/internal/task/service/resource_cleanup_task_owned_test.go","apps/backend/internal/task/service/service_branch_recovery_test.go","apps/backend/internal/task/service/service_test.go","apps/backend/internal/task/service/task_delete_preflight.go","apps/backend/internal/task/service/task_delete_preflight_test.go","apps/backend/internal/task/service/task_delete_scope_summary.go","apps/backend/internal/task/service/task_delete_scope_summary_test.go","apps/web/components/quick-chat/quick-chat-delete-dialog.test.tsx","apps/web/components/task/task-cleanup-summary.test.ts","apps/web/components/task/task-cleanup-summary.ts","apps/web/components/task/task-delete-confirm-dialog.test.tsx","apps/web/components/task/task-delete-confirm-dialog.tsx","apps/web/e2e/helpers/control-sizing.ts","apps/web/e2e/tests/task/create-task-workspace-contents-helpers.ts","apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts","apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts","apps/web/hooks/use-task-delete-preflight.test.ts","apps/web/hooks/use-task-delete-preflight.ts","apps/web/lib/api/domains/kanban-api.ts","apps/web/lib/api/domains/task-delete-preflight-api.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/chat.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/chat.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/chat.json","apps/web/src/locales/zh-tw/task.json"],"scenarios":[{"id":"scope-matrix","ac":["AC-TASKS-MIXED-REPOSITORIES-004.9"],"owner":"01-source-aware-cleanup-copy","setup":"DB tasks: single-folder Local; two-folder Worktree; repo+folder Worktree; local_docker repo; plugin_remote repo; empty executor type; inherit_parent child of a folder task; folder-only root with a repository descendant; 12 tasks sharing overlapping folders; source-free Local and Worktree host tasks; plus a Worktree task whose active environment retains a `worktree_id` after its task repository attachment is cleared; a deleted-status environment row and a row with `deleted_at` set; a live worktree in a retired environment while the current environment has no repositories","action":"call TaskDeletePreflightWithOptions with and without cascade","expected":"locations host/host_container/remote/none as designed (local_docker is host_container); folder_only_host true only for folder-only host scopes and false with a repo descendant under cascade or inherit_parent; cleanup_executor_counts excludes only folder-only host and inherit_parent targets; source-free Local and Worktree tasks each count one cleanup executor (bulk of one folder-only plus one repo Worktree task gives worktree:1); task present for a single root with and without cascade, null for two roots; folders deduplicated and capped at 10 with folder_count, plus folder_task_count; repository name and branch resolved; a folder path that does not exist on disk still yields a scope without error; retain-mode preflight returns the same scope; existing fields unchanged; a persisted environment worktree keeps `folder_only_host` false and retains the Worktree cleanup count after the task repository attachment is cleared; soft-deleted environment worktrees are excluded whether status is `deleted` or `deleted_at` is set; a live worktree in any environment, including a retired one, retains its cleanup count after task repository attachments are cleared","check":"apps/backend/internal/task/service/task_delete_scope_summary_test.go#TestTaskDeletePreflightScopeSummary; apps/backend/internal/task/handlers/task_delete_preflight_test.go#TestHTTPTaskDeletePreflightReturnsNoStoreConsent","surfaces":[]},{"id":"folders-survive","ac":["AC-TASKS-MIXED-REPOSITORIES-004.9"],"owner":"01-source-aware-cleanup-copy","setup":"real worktree manager and cleanup worker; temp host folders with seeded files; one-folder and two-folder tasks on Local and on Worktree","action":"delete each in normal mode and in retain mode; run cleanup to completion","expected":"every selected folder and seeded file is unchanged; the Kandev-owned multi-folder root is removed in normal mode only","check":"apps/backend/internal/task/service/resource_cleanup_task_owned_test.go#TestDeleteTaskKeepsSelectedHostFolders","surfaces":[]},{"id":"consequences","ac":["AC-TASKS-MIXED-REPOSITORIES-004.9"],"owner":"01-source-aware-cleanup-copy","setup":"summaries: folder-only host (worktree, local, local_pc), repo+folder, repo-only, no summary, bulk mix with folder-only and repo Worktree tasks; source-free Local and Worktree host tasks with cleanup counts","action":"call getCleanupSummary and getBulkCleanupSummary with each summary; render the dialog with a mocked preflight summary","expected":"folder note iff folders are present; no worktree effect for folder-only host; scratch Worktree effect remains; unchanged without a summary; bulk worktree count comes from cleanup_executor_counts and excludes folder-only","check":"apps/web/components/task/task-cleanup-summary.test.ts and task-delete-confirm-dialog.test.tsx","surfaces":[]},{"id":"e2e-repo-folder","ac":["AC-TASKS-MIXED-REPOSITORIES-004.9"],"owner":"01-source-aware-cleanup-copy","setup":"repository + temp folder task created through New Task on Worktree","action":"open Delete from the task menu on desktop and phone after a page reload","expected":"worktree effect and the grey folder note both visible after reload","check":"apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts and mobile-create-task-workspace-contents.spec.ts","surfaces":["desktop","phone"]}]}
```

## Verification

- AC-TASKS-MIXED-REPOSITORIES-004.9 (scope-matrix): backend preflight matrix.
- AC-TASKS-MIXED-REPOSITORIES-004.9 (scope transport): HTTP response includes the bounded service scope.
- AC-TASKS-MIXED-REPOSITORIES-004.9 (folders-survive): the physical cleanup layer with a real worktree manager, not mock cleaners.
- AC-TASKS-MIXED-REPOSITORIES-004.9 (consequences): web unit and dialog tests.
- AC-TASKS-MIXED-REPOSITORIES-004.9 (e2e-repo-folder): desktop and phone, after a reload, to prove the dialog doesn't depend on store hydration.

```bash
set -e
(cd apps/backend && env GOFLAGS='-p=2' GOMAXPROCS=2 go test -trimpath -tags fts5 ./internal/task/service ./internal/task/handlers -count=1 -run 'TestTaskDeletePreflight|TestDeleteTaskKeepsSelectedHostFolders|TestHTTPTaskDeletePreflight|TestHTTPRestartConfigChat|TestHTTPDeleteTask|TestWSDeleteTask|TestHTTPRetainedDelete|TestHTTPUnverifiedDelete')
(cd apps/backend && env GOFLAGS='-p=2' GOMAXPROCS=2 go test -trimpath -tags fts5 ./internal/task/handlers -count=1)
pnpm --dir apps/web exec vitest run components/task/task-cleanup-summary.test.ts components/task/task-delete-confirm-dialog.test.tsx components/task/task-delete-dialog-context.test.tsx components/task/task-delete-keep-files.test.ts hooks/use-task-delete-preflight.test.ts components/quick-chat/quick-chat-delete-dialog.test.tsx
pnpm --dir apps/web run i18n:zh-hant && pnpm --dir apps/web run i18n:pseudo && pnpm --dir apps/web run i18n:check
pnpm --dir apps/web run lint && pnpm --dir apps/web run typecheck && pnpm --dir apps/web run build
CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project chromium e2e/tests/task/create-task-workspace-contents.spec.ts
CAPTURE_PR_ASSETS=true scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --no-build --project mobile-chrome e2e/tests/task/mobile-create-task-workspace-contents.spec.ts
bash scripts/lint-go-changed apps/backend/internal/task/handlers/config_chat_restart_test.go apps/backend/internal/task/handlers/process_handlers_test.go apps/backend/internal/task/handlers/task_delete_authz_test.go apps/backend/internal/task/handlers/task_delete_child_conflict_test.go apps/backend/internal/task/handlers/task_delete_jira_watch_test.go apps/backend/internal/task/handlers/task_delete_preflight.go apps/backend/internal/task/handlers/task_delete_preflight_test.go apps/backend/internal/task/handlers/task_delete_retained_postcommit_test.go apps/backend/internal/task/handlers/task_http_lifecycle_test.go apps/backend/internal/task/handlers/task_ws_handlers_test.go apps/backend/internal/task/service/resource_cleanup_task_owned_test.go apps/backend/internal/task/service/service_test.go apps/backend/internal/task/service/task_delete_preflight.go apps/backend/internal/task/service/task_delete_preflight_test.go apps/backend/internal/task/service/task_delete_scope_summary.go apps/backend/internal/task/service/task_delete_scope_summary_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Playwright runs use the managed runner and separate desktop/mobile projects. Direct Go tests use `-trimpath`, and the local backend lint selects changed Go files per scoped backend guidance.

## Files likely touched

- `apps/backend/internal/task/service/task_delete_preflight.go`
- `apps/backend/internal/task/service/task_delete_scope_summary.go`
- `apps/backend/internal/task/service/task_delete_preflight_test.go`
- `apps/backend/internal/task/handlers/task_delete_preflight.go`
- `apps/backend/internal/task/handlers/task_delete_preflight_test.go`
- `apps/backend/internal/task/service/resource_cleanup_task_owned_test.go`
- `apps/web/lib/api/domains/kanban-api.ts`
- `apps/web/lib/api/domains/task-delete-preflight-api.ts` (re-exported by `kanban-api.ts`)
- `apps/web/hooks/use-task-delete-preflight.ts`
- `apps/web/hooks/use-task-delete-preflight.test.ts`
- `apps/web/components/task/task-cleanup-summary.ts`
- `apps/web/components/task/task-cleanup-summary.test.ts`
- `apps/web/components/task/task-delete-confirm-dialog.tsx`
- `apps/web/components/task/task-delete-confirm-dialog.test.tsx`
- `apps/web/src/locales/*/task.json`
- `apps/web/e2e/tests/task/create-task-workspace-contents.spec.ts`
- `apps/web/e2e/tests/task/mobile-create-task-workspace-contents.spec.ts`
- `apps/web/e2e/tests/task/create-task-workspace-contents-helpers.ts`

## Dependencies

None

## Risks

- `task_delete_preflight.go` is near the Go function-length limits. Put
  summary building in a sibling file such as `task_delete_scope_summary.go`.
- Repository lookups for large cascades can be slow. Load repositories once
  per workspace, not once per task.
- The E2E command may need the repository's documented wrapper. Follow `/e2e`
  and record the command used.

## Parallelism

`sequential`

## Inputs

- [Requirement](../../specs/tasks/requirements/mixed-repository-selection.md), the [design](../../specs/tasks/system-design/task-delete-recovery.md#server-owned-scope-summary), and the files above.

## Results

```json
[
  {
    "id": "scope-matrix",
    "attempt": 1,
    "observed": "The scope matrix passed in the service package; the HTTP test independently passed and returned the bounded scope summary.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/32-backend-task01.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/33-handler-preflight-test.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/28-go-lint.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/32-backend-task01.log": "3b4adecd5ebceed6b55bbecaf624a33981527fa759e2ace93ac81b278f4b2322",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/33-handler-preflight-test.log": "87109c843960665d0424ee84327e2406a9ebc9416be41879b861d8b7e3bd2972",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/28-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "digest": "ad2f71e4cc235b72420181590d72f0249ddf2cc69fd7f8747a1c7dd77e31c13c",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "folders-survive",
    "attempt": 1,
    "observed": "Physical cleanup preserved selected folder paths and seeded files for one- and two-folder Local and Worktree tasks in delete and retain modes.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/32-backend-task01.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/28-go-lint.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/32-backend-task01.log": "3b4adecd5ebceed6b55bbecaf624a33981527fa759e2ace93ac81b278f4b2322",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/28-go-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "digest": "ad2f71e4cc235b72420181590d72f0249ddf2cc69fd7f8747a1c7dd77e31c13c",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "consequences",
    "attempt": 1,
    "observed": "The scope-driven cleanup summary and dialog wiring passed 77 focused web tests; localization, lint, E2E sleep lint, and typecheck passed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/34-web-unit.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/06-i18n-check.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/48-web-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/49-e2e-sleep-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/53-web-typecheck-final.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/34-web-unit.log": "911da7cddaf43fb0fe7efbca05f35d1d025585e34b2a36c7d263396475e170da",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/06-i18n-check.log": "79acbc477b9bac16f28d089467b70f923d043530fe2e46be1af6cb46b8409bb1",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/48-web-lint-final.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/49-e2e-sleep-lint.log": "e4f5ea641f3a244c9578154abc4bae008d843c177a210a482d06c04be21391dc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/53-web-typecheck-final.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363"
    },
    "digest": "ad2f71e4cc235b72420181590d72f0249ddf2cc69fd7f8747a1c7dd77e31c13c",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "e2e-repo-folder",
    "attempt": 1,
    "observed": "The desktop project passed 4/4 and the phone project passed 2/2 after reload; each showed the worktree effect and kept-folder note.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/45-desktop-e2e-capture.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/47-mobile-e2e-retry-capture.log",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/45-desktop-e2e-capture.log": "59324e48042135ebe333eef65c5c7660f008dac23591badef497b7e33d3be45d",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/47-mobile-e2e-retry-capture.log": "e121fc0f97bd2fc5b5ba752dd5f48b5303302deaf92c677777d0419fe1a2a097",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png": "e54f0116efb6118dccbd23a073832a13b1de1866e4315dafb690bceb4754ebc6",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png": "76fcbf32c6edd95be7c9185ff363bc0d1dbef66dcdc3fa613f2a2772d97c121e"
    },
    "digest": "ad2f71e4cc235b72420181590d72f0249ddf2cc69fd7f8747a1c7dd77e31c13c",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
        "simplicity": "The worktree effect and folder-survival note are separate, readable consequences; Cancel and Delete remain available.",
        "simplicity_verdict": "pass",
        "visual": "At desktop size the confirmation is centered, the full consequence copy is visible, and the folder note is easy to scan.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png",
        "simplicity": "The worktree effect and folder-survival note remain distinct; the action controls stack below the content.",
        "simplicity_verdict": "pass",
        "visual": "At phone size copy wraps within the dialog, touch actions remain full width, and the browser test reports no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "scope-matrix",
    "attempt": 2,
    "observed": "The database-owned scope matrix, including HTTP passthrough and cascade/retain cases, passed after refreshing the compatibility fixtures.",
    "resolution": "Reopened after adding the repository/folder test fixtures to the input manifest. Existing consumers now provide batch task and workspace-folder reads; the focused scope tests and full handlers package pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/87-task01-backend-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/88-task01-handlers-package-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/131-go-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/134-gofmt-final.txt"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/87-task01-backend-focused.log": "f32a2b31dcdda98f56518b57dc7d040383fd2ffb0ae5e6d700a1c889d8eb339e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/88-task01-handlers-package-final.log": "166cdf096a75e4aeaf53f66eeab0c7b0dd51e8ffbf7bdf3b1dd5aeca1fde4727",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/131-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/134-gofmt-final.txt": "fb6962d6ddeafc0a78e07830209c32fc8283221a1fe03cff026e0d4a43cc4553"
    },
    "digest": "f5afb9abb21662641c5fced8d12839ef61c00ee995b3623f83633888f1ef106b",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "scope-matrix",
    "observed": "Source-free Local and Worktree tasks each return a cleanup count of one. Folder-only host and inherit_parent targets remain excluded; the branch-recovery batch fixture is implemented.",
    "resolution": "Added source-free Local and Worktree cases and completed the repository batch read in the branch-recovery stub. The full service package and scope matrix pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/107-review-service-full-red.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/108-review-scope-matrix-red.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/129-review-scope-matrix-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt"
    ],
    "attempt": 3,
    "digest": "ec2dca91b3a8fd7c3348e09e7c0de21d78933ee1e6aa21bcafd8b994855f70d0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/107-review-service-full-red.log": "8bb1646f47b21b9ae5516ab9496e1d121b86f92656e431143bad6164643e5490",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/108-review-scope-matrix-red.log": "fb22a9de617d716d5374340e0fa72bd36e4b1373bc3cd9c4702281230bb9fd66",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/129-review-scope-matrix-final.log": "3e81d2ce94ae27db337187dc7b77d4ab4ea1b7da9f561e6156ccfb9ded14af19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log": "09014e564912f067a25f52cd108bdfccb5cdf8d164a6f9e5eb342d4f07659b3a",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt": "cb85c37beaa2c785da5edd1d28f10d6edbe34e67ee193c856caaa4d043ae7c19"
    }
  },
  {
    "id": "folders-survive",
    "attempt": 2,
    "observed": "The physical cleanup test preserved selected folders and seeded files in one- and two-folder Local and Worktree delete/retain cases.",
    "resolution": "Reopened when the backend compatibility fixtures were included in the manifest; the focused cleanup regression passes with the full handlers package.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/87-task01-backend-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/88-task01-handlers-package-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/87-task01-backend-focused.log": "f32a2b31dcdda98f56518b57dc7d040383fd2ffb0ae5e6d700a1c889d8eb339e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/88-task01-handlers-package-final.log": "166cdf096a75e4aeaf53f66eeab0c7b0dd51e8ffbf7bdf3b1dd5aeca1fde4727",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "digest": "f5afb9abb21662641c5fced8d12839ef61c00ee995b3623f83633888f1ef106b",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "folders-survive",
    "observed": "The final full service package passed, including the selected-folder cleanup tests for normal and retain deletion.",
    "resolution": "Re-ran the complete service package after the review fixes; selected host folder behavior remains covered and passes.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log"
    ],
    "attempt": 3,
    "digest": "ec2dca91b3a8fd7c3348e09e7c0de21d78933ee1e6aa21bcafd8b994855f70d0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log": "09014e564912f067a25f52cd108bdfccb5cdf8d164a6f9e5eb342d4f07659b3a"
    }
  },
  {
    "id": "consequences",
    "attempt": 2,
    "observed": "Scope-aware cleanup copy and dialog behavior passed 95 focused tests; the Quick Chat consumer passed 7 tests. Web lint, typecheck, and locale checks pass.",
    "resolution": "The current web tests were rerun after the dialog refactor and phone disclosure layout correction.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/89-quick-chat-compatibility.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/100-web-lint-after-ui-fix.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/101-web-typecheck-after-ui-fix.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/84-i18n-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/99-web-focused-after-ui-fix.log": "8288c8cc859113faf9dbda042e03aeb3b9bc42587380d97b7a9c3225404dab19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/89-quick-chat-compatibility.log": "c36b5cbd3bd2b9a9a02206dffa29c4016c3a3845735126572569324ab0fd80ea",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/100-web-lint-after-ui-fix.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/101-web-typecheck-after-ui-fix.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/84-i18n-final.log": "85a2021804bd5bbe26df0b1484e151b0dff793d57e06c9efb3c5b3b565ce3fb6",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/103-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "digest": "f5afb9abb21662641c5fced8d12839ef61c00ee995b3623f83633888f1ef106b",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty"
  },
  {
    "id": "consequences",
    "observed": "Scratch Worktree scope counts produce the worktree and branch deletion effect; the focused six-file web suite passes 96/96.",
    "resolution": "Added the scratch executor consequence regression and reran the cleanup summary and dialog tests.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/111-review-cleanup-summary-green.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log"
    ],
    "attempt": 3,
    "digest": "ec2dca91b3a8fd7c3348e09e7c0de21d78933ee1e6aa21bcafd8b994855f70d0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/111-review-cleanup-summary-green.log": "23e9354d3598d5e7461996d741939920165df29dcd988d9a3d6a4df8f33b8266",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191"
    }
  },
  {
    "id": "e2e-repo-folder",
    "attempt": 2,
    "observed": "The final managed desktop and phone projects passed 5/5 and 3/3 after reload; repository-plus-folder effects and the folder-survival notice remain visible.",
    "resolution": "The mobile scenario now also checks the keep-files disclosure layout after the phone UI fix; both final projects pass and their reviewed captures are current.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/104-desktop-e2e-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/105-mobile-e2e-final.log",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/104-desktop-e2e-final.log": "3c877448ac65715be2998922501ee9d3f6a5c594f192e0f214da53326562d343",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/105-mobile-e2e-final.log": "bb3fcb8ba04be60909ba4c7821c249a7ef9fee201a6784056875f4d47c670833",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png": "da679b6bbea49104fcd61a2fde1ddc954b587107c53d2d47b70cde390d9d47d7",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png": "35a274fa9d6958f13b966bc3682dbda1e7f87c1bc5d768ff597eb68315fa5fcb"
    },
    "digest": "f5afb9abb21662641c5fced8d12839ef61c00ee995b3623f83633888f1ef106b",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The task title and execution context lead into separate cleanup effects and the folder-survival note; Cancel and Delete remain visible.",
        "visual_verdict": "pass",
        "visual": "At desktop size the confirmation is centered, the full copy fits, and the folder note is easy to scan."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The execution context, worktree effect, and folder note remain distinct; actions stack full width.",
        "visual_verdict": "pass",
        "visual": "At phone size the content wraps within the dialog, the heading truncates, and the test reports no horizontal overflow."
      }
    }
  },
  {
    "id": "e2e-repo-folder",
    "observed": "Final desktop browser project passed 5/5 and phone project passed 3/3 on the final backend source; repository plus folder and scratch dialog flows pass.",
    "resolution": "Extended the desktop and phone dialog scenario with a source-free Worktree task and visibly separated the executor from its host location.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log"
    ],
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The worktree consequence, keep-files option, help tooltip, and actions are grouped in a short confirmation.",
        "visual_verdict": "pass",
        "visual": "The centered desktop dialog shows the scratch consequence and tooltip without clipping; the Runs-on row has a visible separator."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The scratch effect, keep-files option, inline explanation, and full-width actions make the result and next step clear.",
        "visual_verdict": "pass",
        "visual": "The phone dialog wraps without horizontal overflow; the control sizing assertion passes after the entrance animation settles."
      }
    },
    "attempt": 3,
    "digest": "ec2dca91b3a8fd7c3348e09e7c0de21d78933ee1e6aa21bcafd8b994855f70d0",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log": "9aedbb39f932c4b0095874ee71dbfa94165c9a00d37548b98ccc6ae9c538a2bf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log": "7651412faad84a1857c3d71bfaba900229e059b3253f872ad792701d315a4b07",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log": "d939cbbdc330e71c09599f5fb74e4b6a85f971341773f681273cd220a6cbf9cc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log": "8deb298a2864cfad394a7655141147c0e9b935cd13c0ea3a39c6aa38e6d64aa4",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c"
    }
  },
  {
    "id": "scope-matrix",
    "observed": "Backend preflight and service sources were unchanged by the formatting update; the prior full service package and scope-matrix results remain applicable. The 96-test focused web suite and desktop/phone Playwright projects passed on the formatted tree.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/107-review-service-full-red.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/108-review-scope-matrix-red.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/129-review-scope-matrix-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "attempt": 4,
    "digest": "09da2b653e7ee7c23ebfd07c4e3cae5d93aa49f74e290b1ac760e4d1ae35762f",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/107-review-service-full-red.log": "8bb1646f47b21b9ae5516ab9496e1d121b86f92656e431143bad6164643e5490",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/108-review-scope-matrix-red.log": "fb22a9de617d716d5374340e0fa72bd36e4b1373bc3cd9c4702281230bb9fd66",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/129-review-scope-matrix-final.log": "3e81d2ce94ae27db337187dc7b77d4ab4ea1b7da9f561e6156ccfb9ded14af19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log": "09014e564912f067a25f52cd108bdfccb5cdf8d164a6f9e5eb342d4f07659b3a",
      "docs/plans/folder-task-delete-copy/evidence/135-git-diff-check.txt": "cb85c37beaa2c785da5edd1d28f10d6edbe34e67ee193c856caaa4d043ae7c19",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "folders-survive",
    "observed": "Backend cleanup sources were unchanged by the formatting update; the prior physical-cleanup regression remains applicable. The 96-test focused web suite and desktop/phone Playwright projects passed on the formatted tree.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "attempt": 4,
    "digest": "09da2b653e7ee7c23ebfd07c4e3cae5d93aa49f74e290b1ac760e4d1ae35762f",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/130-review-service-full-final.log": "09014e564912f067a25f52cd108bdfccb5cdf8d164a6f9e5eb342d4f07659b3a",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "consequences",
    "observed": "The focused web suite passed 96/96, and the desktop and phone Playwright projects passed 5/5 and 3/3 after formatting.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/111-review-cleanup-summary-green.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "attempt": 4,
    "digest": "09da2b653e7ee7c23ebfd07c4e3cae5d93aa49f74e290b1ac760e4d1ae35762f",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/111-review-cleanup-summary-green.log": "23e9354d3598d5e7461996d741939920165df29dcd988d9a3d6a4df8f33b8266",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/121-web-focused-review-final.log": "f652743e06b49e08dd8d1c23884cd3ee9d2a9be4520de4e8ce0a4cd8e905b191",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "e2e-repo-folder",
    "observed": "The desktop project passed 5/5 and the phone project passed 3/3 on the formatted tree.",
    "resolution": "Reopened after the commit hook applied formatting-only changes to two frontend files; no runtime behavior or backend source changed.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log"
    ],
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The worktree consequence, keep-files option, help tooltip, and actions are grouped in a short confirmation.",
        "visual_verdict": "pass",
        "visual": "The centered desktop dialog shows the scratch consequence and tooltip without clipping; the Runs-on row has a visible separator."
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The scratch effect, keep-files option, inline explanation, and full-width actions make the result and next step clear.",
        "visual_verdict": "pass",
        "visual": "The phone dialog wraps without horizontal overflow; the control sizing assertion passes after the entrance animation settles."
      }
    },
    "attempt": 4,
    "digest": "09da2b653e7ee7c23ebfd07c4e3cae5d93aa49f74e290b1ac760e4d1ae35762f",
    "verdict": "pass",
    "revision": "b02f59c58608-dirty",
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "5908a6f53042fcb428b29c36fb037d5bcf86a0b6cd1e57d82cb9489b03c1a015",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-final-source.log": "9aedbb39f932c4b0095874ee71dbfa94165c9a00d37548b98ccc6ae9c538a2bf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/132-desktop-e2e-full.log": "7651412faad84a1857c3d71bfaba900229e059b3253f872ad792701d315a4b07",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-final-source.log": "d939cbbdc330e71c09599f5fb74e4b6a85f971341773f681273cd220a6cbf9cc",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/133-mobile-e2e-full.log": "8deb298a2864cfad394a7655141147c0e9b935cd13c0ea3a39c6aa38e6d64aa4",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-desktop.png": "3cf434d8805f7a131a5f43bda6d5017edd65d66c79fa65f198d9c43249de54cc",
      "docs/plans/folder-task-delete-copy/evidence/delete-scratch-worktree-phone.png": "eae57783fb232159e7f213c6a11a89aa85503dc4ba52317871d1ac58c2c3569c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/142-format-refresh-web.log": "dca52c0cea65ffa46ea21e156bbb8a9aabc4799b2b0552b2feb71efc77558858",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/143-format-refresh-desktop-e2e.log": "82d014bf1da646f6366977826a803989e84506d22cc21a49760ca21564ca4d61",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/144-format-refresh-phone-e2e.log": "18f778f7d186591474cab86e15b0be9a9342b7a934ab26eb4af0c551ff817b37"
    }
  },
  {
    "id": "scope-matrix",
    "attempt": 5,
    "observed": "The full service package and focused scope matrix pass. The scope includes scratch Local and Worktree counts and keeps a persisted environment worktree cleanup effect after repository attachments are cleared.",
    "resolution": "Reproduced the reported scope gaps before the fix. Final full-package, focused matrix, and changed-file lint checks all pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-service.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-scope.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-go-final-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-red-backend.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-go-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "be9b1ba144c27630d0556c2ae7fea255651b4dee293e3b3e4af21141cd82ad72",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-service.log": "974542002bae9cf81949bbd362c5083688183980629d10c0e19e3fd60ae39658",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-scope.log": "463bdc5bc431a4a86dccb1af80752490c4ef5bc2a7aead9d09f775d7c33de0e9",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-go-final-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-red-backend.log": "817ec85608c97e508f4ceddc7052f45a92ac314e78a13b967b516419c973a079",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-go-lint.log": "73e6343d7049b417c326fc8e8cbbd345ad138a361e2247828b89f0e50773362d",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634"
    },
    "digest": "3ceed6b08e2148f82a36f32a7b7f0fb418b0cd9cc044a4f74694a9162de11241",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty"
  },
  {
    "id": "folders-survive",
    "attempt": 5,
    "observed": "The full service package passes, including physical cleanup cases proving selected host folders and seeded files survive normal and retain deletion on Local and Worktree.",
    "resolution": "Re-ran the complete service package after the review remediation; the existing physical folder-retention cases pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-service.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "be9b1ba144c27630d0556c2ae7fea255651b4dee293e3b3e4af21141cd82ad72",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-backend-final-service.log": "974542002bae9cf81949bbd362c5083688183980629d10c0e19e3fd60ae39658",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634"
    },
    "digest": "3ceed6b08e2148f82a36f32a7b7f0fb418b0cd9cc044a4f74694a9162de11241",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty"
  },
  {
    "id": "consequences",
    "attempt": 5,
    "observed": "Six focused web files pass 97/97. Web lint, E2E sleep lint, typecheck, and i18n checks pass; scratch Worktree cleanup consequences remain covered.",
    "resolution": "Added a retain-preview regression and moved its long callback body to a helper after lint flagged the test function length. The focused suite and final lint/typecheck pass.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-sleep-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-i18n.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-web-lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "be9b1ba144c27630d0556c2ae7fea255651b4dee293e3b3e4af21141cd82ad72",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-final-focused.log": "8a20ce765b369b1e423ddf5d7d5a5aba8ff176f5df2ac692ccfde6d3675ebace",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-lint.log": "5a08b5f7ecd74e7c6f1486d52c8ad381074754f99e155b78d0d0422fd613b611",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-sleep-lint.log": "44258705f55765476842281ad166c0107c728da2e45d2bd57d1b040ec4d2a453",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-web-typecheck.log": "7c735f1904c2b85ad63fd946f74a611123bffc698b6942b02df4b8b4e79ec363",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-i18n.log": "eb28577cd311e358294b1386a00c33710a63461680cf4109c0bb320f86e53130",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-fix-web-lint.log": "b4ba0cfb31805218ca6c2a938ad6efbbb0346715528dda281602da29f0e2cafe",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634"
    },
    "digest": "3ceed6b08e2148f82a36f32a7b7f0fb418b0cd9cc044a4f74694a9162de11241",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty"
  },
  {
    "id": "e2e-repo-folder",
    "attempt": 5,
    "observed": "Managed desktop Chromium passes 5/5 and phone Chrome passes 3/3 after production builds. Both exercise task creation, reload, and delete consequence flows.",
    "resolution": "Re-ran both managed projects with the current source. Dialog markup is unchanged by the backend scope correction; approved visual captures remain representative.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log"
    ],
    "sha256": {
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "be9b1ba144c27630d0556c2ae7fea255651b4dee293e3b3e4af21141cd82ad72",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-desktop-e2e.log": "1e7c2f59bab0ec8171813116d74e8c917982f09047a373c7921d65d34496d9a5",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-phone-e2e.log": "5715d50d5069ce2d22bcaa4ce35f4d18aeb177251b75b7c522b7a3d2f5e7508e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-docs_validate.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-spec_lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/review-final-diff_check.log": "6ed42f8fa0fff11f99d79b092c9e78030f1064676c6426a26b787adaf9f95634",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png": "da679b6bbea49104fcd61a2fde1ddc954b587107c53d2d47b70cde390d9d47d7",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png": "35a274fa9d6958f13b966bc3682dbda1e7f87c1bc5d768ff597eb68315fa5fcb"
    },
    "digest": "3ceed6b08e2148f82a36f32a7b7f0fb418b0cd9cc044a4f74694a9162de11241",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
        "simplicity": "The task context, worktree consequence, folder-survival note, and actions remain distinct and readable.",
        "simplicity_verdict": "pass",
        "visual": "The desktop dialog fits its content and keeps both consequences and the next actions visible.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png",
        "simplicity": "The phone dialog keeps the worktree consequence and folder note separate, with full-width actions.",
        "simplicity_verdict": "pass",
        "visual": "Text wraps within the phone dialog; the browser flow passes without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "scope-matrix",
    "observed": "The scope matrix passes: deleted-status rows, rows with deleted_at, and rows with both yield folder_only_host with no executor cleanup; a live row in a retired environment retains the Worktree cleanup count. The full service package passes in 102.037s.",
    "resolution": "F3 was reproduced before production changes. Scope and dirty inspection now use the same WorktreeProvider inventory across all task environments, so soft-deleted rows follow the actual cleanup query.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-red-scope-setup.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-red-scope-matrix-clean.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-focused-after-fixture.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-full-service-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-go-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-diff-check-before-results.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-gofmt-final.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-diff-check-before-results.txt": "0dbf3520a8d79c6d106ac1251244679275751816738a80bf8c858eb8300f183a",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-focused-after-fixture.log": "f082c43fbafd4773fb83e1b9d59f8c6d492308e194a83b59764fafa983ba0021",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-full-service-final.log": "9ed7856d551b74fdeab8f713b1971f405df6a8fdc65528c16e4a9815c4a9b6ac",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-go-lint-final.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-gofmt-final.txt": "82a978979a0b2d1454b8b9110c2570925fa05ea7ac76758ff3dc4b9653299aa5",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-red-scope-matrix-clean.log": "699c3609aa7adf2aa97383683b0cfa0c95f5556321049e17045503a7592a908e",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-red-scope-setup.log": "bf4e9f93a9e3dcc6f85ded32e9eb9ae0b9c4c73fbe7921b0962b4bfb240d2cf2",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "d44d221c985e0509eb95af1343a485a19c9cc4e95fc0e114776661155345d539"
    },
    "digest": "8f5eb20f0f4f946b5486caf64c8d092c6ef2b63b4dff5b7cf56ab328c703072b",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "attempt": 6
  },
  {
    "id": "folders-survive",
    "observed": "The full service package passes, including physical cleanup tests that verify selected host folders and seeded files survive normal and retain deletion on Local and Worktree.",
    "resolution": "Re-ran the full service package after F3; cleanup inventory classification does not change folder preservation.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-full-service-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-diff-check-before-results.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-diff-check-before-results.txt": "0dbf3520a8d79c6d106ac1251244679275751816738a80bf8c858eb8300f183a",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-full-service-final.log": "9ed7856d551b74fdeab8f713b1971f405df6a8fdc65528c16e4a9815c4a9b6ac",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "d44d221c985e0509eb95af1343a485a19c9cc4e95fc0e114776661155345d539"
    },
    "digest": "8f5eb20f0f4f946b5486caf64c8d092c6ef2b63b4dff5b7cf56ab328c703072b",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "attempt": 6
  },
  {
    "id": "consequences",
    "observed": "The five focused web files pass 90/90. Desktop and phone delete flows pass after reload; folder-only and scratch Worktree consequences remain correct.",
    "resolution": "Re-ran the scope-driven cleanup summary and dialog tests with the corrected backend inventory, plus both managed browser projects.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log": "29a440e88262a3a29c42548cbdc9382f11eb20e9dcf7c2ddf50110c446751588",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-docs-validate-final.log": "aa38f0109d465c6e12e24ffd10bbc6374faed24144a4e427f9ade2ca0e02d01c",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log": "6f78d709c0b88c1420a0405659a3c5c400206a6cbc777091e586923b9b4a6cbd",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-spec-lint-final.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-web-focused-final.log": "9583bcf6c36546f1b4dc853b91400e0c689e48d3ddd0f3777f87c4b409c32f6c",
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "d44d221c985e0509eb95af1343a485a19c9cc4e95fc0e114776661155345d539"
    },
    "digest": "8f5eb20f0f4f946b5486caf64c8d092c6ef2b63b4dff5b7cf56ab328c703072b",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "attempt": 6
  },
  {
    "id": "e2e-repo-folder",
    "observed": "The managed desktop project passes 5/5 after a fresh production build and the phone project passes 3/3 against that build. Both exercise task creation, reload, and delete consequence flows.",
    "resolution": "Re-ran both surfaces after the backend scope correction. Existing captures still represent the unchanged folder-only and repository-plus-folder layout.",
    "evidence": [
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-invocation.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-invocation.log",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-full.log": "29a440e88262a3a29c42548cbdc9382f11eb20e9dcf7c2ddf50110c446751588",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-desktop-e2e-invocation.log": "631f2c0834817ec8072121885abb1fe378e3e471ff2f52ae9a7fd5e0d81ccaaf",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-full.log": "6f78d709c0b88c1420a0405659a3c5c400206a6cbc777091e586923b9b4a6cbd",
      "/root/.cache/kdev-control/runs/folder-task-delete-copy/attempts/r3-phone-e2e-invocation.log": "f69768c528b0b0fc7849441c8fac738ceae9206bb9734fb9b9f268dc8eccf7a7",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png": "da679b6bbea49104fcd61a2fde1ddc954b587107c53d2d47b70cde390d9d47d7",
      "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png": "35a274fa9d6958f13b966bc3682dbda1e7f87c1bc5d768ff597eb68315fa5fcb",
      "docs/plans/folder-task-delete-copy/evidence/task-01-checks.txt": "d44d221c985e0509eb95af1343a485a19c9cc4e95fc0e114776661155345d539"
    },
    "digest": "8f5eb20f0f4f946b5486caf64c8d092c6ef2b63b4dff5b7cf56ab328c703072b",
    "verdict": "pass",
    "revision": "24872c6f381f-dirty",
    "review": {
      "desktop": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-desktop.png",
        "simplicity": "The task context, worktree consequence, folder-survival note, and actions remain distinct and readable.",
        "simplicity_verdict": "pass",
        "visual": "The desktop dialog fits its content and keeps both consequences and the next actions visible.",
        "visual_verdict": "pass"
      },
      "phone": {
        "capture": "docs/plans/folder-task-delete-copy/evidence/delete-worktree-folder-phone.png",
        "simplicity": "The phone dialog keeps the worktree consequence and folder note separate, with full-width actions.",
        "simplicity_verdict": "pass",
        "visual": "Text wraps within the phone dialog; the browser flow passes without horizontal overflow.",
        "visual_verdict": "pass"
      }
    },
    "attempt": 6
  }
]
```
