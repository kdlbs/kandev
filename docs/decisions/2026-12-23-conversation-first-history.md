# ADR-2026-12-23-conversation-first-history: Page the native transcript by visible rows

**Status:** accepted
**Date:** 2026-12-23
**Area:** protocol

## Context

Native chat collapses a contiguous run of tools. A page of raw messages can
represent only a fraction of one visible row. Hiding output under ADR 0042
does not prevent the client from fetching every operation to discover its
neighbors, count and identity.

## Decision

Give compact native chat a separate session-scoped read projection. The
server owns visibility, run boundaries and summaries for projected history
and targeted reads. Negotiate `timeline-v1` through the served HTML's boot
capabilities. For a partial native window, embed the visible projection
separately from raw messages. Unnegotiated documents, passthrough sessions
and complete windows of up to 50 messages retain the original raw response.
A group or subagent member page is not a history page. Keep original
messages authoritative and the raw list compatible. Use shared examples to
keep projection semantics aligned with the native renderer.

## Consequences

Collapsed history traffic scales with visible rows. Cold reads still have
to classify operations on the server; measure this separately from browser
work. Incremental live updates must not rescan a growing run per event.
Direct navigation must resolve hidden targets without a client-side
list of all member IDs. No second durable history or migration is required.

Boot projection adds classification work before document delivery but removes
subscription readiness and a WS round trip from the first paint. Reconcile
after subscription to cover events between the snapshot and the live stream.
Keeping complete windows preserves their existing live activity presentation.
Gate short direct loads independently of long-session gains.

## Alternatives Considered

- Larger raw pages or delayed painting still transfer every member.
- One summary per turn loses interleaved answers and actionable boundaries.
- Deferring every direct load introduced a second loading phase for small
  histories and regressed live activity presentation. The complete-window
  exception is bounded and does not depend on guessing a client's version.
- Persisting aggregates immediately adds write, repair and retention coupling
  before demonstrating a need for a new index.
