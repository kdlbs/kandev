---
id: "01-restore"
specification_version: 1
title: "Restore Agent Projects on current main"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.1
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
---

# Task 01: Restore Agent Projects on current main

## Summary

Project navigation covers reopen, disabled, upgrade. Verify each case independently.

## In scope

Reconcile docs/specs/projects/README.md (byte-identical at 7e976eb88eac),
docs/specs/projects/requirements/agent-projects.md and
docs/specs/projects/system-design/agent-projects.md with the two
worker-lifecycle.md files. Agent Projects owns membership and passive
completion. Worker lifecycle owns explicit reporting and acceptance.
Preserve requirements/context-knowledge.md and system-design/context-knowledge.md
under that same system. Record the superseding scope in
docs/plans/agent-projects/plan.md and docs/plans/agent-project-context-knowledge/plan.md
without treating historical QA as current evidence.

At a238eeaed126 the trial merge found 42 backend, 24 web and one public
documentation conflict. Preserve current principal binding, queue incarnation
checks, archive cascade guards, launch and resume authorization. Port project
migrations after current SQLite and PostgreSQL versions and verify fresh and
upgraded databases. Reconcile prod/dev/e2e flags with current profiles. Keep
the current app shell, phone navigation, queue recovery tests and localized
copy. Reapply project entries and tests without replacing main's changes.

## Out of scope

Changes to ordinary task lifecycle or Office policy.

## Acceptance

- AC-PROJECTS-WORKERS-001.1 requires the following outcome. Separate histories and notes persist, disabled access fails and sibling modes still launch.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-PROJECTS-WORKERS-001.1

```text
UI-01 Project navigation
Desktop  [Projects | Chat | Notes | Workers]
Phone    [Back | Project chat] fixed
         [Workers (2) | Notes] scroll
         [Reopen chat] fixed
Disabled: no entry. Restore: notes and both worker IDs.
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
    "apps/backend/internal/mcp/scope/principal.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/common/config/config.go",
    "apps/backend/internal/projects/service.go",
    "apps/backend/internal/projects/handlers.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/task/service/handoff_cascade.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/projects/model.go",
    "apps/backend/internal/projects/restore_test.go",
    "apps/web/components/navigation/app-nav-sheet.tsx",
    "apps/web/lib/state/slices/features/types.ts",
    "apps/web/src/app-shell.tsx",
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
    "docs/specs/projects/README.md",
    "docs/specs/projects/requirements/agent-projects.md",
    "docs/specs/projects/requirements/context-knowledge.md",
    "docs/specs/projects/system-design/agent-projects.md",
    "docs/specs/projects/system-design/context-knowledge.md",
    "docs/plans/agent-projects/plan.md",
    "docs/plans/agent-project-context-knowledge/plan.md"
  ],
  "scenarios": [
    {
      "id": "restore-reopen",
      "ac": [
        "AC-PROJECTS-WORKERS-001.1"
      ],
      "owner": "01-restore",
      "setup": "two remote-backed host checkouts",
      "action": "delegate twice, save notes and reload",
      "expected": "same histories and shared notes",
      "check": "TestProjectRestoreReopen and Playwright restore-reopen",
      "surfaces": [
        "desktop/restore-reopen",
        "phone/restore-reopen"
      ]
    },
    {
      "id": "restore-disabled",
      "ac": [
        "AC-PROJECTS-WORKERS-001.1"
      ],
      "owner": "01-restore",
      "setup": "existing project",
      "action": "disable flag and try direct access",
      "expected": "no entry or launch, Kanban and Office unaffected",
      "check": "TestProjectRestoreDisabled and Playwright restore-disabled",
      "surfaces": [
        "desktop/restore-disabled",
        "phone/restore-disabled"
      ]
    },
    {
      "id": "restore-upgrade",
      "ac": [
        "AC-PROJECTS-WORKERS-001.1"
      ],
      "owner": "01-restore",
      "setup": "old project database",
      "action": "upgrade each dialect and reopen",
      "expected": "stable membership and no duplicate migration",
      "check": "TestProjectRestoreUpgrade at service boundary",
      "surfaces": []
    }
  ]
}
```

## Verification

- AC-PROJECTS-WORKERS-001.1 `restore-reopen` with two remote-backed host checkouts. Delegate twice, save notes and reload. Expect same histories and shared notes. Verify via TestProjectRestoreReopen and Playwright restore-reopen.
- AC-PROJECTS-WORKERS-001.1 `restore-disabled` with existing project. Disable flag and try direct access. Expect no entry or launch, Kanban and Office unaffected. Verify via TestProjectRestoreDisabled and Playwright restore-disabled.
- AC-PROJECTS-WORKERS-001.1 `restore-upgrade` with old project database. Upgrade each dialect and reopen. Expect stable membership and no duplicate migration. Verify via TestProjectRestoreUpgrade at service boundary.

Capture before/after screenshots at 1440px and 390px for each rendered case. Record IDs, state transitions and redacted logs. Check the failure in Risks.

```bash
(cd apps/backend && go test -tags fts5 -count=1 ./internal/projects ./internal/backendapp ./internal/mcp/server ./internal/task/repository/sqlite)
(cd apps/web && pnpm test lib/state/slices/agent-projects && pnpm lint && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium e2e/tests/projects/)
(cd apps/web && pnpm e2e:run --host --project mobile-chrome e2e/tests/projects/)
python3 scripts/list-docs.py validate && python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- `apps/backend/internal/projects/workers.go`
- `apps/backend/internal/mcp/server/project_tools.go`
- `apps/web/e2e/tests/projects/agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/mobile-agent-projects.spec.ts`
- `apps/web/e2e/tests/projects/agent-projects-fixture.ts`
- `apps/backend/internal/mcp/scope/principal.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/common/config/config.go`
- `apps/backend/internal/projects/service.go`
- `apps/backend/internal/projects/handlers.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/task/service/handoff_cascade.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/projects/model.go`
- `apps/backend/internal/projects/restore_test.go`
- `apps/web/components/navigation/app-nav-sheet.tsx`
- `apps/web/lib/state/slices/features/types.ts`
- `apps/web/src/app-shell.tsx`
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
- `docs/specs/projects/README.md`
- `docs/specs/projects/requirements/agent-projects.md`
- `docs/specs/projects/requirements/context-knowledge.md`
- `docs/specs/projects/system-design/agent-projects.md`
- `docs/specs/projects/system-design/context-knowledge.md`
- `docs/plans/agent-projects/plan.md`
- `docs/plans/agent-project-context-knowledge/plan.md`

## Dependencies

None

## Risks

Lost membership leaks a project task onto a board. Inspect board and direct API after reload.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md).
Use the PR fixture and current task queue tests.

## Results

Merged the original Projects implementation from 7e976eb88eac into the
current task workspace. Reconciled the task hierarchy, queue identity,
feature toggles, project navigation and context storage. The Projects
package tests cover disabled mode, reopening and schema upgrades. The
original PR's QA notes describe the earlier build only.

PR review added atomic updates to coordinator repository attachments and
worker recovery when the project primary is outside the assigned subset.
The workspace storage tests cross-compiled for Windows amd64. The Git
pull tests passed with native paths for local commands and file URLs for
remotes. The repository picker and remote repository hook suites passed
with configured GitLab origin and port checks.
