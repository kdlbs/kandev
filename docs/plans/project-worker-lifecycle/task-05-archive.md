---
id: "05-archive"
specification_version: 1
title: "Recover safe worker archive"
status: in_progress
wave: 5
depends_on: ["04-review"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.5
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
---

# Task 05: Recover safe worker archive

## Summary

Worker cleanup covers safe, dirty, cancel, recovery, ownership, parent. Verify each case independently.

## In scope

Only implement durable handoff recovery, guarded automatic archive and
documentation in docs/public/tasks-and-workflows.md and automation-and-mcp.md.
Fence worker input before project preflight. Block local-only or dirty
repositories, unpublished refs and uncertain ownership. Add a dedicated
workflow-free project leaf guard in handoff_cascade.go. Do not call
ArchiveTaskTreeIfCurrent or change ordinary dirty archive. Reconcile a
previous stamp without repeating notification or deleting shared files.

## Out of scope

Changes to ordinary task lifecycle or Office policy.

## Acceptance

- AC-PROJECTS-WORKERS-001.5 requires the following outcome. One handoff and one archive, unsafe work retained with reason, readable report and untouched sibling and shared files.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-PROJECTS-WORKERS-001.5

```text
UI-05 Worker cleanup
Desktop  [Worker | Cleanup blocked | Reason]
Phone    [Back | Worker] fixed
         [Reason | Preserved draft] scroll
         [Retry | Cancel cleanup] fixed
Cancel cleanup > Request changes
Archived: Open report
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/projects/workers.go",
    "apps/backend/internal/mcp/server/project_tools.go",
    "apps/web/e2e/tests/projects/agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts",
    "apps/web/e2e/tests/projects/agent-projects-fixture.ts",
    "apps/backend/internal/projects/archive.go",
    "apps/backend/internal/projects/project_lifecycle.go",
    "apps/backend/internal/projects/handlers.go",
    "apps/backend/internal/task/service/handoff_cascade.go",
    "apps/backend/internal/projects/store.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/projects/model.go",
    "apps/backend/internal/projects/archive_test.go",
    "apps/web/components/agent-projects/worker-review.tsx",
    "apps/web/components/agent-projects/project-history.tsx",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts",
    "apps/web/lib/api/domains/agent-projects-api.ts",
    "apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts",
    "apps/web/src/locales/en/projects.json",
    "apps/web/src/locales/fr/projects.json",
    "apps/web/src/locales/ja/projects.json",
    "apps/web/src/locales/ko/projects.json",
    "apps/web/src/locales/pseudo/projects.json",
    "apps/web/src/locales/pt-pt/projects.json",
    "apps/web/src/locales/zh-cn/projects.json",
    "apps/web/src/locales/zh-hk/projects.json",
    "apps/web/src/locales/zh-tw/projects.json",
    "docs/public/tasks-and-workflows.md",
    "docs/public/automation-and-mcp.md"
  ],
  "scenarios": [
    {
      "id": "archive-safe",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "published owned worker and failed sibling",
      "action": "accept and reopen archived history",
      "expected": "one readable handoff, sibling unchanged",
      "check": "TestProjectArchiveSafe and Playwright archive-safe",
      "surfaces": [
        "desktop/archive-safe",
        "phone/archive-safe"
      ]
    },
    {
      "id": "archive-dirty",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "untracked file, stash or unpublished commit",
      "action": "accept then attempt direct chat",
      "expected": "cleanup blocked with reason and draft retained",
      "check": "TestProjectArchiveDirty and Playwright archive-dirty",
      "surfaces": [
        "desktop/archive-dirty",
        "phone/archive-dirty"
      ]
    },
    {
      "id": "archive-cancel",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "blocked cleanup",
      "action": "cancel then request changes and replay old retry",
      "expected": "new generation, stale retry rejected",
      "check": "TestProjectArchiveCancel and Playwright archive-cancel",
      "surfaces": [
        "desktop/archive-cancel",
        "phone/archive-cancel"
      ]
    },
    {
      "id": "archive-recovery",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "accepted worker",
      "action": "restart before and after archive stamp and retry",
      "expected": "one logical archive and notification",
      "check": "TestProjectArchiveRecovery and Playwright archive-recovery",
      "surfaces": [
        "desktop/archive-recovery",
        "phone/archive-recovery"
      ]
    },
    {
      "id": "archive-ownership",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "shared checkout and local-only fixture",
      "action": "run preflight",
      "expected": "shared hashes unchanged and local-only worker retained",
      "check": "TestProjectArchiveOwnership at service boundary",
      "surfaces": []
    },
    {
      "id": "archive-parent",
      "ac": [
        "AC-PROJECTS-WORKERS-001.5"
      ],
      "owner": "05-archive",
      "setup": "pending handoff",
      "action": "archive then restore project or delete fixture",
      "expected": "no implicit acceptance or stale cleanup",
      "check": "TestProjectArchiveParent at service boundary",
      "surfaces": []
    }
  ]
}
```

## Verification

- AC-PROJECTS-WORKERS-001.5 `archive-safe` with published owned worker and failed sibling. Accept and reopen archived history. Expect one readable handoff, sibling unchanged. Verify via TestProjectArchiveSafe and Playwright archive-safe.
- AC-PROJECTS-WORKERS-001.5 `archive-dirty` with untracked file, stash or unpublished commit. Accept then attempt direct chat. Expect cleanup blocked with reason and draft retained. Verify via TestProjectArchiveDirty and Playwright archive-dirty.
- AC-PROJECTS-WORKERS-001.5 `archive-cancel` with blocked cleanup. Cancel then request changes and replay old retry. Expect new generation, stale retry rejected. Verify via TestProjectArchiveCancel and Playwright archive-cancel.
- AC-PROJECTS-WORKERS-001.5 `archive-recovery` with accepted worker. Restart before and after archive stamp and retry. Expect one logical archive and notification. Verify via TestProjectArchiveRecovery and Playwright archive-recovery.
- AC-PROJECTS-WORKERS-001.5 `archive-ownership` with shared checkout and local-only fixture. Run preflight. Expect shared hashes unchanged and local-only worker retained. Verify via TestProjectArchiveOwnership at service boundary.
- AC-PROJECTS-WORKERS-001.5 `archive-parent` with pending handoff. Archive then restore project or delete fixture. Expect no implicit acceptance or stale cleanup. Verify via TestProjectArchiveParent at service boundary.

Capture before/after screenshots at 1440px and 390px for each rendered case. Record IDs, state transitions and redacted logs. Check the failure in Risks.

```bash
(cd apps/backend && go test -tags fts5 -count=1 ./internal/projects ./internal/task/service ./internal/task/repository/sqlite)
(cd apps/web && pnpm test lib/state/slices/agent-projects && pnpm lint && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/projects/)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/projects/)
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
```

## Files likely touched

- `apps/backend/internal/projects/workers.go`
- `apps/backend/internal/mcp/server/project_tools.go`
- `apps/web/e2e/tests/projects/agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/agent-projects-fixture.ts`
- `apps/backend/internal/projects/archive.go`
- `apps/backend/internal/projects/project_lifecycle.go`
- `apps/backend/internal/projects/handlers.go`
- `apps/backend/internal/task/service/handoff_cascade.go`
- `apps/backend/internal/projects/store.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/projects/model.go`
- `apps/backend/internal/projects/archive_test.go`
- `apps/web/components/agent-projects/worker-review.tsx`
- `apps/web/components/agent-projects/project-history.tsx`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.ts`
- `apps/web/lib/api/domains/agent-projects-api.ts`
- `apps/web/lib/state/slices/agent-projects/agent-projects-slice.test.ts`
- `apps/web/src/locales/en/projects.json`
- `apps/web/src/locales/fr/projects.json`
- `apps/web/src/locales/ja/projects.json`
- `apps/web/src/locales/ko/projects.json`
- `apps/web/src/locales/pseudo/projects.json`
- `apps/web/src/locales/pt-pt/projects.json`
- `apps/web/src/locales/zh-cn/projects.json`
- `apps/web/src/locales/zh-hk/projects.json`
- `apps/web/src/locales/zh-tw/projects.json`
- `docs/public/tasks-and-workflows.md`
- `docs/public/automation-and-mcp.md`

## Dependencies

04-review

## Risks

An archive can destroy local output. Compare file hashes and branch reachability before and after each retry.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md).
Use the PR fixture and current task queue tests.

## Results

Implemented guarded leaf archive, publication checks, retained artifacts
and handoff recovery. The Projects tests cover dirty work, retry, cancellation
and a host file outside the worker checkout. Local-only repositories and
submodules without publication evidence block cleanup. The history view
distinguishes partial post-commit cleanup from completed cleanup.
