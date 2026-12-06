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
The reset revision stays stable while the unreadable row remains stored. The
replacement write increments that revision, so stale client drafts cannot
overwrite the new policy. The shared retention hook clears an accepted operation
when it observes the reset status.

## In scope

- `internal/system/dataretention/store.go`: `readRecord` falls back to the
  default record; decoding moves to `decodeRecord`; `change()` clears the flag
  before writing.
- `internal/system/dataretention/types.go`: `Status.StoredPolicyReset`.
- `apps/web/hooks/domains/system/use-retention-policy.ts`: clear an accepted
  operation after the status reports a stored-policy reset.
- Regression tests in `store_test.go`, `service_test.go`, and
  `use-tool-payload-retention.test.ts`.

## Out of scope

Showing a user-facing reset notice in the settings card, and changing tool
payload retention's stored-record policy.

## Verification

```sh
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/dataretention/)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/system/)
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/models/ -run 'TestReduceCleanupSnapshot')
(cd apps/backend && go test -tags fts5 -trimpath -p 2 ./internal/task/service/ -run '^TestManagedDeletionAdmissionOwnershipRecovery$')
(cd apps/web && pnpm exec vitest run hooks/domains/system/use-tool-payload-retention.test.ts -t 'clears an accepted operation when stored policy resets')
(cd apps/web && pnpm exec vitest run components/settings/system/job-progress-indicator.test.tsx components/settings/system/system-invisible-copy.test.tsx)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Results

- Backend data-retention package tests — passed.
- Backend system package tests — passed.
- Cleanup-snapshot reducer tests — passed.
- Managed-deletion recovery test — passed.
- Retention hook reset test — passed.
- System job indicator and invisible-copy tests — passed.
- Documentation validation and specification lint — passed.
- `git diff --check` — passed.
