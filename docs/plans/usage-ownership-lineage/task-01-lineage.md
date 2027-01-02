---
id: 01-lineage
specification_version: 1
title: Continue ownership across binding changes
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
acceptance_criteria:
  - AC-COSTS-USAGE-HISTORY-004.8
  - AC-COSTS-USAGE-HISTORY-004.9
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
---

# Task 01. Continue ownership across binding changes

## Summary

A publication succeeds after a saved session gains activity or changes attribution.

## In scope

Remove the actor and coverage equality conditions from
`ownershipBindingLineageSQL` in
`apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_namespace.go`.
Keep subject, scope, transcript, session start and eligibility conditions. Its
callers cover prior lookup, seal, publish and compaction.

## Out of scope

Transcript changes (task 02).

## Acceptance

- **AC-COSTS-USAGE-HISTORY-004.8:** After native usage changes coverage or an
  attribution change, the new binding can preserve and publish the existing
  source. Lifetime, session and daily totals stay assigned once after compaction.
- **AC-COSTS-USAGE-HISTORY-004.9:** A different subject, transcript or
  ineligible source does not receive prior ownership metadata.

## Verification

Add the regressions to `usage_history_ownership_lineage_test.go`. Keep the
large publication test file unchanged; its existing helpers remain available
to the new tests. See the actor-and-coverage regression fail first.

```bash
cd apps/backend
go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources)$'
```

Run the PostgreSQL variant with the package's PostgreSQL test settings.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_namespace.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_lineage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_current_fixture_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_targets.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_manifest.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_seal.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_compact.go"
  ],
  "scenarios": [
    {
      "id": "lineage-across-attribution-and-coverage",
      "owner": "01-lineage",
      "ac": ["AC-COSTS-USAGE-HISTORY-004.8"],
      "setup": "Publish claims for an eligible session, then add native usage and a second attributed execution so its next binding has changed coverage and mixed actor attribution.",
      "action": "Use the new binding's prior-source metadata to preserve the claims, seal and publish, compact, and publish the preserved source again.",
      "expected": "Both generations commit. The current binding receives the preserved usage once under current attribution, and compaction plus another preserve do not duplicate lifetime, session, or daily totals.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges$'`; inspect the prior-source metadata, generation receipt, visible totals, and current actor status.",
      "surfaces": []
    },
    {
      "id": "lineage-stops-at-subject-transcript-and-eligibility",
      "owner": "01-lineage",
      "ac": ["AC-COSTS-USAGE-HISTORY-004.9"],
      "setup": "Publish a source for one eligible subject and transcript, then create a second subject using that transcript, move the first subject to a different transcript, and make another target ineligible.",
      "action": "Read a fresh target snapshot and inspect each target's prior-source metadata.",
      "expected": "The three new targets receive no prior-source metadata: the second subject cannot inherit the first subject's source, the original subject cannot inherit it under the changed transcript, and the ineligible target cannot receive it.",
      "check": "Run `go test -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources$'` and assert each target's source handle and prior-source metadata.",
      "surfaces": []
    }
  ]
}
```

## Results

```json
[
  {
    "id": "lineage-across-attribution-and-coverage",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "07a68586a9dd5e929cef620f52000b315efdd0838e90fa7fa470b5b01c8e4ce5",
    "observed": "The first production baseline failed because the new binding had no prior source after actor and native coverage changed. With the lineage predicate relaxed, SQLite preserves and publishes the prior claims under mixed current attribution, compaction plus another preserve keep totals stable, and the daily total remains 40 tokens and 40 subcents. The PostgreSQL variant skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-focused.txt": "7678c1e9583057f00408ed93e247f18c67d3c7b887699863bd6637d252407986"
    },
    "verdict": "pass"
  },
  {
    "id": "lineage-stops-at-subject-transcript-and-eligibility",
    "attempt": 1,
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "07a68586a9dd5e929cef620f52000b315efdd0838e90fa7fa470b5b01c8e4ce5",
    "observed": "A different subject using the original transcript, the original subject using a changed transcript, and a forked ineligible source all receive no prior ownership source. The PostgreSQL variant skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-focused.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-focused.txt": "7678c1e9583057f00408ed93e247f18c67d3c7b887699863bd6637d252407986"
    },
    "verdict": "pass"
  },
  {
    "id": "lineage-across-attribution-and-coverage",
    "attempt": 2,
    "resolution": "Refreshed the implementation proof after the shared snapshot target query changed for transcript retention; the lineage preservation and totals checks still pass.",
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "0eb8a4199a7f3fb7a1770c1f00681436965ffbec38a61e8877a60292b032fd3f",
    "observed": "The refreshed SQLite test preserves the prior source after attribution and coverage change, publishes under mixed current attribution, and keeps lifetime, session and daily totals stable across compaction and another preserve. The package suite also passes. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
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
    "id": "lineage-stops-at-subject-transcript-and-eligibility",
    "attempt": 2,
    "resolution": "Refreshed the negative-boundary proof after the shared snapshot target query changed for transcript retention; subject, transcript and eligibility fences still pass.",
    "revision": "1b8bf77381d15253fbb8f173cb4ed604f8a6f81e-dirty",
    "digest": "0eb8a4199a7f3fb7a1770c1f00681436965ffbec38a61e8877a60292b032fd3f",
    "observed": "The latest changed-transcript binding does not inherit the earlier source; a different subject using the old transcript and a forked ineligible source also receive no prior metadata. The retained old-transcript binding remains associated with its original source. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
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
    "id": "lineage-across-attribution-and-coverage",
    "attempt": 3,
    "resolution": "Refreshed the lineage and totals proof after changing snapshot completion to require every current candidate grant while allowing superseded extra grants.",
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "588d8afce6bd55b77a8cdd49d4ac5a8090a11810cf9bfac02dcff76275589ce9",
    "observed": "The revised SQLite lineage regression preserves and publishes prior claims after attribution and coverage changes, and compaction plus another preserve keeps lifetime, session and daily totals stable. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-final-fix.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-final-fix.txt": "781422c51126243ef647563665e3e1a5ffd5a25651b9aeab2e03238122458bb4"
    },
    "verdict": "pass"
  },
  {
    "id": "lineage-stops-at-subject-transcript-and-eligibility",
    "attempt": 3,
    "resolution": "Reran the subject, transcript and eligibility rejection cases against the revised snapshot candidate check.",
    "revision": "ed6103b5568db4f34c3a50f1fbf280b68a995124-dirty",
    "digest": "588d8afce6bd55b77a8cdd49d4ac5a8090a11810cf9bfac02dcff76275589ce9",
    "observed": "The different subject, changed transcript and ineligible targets still receive no prior ownership metadata. PostgreSQL variants skipped because KANDEV_TEST_POSTGRES_DSN is unset.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite -run '^(TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges|TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources)$' -count=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-final-fix.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/task01-final-fix.txt": "781422c51126243ef647563665e3e1a5ffd5a25651b9aeab2e03238122458bb4"
    },
    "verdict": "pass"
  },
  {
    "id": "lineage-across-attribution-and-coverage",
    "attempt": 4,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "164ae1b89ac5ec13d7d98c80328b9ff4aa2fdeace56e055d4ab998711f1223d3",
    "observed": "2 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipLineage(Postgres)?AcrossAttributionAndCoverageChanges$'"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-lineage-across-attribution-and-coverage.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-lineage-across-attribution-and-coverage.txt": "bde0047ff9604a90d735c94cb3e9cba4085bbe6ddf1f3dbcb76e39c9f0a57986"
    },
    "verdict": "pass"
  },
  {
    "id": "lineage-stops-at-subject-transcript-and-eligibility",
    "attempt": 4,
    "resolution": "Reran after superseded bindings began rechecking the current source guard.",
    "revision": "a9e485ca8df002f977ee606d465370ab272ea54e-dirty",
    "digest": "164ae1b89ac5ec13d7d98c80328b9ff4aa2fdeace56e055d4ab998711f1223d3",
    "observed": "2 tests passed with none skipped, on SQLite and on PostgreSQL 17 where the scenario has a PostgreSQL variant.",
    "commands": [
      "go test -v -trimpath -tags fts5 ./internal/analytics/repository/sqlite/ -run '^TestUsageOwnershipLineage(Postgres)?RejectsOtherSubjectsTranscriptsAndIneligibleSources$'"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-lineage-stops-at-subject-transcript-and-eligibility.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-ownership-lineage-20270101/guard-lineage-stops-at-subject-transcript-and-eligibility.txt": "6439d223a61aa3c92eb801e5c9381dabb9dbbf891b17f0aa43722b388573596e"
    },
    "verdict": "pass"
  }
]
```
