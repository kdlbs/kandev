---
id: "01-portable-profile-name-matching"
title: "Match portable workflow profiles by profile name"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-PORTABLE-PROFILE-001
acceptance_criteria:
  - AC-TASKS-PORTABLE-PROFILE-001.1
  - AC-TASKS-PORTABLE-PROFILE-001.2
  - AC-TASKS-PORTABLE-PROFILE-001.3
  - AC-TASKS-PORTABLE-PROFILE-001.5
  - AC-TASKS-PORTABLE-PROFILE-001.8
  - AC-TASKS-PORTABLE-PROFILE-001.9
  - AC-TASKS-PORTABLE-PROFILE-001.10
system_design:
  - ../../specs/tasks/system-design/workflow-portable-profile-matching.md
---

# Task 01: Match portable workflow profiles by profile name

## Summary

Add optional `profile_name` to `AgentProfilePortable` and nested
`run_code_review` descriptors without changing the export version, export
`AgentProfile.Name`, match exact case-sensitive `profile_name` when present in
`portableProfileMatches` and `samePortableProfile`, display requested
`profile_name` in the browser import picker, and update public documentation.

## In scope

- Add `ProfileName string` (`json:"profile_name,omitempty" yaml:"profile_name,omitempty"`)
  to `AgentProfilePortable`, reject whitespace-only `ProfileName` in
  `validatePortableProfile`, and emit `"profile_name"` in
  `ConvertReviewProfileToPortable` when non-empty.
- Populate `ProfileName: profile.Name` in `buildAgentProfileResolver`
  (`apps/backend/internal/backendapp/services.go`) and enforce
  `(descriptor.ProfileName == "" || p.Name == descriptor.ProfileName)` in
  `portableProfileMatches`
  (`apps/backend/internal/backendapp/portable_profile_lookup.go`).
- Compare `ProfileName` in `samePortableProfile`
  (`apps/backend/internal/workflow/service/import_profile_selection.go`).
- Add `profile_name?: string` to `AgentProfilePortable` in
  `apps/web/lib/types/http.ts` and prefix `requested.profile_name` in
  `RequestedProfileDetails`
  (`apps/web/app/settings/workspace/workflow-import-profile-selection.tsx`).
- Add focused TDD unit/integration regressions, Chromium and Mobile Chrome E2E
  coverage, and public doc updates.

## Out of scope

- Adding a new portable export version, changing Dynamic routing, modifying
  automation YAML export, or adding database migrations.

## Acceptance

1. Exports include `profile_name` on workflow-default, direct step, and
   `run_code_review` descriptors when the profile has a name; files without
   `profile_name` keep existing behavior; whitespace-only `profile_name` is
   rejected.
2. Two or more enabled Dynamic profiles (and identical-configuration concrete
   profiles) resolve unambiguously by exact case-sensitive `profile_name` in
   Workflow Sync, browser import, raw YAML import, and MCP import; missing,
   renamed, or duplicate names trigger the existing safe sync warning without
   modifying the affected workflow.
3. Browser import checks `profile_name` in submitted bindings and shows
   `requested.profile_name` on desktop and phone selection rows when present,
   with passing desktop and mobile Playwright E2E tests and updated public docs.

## ASCII UI preview

Relevant excerpt of **UI-01: Unmatched step requested profile row** (see
[plan.md](plan.md#ascii-ui-preview) for before/after and full mobile parity
notes; covers `AC-TASKS-PORTABLE-PROFILE-001.10`):

```text
+----------------------------------------------------------+
| Plan                                                     |
| Requested profile: Planning Route . Dynamic . Not set    |
| . Not set                                                |
| [ Select a profile                                  v ]  |
+----------------------------------------------------------+
```

Desktop `Dialog` and phone `Drawer` share `RequestedProfileDetails` without
changing controls, height, scroll ownership, or copy keys.

## Verification

Write the failing regression tests first, confirm the expected pre-fix failure,
implement the minimal fix, rebuild web/backend assets before Playwright E2E,
and run every command below from the repository root:

```bash
(cd apps/backend && go test -trimpath ./internal/workflow/models ./internal/workflow/service ./internal/workflow/handlers ./internal/mcp/handlers ./internal/workflowsync -count=1)
(cd apps/backend && go test -trimpath ./internal/backendapp -run 'TestAgentProfile|TestBuildAgentProfileMatcher|TestWorkflowImportProfileCatalog' -count=1)
(cd apps/web && pnpm exec vitest run app/settings/workspace/use-workflow-import.test.ts app/settings/workspace/workflow-import-profile-selection.test.tsx components/settings/workflow-sync-status-banner.test.tsx)
(cd apps/web && pnpm run typecheck)
make build-web && make build-backend
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-sync-gitlab.spec.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/workflow/workflow-import-export.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/workflow/mobile-workflow-import-export.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Also run `bash scripts/lint-go-changed <changed-go-files>` from the repository
root with the actual changed Go files. If running in a fresh worktree without
`apps/node_modules`, run `(cd apps && pnpm install --frozen-lockfile)` first.

## Files likely touched

- `apps/backend/internal/workflow/models/export.go`
- `apps/backend/internal/workflow/models/export_profile_name_test.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/backendapp/portable_profile_lookup.go`
- `apps/backend/internal/backendapp/agent_profile_options_test.go`
- `apps/backend/internal/workflow/service/import_profile_selection.go`
- `apps/backend/internal/workflow/service/import_profile_selection_test.go`
- `apps/backend/internal/workflow/service/sync_profile_preflight_test.go`
- `apps/web/lib/types/http.ts`
- `apps/web/app/settings/workspace/workflow-import-profile-selection.tsx`
- `apps/web/app/settings/workspace/workflow-import-profile-selection.test.tsx`
- `apps/web/e2e/tests/workflow/workflow-sync-gitlab.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-import-export.spec.ts`
- `apps/web/e2e/tests/workflow/mobile-workflow-import-export.spec.ts`
- `docs/public/workflow-import-export.md`
- `docs/public/workflow-sync.md`
- `docs/plans/workflow-portable-profile-name-matching/plan.md` and this work order

## Dependencies

None.

## Risks

- Review-action descriptors round-trip through `map[string]any`; omit
  `"profile_name"` when empty so empty strings are never emitted.
- Rebuild both web and backend assets before running Playwright E2E so E2E
  exercises the updated code.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-portable-profile-matching.md)
- [System design](../../specs/tasks/system-design/workflow-portable-profile-matching.md)
- [Prior version 3 plan](../workflow-portable-profile-matching/plan.md)
- `apps/backend/AGENTS.md`, `apps/web/AGENTS.md`, `/tdd`, `/mobile-parity`, `/e2e`, and `/docs-maintainer`

## Results

Implemented and verified on 2026-11-29:

- `AgentProfilePortable` carries optional `profile_name`, rejected when whitespace-only, and `ConvertReviewProfileToPortable` emits it only when non-empty.
- Export resolves `AgentProfile.Name`; import and sync match it exactly and case-sensitively alongside agent, model, mode, and version 3 options; browser binding equality includes it.
- Browser import shows the requested name on desktop and phone rows without new controls or copy keys.
- Targeted backend suites, `internal/backendapp` profile tests, web Vitest, typecheck, lint, both builds, all three Playwright specs, Go changed-file lint, public-doc validation, spec linting, and `git diff --check` passed. Exact commands and counts are in [plan.md](plan.md#verification-results).
