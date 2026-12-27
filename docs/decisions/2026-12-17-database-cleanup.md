# ADR-2026-12-17-database-cleanup: Separate cleanup consent from recurrence

**Status:** accepted
**Date:** 2026-12-17
**Area:** backend, frontend

## Context

Two schedulers can reach the same message. Manual runs require a recurring approval. A user seeking disk space can unintentionally authorize future deletions. Task deletion can cascade into accounting. Retained usage may still be catching up.

## Decision

Use one selection and review flow with independently scoped one-time and recurring approvals. One coordinator delegates to existing owners. Preserve both native and retained accounting regardless of collection state. Keep physical shrink explicit and separately retryable. This replaces the shared manual and automatic controls and mandatory shared detail cutoff in the [turn history decision](2026-10-28-git-turn-history-and-unified-compaction.md) when the unified flow lands. Keep its ownership, protected data and Git safeguards. Existing approvals keep their precise original rules through upgrade.

## Consequences

The service must track scope, preview revisions and outcomes across restarts. A smaller file may coexist with increased disk use from a new backup. Surface both results. Keep permanent usage history outside every cleanup budget.

## Alternatives Considered

Combining only the cards leaves conflicting approvals. Choosing the shortest existing age silently expands deletion. Retaining only daily totals loses attribution and future reporting dimensions. Automatically vacuuming every day creates avoidable write contention.
