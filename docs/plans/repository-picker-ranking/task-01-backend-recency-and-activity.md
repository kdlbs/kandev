---
id: "01-backend-recency-and-activity"
specification_version: 1
title: "Backend repository recency, activity, and discovery hygiene"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-REPO-PICKER-RANKING-001
  - REQ-TASKS-REPO-PICKER-RANKING-003
  - REQ-TASKS-REPO-PICKER-RANKING-004
acceptance_criteria:
  - AC-TASKS-REPO-PICKER-RANKING-001.2
  - AC-TASKS-REPO-PICKER-RANKING-003.1
  - AC-TASKS-REPO-PICKER-RANKING-003.2
  - AC-TASKS-REPO-PICKER-RANKING-003.3
  - AC-TASKS-REPO-PICKER-RANKING-003.4
  - AC-TASKS-REPO-PICKER-RANKING-003.5
  - AC-TASKS-REPO-PICKER-RANKING-004.1
  - AC-TASKS-REPO-PICKER-RANKING-004.2
  - AC-TASKS-REPO-PICKER-RANKING-004.3
system_design:
  - ../../specs/tasks/system-design/repository-picker-ranking.md
---

# Task 01: Backend repository recency, activity, and discovery hygiene

## Summary

Implement durable per-user per-workspace repository recency storage and live
synchronization with workspace-access filtering, attach workspace `last_used_at`
plus `managed_clone`/`task_worktree` flags in `ListRepositories`, exclude
Kandev's managed clone root and Kandev-owned worktrees from automatic local
discovery, wire best-effort recording into task creation and workspace-source
attachment, and expose GitLab `last_activity_at`.

## In scope

- Add `user_repository_recent_use` table in `internal/user/store/sqlite.go`
  plus store (`Get`, `List`, `Upsert`, `DeleteByWorkspace`), model, DTO,
  service (CAS upsert, bounded 25 IDs, no-op suppression, event publishing),
  controller (with workspace-visibility filter), and
  `GET /api/v1/user/repository-recent-use` handler.
- Hydrate `repositoryRecentUse` in `internal/backendapp/boot_state.go` (filtered
  to accessible workspaces; fail open without failing boot), wire workspace
  deletion cleanup for `user_repository_recent_use`, and route
  `events.UserRepositoryRecentUseUpdated` via
  `ws.ActionUserRepositoryRecentUseUpdated` strictly to the owning user.
- Add `LastUsedAt *time.Time`, `ManagedClone bool`, and `TaskWorktree bool` to
  `task/models.Repository` and `task/dto.RepositoryDTO`; compute `LastUsedAt`
  via `attachRepositoryLastUsedBatch` in `ListRepositories` with dialect-safe
  SQLite/PostgreSQL timestamp scanning; preserve newest `LastUsedAt` in
  `dedupeRepositoriesByIdentity`; stamp `ManagedClone` and `TaskWorktree` in
  `Service.ListRepositories`.
- Stop scanning `repoCloneLocation` in `effectiveDiscoveryRoots` (while keeping
  it in `discoveryRoots()` for branch/read allow-listing), and exclude
  `TaskWorktreeRoots`, `repoCloneLocation`, and Kandev-owned linked Git
  worktrees (`.git` files whose `gitdir:` resolves inside those excluded roots)
  in `repoWalker` while preserving developer-owned non-Kandev linked worktrees.
- Add `AddedRepositoryIDs []string` to `AttachWorkspaceSourcesResult` and wire
  non-blocking best-effort `RecordRepositoryRecentUse` calls after successful
  HTTP/WS task creation and changed `httpAttachWorkspaceSources` calls.
- Decode `last_activity_at` on GitLab `rawProject` and expose `LastActivityAt`
  on `gitlab.Project`.

## Out of scope

- Frontend state, ranking module, picker rendering, and Playwright E2E tests
  (owned by Tasks 02 and 03).
- Client `PUT` endpoints for repository recency or changes to `users.settings`.

## Acceptance

- `user_repository_recent_use` enforces `(user_id, workspace_id)` isolation,
  deduplicates and caps at 25 repository IDs, suppresses no-op writes/events,
  handles revision conflicts via CAS retries, filters GET and boot reads to
  accessible existing workspaces, cleans up rows on workspace deletion, and
  routes WS updates only to the owning user.
- `ListRepositories` returns accurate `last_used_at` from `task_repositories`
  (preserved across dedupe) and stamps `managed_clone`/`task_worktree`
  accurately without flagging user-owned checkouts; successful HTTP/WS task
  creation and changed `AttachWorkspaceSources` calls record resolved
  repository IDs asynchronously without blocking or failing primary endpoints.
- Automatic local discovery excludes `TaskWorktreeRoots`, `repoCloneLocation`,
  and Kandev-owned linked worktrees while keeping `repoCloneLocation` on the
  read/branch allow-list and preserving non-Kandev developer worktrees; GitLab
  `ListUserProjects` decodes and returns `last_activity_at`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/decisions/2026-12-16-bounded-repository-recency.md",
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/store/store.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/store/repository_recent_use.go",
    "apps/backend/internal/user/store/repository_recent_use_test.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/service/repository_recent_use.go",
    "apps/backend/internal/user/service/repository_recent_use_test.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/user/handlers/handlers.go",
    "apps/backend/internal/user/handlers/repository_recent_use_test.go",
    "apps/backend/internal/events/types.go",
    "apps/backend/pkg/websocket/actions.go",
    "apps/backend/internal/gateway/websocket/user_notifications.go",
    "apps/backend/internal/gateway/websocket/user_notifications_test.go",
    "apps/backend/internal/backendapp/boot_state.go",
    "apps/backend/internal/backendapp/boot_state_repository_recent_use_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/services.go",
    "apps/backend/internal/persistence/requiredstores/catalog.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/repository/sqlite/repository_entity.go",
    "apps/backend/internal/task/repository/sqlite/repository_entity_test.go",
    "apps/backend/internal/task/repository/sqlite/repository_entity_last_used_postgres_test.go",
    "apps/backend/internal/task/service/service_resources.go",
    "apps/backend/internal/task/service/service_resources_test.go",
    "apps/backend/internal/task/service/service_resources_dedupe_test.go",
    "apps/backend/internal/task/service/service.go",
    "apps/backend/internal/task/service/repository_discovery.go",
    "apps/backend/internal/task/service/repository_discovery_state.go",
    "apps/backend/internal/task/service/repository_discovery_test.go",
    "apps/backend/internal/task/service/service_workspace_sources.go",
    "apps/backend/internal/task/service/service_workspace_sources_test.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/task_http_handlers_test.go",
    "apps/backend/internal/task/handlers/task_ws_handlers.go",
    "apps/backend/internal/gitlab/models.go",
    "apps/backend/internal/gitlab/client_helpers.go",
    "apps/backend/internal/gitlab/pat_client_search_actions_test.go"
  ],
  "scenarios": [
    {
      "id": "per-user-recency-store-and-sync",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-003.2",
        "AC-TASKS-REPO-PICKER-RANKING-003.4",
        "AC-TASKS-REPO-PICKER-RANKING-003.5"
      ],
      "owner": "01-backend-recency-and-activity",
      "setup": "Initialize user store, service, HTTP handler, boot builder, and WS user broadcaster with two users and both accessible and inaccessible/deleted workspaces.",
      "action": "Record repository IDs across workspaces, replay identical leading IDs, exceed 25 IDs, delete a workspace, inject a CAS conflict and a storage error, and read via HTTP GET and boot.",
      "expected": "Per-user workspace rows cap at 25 distinct IDs, no-op replays emit no write or WS event, HTTP GET and boot return only accessible existing workspaces, workspace deletion removes its rows, WS updates reach only the owning user without user_id, and boot/recording errors fail open.",
      "check": "Run Go tests for internal/user/..., internal/gateway/websocket, and internal/backendapp boot state.",
      "surfaces": []
    },
    {
      "id": "workspace-last-used-and-task-recording",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-003.1",
        "AC-TASKS-REPO-PICKER-RANKING-003.3",
        "AC-TASKS-REPO-PICKER-RANKING-003.4",
        "AC-TASKS-REPO-PICKER-RANKING-003.5"
      ],
      "owner": "01-backend-recency-and-activity",
      "setup": "Seed workspace repositories with historical task_repositories rows, duplicate repository rows, and a recording stub on TaskHandlers.",
      "action": "Call ListRepositories, create tasks via HTTP and WS, attach new sources, replay an unchanged attachment, and fail a task creation.",
      "expected": "ListRepositories attaches accurate MAX(created_at) last_used_at on SQLite and PostgreSQL (preserved across dedupe); successful creates and changed attaches record resolved repository IDs in order; failed creates and unchanged retries do not record; recorder errors do not fail task endpoints.",
      "check": "Run Go tests for internal/task/repository/sqlite, internal/task/service, and internal/task/handlers.",
      "surfaces": []
    },
    {
      "id": "gitlab-activity-timestamp",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-001.2"
      ],
      "owner": "01-backend-recency-and-activity",
      "setup": "Serve a mocked GitLab /projects response containing last_activity_at timestamps.",
      "action": "Call PATClient.ListUserProjects.",
      "expected": "Returned gitlab.Project structs populate LastActivityAt from the payload and leave it nil when omitted.",
      "check": "Run Go tests for internal/gitlab.",
      "surfaces": []
    },
    {
      "id": "discovery-and-managed-clone-hygiene",
      "ac": [
        "AC-TASKS-REPO-PICKER-RANKING-004.1",
        "AC-TASKS-REPO-PICKER-RANKING-004.2",
        "AC-TASKS-REPO-PICKER-RANKING-004.3"
      ],
      "owner": "01-backend-recency-and-activity",
      "setup": "Create a temp discovery root containing a real git repo, a developer-owned linked worktree of that repo, a Kandev-owned linked worktree pointing into repoCloneLocation, a non-dot TaskWorktreeRoots dir with a repo, and a repoCloneLocation dir with both workspaces/ and _providers/ clones; seed managed clone, task worktree, and user-checkout rows in ListRepositories.",
      "action": "Run repository discovery, verify discoveryRoots() allow-listing for repoCloneLocation, and call Service.ListRepositories.",
      "expected": "Discovery returns the real repo and the developer-owned linked worktree while skipping TaskWorktreeRoots, repoCloneLocation, and the Kandev-owned linked worktree; discoveryRoots() still allows repoCloneLocation; ListRepositories marks managed clones and task worktrees without flagging user checkouts.",
      "check": "Run Go tests for internal/task/service discovery and resource suites.",
      "surfaces": []
    }
  ]
}
```

## Verification

Highest-risk boundaries: SQLite `MAX(created_at)` scanning silently failing or
returning zero timestamps while PostgreSQL expects `sql.NullTime`, discovery
accidentally dropping developer-owned linked worktrees or breaking `ListBranches`
allow-listing on managed clones, or a failing recency recorder breaking task
creation.

```bash
(cd apps/backend && go test ./internal/user/... ./internal/gateway/websocket -run 'Test.*RepositoryRecentUse|TestRegisterUserNotifications')
(cd apps/backend && go test ./internal/backendapp -run 'TestBootInitialState.*RepositoryRecentUse')
(cd apps/backend && go test ./internal/task/repository/sqlite ./internal/task/service ./internal/task/handlers -run 'Test.*(Repository|Discovery|LastUsed|ManagedClone|Worktree|AttachWorkspaceSources|CreateTask.*RecentUse)')
(cd apps/backend && go test ./internal/gitlab -run 'Test.*ListUserProjects')
# Set KANDEV_TEST_POSTGRES_DSN to an isolated PostgreSQL test database.
(cd apps/backend && go test ./internal/task/repository/sqlite -run '^TestListRepositoriesAttachesNewestWorkspaceTaskUsePostgres$' -count=1)
```

## Files likely touched

- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/store/store.go`
- `apps/backend/internal/user/store/sqlite.go`
- `apps/backend/internal/user/store/repository_recent_use.go`
- `apps/backend/internal/user/store/repository_recent_use_test.go`
- `apps/backend/internal/user/service/service.go`
- `apps/backend/internal/user/service/repository_recent_use.go`
- `apps/backend/internal/user/service/repository_recent_use_test.go`
- `apps/backend/internal/user/dto/dto.go`
- `apps/backend/internal/user/controller/controller.go`
- `apps/backend/internal/user/handlers/handlers.go`
- `apps/backend/internal/user/handlers/repository_recent_use_test.go`
- `apps/backend/internal/events/types.go`
- `apps/backend/pkg/websocket/actions.go`
- `apps/backend/internal/gateway/websocket/user_notifications.go`
- `apps/backend/internal/gateway/websocket/user_notifications_test.go`
- `apps/backend/internal/backendapp/boot_state.go`
- `apps/backend/internal/backendapp/boot_state_repository_recent_use_test.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/services.go`
- `apps/backend/internal/persistence/requiredstores/catalog.go`
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/repository/sqlite/repository_entity.go`
- `apps/backend/internal/task/repository/sqlite/repository_entity_test.go`
- `apps/backend/internal/task/repository/sqlite/repository_entity_last_used_postgres_test.go`
- `apps/backend/internal/task/service/service_resources.go`
- `apps/backend/internal/task/service/service.go`
- `apps/backend/internal/task/service/service_resources_test.go`
- `apps/backend/internal/task/service/service_resources_dedupe_test.go`
- `apps/backend/internal/task/service/repository_discovery.go`
- `apps/backend/internal/task/service/repository_discovery_state.go`
- `apps/backend/internal/task/service/repository_discovery_test.go`
- `apps/backend/internal/task/service/service_workspace_sources.go`
- `apps/backend/internal/task/service/service_workspace_sources_test.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/task_http_handlers_test.go`
- `apps/backend/internal/task/handlers/task_ws_handlers.go`
- `apps/backend/internal/gitlab/models.go`
- `apps/backend/internal/gitlab/client_helpers.go`
- `apps/backend/internal/gitlab/pat_client_search_actions_test.go`

## Dependencies

None.

## Risks

- Scanning `MAX(created_at)` differently between SQLite and PostgreSQL if the
  dialect check is missed.
- Recording `taskDTO.Repositories` before verifying `CreatedIdentityLost` or
  `result.Changed` could record duplicate/aborted attempts.
- Removing `repoCloneLocation` from `discoveryRoots()` instead of
  `effectiveDiscoveryRoots()` would break `ListBranches` on cloned repos.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/repository-picker-ranking.md`
- `docs/specs/tasks/system-design/repository-picker-ranking.md`
- `docs/decisions/2026-12-16-bounded-repository-recency.md`
- `apps/backend/internal/user/store/agent_profile_recent_use.go`
- `apps/backend/internal/user/service/agent_profile_recent_use.go`
- `apps/backend/internal/task/repository/sqlite/subagent_context_backfill.go`

## Results

Attempt 2 revalidates all backend scenarios at the current input digest. The review correction adds consistent cleaned and symlink-resolved path comparisons for discovery exclusions and repository picker flags. Focused regression tests reproduced the symlink-root leak before the fix and pass afterward; repository, task-history, activity, workspace cleanup, and selected Go lint checks pass.



Attempt 3 reruns the backend user-recency, boot, task-repository/service/handler, GitLab, and discovery suites after reopening the work order. All fresh non-PostgreSQL Go checks pass. The PostgreSQL-specific test is skipped in this session because `KANDEV_TEST_POSTGRES_DSN` is unset; the independent Round 2 PostgreSQL 16 pass remains included as evidence. Backend source is unchanged in Round 3.

```json
[
  {
    "id": "per-user-recency-store-and-sync",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "5c3ad17713edcad4809b2930be5010c4800e3e586cc93f7128b2bf3e1fcb1bce",
    "observed": "The repository recent-use store/service tests pass for per-user and workspace isolation, the 25-ID cap, no-op suppression, revision retries, access-filtered GET/boot hydration, owner-only WebSocket delivery, workspace-delete cleanup, and fail-open boot behavior when the table is unavailable. SQL guard and race-enabled store-conformance checks also pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-user-and-ws.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-boot-state-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-storeconformance-race-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-sqlguard-final.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-user-and-ws.log": "8ad2fd539d0fe83722d622dcde6408f7319d93f45c22a43130833d048858457a",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-boot-state-recheck.log": "3d9c4a0776908eaa18f0fe8a13c1daadb8a174fabd71367a2668f0c6841e9968",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-storeconformance-race-recheck.log": "99a2e873b7bdac6e63939f4d8726b05e068f60f2857bdc681187b81a108a443c",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-sqlguard-final.log": "8afd4c37f583436d2017eb34d17e58875de418d50e0e3f9fec33ef412c245c8d",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log": "57ddacfa668812d4ac737b540d92a08d10d738bd21ecad08c989eb1e8b322f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "workspace-last-used-and-task-recording",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "5c3ad17713edcad4809b2930be5010c4800e3e586cc93f7128b2bf3e1fcb1bce",
    "observed": "SQLite and PostgreSQL ListRepositories return the newest task-repository timestamp and nil for an unused repository. HTTP and WebSocket task creation and changed source attachment record resolved IDs asynchronously; failed creation, unchanged attachment retries, and recorder errors do not fail the primary operation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-task-paths-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-last-used-postgres.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-workspace-delete.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-task-paths-recheck.log": "eaeb485b4d768ca5b25665af67bffaae337ba690accebfc6a1cd39db93e6ffb1",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-last-used-postgres.log": "40886b672bb24151601a82a9a431e19ed058e2361662c4d5d81a5b3a748dec93",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-workspace-delete.log": "0cda72982791d384c74caa8f8195fbedf520fc41d610947c8dd21d1bde562840",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log": "57ddacfa668812d4ac737b540d92a08d10d738bd21ecad08c989eb1e8b322f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "gitlab-activity-timestamp",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "5c3ad17713edcad4809b2930be5010c4800e3e586cc93f7128b2bf3e1fcb1bce",
    "observed": "GitLab ListUserProjects decodes last_activity_at when present and leaves the activity timestamp nil when the provider omits it.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-gitlab.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-gitlab.log": "f5b2cdd4ed2db48f8b8126ef602230d1a4585ba503246e2b33c0dd1904f40f13",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log": "57ddacfa668812d4ac737b540d92a08d10d738bd21ecad08c989eb1e8b322f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "discovery-and-managed-clone-hygiene",
    "attempt": 1,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree)",
    "digest": "5c3ad17713edcad4809b2930be5010c4800e3e586cc93f7128b2bf3e1fcb1bce",
    "observed": "Automatic discovery skips configured task-worktree roots, the managed clone root, and Kandev-linked worktrees while preserving developer-owned linked worktrees and the branch/read allow-list for managed clones. ListRepositories flags managed clones and task worktrees without flagging developer checkouts.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-task-paths-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-task-paths-recheck.log": "eaeb485b4d768ca5b25665af67bffaae337ba690accebfc6a1cd39db93e6ffb1",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-lint-final-recheck.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-source-hygiene.log": "57ddacfa668812d4ac737b540d92a08d10d738bd21ecad08c989eb1e8b322f2a"
    },
    "verdict": "pass"
  },
  {
    "id": "per-user-recency-store-and-sync",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Per-user/workspace recent-use store and service, access-filtered GET and boot hydration, WebSocket owner delivery, workspace-delete cleanup, revision handling, and fail-open hydration tests pass. Backend user/recent-use and boot-state suites both pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.KGYKagS2.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.sOgM6DJ4.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.KGYKagS2.log": "9d5854f4a58924f9925c389a975c4aedee7be9332f10968b879b75fb05936d45",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.sOgM6DJ4.log": "0df5e56da70700b4e7b1fc10473c962804ad8616beaa1673ddb2f48488c1d740"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "workspace-last-used-and-task-recording",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Task repository and handler suites pass for workspace last-used projection and asynchronous task/source recording. The isolated PostgreSQL newest-task-use test also passes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.zglMthd1.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.yTtAGsfn.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.zglMthd1.log": "4c5add8e0ee5183eed422bfff220cbc9676048971ee7a9a416f8a7c28b897cc4",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.yTtAGsfn.log": "f897f108e8a354cb7b3f1797977a23430433d08a7a3ad3242d7e89c75ba7db7d"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "gitlab-activity-timestamp",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "GitLab ListUserProjects activity timestamp decoding and absent-timestamp fallback tests pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.avyrmRtX.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.avyrmRtX.log": "2d56bb6e0c0d7acf4a341db8f88e0c5d439411028a895d8d496f2aae0cd30cec"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "discovery-and-managed-clone-hygiene",
    "attempt": 2,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree after review corrections)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "The symlink-root regression was reproduced: managed clone/worktree roots and linked worktrees leaked, and managed-clone flags were false. After resolving candidate and root paths consistently, symlinked clone/task roots and Kandev-linked worktrees are excluded while ordinary repos and developer-owned worktrees remain; focused service tests and selected Go lint pass.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.go-test.jwQjSaDj.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.go-test.88uUeB2L.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.zglMthd1.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-lint.a2PwEVp9.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.go-test.jwQjSaDj.log": "ccdd015e14929c0a358f946fc0b002d3362666a18d05060bbe80a42107775f5f",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.go-test.88uUeB2L.log": "77f08e62c9986fca85954da0cbda616bbda17c49a6254d5227aa25918eb989e9",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-test.zglMthd1.log": "4c5add8e0ee5183eed422bfff220cbc9676048971ee7a9a416f8a7c28b897cc4",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-correction/kandev-run.backend-lint.a2PwEVp9.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Reproduced the review finding in the preserved failing run, corrected the implementation and regression coverage, then reran the affected and adjacent checks."
  },
  {
    "id": "per-user-recency-store-and-sync",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Fresh user store/service/handler and user WebSocket tests pass, along with boot hydration coverage for accessible repository recency.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-user-websocket.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-boot.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-user-websocket.log": "ba465579c287aa8947525c1921cce2998b3635d055f6e9fd0c4453742a7564f7",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-boot.log": "56304e447eb578f63457e37ff716f8314afa55257b810d410cf815443dc9a8f7"
    },
    "verdict": "pass",
    "resolution": "Reopened the backend work order and reran the repository recency, task recording, GitLab activity, and discovery suites. No backend source changed in Round 3. The current PostgreSQL invocation skipped because KANDEV_TEST_POSTGRES_DSN is unset; the independent PostgreSQL 16 pass from Round 2 is retained as evidence."
  },
  {
    "id": "workspace-last-used-and-task-recording",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Fresh SQLite repository, service, and handler tests pass for task recording, workspace last-used projection, symlink-aware managed-clone/worktree flags, and attachment behavior. The current PostgreSQL test invocation reports a skip because its DSN is unset; the Round 2 PostgreSQL 16 run passed and is included.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-task.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-postgres-verbose.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/02-task-last-used-recording.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-task.log": "17154f70f751252aa629a881171a73dc8fe9295b1523dc883cfedb2e35dca79d",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-postgres-verbose.log": "62fb102f3cb7e5a6304e349f1052d49107797072a3f8a7acdf16d8ea5190d0b0",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/02-task-last-used-recording.log": "a16005064669b0757e1c6f743f711ad33f61f5278a1aebf74057cecb03f6f2fa"
    },
    "verdict": "pass",
    "resolution": "Reopened the backend work order and reran the repository recency, task recording, GitLab activity, and discovery suites. No backend source changed in Round 3. The current PostgreSQL invocation skipped because KANDEV_TEST_POSTGRES_DSN is unset; the independent PostgreSQL 16 pass from Round 2 is retained as evidence."
  },
  {
    "id": "gitlab-activity-timestamp",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Fresh GitLab ListUserProjects tests pass for activity timestamp decoding.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-gitlab.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-gitlab.log": "8c8ac848bf15d782981fc3a180619492343ca7b18da9e40db472bed6ceaff03f"
    },
    "verdict": "pass",
    "resolution": "Reopened the backend work order and reran the repository recency, task recording, GitLab activity, and discovery suites. No backend source changed in Round 3. The current PostgreSQL invocation skipped because KANDEV_TEST_POSTGRES_DSN is unset; the independent PostgreSQL 16 pass from Round 2 is retained as evidence."
  },
  {
    "id": "discovery-and-managed-clone-hygiene",
    "attempt": 3,
    "revision": "b02f59c5860893541797ed01186a762a78c3f128 (dirty worktree, Round 3 verification)",
    "digest": "e734e1a67182d0195020fb0704aa8524bee1021d1514f20e62a8eb8519a6f1fa",
    "observed": "Fresh repository service and discovery tests pass; Round 2 real-symlink regressions confirm exclusion and picker flags when roots resolve through symlinks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-task.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/04b-recheck-symlink-hygiene.log",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/04-discovery-hygiene.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review-round3/backend-task.log": "17154f70f751252aa629a881171a73dc8fe9295b1523dc883cfedb2e35dca79d",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/04b-recheck-symlink-hygiene.log": "bedd7d263f136d80ba625c2929a6efdc7ef5ecb8ab0f2473ff9ff10037c372e2",
      "/root/.cache/kdev-control/runs/repository-picker-ranking-review/round2/04-discovery-hygiene.log": "5dc33a5aa2f15067d8589ffa196d6a771d2dee50438168a3b3066398cbe93432"
    },
    "verdict": "pass",
    "resolution": "Reopened the backend work order and reran the repository recency, task recording, GitLab activity, and discovery suites. No backend source changed in Round 3. The current PostgreSQL invocation skipped because KANDEV_TEST_POSTGRES_DSN is unset; the independent PostgreSQL 16 pass from Round 2 is retained as evidence."
  }
]
```

Historical attempt records and fixes (with hashes): `task-01-red.log` `05ebabc77a1afe2ead6de183cf2fb7e5cebaa6646ac7f75154624bd2f06af116`; `task-01-storeconformance-race.log` `9baba1e95454f735c14e717b6f17c9e88372824157e54dec0df557527f6775f8`; `task-01-lint-first-failure.txt` `7aed7f4cc234fcd803241f112a7739283af2a70b2145fc86f7fb44dd2de888da`; `task-01-lint-recheck.log` `9c6b9e12b6b2a88acd31f1450579d7621d687a639b2813b947a1a2816e24d8ba`; and reconstructed attempt note `/root/.cache/kdev-control/runs/repository-picker-ranking/task-01-prior-attempt-notes.txt` `f7d26017b7e7e0157bf555e10739ab7acf1c10e87942cd55030646d57498fbda`.
