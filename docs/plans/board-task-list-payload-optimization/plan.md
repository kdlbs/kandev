---
created: 2026-12-09
status: completed
requirements:
  - REQ-PLATFORM-HTTP-RESPONSE-COMPRESSION-001
  - REQ-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001
system_design:
  - ../../specs/platform/system-design/http-response-compression.md
  - ../../specs/tasks/system-design/bounded-task-list-payloads.md
legacy_specs: []
---

# Implementation Plan: Board and Task List Payload Optimization (#5798)

## Overview

Resolve [GitHub issue #5798](https://github.com/kdlbs/kandev/issues/5798), where
large self-hosted boards (~400 live tasks) transfer multi-megabyte uncompressed
payloads (reported at ~37 KB/task and 17.5 MB uncompressed for 396 live tasks;
the issue reports aggregate size without a per-field breakdown from that
instance) and stall page load times across Board, Sidebar, and Task List views.

### Confirmed root causes

1. **No HTTP response compression:** `apps/backend/internal/backendapp/main.go`
   constructs the Gin router (`gin.New()`) without response-compression
   middleware. JSON API responses and embedded static text assets are sent
   uncompressed with no `Content-Encoding`.
2. **Unbounded task payloads on multi-task endpoints:** Every board snapshot
   (`GET /api/v1/workflows/:id/snapshot`, `GET /api/v1/workspaces/:id/snapshot`),
   HTTP task list (`GET /api/v1/workflows/:id/tasks`,
   `GET /api/v1/workspaces/:id/tasks`), sidebar query
   (`POST /api/v1/workspaces/:id/sidebar/query`), and boot multi-task
   serializer (`boot_state.go`, `boot_state_routes.go`,
   `boot_state_task_detail.go`) emits full `dto.TaskDTO` records carrying
   unbounded `description` strings, nearly unfiltered `PublicTaskMetadata` maps,
   and `repositories[].metadata` blobs that list surfaces do not render.

### Delivery order (mixed-version & rolling-upgrade safe)

1. **Task 01 (Wave 1):** Add audited, streaming-safe stdlib `compress/gzip`
   middleware scoped to `/api/v1/` and production static assets
   (`webapp.Handler.serveAsset`), explicitly bypassing token-bearing boot
   responses (`GET /api/v1/app-state` and SPA HTML shells via `Cache-Control:
   no-store, no-transform`), Vite `NoRoute` proxying, WebSockets, SSE, NDJSON
   streams, and binary routes.
2. **Task 02 (Wave 2):** Add strictly typed/bounded `models.ListTaskMetadata`,
   `dto.ProjectTaskListSummary` (`projection: "summary"`, 512-rune description
   cap with `description_truncated`), uniform `?view=summary` query-parameter
   opt-in on all HTTP snapshot, list, `POST /api/v1/workspaces/:id/sidebar/query`
   (keeping the JSON body untouched so `DisallowUnknownFields()` stays
   mixed-version safe), and `GET /api/v1/app-state` routes, explicit
   `BootPayloadOptions{TaskSummary}` gated on the served `index.html`'s
   `task-summary-v1` capability marker (so older `KANDEV_WEB_DIST_DIR` / Vite
   bundles stay full), and `mergeBootEntity` full-record precedence in
   `internal/webapp/payload.go`.
3. **Task 03 (Wave 3):** Reconcile 3-state provenance (`full` / `summary` /
   `partial`) at the shared `taskOverview` store boundary
   (`task-overview-merge.ts`, `kanban-slice.ts`, `sidebar-task-page-cache.ts`,
   and WS task handlers), propagate `projection` / `descriptionTruncated`
   through every card mapper and edit-target builder (including
   `KanbanBoardDialogs` and `use-kanban-data.ts`), tie editor/preview readiness
   to an accepted current-version canonical record, wire that readiness into
   every rendered footer button (`UpdateButton`, `StartTaskSplitButton` primary
   + alt, `DefaultSubmitButton`), keyboard/composer submit, and edit submit
   handler (keeping the dialog open and mutation-free until ready, omitting
   untouched `description` on `PATCH`), add the `task-summary-v1` capability
   meta tag to `apps/web/index.html` and `?view=summary` to web API +
   `loadBootPayload` callers, keep board search deterministically preview-only,
   preserve move-preview invalidation via `initial_session_runtime_config_digest`,
   and verify separate desktop (`chromium`) + phone (`mobile-chrome`) E2E suites.

## Scope

### In scope

- Audited stdlib `compress/gzip` middleware in
  `apps/backend/internal/common/httpmw/gzip.go` scoped to `/api/v1/` and
  production static text assets in `webapp.Handler.serveAsset`.
- Explicit `Cache-Control: no-store, no-transform` on token-bearing boot
  responses (`GET /api/v1/app-state` and SPA HTML shells), Vite dev `NoRoute`
  bypass, RFC 9110 `Vary: Accept-Encoding` on compressed, identity, and
  conditional `304 Not Modified` (`WriteHeaderNow()`) responses, sniffed
  `Content-Type` commitment before `Content-Encoding`, and pre/post-commitment
  panic handling.
- Uniform `?view=summary` query-parameter opt-in (`projection: "summary"`,
  `MaxListDescriptionRunes = 512`, `description_truncated`, strictly typed and
  size-bounded `models.ListTaskMetadata` with
  `initial_session_runtime_config_digest`, stripped repository metadata) on
  multi-task HTTP routes (`GET /workflows/:id/snapshot`,
  `GET /workspaces/:id/snapshot`, `GET /workflows/:id/tasks`,
  `GET /workspaces/:id/tasks`, `POST /workspaces/:id/sidebar/query`,
  `GET /api/v1/app-state`) and capability-gated HTML boot delivery
  (`<meta name="kandev-boot-capabilities" content="task-summary-v1" />`).
- Boot entity graph full-record precedence in `internal/webapp/payload.go` and
  active-task exception in `boot_state_task_detail.go`.
- Shared `taskOverview` 3-state provenance reconciliation (`full` / `summary` /
  `partial`), accepted-version canonical hydration in `TaskCreateDialog`
  (`mode="edit"`) and `TaskPreviewPanel`, full footer/shortcut/submit/no-close
  gating, untouched-description omission on `PATCH`, deterministic 512-rune
  board quick-search, and separate desktop (`chromium`) + phone
  (`mobile-chrome`) Playwright E2E specs.

### Out of scope

- Brotli (`br`) or Zstandard (`zstd`) HTTP compression.
- Compressing token-bearing SPA HTML shells or `GET /api/v1/app-state`.
- Changing the `POST /api/v1/workspaces/:id/sidebar/query` JSON request schema.
- WebSocket `task.list` / MCP `list_tasks_kandev` response shape changes.
- External Agent OpenAPI v1 contract changes (`internal/externalagent/apiv1`).
- New pagination parameters or separate `/summary` REST routes.

## Technical approach

### 1. Audited HTTP gzip middleware (`apps/backend/internal/common/httpmw/gzip.go`)

- Scoped strictly to `/api/v1/` on the Gin router (after `corsMiddleware()`,
  inside `RequestLogger`, `OtelTracing`, `gin.Recovery()`) plus production
  static text assets inside `webapp.Handler.serveAsset`. Neither `NoRoute` Vite
  proxying nor token-bearing boot shells (`RenderShell` / `RenderShellHTML` /
  `GET /api/v1/app-state`, all stamped `Cache-Control: no-store, no-transform`)
  are compressed.
- Wraps non-bypassed requests even when `Accept-Encoding` omits `gzip`, `HEAD`,
  or `If-None-Match` is present so `Vary: Accept-Encoding` is emitted on
  compressed, identity, and `304 Not Modified` (`WriteHeaderNow()`) variants
  while preserving `Vary: Origin`.
- Commits any sniffed `Content-Type` before setting `Content-Encoding: gzip`,
  weakens strong `ETag` (`"..."` -> `W/"..."`), deletes stale `Content-Length`,
  bypasses on early `Flush()` before 1,024 bytes, and handles panics cleanly
  both before commitment (uncompressed 500 via `gin.Recovery()`) and after
  commitment (pool reset to `io.Discard` without forged valid gzip trailer).

### 2. Opt-in backend task summary projection & capability-gated boot delivery

- `models.ListTaskMetadata` validates types, sub-keys, and strict byte limits
  for every retained key (strings `<= 256`B, `issue_url <= 2048`B,
  `workspace.{mode,orphaned}`, `workflow_initial_session.{session_id,agent_profile_id}`,
  `workflow_session_route.{operation_id,destination_step_id,entry_identity,destination_session_id,phase}`,
  and server-computed 64-byte SHA-256 `initial_session_runtime_config_digest`).
- `dto.ProjectTaskListSummary` stamps `Projection: "summary"`, caps
  `Description` at 512 runes with `DescriptionTruncated: true` when shortened,
  applies `ListTaskMetadata`, and clears `repositories[].metadata` and
  `checkout_options`.
- Multi-task HTTP routes and `GET /api/v1/app-state` apply
  `ProjectTaskListSummaries` only when `?view=summary` is requested (invalid
  explicit `view` returns `400`; omitted or `full` returns canonical `TaskDTO`).
  `POST /api/v1/workspaces/:id/sidebar/query` uses `?view=summary` on the URL
  and leaves `models.SidebarTaskViewQuery` unchanged so mixed-version calls to
  an older backend never fail `decoder.DisallowUnknownFields()`.
- HTML shell handlers (`webapp.Handler` and `webapp.DevHandler`) inspect the
  served `index.html` bytes for `task-summary-v1` and pass explicit
  `BootPayloadOptions{TaskSummary}` into `bootPayload`. Older
  `KANDEV_WEB_DIST_DIR` or Vite bundles without that marker receive full boot
  records; `boot_state_task_detail.go` keeps the active `/t/:id` task full, and
  `mergeBootEntity` in `internal/webapp/payload.go` enforces canonical-over-summary
  precedence while deleting stale summary flags.

### 3. Shared store 3-state provenance, accepted-version hydration, and cutover

- `task-overview-merge.ts` (`mergeTaskOverviewPatch`, reused by `kanban-slice.ts`,
  `sidebar-task-page-cache.ts`, and WS task handlers) reconciles 3-state
  provenance (`full > summary > partial`): complete read boundaries stamp
  `"full"`, summary reads stamp `"summary"`, and partial WS lifecycle events
  preserve existing provenance only on same-version patches, downgrade an
  existing `"full"` or `"summary"` row to `"partial"` when advancing
  `updatedAt` without canonical fields, or create `"partial"` stubs that
  same-version summaries can promote.
- All card mappers and edit-target builders (including `use-kanban-data.ts:66`
  and `KanbanBoardDialogs` in `kanban-board.tsx:555`) propagate `projection` and
  `descriptionTruncated`.
- `TaskCreateDialog` (`mode="edit"`) hydrates via `fetchTask(id)` whenever
  `editingTask.projection !== "full"`, verifying after `retainTaskOverviews`
  that the reconciled `taskOverview.byId[id]` row is actually `projection ===
  "full"` at the latest known version (re-reading up to 2 times or showing Retry
  if overtaken by a newer summary). `editCanonicalReady` disables every rendered
  footer button (`UpdateButton`, `StartTaskSplitButton` primary + alt,
  `DefaultSubmitButton`), keyboard/composer submit, and all edit submit entry
  points (`handleUpdateWithoutAgent`, `handleSubmit`, `handleCreateWithPlanMode`,
  `performTaskUpdate` before `issueRunnerSwitchIfChanged`), keeping the dialog
  open when blocked and omitting untouched `description` on `PATCH`.
- Board quick-search (`task-projections.ts`, `use-kanban-data.ts`) matches
  against the 512-rune preview slice deterministically before and after
  hydration; `use-workflow-move-preview-revision.ts` tracks
  `initial_session_runtime_config_digest`.
- Task 03 adds `<meta name="kandev-boot-capabilities" content="task-summary-v1" />`
  to `apps/web/index.html` and `?view=summary` to web list/snapshot/sidebar and
  `loadBootPayload` callers.

### 400-task measurement caveat and fixture

Issue #5798 reports aggregate measurements (~37 KB/task, 17.5 MB at 396 live
tasks) without a per-field breakdown from the reporter's instance. The automated
regression gate in Task 02 uses one explicit synthetic 400-task fixture (each
task with a 30 KB description, heavy non-list metadata, repository metadata, and
bounded status summary) measured through the real HTTP
`GET /api/v1/workflows/:id/snapshot` handler across three identical-data runs:
1. Full identity (`GET /snapshot`, no gzip)
2. Summary identity (`GET /snapshot?view=summary`, no gzip) -> >= 80% smaller
3. Summary gzip (`GET /snapshot?view=summary`, `Accept-Encoding: gzip`) -> >= 95% smaller

## ASCII UI preview

**UI-01: Task edit dialog canonical hydration (Desktop modal & Phone full-height dialog)**

Entry point: **Edit Task** opened from Kanban card menu (`KanbanBoardDialogs`),
`TaskPreviewPanel`, desktop sidebar context menu, mobile task-switcher drawer
(drawer closes before the full-height dialog opens), or fork-review start when
`editingTask.projection !== "full"`. Fixed header and footer stay pinned while
the form body scrolls.

```text
Desktop - Loading canonical task (Update/Start/Plan/Save/Composer all disabled)
+-------------------------------------------------------------------+
| Edit task                                                     [X] |
+-------------------------------------------------------------------+
| Title                                                             |
| [ Fix board payload size                                        ] |
|                                                                   |
| Description                                                       |
| +---------------------------------------------------------------+ |
| | (spinner) Loading full task details...                        | |
| +---------------------------------------------------------------+ |
+-------------------------------------------------------------------+
|                                         [ Cancel ]  [ Save (dis) ]|
+-------------------------------------------------------------------+

Desktop - Hydration error (dialog stays open, all edit mutations blocked)
+-------------------------------------------------------------------+
| Edit task                                                     [X] |
+-------------------------------------------------------------------+
| Title                                                             |
| [ Fix board payload size                                        ] |
|                                                                   |
| Description                                                       |
| +---------------------------------------------------------------+ |
| | ! Couldn't load full task details.                   [Retry]  | |
| +---------------------------------------------------------------+ |
+-------------------------------------------------------------------+
|                                         [ Cancel ]  [ Save (dis) ]|
+-------------------------------------------------------------------+

Phone - Full-height dialog (w-full h-full rounded-none, 44px touch targets)
  (1) Hydration error                     (2) After tapping [Retry] (resolved)
+----------------------------------+    +----------------------------------+
| Edit task                    [X] |    | Edit task                    [X] |
+----------------------------------+    +----------------------------------+
| Title                            |    | Title                            |
| [ Fix board payload size       ] |    | [ Fix board payload size       ] |
|                                  |    |                                  |
| Description                      |    | Description                      |
| +------------------------------+ |    | +------------------------------+ |
| | ! Couldn't load full task    | |    | | Full untruncated description | |
| |   details.                   | |    | | text loaded from canonical   | |
| | [          Retry           ] | |    | | GET /api/v1/tasks/:id...     | |
| +------------------------------+ |    | +------------------------------+ |
|                                  |    |                                  |
| (scrolling full-height body)     |    | (scrolling full-height body)     |
+----------------------------------+    +----------------------------------+
| [ Cancel ]      [ Save (dis) ]   |    | [ Cancel ]            [ Save ]   |
+----------------------------------+    +----------------------------------+
```

- **Structural requirements:**
  - Triggered whenever `editingTask.projection !== "full"` (`summary` with long
    or short description, or `partial` WS stub); skipped when confirmed `"full"`.
  - While loading, overtaken by a newer summary, or in error state, every
    rendered edit button (`UpdateButton`, `StartTaskSplitButton` primary + alt,
    `DefaultSubmitButton`), keyboard/composer submit, and submit handler MUST
    remain disabled/blocked and keep the dialog open.
  - Phone renders inside the existing full-height `TaskCreateDialog`
    (`w-full h-full rounded-none`) reached after the task-switcher drawer
    dismisses, with a full-width >= 44 px touch-sized Retry button; tapping
    Retry re-runs `fetchTask`, verifies accepted canonical readiness, replaces
    the error banner with the canonical editable description, and re-enables
    Save.
  - All copy uses localized i18next keys across all locales (no em dashes).
- **Illustrative details:** Example title/description copy and ASCII borders.
- **Covers:** `AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.4`.

## Tests

- **`AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.1` – `.5`:**
  - `apps/backend/internal/common/httpmw/gzip_test.go`:
    `TestGzipCompressesEligibleJSONAboveThreshold`,
    `TestGzipCommitsSniffedContentTypeBeforeEncoding`,
    `TestGzipEmitsVaryOnIdentityCompressedHeadAnd304WriteHeaderNow`,
    `TestGzipSkipsSmallResponsesAndDisallowedAcceptEncoding`,
    `TestGzipPreservesVaryOriginAndWeakensETag`,
    `TestGzipBypassesStreamingSSEWebSocketAndProxyRoutes`,
    `TestGzipFlushesUncompressedBeforeThreshold`,
    `TestGzipSkipsRangeNoTransformAndPreEncoded`,
    `TestGzipPanicBeforeCommitmentReturnsClean500`,
    `TestGzipPanicAfterCommitmentResetsPoolWithoutValidTrailer`
  - `apps/backend/internal/backendapp/gzip_routes_test.go`:
    `TestBackendGzipAuditedScopeAndExclusions`
- **`AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.1`, `.3`, `.6`:**
  - `apps/backend/internal/task/models/public_metadata_test.go`:
    `TestListTaskMetadataAllowlistBoundsAndMalformedValues`
  - `apps/backend/internal/task/dto/task_list_projection_test.go`:
    `TestProjectTaskListSummary`
  - `apps/backend/internal/task/handlers/task_list_projection_test.go`:
    `TestTaskListSummaryProjectionOptInMixedVersionAndInvalidView` (covers
    `POST /api/v1/workspaces/:id/sidebar/query?view=summary` with unchanged
    JSON body, new-client/old-server compatibility, old-client/new-server full
    default, invalid `view=400`),
    `TestTaskListSummaryProjection400TaskRealHandlerReduction`
  - `apps/backend/internal/webapp/payload_test.go`:
    `TestMergeBootEntityFullRecordPrecedence`,
    `TestHTMLSupportsTaskSummaryCapability`
  - `apps/backend/internal/backendapp/boot_state_task_summary_test.go`:
    `TestBootStateTaskSummarySerializedRoundTripWithActiveTaskInSidebar`,
    `TestBootStateTaskSummaryCompatibilityUnnegotiatedAppStateAndLegacyHTML`
- **`AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.2`, `.4`, `.5`:**
  - `apps/web/lib/state/slices/task-overview-merge.test.ts`: same-version
    sidebar/snapshot refresh retains canonical fields; newer live change during
    in-flight deferred `GET /api/v1/tasks/:id` is not overwritten; partial WS
    lifecycle event preceding a same-version summary promotes to summary without
    skipping hydration or suppressing summary fields; `full` v1 → `partial` v2 →
    `summary` v2 downgrades to `partial` on the newer partial event, accepts the
    v2 summary fields, and keeps canonical edit/preview actions waiting for a
    full v2 read; short-description summary triggers canonical promotion
  - `apps/web/lib/kanban/map-task.test.ts` & `apps/web/lib/kanban/task-projections.test.ts`:
    3-state provenance mapping, suffix-only search term consistency before/after
    hydration
  - `apps/web/hooks/domains/kanban/use-workflow-move-preview-revision.test.ts`:
    runtime-seed digest change invalidates revision on summary reads
  - `apps/web/components/task-create-dialog-edit-hydration.test.tsx`: blocked
    pre-hydration submission across `UpdateButton`, `StartTaskSplitButton`
    (primary + alt), `DefaultSubmitButton`, keyboard/composer submit, and
    `handleUpdateWithoutAgent` (asserting dialog stays open and neither
    `switchTaskRunner` nor `updateTask` runs); deferred v1 `GET` overtaken by
    v2 summary keeps editor open and blocked until v2 canonical data resolves;
    lossless title-only edit omitting untouched `description` on unstarted
    long-description task; short-description summary row missing canonical
    metadata/repo options; error/retry flow
  - `apps/web/components/task-preview-panel-hydration.test.tsx`: accepted-version
    scoped background hydration, non-canonical actions stay usable, stale/overtaken
    handling, retryable failure behavior

## E2E tests

- **Desktop spec (`chromium`):**
  `apps/web/e2e/tests/task/board-summary-edit-hydration.spec.ts`
- **Phone spec (`mobile-chrome`):**
  `apps/web/e2e/tests/task/mobile-board-summary-edit-hydration.spec.ts`
- **Shared scenario helper:**
  `apps/web/e2e/tests/task/board-summary-edit-hydration-helpers.ts`
- **Covers:** `AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.1`, `.2`,
  `AC-TASKS-BOUNDED-TASK-LIST-PAYLOADS-001.1`, `.2`, `.4`, `.5`
- **Flows:**
  1. Seed an unstarted task with a >2 KB multi-paragraph description; load `/`
     and verify the capability-negotiated boot-hydrated board renders the
     bounded summary (`projection: "summary"`, `descriptionTruncated: true`,
     `<= 512` runes).
  2. Explicitly trigger a wire `GET /api/v1/workflows/:id/snapshot?view=summary`
     request (since boot-hydrated `useWorkflowSnapshot` skips its first fetch)
     and verify `Content-Encoding: gzip`, `Vary` containing `Accept-Encoding`,
     `projection: "summary"`, and `description_truncated: true`.
  3. Open Edit Task from the board (desktop) and from the task-switcher drawer
     -> full-height edit dialog (phone), verify pre-hydration submission is
     blocked while loading without closing the dialog, verify Retry recovers
     after an injected hydration failure (desktop & phone), perform a title-only
     edit on the unstarted task, and assert via `GET /api/v1/tasks/:id` that the
     full >2 KB description is preserved verbatim.
  4. Open `/t/:id` and verify the active task renders canonically without
     truncation even when also present in the sidebar page.

## Work orders

- [x] [Task 01: Add audited HTTP gzip response compression middleware](task-01-http-gzip-middleware.md)
- [x] [Task 02: Add opt-in backend task summary projection and boot delivery coupling](task-02-backend-task-summary-projection.md)
- [x] [Task 03: Reconcile 3-state provenance, hydrate canonical edits/previews, and enable web cutover](task-03-frontend-summary-hydration.md)

## Verification results

Implemented on `feature/fix-github-issue-579-f2b`.

- `go build ./...` in `apps/backend` passed.
- `go test ./internal/common/httpmw ./internal/task/models ./internal/task/dto ./internal/task/handlers ./internal/webapp ./internal/backendapp` passed, including the 400-task real-handler reduction gate.
- `pnpm --filter @kandev/web run build`, `typecheck`, `lint`, and `i18n:check` passed.
- A broad Vitest run over the affected kanban, sidebar, SSR, WebSocket, state, hydration, and dialog domains passed (368 files, 3,886 tests), including the reviewer-targeted hydration and provenance suites.
- Added the planned component hydration tests plus the shared desktop/mobile Playwright scenarios; the Playwright suites were not executed in this environment.

## Risks

- **Streaming regression risk:** Streaming endpoints under `/api/v1/` (Docker
  build NDJSON, plugin SSE) could stall if buffered. Mitigated by content-type/
  header exclusions and immediate passthrough on early `Flush()`.
- **Mixed-version & disk/Vite bundle compatibility:** Mitigated by keeping
  `POST /api/v1/workspaces/:id/sidebar/query` JSON body untouched (using
  `?view=summary` on URL), keeping un-opted HTTP and `/api/v1/app-state` calls
  full, and emitting HTML boot summaries only when the served `index.html`
  declares `task-summary-v1`.
- **Stale/overtaken canonical fetch & partial WS events:** Mitigated by 3-state
  provenance (`full`/`summary`/`partial`) in `task-overview-merge.ts`, checking
  that the reconciled `taskOverview.byId[id]` row is actually `full` at the
  latest version before unlocking edit/preview readiness, and gating every
  rendered footer button and submit entry point before any `finally` close.
