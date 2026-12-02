---
created: 2026-12-02
status: in_progress
requirements:
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-001
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-002
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-003
  - REQ-SYSTEM-PAGE-ARCHIVED-DATA-RETENTION-004
system_design:
  - ../../specs/system-page/system-design/archived-data-retention.md
legacy_specs: []
---

# Implementation Plan: Archived data retention

## Overview

Issue #4813 asked for opt-in reduction of two kinds of data that belong to
finished work: old message payload metadata and the snapshots of succeeded
cleanup jobs. It asked for independently disabled policies that reuse the tool
payload retention preparation, and which target should come first.

This plan delivers one policy service whose targets each have their own switch
and window in two pull requests:

1. The shared policy (API, preparation, scheduling) and the cleanup-snapshot
   target. That target is the smallest and does not overlap the tool payload
   policy, so it comes first.
2. The finished-task message metadata target, including incremental shell output.
The settings card and operator documentation remain deferred future work. They
need a separate reviewed work order before implementation.

## Scope

In scope for task 01: `internal/system/dataretention`, the cleanup-snapshot
reducer and SQL in task persistence, wiring in `internal/system/system.go`, and
the shared backup closures used by both retention services.

Excluded from task 01: the message target. The web settings card and public
documentation remain outside this plan and need a separate work order.

## Technical approach

Reuse the tool payload retention preparation (same backup and receipt
verification closures), maintenance admission, quiesce, and job reporting. Keep
the lifecycle as its own small state machine with per-target policy, cursors,
and results.

## Work orders

- [x] [Task 01: Shared policy and cleanup-snapshot target](task-01-shared-policy-and-cleanup-snapshots.md)
- [x] [Task 02: Finished-task message metadata target](task-02-message-metadata-target.md)
- [x] [Task 03: Settings card](task-03-settings-card.md)

## Changed-path coverage

Task 01 owns the shared policy, preparation, scheduling, and batch components in
`apps/backend/internal/system/dataretention`,
`apps/backend/internal/system/system.go`,
`apps/backend/internal/task/models/cleanup_snapshot_retention*.go`,
`apps/backend/internal/task/repository/sqlite/archived_data_retention_scan*.go`,
`apps/backend/internal/db/sqlguard/exemptions.json`, and the archived data
retention specs and plan package. Task 02 owns the message scanner and its
message-target additions to the shared policy and lifecycle files.

Task 02 owns `apps/backend/internal/system/dataretention/scan_messages*.go`,
`apps/backend/internal/task/repository/sqlite/archived_message_retention_scan*.go`,
and the message target entries in the policy, handler, wiring, and specs.

Task 03 owns the web card, hooks, types, API client, locale entries, the shared
retention lifecycle hook, and the History retention section of
`docs/public/operations.md`.
