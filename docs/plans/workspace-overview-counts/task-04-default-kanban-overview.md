---
id: "04-default-kanban-overview"
title: "Default Kanban overview"
status: done
wave: 4
depends_on:
  - "03-picker-overview"
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKSPACE-OVERVIEW-COUNTS-001
acceptance_criteria:
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.2
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.4
  - AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.6
system_design:
  - ../../specs/tasks/system-design/workspace-overview-counts.md
---

# Default Kanban overview

Status: done

Deliver AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1, .2, .4 and .6.

1. Separate overview registration from the Integrated Control flag. Preserve the
   browser session guard and organization access checks. Scope the overview
   collection to Kanban and enforce that scope on its per-workspace detail read.
   Keep the shared running-task badge available for both workspace types.
2. Expose Kanban overview from the desktop and phone picker with two eligible
   boards. Preserve the URL, refresh, original task links and localized labels.
   Keep coordinator navigation and the Office activity projection under their
   existing flags.
3. Exercise an isolated instance with zero, one and two boards, one board plus
   one Office, and two boards plus one Office. Test direct navigation and switching
   organizations with a pending read. With Integrated Control off, confirm that
   the broader dashboard remains gated and the eligible overview opens. Verify
   both picker layouts, backend access, and public setup instructions.

The [dashboard layout work order](task-05-actionable-kanban-overview.md) uses the eligible boards established here.

## Results

- Overview count and per-workspace detail routes are registered in both Integrated Control flag states with the existing browser-session and organization access checks. Overview rows and counts include only Kanban workspaces using the empty native `office_workflow_id` default; Office workspaces stay in the shared running-task counts and return 404 from the Kanban detail read.
- The desktop and phone workspace picker offers Kanban overview with two readable Kanban workspaces independently of the Integrated Control flag. Office workspaces do not count toward the threshold, and the broader dashboard and coordinator navigation keep their flags. The `/control/workspace-overview` deep link resolves independently of the coordinator and Integrated Control gates and shows Kanban-specific minimum copy with fewer than two boards.
- Focused backend tests cover route readiness in both flag states, Office exclusion, Kanban-only detail reads, authorization, running counts keeping Office workspaces, and access errors. Component, hook, and route tests cover the picker threshold, minimum state, pending-read scope changes, and late response rejection. Desktop and phone browser scenarios cover the picker entry, Office exclusion, direct navigation, activity scope, and the gated dashboard.
- Public setup instructions in `docs/public/use-kandev.md` describe the default picker entry, Kanban-only threshold, quiet and partial states, running summary, and Office activity scope. Public documentation validation passed.
- The authorized planning handoff recorded in `plan.md#kanban-overview-delivery` supersedes the original Integrated Control gate and picker eligibility criteria (`AC-TASKS-WORKSPACE-OVERVIEW-COUNTS-001.1` and `.6`). The broader Integrated Control dashboard keeps its flag.
- Verification: `go test -trimpath ./internal/task/repository/sqlite -run '^TestWorkspaceOverview' -count=1`; `go test -trimpath -race ./internal/task/service -run '^TestWorkspaceOverview' -count=1`; `go test -trimpath ./internal/backendapp -run '^TestWorkspace(Overview|RunningTaskCounts)' -count=1`; `go run ./cmd/sqlguard ./internal`; changed-file Go lint (`0 issues`); `bash scripts/lint-go-changed ...`. Web: `pnpm exec vitest run` on the 11 related suites (109 tests passed); `pnpm run lint`; `pnpm run typecheck`; `pnpm run i18n:check`; `pnpm run i18n:ratchet`. Managed browser runs: `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project chromium e2e/tests/coordinator/integrated-control.spec.ts -- --retries=0` (11 passed) and `CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/coordinator/mobile-integrated-control.spec.ts -- --retries=0` (11 passed). Documentation: `python3 scripts/plan.py validate docs/plans/workspace-overview-counts`, `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, `git diff --check`. The final review reran both SQLite and PostgreSQL 18.6 repository cases, workspace authorization service cases, and browser route checks successfully.
