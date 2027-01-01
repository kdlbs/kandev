---
id: 02-transcript-change
specification_version: 1
title: Keep saved sources after a transcript change
status: done
wave: 2
depends_on: [01-lineage]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
acceptance_criteria:
  - AC-COSTS-USAGE-HISTORY-004.7
  - AC-COSTS-USAGE-HISTORY-004.8
  - AC-COSTS-USAGE-HISTORY-004.9
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
---

# Task 02. Keep saved sources after a transcript change

## Summary

A session that starts a new transcript does not block publication or lose the
usage saved from the earlier one.

## In scope

First confirm that Session Cost handles two targets for one session. Then list
the committed source's binding beside the latest one when their transcripts
differ. Keep snapshot grants and the completeness check consistent with the
mutable candidate set: every currently required target needs a grant, while
extra grants from a superseded generation are harmless. Likely files, under
`apps/backend/internal/analytics/repository/sqlite/`:
`usage_history_targets.go`, `usage_history_ownership_stage.go`,
`usage_history_ownership_chunks.go`.

## Out of scope

Plugin or protocol changes.

## Acceptance

- **AC-COSTS-USAGE-HISTORY-004.7:** After a transcript change, distinct claims
  from the earlier and current sources are counted once, and a duplicate key
  resolves to the first qualifying source in pinned order.
- **AC-COSTS-USAGE-HISTORY-004.8:** One generation preserves the earlier source
  and adds the new one; another publication succeeds without losing or doubling
  the saved usage.
- **AC-COSTS-USAGE-HISTORY-004.9:** Erasure and source-scope fences exclude the
  earlier target like any other target.

## Verification

Add the failing regressions to `usage_history_ownership_transcript_test.go`.
This keeps the existing publication test file within the backend's test-file
size guidance.

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope)$' -count=1
go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1
go test -trimpath -tags fts5 ./internal/plugins -run '^TestSessionCostHostAPIAcceptsTwoTranscriptTargetsForOneSession$' -count=1
```

Run the PostgreSQL variants with the package's PostgreSQL test settings.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6600.json",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_namespace.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_stage.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_chunks.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_aggregate_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_transcript_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_target_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_source_context.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_erasure.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_snapshot_membership_test.go",
    "apps/backend/internal/plugins/host_usage_ownership_multitarget_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_source_guards.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_retained_guard_test.go"
  ],
  "scenarios": [
    {
      "id": "host-api-accepts-two-transcript-targets",
      "owner": "02-transcript-change",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.8"
      ],
      "setup": "Publish an eligible session's old transcript source through the plugin Host API, then change the transcript while keeping the session incarnation and start time fixed.",
      "action": "List targets through the Host gRPC API, then stage and seal a generation that preserves the old target and replaces the new one.",
      "expected": "Both transcript targets for the same session are returned; only the earlier target carries prior-source metadata, and the Host accepts the preserve-plus-replace generation.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/plugins -run '^TestSessionCostHostAPIAcceptsTwoTranscriptTargetsForOneSession$' -count=1`; inspect both target session IDs and the committed receipt.",
      "surfaces": []
    },
    {
      "id": "transcript-change-preserves-and-deduplicates-sources",
      "owner": "02-transcript-change",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.7",
        "AC-COSTS-USAGE-HISTORY-004.8"
      ],
      "setup": "Publish keyed claims for one eligible session, change that session's transcript, and expose both the committed transcript source and latest transcript target.",
      "action": "Preserve the earlier source and replace the new source in one generation with shared and distinct usage keys, then publish another generation preserving both sources.",
      "expected": "The two targets seal and publish together; the rank-0 source's 40-token duplicate wins over rank 1's 80-token duplicate, yielding 90 tokens and 90 subcents after distinct claims are counted once. Repeated preservation leaves those totals unchanged.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange$'`; inspect the snapshot targets, seal and publish receipts, and summary/session totals before and after the second publication.",
      "surfaces": []
    },
    {
      "id": "snapshot-completeness-handles-pagination-races",
      "owner": "02-transcript-change",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.8"
      ],
      "setup": "Start a paginated snapshot containing an earlier transcript source and the latest target, then prepare a second snapshot to publish a generation that retires the earlier source.",
      "action": "Finish the first snapshot after publication, leaving an extra grant for the retired source, then begin, seal, and publish an inventory containing the current target. Separately add a newly required prior binding behind a completed snapshot's cursor and begin with another snapshot whose second page remains unread.",
      "expected": "Extra grants are ignored and the current inventory seals and publishes; a candidate that became required behind the cursor and an unread page each return incomplete.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1`; inspect the generation receipts and incomplete statuses.",
      "surfaces": []
    },
    {
      "id": "transcript-targets-respect-erasure-and-scope-fences",
      "owner": "02-transcript-change",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.9"
      ],
      "setup": "Publish an earlier transcript source, move the session to a new transcript, and create candidate generations that include the earlier and latest targets.",
      "action": "Attempt publication across an organization erasure fence and enumerate targets after the workspace changes organization scope.",
      "expected": "The erasure prevents publication and the transferred scope does not expose or grant the earlier transcript target.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope$'`; assert `ErrUsageNotVisible` at publication and verify that the new scope contains no prior-scope transcript target.",
      "surfaces": []
    },
    {
      "id": "retained-transcript-honors-current-source-guard",
      "owner": "02-transcript-change",
      "ac": [
        "AC-COSTS-USAGE-HISTORY-004.8"
      ],
      "setup": "Publish a transcript's usage, move the session to a new transcript, then use the earlier transcript in another organization.",
      "action": "Try to replace the earlier source from a snapshot taken before, then list a fresh snapshot and preserve it while replacing the current source.",
      "expected": "The replacement returns authorization_changed, the fresh snapshot reports the earlier target as mixed without its identifier, and the preserving generation publishes.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnership(Postgres)?RetainedTranscriptHonorsCurrentSourceGuard$' -count=1` and inspect the statuses and receipt.",
      "surfaces": []
    }
  ]
}
```

## Results

```json
[
  {
    "id": "transcript-change-preserves-and-deduplicates-sources",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "945bb1319b07a16e91a1ee187ff3bb67aa828d19cfa747aaecd8fe8abf5152be",
    "observed": "The old and latest transcript targets share one generation. The rank-0 40-token duplicate is the stored winner over the rank-1 80-token duplicate; the resulting 90-token and 90-subcent totals remain stable after compaction and a second preserve publication. The package suite also passes. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources|TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope)$' -count=1",
      "go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-final.txt",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-final.txt": "a974078fd66ec58db993ad3423cd5553264d920f1dd02f4acd26165286cb84ee",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt": "cb62700d56bd8f65a2f59beda76f4bb6945fd86bca681cffa2c3c7b4e9ff2100"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-targets-respect-erasure-and-scope-fences",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "945bb1319b07a16e91a1ee187ff3bb67aa828d19cfa747aaecd8fe8abf5152be",
    "observed": "Erasure causes publication to return ErrUsageNotVisible while the candidate stays sealed and prior output counts and generation remain unchanged. After workspace transfer, the new scope receives no prior transcript target or snapshot grant. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources|TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope)$' -count=1",
      "go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-final.txt",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-final.txt": "a974078fd66ec58db993ad3423cd5553264d920f1dd02f4acd26165286cb84ee",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt": "cb62700d56bd8f65a2f59beda76f4bb6945fd86bca681cffa2c3c7b4e9ff2100"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-change-preserves-and-deduplicates-sources",
    "attempt": 2,
    "resolution": "Refreshed the scenario receipt after adding the PR 6600 release highlight to the declared package inputs; implementation and focused test results remain current.",
    "revision": "2538678552833c51d4c4053441a2b5437109472a-dirty",
    "digest": "6995ed8522d84f3d151b834f8928883f4b3e778970869849adc201564ccf3c36",
    "observed": "The focused SQLite run again confirms rank 0 wins the duplicate and repeated preservation keeps the 90-token and 90-subcent totals stable. The package suite passed. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources|TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope)$' -count=1",
      "go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-release-note.txt",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-release-note.txt": "f8210c32704b4fffa92e9d04078ac5c97a4f5a22fe6af8cc19cf8f1ce44d0733",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt": "cb62700d56bd8f65a2f59beda76f4bb6945fd86bca681cffa2c3c7b4e9ff2100"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-targets-respect-erasure-and-scope-fences",
    "attempt": 2,
    "resolution": "Refreshed the scenario receipt after adding the PR 6600 release highlight to the declared package inputs; implementation and focused test results remain current.",
    "revision": "2538678552833c51d4c4053441a2b5437109472a-dirty",
    "digest": "6995ed8522d84f3d151b834f8928883f4b3e778970869849adc201564ccf3c36",
    "observed": "The focused SQLite run confirms erasure still rejects publication without advancing the generation or changing outputs, and a transferred workspace receives no prior transcript target or grant. The package suite passed. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources|TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope)$' -count=1",
      "go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-release-note.txt",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/focused-release-note.txt": "f8210c32704b4fffa92e9d04078ac5c97a4f5a22fe6af8cc19cf8f1ce44d0733",
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/package-suite.txt": "cb62700d56bd8f65a2f59beda76f4bb6945fd86bca681cffa2c3c7b4e9ff2100"
    },
    "verdict": "pass"
  },
  {
    "id": "host-api-accepts-two-transcript-targets",
    "attempt": 1,
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "4ef45a967fea1b8c9d587efeeac1caa53b1886f93a0147f2ac15e9641fdcfaa4",
    "observed": "The Host API returned both transcript targets for one session, exposed prior-source metadata only on the earlier target, and accepted the preserve-plus-replace generation.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/plugins -run '^TestSessionCostHostAPIAcceptsTwoTranscriptTargetsForOneSession$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-host-api.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-host-api.txt": "6dba6f587354af342c168659362578308b8def6a1237128b343cca40b6e0f3aa"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-change-preserves-and-deduplicates-sources",
    "attempt": 3,
    "resolution": "Reran transcript preservation and deduplication after changing snapshot completion to a current-candidate subset check.",
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "4ef45a967fea1b8c9d587efeeac1caa53b1886f93a0147f2ac15e9641fdcfaa4",
    "observed": "The prior transcript source and latest target publish together; the rank-0 duplicate wins, distinct claims yield 90 tokens and 90 subcents, and repeated preservation keeps totals unchanged. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope|TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt": "d3dc028379c1aecf7c9465e0c47b1b69cc82769e4ae4ef41d4d1484e83120c0b"
    },
    "verdict": "pass"
  },
  {
    "id": "snapshot-completeness-handles-pagination-races",
    "attempt": 1,
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "4ef45a967fea1b8c9d587efeeac1caa53b1886f93a0147f2ac15e9641fdcfaa4",
    "observed": "A superseded extra grant does not block begin, seal and publish; a newly required candidate behind the cursor and an unread page both return incomplete. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope|TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt": "d3dc028379c1aecf7c9465e0c47b1b69cc82769e4ae4ef41d4d1484e83120c0b"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-targets-respect-erasure-and-scope-fences",
    "attempt": 3,
    "resolution": "Reran erasure and source-scope fences after the snapshot completeness change.",
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "4ef45a967fea1b8c9d587efeeac1caa53b1886f93a0147f2ac15e9641fdcfaa4",
    "observed": "Erasure rejects publication without advancing the generation or changing visible totals, and a transferred workspace receives no prior transcript target or snapshot grant. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnership(Postgres)?RetainsPriorTranscriptSourceAfterTranscriptChange|TestUsageOwnership(Postgres)?TranscriptTargetsHonorErasureAndSourceScope|TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task02-transcript-snapshot-fences.txt": "d3dc028379c1aecf7c9465e0c47b1b69cc82769e4ae4ef41d4d1484e83120c0b"
    },
    "verdict": "pass"
  },
  {
    "id": "host-api-accepts-two-transcript-targets",
    "attempt": 2,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "36caf962a256ad2cf77904d7c8842df5fccbb74af7addf98f35c54c3e3c66421",
    "observed": "1 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/plugins -run '^TestSessionCostHostAPIAcceptsTwoTranscriptTargetsForOneSession$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-host-api-accepts-two-transcript-targets.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-host-api-accepts-two-transcript-targets.txt": "b342090fb0185b0d10964f4333b365cda7197208427a219363822cd63001bc0a"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-change-preserves-and-deduplicates-sources",
    "attempt": 4,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "36caf962a256ad2cf77904d7c8842df5fccbb74af7addf98f35c54c3e3c66421",
    "observed": "The SQLite check passed with none skipped. Its PostgreSQL variant passed in the full package run.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipRetainsPriorTranscriptSourceAfterTranscriptChange$'"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-transcript-change-preserves-and-deduplicates-sources.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-transcript-change-preserves-and-deduplicates-sources.txt": "6cee5c87237e8a8eb377d7ed38ef34cd0399ae3a0d9dafe68acaa5353b8052d1"
    },
    "verdict": "pass"
  },
  {
    "id": "snapshot-completeness-handles-pagination-races",
    "attempt": 2,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "36caf962a256ad2cf77904d7c8842df5fccbb74af7addf98f35c54c3e3c66421",
    "observed": "6 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnership(Postgres)?SnapshotCompletenessIgnoresSupersededGrant|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsCandidateBehindCursor|TestUsageOwnership(Postgres)?SnapshotCompletenessRejectsUnreadPage)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-snapshot-completeness-handles-pagination-races.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-snapshot-completeness-handles-pagination-races.txt": "9ab467880ff6dbbb4d0dfa90a4286c43a6aadc848cb9bab5255b0d83036a350b"
    },
    "verdict": "pass"
  },
  {
    "id": "transcript-targets-respect-erasure-and-scope-fences",
    "attempt": 4,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "36caf962a256ad2cf77904d7c8842df5fccbb74af7addf98f35c54c3e3c66421",
    "observed": "3 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipTranscriptTargetsHonorErasureAndSourceScope$'"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-transcript-targets-respect-erasure-and-scope-fences.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-transcript-targets-respect-erasure-and-scope-fences.txt": "05a271e4f33406eea53581d369d16ad3493eef996140605aeae6d7884efeb536"
    },
    "verdict": "pass"
  },
  {
    "id": "retained-transcript-honors-current-source-guard",
    "attempt": 1,
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "36caf962a256ad2cf77904d7c8842df5fccbb74af7addf98f35c54c3e3c66421",
    "observed": "2 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnership(Postgres)?RetainedTranscriptHonorsCurrentSourceGuard$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-retained-transcript-honors-current-source-guard.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-retained-transcript-honors-current-source-guard.txt": "f57d4e1981dd4b4aa68c498f56e836e85f0d86bcde55a7d90a768bcfbe72f2ab"
    },
    "verdict": "pass"
  }
]
```
