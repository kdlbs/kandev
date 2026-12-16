---
status: current
system: platform
updated: 2026-12-09
requirements:
  - REQ-PLATFORM-HTTP-RESPONSE-COMPRESSION-001
---

# HTTP Response Compression System Design

## Purpose and boundaries

The platform system owns cross-cutting HTTP transport middleware in
`apps/backend/internal/common/httpmw` and its scoped registration in
`apps/backend/internal/backendapp` and `apps/backend/internal/webapp`.

Task-payload slimming belongs to the
[bounded task list payloads design](../../tasks/system-design/bounded-task-list-payloads.md).
Reverse-proxy upstream rewriting in `internal/gateway/websocket`,
`internal/agentctl/server/api`, and `internal/webapp/dev_handler.go` remains
owned by those packages and is excluded from backend response compression.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-HTTP-RESPONSE-COMPRESSION-001` | [Audited compression scope](#audited-compression-scope), [Components and responsibilities](#components-and-responsibilities), [Control flow](#control-flow), [Failure and recovery](#failure-and-recovery), [Security](#security) |

## Audited compression scope

Compression is NOT mounted blindly across `NoRoute` or non-API transports.
Instead, it is scoped strictly to two audited finite HTTP surfaces:

1. **`/api/v1/` routes** (via a route-scoped middleware guard matching
   `strings.HasPrefix(c.Request.URL.Path, "/api/v1/")` on the Gin router, placed
   after `corsMiddleware()` and inside `RequestLogger`, `OtelTracing`, and
   `gin.Recovery()`):
   - Covers all JSON API handlers (board snapshots, task lists, sidebar queries,
     messages, plans, workflows, repositories, conditional `GET /api/v1/task-sessions/:id`).
   - **Owner-owned exclusions inside `/api/v1/`:**
     - `GET /api/v1/app-state` sets `Cache-Control: no-store, no-transform`
       (carries `InterimSettingsInterlockToken` alongside reflected `path` query
       input) so compression is bypassed at its owner.
     - Streaming/SSE/NDJSON/WS/binary routes under `/api/v1/` (plugin SSE
       `text/event-stream`, Docker build `application/x-ndjson`, terminal and
       login-pty WebSockets, attachment downloads, diagnostic ZIP bundles) are
       bypassed by transport/header/content-type/early-`Flush()` guards.
2. **Production embedded static assets (`webapp.Handler.serveAsset`):**
   - `webapp.Handler` wraps only its finite static asset file path
     (`serveAsset` for `.js`, `.css`, `.svg`, `.json`, `.webmanifest`, `.html`
     static files such as `offline.html`, never `RenderShell` SPA boot HTML)
     with the same shared gzip helper (`httpmw.ServeHTTPWithGzip` or
     `httpmw.NewGzipWriter`).
   - **Explicitly excluded at their owners:**
     - SPA HTML shell renders (`webapp.Handler.ServeHTTP` `RenderShell` and
       `webapp.DevHandler.ServeHTTP` `RenderShellHTML`): both embed
       `InterimSettingsInterlockToken` alongside the URL route path and set
       `Cache-Control: no-store, no-transform`.
     - `webapp.DevHandler` Vite `NoRoute` reverse proxy: never wrapped by gzip.
     - Non-`/api/v1/` transports (`/ws`, `/terminal/*`, `/lsp/*`, `/vscode/*`,
       `/port-proxy/*`, `/mcp`, `/mcp/*`, `/health`, `/ready`): never wrapped.

## Components and responsibilities

- **`apps/backend/internal/common/httpmw/gzip.go`:**
  - Exports `Gzip(opts ...GzipOption) gin.HandlerFunc` (with `WithPathPredicate`,
    `WithMinBytes`, `WithLevel`; defaults `minBytes = 1024`,
    `level = gzip.DefaultCompression`, pooled `*gzip.Writer` via `sync.Pool`).
  - Exports `ParseAcceptEncodingGzip(header string) bool` implementing RFC 9110
    token and `;q=` weight parsing (rejecting `q=0` / `q=0.000`).
  - Exports `AppendVary(header http.Header, token string)` merging
    `Accept-Encoding` case-insensitively without overwriting existing `Vary`
    tokens (such as `Origin` set by `corsMiddleware()`).
  - Wraps `gin.ResponseWriter` in `gzipResponseWriter` for all non-bypassed
    requests on audited paths — **including** requests whose `Accept-Encoding`
    omits `gzip`, `HEAD` requests, and conditional `If-None-Match` requests — so
    `Vary: Accept-Encoding` is emitted consistently on both compressed and
    identity representations and on `304 Not Modified` committed via
    `WriteHeaderNow()`.
- **`apps/backend/internal/backendapp/main.go` and `helpers.go`:**
  - Registers `httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath))`
    immediately after `corsMiddleware()`.
  - Updates `GET /api/v1/app-state` in `helpers.go` to set
    `Cache-Control: no-store, no-transform`.
- **`apps/backend/internal/webapp/handler.go` and `dev_handler.go`:**
  - Updates `RenderShell` / `RenderShellHTML` responses to set
    `Cache-Control: no-store, no-transform`.
  - Applies the shared gzip wrapper only inside `webapp.Handler.serveAsset` for
    compressible embedded static text assets (respecting `Range`, `HEAD`,
    `If-None-Match`, `304`, and `Vary: Accept-Encoding`).

## Data and contracts

### Pre-handler transport bypass rules (zero wrapping)

A request skips wrapping completely when any condition holds:

1. Path fails the audited scope predicate (e.g., outside `/api/v1/` on the Gin
   middleware, or matching `/ws`, `/terminal/`, `/lsp/`, `/vscode/`,
   `/port-proxy/`, `/mcp`).
2. `r.Header.Get("Upgrade") != ""` or `Connection` header tokens contain
   `upgrade` (case-insensitive).
3. `r.Header.Get("Range") != ""`.
4. `Accept` header tokens include `text/event-stream`.

Note: Requests omitting `Accept-Encoding: gzip`, `HEAD` requests, and
conditional `If-None-Match` requests still pass through `gzipResponseWriter`
with `clientAcceptsGzip = false` (or `method == HEAD`) so `Vary: Accept-Encoding`
is set consistently on negotiable identity and `304` responses without engaging
compression.

### Write-time and `WriteHeaderNow()` rules

`gzipResponseWriter` tracks three states: `modePending`, `modePassthrough`, and
`modeGzip`.

1. **Header commitment without body (`WriteHeader` + `WriteHeaderNow`, e.g.
   `304 Not Modified` in `writeConditionalTaskSessionResponse`):**
   - On `status == http.StatusNotModified` (304): if response headers have no
     `Content-Encoding` and no `Cache-Control: no-transform`, call
     `AppendVary(orig.Header(), "Accept-Encoding")`, switch to
     `modePassthrough`, and forward `WriteHeader(304)` / `WriteHeaderNow()`.
     (Per RFC 9110 §15.4.5, a 304 carries the same `Vary` header as the 200
     representation; `ifNoneMatch` in `task_http_handlers.go` already strips
     `W/` prefixes so weakened gzip ETags match 304 cleanly.)
   - On `status` in `1xx`, `204`, `206`, or `HEAD` with compressible media type:
     set `Vary: Accept-Encoding` when negotiable (`HEAD` with compressible type
     and no `no-transform`), switch to `modePassthrough`, and forward without
     compressing.
2. **Body writes (`Write` / `WriteString`) while in `modePending`:**
   - Check status (`1xx`, `204`, `206`, `304`), `Content-Encoding` already set,
     `Cache-Control` containing `no-transform`, and media type allowlist.
   - If `Content-Type` header is unset, sniff media type from the first buffered
     bytes via `http.DetectContentType` and **explicitly store
     `orig.Header().Set("Content-Type", sniffed)` before committing headers** so
     `net/http` never re-sniffs gzip bytes as `application/x-gzip`.
   - Allowed media types: `application/json`, `text/html`, `text/plain`,
     `text/css`, `text/javascript`, `application/javascript`, `image/svg+xml`,
     `application/xml`, plus `*+json` and `*+xml`.
   - Excluded media types (immediate `modePassthrough`): `text/event-stream`,
     `application/x-ndjson`, and all binary/pre-compressed media types.
   - If negotiable (allowed media type, no `no-transform`, no existing
     `Content-Encoding`), call `AppendVary(orig.Header(), "Accept-Encoding")`
     for **both** gzip and identity variants.
   - If `!clientAcceptsGzip` or `r.Method == http.MethodHead`: switch to
     `modePassthrough` immediately (zero buffering) and write directly to `orig`.
   - Otherwise buffer up to `minBytes` (1,024 bytes):
     - If `len(buf) + len(p) >= minBytes`: commit `modeGzip` — delete
       `Content-Length`, weaken strong `ETag` (`"..."` -> `W/"..."`), set
       `Content-Encoding: gzip`, write status to `orig`, borrow pooled
       `*gzip.Writer` reset to `orig`, write `buf` and `p`.
     - If `Flush()` is called before reaching `minBytes`: commit
       `modePassthrough`, write status and `buf` uncompressed to `orig`, and
       call `orig.Flush()`.
3. **Normal handler return (`completed = true`):**
   - `modePending` (`< minBytes` total body): write status (if recorded) and
     buffered bytes directly to `orig` uncompressed (small-response fast path).
   - `modeGzip`: `Close()` the `*gzip.Writer` (flushing the gzip trailer to
     `orig`), reset to `io.Discard`, and return to `sync.Pool`.
   - Restore `c.Writer = orig` so `RequestLogger` reads `orig.Size()` (exact
     wire bytes written).

### Writer interface preservation

`gzipResponseWriter` embeds `gin.ResponseWriter` and implements `Unwrap()
http.ResponseWriter`, `Hijack()`, `Flush()`, `WriteHeader(int)`,
`WriteHeaderNow()`, `Write([]byte)`, `WriteString(string)`, `Status()`,
`Size()`, and `Written()`.

## Control flow

```text
Request -> RequestLogger -> OtelTracing -> Recovery -> OriginPolicy -> CORS -> Gzip(/api/v1/*) -> Handler
```

## Failure and recovery

- **Panic before commitment (`modePending`, `orig` untouched):** `defer` sees
  `!completed && !committed`. It restores `c.Writer = orig`, discards `buf`,
  leaves `orig` untouched (no headers or bytes written), and lets `gin.Recovery()`
  write a clean uncompressed `500` JSON response.
- **Panic after commitment (`modeGzip`, headers and partial compressed bytes
  already written to `orig`):** `defer` sees `!completed && committed`. It does
  **not** call `gz.Close()` onto `orig` (avoiding emitting a misleading valid
  gzip trailer for a truncated body); instead it resets `gz.Reset(io.Discard)`
  and returns `gz` to `sync.Pool`, restores `c.Writer = orig`, and lets panic
  recovery / `net/http` abort the broken stream cleanly without pool corruption.
- **Client disconnect mid-stream:** Write errors propagate to the handler;
  `defer` resets and returns `gz` to `sync.Pool`.

## Persistence

None. All state is per-request plus a stateless `sync.Pool` of `*gzip.Writer`.

## Security

- **BREACH mitigation for `InterimSettingsInterlockToken`:** Because
  `BootPayload` embeds the replayable per-boot `InterimSettingsInterlockToken`
  (`internal/webapp/payload.go:22`) alongside reflected route paths (`GET
  /api/v1/app-state?path=...` and SPA HTML shells), both endpoints explicitly
  set `Cache-Control: no-store, no-transform` and are never compressed.
- **Cache safety:** `AppendVary` preserves `Vary: Origin` from
  `corsMiddleware()` alongside `Vary: Accept-Encoding`, emits `Vary` on both
  gzip and identity representations and on `304 Not Modified`, and weakens
  strong `ETag` values when encoding.

## Observability

- `httpmw.RequestLogger` runs outside `httpmw.Gzip` and reads `c.Writer.Size()`
  after `c.Writer` is restored to `orig`, recording actual compressed wire bytes
  in structured HTTP logs.

## Related decisions

- [ADR-2026-12-09-bounded-task-list-projections](../../../decisions/2026-12-09-bounded-task-list-projections.md)
