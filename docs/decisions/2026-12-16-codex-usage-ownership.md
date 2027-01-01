# ADR-2026-12-16-codex-usage-ownership: Resolve replayed Codex usage inside retained accounting

**Status:** accepted
**Date:** 2026-12-16
**Area:** backend, protocol

## Context

Codex siblings can replay parent token counts under different local timestamps. The pinned Tokscale parser supplies an optional identity for each occurrence. Its reporting pipeline keeps the first occurrence across ordered files. The [failed scale run](../plans/usage-import-reporting/evidence/04-scale/installed-scale-blocked.json) found 37,568 repeated messages across 50 files. No within-file duplicate explained the discrepancy. Collection, import and repair see different subsets over time.

## Decision

Session Cost supplies opaque, scoped evidence derived from the pinned parser before grouping. Kandev stores the competing claims and resolves each key within the authorized retained scope. Publish an ownership change together with corrections for every affected binding through a versioned Host capability. Reuse existing retained membership, revision, projection and erasure boundaries. Keep raw source paths, parent IDs, parser keys and message content local and transient.

## Consequences

The Host can correct a previously credited sibling after a later import without opening unrelated history. The extra rows need volume measurements and erasure tests. The plugin needs a compatible Host before enabling this retained reader. Keep live-only costs working independently. Existing aggregate-only history cannot establish ownership, so correction requires a verified inventory of the affected covered sources.

## Alternatives Considered

- Per-process sets lose claims at batch boundaries and restarts.
- Deduplicating equal sums merges independent turns and cannot recover individual message identities.
- Replaying every authorized file through a temporary Tokscale home matched the reference, but routine updates would violate incremental reads.
- A plugin-only index cannot commit two bindings together through the current partial-success report API. A crash can strand the old and new credits or delete both.
