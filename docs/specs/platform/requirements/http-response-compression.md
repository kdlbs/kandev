---
status: active
system: platform
created: 2026-12-09
updated: 2026-12-09
owners:
  - kandev
---

# HTTP Response Compression Requirements

## Overview

Kandev's backend HTTP server currently transmits all JSON API responses and
embedded static text assets uncompressed. On instances with hundreds of live
tasks or large transcripts, page load latency tracks raw response size rather
than host CPU or disk.

The platform system owns HTTP transport middleware on audited finite HTTP
surfaces (`/api/v1/` API routes and embedded production static text assets) so
eligible responses compress transparently while token-bearing boot endpoints,
dev reverse proxies, WebSockets, SSE, streaming builds, and binary downloads
remain untouched.

## Terminology

- **Compressible media type:** A text or structured response media type that
  benefits from HTTP gzip encoding: `application/json`, any `*+json` type,
  `text/html`, `text/plain`, `text/css`, `text/javascript`,
  `application/javascript`, `image/svg+xml`, `application/xml`, and any `*+xml`
  type.
- **Minimum compression threshold:** The smallest uncompressed response body
  size (1,024 bytes) at which the server engages gzip compression.
- **Audited compression surface:** Finite HTTP endpoints explicitly covered by
  compression: `/api/v1/` routes (excluding token-bearing boot state and
  streaming/WS/binary routes) and embedded production static text assets served
  by `webapp.Handler.serveAsset`.
- **Streaming response:** A response whose transport requires incremental
  delivery without buffering, including WebSocket upgrades, Server-Sent Events
  (`text/event-stream`), newline-delimited JSON streams
  (`application/x-ndjson`), MCP transports, reverse-proxied upstream responses
  (including Vite dev proxy), or any handler that flushes before the minimum
  threshold is reached.

## Requirements

### REQ-PLATFORM-HTTP-RESPONSE-COMPRESSION-001: HTTP Response Compression

**Intent:** Reduce HTTP transfer size and load latency for audited JSON API
responses and static text assets while keeping token-bearing boot payloads,
streaming, WebSocket, proxy, conditional, and binary routes safe, cache-correct,
and unbuffered.

**User story:** As a Kandev user on a self-hosted instance, I want large JSON
API and static asset responses compressed over HTTP, so that boards, sidebars,
and task lists load quickly over constrained or remote links.

#### Acceptance criteria

- **AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.1:** When an HTTP client sends an
  `Accept-Encoding` header that accepts `gzip` with quality greater than `0`,
  and an audited route returns a compressible media type whose body is at least
  1,024 bytes, the backend shall respond with `Content-Encoding: gzip`, commit
  the resolved `Content-Type` (including sniffed types when unset) before
  writing headers, and send a valid gzip-compressed body whose decompressed
  bytes match the handler output exactly.
- **AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.2:** When an audited route serves
  a negotiable response with a body smaller than 1,024 bytes, or when the client
  omits `gzip` or rejects it with `q=0` in `Accept-Encoding`, the backend shall
  send the response uncompressed without `Content-Encoding: gzip`. Both
  compressed and identity variants of negotiable responses — including
  conditional `304 Not Modified` responses committed via `WriteHeaderNow()`
  without a body (such as `GET /api/v1/task-sessions/:id`) — shall include
  `Accept-Encoding` in `Vary` without overwriting existing `Vary` tokens such as
  `Origin`. When compressed, the backend shall remove stale `Content-Length`
  and weaken strong `ETag` values (`"..."` to `W/"..."`).
- **AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.3:** When a request targets a
  WebSocket upgrade (`Upgrade` header, `/ws`, `/terminal/*`, `/lsp/*`), a
  reverse-proxy route (`/vscode/*`, `/port-proxy/*`, or Vite dev `NoRoute`
  proxying), an MCP endpoint (`/mcp`, `/mcp/*`), an SSE request or response
  (`Accept: text/event-stream` or `Content-Type: text/event-stream`), an NDJSON
  stream (`application/x-ndjson`), or a handler that invokes `Flush()` before
  reaching the minimum threshold, the backend shall bypass compression without
  buffering and preserve `http.Hijacker`, `http.Flusher`, and
  `http.ResponseController` unwrapping.
- **AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.4:** When a request targets a
  token-bearing boot response (`GET /api/v1/app-state` or SPA HTML shells that
  embed `InterimSettingsInterlockToken`), uses `HEAD` or includes a `Range`
  header, or when a response carries status `1xx`, `204`, `206`, or `304`,
  already sets `Content-Encoding`, sets `Cache-Control: no-transform`, or uses a
  non-compressible media type (such as `application/zip`, `image/png`, or
  `application/octet-stream`), the backend shall not compress the response body.
  Token-bearing boot responses shall explicitly carry `Cache-Control: no-store,
  no-transform`.
- **AC-PLATFORM-HTTP-RESPONSE-COMPRESSION-001.5:** When a downstream handler
  panics **before** headers are committed to the underlying writer, the
  middleware shall restore the original `gin.ResponseWriter`, discard buffered
  bytes, and release pooled resources without writing to the underlying writer
  so `gin.Recovery()` emits a clean uncompressed `500` response. When a handler
  panics **after** compressed bytes have already been committed to the
  underlying writer, the middleware shall restore `c.Writer`, release the pooled
  compressor after resetting to `io.Discard` without emitting a forged valid
  gzip trailer, and allow panic recovery/stream abort to proceed without
  corrupting pool state. For completed responses, `RequestLogger` shall record
  the actual wire byte count written to the underlying response writer.

## Out of scope

- Brotli (`br`) or Zstandard (`zstd`) encoding negotiation.
- Compressing token-bearing SPA HTML shells or `GET /api/v1/app-state`.
- WebSocket per-message deflate compression (`RFC 7692`).
- Task payload field slimming (owned by the [tasks system](../../tasks/requirements/bounded-task-list-payloads.md)).
