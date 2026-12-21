# ADR-2026-12-20-file-viewer-range-reads: Read ranges from an approved file

**Status:** accepted
**Date:** 2026-12-20
**Area:** protocol

## Context

The CSV viewer needs the first page before it can count all rows. Today the
host fills a buffer the size of the file before mounting any viewer. Both the
backend grant and the executor handle expire after one read. Reopening the
path for each page could mix revisions or repeatedly prompt for an external file.

## Decision

Offer an explicit range mode alongside whole-file access. Keep one authorized
revision open for one preview generation with bounded, sequential requests.
The host owns the permission check and byte limits for every request.
The plugin owns record boundaries, indexing and navigation. Keep file handles
and selection identifiers out of the public plugin interface.

## Consequences

The first page needs only a bounded prefix. Active range viewers hold a handle
between requests, so expiry, cancellation and admission limits apply even
while idle. Exact totals and jumps through unfamiliar records can require
a sequential scan. Whole-file plugins keep their original behavior.

## Alternatives Considered

- Splitting an existing browser buffer still transfers the entire file.
- A server CSV endpoint would put format-specific parsing in the generic host.
- A single stream cannot revisit a page without retaining its bytes or
  restarting the stream. Independent pathname reads lose the approved identity.
