---
status: draft
system: costs
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
---

# Session Cost recovery and visibility

## Boundaries

[REQ-COSTS-SESSION-RECOVERY-001](../requirements/session-cost-recovery.md) extends [startup](usage-history-startup.md) and [ownership](usage-history-import.md). Core authorizes the target, records native events and publishes one selected measurement. The dedicated kdlbs/kandev-plugin-session-cost repository owns the reader, queue, calculations and settings contribution. No separate copy of the ledger.

## Resumable reads and publication (.1)

The 0.11.0 importSourceReadBudget surrounds collectOwnershipUsageOnSnapshotWithReconstruction. Instrument discovery, reader metadata, claim emission, host admission and publication separately before identifying the slow stage. Reuse the authorized snapshot, deterministic source order and existing staged ownership generation. Keep one generation across batches so cross-file duplicates resolve before visibility. Never seal each batch as an independent replacement.

Split the loop in server/source_reader.go at acknowledged metadata and claim page boundaries. Give each bounded read and host call its own cancellation deadline. Bound active bytes and records and yield between batches. If a single source exceeds a read budget, split at validated record boundaries preserving parser state, token baselines and source identity. Shrink work on timeout, retain the retry cap per failing unit and expose a resumable failure for indivisible errors. Avoid rereading completed payloads. Validate against a multi-batch fake clock and large sparse and dense synthetic files.

Version the existing historical-import state. Store a compact cursor with run, workspace and snapshot identity, generation, phase, stable source position, acknowledged chunk sequence and digest, retry and timing counters. Keep chunks in host staging. Reuse pending receipt recovery after a crash between admission and cursor persistence. Replay uncertain writes with the same idempotency key and bytes. Reauthorize at recovery, recheck changed sources and guard stale workers by run identity. On incompatible version or source mutation preserve the last valid publication and rebuild only affected uncommitted work when safe. Resume v3 checkpoints at their last proven boundary. Never reopen cancelled or revoked runs. Clear abandoned staging through existing abort and retention paths. Test shutdown during read, write, seal and post-commit acknowledgement. Compare final totals with uninterrupted execution, including a transcript shared across batches.

## Sources and pricing (.2–.4)

Use the verified session provider and execution binding, never the current profile label or UUID shape. Resolve provider from authorized host context, extending the typed contract only if necessary. Keep saved, native and temporary estimates mutually exclusive for overlapping coverage. With history off respect the live-only contract. Prefer canonical saved data when valid and use a supported native read for uncovered usage where authorized. Local fallback must have proven membership. Use the existing scoped reader and parser APIs for Codex rollouts, Claude project transcripts and OpenCode session storage, with bounded discovery and no general CLI scan. Unknown formats, inaccessible remote sources and denied reads return distinct safe guidance. Check actual feature state before recommending a toggle.

Diagnose the missing recent events separately from pricing. Compare settled turn identity, adapter notification, durable binding, task_usage_events, canonical generation and plugin snapshot time on a synthetic resumed thread. Repair only a reproduced break. A newer active turn alone proves no missing event. Use original occurrence time, model, currency and applicable immutable rate evidence for reviewed recoveries via existing usage reconciliation. Require idempotent audit and undo. Never substitute today's rates or silently rewrite receipts.

In server/usage_display.go aggregate known amounts exactly by currency before rounding, expose additive priced and missing counts for each model and the full session. Preserve legacy cost_known semantics for old clients. Distinguish no measurements, unpriced, measured zero, partial and complete. In ui/bundle.js use the same formatter for the toolbar and header, estimate marker and trailing plus can coexist. Label coverage and last saved time in accessible details. Mixed currencies remain separate. Keep existing color thresholds, pin and keyboard behavior. Hide only optional zero details.

## Activity and settings (.5–.6)

Extend publicImportView additively. Expose sanitized operation enums, safe reader name and argument shape, counts of distinct completed targets, files, bytes and acknowledged writes when measurable, elapsed time, last confirmed progress, retry limit and safe failure reason. Keep a bounded recent activity list. No request JSON, real paths, raw stderr, identifiers or message content. Do not equate polling with progress. Distinguish queue, discovery, reading, saving, waiting for Stats publication, retry, stalled, paused, cancelled, failed and complete. Report publication only after verifying visibility. For known work use remaining units divided by observed throughput over at least three comparable completed batches. Reset samples at phase changes and suppress estimates on stalls, retries or unknown totals. Never infer speed from date range. Poll only while active and ignore stale results after switching scope.

Use the host settings save lifecycle in apps/web/components/settings/plugins/plugin-detail.tsx. Invalidate the affected settings contribution on confirmed save via existing slot refresh or a scoped revision, keeping selected workspace and cancelling obsolete status responses. Keep one authoritative installation form. Do not expose other settings or special-case a plugin ID. Put tracking before import and secondary controls below. Use supported navigation to Stats with workspace scope. Keep import explicit, confirmation for rebuild, clear recovery and actionable disabled states. Translate all locales and support keyboard, touch, reduced motion and narrow screens. See [views and scenarios](../../../plans/session-cost-recovery/plan.md).
