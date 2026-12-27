# ADR-2026-12-19-accepted-usage: One accounting decision per provider contribution

**Status:** accepted (2026-12-19)
**Date:** 2026-12-19
**Area:** backend

## Context

A cumulative counter can outlive processes and Kandev sessions. A native response and a fallback may describe overlapping work under different event IDs. Office and the task writer can accept different deliveries.

## Decision

For task-backed work the existing ledger transaction owns counter advancement, coverage selection, pricing and the obligation to project accepted amounts to Office. Keep provider identity separate from attribution. Append evidence-backed corrections and read the effective version through core projections. Keep taskless Office runs independently scoped.

## Consequences

A token or monetary gap can remain unresolved. Recovering a budget after failure requires durable delivery and idempotent application. Raw ledger exports remain historical evidence and may differ from corrected totals. Older readers cannot safely resume live writes after downgrade without coordinated restoration.

## Alternatives Considered

Adapter checkpoints cannot roll back a failed ledger insert. Independent Office normalization can race or price a different model. Updating old rows erases proof. Importing transcript totals cannot establish missing turn boundaries.

See [conversation usage](../specs/costs/system-design/conversation-usage.md) and [retained ownership](2026-12-16-codex-usage-ownership.md).
