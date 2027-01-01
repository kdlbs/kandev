---
created: 2027-01-01
status: draft
requirements:
  - REQ-COSTS-USAGE-HISTORY-004
system_design:
  - ../../specs/costs/system-design/codex-usage-ownership.md
legacy_specs: []
---

# Implementation Plan: Usage Ownership Across Binding Changes

## Overview

Saved usage stops updating after the first publication. Session Cost shows
"Refresh failed" with the previous amount. Fix the Host so that publications
keep succeeding as sessions continue (AC-COSTS-USAGE-HISTORY-004.8).
Execute sequentially in the primary session.

## Evidence and root cause

On one installation, all 197 publication attempts in the retained logs returned
`incomplete`. The database held one committed generation and 322 aborted ones.
Six of its ten sources had a newer binding with the same transcript and a
different actor, most also with different coverage.

`ownershipBindingLineageSQL` links a binding to an earlier one only when actor
and coverage are identical. Otherwise the target carries no prior source, the
collector leaves it out, and the seal check for missing prior sources rejects
the whole scope's generation. Nothing new commits, so every retry fails.

A temporary SQLite test on 2027-01-01 published one source, changed the session,
then preserved or replaced it:

| Change after publication | Prior source on target | Seal |
| --- | --- | --- |
| None | yes | `sealed` |
| Native usage recorded (coverage moves) | no | `incomplete` |
| New transcript ID | no | `incomplete` |

The host reports only `incomplete`, so attributing the live failures to this
check is an inference from the reproduction and the stored bindings.

## Scope

In scope: lineage across attribution and coverage changes, and saved sources
whose session moved to a new transcript. SQLite and PostgreSQL.

Out of scope: protocol or plugin changes, delta generations in Session Cost,
edits to a live database, and more detailed rejection diagnostics.

## Decision for review

Preserved usage takes the session's current attribution. A replacement already
does this. The alternative, keeping the earlier binding's attribution for
preserved sources, would split one session between two actors depending on
whether its file changed in that pass.

## Review decision: snapshot completeness is a subset check

`usageTargetSnapshotCandidateSQL` reads the latest committed ownership
generation, so a publication between pages can drop a binding that was already
granted. Comparing the candidate count with the grant count then never succeeds.

- `usageOwnershipSnapshotCompleteTx` returns complete when no current candidate
  at or below the snapshot upper bound lacks a grant for this snapshot. Extra
  grants are allowed. No schema change.
- A binding that becomes required behind the cursor still makes the snapshot
  incomplete, which is correct: it is stale and a new snapshot is needed.
- Rejected: pinning the generation ID (compaction deletes superseded
  manifests), and freezing membership with a scope-generation check (any
  publication during a long historical import would end it as incomplete).
- No plugin change. After `incomplete`, the next explicit Import takes a new
  snapshot.
- Tests: a publication between pages that drops a granted binding stays
  complete; one that adds a required binding behind the cursor is incomplete;
  an unread page is incomplete. SQLite and PostgreSQL.

## Work orders

- [x] [Task 01: Continue ownership across binding changes](task-01-lineage.md)
- [x] [Task 02: Keep saved sources after a transcript change](task-02-transcript-change.md)

## Verification results

PostgreSQL 17.12, local temporary cluster, with `KANDEV_TEST_POSTGRES_DSN` set:
103 PostgreSQL usage tests passed with none skipped, and
`./internal/analytics/...` and `./internal/plugins/...` passed on both
databases. This supersedes the skipped PostgreSQL observations in the task
result records. The Host API test and an end-to-end run confirmed that Session
Cost handles two targets for one session.

## Risks

- Task 02 gives one session two targets. The released Session Cost plugin must
  accept that. Confirm it before changing Host code; a plugin change needs a new plan.
- Task 01 alone recovers the observed installation, whose saved transcripts are
  unchanged. A later transcript change would block publication again without task 02.
