---
status: current
system: ui
requirements:
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-001
  - REQ-UI-APPLICATION-RECOVERY-NOTICES-002
  - REQ-UI-WS-CONNECTIVITY-WARNING-001
created: 2026-12-29
updated: 2026-12-29
owners:
  - kandev
---

# Application Recovery Notices System Design

## Purpose and boundaries

One region in `AppStatusSurfaceProvider` replaces the independent alert boxes.
Existing stores and hooks keep detection, permissions, and actions.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-UI-APPLICATION-RECOVERY-NOTICES-001` | [Notice region](#notice-region), [Notice sources](#notice-sources) |
| `REQ-UI-WS-CONNECTIVITY-WARNING-001` | [Notice sources](#notice-sources) |
| `REQ-UI-APPLICATION-RECOVERY-NOTICES-002` | [Full-page failures](#full-page-failures), [Offline page](#offline-page) |

## Notice region

`AppNoticeBar` is a presentational component with a tone (`info`, `warning`,
`error`, `neutral`), icon, title, body, and actions. It uses the existing
`--primary`, `--warning`, `--destructive`, and `--muted-foreground` tokens. It does
not extend the shared `Alert`, whose card layout and paragraph margins other
surfaces use.

`AppNoticeRegion` evaluates the sources in priority order and renders the first.
When others exist, a button with `aria-expanded` reveals them below. The region
owns no timers. The database maintenance source keeps its own
[close state](../../system-page/system-design/database-maintenance-progress.md#notice).
The error and restart notices use `role="alert"`. Connection, recovery, and
database maintenance notices use `role="status"`.

The region publishes its rendered height as `--app-notice-height`. The fixed
phone task header and the fixed preview panels start at that offset, so they do
not cover a notice or its actions. The value is `0px` when no notice shows.

`RestartProgressDialog` stays mounted by the runtime source, independent of which
notice is visible. A hidden source must not lose an active restart flow.

## Notice sources

| Source | Condition | Actions |
| --- | --- | --- |
| Agent runtime | `agentRuntime.status` is not `available` | Existing retry and restart, with existing permission checks |
| Backend restart | Coordinator requires a reload, with no owner or automatic reload | Reload |
| Connection | `connection.issueSeverity` is `lost` | None |
| Database maintenance | One notice for each operation with a long run that is running or waiting, and that the user has not closed. For administrators, also a shrink suggestion after a finished run | View progress or Shrink database, close |

The connection notice adds reconnecting text while `connection.status` is
`connecting` or `reconnecting`. The WebSocket client reports `error` after it
exhausts its attempts, so the notice does not claim that retries continue.
Existing connection indicators stay unchanged.

## Full-page failures

`ErrorRecoveryContent` serves the root boundary, the route boundary, and the boot
failure path in `src/main.tsx`. The root and boot paths stay dependency-minimal
and work without `StateProvider`.

The route fallback receives the caught error and component stack. **Copy error
details** uses `copyToClipboard()` with the error name, message, stack, component
stack, and URL path. It omits the query and fragment, which can contain tokens.

## Offline page

`public/offline.html` stays self-contained because the service worker serves it
without the application bundle. The Vite plugin keeps localizing it from
`common.json`.

A five-second timer requests `/ready` with `no-store`. It pauses while the page
is hidden, keeps one request in flight, and gives each request a timeout. An OK
response reloads the page. The service worker passes `/ready` through and never
caches it.

## Internationalization

All copy exists in every supported catalog, including generated pseudo and
Traditional Chinese catalogs.

## Related decisions

- [SPA failure containment and deployment recovery](../../../decisions/2026-07-27-spa-failure-containment-and-deployment-recovery.md)
