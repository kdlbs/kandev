---
status: current
system: tasks
requirements:
  - REQ-TASKS-REPO-PICKER-RANKING-001
  - REQ-TASKS-REPO-PICKER-RANKING-002
  - REQ-TASKS-REPO-PICKER-RANKING-003
  - REQ-TASKS-REPO-PICKER-RANKING-004
updated: 2026-12-17
---

# Repository Picker Recency and Search Ranking System Design

## Purpose and boundaries

The repository picker combines workspace-registered user checkouts, discovered
local checkouts, built-in remote providers (GitHub, GitLab), and plugin remote
providers. This design introduces a unified ranking and search-relevance module
backed by two durable recency signals—per-user per-workspace recent-use history
and workspace task-usage timestamps—plus provider activity fallbacks and
server-authoritative exclusion of Kandev's internal clones and task worktrees.

Tasks owns the picker ranking contract and task-creation / source-attachment
recording hooks. The user service owns portable per-user recent-use persistence
and synchronization under [ADR 0041](../../../decisions/0041-backend-owned-portable-user-settings.md),
[ADR 2026-08-27](../../../decisions/2026-08-27-bounded-agent-profile-recency.md),
and [ADR 2026-12-16](../../../decisions/2026-12-16-bounded-repository-recency.md).
Workspaces/task storage owns `repositories` and `task_repositories`.
Integrations and plugins remain authoritative for remote listing and provider
readiness.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-TASKS-REPO-PICKER-RANKING-001` | [Unified candidate ranking](#unified-candidate-ranking), [Picker UI and mobile parity](#picker-ui-and-mobile-parity) |
| `REQ-TASKS-REPO-PICKER-RANKING-002` | [Search relevance](#search-relevance), [Picker UI and mobile parity](#picker-ui-and-mobile-parity) |
| `REQ-TASKS-REPO-PICKER-RANKING-003` | [Per-user recency storage and sync](#per-user-recency-storage-and-sync), [Workspace task recency projection](#workspace-task-recency-projection), [Recording flow and failure behavior](#recording-flow-and-failure-behavior) |
| `REQ-TASKS-REPO-PICKER-RANKING-004` | [Internal clone and worktree hygiene](#internal-clone-and-worktree-hygiene) |

## Per-user recency storage and sync

### Persistence schema

Mirror `user_agent_profile_recent_use` in `apps/backend/internal/user/store/sqlite.go`
with a dedicated table so frequent task creation does not rewrite `users.settings`
or rebroadcast full settings payloads:

```sql
CREATE TABLE IF NOT EXISTS user_repository_recent_use (
    user_id TEXT NOT NULL,
    workspace_id TEXT NOT NULL,
    repository_ids TEXT NOT NULL DEFAULT '[]',
    revision BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMP NOT NULL,
    PRIMARY KEY (user_id, workspace_id),
    FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);
```

- `repository_ids` is a JSON array of at most `25` distinct non-empty
  workspace repository IDs (`<= 255` bytes each).
- The table is user-scoped (foreign key on `users(id)` only, matching
  `user_agent_profile_recent_use`), allowing standalone user-store tests without
  task/workspace tables.
- Both SQLite and PostgreSQL execute the same `INSERT ... ON CONFLICT (user_id,
  workspace_id) DO UPDATE ... WHERE revision = ? RETURNING ...` conditional
  upsert (`UpsertRepositoryRecentUse`).
- Provide `DeleteRepositoryRecentUseByWorkspace(ctx, workspaceID)` in the user
  store and invoke it best-effort when a workspace is deleted so deleted
  workspaces do not accumulate orphan rows.

### Service, HTTP, boot, and WebSocket contracts

- **Models & Store (`internal/user/models`, `internal/user/store`):**
  - `RepositoryRecentUse` (`UserID`, `WorkspaceID`, `RepositoryIDs`, `Revision`,
    `UpdatedAt`).
  - `RepositoryRecentUseRepository` interface (`GetRepositoryRecentUse`,
    `ListRepositoryRecentUse`, `UpsertRepositoryRecentUse`,
    `DeleteRepositoryRecentUseByWorkspace`).
- **Service (`internal/user/service/repository_recent_use.go`):**
  - `GetRepositoryRecentUse(ctx)` returns persisted workspace rows for
    `s.settingsUserID(ctx)`.
  - `RecordRepositoryRecentUse(ctx, workspaceID, repositoryIDs)` validates and
    deduplicates `repositoryIDs`, strips blanks, checks whether the existing
    leading slice already equals the normalized prefix (no-op suppression—no DB
    write or event), prepends the new IDs, truncates to `25`, and retries
    optimistic revision conflicts up to `3` times.
  - On changed write, publishes `events.UserRepositoryRecentUseUpdated`
    (`"user.repository_recent_use.updated"`) with `user_id`, `workspace_id`,
    `repository_ids`, `revision`, and `updated_at`.
- **Workspace access filtering on reads:**
  - Filter returned rows to workspaces currently visible/accessible to the
    authenticated caller in both `boot_state.go` (using the already-loaded
    accessible workspace list) and `GET /api/v1/user/repository-recent-use`
    (via an optional workspace-visibility filter wired on `user/controller` in
    `backendapp`). Rows for deleted or inaccessible workspaces are never
    returned.
- **HTTP (`internal/user/handlers/handlers.go`):**
  - `GET /api/v1/user/repository-recent-use` returns the authenticated user's
    filtered `[]RepositoryRecentUseDTO`. No client `PUT` endpoint is added
    because the server records recent use directly from authoritative task
    mutations.
- **Boot state (`internal/backendapp/boot_state.go`):**
  - `addRepositoryRecentUseState` adds `repositoryRecentUse: { loaded: true,
    records: { [workspaceId]: record } }`. Read failure logs a warning and omits
    the key so boot never fails; the frontend can recover via the focused GET
    endpoint while immediately using workspace `last_used_at` fallback.
- **WebSocket (`internal/gateway/websocket/user_notifications.go`, `pkg/websocket/actions.go`):**
  - Subscribe `events.UserRepositoryRecentUseUpdated` to
    `ws.ActionUserRepositoryRecentUseUpdated`
    (`"user.repository_recent_use.updated"`). The user-notification broadcaster
    routes strictly to the owning `user_id` and strips `user_id` before sending.

## Workspace task recency projection

### Repository `last_used_at` batch lookup and freshness

Extend `models.Repository` (`apps/backend/internal/task/models/models.go`) and
`dto.RepositoryDTO` (`apps/backend/internal/task/dto/dto.go`) with optional
`LastUsedAt *time.Time` (`json:"last_used_at,omitempty"`).

In `apps/backend/internal/task/repository/sqlite/repository_entity.go`, call a
focused helper `attachRepositoryLastUsedBatch(ctx, result)` inside
`ListRepositories` alongside `attachRepositorySecretBindingsBatch`:

```sql
SELECT repository_id, MAX(created_at) AS last_used_at
FROM task_repositories
WHERE repository_id IN (?)
GROUP BY repository_id
```

- Uses the existing `idx_task_repositories_repository_id` index.
- Keeps `ListRepositories`'s existing SQL `ORDER BY created_at DESC` unchanged
  so non-picker callers and tests are unaffected.
- Handles SQLite vs PostgreSQL `MAX(created_at)` scanning safely: PostgreSQL
  scans `sql.NullTime`, while SQLite scans `sql.NullString` and parses via
  `parseLegacyTimestamp` (the established cross-dialect pattern in
  `subagent_context_backfill.go`).
- In `dedupeRepositoriesByIdentity` (`apps/backend/internal/task/service/service_resources.go`),
  preserve the newest non-nil `LastUsedAt` across merged duplicate rows so
  canonical deduplication never drops recency.
- **Freshness model:** The acting user receives immediate live ranking updates
  across open tabs and devices via `user.repository_recent_use.updated`. Other
  users in the workspace observe updated workspace `last_used_at` on the next
  `ListRepositories` fetch, picker refresh, or page reload—avoiding extra
  `repository.updated` broadcast storms on every task creation.

### Provider activity timestamps

- **GitHub:** `GET /api/v1/github/repos` already returns `pushed_at`
  (`AccessibleRepo.pushed_at` in `apps/web/lib/api/domains/github-api.ts`).
  Preserve it on `RemoteRepository.activityAt` in
  `apps/web/hooks/domains/integrations/remote-repository-sources.ts`.
- **GitLab:** `PATClient.ListUserProjects` already queries with
  `order_by=last_activity_at`. Decode `last_activity_at` on `rawProject`
  (`apps/backend/internal/gitlab/client_helpers.go`), expose optional
  `LastActivityAt *time.Time` (`json:"last_activity_at,omitempty"`) on
  `gitlab.Project` (`apps/backend/internal/gitlab/models.go`) and
  `GitLabProject` (`apps/web/lib/types/gitlab.ts`), and map it to
  `RemoteRepository.activityAt`.
- **Plugin providers:** Opportunistically read optional string timestamp fields
  (`pushedAt`, `lastActivityAt`, `updatedAt`) in `toRemoteRepository` without
  changing the plugin SDK contract. Plugins omitting timestamps rank via
  per-user / workspace recency when used and deterministic name/source order
  when unused.

## Recording flow and failure behavior

Wire `TaskHandlers.SetRepositoryRecentUseRecorder(p.services.User)` in
`apps/backend/internal/backendapp/helpers.go` alongside
`SetAgentProfileRecentUseRecorder`.

Recording runs asynchronously with `context.WithoutCancel(ctx)` and a 5-second
timeout (matching `agentProfileRecentUseTimeout`), logging warnings on failure
without delaying or failing the primary response:

1. **HTTP task/subtask creation (`task_http_handlers.go`):** After `CreateTask`
   commits (and is not `CreatedIdentityLost`), extract ordered non-empty
   `RepositoryID`s from `taskDTO.Repositories` and record for
   `(userID, taskDTO.WorkspaceID)`.
2. **WebSocket task/subtask creation (`task_ws_handlers.go`):** `ws.ActionTaskCreate`
   is registered exclusively on the interactive WebSocket gateway (already
   calling `recordTaskCreateLastUsed` and `recordSuccessfulTaskCreateProfileAsync`;
   MCP, Office runtime, and watches call `taskSvc.CreateTask` directly). After
   `CreateTask` succeeds, extract ordered non-empty `RepositoryID`s from
   `taskDTO.Repositories` and record for `(userID, taskDTO.WorkspaceID)`.
3. **Workspace-source attachment (`task_http_handlers.go`):** Populate
   `AddedRepositoryIDs []string` on `AttachWorkspaceSourcesResult`
   (`service_workspace_sources.go`) with the resolved IDs of newly attached
   repository rows. When `result.Changed` is true and `len(AddedRepositoryIDs)
   > 0`, record `AddedRepositoryIDs` for `(userID, result.Task.WorkspaceID)`.
   Exact idempotent retries (`result.Changed == false`) do not record.

Cancelled dialogs, draft edits, validation failures, and creation rollbacks
never reach these hooks.

## Internal clone and worktree hygiene

### Discovery root separation and walker exclusions

Separate read/branch allow-listing from automatic filesystem scanning in
`apps/backend/internal/task/service/repository_discovery.go` and
`repository_discovery_state.go`:

- **`discoveryRoots()` (read/branch allow-list):** Continues to include
  `s.repoCloneLocation.ExpandedBasePath()` so `ListBranches`,
  `GetLocalRepositoryStatus`, and `isPathAllowed` keep working for already-cloned
  provider repositories (preserving `TestDiscoveryRoots_IncludesCloneBasePath`).
- **`effectiveDiscoveryRoots(ctx)` (scan roots):** Stops appending
  `s.repoCloneLocation.ExpandedBasePath()`. Automatic discovery scans only
  configured `discoveryConfig.Roots`, desktop discovery roots, or `$HOME`
  (non-desktop default).
- **`repoWalker` exclusions:** Pass `excludedRoots` containing normalized
  `s.discoveryConfig.TaskWorktreeRoots` and `s.repoCloneLocation.ExpandedBasePath()`
  into `scanRootForRepos` / `repoWalker`:
  1. `skipDir` returns `fs.SkipDir` whenever `path` is within any excluded root
     (preventing scans of non-dot `KANDEV_HOME_DIR`, custom worktree roots, or
     custom `KANDEV_REPOCLONE_BASEPATH` layouts including `<base>/workspaces/`
     and `<base>/_providers/` even when nested inside a configured scan root).
  2. When `d.Name() == ".git"` and `!d.IsDir()`, read the `.git` file (bounded
     to 4 KiB) and resolve its `gitdir:` target (resolving relative paths
     against `filepath.Dir(path)` and canonicalizing symlinks when possible).
     Skip it only when the resolved `gitdir:` target points inside
     `excludedRoots` (`TaskWorktreeRoots` or `repoCloneLocation`). This
     excludes Kandev-created worktrees (including custom environment worktree
     roots backed by a managed clone) while continuing to discover a
     developer's own deliberate non-Kandev linked Git worktrees.

### Backend managed-clone and task-worktree flags

Add optional read-only classification flags on `models.Repository`,
`dto.RepositoryDTO`, and TypeScript `Repository`:

- `ManagedClone bool` (`json:"managed_clone,omitempty"`): Set in
  `Service.ListRepositories` (`apps/backend/internal/task/service/service_resources.go`)
  when `repo.SourceType == sourceTypeProvider` and `repo.LocalPath` is inside
  `s.repoCloneLocation.ExpandedBasePath()` (covering every clone layout such as
  `<base>/workspaces/...` and `<base>/_providers/...` and custom
  `KANDEV_REPOCLONE_BASEPATH` / `KANDEV_HOME_DIR` values).
- `TaskWorktree bool` (`json:"task_worktree,omitempty"`): Set in
  `Service.ListRepositories` when `s.isKandevTaskWorktreeRepository(repo)` is
  true (for any still-existing legacy row not yet pruned).

### Picker filtering without hardcoded path regexes or recency loss

In `task-create-dialog-repository-picker-ranking.ts`:

- Rely solely on the authoritative backend flags: exclude a workspace
  `Repository` from `Local` candidates when `repository.managed_clone === true`
  or `repository.task_worktree === true`. Do not hardcode a `.kandev` path
  regex in the frontend.
- Real user checkouts (including `source_type === "provider"` rows whose
  `local_path` is a user-owned checkout outside managed clone storage) remain
  eligible `Local` choices.
- Workspace-to-remote identity indexing continues to index **all** workspace
  `Repository` rows (including `managed_clone: true` rows), so remote provider
  rows receive their full per-user recency and `last_used_at` rank without
  duplicating into `Local`.

## Frontend state and synchronization

Extend `apps/web/lib/state/slices/settings/` with a dedicated
`repositoryRecentUse` state object mirroring `agentProfileRecentUse`:

- State shape: `{ loaded: boolean; records: Record<string, RepositoryRecentUseRecord> }`,
  keyed by `workspaceId`, storing `{ workspaceId, repositoryIds, revision, updatedAt }`.
- Actions: `setRepositoryRecentUse(records)`,
  `applyRepositoryRecentUse(workspaceId, record)` (accepts updates only when
  `record.revision > current.revision`, or when no record exists yet).
- Hydrate from boot state in `apps/web/lib/state/hydration/hydrator.ts`.
- Handle `user.repository_recent_use.updated` in `apps/web/lib/ws/handlers/users.ts`.
- If `repositoryRecentUse.loaded` is false when a picker opens, trigger one
  best-effort `GET /api/v1/user/repository-recent-use` fetch without blocking
  rendering (workspace `last_used_at` and provider activity already rank rows).

## Unified candidate ranking

Create a pure module `apps/web/components/task-create-dialog-repository-picker-ranking.ts`
consuming:

- `repositories: Repository[]`
- `discoveredRepositories: LocalRepository[]`
- `remoteRepositories: RemoteRepository[]`
- `activeSource: RepositorySource` (`""` for `All sources`, `"local"`, or provider ID)
- `readyProviderIds: RemoteRepositoryProvider[]`
- `query: string`
- `selectedLocalRows: TaskRepoRow[]`
- `userRecentRepositoryIds: readonly string[]`

### Workspace-to-remote identity matching and host normalization

To attach per-user recency and `last_used_at` to remote candidates without
cross-host or cross-scope collisions, normalize hosts and URLs consistently
with backend `normalizeProviderHost` (`service_resources.go`):

- **Canonical host normalization (`normalizeProviderHostKey(provider, rawHost, fallbackUrl)`):**
  1. Choose `rawHost`, falling back to `fallbackUrl` if empty.
  2. If still empty, apply built-in defaults: `"github"` -> `"github.com"`,
     `"gitlab"` -> `"gitlab.com"`.
  3. Parse as URL (prepending `"https://"` if no scheme is present), reject
     entries carrying userinfo, lowercase `URL.host` (retaining non-default
     ports and omitting default `:80`/`:443`; do not strip `www.` or other
     subdomains).
- **Canonical remote URL normalization:** Lowercase host, drop default port,
  strip any credentials, trim trailing `/` and `.git` suffix.
- **Identity keys (checked in order within the same `provider`):**
  1. Scoped provider ID: `(provider, normalizedHost, providerScope, providerRepoID)`
     when `providerScope` and `providerRepoID` are non-empty.
  2. Provider host + full name: `(provider, normalizedHost, lower(trimSlashes(owner/name)))`
     when `providerOwner` and `providerName` are non-empty.
  3. Canonical credential-free remote URL within the same `provider`.

A remote candidate resolves to the matching workspace `Repository` (taking the
best per-user rank and newest `last_used_at` if multiple keys match). Legacy
workspace rows with an empty `provider_host` normalize to `github.com` /
`gitlab.com` so they retain recency after managed-clone exclusion (`AC-004.4`).
Local workspace choices resolve directly via `repository.id`.

### Recency precedence tuple

For each candidate, compute a deterministic comparison tuple:

1. **Relevance tier** (`0..4` when `query.trim()` is non-empty; `0` when empty).
2. **Recency group (`0..4`):**
   - `0` — In `userRecentRepositoryIds`: ordered by index ascending (`0` is
     newest).
   - `1` — Not in user list, has workspace `last_used_at`: ordered by epoch ms
     descending.
   - `2` — Not in groups `0..1`, remote candidate has provider `activityAt`
     (including a remote candidate matching an unused registered workspace
     repository): ordered by epoch ms descending.
   - `3` — Unused registered workspace repository without a higher recency
     signal (local checkout or timestamp-less remote matching a registered
     row): ordered by `updated_at` (falling back to `created_at`) descending.
   - `4` — Discovered local repository or timestamp-less unregistered remote
     repository: no timestamp sub-key (proceeds directly to tie-breakers).
3. **Final deterministic tie-breakers:**
   - Case-insensitive display label (`label` / `fullName`),
   - Source tie-break (`local` before remote providers in ready-provider order),
   - Stable candidate `key`.

## Search relevance

Normalize `needle = query.trim().toLowerCase()`.

For each eligible candidate, derive:

- `fullName`: `choice.label.toLowerCase()` (for local) or
  `repository.fullName.toLowerCase()` (for remote).
- `shortName`: trailing segment after the last `/` in `fullName` (for example,
  `kandev` for `kdlbs/kandev`).
- `secondaryText`:
  - For eligible local candidates (already excluding managed clones and Kandev
    task worktrees): lowercased `choice.path`.
  - For remote candidates: lowercased `[repository.url, repository.providerHost]`.

Relevance tiers (first match wins; non-matching candidates are filtered out):

- **Tier 0 (Exact):** `shortName === needle || fullName === needle`
- **Tier 1 (Prefix):** `shortName.startsWith(needle) || fullName.startsWith(needle)`
- **Tier 2 (Segment prefix):** Any non-empty token produced by splitting
  `shortName` or `fullName` on `[/\-_.\s]+` starts with `needle`
- **Tier 3 (Name substring):** `fullName.includes(needle)`
- **Tier 4 (Path / URL / host):** `secondaryText` contains `needle`

## Picker UI and mobile parity

### Unified rendering, entry points, and keyboard focus

Replace the split `<LocalChoiceList>`-then-`<RemoteChoiceList>` render in
`RepositoryPickerResults` (`apps/web/components/task-create-dialog-repository-picker.tsx`
and `task-create-dialog-repository-picker-results.tsx`) with a unified ordered
list `UnifiedChoiceList` that renders each item via `LocalChoiceButton` or
`RemoteChoiceButton` in ranked order.

`RepositoryPicker` reads `userRecentRepositoryIds` directly from the Zustand
store using its `workspaceId` prop (`s.repositoryRecentUse.records[workspaceId]?.repositoryIds`),
so every picker entry point automatically shares identical ranking:

- **New Task & editable New Subtask (Desktop):** `DesktopWorkspaceSourceMenu`
  -> `WorkspaceSourceMenuContent` -> `RepositoryPicker` (passes `workspaceId`).
- **New Task & editable New Subtask (Phone):** `MobileMixedRepositoryChips` ->
  `MobilePickerSheet` -> `WorkspaceSourceMenuContent` -> `RepositoryPicker`
  (passes `workspaceId`).
- **Add Workspace Sources (Existing task, Desktop & Phone):**
  `WorkspaceRepositoryPicker` -> `AddRepositoryPicker` -> `RepositoryPicker`
  (passes the task's `workspaceId`).

Unified rendering preserves:

- Existing `data-testid` attributes (`task-repository-local-option`,
  `task-repository-remote-option`, `task-repository-picker-results`) and
  `AlreadyAddedMarker`.
- `useRepositoryCloneSource` inspection candidates for local items when
  `remoteOriginMode` is enabled.
- Inline loading spinner when remote providers are still loading (shown
  alongside already-ranked local results when `All sources` has local items, or
  as the loading state when the list is empty).
- Provider-specific errors (`SourceErrors` in `All sources`, `SourceError` when
  filtered to a failing provider) and empty state (`noRepositoriesFound`).
- `ArrowUp` / `ArrowDown` roving focus across all enabled result buttons in
  rendered order, returning to the search input on `ArrowUp` from index `0`.

### Desktop and mobile composition

No new dialog, sheet, or chrome is introduced. Both viewports consume the exact
same `RepositoryPicker` component and ranking module:

- **Desktop:** `DesktopWorkspaceSourceMenu` (`Popover` `w-[506px]`) and
  `AddRepositoryPicker` (`Popover` `w-[400px]`) keep 28px controls, fixed
  tabs/search header, and a single scrolling results container
  (`max-h-[min(360px,calc(100vh-16rem))]`).
- **Phone:** Nearest shipped mobile exemplar is `MobileMixedRepositoryChips` /
  `MobilePickerSheet` (`apps/web/components/task-create-dialog-mixed-repository-chips-surfaces.tsx`
  and `apps/web/components/task/mobile/mobile-picker-sheet.tsx`). The bottom
  sheet keeps fixed header/tabs/search, one scrolling results container
  (`max-h-[45dvh]`), at least 44px touch targets (`min-h-11`), safe-area
  clearance, and zero horizontal overflow while displaying the exact same
  unified ranked list as desktop.

## Permissions, security, and observability

- `GET /api/v1/user/repository-recent-use` and boot hydration read only the
  authenticated caller's `user_id` and filter to accessible existing workspaces;
  cross-user and unauthorized-workspace reads are impossible.
- `user.repository_recent_use.updated` is routed exclusively to the owning
  `user_id` and never includes repository credentials, paths, or tokens—only
  opaque repository IDs, revision, and timestamp.
- Workspace `last_used_at`, `managed_clone`, and `task_worktree` are computed
  strictly inside the workspace-authorized `ListRepositories` path.
- Best-effort recency persistence failures emit structured warn logs with
  `workspace_id` and error details; no new metrics table or background worker is
  required.

## Related decisions and contracts

- [ADR 0028: Task-create last-used source of truth](../../../decisions/0028-task-create-last-used-source-of-truth.md)
- [ADR 0041: Backend-owned portable user settings](../../../decisions/0041-backend-owned-portable-user-settings.md)
- [ADR 2026-08-27: Bounded agent profile recency](../../../decisions/2026-08-27-bounded-agent-profile-recency.md)
- [ADR 2026-12-16: Bounded repository recency](../../../decisions/2026-12-16-bounded-repository-recency.md)
- [Mixed repository selection design](mixed-repository-selection.md)
- [Agent profile recent use design](../../agents/system-design/profile-recent-use.md)
- [Requirements](../requirements/repository-picker-ranking.md)
- [Implementation plan](../../../plans/repository-picker-ranking/plan.md)
