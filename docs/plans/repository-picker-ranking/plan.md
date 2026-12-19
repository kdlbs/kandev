---
created: 2026-12-16
status: complete
requirements:
  - REQ-TASKS-REPO-PICKER-RANKING-001
  - REQ-TASKS-REPO-PICKER-RANKING-002
  - REQ-TASKS-REPO-PICKER-RANKING-003
  - REQ-TASKS-REPO-PICKER-RANKING-004
system_design:
  - ../../specs/tasks/system-design/repository-picker-ranking.md
legacy_specs: []
---

# Implementation Plan: Repository Picker Recency and Search Ranking

## Overview

Replace the repository picker's unranked local-then-remote ordering with one
unified ranking and search-relevance pipeline backed by per-user recent-use
history, workspace task-usage fallback, provider activity timestamps, and
server-authoritative exclusion of Kandev's internal clones and task worktrees.

Delivery order:

1. **Task 01 (Backend recency, activity, and discovery hygiene):** Add the
   bounded `user_repository_recent_use` table/store/service/HTTP/boot/WS
   plumbing (with workspace-access filtering and workspace-delete cleanup),
   attach `last_used_at` from `task_repositories` plus `managed_clone` /
   `task_worktree` flags in `ListRepositories`, exclude `repoCloneLocation`,
   `TaskWorktreeRoots`, and Kandev-owned linked worktrees from discovery scans,
   wire best-effort recording into task creation and workspace-source
   attachment, and expose GitLab `last_activity_at`.
2. **Task 02 (Frontend state, ranking, and unified picker UI):** Hydrate and
   sync `repositoryRecentUse`, preserve provider activity timestamps, implement
   the pure relevance+recency ranking module (relying on backend `managed_clone`
   / `task_worktree` flags and canonical host normalization), and render one
   unified ranked list across every `RepositoryPicker` entry point on desktop
   and phone.
3. **Task 03 (Desktop and mobile E2E verification):** Prove end-to-end recency
   recording (New Task creation and Add Workspace Sources attachment), reload
   persistence, unified local+remote interleaving, exclusion of managed clones
   and task worktrees from `Local`, relevance-first search, and mobile
   bottom-sheet parity in Playwright.

This sequence establishes authoritative backend projections first, then binds
the frontend state and unified picker to them, and finishes with rendered
desktop and phone Playwright proof.

## Scope

### In scope

- Per-user per-workspace bounded repository recent-use table
  (`user_repository_recent_use`, max 25 IDs), CAS retries, no-op suppression,
  workspace-access filtering on `GET /api/v1/user/repository-recent-use` and
  boot hydration, cleanup on workspace delete, and user-routed WS event
  `user.repository_recent_use.updated`.
- Workspace `last_used_at` batch projection in `ListRepositories` from
  `task_repositories`, preserved through `dedupeRepositoriesByIdentity` and
  `RepositoryDTO`.
- Best-effort async recording after successful HTTP/WS task/subtask creation
  and changed `AttachWorkspaceSources` mutations.
- GitHub `pushed_at` (`apps/web/lib/api/domains/github-api.ts`) and GitLab
  `last_activity_at` pass-through (plus opportunistic plugin activity timestamp
  reading).
- Internal clone and worktree discovery hygiene: stop scanning
  `repoCloneLocation` during automatic discovery (keeping it on the read/branch
  allow-list), exclude `TaskWorktreeRoots`, `repoCloneLocation`, and
  Kandev-owned linked Git worktrees in `repoWalker` (preserving non-Kandev
  developer worktrees), and stamp `managed_clone` / `task_worktree` in
  `ListRepositories`.
- Pure frontend ranking and search-relevance module with canonical host
  normalization and backend-flag filtering of managed clones/task worktrees
  without losing remote recency.
- Unified interleaved `All sources` rendering in `RepositoryPickerResults`
  across New Task, New Subtask, and Add Workspace Sources on desktop and phone.
- Desktop and mobile Playwright regression coverage.

### Out of scope

- Changing provider readiness gating, duplicate detection, branch policies, or
  remote-origin verification rules.
- Reordering non-picker configuration surfaces (automatic color-rule
  selectors, repository settings tables, repository-set member order, Quick
  Chat).
- Manual pinning, recency-clearing UI, section headers splitting recent from
  non-recent items, or plugin SDK wire-schema changes.

## Technical approach

### 1. Backend recency, activity, and discovery hygiene (Task 01)

- **User recent-use storage (`internal/user/`):** Follow
  [ADR 2026-12-16](../../decisions/2026-12-16-bounded-repository-recency.md)
  with `user_repository_recent_use(user_id, workspace_id, repository_ids,
  revision, updated_at)`. Filter reads (`GET /api/v1/user/repository-recent-use`
  and `boot_state.go`) to workspaces accessible to the caller; delete workspace
  rows on workspace deletion.
- **Workspace task history (`internal/task/repository/sqlite/repository_entity.go`):**
  Add `attachRepositoryLastUsedBatch` alongside
  `attachRepositorySecretBindingsBatch`, querying `SELECT repository_id,
  MAX(created_at) FROM task_repositories WHERE repository_id IN (?) GROUP BY
  repository_id` with dialect-safe timestamp scanning (`sql.NullTime` on
  PostgreSQL; `sql.NullString` + `parseLegacyTimestamp` on SQLite). Preserve
  the newest `LastUsedAt` in `dedupeRepositoriesByIdentity`.
- **Interactive recording (`internal/task/handlers/`):** Record ordered
  resolved `RepositoryID`s asynchronously with `context.WithoutCancel(ctx)` +
  5s timeout after HTTP/WS `CreateTask` and after `httpAttachWorkspaceSources`
  when `result.Changed` is true (using `result.AddedRepositoryIDs`).
- **GitLab activity (`internal/gitlab/`):** Decode `last_activity_at` on
  `rawProject` and expose optional `LastActivityAt *time.Time` on `Project`.
- **Discovery & managed-clone hygiene (`internal/task/service/`):** Remove
  `repoCloneLocation` from `effectiveDiscoveryRoots` (retaining it in
  `discoveryRoots()` for branch/read allow-listing), exclude
  `TaskWorktreeRoots`, `repoCloneLocation`, and Kandev-owned linked `.git`
  worktrees (`.git` files whose `gitdir:` resolves inside those excluded roots)
  inside `repoWalker`, and stamp read-only `ManagedClone` / `TaskWorktree`
  booleans in `Service.ListRepositories` and `dto.RepositoryDTO`.

### 2. Frontend state, ranking & unified picker (Task 02)

- **State & sync:** Mirror `agentProfileRecentUse` in
  `apps/web/lib/state/slices/settings/`, `hydrator.ts`, and
  `lib/ws/handlers/users.ts`, plus a focused GET fallback in
  `lib/api/domains/repository-recent-use-api.ts`.
- **Ranking module (`components/task-create-dialog-repository-picker-ranking.ts`):**
  Single pure function producing unified `RepositoryPickerChoice[]`:
  - Excludes `managed_clone` / `task_worktree` rows from `Local` candidates
    solely via backend flags (no hardcoded path regex), while indexing all
    workspace repositories for remote recency lookup with canonical host
    normalization (`github` -> `github.com`, `gitlab` -> `gitlab.com`, lowercase
    URL host, no userinfo).
  - Orders by relevance tier (`0` exact > `1` prefix > `2` segment prefix > `3`
    name substring > `4` path/URL/host) -> recency group (`0` per-user list
    index > `1` workspace `last_used_at` desc > `2` remote provider `activityAt`
    desc, including remotes matching an unused registered workspace repo > `3`
    unused registered workspace repos by `updated_at`/`created_at` desc > `4`
    discovered local and timestamp-less unregistered remote) -> case-insensitive
    name -> source order -> key.
- **Unified UI across all entry points:** Render one `UnifiedChoiceList` inside
  `RepositoryPickerResults`. `RepositoryPicker` reads `userRecentRepositoryIds`
  from Zustand using its `workspaceId` prop, automatically serving New Task /
  New Subtask (`WorkspaceSourceMenuContent`, `MobileMixedRepositoryChips`) and
  Add Workspace Sources (`WorkspaceRepositoryPicker` / `AddRepositoryPicker`).

### Provider compatibility matrix

| Source / Provider | Transport | Activity / Identity shape | Intended behavior | Verification evidence | Unsupported / absent fallback |
| --- | --- | --- | --- | --- | --- |
| Local registered (`Repository`) | Boot / HTTP / WS `ListRepositories` | `id`, `local_path`, `last_used_at`, `managed_clone`, `task_worktree` | User recency -> `last_used_at` -> `updated_at`/`created_at` -> name; `managed_clone`/`task_worktree` excluded from Local | Go repo/service tests + Vitest + Playwright | Absent `last_used_at` falls back to `updated_at`/`created_at` |
| Local discovered (`LocalRepository`) | `GET /api/v1/repositories/discover` | `path`, `name` | Skips `TaskWorktreeRoots`, `repoCloneLocation`, and Kandev-owned linked worktrees; keeps user linked worktrees; ranked after used repos | Go discovery tests + Vitest | No timestamp; falls back to relevance then alphabetical |
| GitHub | `GET /api/v1/github/repos` | `pushed_at` (`lib/api/domains/github-api.ts:320`), `github_host`, `full_name` | Matches workspace repo by normalized host (default `github.com`) + owner/name for user/workspace recency; falls back to `pushed_at` | Vitest + Playwright | Missing `pushed_at` falls back to group 3/4 |
| GitLab | `GET /api/v1/gitlab/projects` | `last_activity_at`, `path_with_namespace`, `web_url` | Matches workspace repo by normalized host (default `gitlab.com`) + path for user/workspace recency; falls back to `last_activity_at` | Go GitLab client test + Vitest | Missing `last_activity_at` falls back to group 3/4 |
| Plugin providers (Bitbucket, Azure, etc.) | Plugin `listRepositories` | `provider`, `id`, `providerHost`, `providerScope`, `fullName`, optional timestamp | Matches workspace repo by scoped ID / normalized host+name / URL; reads optional timestamp if present | Vitest ranking tests | No SDK change required; absent timestamp preserves name/provider order |

Why this is the simplest sufficient solution: it reuses the proven bounded
recent-use table pattern (`ADR 2026-12-16`), derives zero-migration workspace
history from the indexed `task_repositories` table, uses server-authoritative
flags instead of brittle client path regexes, avoids plugin SDK changes, and
consolidates all ranking logic into one pure frontend module shared by desktop
and phone.

## ASCII UI preview

### UI-01: Desktop repository picker (`All sources`, before vs after)

Entry point: New Task / New Subtask -> `+ Add Repository/Folder` (or `+ Add`)
-> `Repositories` tab (desktop `Popover`, `w-[506px]`). Also applies to
`AddRepositoryPicker` (`w-[400px]`) in Add Workspace Sources.

Maps to: `AC-TASKS-REPO-PICKER-RANKING-001.1`,
`AC-TASKS-REPO-PICKER-RANKING-001.2`, `AC-TASKS-REPO-PICKER-RANKING-002.1`,
`AC-TASKS-REPO-PICKER-RANKING-002.2`, `AC-TASKS-REPO-PICKER-RANKING-002.3`,
`AC-TASKS-REPO-PICKER-RANKING-004.3`, `AC-TASKS-REPO-PICKER-RANKING-004.4`.

```text
CURRENT (query = "kandev", All sources):
+---------------------------------------------------------------+
| [ </> Repositories ]   [ Folders ]   [ Sets ]                 | <-- fixed
+---------------------------------------------------------------+
| [ kandev                         ] [ All sources v ] [ (R) ]  | <-- fixed
+---------------------------------------------------------------+
| [PC] paperclipai/paperclip                              Local | <-- managed clone leaked to Local
|      /root/.kandev/repos/workspaces/.../paperclip             |
| [PC] pingdotgg/t3code                                   Local | <-- managed clone leaked to Local
|      /root/.kandev/repos/workspaces/.../t3code                |
| [PC] kandev-plugin-cloudflare                           Local |
|      /root/kandev-plugin-cloudflare                           |
+---------------------------------------------------------------+
| [+ Create new repository]                                     | <-- fixed
+---------------------------------------------------------------+

PROPOSED (empty query, All sources — unified recency across sources):
+---------------------------------------------------------------+
| [ </> Repositories ]   [ Folders ]   [ Sets ]                 | <-- fixed
+---------------------------------------------------------------+
| [ Search repositories or paste URL ] [ All sources v ] [ (R) ]| <-- fixed
+---------------------------------------------------------------+
| [GH] acme/recently-used-remote                         GitHub | <-- #1 per-user recent remote
|      github.com                                               |
| [GH] kdlbs/kandev                                      GitHub | <-- #2 per-user recent (no dup Local)
|      github.com                                               |
| [PC] kandev-plugin-cloudflare                           Local | <-- #3 real user checkout
|      /root/kandev-plugin-cloudflare                           |
| [GL] team/workspace-history-service                    GitLab | <-- #4 workspace last_used_at
|      gitlab.com                                               |
| [GH] org/recently-pushed-unused                        GitHub | <-- #5 provider pushed_at
|      github.com                                               |
| [PC] local-unused-checkout                              Local | <-- #6 unused local
|      /root/local-unused-checkout                              |
+---------------------------------------------------------------+
| [+ Create new repository]                                     | <-- fixed
+---------------------------------------------------------------+

PROPOSED (query = "kandev", All sources — relevance tier then recency):
+---------------------------------------------------------------+
| [ </> Repositories ]   [ Folders ]   [ Sets ]                 | <-- fixed
+---------------------------------------------------------------+
| [ kandev                         ] [ All sources v ] [ (R) ]  | <-- fixed
+---------------------------------------------------------------+
| [GH] kdlbs/kandev                                      GitHub | <-- Tier 0 exact short-name
|      github.com                                               |
| [GH] kdlbs/kandev-plugin-voice                         GitHub | <-- Tier 1 prefix (more recent)
|      github.com                                               |
| [PC] kandev-plugin-cloudflare                           Local | <-- Tier 1 prefix (real checkout)
|      /root/kandev-plugin-cloudflare                           |
| [GH] kdlbs/kandev-plugin-petdex                        GitHub | <-- Tier 1 prefix
|      github.com                                               |
| (managed clones and Kandev task worktrees never appear as     |
|  Local choices; user checkouts stay searchable)               |
+---------------------------------------------------------------+
| [+ Create new repository]                                     | <-- fixed
+---------------------------------------------------------------+
```

- **Fixed regions:** Tab strip, search + source filter + refresh row, and
  bottom `Create new repository` action.
- **Scrolling region:** Single internal results list
  (`max-h-[min(360px,calc(100vh-16rem))] overflow-y-auto`).
- **Structural requirements:** Single unified interleaved list in `All sources`
  (no Local-before-Remote split); relevance tier strictly precedes recency when
  searching; existing `28px` desktop control height, row labels, source badges,
  and keyboard navigation remain unchanged.

### UI-02: Phone repository picker bottom sheet (`All sources`)

Entry point: Phone New Task / New Subtask -> `+ Add Repository/Folder` (or
`+ Add`) -> single `MobilePickerSheet` (`Drawer`) -> `Repositories` tab.
Nearest shipped exemplar: `MobileMixedRepositoryChips` / `MobilePickerSheet`.

Maps to: `AC-TASKS-REPO-PICKER-RANKING-001.5`,
`AC-TASKS-REPO-PICKER-RANKING-002.4`, `AC-TASKS-REPO-PICKER-RANKING-004.3`.

```text
+---------------------------------------+
|  [ < Back ]  Add to workspace         | <-- fixed sheet header (44px target)
+---------------------------------------+
|  [ Repositories ] [ Folders ] [ Sets ]| <-- fixed tabs (min-h-11)
+---------------------------------------+
|  [ Search or paste URL ] [ All v ] (R)| <-- fixed search row (44px targets)
+---------------------------------------+
|  [GH] acme/recently-used-remote  GH   | <-- single scroll owner (max-h-[45dvh])
|       github.com                      |     each row min-h-11 (>= 44px)
|  [GH] kdlbs/kandev               GH   |     unified local+remote order
|       github.com                      |     (no managed-clone Local dup)
|  [PC] kandev-plugin-cloudflare  Local |
|       /root/kandev-plugin-cloudflare  |
|  [GL] team/workspace-service  GitLab  |
|       gitlab.com                      |
+---------------------------------------+
|  [ + Create new repository ]          | <-- fixed footer (min-h-11 + safe-area)
+---------------------------------------+
```

- **Structural requirements:** Same unified ranked order as desktop; no stacked
  drawers; fixed header/tabs/search/footer; single scrolling result list; all
  interactive rows and controls `>= 44px` height; zero document horizontal
  overflow.
- **Illustrative details:** Exact repository names and truncation widths vary
  with workspace data.

## Tests

| Acceptance criteria | Target test file & coverage |
| --- | --- |
| `AC-TASKS-REPO-PICKER-RANKING-003.1`, `003.2`, `003.4`, `003.5` | `apps/backend/internal/user/store/repository_recent_use_test.go`, `apps/backend/internal/user/service/repository_recent_use_test.go`, `apps/backend/internal/user/handlers/repository_recent_use_test.go`, `apps/backend/internal/backendapp/boot_state_repository_recent_use_test.go`, `apps/backend/internal/gateway/websocket/user_notifications_test.go` |
| `AC-TASKS-REPO-PICKER-RANKING-003.1`, `003.4`, `003.5` | `apps/backend/internal/task/handlers/task_http_handlers_test.go` (HTTP and WebSocket task creation paths) |
| `AC-TASKS-REPO-PICKER-RANKING-003.3` | `apps/backend/internal/task/repository/sqlite/repository_entity_test.go`, `apps/backend/internal/task/service/service_resources_dedupe_test.go` |
| `AC-TASKS-REPO-PICKER-RANKING-001.2` (GitLab activity) | `apps/backend/internal/gitlab/pat_client_search_actions_test.go` |
| `AC-TASKS-REPO-PICKER-RANKING-004.1`, `004.2`, `004.3` | `apps/backend/internal/task/service/repository_discovery_test.go`, `apps/backend/internal/task/service/service_resources_test.go` |
| `AC-TASKS-REPO-PICKER-RANKING-001.1`–`001.5`, `002.1`–`002.4`, `004.3`, `004.4` | `apps/web/components/task-create-dialog-repository-picker-ranking.test.ts`, `apps/web/components/task-create-dialog-repository-picker.test.tsx`, `apps/web/lib/state/slices/settings/repository-recent-use.test.ts`, `apps/web/lib/ws/handlers/users.test.ts` |

## E2E tests

- `apps/web/e2e/tests/task/create-task-mixed-repositories.spec.ts` (desktop
  Chromium): covers `AC-TASKS-REPO-PICKER-RANKING-001.1`, `001.2`, `001.3`,
  `002.1`, `002.2`, `002.3`, `003.1`, `003.2`, `003.3`, `003.4`, `004.3`,
  `004.4` (task creation promotes remote and local repos in unified `All
  sources`, persists across reload, excludes managed clones from `Local` while
  keeping their remote recency, ranks exact/prefix matches ahead of path
  matches, cancelled draft does not record).
- `apps/web/e2e/tests/task/add-workspace-sources.spec.ts` (desktop Chromium):
  covers `AC-TASKS-REPO-PICKER-RANKING-001.5`, `003.1` (attaching a repository
  via Add Workspace Sources promotes it in the picker and keeps the complete
  repository popover visible within the dialog).
- `apps/web/e2e/tests/task/create-subtask-mixed-repositories.spec.ts` (desktop
  Chromium): checks the repository popover remains unclipped in New Subtask.
- `apps/web/e2e/tests/task/mobile-add-workspace-sources.spec.ts` and
  `mobile-create-subtask-mixed-repositories.spec.ts` (`mobile-chrome`): check
  phone picker surfaces remain inside the viewport and preserve drawer scroll.
- `apps/web/e2e/tests/task/mobile-create-task-mixed-repositories.spec.ts`
  (`mobile-chrome` Pixel 5): covers `AC-TASKS-REPO-PICKER-RANKING-001.1`,
  `001.5`, `002.1`, `002.3`, `002.4`, `004.3` (same unified ranked list inside
  phone bottom sheet, `>= 44px` hit targets, internal scroll, zero horizontal
  overflow).

## Work orders

- [x] [Task 01: Backend repository recency, activity, and discovery hygiene](task-01-backend-recency-and-activity.md)
- [x] [Task 02: Frontend recency state, ranking engine, and unified picker UI](task-02-frontend-ranking-and-picker-ui.md)
- [x] [Task 03: Desktop and mobile Playwright verification](task-03-e2e-verification.md)

## Verification results

Round 3 passes on the current inputs. Backend user/task/GitLab/discovery tests, frontend Vitest (69 tests), full web lint and TypeScript checks, production web/backend build, desktop Chromium (7 passed), Pixel 5 mobile-chrome (3 passed), docs validation/spec lint, formatting, and diff checks pass. The Add Workspace Sources clipping failure and a corrected native-option assertion attempt are retained in the numbered work-order results. Evidence and SHA-256 values are recorded in each work order under `## Results`; raw logs and captures are in `/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/`.

## Risks

- **SQLite vs PostgreSQL `MAX(created_at)` scanning:** SQLite loses declared
  timestamp type through `MAX()`, returning a string instead of `time.Time`.
  Mitigate by explicitly handling PostgreSQL `sql.NullTime` and SQLite
  `sql.NullString` + `parseLegacyTimestamp` in Task 01.
- **User checkout + remote coexistence in `All sources`:** When a user has a
  real local checkout outside Kandev's clone store that also matches an
  eligible remote repo (`AC-001.4`), both rows appear with distinct keys and
  deterministic tie-breaking so keyboard focus and test selectors remain stable.
- **Canonical host matching for legacy workspace rows:** Legacy GitHub/GitLab
  rows with an empty `provider_host` must normalize to `github.com` /
  `gitlab.com` so excluding `managed_clone` from `Local` never drops their
  remote recency (`AC-004.4`).
