---
created: 2026-12-28
status: implemented
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-001
  - REQ-PLATFORM-DELIVERY-RECLAMATION-003
  - REQ-PLATFORM-DELIVERY-RECLAMATION-004
system_design:
  - ../../specs/platform/system-design/automatic-delivery-reclamation.md
legacy_specs: []
---

# Implementation plan for automatic delivery reclamation

## Overview

One protected event currently keeps every later receipt in its stream. Task 01
removes that dependency and recovers most of the delivery storage. Task 02 stops
new turns from staying unsettled. Task 04 proves the cleanup on a backup copy. Task 03
reclaims journal space outside the database and comes last, because it saves the
least.

The [storage analysis](storage-analysis.md) holds the measurements.
[Requirements](../../specs/platform/requirements/automatic-delivery-reclamation.md),
[design](../../specs/platform/system-design/automatic-delivery-reclamation.md) and the
[expiry decision](../../decisions/2026-12-28-delivery-expiry-past-protected-evidence.md)
define the contract.

## Scope

### In scope

- Remove expired receipts individually and keep protected evidence.
- Bound the work to find due streams on both database engines.
- Record the decision of a turn that ends without its completion signal.
- Recover free pages in small journals after agent startup.
- Rehearse the result on a disposable backup copy.

### Out of scope

- Removal of permission requests. All 8,068 remain and no longer hold other rows.
- Repair of historical unsettled turns. They no longer hold other rows, and
  their original decision cannot be proved.
- Compression of tool output, snapshots or message indexes. The storage
  analysis lists them as separate candidates.
- Manual cleanup changes, online VACUUM and any production change.

## Technical approach

Task 01 changes `retireAgentDeliveryStreamPrefix` from stopping at the first
unready position to a stop, remove or retain outcome. It keeps `retired_sequence`,
its replay readers and retention format 1. It replaces the cross-stream receipt
query, including the SQLite join order from #6392, with a limited cursor page and
one indexed lookup per stream. This needs no schema change and removes the reason
for a permission-specific proof or a compressed receipt format.

Task 02 records the existing no-transition outcome at both places that refuse a
turn for its missing signal: the signal gate and the workflow owner check. It
adds no outcome or writer. Task 03 adds an idle rewrite for small journals that
shares the open and copy code with the existing compaction.

| Owner | Supported path | Fallback | Proof |
| --- | --- | --- | --- |
| SQLite and PostgreSQL | Expired event with its own complete proof | Keep the row and continue | Query plans, concurrent reload, replay |
| Previous release on the same database | Retention format 1 with retained rows below the checkpoint | Stop and add a format transition | Run of the previous binary |
| Signal-gated workflow steps | Bound durable turn without a signal | Leave the turn unsettled | Late signal and asynchronous completion |
| Local and hosted agentctl with owned bbolt state | Reopened, idle owner with spare capacity | Close without rewriting | Force kill, restart, fault injection |
| Surviving or unavailable executor | No new journal ownership | No file access | Detach and inspection controls |

## Tests

All checks are nonvisual. No browser, viewport, public API or user setting changes.
Use the exact commands in each work order. Task 01 requires an isolated
KANDEV_TEST_POSTGRES_DSN. A skipped engine is missing evidence.

| AC suffix | Test file and test |
| --- | --- |
| 001.1 | agent_delivery_retention_expiry_test.go / TestDeliveryRetentionExpiryPastProtected |
| 001.2 | agent_delivery_retention_expiry_test.go / TestDeliveryRetentionExpiryReplay, agent_delivery_retention_test.go in lifecycle / TestExpiredReplayWithRetainedEvidence, and the previous-release run |
| 001.3 | agent_delivery_retention_expiry_test.go / TestDeliveryRetentionExpiryBudget |
| 001.4 | worker_expiry_test.go / TestDeliveryRetentionExpiryDiagnostics |
| 003.1 | journal_reclaim_test.go in journal / TestSmallJournalReclamation and manager_journal_reclaim_test.go / TestJournalReclamationAfterPublication |
| 003.2 | journal_reclaim_test.go in process / TestManagerJournalReclamationGuard and journal_reclaim_test.go in journal / TestJournalReclamationCrash |
| 004.1 | agent_delivery_missing_signal_test.go / TestMissingSignalSettlesTurn |
| 004.2 | agent_delivery_missing_signal_test.go / TestLateSignalAdvancesOnceAfterReceipt |
| 004.3 | agent_delivery_missing_signal_test.go / TestMissingSignalKeepsOtherDeferrals |

## Work orders

- [x] [Task 01. Expire receipts past protected evidence](task-01-expiry.md)
- [x] [Task 02. Settle turns that end without a signal](task-02-signal-receipts.md)
- [x] [Task 04. Rehearse cleanup on a backup copy](task-04-rehearsal.md)
- [x] [Task 03. Compact small owned journals](task-03-journals.md)

## Decisions

- Keep the one-hour grace and the expiry at 24 hours or 10,000 newer events.
- Keep retained rows until session deletion. The measured set is 488,900 of
  6,376,342 receipts.
- Tool detail, including shell output, stays under explicit user cleanup. That
  cleanup already removes shell output for the selected tasks.
- No feature flag. Cleanup of redundant transport data is already automatic.

## Rollout

One PR delivers all work orders. Nightly builds publish from main, so task 04 must
pass before the merge. The change also resolves issue #6393: that scan no longer
sorts or joins every receipt to find the next due stream.

Deployment frees pages inside the database file. The file does not shrink.
After the backlog drains, use the separately authorized
[production procedure](storage-analysis.md#production-prerequisites) once.

## Verification results

All work orders pass on commit `1344827998ee` plus this change. The expiry,
control and discovery tests ran on SQLite and PostgreSQL with the race detector.
The [rehearsal](storage-analysis.md#rehearsal-of-the-finished-cleanup) drained a
copy of a real 33.89 GiB backup in about 70 minutes of worker time, and one
rebuild reduced the file to 18.41 GiB. Protected evidence matched. A v0.111.0
binary opened a database with retained rows below the checkpoint and continued.

The rehearsal exposed two defects in the background worker: a retry delay that
grew after productive passes, and a phase that ended before the receipt backlog.
Task 01 now includes both fixes and their tests.

Compaction of journals was not run on macOS or Windows. Both targets build.

## Risks

- Removal is irreversible. Classification errors matter more than drain speed.
- Receipts that still hold a payload without accounting proof remain. The
  rehearsal kept 1,155 of these with a settled submission.
- About 196,000 receipts lack a matching submission and will remain.
- Journals on Windows are not compacted, because the filesystem reports no
  allocated block count there.
