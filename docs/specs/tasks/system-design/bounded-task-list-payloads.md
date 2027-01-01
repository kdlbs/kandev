---
status: current
system: tasks
updated: 2026-12-09
requirements:
  - REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001
---

# Bounded Task List and Snapshot Payloads System Design

## Purpose and boundaries

The tasks system owns `TaskDTO`, task metadata projection, opt-in `?view=summary`
HTTP list/snapshot/sidebar/app-state handlers, capability-gated HTML boot task
projections, boot entity graph full-record precedence, shared `taskOverview`
3-state provenance reconciliation, and frontend canonical hydration for edit and
preview flows.

Transport-level HTTP gzip compression belongs to the
[HTTP response compression design](../../platform/system-design/http-response-compression.md).
The bounded `TaskStatusSummary` projection remains governed by the
[bounded task status delivery design](../../platform/system-design/bounded-task-status-delivery.md).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001` | [Components and responsibilities](#components-and-responsibilities), [Data and contracts](#data-and-contracts), [Boot delivery coupling and entity graph precedence](#boot-delivery-coupling-and-entity-graph-precedence), [Shared store reconciliation and 3-state provenance](#shared-store-reconciliation-and-3-state-provenance), [Control flow](#control-flow), [Failure and recovery](#failure-and-recovery) |

## Components and responsibilities

### Backend

- **`apps/backend/internal/task/models/public_metadata.go`:**
  - Keeps `PublicTaskMetadata(metadata)` unchanged for canonical reads and
    events.
  - Adds `ListTaskMetadata(metadata map[string]interface{}) map[string]interface{}`
    on top of `PublicTaskMetadata`, enforcing explicit types, sub-key
    projections, and strict byte bounds on every retained key plus a
    deterministic SHA-256 digest for `initial_session_runtime_config`.
- **`apps/backend/internal/task/dto/dto.go` and `task_list_projection.go`:**
  - Adds two fields to `TaskDTO`:
    - `Projection string` (`json:"projection,omitempty"` — `"summary"` on
      summary rows; empty/omitted on canonical full rows)
    - `DescriptionTruncated bool` (`json:"description_truncated,omitempty"`)
  - Exports `const TaskProjectionSummary = "summary"`,
    `const MaxListDescriptionRunes = 512`, `ProjectTaskListSummary(dto TaskDTO)
    TaskDTO`, and `ProjectTaskListSummaries(dtos []TaskDTO) []TaskDTO`.
- **Uniform `?view=summary` opt-in across all HTTP multi-task routes:**
  - Shared query-param helper `parseTaskListView(c *gin.Context) (summary bool, ok bool)`:
    `""` or `"full"` -> `(false, true)`; `"summary"` -> `(true, true)`; any
    other value -> writes HTTP `400` and returns `(false, false)`.
  - Wired into:
    - `GET /api/v1/workflows/:id/snapshot` & `GET /api/v1/workspaces/:id/snapshot`
      (`apps/backend/internal/task/handlers/workflow_handlers.go`)
    - `GET /api/v1/workflows/:id/tasks` & `GET /api/v1/workspaces/:id/tasks`
      (`apps/backend/internal/task/handlers/task_http_handlers.go`)
    - `POST /api/v1/workspaces/:id/sidebar/query`
      (`apps/backend/internal/task/handlers/sidebar_task_http.go` — reads
      `c.Query("view")` on the URL while keeping `models.SidebarTaskViewQuery`
      and the JSON request body completely unchanged so new-client/old-server
      requests never trip `decoder.DisallowUnknownFields()`!)
    - `GET /api/v1/app-state` (`apps/backend/internal/backendapp/helpers.go` —
      passes explicit `BootPayloadOptions{TaskSummary: summary}` to
      `bootPayload`; unnegotiated calls stay full!)
- **Capability-gated HTML boot delivery (`webapp/handler.go`, `webapp/dev_handler.go`,
  `webapp/payload.go`, `backendapp/boot_state*.go`):**
  - `webapp.BootPayloadOptions{TaskSummary bool}` is passed explicitly into
    `bootPayload(ctx, req, p, route, opts)` at every delivery boundary.
  - `webapp.HTMLSupportsTaskSummary(html []byte) bool` checks whether the
    served `index.html` (embedded, `KANDEV_WEB_DIST_DIR`, `apps/web/dist`, or
    fetched from Vite dev server) contains the capability marker
    `<meta name="kandev-boot-capabilities" content="task-summary-v1" />` (parsed
    as a token list so future capabilities compose cleanly).
  - `webapp.Handler.ServeHTTP` reads `index.html` before calling the payload
    builder, passes `BootPayloadOptions{TaskSummary: HTMLSupportsTaskSummary(indexHTML)}`,
    and renders the shell from those same bytes. `webapp.DevHandler.ServeHTTP`
    likewise inspects `indexHTML` fetched from Vite before calling the payload
    builder. Older disk or Vite bundles without the marker always receive full
    boot tasks.
  - When `opts.TaskSummary` is `true`, `boot_state.go` (`workflowSnapshotState`),
    `boot_state_routes.go` (`tasksForWorkspace` and `mapKanbanTaskState`
    emitting `"projection"` and `"descriptionTruncated"`), and
    `boot_state_task_detail.go` (`taskDetailSidebarTaskPage`, skipping the
    active `task.ID`) emit summary rows.
- **Canonical read paths (always full, never projected):**
  - `httpGetTask`, `httpGetTaskByExternalID`, `boot_state_task_detail.go`
    `selectedTask`, `wsGetTask`, `wsListTasks`, `external_agent_reads.go`.

### Frontend

- **Bundle boot capability marker & API opt-in:**
  - `apps/web/index.html`: declares
    `<meta name="kandev-boot-capabilities" content="task-summary-v1" />`.
  - `apps/web/src/boot-payload.ts` (`loadBootPayload`): sets
    `url.searchParams.set("view", "summary")` on `GET /api/v1/app-state`.
  - `apps/web/lib/api/domains/kanban-api.ts`: passes `?view=summary` on
    `fetchWorkflowSnapshot`, `listTasksByWorkspace`, and `querySidebarTasks`
    (`POST /api/v1/workspaces/${workspaceId}/sidebar/query?view=summary`,
    leaving the JSON body untouched).
- **Wire types & 3-state provenance (`"full" | "summary" | "partial"`):**
  - `apps/packages/types/src/http.ts` and `apps/web/lib/types/http.ts`: add
    `projection?: "summary" | "full"` and `description_truncated?: boolean`.
  - `apps/web/lib/state/slices/kanban/types.ts` and `task-overview-types.ts`:
    add `projection?: "full" | "summary" | "partial"` and
    `descriptionTruncated?: boolean`.
  - `toKanbanTask(source, options?: { defaultProjection?: "full" | "partial" })`
    in `apps/web/lib/kanban/map-task.ts`:
    - If `source.projection === "summary"`, stamps `projection: "summary"`.
    - Else uses `options?.defaultProjection ?? "partial"` — never assuming an
      unmarked payload is `"full"`!
    - Known complete read boundaries explicitly pass
      `{ defaultProjection: "full" }`: `fetchTask` (`task-navigation-reads.ts`,
      edit/preview hydration), un-opted full HTTP responses (`mapper.ts`,
      `kanban-api.ts`), canonical boot `selectedTask` / non-summary boot rows,
      and `createTask` / `updateTask` responses.
    - WebSocket event handlers (`apps/web/lib/ws/handlers/tasks.ts`) pass
      `{ defaultProjection: "partial" }` so protected lifecycle payloads
      (`safeProtectedTaskLifecyclePayload` in `task_notifications.go:519`) and
      other partial WS updates create unconfirmed `"partial"` stubs rather than
      false `"full"` rows, preserve existing provenance only on same-version
      partial patches, and downgrade an existing `"full"` or `"summary"` row to
      `"partial"` when a partial event advances `updatedAt` without supplying
      canonical fields.
- **Complete mapper & edit-target propagation:**
  - Propagate `projection` and `descriptionTruncated` across `map-task.ts`,
    `lib/ssr/mapper.ts`, `use-kanban-data.ts` (active board card mapper),
    `kanban-card.tsx`, `kanban-board.tsx` (`KanbanBoardDialogs`),
    `kanban-with-preview.tsx` (`useSelectedTask`), `task-preview-panel.tsx`
    (`buildBoardRow`), `use-task-actions-menu.ts` (`TaskActionsMenuBoardRow`),
    `task-actions-menu-dialogs.tsx` (`TaskActionsMenuEditDialog`),
    `task-session-sidebar-edit.tsx` (`SidebarTaskEditTarget`,
    `buildSidebarTaskEditTarget`), and `fork-review-task-start.tsx`.
- **Deterministic preview-only board quick-search & move-preview revision:**
  - `apps/web/lib/kanban/task-projections.ts` and
    `apps/web/hooks/domains/kanban/use-kanban-data.ts`: match client-side board
    search against a shared `descriptionSearchPreview(task.description)` helper
    capped at 512 Unicode code points so board filter results are identical
    before and after hydration. Full-description search remains on server-side
    `GET /api/v1/workspaces/:id/tasks?query=...`.
  - `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.ts`: add
    `"initial_session_runtime_config_digest"` to `TASK_METADATA_KEYS` so runtime
    seed changes invalidate move previews on summary tasks identically to full
    tasks.
- **Edit dialog hydration, accepted-version readiness, & full submit/footer gating (`TaskCreateDialog`):**
  - `useEditTaskFullHydration` in `apps/web/components/task-create-dialog-setup.ts`:
    triggers whenever `open && mode === "edit" && editingTask?.id &&
    editingTask.projection !== "full"` (covering `summary` rows with long or
    short descriptions AND `partial` WS stubs).
  - Scoped by `(editingTask.id, workspaceId, workspaceContextGeneration)` with
    `AbortController` + `beginTaskOverviewRead()` / `finishTaskOverviewRead()`.
  - **Accepted-version readiness verification:** After `fetchTask(id)` resolves
    and `retainTaskOverviews` runs, inspect the reconciled row in
    `store.getState().taskOverview.byId[id]`. Mark readiness `"ready"` **only
    if** the reconciled row for the still-active `(taskId,
    workspaceContextGeneration)` has `projection === "full"` and `updatedAt`
    matching (or newer than) the latest known task version. If a newer v2
    summary overtook an in-flight v1 `GET` (so the reconciled row is still
    `projection === "summary"` at v2), keep readiness closed and trigger a
    bounded automatic re-read (up to 2 attempts, then transition to retryable
    error state) — never marking ready from a discarded v1 `GET`!
  - **Every submit, footer, shortcut, and close path gated:**
    - Pass `editCanonicalReady: boolean` into `TaskCreateDialogFooterProps` and
      disable ALL rendered edit buttons when false: `UpdateButton`,
      `StartTaskSplitButton` (`disabled` and `altDisabled`),
      `DefaultSubmitButton` (`disabled`), `isNativeSubmitDisabled`, and
      `SHORTCUTS.SUBMIT` / `handleComposerSubmit`.
    - Check `!isEditTaskCanonicalReady(isEditMode, editHydration)` at the top
      of every edit submit entry point (`handleUpdateWithoutAgent`,
      `handleSubmit`, `handleCreateWithPlanMode`, `handleComposerSubmit`)
      **before** `setIsCreatingTask(true)` / `try { ... } finally { onOpenChange(false) }`
      so blocked pre-hydration submissions NEVER close the dialog.
    - Keep the defensive gate at the top of `performTaskUpdate`
      (`task-create-dialog-submit.tsx:650`) **before `issueRunnerSwitchIfChanged`**
      and ensure callers set `closeDialog = false` if `performTaskUpdate()`
      returns `null`.
    - Untouched-description omission: `performTaskUpdate` sends `description` in
      `PATCH /api/v1/tasks/:id` only when `!isStartedEdit && trimmedDescription
      !== canonicalInitialDescription.trim()`.
- **Preview panel hydration (`TaskPreviewPanel`):**
  - When opened on a task with `projection !== "full"`, starts a scoped
    canonical `fetchTask(task.id, { cache: "no-store", init: { signal } })`
    using the same accepted-version check (re-reading or surfacing retryable
    error if overtaken by a newer summary). Non-canonical preview controls stay
    immediately usable; canonical-dependent actions (`ForkReviewStart`, prompt
    enhance context) wait on accepted canonical readiness or show retryable
    error.

## Data and contracts

### Strictly typed, bounded list metadata (`models.ListTaskMetadata`)

`ListTaskMetadata` starts from `PublicTaskMetadata(metadata)` and copies ONLY
validated, size-bounded values:

| Key | Accepted type & projection | Max size / bound |
| --- | --- | --- |
| `review_watch_id`, `gitlab_review_watch_id`, `issue_watch_id`, `gitlab_issue_watch_id`, `jira_issue_watch_id`, `linear_issue_watch_id`, `sentry_issue_watch_id`, `origin`, `coordinator_id`, `agent_profile_id`, `executor_profile_id`, `initial_session_runtime_config_profile_id` | Non-empty `string` | `<= 256` bytes (drop if malformed or oversized) |
| `issue_url` | Non-empty `string` | `<= 2048` bytes (matches `maxPullRequestURLBytes`) |
| `issue_number` | Finite integer (`int`/`int64`/`float64` with zero fractional part) | Scalar number |
| `config_mode`, `kandev.detached`, `fork_pr_requires_manual_start` | `bool` | Scalar bool |
| `workspace` | Object projected strictly to `mode` (`"inherit_parent" \| "new_workspace" \| "shared_group"`) and `orphaned` (`bool`) | 2 scalar keys |
| `workflow_initial_session` | Object projected strictly to `session_id` (`string <= 256`B) and `agent_profile_id` (`string <= 256`B) | 2 scalar keys |
| `workflow_session_route` | Object projected strictly to `operation_id`, `destination_step_id`, `entry_identity`, `destination_session_id` (each `string <= 256`B) and `phase` (`string <= 64`B) | 5 scalar keys |
| `initial_session_runtime_config_digest` | Server-computed hex SHA-256 of canonical JSON of `initial_session_runtime_config` (when present; never copied from caller metadata) | 64 bytes fixed |

All other keys (`last_launch_error`, `last_turn_error`, `applied_deferred_moves`,
`handoffs`, `handoff_source`, `parent_question`, `parent_question_response`,
`initial_session_runtime_config`, `kandev.agent_tool_names`, arbitrary
integration/user blobs) are excluded from summary metadata and remain available
on canonical reads.

### Description truncation helper

```go
const (
    TaskProjectionSummary   = "summary"
    MaxListDescriptionRunes = 512
)
```

Truncation iterates UTF-8 rune boundaries until `MaxListDescriptionRunes` runes
are consumed. If additional runes remain, it returns the prefix and sets
`DescriptionTruncated = true`. Strings with `<= 512` runes stay verbatim with
`DescriptionTruncated = false` (omitted from JSON). `Projection` is always set
to `"summary"` on every summary-projected row regardless of description length.

## Boot delivery coupling and entity graph precedence

1. **Delivery-boundary capability check:**
   - `GET /api/v1/app-state`: checks `?view=summary` (rejects invalid explicit
     `view` with `400`; un-opted calls pass `BootPayloadOptions{TaskSummary: false}`).
   - `webapp.Handler.ServeHTTP` & `webapp.DevHandler.ServeHTTP`: inspect the
     served `index.html` for `<meta name="kandev-boot-capabilities"
     content="...task-summary-v1..." />` and pass
     `BootPayloadOptions{TaskSummary: supported}` explicitly to `bootPayload`.
2. **Selected-row exception on `/t/:id`:** `boot_state_task_detail.go` skips
   `ProjectTaskListSummary` for the active `task.ID` when building
   `taskDetailSidebarTaskPage` (and any detail board slice).
3. **Explicit full-record precedence in `mergeBootEntity`
   (`apps/backend/internal/webapp/payload.go`):**
   - A task entity is a summary iff `bootString(m["projection"]) == "summary"`.
   - When `existing` is canonical (`!= "summary"`) and `incoming` is `"summary"`:
     never overwrite `description`, `metadata`, `repositories`,
     `workspace_folders`, `description_truncated`, `descriptionTruncated`, or
     `projection` from `incoming`.
   - When `existing` is `"summary"` and `incoming` is canonical (`!= "summary"`):
     overwrite `description`, `metadata`, `repositories`, and
     `workspace_folders` from `incoming` AND explicitly delete `projection`,
     `description_truncated`, and `descriptionTruncated` from the merged entity.

## Shared store reconciliation and 3-state provenance

`apps/web/lib/state/slices/task-overview-merge.ts` (`mergeTaskOverviewPatch`,
reused by `kanban-slice.ts`, `sidebar-task-page-cache.ts`, and WS task handlers)
reconciles `projection: "full" | "summary" | "partial"` (`full > summary >
partial`):

1. **Stale rejection (`incoming.updatedAt < current.updatedAt`):**
   `isStaleTaskOverviewPatch` rejects overwriting with older timestamps (e.g., a
   deferred v1 `GET /api/v1/tasks/:id` arriving after a v2 summary or live
   event).
2. **Partial WS patch on existing row (`patch.projection === "partial"` or
   omitted on a partial lifecycle event):**
   - Preserves `current.projection` when timestamps match (or downgrades to
     `"partial"` if a partial lifecycle event advances `updatedAt` without
     supplying canonical description/metadata), never promoting to `"full"`.
   - When no existing row exists, the event-only stub stores
     `projection: "partial"`.
3. **Same-version merge (`incoming.updatedAt === current.updatedAt`):**
   - `current: "full"` + `patch: "summary"` → retain canonical `description`,
     `descriptionTruncated: false`, `metadata`, canonical `repositories`, and
     `projection: "full"` while merging fresher live/derived fields
     (`statusSummary`, `state`, `workflowStepId`, `position`,
     `foregroundActivity`, `parkedOnBackgroundWork`, pending actions,
     dependencies, runner mutability).
   - `current: "partial"` + `patch: "summary"` → **promote** to `summary`
     (applying description preview, metadata, repositories,
     `projection: "summary"`, `descriptionTruncated`).
   - `current: "partial" | "summary"` + `patch: "full"` → **promote** to `full`
     (replacing canonical fields, setting `projection: "full"`, and clearing
     `descriptionTruncated: false`).
4. **Newer version replacement (`incoming.updatedAt > current.updatedAt`):**
   Accept the incoming patch's provenance and fields (so a v2 summary replaces a
   v1 canonical row and triggers fresh canonical hydration on next edit/preview).

## Control flow

```text
Board / Sidebar / Task List / App-State load (new client)
  -> GET /api/v1/workflows/:id/snapshot?view=summary
     GET /api/v1/workspaces/:id/tasks?view=summary
     POST /api/v1/workspaces/:id/sidebar/query?view=summary   (unchanged JSON body)
     GET /api/v1/app-state?path=...&view=summary
  -> buildTaskDTOsWithSessionInfo -> ProjectTaskListSummaries (projection="summary")
  -> gzip middleware compresses JSON on audited /api/v1/ routes (app-state no-transform)
  -> taskOverview.mergeTaskOverviewPatch reconciles 3-state provenance

HTML boot delivery (embedded / KANDEV_WEB_DIST_DIR / Vite dev)
  -> Inspect index.html for <meta name="kandev-boot-capabilities" content="task-summary-v1" />
  -> Present: bootPayload(..., {TaskSummary: true}) with active-task exception + mergeBootEntity precedence
  -> Absent (older disk/Vite bundle): bootPayload(..., {TaskSummary: false}) -> full canonical rows

User clicks Edit Task (from any surface)
  -> If editingTask.projection === "full": edit immediately
  -> If editingTask.projection !== "full" ("summary" or "partial"):
       Footer buttons (Update, Start split + alt, Default), keyboard/composer, and submit handlers blocked; dialog stays open
       fetchTask(id) scoped by (taskId, workspaceId, workspaceContextGeneration)
       -> retainTaskOverviews -> verify reconciled store row is projection==="full" at latest version
       -> if overtaken by newer summary: keep gate closed and re-read (bounded) or show Retry
       -> when accepted canonical row resolves: populate editor -> enable submit
       -> PATCH /api/v1/tasks/:id omits description when untouched
```

## Failure and recovery

- **Edit hydration failure or overtaken version:** `TaskCreateDialog` stays
  open, displays a localized inline error banner with a Retry button (after
  bounded auto-retry if overtaken by a newer summary), and keeps all rendered
  footer controls, shortcuts, and submit entry points disabled/blocked.
- **Preview hydration failure:** Non-canonical preview controls remain usable;
  canonical-dependent controls surface a non-blocking retryable error state.
- **Workspace/task switch during hydration:** In-flight `AbortController` is
  aborted and late responses with mismatched `taskId` or
  `workspaceContextGeneration` are discarded.

## Persistence

None. No database tables, columns, or migrations are added or modified.

## Security

- `ListTaskMetadata` runs strictly on top of `PublicTaskMetadata` and enforces
  per-key type/size bounds, so it can only narrow exposed metadata.
- `GET /api/v1/tasks/:id` retains its existing workspace and tenant
  authorization checks.

## Observability

- `httpmw.RequestLogger` records wire bytes across summary and canonical reads.
- Real-handler 400-task HTTP regression tests compare old full identity, new
  summary identity, and new summary gzip wire sizes on the same dataset.

## Related decisions

- [ADR-2026-12-09-bounded-task-list-projections](../../../decisions/2026-12-09-bounded-task-list-projections.md)
