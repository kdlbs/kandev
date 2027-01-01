---
created: 2026-11-29
status: implemented
requirements:
  - REQ-TASKS-PORTABLE-PROFILE-001
system_design:
  - ../../specs/tasks/system-design/workflow-portable-profile-matching.md
legacy_specs: []
---

# Implementation Plan: Portable workflow profile matching by profile name

## Overview

Fix GitHub issue [#5571](https://github.com/kdlbs/kandev/issues/5571): add an
optional `profile_name` field to `AgentProfilePortable` so Workflow Sync and
portable import can distinguish profiles that share the same agent, model,
mode, and `config_options` (most notably multiple Dynamic profiles).

Deliver one small, vertical work order. No new envelope version, database
migration, or custom unmarshaling machinery is needed.

### Confirmed root cause

1. `AgentProfilePortable` (`apps/backend/internal/workflow/models/export.go`)
   carries only `agent_name`, `model`, `mode`, and `config_options`, and
   `buildAgentProfileResolver` (`apps/backend/internal/backendapp/services.go`)
   does not export `AgentProfile.Name`.
2. `portableProfileMatches`
   (`apps/backend/internal/backendapp/portable_profile_lookup.go`) compares
   only `AgentDisplayName`, `Model`, `Mode`, and `ConfigOptions`.
3. Every Dynamic agent profile
   (`apps/backend/internal/agent/settings/controller/profile_crud.go`,
   `createDynamicProfile`) has `AgentDisplayName: "Dynamic"`, `Model: ""`,
   `Mode: ""`, and empty `ConfigOptions`, so every Dynamic profile exports
   identically as `agent_name: Dynamic` with `config_options: {}`.
4. With two or more enabled global Dynamic profiles, `buildAgentProfileLookup`
   returns `Reason: "multiple matching profiles"`, and `preflightSyncProfiles`
   (`apps/backend/internal/workflow/service/sync_profile_preflight.go`) skips
   the entire workflow with a warning.

### Smallest reliable reproduction

Seed two enabled global Dynamic profiles (`Planning Route`, `Coding Route`) in
`backendapp` and call `buildAgentProfileLookup(repos)` with
`&wfmodels.AgentProfilePortable{AgentName: "Dynamic", ConfigOptions: &empty}`:
it returns `Reason: "multiple matching profiles"`, and `ApplySyncedWorkflows`
skips the workflow.

## Scope

### In scope

- Optional `profile_name` field on `AgentProfilePortable` and nested
  `run_code_review` `agent_profile` descriptors (keeping existing export
  versions 1, 2, and 3).
- Exporting `AgentProfile.Name` as `profile_name` for workflow-default, direct
  step, and review-action references.
- Exact, case-sensitive `profile_name` matching in `portableProfileMatches`
  when `profile_name` is non-empty (files without it keep today's behavior).
- Including `profile_name` in browser import binding equality
  (`samePortableProfile`), web `AgentProfilePortable` types, and the
  `RequestedProfileDetails` row on desktop and phone.
- Updating `docs/public/workflow-import-export.md` and
  `docs/public/workflow-sync.md`.

### Out of scope

- Bumping the portable export envelope to a new version (unlike
  `config_options`, omitted `profile_name` already means unconstrained; no new
  version is needed).
- Changing Dynamic profile routing, creating or renaming profiles during
  import/sync, or changing automation YAML export.
- Database migrations or new sync UI controls.

## Technical approach

This is the simplest sufficient change (~10 lines of production code across 6
files):

1. **`apps/backend/internal/workflow/models/export.go`:**
   - Add `ProfileName string` with
     `json:"profile_name,omitempty" yaml:"profile_name,omitempty"` to
     `AgentProfilePortable`.
   - In `validatePortableProfile`, reject whitespace-only `ProfileName`
     (`p.ProfileName != "" && strings.TrimSpace(p.ProfileName) == ""`).
   - In `ConvertReviewProfileToPortable`, include
     `"profile_name": portable.ProfileName` when `portable.ProfileName != ""`.
2. **`apps/backend/internal/backendapp/services.go`:**
   - In `buildAgentProfileResolver`, set `ProfileName: profile.Name`.
3. **`apps/backend/internal/backendapp/portable_profile_lookup.go`:**
   - In `portableProfileMatches`, add
     `(descriptor.ProfileName == "" || p.Name == descriptor.ProfileName)`.
4. **`apps/backend/internal/workflow/service/import_profile_selection.go`:**
   - In `samePortableProfile`, add `a.ProfileName != b.ProfileName`.
5. **`apps/web/lib/types/http.ts` &
   `apps/web/app/settings/workspace/workflow-import-profile-selection.tsx`:**
   - Add `profile_name?: string` to `AgentProfilePortable`.
   - In `RequestedProfileDetails`, prefix `${requested.profile_name} · ` when
     `requested.profile_name` is non-empty.
6. **`docs/public/workflow-import-export.md` & `docs/public/workflow-sync.md`:**
   - Document optional `profile_name`, Dynamic profile disambiguation, and
     omitting `profile_name` for name-agnostic files.

### Compatibility matrix

| Consumer / file shape       | `profile_name` absent                                | `profile_name` present                                                                              | Invalid / duplicate                      |
| --------------------------- | ---------------------------------------------------- | --------------------------------------------------------------------------------------------------- | ---------------------------------------- |
| Existing v1 / v2 / v3 files | Unchanged (ignores profile name)                     | Exact case-sensitive match on `AgentProfile.Name`                                                   | Whitespace-only rejected by `Validate()` |
| Workflow Sync               | Unchanged (unique binds; 0 or >1 skips with warning) | Unique name + fields binds; 0, renamed, or duplicate skips workflow with warning                    | Existing workflow untouched              |
| Browser import              | Unchanged (auto-match or picker)                     | Auto-matches unique name; picker shows `profile_name` when unmatched; binding checks `profile_name` | 400 on descriptor mismatch               |
| Raw YAML & MCP import       | Unchanged                                            | Filters by exact `profile_name`; oldest tie-break if duplicate names exist                          | Unmatched leaves profile unset           |

## ASCII UI preview

### UI-01: Unmatched step requested profile row

Entry point: **Settings > Workspaces > Workflows > Import** after previewing a
workflow with unmatched direct step profiles (shared `SelectionRow` inside the
desktop `Dialog` and phone `Drawer`).

#### Before (two unmatched Dynamic steps look identical)

```text
+----------------------------------------------------------+
| Plan                                                     |
| Requested profile: Dynamic . Not set . Not set           |
| [ Select a profile                                  v ]  |
+----------------------------------------------------------+
| Implement                                                |
| Requested profile: Dynamic . Not set . Not set           |
| [ Select a profile                                  v ]  |
+----------------------------------------------------------+
```

#### After (when `requested_profile.profile_name` is present)

```text
+----------------------------------------------------------+
| Plan                                                     |
| Requested profile: Planning Route . Dynamic . Not set    |
| . Not set                                                |
| [ Select a profile                                  v ]  |
+----------------------------------------------------------+
| Implement                                                |
| Requested profile: Coding Route . Dynamic . Not set      |
| . Not set                                                |
| [ Select a profile                                  v ]  |
+----------------------------------------------------------+
```

- **Composition and mobile parity:** Content-only update inside the existing
  `RequestedProfileDetails` inline text span. Nearest shipped mobile exemplar:
  `MobileProfileSelection` in
  `apps/web/app/settings/workspace/workflow-import-profile-selection.tsx`
  (inset full-height `Drawer`, fixed header/footer, single internal vertical
  scroll owner, 44 px minimum touch targets, zero horizontal overflow). When
  `profile_name` is absent, the rendered line is unchanged.
- **Structural requirements:** Prefix `requested.profile_name` before
  `agent_name` when present; omit when absent; no new controls or overflow.
- **Illustrative details:** Step and route names and ASCII dot separators (real
  UI uses `·` and existing localized strings).
- **Criteria and checks:** Covers `AC-TASKS-PORTABLE-PROFILE-001.10`; verified
  by `workflow-import-profile-selection.test.tsx`, Chromium
  `workflow-import-export.spec.ts`, and Mobile Chrome
  `mobile-workflow-import-export.spec.ts`.

## Tests

| Acceptance criteria | Test file and cases                                                                                                                                                                                                                                                                                                                        |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `001.8`, `001.10`   | `apps/backend/internal/workflow/models/export_profile_name_test.go`: round-trip `profile_name` on workflow default, step, and review action; reject whitespace-only `profile_name`; keep files without `profile_name` valid                                                                                                                |
| `001.8`             | `apps/backend/internal/workflow/models/export_profile_name_test.go`: `ConvertReviewProfileToPortable` emits `profile_name` when set and omits when empty                                                                                                                                                                                   |
| `001.8`, `001.9`    | `apps/backend/internal/backendapp/agent_profile_options_test.go`: `buildAgentProfileResolver` exports `profile_name`; `buildAgentProfileLookup` disambiguates two Dynamic profiles by `profile_name`, rejects wrong case or renamed bound profile, preserves uniquely matching disabled binding, and reports ambiguity for duplicate names |
| `001.9`             | `apps/backend/internal/workflow/service/sync_profile_preflight_test.go`: sync binds two Dynamic steps by `profile_name`, skips only affected workflow on missing/duplicate name, and recovers                                                                                                                                              |
| `001.5`, `001.10`   | `apps/backend/internal/workflow/service/import_profile_selection_test.go`: `samePortableProfile` checks `ProfileName`; preview/raw/review import pass `profile_name` to lookup                                                                                                                                                             |
| `001.10`            | `apps/web/app/settings/workspace/workflow-import-profile-selection.test.tsx`: `RequestedProfileDetails` renders `profile_name` on desktop and phone when present and keeps existing text when absent                                                                                                                                       |

All identifiers have prefix `AC-TASKS-PORTABLE-PROFILE-`.

## E2E tests

- `apps/web/e2e/tests/workflow/workflow-sync-gitlab.spec.ts` (project
  `chromium`): seed two enabled Dynamic profiles via
  `apiClient.createDynamicAgentProfile`, sync a workflow routing steps to each
  via `profile_name`, verify both step bindings, then verify ambiguity warning
  when `profile_name` is omitted (`AC-TASKS-PORTABLE-PROFILE-001.8`, `.9`).
- `apps/web/e2e/tests/workflow/workflow-import-export.spec.ts` (project
  `chromium`): verify exported YAML includes `profile_name`, browser import
  auto-matches a uniquely named Dynamic profile, and an unmatched
  `profile_name` displays in the picker and persists after selection
  (`AC-TASKS-PORTABLE-PROFILE-001.8`, `.9`, `.10`).
- `apps/web/e2e/tests/workflow/mobile-workflow-import-export.spec.ts` (project
  `mobile-chrome`): verify the phone Drawer renders the requested
  `profile_name` with zero horizontal overflow and >= 44 px touch targets
  (`AC-TASKS-PORTABLE-PROFILE-001.10`).

## Work orders

- [x] [Task 01: Match portable workflow profiles by profile name](task-01-portable-profile-name-matching.md)

## Verification results

Implemented and verified on 2026-11-29:

- Backend: `go test -trimpath ./internal/workflow/models ./internal/workflow/service ./internal/workflow/handlers ./internal/mcp/handlers ./internal/workflowsync -count=1` passed.
- Backend: `go test -trimpath ./internal/backendapp -run 'TestAgentProfile|TestBuildAgentProfileMatcher|TestWorkflowImportProfileCatalog' -count=1` passed.
- Web unit: Vitest for `workflow-import-profile-selection.test.tsx`, `use-workflow-import.test.ts`, and `workflow-sync-status-banner.test.tsx` passed (28 tests).
- Web: `pnpm run typecheck` and `pnpm run lint` passed; Prettier check passed on changed files.
- Builds: `make build-web` and `make build-backend` passed.
- Playwright: `chromium` `workflow-import-export.spec.ts` passed (10 tests), `chromium` `workflow-sync-gitlab.spec.ts` passed (7 tests), and `mobile-chrome` `mobile-workflow-import-export.spec.ts` passed (2 tests).
- Go lint: `bash scripts/lint-go-changed` reported 0 issues on the changed Go files.
- Docs: `node --test scripts/validate-public-docs.test.mjs`, `node scripts/validate-public-docs.mjs`, `python3 scripts/list-docs.py validate`, and `python3 scripts/lint-spec-files.py --all` passed.
- `git diff --check` passed.

Review remediation: fixed an E2E poll race in `workflow-import-export.spec.ts` (undefined initial IDs plus dialog-close wait) and aligned the test-file references in this plan and the work order; re-ran web lint, typecheck, the 10-test chromium import/export spec, and `git diff --check` successfully.

## Risks

- Because exports include `profile_name`, importing or syncing an exported file
  into another workspace with different local profile names will show the
  browser picker or a sync warning until local names match or `profile_name` is
  removed from the YAML.
- Older binaries (such as v0.104.0) ignore unknown YAML fields in version 3:
  with two or more Dynamic profiles they still safely fail as ambiguous, while
  an install with a single differently named profile would ignore
  `profile_name` until upgraded.
