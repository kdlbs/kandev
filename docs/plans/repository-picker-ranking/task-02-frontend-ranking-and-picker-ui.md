---
id: "02-frontend-ranking-and-picker-ui"
specification_version: 1
title: "Frontend recency state, ranking engine, and unified picker UI"
status: done
wave: 2
depends_on:
  - "01-backend-recency-and-activity"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-REPO-PICKER-RANKING-001
  - REQ-TASKS-REPO-PICKER-RANKING-002
  - REQ-TASKS-REPO-PICKER-RANKING-003
  - REQ-TASKS-REPO-PICKER-RANKING-004
acceptance_criteria:
  - AC-TASKS-REPO-PICKER-RANKING-001.1
  - AC-TASKS-REPO-PICKER-RANKING-001.2
  - AC-TASKS-REPO-PICKER-RANKING-001.3
  - AC-TASKS-REPO-PICKER-RANKING-001.4
  - AC-TASKS-REPO-PICKER-RANKING-001.5
  - AC-TASKS-REPO-PICKER-RANKING-002.1
  - AC-TASKS-REPO-PICKER-RANKING-002.2
  - AC-TASKS-REPO-PICKER-RANKING-002.3
  - AC-TASKS-REPO-PICKER-RANKING-002.4
  - AC-TASKS-REPO-PICKER-RANKING-003.2
  - AC-TASKS-REPO-PICKER-RANKING-003.5
  - AC-TASKS-REPO-PICKER-RANKING-004.3
  - AC-TASKS-REPO-PICKER-RANKING-004.4
system_design:
  - ../../specs/tasks/system-design/repository-picker-ranking.md
---

# Task 02: Frontend recency state, ranking engine, and unified picker UI

## Summary

Hydrate and synchronize per-user repository recency in the web store, preserve
provider activity timestamps on remote repositories, implement the pure
relevance-and-recency ranking engine using backend `managed_clone` /
`task_worktree` flags and canonical host normalization, and update
`RepositoryPicker` to render one unified interleaved list across New Task, New
Subtask, and Add Workspace Sources on desktop and phone.

## In scope

- Add TypeScript wire types (`Repository.last_used_at`,
  `Repository.managed_clone`, `Repository.task_worktree` in `lib/types/http.ts`;
  `GitLabProject.last_activity_at` in `lib/types/gitlab.ts`;
  `RemoteRepository.activityAt`; `RepositoryRecentUseApiRecord`) and
  `lib/api/domains/repository-recent-use-api.ts`. Reuse existing
  `AccessibleRepo.pushed_at` in `apps/web/lib/api/domains/github-api.ts`.
- Add revision-gated `repositoryRecentUse` state slice in
  `apps/web/lib/state/slices/settings/`, boot hydration in `hydrator.ts`, and
  WS update handling in `apps/web/lib/ws/handlers/users.ts`.
- Preserve GitHub `pushed_at` (`github-api.ts`), GitLab `last_activity_at`, and
  opportunistic plugin timestamps onto `RemoteRepository.activityAt` in
  `remote-repository-sources.ts`.
- Implement `task-create-dialog-repository-picker-ranking.ts`:
  - Exclude `managed_clone` / `task_worktree` rows from `Local` candidates via
    backend flags only (no hardcoded path regex), keeping real user checkouts
    (including those with provider metadata) in `Local`.
  - Index all workspace repositories (including `managed_clone` rows) with
    canonical host normalization (`github` -> `github.com`, `gitlab` ->
    `gitlab.com`, lowercased URL host, no userinfo) so legacy empty-host rows
    retain remote recency.
  - Rank by 5-tier search relevance -> 5-group recency tuple (`0` user recent,
    `1` workspace `last_used_at`, `2` remote `activityAt` including remotes
    matching unused registered workspace repos, `3` unused registered repos by
    `updated_at`/`created_at` desc, `4` discovered/timestamp-less) -> name ->
    source -> key.
- Update `task-create-dialog-repository-picker.tsx` and
  `task-create-dialog-repository-picker-results.tsx` to read
  `repositoryRecentUse` from Zustand using `workspaceId` (with non-blocking
  fallback GET if unloaded) and render `UnifiedChoiceList` in ranked order
  across every picker entry point:
  - `WorkspaceSourceMenuContent` (desktop & phone New Task / New Subtask),
  - `MobileMixedRepositoryChips` (phone bottom sheet via `WorkspaceSourceMenuContent`),
  - `WorkspaceRepositoryPicker` / `AddRepositoryPicker` (existing-task Add
    Workspace Sources, passing the task's `workspaceId`).
  Preserve `data-testid` attributes, `AlreadyAddedMarker`, remote-origin
  inspection, loading/empty/error states, and keyboard focus roving.

## Out of scope

- Backend storage/API/discovery changes (owned by Task 01).
- Playwright E2E browser suites (owned by Task 03).
- Reordering automatic color-rule pickers or settings repository tables.

## Acceptance

- In `All sources`, local and remote repositories render interleaved in a
  single list ordered by relevance tier (when searching) then per-user recency,
  workspace `last_used_at`, provider `activityAt`, unused registered
  `updated_at`/`created_at`, and deterministic name/source fallback across all
  three entry points (New Task, New Subtask, Add Workspace Sources).
- Backend-flagged `managed_clone` and `task_worktree` rows do not appear as
  `Local` choices, while their recency still ranks the matching remote rows
  (including legacy rows with empty `provider_host`); real user checkouts with
  provider metadata remain in `Local` and remain searchable by path in tier 4.
- Boot hydration, WS `user.repository_recent_use.updated`, and stale-revision
  rejection work cleanly, and deleted/missing remembered repository IDs are
  ignored without breaking picker rendering, remote-origin mode, or keyboard /
  mobile behavior.

## ASCII UI preview

See combined desktop and phone previews in [plan.md](plan.md#ascii-ui-preview)
(`UI-01` and `UI-02`). Key unified list excerpt (`AC-TASKS-REPO-PICKER-RANKING-001.1`,
`002.1`, `004.3`):

```text
+---------------------------------------------------------------+
| [ kandev                         ] [ All sources v ] [ (R) ]  | <-- fixed
+---------------------------------------------------------------+
| [GH] kdlbs/kandev                                      GitHub | <-- Tier 0 exact (no dup Local)
|      github.com                                               |
| [GH] kdlbs/kandev-plugin-voice                         GitHub | <-- Tier 1 prefix (recent)
|      github.com                                               |
| [PC] kandev-plugin-cloudflare                           Local | <-- Tier 1 prefix (real checkout)
|      /root/kandev-plugin-cloudflare                           |
| [GH] kdlbs/kandev-plugin-petdex                        GitHub | <-- Tier 1 prefix
|      github.com                                               |
+---------------------------------------------------------------+
```

Phone uses the same unified list inside the existing `MobilePickerSheet` with
`min-h-11` (`>= 44px`) rows and `max-h-[45dvh]` single scroll container.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/types/http.ts",
    "apps/web/lib/types/gitlab.ts",
    "apps/web/lib/types/http-repository-recent-use.ts",
    "apps/web/lib/types/backend.ts",
    "apps/web/lib/repository-recent-use.ts",
    "apps/web/lib/api/domains/github-api.ts",
    "apps/web/lib/api/domains/repository-recent-use-api.ts",
    "apps/web/lib/state/app-state-types.ts",
    "apps/web/lib/state/default-state.ts",
    "apps/web/lib/state/store-overrides.ts",
    "apps/web/lib/state/store-reexports.ts",
    "apps/web/lib/state/slices/index.ts",
    "apps/web/lib/state/hydration/hydrator.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/state/slices/settings/settings-slice.ts",
    "apps/web/lib/state/slices/settings/repository-recent-use.test.ts",
    "apps/web/lib/ws/handlers/users.ts",
    "apps/web/lib/ws/handlers/users.test.ts",
    "apps/web/hooks/domains/integrations/use-remote-repositories.ts",
    "apps/web/hooks/domains/integrations/remote-repository-sources.ts",
    "apps/web/hooks/domains/integrations/remote-repository-sources.test.ts",
    "apps/web/components/task-create-dialog-repository-picker-ranking.ts",
    "apps/web/components/task-create-dialog-repository-picker-ranking.test.ts",
    "apps/web/components/task-create-dialog-repository-picker-results.tsx",
    "apps/web/components/task-create-dialog-repository-picker.tsx",
    "apps/web/components/task-create-dialog-repository-picker.test.tsx",
    "apps/web/components/task/add-workspace-sources/workspace-repository-picker.tsx",
    "apps/web/components/task/add-workspace-sources/add-workspace-sources-dialog.tsx",
    "apps/web/components/task/new-subtask-dialog.tsx"
  ],
  "scenarios": [
    {
      "id": "ranking-identity-and-flag-hygiene",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.1",
        "AC-TASKS-REPO-PICKER-RANKING-001.2",
        "AC-TASKS-REPO-PICKER-RANKING-001.3",
        "AC-TASKS-REPO-PICKER-RANKING-001.4",
        "AC-TASKS-REPO-PICKER-RANKING-002.1",
        "AC-TASKS-REPO-PICKER-RANKING-002.2",
        "AC-TASKS-REPO-PICKER-RANKING-002.3",
        "AC-TASKS-REPO-PICKER-RANKING-003.5",
        "AC-TASKS-REPO-PICKER-RANKING-004.3",
        "AC-TASKS-REPO-PICKER-RANKING-004.4"
      ],
      "owner": "02-frontend-ranking-and-picker-ui",
      "setup": "Construct user local checkouts (including one with provider metadata), managed_clone and task_worktree workspace repos (including a legacy GitHub/GitLab row with empty provider_host), an unused registered workspace repo matching a remote with activityAt, an unused registered local repo with updated_at, discovered local repos, and remote GitHub/GitLab/plugin repos with user recent IDs, workspace last_used_at, and unknown deleted IDs.",
      "action": "Evaluate unified ranking with empty query, query 'kandev', segment query, user-path query, and single-source filters.",
      "expected": "Managed clones and task worktrees are excluded from Local choices while their recency (including empty-host legacy rows) ranks the corresponding remote rows; real user checkouts remain in Local; a remote matching an unused registered workspace repo with activityAt ranks in group 2 ahead of unused registered group 3 (ordered by updated_at/created_at desc before name); query 'kandev' puts exact/prefix name matches first, breaks ties by recency, keeps user-owned path matches at tier 4, and ignores unknown IDs.",
      "check": "Run Vitest on task-create-dialog-repository-picker-ranking.test.ts.",
      "surfaces": []
    },
    {
      "id": "store-hydration-and-ws-revision-gating",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-003.2",
        "AC-TASKS-REPO-PICKER-RANKING-003.5"
      ],
      "owner": "02-frontend-ranking-and-picker-ui",
      "setup": "Initialize app store with boot payload and WebSocket user handler.",
      "action": "Hydrate repositoryRecentUse, dispatch newer and stale user.repository_recent_use.updated events, and test missing boot payload fallback.",
      "expected": "Newer revisions replace workspace records, stale revisions are ignored, and missing boot payload leaves loaded=false without error.",
      "check": "Run Vitest on repository-recent-use.test.ts and users.test.ts.",
      "surfaces": []
    },
    {
      "id": "unified-picker-component-behavior",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.1",
        "AC-TASKS-REPO-PICKER-RANKING-001.5",
        "AC-TASKS-REPO-PICKER-RANKING-002.4"
      ],
      "owner": "02-frontend-ranking-and-picker-ui",
      "setup": "Render RepositoryPicker (combinedSources and AddRepositoryPicker with workspaceId) with mixed local and remote repos, store-hydrated user recency, remoteOriginMode, loading/error states, and already-added rows.",
      "action": "Inspect rendered DOM order, type queries, switch source filters, test ArrowDown/ArrowUp roving focus, and paste a remote URL.",
      "expected": "DOM interleaves local and remote options in ranked order using store recency for workspaceId, keeps test IDs, AlreadyAddedMarker, remote-origin disabled/ready states, URL paste submit, error/loading feedback, and roving keyboard focus.",
      "check": "Run Vitest on task-create-dialog-repository-picker.test.tsx.",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk frontend failures: legacy workspace rows with empty `provider_host`
losing recency after `managed_clone` exclusion, or unified rendering breaking
keyboard focus roving, remote-origin clone inspection, or `AddRepositoryPicker`
store wiring. Run targeted Vitest suites plus TypeScript typecheck.

```bash
set -euo pipefail
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web test -- components/task-create-dialog-repository-picker-ranking.test.ts components/task-create-dialog-repository-picker.test.tsx lib/state/slices/settings/repository-recent-use.test.ts lib/ws/handlers/users.test.ts hooks/domains/integrations/remote-repository-sources.test.ts)
(cd apps && pnpm --filter @kandev/web exec tsc --noEmit)
```

## Files likely touched

- `apps/web/lib/types/http.ts`
- `apps/web/lib/types/gitlab.ts`
- `apps/web/lib/types/http-repository-recent-use.ts`
- `apps/web/lib/types/backend.ts`
- `apps/web/lib/repository-recent-use.ts`
- `apps/web/lib/api/domains/repository-recent-use-api.ts`
- `apps/web/lib/state/app-state-types.ts`
- `apps/web/lib/state/default-state.ts`
- `apps/web/lib/state/store-overrides.ts`
- `apps/web/lib/state/store-reexports.ts`
- `apps/web/lib/state/slices/index.ts`
- `apps/web/lib/state/hydration/hydrator.ts`
- `apps/web/lib/state/slices/settings/types.ts`
- `apps/web/lib/state/slices/settings/settings-slice.ts`
- `apps/web/lib/state/slices/settings/repository-recent-use.test.ts`
- `apps/web/lib/ws/handlers/users.ts`
- `apps/web/lib/ws/handlers/users.test.ts`
- `apps/web/hooks/domains/integrations/use-remote-repositories.ts`
- `apps/web/hooks/domains/integrations/remote-repository-sources.ts`
- `apps/web/hooks/domains/integrations/remote-repository-sources.test.ts`
- `apps/web/components/task-create-dialog-repository-picker-ranking.ts`
- `apps/web/components/task-create-dialog-repository-picker-ranking.test.ts`
- `apps/web/components/task-create-dialog-repository-picker-results.tsx`
- `apps/web/components/task-create-dialog-repository-picker.tsx`
- `apps/web/components/task-create-dialog-repository-picker.test.tsx`
- `apps/web/components/task/add-workspace-sources/workspace-repository-picker.tsx`

## Dependencies

- `01-backend-recency-and-activity`

## Risks

- Provider-to-workspace matching must normalize default hosts (`github.com` /
  `gitlab.com`) without matching across different hosts or scopes.
- Switching `RepositoryPickerResults` to a unified list must keep
  `useRepositoryCloneSource` receiving only local candidates and showing inline
  remote loading spinners cleanly when local rows are already visible.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/repository-picker-ranking.md`
- `docs/specs/tasks/system-design/repository-picker-ranking.md`
- `apps/web/lib/api/domains/github-api.ts`
- `apps/web/components/task-create-dialog-repository-picker.tsx`
- `apps/web/components/task-create-dialog-repository-picker-results.tsx`
- `apps/web/components/task/add-workspace-sources/workspace-repository-picker.tsx`
- `apps/web/components/task/add-workspace-sources/add-workspace-sources-dialog.tsx`
- `apps/web/components/task/new-subtask-dialog.tsx`
- `apps/web/lib/state/slices/settings/agent-profile-recent-use.test.ts`

## Results

Attempt 2 revalidates frontend ranking, store sync, and unified picker behavior at the current input digest. The underscore segment-prefix blocker and optional case-insensitive URL-path identity issue were reproduced first, then fixed with focused regression coverage. All five focused Vitest suites pass (69 tests), as do full web Oxlint and direct TypeScript checking.



Attempt 3 reruns the frontend ranking, store, and picker suites against the reopened inputs. All five focused Vitest suites pass (69 tests), along with full web Oxlint, TypeScript, E2E sleep lint, and Prettier checks.

```json
[
  {
    "id": "ranking-identity-and-flag-hygiene",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "25adae8b1473f3d6c78b7ac4b2657e26c35720e40d263c40ab96361de307ceab",
    "observed": "The pure ranking tests pass for exact/prefix/segment/name/path relevance, user and workspace recency, provider activity including an unused registered remote, backend-flag-only managed clone/worktree exclusion, canonical host/scope/URL matching, and deterministic source tie breaks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log": "4f06196a5f8f08090ef28dc2593a5b1028a01792f0c732e29fe13524b53f8cbf",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log": "621da7146d445d821a274d86ed1869bceb668b605ffd41334e687175224f33e4"
    },
    "verdict": "pass"
  },
  {
    "id": "store-hydration-and-ws-revision-gating",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "25adae8b1473f3d6c78b7ac4b2657e26c35720e40d263c40ab96361de307ceab",
    "observed": "Boot hydration, strict newer-revision acceptance, stale and equal-revision rejection, workspace isolation, single-flight fallback fetch, newer-live-over-response preservation, partial-event unloaded semantics, and fail-open fallback behavior all pass focused Vitest coverage.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log": "4f06196a5f8f08090ef28dc2593a5b1028a01792f0c732e29fe13524b53f8cbf",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log": "621da7146d445d821a274d86ed1869bceb668b605ffd41334e687175224f33e4"
    },
    "verdict": "pass"
  },
  {
    "id": "unified-picker-component-behavior",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "25adae8b1473f3d6c78b7ac4b2657e26c35720e40d263c40ab96361de307ceab",
    "observed": "Rendered picker tests pass for interleaved local and remote DOM order using the selected workspace's user history, existing source filters and row test IDs, AlreadyAdded state, provider loading/error/empty states, remote-origin selection behavior, and roving keyboard focus. All five focused Vitest files pass (68 tests); direct TypeScript, full web Oxlint, Prettier, and git diff --check pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-lint-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-vitest-final.log": "4f06196a5f8f08090ef28dc2593a5b1028a01792f0c732e29fe13524b53f8cbf",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-lint-final.log": "7e2a9da03e2ab50993ad0eba15915d4c91d98fbca32aa9d0d7eb5857c57164fd",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-02-final-checks.log": "621da7146d445d821a274d86ed1869bceb668b605ffd41334e687175224f33e4"
    },
    "verdict": "pass"
  },
  {
    "id": "ranking-identity-and-flag-hygiene",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "5a1f44f4a70bc323208455a4249803179d4e30bdcf142ddcfa4487efec3a761b",
    "observed": "The underscore Tier-2 regression and URL-path case identity regression were each reproduced before their fixes. The full five-suite ranking/state/component Vitest run passes (69 tests); full web Oxlint and direct TypeScript checking pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.iHyEwcha.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.j9vpflzO.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.iHyEwcha.log": "2b8c9637326eb6a6e3aab3890b9e31b373ab85b1d979bd8c14bb75d636bc12c2",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.j9vpflzO.log": "543a621dbb2d273327ddfb37065be35ba2eee309cc2359a19d113f31479a9594",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log": "bcf050cf8c596c46f3b14f6a1a5ed2ce3486a595d1405ada28ad684170edee8b",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log": "ea9e3d3d3796241d654c2215ba77ef596182fb4372617d356eec7c97ec42b115",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log": "755342169a786c7e4abb3ddbe97474b48888fd8e5f853b394f0a8c5c60d55d22"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "store-hydration-and-ws-revision-gating",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "5a1f44f4a70bc323208455a4249803179d4e30bdcf142ddcfa4487efec3a761b",
    "observed": "Boot hydration, strict newer-revision acceptance, stale/equal revision rejection, workspace isolation, single-flight fallback, live-event-over-response preservation, partial-event unloaded semantics, and fail-open fallback tests pass in the focused five-suite Vitest run.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log": "bcf050cf8c596c46f3b14f6a1a5ed2ce3486a595d1405ada28ad684170edee8b",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log": "755342169a786c7e4abb3ddbe97474b48888fd8e5f853b394f0a8c5c60d55d22"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "unified-picker-component-behavior",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "5a1f44f4a70bc323208455a4249803179d4e30bdcf142ddcfa4487efec3a761b",
    "observed": "Rendered component tests pass for unified interleaving, workspace history, filters, already-added rows, loading/error/empty states, remote-origin selection, keyboard focus, and source behavior. The five focused Vitest files pass (69 tests), with full web lint and TypeScript checks green.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.vitest.SpAXKQl0.log": "bcf050cf8c596c46f3b14f6a1a5ed2ce3486a595d1405ada28ad684170edee8b",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.QX7yMWxA.log": "ea9e3d3d3796241d654c2215ba77ef596182fb4372617d356eec7c97ec42b115",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.web-lint.BlBk2qCs.log": "755342169a786c7e4abb3ddbe97474b48888fd8e5f853b394f0a8c5c60d55d22"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "ranking-identity-and-flag-hygiene",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "61153e2ada0018e91005bfd1baa8f30a39cd8ef36a0c1d88b37bcd903639a6e4",
    "observed": "The five focused Vitest files pass (69 tests), including exact/prefix/underscore segment relevance, case-insensitive canonical remote identity, recency ranking, and backend-flag-only managed-clone/worktree filtering.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log": "2e788c16df9863141683d3eee71c794f6ca490110ead201327c9460251bc029a",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log": "7e2a9da03e2ab50993ad0eba15915d4c91d98fbca32aa9d0d7eb5857c57164fd",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt": "35acd02c746385d7744e9ffedefd7cabfa6e6e7ab4a095e585e6b37401b85c94",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log": "56bf71e810932dba894bc6037cdb17a305b5b5a871ca9a9afc729583944ef5de",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    },
    "verdict": "pass",
    "resolution": "Reopened the frontend work order because the reviewed picker host dialogs became direct verification inputs. Re-ran the focused ranking, state, and component suites, lint, TypeScript, E2E sleep, and formatting checks at the current input digest."
  },
  {
    "id": "store-hydration-and-ws-revision-gating",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "61153e2ada0018e91005bfd1baa8f30a39cd8ef36a0c1d88b37bcd903639a6e4",
    "observed": "Boot hydration, newer/stale WebSocket revision handling, workspace isolation, single-flight fallback, and live-event-over-response behavior pass in the focused Vitest run; TypeScript and full lint checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log": "2e788c16df9863141683d3eee71c794f6ca490110ead201327c9460251bc029a",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log": "7e2a9da03e2ab50993ad0eba15915d4c91d98fbca32aa9d0d7eb5857c57164fd",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt": "35acd02c746385d7744e9ffedefd7cabfa6e6e7ab4a095e585e6b37401b85c94",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log": "56bf71e810932dba894bc6037cdb17a305b5b5a871ca9a9afc729583944ef5de",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    },
    "verdict": "pass",
    "resolution": "Reopened the frontend work order because the reviewed picker host dialogs became direct verification inputs. Re-ran the focused ranking, state, and component suites, lint, TypeScript, E2E sleep, and formatting checks at the current input digest."
  },
  {
    "id": "unified-picker-component-behavior",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "61153e2ada0018e91005bfd1baa8f30a39cd8ef36a0c1d88b37bcd903639a6e4",
    "observed": "Rendered picker tests pass for unified interleaving, source filters, already-added rows, provider loading/error states, URL paste, remote-origin selection, and keyboard focus. Full web lint and TypeScript checks pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-vitest-final.log": "2e788c16df9863141683d3eee71c794f6ca490110ead201327c9460251bc029a",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-lint-final-verified.log": "7e2a9da03e2ab50993ad0eba15915d4c91d98fbca32aa9d0d7eb5857c57164fd",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-tsc-final-result.txt": "35acd02c746385d7744e9ffedefd7cabfa6e6e7ab4a095e585e6b37401b85c94",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-e2e-sleeps-final-verified.log": "56bf71e810932dba894bc6037cdb17a305b5b5a871ca9a9afc729583944ef5de",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/frontend-prettier-final-verified.log": "17aa973d3f004560237d9a95171210b0671deff23d61628eecf7322ff5938f20"
    },
    "verdict": "pass",
    "resolution": "Reopened the frontend work order because the reviewed picker host dialogs became direct verification inputs. Re-ran the focused ranking, state, and component suites, lint, TypeScript, E2E sleep, and formatting checks at the current input digest."
  }
]
```
