# ADR-2026-12-09-bounded-task-list-projections: Bounded Task List Projections and Gzip Transport

**Status:** accepted
**Date:** 2026-12-09
**Area:** backend, frontend, protocol

## Context

On self-hosted instances with several hundred live tasks (see [#5798](https://github.com/kdlbs/kandev/issues/5798)),
board snapshots, task lists, sidebar queries, and SSR boot payloads transfer
multi-megabyte uncompressed JSON payloads (reported at ~37 KB per task and
17.5 MB for 396 live tasks; the issue reports aggregate size without a per-field
breakdown from that instance). Two compounding causes drive this size in code:

1. The backend Gin router (`apps/backend/internal/backendapp/main.go`) registers
   no HTTP response compression middleware.
2. Every list, snapshot, sidebar, and boot read path serializes full `TaskDTO`
   records, including unbounded `description` text, the nearly unfiltered
   `PublicTaskMetadata` map, and per-repository `metadata` blobs that board,
   sidebar, and task-list views never render in full.

## Decision

1. **Audited HTTP gzip middleware:** Add streaming-safe `compress/gzip`
   middleware in `apps/backend/internal/common/httpmw` and scope it explicitly
   to audited finite HTTP surfaces: `/api/v1/` JSON endpoints and production
   static text assets served by `webapp.Handler.serveAsset`. Explicitly bypass
   token-bearing boot responses (`GET /api/v1/app-state` and SPA HTML shells,
   which embed the replayable `InterimSettingsInterlockToken` alongside
   reflected route path data, marked `Cache-Control: no-store, no-transform`),
   Vite's `NoRoute` dev reverse proxy, WebSockets, SSE, NDJSON streams,
   reverse-proxy routes, MCP transports, range requests, and pre-encoded
   responses.
2. **Query-parameter opt-in (`?view=summary`) across all HTTP multi-task and
   boot boundaries:**
   - Multi-task HTTP endpoints (`GET /api/v1/workflows/:id/snapshot`,
     `GET /api/v1/workspaces/:id/snapshot`, `GET /api/v1/workflows/:id/tasks`,
     `GET /api/v1/workspaces/:id/tasks`, and
     `POST /api/v1/workspaces/:id/sidebar/query`) apply
     `dto.ProjectTaskListSummary` only when `?view=summary` is present on the
     URL. Keeping the `POST /api/v1/workspaces/:id/sidebar/query` JSON body
     unchanged preserves compatibility with older backends that enforce
     `decoder.DisallowUnknownFields()`, and keeping un-opted defaults full
     protects already-open older browser tabs and external API scripts.
   - Boot delivery enforces explicit capability coupling at every entry point:
     `GET /api/v1/app-state` requires `?view=summary` (leaving unnegotiated
     older callers full), and HTML shell delivery (`webapp.Handler` and
     `webapp.DevHandler`, including `KANDEV_WEB_DIST_DIR` and Vite builds)
     emits summary boot lists only when the served `index.html` declares the
     capability marker (`<meta name="kandev-boot-capabilities"
     content="task-summary-v1" />`).
3. **Bounded summary shape and 3-state provenance (`full` / `summary` / `partial`):**
   Summary rows stamp `projection: "summary"`, cap `description` to 512 Unicode
   runes (stamping `description_truncated: true` when shortened), restrict
   `metadata` to a strictly typed, size-bounded allowlist (with a fixed-length
   digest for `initial_session_runtime_config`), and omit
   `repositories[].metadata` and `repositories[].checkout_options`. Frontend
   state distinguishes `full` (stamped only at known complete read boundaries),
   `summary`, and `partial` (event-only WebSocket stubs and partial lifecycle
   updates), treating anything other than `full` as unconfirmed for canonical
   editing.
4. **Canonical single-task hydration, accepted-version gating, and shared store
   reconciliation:** Keep `GET /api/v1/tasks/:id`,
   `GET /api/v1/workspaces/:id/tasks/by-external-id`, task-detail boot
   `selectedTask`, WebSocket `task.get`, and external agent routes full and
   untruncated. Reconcile provenance at the shared `taskOverview` store
   boundary (`task-overview-merge.ts`) and in `mergeBootEntity`
   (`internal/webapp/payload.go`) with explicit full-record precedence. Tie
   editor/preview readiness to an accepted canonical record matching the latest
   known task version, wire that readiness to every rendered footer button,
   keyboard shortcut, and edit submit entry point (keeping the dialog open and
   mutation-free until ready), and omit untouched descriptions from
   `PATCH /api/v1/tasks/:id`.
5. **Deterministic preview-only client-side board search:** Client-side board
   quick-filtering matches against the same 512-rune description prefix before
   and after hydration so results never change arbitrarily after opening a task;
   full-description search remains owned by server-side workspace search.

## Consequences

- Mixed-version operation works cleanly in both directions: older browser tabs
  and older disk/Vite bundles receive full records, and a new client sending
  `?view=summary` to an older backend still succeeds without `400` errors on
  `POST /api/v1/workspaces/:id/sidebar/query`.
- Partial WebSocket lifecycle events cannot suppress subsequent same-version
  summaries or cause the edit dialog to skip canonical hydration.
- Token-bearing boot shells and `/api/v1/app-state` avoid BREACH compression
  oracle risk while still shrinking substantially through the bounded task
  summary projection.
- Every list-surface metadata key has an explicit type and byte bound; new list
  consumers must extend `models.ListTaskMetadata` intentionally.

## Alternatives considered

- **Adding `"view": "summary"` to the sidebar POST JSON body:** Breaks
  rollback / mixed-version compatibility because older backends decode
  `SidebarTaskViewQuery` with `decoder.DisallowUnknownFields()` and return `400`.
- **Unconditional summary emission in the shared boot builder:** Exposes
  truncated descriptions to older `KANDEV_WEB_DIST_DIR`, Vite, or unnegotiated
  `/api/v1/app-state` clients.
- **2-state provenance (defaulting omitted `projection` to `"full"`):** Causes
  protected/partial WebSocket lifecycle events to masquerade as canonical full
  records and suppress summaries or bypass edit hydration.
- **Global compression across all `NoRoute` and boot HTML responses:** Exposes
  `InterimSettingsInterlockToken` alongside reflected route paths to
  compression side channels and wraps Vite's dev reverse proxy.
- **Adding a third-party Brotli dependency:** Adds dependency surface for modest
  incremental gain over stdlib `compress/gzip` on already-slimmed JSON.

## References

- [GitHub issue #5798](https://github.com/kdlbs/kandev/issues/5798)
- [HTTP Response Compression design](../specs/platform/system-design/http-response-compression.md)
- [Bounded Task List Payloads design](../specs/tasks/system-design/bounded-task-list-payloads.md)
