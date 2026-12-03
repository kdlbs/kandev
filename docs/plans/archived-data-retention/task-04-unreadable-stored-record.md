---
id: "04-unreadable-stored-record"
title: "Unreadable stored record resets to defaults"
status: done
wave: 2
depends_on:
  - "01-shared-policy-and-cleanup-snapshots"
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001.10
system_design:
  - ../../specs/system-page/system-design/archived-data-retention.md
---

# Task 04: Unreadable stored record resets to defaults

## Summary

A stored `archived_data_retention` row the current code cannot read made every
read and save fail with `invalid_stored_policy`: the status endpoint returned an
error, the worker idled, and saving a new policy could not replace the row. It
was found when a row written by an earlier draft of this feature was read.

The store now treats such a row as the default record (every target off),
reports `stored_policy_reset` in the status, and lets the next write replace it.

## In scope

- `internal/system/dataretention/store.go`: `readRecord` falls back to the
  default record; decoding moves to `decodeRecord`; `change()` clears the flag
  before writing.
- `internal/system/dataretention/types.go`: `Status.StoredPolicyReset`.
- Tests in `store_test.go` and the two stored-target tests in `service_test.go`.

## Out of scope

Showing the reset in the settings card (the web card PR), and the same change in
tool payload retention.

## Verification

```sh
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/dataretention/)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```
