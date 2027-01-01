# ADR-2026-12-16-bounded-repository-recency: Store Per-User Repository Recency in Bounded Workspace Rows with Task-History Fallback

**Status:** accepted
**Date:** 2026-12-16
**Area:** backend, frontend, protocol

## Context

The unified repository picker orders local and remote repositories across New
Task, New Subtask, and Add Workspace Sources. Users need their own recently
used repositories to appear first across sessions and devices, while also
benefiting immediately from existing workspace task history on upgrade without
starting from an empty list.

Updating `users.settings` JSON on every task creation or source attachment
would amplify database writes, CAS contention, and full `user.settings.updated`
WebSocket broadcasts—the same problem already documented for agent profiles in
[ADR 2026-08-27](2026-08-27-bounded-agent-profile-recency.md).

## Decision

Extend the bounded-recency table pattern from
[ADR 2026-08-27](2026-08-27-bounded-agent-profile-recency.md) to per-user
workspace repository recency:

1. Store per-user repository recency in a dedicated `user_repository_recent_use`
   table keyed by `(user_id, workspace_id)` with `FOREIGN KEY (user_id)
   REFERENCES users(id) ON DELETE CASCADE`, an ordered JSON array of at most
   25 distinct workspace repository IDs, a monotonic `revision`, and
   `updated_at`. Do not add this history to `users.settings`.
2. Record recent use server-side as a best-effort asynchronous side effect of
   interactive HTTP/WS task creation and changed workspace-source attachments,
   suppressing no-op writes and publishing a compact, user-routed WebSocket
   event (`user.repository_recent_use.updated`) with `user_id` stripped.
3. Filter reads (`GET /api/v1/user/repository-recent-use` and authenticated
   boot hydration) to workspaces currently accessible to the caller, and clean
   up workspace rows when a workspace is deleted.
4. Derive workspace-level fallback recency (`last_used_at`) from existing
   `task_repositories` rows inside `ListRepositories` using a single indexed
   batch query, avoiding any migration backfill.

## Consequences

- Each `(user_id, workspace_id)` pair occupies at most one small row (~1 KiB)
  and never churns `users.settings`.
- Existing workspaces immediately rank previously used repositories ahead of
  unused ones via `last_used_at`, while each user builds an independent top-25
  order as they create tasks and attach sources.
- Per-user recency stays portable across reloads and devices under
  [ADR 0041](0041-backend-owned-portable-user-settings.md).
- Deleted, inaccessible, or unknown repository IDs are filtered out at read and
  ranking boundaries without breaking picker behavior.

## Alternatives Considered

1. **Store per-user repository history in `users.settings`.** Rejected because
   every task creation would rewrite and rebroadcast the entire settings JSON.
2. **Derive recency only from `task_repositories`.** Rejected because tasks are
   workspace-scoped without a universal creator column, so users in shared
   workspaces would overwrite each other's top repositories.
3. **Track per-user history only, without `task_repositories` fallback.**
   Rejected because existing workspaces would start cold with no recency order
   until users recreate tasks in every repository.
4. **Add a client-callable `PUT` endpoint for repository recency.** Rejected
   because interactive task creation and workspace-source attachment already
   pass through server handlers with resolved repository IDs, preventing
   forged or cancelled-draft writes.
