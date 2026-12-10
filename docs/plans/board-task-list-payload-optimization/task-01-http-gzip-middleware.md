---
id: "01-http-gzip-middleware"
title: "Add audited HTTP gzip response compression middleware"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-HTTP-RESPONSE-COMPRESSION-001
acceptance_criteria:
  - AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.1
  - AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.2
  - AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.3
  - AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.4
  - AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.5
system_design:
  - ../../specs/platform/system-design/http-response-compression.md
---

# Task 01: Add audited HTTP gzip response compression middleware

## Summary

Implement streaming-safe standard-library `compress/gzip` middleware in
`apps/backend/internal/common/httpmw` and mount it strictly on audited finite
HTTP surfaces: `/api/v1/` API routes and embedded production static text assets
in `webapp.Handler.serveAsset`. Explicitly exclude token-bearing boot endpoints
(`GET /api/v1/app-state` and SPA HTML shells via `Cache-Control: no-store,
no-transform`), Vite dev `NoRoute` reverse proxying, WebSockets, SSE, NDJSON
streams, MCP, range requests, and binary responses.

## In scope

- Create `apps/backend/internal/common/httpmw/gzip.go` using stdlib
  `compress/gzip` and a `sync.Pool` of `*gzip.Writer` (default threshold 1,024
  bytes, `gzip.DefaultCompression`).
- Implement RFC 9110 `Accept-Encoding` negotiation (`gzip` token, `;q=` weights,
  rejecting `q=0`) and case-insensitive `Vary` header merging (`AppendVary`)
  preserving existing `Vary: Origin`.
- Wrap non-bypassed requests on audited paths even when `Accept-Encoding` omits
  `gzip`, `HEAD` is used, or `If-None-Match` triggers `304 Not Modified` via
  `WriteHeaderNow()` (such as `GET /api/v1/task-sessions/:id`) so
  `Vary: Accept-Encoding` is set consistently on compressed, identity, and
  applicable `304` responses without engaging compression.
- Commit any sniffed `Content-Type` (via `http.DetectContentType`) before
  setting `Content-Encoding: gzip`, delete stale `Content-Length`, weaken strong
  `ETag` (`"..."` -> `W/"..."`), switch to uncompressed passthrough immediately
  on early `Flush()` before 1,024 bytes, and preserve `Unwrap()` / `Hijack()`.
- Handle downstream panics cleanly both **before** commitment (restore
  `c.Writer`, discard buffer, let `gin.Recovery()` return clean uncompressed
  500) and **after** commitment (restore `c.Writer`, reset pooled writer to
  `io.Discard` without emitting a forged valid gzip trailer).
- Register `httpmw.Gzip(httpmw.WithPathPredicate(isCompressibleAPIPath))` in
  `apps/backend/internal/backendapp/main.go` right after `corsMiddleware()`.
- Set `Cache-Control: no-store, no-transform` on `GET /api/v1/app-state`
  (`apps/backend/internal/backendapp/helpers.go`) and SPA HTML shell renders
  (`apps/backend/internal/webapp/handler.go` and `dev_handler.go`), and apply
  the shared gzip helper only inside `webapp.Handler.serveAsset` (never on
  `DevHandler` Vite proxying or `RenderShell`).
- Add unit tests in `apps/backend/internal/common/httpmw/gzip_test.go`,
  static-asset/HTML tests in `apps/backend/internal/webapp/handler_gzip_test.go`,
  and router integration tests in
  `apps/backend/internal/backendapp/gzip_routes_test.go`.

## Out of scope

- Brotli or Zstandard compression.
- Compressing token-bearing SPA HTML shells or `GET /api/v1/app-state`.
- Task DTO field slimming (owned by Task 02).
- Frontend changes (owned by Task 03).

## Acceptance

- Audited compressible responses >= 1,024 bytes compress with
  `Content-Encoding: gzip`, committed `Content-Type` (including sniffed types),
  weakened `ETag`, no stale `Content-Length`, and `Vary` containing
  `Accept-Encoding` alongside `Origin`; identity variants, `HEAD`, and
  conditional `304 Not Modified` via `WriteHeaderNow()` on
  `GET /api/v1/task-sessions/:id` emit `Vary: Accept-Encoding` without
  compressing.
- `GET /api/v1/app-state`, SPA HTML shells (`RenderShell` / `RenderShellHTML`),
  Vite dev `NoRoute` proxy, WebSocket upgrades, `/mcp`, SSE, NDJSON streams,
  early-`Flush()` streams, `Range`, `204`/`206`, `no-transform`, pre-encoded,
  and binary responses remain uncompressed and unbuffered.
- Real-writer panic tests confirm a clean uncompressed `500` on pre-commitment
  panic, non-corrupted pool reset without valid gzip trailer on post-commitment
  panic, and accurate wire `bytes` recorded by `RequestLogger`.

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/common/httpmw -run '^TestGzip' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/webapp -run '^TestWebAppGzip' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/backendapp -run '^TestBackendGzip' -count=1)
bash scripts/lint-go-changed apps/backend/internal/common/httpmw/gzip.go apps/backend/internal/common/httpmw/gzip_test.go apps/backend/internal/webapp/handler.go apps/backend/internal/webapp/dev_handler.go apps/backend/internal/webapp/handler_gzip_test.go apps/backend/internal/backendapp/main.go apps/backend/internal/backendapp/helpers.go apps/backend/internal/backendapp/gzip_routes_test.go
```

## Files likely touched

- `apps/backend/internal/common/httpmw/gzip.go`
- `apps/backend/internal/common/httpmw/gzip_test.go`
- `apps/backend/internal/webapp/handler.go`
- `apps/backend/internal/webapp/dev_handler.go`
- `apps/backend/internal/webapp/handler_gzip_test.go`
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/gzip_routes_test.go`

## Dependencies

None.

## Risks

- Forgetting `WriteHeaderNow()` interception will omit `Vary: Accept-Encoding`
  on conditional `304` responses like `writeConditionalTaskSessionResponse`.
- Failing to set sniffed `Content-Type` before `Content-Encoding: gzip` causes
  `net/http` to sniff compressed bytes as `application/x-gzip`.
- Wrapping `NoRoute` globally would intercept Vite's dev reverse proxy and
  token-bearing SPA HTML shells; keep compression explicitly scoped to
  `/api/v1/` and `webapp.Handler.serveAsset`.

## Parallelism

`sequential`

## Inputs

- [HTTP Response Compression Requirements](../../specs/platform/requirements/http-response-compression.md)
- [HTTP Response Compression System Design](../../specs/platform/system-design/http-response-compression.md)
- `apps/backend/internal/backendapp/main.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/backendapp/middleware.go`
- `apps/backend/internal/common/httpmw/logging.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go` (`writeConditionalTaskSessionResponse`)
- `apps/backend/internal/webapp/handler.go`
- `apps/backend/internal/webapp/dev_handler.go`

## Results

Completed.

- Added streaming-safe stdlib gzip middleware with audited `/api/v1/` scope and static-asset wrapping.
- Added token-bearing shell and app-state `Cache-Control: no-store, no-transform` exclusions.
- Covered compression, identity/HEAD/304 `Vary`, ETag weakening, streaming bypasses, early flush, and panic recovery in unit and router tests.
