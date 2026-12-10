---
status: active
system: tasks
created: 2026-12-09
updated: 2026-12-09
owners:
  - kandev
---

# Bounded Task List and Snapshot Payloads Requirements

## Overview

Board snapshots, task lists, sidebar pages, and initial boot state currently
serialize the full `TaskDTO` record for every live task, including unbounded
task descriptions, the full public metadata map, and per-repository metadata.
On boards with several hundred tasks, multi-task responses can grow to many
megabytes even though list surfaces render only compact titles, 1-2 line
description previews, status summaries, and badges.

The tasks system owns the bounded summary task projection, backward- and
mixed-version-compatible opt-in delivery across HTTP and boot boundaries,
canonical single-task hydration on edit and preview, and shared store
reconciliation across board, sidebar, task-list, and WebSocket surfaces.

## Terminology

- **Task list summary projection:** A bounded `TaskDTO` carrying
  `projection: "summary"`, `description` capped at 512 Unicode runes (with
  `description_truncated: true` when shortened), a strictly typed and
  size-bounded `metadata` allowlist, and omitted `repositories[].metadata` and
  `repositories[].checkout_options`.
- **Canonical task record:** The complete, untruncated `TaskDTO` (without
  `projection: "summary"` or `description_truncated`) returned by single-task
  reads (`GET /api/v1/tasks/:id`, `by-external-id`, task-detail boot
  `selectedTask`, WebSocket `task.get`, external agent routes) and by un-opted
  HTTP/boot calls.
- **Task provenance (`full` / `summary` / `partial`):** Client-side record
  completeness state distinguishing confirmed canonical reads (`full`),
  bounded list projections (`summary`), and event-only WebSocket stubs or
  unconfirmed rows (`partial`).
- **Description preview cap:** The maximum length of `description` in a summary
  projection: 512 Unicode runes.

## Requirements

### REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001: Bounded Task List and Snapshot Payloads

**Intent:** Keep multi-task board, sidebar, task-list, and boot payloads small
and strictly bounded regardless of how large task descriptions or metadata grow,
while maintaining mixed-version compatibility across older tabs, disk/Vite
bundles, and older backends, and guaranteeing lossless full-record fidelity when
opening or editing any task.

**User story:** As a Kandev user with hundreds of live tasks, I want board,
sidebar, and task-list views to load compact task summaries and hydrate full
records on demand, so that large workspaces remain responsive without archiving
tasks or risking data loss on edit.

#### Acceptance criteria

- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.1:** When a caller opts into
  `?view=summary` on `GET /api/v1/workflows/:id/snapshot`,
  `GET /api/v1/workspaces/:id/snapshot`, `GET /api/v1/workflows/:id/tasks`,
  `GET /api/v1/workspaces/:id/tasks`, `POST /api/v1/workspaces/:id/sidebar/query`
  (preserving the existing JSON request body unchanged so mixed-version
  new-client/old-server requests do not fail `DisallowUnknownFields()`), or
  `GET /api/v1/app-state` (with invalid explicit `view` query values rejected
  with HTTP `400`), or when an HTML shell serves a bundle declaring the
  `task-summary-v1` boot capability, the backend shall project each non-selected
  multi-task row so that:
  1. `projection` is `"summary"`.
  2. `description` contains at most 512 Unicode runes without splitting
     multi-byte UTF-8 sequences, and `description_truncated` is `true` if and
     only if runes were omitted (omitted when `false`).
  3. `metadata` contains only the explicitly typed, size-bounded list-surface
     allowlist keys (including a bounded deterministic digest for
     `initial_session_runtime_config`), dropping non-allowlisted, malformed, or
     oversized values, and is omitted when empty.
  4. `repositories[].metadata` and `repositories[].checkout_options` are omitted.
- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.2:** When rendering the Kanban
  board, desktop sidebar, mobile task switcher, or `/tasks` list from summary
  projections, all existing card/row elements (1-2 line description preview,
  repository chips, PR/MR/issue badges, workspace mode, config mode, fork-PR
  manual-start indicator, status summary, dependency badges, priority, WIP
  queue state, and live move-preview invalidation on runtime-seed changes) shall
  continue to work without regressions. Client-side board quick-search shall
  match deterministically against the 512-rune description prefix regardless of
  whether a task has been hydrated, while server-side workspace search
  (`GET /api/v1/workspaces/:id/tasks?query=...`) continues to match full
  persisted descriptions.
- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.3:** When serving canonical
  single-task reads (`GET /api/v1/tasks/:id`,
  `GET /api/v1/workspaces/:id/tasks/by-external-id`, task-detail boot
  `selectedTask`, WebSocket `task.get`, external agent API routes), un-opted
  HTTP list/snapshot/sidebar/`/api/v1/app-state` requests (including older
  browser tabs), or HTML shells whose served bundle (`KANDEV_WEB_DIST_DIR`,
  embedded, or Vite) does not declare `task-summary-v1`, the backend shall
  return the complete untruncated `description`, full `PublicTaskMetadata`, and
  full repository metadata without `projection: "summary"` or
  `description_truncated`. On `/t/:id` boot serialization, when the active task
  also appears in the sidebar or initial board slice, the serialized boot entity
  graph shall retain the full canonical record for the active task without stale
  summary flags while keeping unrelated sidebar tasks bounded.
- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.4:** When a user opens **Edit Task**
  from any surface (board card via `KanbanBoardDialogs`, `TaskPreviewPanel`,
  desktop sidebar, mobile task switcher, or fork-review start) for any task whose
  cached record is not confirmed canonical (`projection !== "full"`, covering
  both `summary` rows with long or short descriptions and `partial` WebSocket
  stubs), the web client shall fetch the canonical task via
  `GET /api/v1/tasks/:id` and mark the editor ready only when an accepted
  canonical (`full`) record matching the latest known task version is present.
  While hydrating, if a newer summary overtakes an in-flight canonical fetch, or
  on fetch failure, every edit entry point (rendered `UpdateButton`,
  `StartTaskSplitButton` primary and alternate actions, `DefaultSubmitButton`,
  keyboard/composer submit, `handleUpdateWithoutAgent`, and `performTaskUpdate`
  before `issueRunnerSwitchIfChanged`) shall remain disabled/blocked and keep
  the dialog open without mutating. On success, canonical values populate the
  editor and untouched descriptions are omitted from `PATCH /api/v1/tasks/:id`;
  on failure, the dialog displays a localized error with a Retry action.
- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.5:** Shared task state reconciliation
  at `taskOverview` (covering board snapshots, sidebar page cache refreshes,
  WebSocket lifecycle events, and detail/preview fetches) shall stamp `full`
  provenance only at known complete read boundaries, keep event-only WebSocket
  stubs `partial` (preserving existing provenance on same-version partial
  patches, downgrading an existing `full` or `summary` row to `partial` when a
  partial event advances `updatedAt` without supplying canonical fields, and
  allowing same-version summaries to promote `partial` rows), scope canonical
  reads by task ID and workspace context generation, reject stale responses
  whose `updatedAt` predates the current row, and preserve canonical fields
  (`description`, `descriptionTruncated: false`, `metadata`, canonical
  `repositories`, `projection: "full"`) across same-`updatedAt` summary
  refreshes while accepting newer `updatedAt` summaries and live status updates.
  Opening `TaskPreviewPanel` on a non-canonical task shall trigger a scoped
  background canonical fetch, using only an accepted current-version canonical
  record while keeping non-canonical preview actions usable and gating
  canonical-dependent preview actions cleanly on readiness or retryable error.
- **AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.6:** On the 400-task synthetic
  reference fixture (each task with a 30 KB description, heavy non-list
  metadata, repository metadata, and bounded status summary) served through the
  real `GET /api/v1/workflows/:id/snapshot` HTTP handler, the `?view=summary`
  identity response shall be at least 80% smaller than the full identity
  response, and combined with HTTP gzip compression shall transfer at least 95%
  fewer wire bytes.

## Out of scope

- Changing the WebSocket `task.list` / MCP `list_tasks_kandev` response shape.
- Changing server-side pagination semantics or adding new pagination to
  `GET /api/v1/workflows/:id/snapshot`.
- Changing the External Agent OpenAPI v1 task schema
  (`internal/externalagent/apiv1`).
- Changing HTTP transport compression (owned by the
  [platform system](../../platform/requirements/http-response-compression.md)).
