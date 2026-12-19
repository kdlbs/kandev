---
title: Usage reconciliation
description: Audit recorded conversation usage, review suggested corrections, apply an approved repair with a backup, and reverse it safely.
---

# Usage reconciliation

Use `usage-reconcile` to compare conversation usage evidence against recorded
ledger rows without changing the database. Repair and undo are explicit
operator actions that require an explicit scope, a reviewed digest and a backup
of a disposable copy. The command is built from the matching Kandev source
revision. It is not a running service and has no default database.

## Prerequisites and build

You need Go 1.26 and SQLite 3, or a disposable PostgreSQL database. Build the
tool from the repository checkout you intend to operate:

```bash
go build -trimpath -tags fts5 -o /tmp/usage-reconcile ./apps/backend/cmd/usage-reconcile
```

Verify the revision matches the running Kandev version before using a copy of
its database. Stop writers on the disposable copy. Never point the command at
a live database, a provider account, an actual budget, or production state. Use
synthetic fixtures, isolated storage and explicit workspace and task scopes.
PostgreSQL connections use the same explicit `--db` DSN value.

## Read-only audit

Audit opens SQLite in read-only mode and a PostgreSQL read-only transaction. It
never migrates, starts services, scans history implicitly or writes a record.
Supply an explicit workspace, optional task and an allow-listed JSON Lines
evidence manifest. Bound the work with `--limit` and `--max-bytes`:

```bash
usage-reconcile audit --db ./fixture.db --workspace demo --task t1 \
  --evidence ./fixture.jsonl --limit 100 --max-bytes 1048576
```

Reports use opaque references and before/after components. They list rows and
bytes visited, elapsed milliseconds, an optional continuation cursor and
incomplete counts. Pass `--cursor` from an incomplete page to continue. A
truncated group is not a proved correction. Missing, revoked, erased,
overlapping or conflicting evidence remains rejected rather than guessed. No
provider payloads or raw identifiers are written to the report.

## Repair dry-run and apply

Dry-run performs the same read-only comparison and returns a canonical digest:

```bash
usage-reconcile repair --dry-run --db ./fixture.db --workspace demo --task t1 \
  --evidence ./fixture.jsonl
```

Review every proposed difference and confirm the evidence is unique. Before
any write, create and verify a backup of the disposable database copy. Apply the
reviewed digest only when the scope is unchanged and every dependent store can
participate in one transaction:

```bash
usage-reconcile repair --apply "$digest" --backup "$backup" \
  --db ./fixture.db --workspace demo --task t1 --evidence ./fixture.jsonl
```

Apply refuses missing scope, changed evidence, stale digests, incomplete pages,
missing backup confirmation and targets that erase or move outside the scope.

The transaction appends one immutable correction receipt with the source
digest, previous version, reason, old and new contribution and attribution.
Raw evidence rows are never edited. Session rollups, applicable Office cost
events and period windows update together or roll back together. Repeating an
already-applied digest is an idempotent no-op.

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

Undo appends reversal effects, restores prior effective totals and never
resurrects erased evidence. It refuses a stale digest or an already-reversed
receipt. To discard all repair effects instead, restore the verified backup to
a disposable copy and start again. Erasure fences remain in force; a later
replay cannot move erased usage or repeat routing actions.
