---
id: "01-restore-recovery-proof"
title: "Restore recovery proof"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-SYSTEM-PAGE-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-SYSTEM-PAGE-001.9
  - AC-SYSTEM-PAGE-SYSTEM-PAGE-001.10
  - AC-SYSTEM-PAGE-SYSTEM-PAGE-001.11
system_design:
  - ../../specs/system-page/system-design/system-page-01.md
---

# Task 01. Restore recovery proof

Cover `AC-SYSTEM-PAGE-SYSTEM-PAGE-001.9`, `AC-SYSTEM-PAGE-SYSTEM-PAGE-001.10`,
and `AC-SYSTEM-PAGE-SYSTEM-PAGE-001.11`. Follow the Restore status during
database downtime section in
[System Page design, part 1](../../specs/system-page/system-design/system-page-01.md).

- Start with `TestRestoreRecoveryAfterPersistenceCloses` in the backend app
  HTTP tests. Drive restore through registered routes with a valid temporary
  SQLite snapshot. Expect the test to fail because it cannot confirm the
  terminal job or ask the supervisor to restart after the pool closes.
- Add an exact route pair in `internal/system/backups`. Wire it through
  `internal/system/system.go` and `internal/backendapp`. Keep ordinary
  persistence and database authentication guards on all other routes.
- Cover job mismatch, invalid and expired proof, concurrent restart retry,
  unsupported supervisor, and corrupt snapshots. Assert ordinary task routes
  still return 503 when SQLite closes. Do not assert on a fixed sleep.

```bash
cd apps/backend
go test -tags fts5 ./internal/backendapp ./internal/system ./internal/system/backups
```
