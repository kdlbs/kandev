---
id: "03-settings-actions"
title: "Resolve blockers from Workflows settings"
status: done
wave: 3
depends_on: ["02-idle-entry"]
plan: "plan.md"
requirements:
  - REQ-TASKS-SYNC-BLOCKERS-001
system_design:
  - ../../specs/tasks/system-design/workflow-sync-blockers.md
acceptance_criteria:
  - AC-TASKS-SYNC-BLOCKERS-001.1
  - AC-TASKS-SYNC-BLOCKERS-001.2
  - AC-TASKS-SYNC-BLOCKERS-001.3
  - AC-TASKS-SYNC-BLOCKERS-001.4
---

# Task 03: Resolve blockers from Workflows settings

## Summary and scope

Render the groups, reuse Change workflow and archive confirmation, and refresh
through the workspace hook. Localize all copy per apps/web/LOCALIZATION.md and
docs/i18n.md. Update docs/public/workflow-sync.md through /docs-maintainer.

## Out of scope

Bulk actions and changes to provider selection or permanent step configuration.

## Acceptance

- In workflow-sync-status-banner.test.tsx add "renders same-name blockers by ID" covering links, legacy fallback and Prompt Sync. Extend use-workflow-sync.lifetime.test.tsx with "drops stale action results" covering workspace switches and failed refresh.
- In use-change-workflow-submit.test.ts add "submits idle entry only when selected" and check matching preview options in use-change-workflow.test.ts. Preserve ordinary callers.
- Pass both UI-01 flows in the plan with real task mutations, cancellation, retry and resync.

## ASCII UI preview

UI-01, Workflows settings after sync, criteria 1 through 4. Today the warning
only gives a name and count. The proposed warning scrolls with the page.

```text
Desktop
Build | old/build.yml | #a13f
[Review logs]                  [Move] [Archive]
[Check release]                [Move] [Archive]

Phone
Build | old/build.yml | #a13f
[Review logs]
[Move] [Archive]

Move form on both
Workflow [Build | new/build.yml v]
Step     [Review                v]
[x] Move without starting the agent
[Cancel]             [Change workflow]

Pending   [Review logs] [Moving...] [Archive disabled]
Error     Could not refresh tasks. [Retry]
Resolved  No blocking tasks left.  [Sync now]
```

Keep identity, linked titles, action order and a reachable submit button.
Paths and IDs are illustrative. Wrap long titles, use distinct ID prefixes,
stack controls on phones and reuse the full-height phone form. Verify keyboard
navigation, touch targets and focus return in the rendered scenarios below.

[Combined preview and rendered checks](plan.md#ascii-ui-preview)

## Verification

Run from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/workflow-sync-status-banner.test.tsx components/settings/workflow-sync-dialog.test.tsx hooks/domains/settings/use-workflow-sync.lifetime.test.tsx hooks/domains/settings/use-workflow-sync.fencing.test.tsx hooks/domains/settings/use-workflow-sync-blocker-actions.test.tsx hooks/domains/kanban/use-change-workflow{,-submit}.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/workflow/workflow-sync-blockers.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/workflow/mobile-workflow-sync-blockers.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Under apps/web, lib/types/workflow-sync.ts, components/settings/workflow-sync-{section,status-banner}.tsx,
hooks/domains/settings/use-workflow-sync.ts, components/task/change-workflow-dialog.tsx,
hooks/domains/kanban/use-change-workflow{,-submit}.ts, src/locales/*/{settings,task}.json,
the adjacent tests above and both E2E files in the plan.

## Dependencies

Task 02 must pass first.

## Risks

Settings may lack board cache entries. Resolve tasks and destinations from authoritative workspace reads.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/tasks/requirements/workflow-sync-blockers.md) and
[design](../../specs/tasks/system-design/workflow-sync-blockers.md), criteria 1, 2, 3, 4.

## Results

Done. Workflows settings renders each structured blocker group under its
matching warning index with workflow ID, source path, task links, Move and
Archive. Legacy/Prompt Sync warnings stay text-only. Move reuses Change workflow
with the idle option checked by default; the idle intent is always submitted,
so a destination edit that adds auto-start cannot launch an agent. The form
rejects stale source membership and refreshes. Archive re-reads the task after
confirmation, refuses to mutate a task that moved elsewhere, and forwards the
selected cascade choice. Pending, failure, refresh and publication states are
lifetime-fenced; dialogs close when their targets disappear; a resolved group
offers Sync now. All copy is localized in every supported locale and
`docs/public/workflow-sync.md` documents resolution. Vitest covers same-name
IDs, links, legacy/Prompt Sync fallback, stale workspace results, stale
membership, out-of-order reads, cascade payloads, idle submission, destination
policy changes and preview options. Chromium and mobile-chrome E2E flows pass
with real task mutations, cancellation, retry and resync.

Verification results: targeted Vitest 71 passed; `pnpm run lint` passed;
`pnpm run typecheck` passed; `pnpm run i18n:check` passed;
`python3 scripts/list-docs.py validate` passed;
`python3 scripts/lint-spec-files.py --all` passed; `git diff --check` passed;
Chromium and mobile-chrome E2E specs passed.

### Archive guard follow-up

`TestHTTPArchiveGuardSQLite` and `TestHTTPArchiveGuardPostgres` exercise the
HTTP handler and service against real databases. They cover incomplete and
malformed guards (400), changed workflows and timestamps (409 with
`task_version_conflict`), a missing handoff service (503), and matching
RFC3339Nano timestamps with and without descendants (200). A move or edit
injected immediately before the conditional write leaves the task active.
The move case also verifies that the child remains active.

With `KANDEV_TEST_POSTGRES_DSN` set for PostgreSQL 16, both database
variants passed as part of the following command from `apps/backend`.

```bash
go test -trimpath -tags fts5 ./internal/task/handlers ./internal/task/service -run 'Archive|Cascade' -count=1 -v
```

The guarded archive retry case passed on SQLite and PostgreSQL 16 with
`go test -trimpath -tags fts5 ./internal/task/handlers -run TestHTTPArchiveGuard -count=1 -v`.
After a child write fails, a fresh service rejects the stale guard and an
unguarded retry archives the child under the original root cascade ID.
