---
id: "02-message-metadata-target"
title: "Finished-task message metadata target"
status: done
wave: 2
depends_on:
  - "01-shared-policy-and-cleanup-snapshots"
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.1
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.2
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.3
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.4
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.5
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003.6
system_design:
  - ../../specs/system-page/system-design/archived-data-retention.md
---

# Task 02: Finished-task message metadata target

## Summary

Add the second target to the archived data retention policy: tool payload detail
in the message metadata of finished or archived tasks, with its own switch and
window, including removal of incremental shell output rows.

## In scope

- `internal/system/dataretention/scan_messages.go` and the target entry in the
  policy, progress cursor, handler, and `Options.Changed`.
- `internal/task/repository/sqlite/archived_message_retention_scan.go`: task and
  session cursors, `HistoryTaskEligible`, measured-size metadata read, and
  compare-and-swap write.
- `internal/system/system.go`: `Changed` wired to `ToolPayloadChanged`.

## Out of scope

The web settings card and public documentation.

## Verification

```sh
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/system/dataretention -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/task/repository/sqlite -run 'TestHistory|TestArchivedMessage|TestCleanupJob|TestSucceededCleanup' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/system -count=1)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

- `(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/system/dataretention -count=1)` — passed.
- `(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/task/repository/sqlite -run 'TestHistory|TestArchivedMessage|TestCleanupJob|TestSucceededCleanup' -count=1)` — passed.
- `(cd apps/backend && go test -trimpath -tags fts5 -p 2 ./internal/system -count=1)` — passed.
- `python3 scripts/list-docs.py validate` — passed.
- `python3 scripts/lint-spec-files.py --all` — passed.
- `git diff --check` — passed.
