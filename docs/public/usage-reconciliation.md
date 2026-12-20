---
title: Usage reconciliation
description: Audit recorded conversation usage, review suggested corrections, apply an approved repair with a backup, and reverse it safely.
---

# Usage reconciliation

Use `usage-reconcile` to compare conversation usage evidence against recorded
ledger rows without changing the database. Repair and undo are explicit
operator actions that require an explicit scope, a reviewed digest and an
independently valid backup of a disposable copy. The command is built from the
matching Kandev source revision. It is not a running service and has no default
database.

## Prerequisites and build

You need Go 1.26 and SQLite 3, or a disposable PostgreSQL database. Build the
tool from the repository checkout you intend to operate. The Go command module
lives in `apps/backend`:

```bash
(cd apps/backend && go build -trimpath -tags fts5 -o /tmp/usage-reconcile ./cmd/usage-reconcile)
```

Verify the revision matches the running Kandev version before using a copy of
its database. Stop writers on the disposable copy. Never point the command at
a live database, a provider account, an actual budget, or production state. Use
synthetic fixtures, isolated storage and explicit workspace and task scopes.
PostgreSQL connections use the same explicit `--db` DSN value.

## Evidence manifest

`--evidence` accepts an allow-listed JSON Lines manifest: one JSON object per
line, with no unknown fields. Keep the manifest and the backup in separate
files. Each record has these fields:

- Identity and ownership: `id`, optional `target_event_id` for an existing row,
  `workspace_id`, `task_id`, `session_id`, `turn_id`, `agent_profile_id`,
  `agent_type`, `provider`, `model` and `occurred_at` (RFC 3339).
- Provider proof: `provider_thread_id`, `provider_turn_id`,
  `provider_response_id`, `native_scope`, `measurement_source` (`response` or
  `turn_fallback`), `usage_completeness` and matching immutable
  `task_usage_turn_bindings`. A missing row and an existing row correction need
  a verified provider turn binding owned by the task, session and turn.
- Effective components: nonnegative `tokens_in`, `tokens_cached_read`,
  `tokens_cached_write`, `tokens_out` and `cost_subcents`, plus `cost_source`,
  optional `pricing_catalog_version`, and `coverage` set to `complete`.
- Amount derivation: caller-supplied amounts are not accepted on metadata alone.
  `provider_reported` needs `derivation: "cumulative"` with
  `provider_cumulative_before_subcents` and `provider_cumulative_after_subcents`
  whose difference equals `cost_subcents`. `models_dev_list` needs
  `derivation: "rate"` with all four `rate_*_per_million` fields and a
  `pricing_catalog_version`; the checked pricing formula must equal
  `cost_subcents`.
- Attribution moves: an existing target may move to another owned session or
  task in the same workspace. Set `task_id` and `session_id` to the verified
  destination (optionally with `source_task_id` and `source_session_id` matching
  the row), keep the same provider proof and amounts, and use `coverage:
  complete`. Moving never changes amounts; a combined move and value change is
  rejected. Task-scoped audits cannot move a row out of that task.

Records that share a target or provider identity must agree. Conflicting,
malformed, partial, unproved or ambiguous groups are rejected together and
block repair. A manifest example:

```json
{"id":"item-1","target_event_id":"evt-1","workspace_id":"demo","task_id":"t1","session_id":"s1","turn_id":"turn-1","agent_profile_id":"agent-1","agent_type":"opencode-acp","provider":"opencode","model":"gpt-5-mini","provider_thread_id":"thread-1","provider_turn_id":"native-turn-1","provider_response_id":"resp-evt-1","native_scope":"direct","measurement_source":"response","usage_completeness":"exact","tokens_in":100,"tokens_cached_read":20,"tokens_cached_write":0,"tokens_out":10,"cost_subcents":300,"cost_source":"provider_reported","derivation":"cumulative","provider_cumulative_before_subcents":10000,"provider_cumulative_after_subcents":10300,"occurred_at":"2026-12-01T09:00:00Z","coverage":"complete"}
```

## Read-only audit

Audit opens SQLite in read-only mode and a PostgreSQL read-only transaction. It
never migrates, starts services, scans history implicitly or writes a record.
Supply an explicit workspace, optional task and the evidence manifest. Bound the
work with `--limit` and `--max-bytes`:

```bash
usage-reconcile audit --db ./fixture.db --workspace demo --task t1 \
  --evidence ./fixture.jsonl --limit 100 --max-bytes 1048576
```

Reports use opaque references and before/after components. They list rows and
bytes visited, elapsed milliseconds, an optional continuation cursor,
projection comparisons and incomplete counts. Pass `--cursor` from an
incomplete page to continue; the cursor is bound to the explicit scope,
evidence file identity and database revision, resumes evidence at its recorded
byte offset and resumes ledger rows after the last visited key. Materialized
comparisons can also span multiple pages. Duplicate and
conflict detection uses a fixed-size hashed filter and proposal offsets rather
than serializing raw identity keys or unbounded seen/order lists. A changed
manifest or database revision invalidates the cursor. Missing, revoked, erased,
overlapping, unproved or conflicting evidence remains rejected rather than
guessed. No provider payloads or raw identifiers are written to the report.

## Repair dry-run and apply

Dry-run performs the same read-only comparison and returns a canonical digest:

```bash
usage-reconcile repair --dry-run --db ./fixture.db --workspace demo --task t1 \
  --evidence ./fixture.jsonl
```

Review every proposed difference and confirm the evidence is unique. Before
any write, create an independent SQLite backup of the disposable database copy.
The backup must be a readable, integrity-checked database with the task usage
ledger; the command refuses the evidence manifest, the live database file and
non-database files. Apply the reviewed digest only when the scope is unchanged
and every dependent store can participate in one transaction:

```bash
usage-reconcile repair --apply "$digest" --backup "$backup" \
  --db ./fixture.db --workspace demo --task t1 --evidence ./fixture.jsonl
```

Apply starts validation from the beginning of the evidence. The reviewed
digest includes the exact proposed entries. Apply refuses missing scope,
moved or erased owners, changed evidence, stale digests, invalid backup
confirmation, stale rollups or
targets that escape the scope. PostgreSQL applies lock the task, session and
target rows in deterministic order before rechecking revisions and current
effective values.

The transaction appends one immutable correction receipt with the source
digest, previous digest, reason, old and new contribution and attribution. Raw
evidence rows are never edited. Session rollups, task/workflow reads,
applicable Office cost events and budget periods, and retained native
projection work update together or roll back together, and readback is verified
before commit. Repeating an already-applied digest is an idempotent no-op.

## Verify and undo

Re-run the read-only audit after apply to confirm the reported differences are
resolved. For rollback, review the inverse against the unchanged current
version, then apply the inverse digest with another verified backup:

```bash
usage-reconcile undo --dry-run --db ./fixture.db --workspace demo --task t1 \
  --receipt "$receipt"
usage-reconcile undo --apply "$inverse_digest" --backup "$backup" \
  --db ./fixture.db --workspace demo --task t1 --receipt "$receipt"
```

Undo verifies that no later correction changed the same targets, appends
reversal effects, restores prior effective totals and never resurrects erased
evidence. It refuses a stale digest, a moved owner or an already-reversed
receipt. To discard all repair effects instead, restore the verified backup to
a disposable copy and start again. Erasure fences remain in force; a later
replay cannot move erased usage or repeat routing actions.
