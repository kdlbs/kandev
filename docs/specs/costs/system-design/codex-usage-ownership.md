---
status: current
system: costs
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
---

# Codex replay ownership

This is the [retained usage](usage-history.md) design for REQ-COSTS-USAGE-HISTORY-004, criteria .7 through .9.

[Decision](../../../decisions/2026-12-16-codex-usage-ownership.md) for AC-COSTS-USAGE-HISTORY-004.7 through .9. This extends [incremental collection](usage-history-import.md#incremental-collection). The Host remains the authority for source eligibility. A replay key containing a parent reference grants no right to look up that parent or promote an ineligible fork.

## Before aggregation

In Session Cost, intercept validated messages in `reader-rs/src/main.rs` before `add_message`. Use the exact optional `UnifiedMessage.dedup_key` and first-occurrence rule from Tokscale 4.23.0. Produce a domain-separated digest scoped to the Host-issued collection namespace and parser semantics. Preserve the difference between absent and present keys. Treat each keyless occurrence independently and fold keyless counts into per-source aggregates. Never group by amount or timestamp alone.

For each keyed candidate keep its source-local ordinal, normalized token vector, exact pricing inputs or equivalent lossless cost contribution, pricing provenance, model, provider, source day and undated state. Preserve the pinned accumulation and rounding order. Keep known zero distinct from unknown. Use one immutable ordering of the verified sources by canonical Tokscale scan order, including directory order and tie breaks. Derive compact ranks from metadata for the complete covered inventory before splitting work. Bind the rank map to the inventory version. Update affected ranks from metadata on membership changes. Never sort hashed paths, Host page positions or worker completion times. Send only opaque source handles, ranks and usage evidence. Serialize in bounded chunks with cancellation and backpressure.

## Retained scope and publication

Add a capability beside `ReportUsageObservationsV1` in the plugin protocol. Keep v1 for existing collectors. The current report permits partial success and a single binding's complete set. Never emulate an atomic transfer with two independent calls. Authenticate the collector, derive organization and workspace in the Host, validate each binding against current grants and snapshot membership and return no other binding's data. Require access to the full affected set, or defer the change. A caller cannot shrink the ownership set by submitting a partial list. Use the same path for saved toolbar results, background collection, import and repair. Keep live-only reads independent when history is off. On missing capability preserve saved data, report compatibility through the existing unavailable state and refuse unsafe retained writes.

Use Host-managed SQL tables on SQLite and PostgreSQL. Index claims by retained scope, collector lineage, semantic version, key digest and binding. Add a reverse lookup by binding and source generation. Store the winning ordinal per key per source and keep losing candidates for promotion. Reuse dimension identifiers and avoid repeated metadata blobs. Keep the candidate index private to accounting and out of statistics queries. Bound staging by generation, page count and byte limits, with explicit retry on overflow. Stage source manifests, expected prior revisions, chunk digests and a completion marker. Duplicate chunks are idempotent. Reject conflicting retries, missing pages or a changed source fingerprint. Never rely on a cursor alone as completion evidence.

Compare the last committed version with complete replacements for changed sources. Keep all unaffected claims. Resolve the union of old and new keys using the first eligible occurrence in source order. Select once before date or chart filtering. Apply coverage to the winner without promoting a losing sibling when its winner is outside the displayed period. Respect the activation and imported ranges for that binding. Keep a single owner for duplicate bindings of the same transcript under existing attribution rules. Preserve warnings on ambiguous evidence.

A new binding for the same eligible subject and transcript continues the earlier binding's saved source. Activity, session completion, and changes to actor attribution or observed coverage create bindings without ending ownership. A preserve manifest can use claims from the earlier binding. Publish the aggregate under the current binding and its grant, so it carries the session's current attribution, the same result a replacement produces. Saved daily coverage is inherited and any newly requested coverage is added. Keep the original claim binding for winner tie breaks and retain those claims through compaction. A change of subject, transcript, session start, or source eligibility does not continue ownership this way.

When a subject moves to a different transcript, the Host keeps offering the committed source's binding as a collection target beside the latest one until the source is retired. The collector can then preserve it and rank it with the other sources. The earlier transcript stays inside the same authorization, erasure and source-scope checks as any other target.

Compute the replacement groups for every losing and gaining owner, including a formerly nonempty group becoming empty. Retire only producer-owned items with complete replacement proof. Reuse existing revision, membership and tombstone validation. Stage bounded work behind one scope generation and publish claims, replacement membership and projection visibility under a compare-and-swap against the prior generation. Serve the previous complete generation until all affected summaries, daily rows and lifetime rows are ready. Validate authorization and erasure fences again at publication. On stale revision rebase from current ownership. On crash replay a durable commit receipt or discard unfinished staging. Readers never combine generations. Expire abandoned work and compact superseded generations after readers release them. Decide whether claims are superseded once per distinct scope, generation, binding, source handle and collector, so an idle pass on the writer connection scales with sources rather than retained claims.

## Recovery and privacy

Activation alone cannot adopt closed sessions. Include only previously authorized covered sources and explicitly admitted additions. Unknown, missing, malformed, truncated or revoked sources cannot prove an empty replacement. Preserve prior retained usage behind existing access controls, exclude unauthorized reads and mark unresolved work incomplete. Explicit authorized retirement may promote the next proved occurrence. Workspace and organization erasure must delete pending and committed claims, receipts, ranks and related secrets and fence delayed jobs. Never log raw keys, paths, prompts, parser errors containing records or parent identifiers.

For legacy aggregates, mark coverage unverified until a scoped, resumable reconstruction succeeds. Keep prior reports available with incomplete coverage. Require explicit user action before reading old files to reconstruct ownership. Rebuild only the authorized covered set, exclude unrelated transcripts, and never add partial new credits over unresolved legacy totals. Pin the reader version through a generation. Rebuild incompatible identities before switching versions. Record only aggregate counts, storage bytes, changed payload reads and timing. Verify that steady-state reads of unchanged files remain zero.
