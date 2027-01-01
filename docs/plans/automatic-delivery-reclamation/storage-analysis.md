# Database growth and cleanup experiments

28 December 2026 · [Implementation plan](plan.md) · [Requirements](../../specs/platform/requirements/automatic-delivery-reclamation.md) · [System design](../../specs/platform/system-design/automatic-delivery-reclamation.md)

**The verified cleanup trial reduced SQLite from 33.89 GiB to 18.17 GiB.
Expiring receipts individually would reduce that to about 13.0 GiB.** The second
figure combines the trial with a separate measurement of the delivery tables. No
single file at that size has been built. No trial changed production.

**The finished automatic cleanup alone reduced the same file to 18.41 GiB** after
one rebuild. It removed no conversation or tool history. See the
[rehearsal](#rehearsal-of-the-finished-cleanup).

## What to do first

1. Remove expired receipts past protected events. This recovers 5.15 GiB more
   than the trial and deletes no conversation or tool history.
2. Record a decision when a turn ends without its completion signal. This stops
   most new unsettled turns.
3. Rehearse the cleanup on a backup copy, then rebuild the file once.
4. Compact small journals after agent startup.
5. Consider lossless compression of tool output and removal of redundant
   indexes as separate work.

The [work orders](plan.md#work-orders) cover the first four steps.

## Source and scope

The frozen SQLite backup was created on 28 December 2026 at 10:39 UTC.
It contained 36,383,784,960 bytes. Its SHA-256 matched before and after the
trial. The tested checkout was `a37e69ed4f3f`. The installed binary on disk
reported `53ba2c041686`. The running instance continued to receive work.

All writes used disposable databases. No Kandev server was started against
the copied tasks. The trial copies were removed after verification. This
report contains aggregate results only. It requires no external experiment
files, production paths or user data.

## SQLite trial

| State | File size | Reduction from original |
| --- | ---: | ---: |
| Frozen backup | 33.89 GiB | 0 |
| Earlier compaction alone | 27.65 GiB | 6.23 GiB |
| After logical cleanup, before rewrite | 33.89 GiB | 0 |
| After cleanup and one VACUUM INTO | 18.17 GiB | 15.71 GiB |

The final file contained 19,513,630,720 bytes. Cleanup improved on the
compaction-only result by 9.48 GiB. Logical removal makes pages reusable.
The rewrite returns space to the filesystem. Backups and rollback copies
consume additional disk space. Figures are rounded independently.

| Storage including indexes | Original GiB | Final GiB |
| --- | ---: | ---: |
| Session messages | 14.74 | 9.01 |
| Delivery inbox | 11.65 | 3.49 |
| Delivery effects | 3.03 | 2.22 |
| Shell chunks | 0.98 | 0.56 |
| Git snapshots | 0.84 | 0.84 |

### Tool details

The repository's `PreviewCleanupPage` and `ApplyCleanupPage` used the
finished-or-archived selection with cutoff `2026-11-28T08:56:18.258743189Z`.
The reducer changed 636,385 messages and skipped 4,658 candidates during
revalidation. Each changed message carried a removal marker. Logical
removal totaled 5,661,909,454 bytes, including associated output where
applicable. Shell chunks fell from 365,194 to 229,620.

The removed detail can include inputs, responses, file edits, diffs and
command output. Keeping conversation text does not preserve those details.
No broad inactive selection or separate historical diff expiry was applied.

### Delivery

The original 6,376,342 projected inbox positions included 5,954,971 with
payloads already pruned. Of the 2.44 GiB of remaining raw bodies,
`background_work_updated` accounted for 1,894,701,052 bytes. December
background output strings alone accounted for 1,489,810,547 bytes.

`RunAgentDeliveryRetentionBatch` used the rehearsal clock and default
grace and replay limits. It cleared 406,278 raw bodies (2,591,576,098
bytes) and retired 1,143,234 receipts with their generic effects. The
sets overlap. Only 15,093 bodies totaling about 23 MiB remained.

The first run hit repeated 250 ms deadlines. On the disposable copy the
retry adapted batch size and temporarily omitted three SQLite planner
statistics for `agent_delivery_cursors`. The original statistics were
restored and checked. No settlement predicates were bypassed. The trial
did not isolate the effects of batch sizing, cache warmth and planner
changes. A full receipt rotation proves coverage of the scan, not exhaustion
of all possible future work. This experiment is unsuitable as a production
procedure.

### Verification

- SQLite integrity passed. The rewrite took 374.5 seconds and the integrity
  check took 327.5 seconds.
- Digests matched for 70 protected tables and all 3,403,508 message IDs and
  content values. Message associations, types and payload references matched.
- All 8,080 permission messages and 12,772 non-generic delivery effects
  matched. Git snapshots, plan revisions, resource cleanup jobs, recovery
  blocks and turn change sets matched.
- All 1,445 stream identities and received and projected positions matched.
  Retirement advanced monotonically within projection. Its total matched the
  inbox row reduction. Changed cursors were checked at the retained boundary.
- Focused SQLite prefix, protected boundary, restart and replay tests and
  orchestrator workflow outcome tests passed on fixtures. No PostgreSQL run,
  production replay or live cutover was performed.

## Growth and its cause

Used space in the live database grew by about 0.81 GiB in the 10.4 hours after
the backup. That is close to 2 GiB per day. The figure excludes free pages.

Each finished turn has one terminal effect. A terminal without a workflow receipt
stays at `block_resolved` and holds every later receipt in its stream.

| Month in 2026 | Finished turns | Without a receipt | Share |
| --- | ---: | ---: | ---: |
| October | 770 | 162 | 21% |
| November | 2,174 | 520 | 24% |
| December, to the 28th | 5,419 | 3,200 | 59% |

Of 3,881 such terminals with a stored turn, 3,284 (85%) started on a step that
requires a completion signal. The gate returns without a receipt when no signal
exists. A late signal runs without the original delivery effect, so nothing
writes the receipt later. A later turn already exists for 3,589 of 3,882.

## Individual receipt expiry

This experiment classified all 6,376,342 receipts in the frozen backup. It used
the current replay window, type list, stream identity and submission checks. It
ignored whether an earlier event was protected.

| Result | Receipts |
| --- | ---: |
| Expired, payload already removed | 5,621,899 |
| Expired, payload still present | 265,543 |
| Inside the replay window | 276,896 |
| No matching submission | 196,563 |
| Permission request | 8,068 |
| Terminal | 7,285 |
| Other type outside the list | 88 |

The retained rows, their effects and all cursors were written to a new database
with the original schema and indexes. Payload grace was applied as in the current
cleanup.

| Delivery inbox, effects and indexes | Size |
| --- | ---: |
| Frozen backup | 14.68 GiB |
| After the cleanup trial | 5.71 GiB |
| Individual expiry | 0.56 GiB (578 MiB) |

Integrity passed. All 7,285 terminals, 8,068 permission requests and every
non-generic effect were present. The test did not check accounting proof for the
265,543 receipts with payloads. It did not cover replay, rollback, PostgreSQL or
concurrent writes. The work orders cover those.

## Rehearsal of the finished cleanup

The finished worker ran with default settings against a disposable copy of the
frozen backup. A second writer added about ten synthetic events per second. The
first run ended with SIGKILL after 60 seconds, and a quick check then passed.
Later runs resumed from stored progress.

| Measurement | Result |
| --- | ---: |
| Original receipts removed | 6,128,018 of 6,376,342 |
| Original receipts retained past the checkpoint rules | 211,022 |
| Original receipts still inside the replay window | 37,302 |
| Worker time to drain, all runs | about 70 minutes |
| Removal rate in the final run | about 1,900 per second |
| Failed batches in the final run | 1 deadline |
| Foreground writes in the final run | 66,822, no errors |
| Foreground write time, median, p99 and maximum | 1.7, 24.3 and 112.9 ms |
| Delivery inbox, effects and indexes after the rebuild | 352 MiB |
| File before and after the rebuild | 33.89 and 18.41 GiB |

The delivery tables are smaller than the 578 MiB layout because the replay
window closed for about 240,000 more receipts between the two measurements.
Before the rebuild, 14.63 GiB of the unchanged file was reusable pages.

Digests matched for messages, turns, sessions, tasks, submissions, stream
positions, permission events and non-generic effects. All 5,128 unsettled
terminals matched. The 1,106 removed terminals belonged to fully settled
submissions. The 211,022 retained receipts comprise 196,563 without a matching
submission, 7,999 permission events, 6,161 terminals and 299 other events. Of
those, 1,155 have a settled submission but still hold a payload without
accounting proof. No receipt outside the replay window waited for removal. The
integrity check passed and the source checksum did not change.

Review later found that a repeated sweep could erase the payload of a retained
terminal with a `task_archived` recovery block. The copy had no such case: every
retained terminal still had its payload. The rehearsal ran before that fix, the
retry rule for passes that only retain rows, and the journal copy cleanup. None
of these changes which receipts are removed.

The rehearsal found two worker defects that fixture tests had missed. Both are
fixed and have regression tests:

- One expired batch increased the retry delay even when the pass removed data.
  A busy host then removed about 50 receipts every two to three minutes.
- Payload and receipt pages alternate. An empty payload page ended the phase and
  left the worker idle for a minute with millions of receipts waiting.

## Why automatic pruning falls behind

Between 11:05 and 19:09 UTC the live logs recorded 154 deadline reports
in 167 passes. Of 200 failed batches, 119 failed while iterating discovery
identities. That path serves both raw payloads and receipts. SQLite used a
temporary sort for receipt discovery. One wrap query returning a single
result took 223 ms. A bounded cursor-first probe avoided the sort. It still
needs testing with full validation and concurrent writers.

After cleanup, 924 streams retained 5,233,108 positions. The first unretired
event explains why an entire stream may remain large.

| First unretired event | Streams | Positions behind or at that event |
| --- | ---: | ---: |
| Terminal at `block_resolved` without matching workflow receipt | 586 | 3,508,025 |
| Permission request | 174 | 325,698 |
| Other events | 164 | 1,399,385 |

These are protected spans, not deletion estimates. The initial 394
terminal blockers grew to 586 as earlier eligible events were retired.
Of those 586, 416 carried a usage object and 427 had a subsequent task
step transition. A missing completion signal can legitimately defer a
workflow. Current task state, archive status and today's workflow policy
cannot prove what happened on the original turn.

All 174 permission requests matched distinct approved messages by session,
request and pending ID with an accepted audit. Retirement still requires
exact ownership, accounting, replay and concurrency checks. The experiment
preserved every permission request. Individual expiry retains these events and
removes their effect on later receipts, so a permission proof is not necessary.

## Separate agent journals

The agentctl journal directory occupied about 3.2 GiB outside SQLite.
Repacking copies of 756 unlocked bbolt files older than 30 days by modification
time saved 852 MiB in allocated blocks. Structural checks and recursive
bucket sequences, keys and values matched. Age selected a sample only.

A subset of 456 files at most 4 MiB with at least 512 KiB and half the file
free accounted for 621 MiB of those savings. The current acknowledgment
compactor skips files at or below 4 MiB. The proposed startup check covers
reopened journals after owner validation. Surviving executors retain their
ownership across backend restarts. Dormant files that never reopen need a
separate exclusive maintenance path. Never remove a journal by age alone.

## Further opportunities beyond 18.17 GiB

These independent experiments used the same frozen source. Do not sum them into a
guaranteed file size. With 30-day tool cleanup and individual receipt expiry, the
starting point is about 13.0 GiB. Tool compression, index changes and historical
records could bring that to roughly 9 to 10 GiB.

### Shell output

Shell `stdout` in message metadata used about 6.0 GiB before tool cleanup. This
is an estimate from a sample of 53,000 messages. About 96% belonged to archived
tasks, and about 5.1 GiB was older than 30 days.

The existing tool cleanup already removes `stdout` and `stderr` for the tasks and
period that the user selects. The 18.17 GiB result includes that removal. No new
cleanup rule is necessary. Compression would help output that is still retained.
Do not add its savings before cleanup (about 4.2 GiB) to the cleanup savings.
After cleanup, the model below measured 2.26 GiB for all tool details.

### Compressed receipt blocks (rejected)

Individual expiry replaces this option. It saves more, and the replay window has
already closed for these receipts. The measurements stay here for the
[decision record](../../decisions/2026-12-28-delivery-expiry-past-protected-evidence.md).

The test selected 3,696,139 payload-free, hashed, nonterminal receipts and
their exact completed generic effects in 637 streams. Each followed a
`block_resolved` terminal within the projected range. No unresolved
terminal was discarded.

| Representation | Compacted SQLite size |
| --- | ---: |
| Original rows and indexes for those pairs | 4.02 GiB |
| 115,582 compressed blocks keyed by stream and starting sequence | 0.44 GiB |

The difference was 3.57 GiB. Blocks held up to 256 contiguous pairs.
Both files passed integrity checks. The decoded digest matched across all
blocks. All 2,000 sampled lookups matched both original rows. The local
Python probe's 95th percentile rose from 176 to 578 microseconds per pair.

### Retain more tool history with compression

The read-only model used the owner eligibility queries and `ReduceToolPayload`
across all 3,403,508 messages. The 30-day gate selected 2,065 tasks. The
model reproduced the earlier logical byte total. It counted only 635,607
positive reductions compared with 636,385 applied markers in the trial.

| Finished-or-archived cutoff | Extra positive reductions vs. 30 days | Additional logical removal |
| --- | ---: | ---: |
| 14 days | 70,895 | 0.36 GiB |
| 7 days | 174,869 | 0.95 GiB |

After modeled 30-day reduction, DEFLATE level 1 with a 32-byte allowance
per record saved 2.26 GiB across 446,477 tool metadata objects of at least
1 KiB. Every chosen encoding decoded byte-for-byte. Execution and generic
tool calls accounted for 2.14 GiB. These logical savings overlap shorter
retention. Preserve queryable identifiers, accounting, search behavior,
removal markers and bounded reads. Review existing shell output storage
before introducing a codec. This backup had no nonempty payload digests.

### Reduce message index overhead

Rebuilt key projections used fresh SQLite row IDs. Only 20,021 messages
were user-authored, 8,497 had a pending ID and 1,733,384 had a tool ID.

| Candidate | Measured index difference | Caveat |
| --- | ---: | --- |
| Duplicate turn index | 148 MiB | Consolidate both schema owners to prevent recreation |
| User-only prompt order | 394 MiB | Agent-filtered pagination used the full index |
| Two pending-ID indexes and one tool-ID index | 254 MiB | Validate all lookup and ordering plans |
| Nonempty payload digests | 29 MiB | Existing equality query chose the full index |

Check both engines before removing indexes. A shared column prefix alone
does not establish equivalent ordering. The session-only index is excluded.

### Compress historical records

In isolated tables with original index definitions, gzip level 1 and a
version tag reduced Git snapshot allocation by about 620 MiB and completed
cleanup-job allocation by about 171 MiB against the compacted inventory.
Only smaller encodings of archive file lists and successful job snapshots
were used. Integrity checks and full decoded row comparisons passed.
Preserve all recovery and accounting facts. Upgrade every reader and JSON
predicate before changing the representation.

## Production prerequisites

A production operation requires separate authorization. Stop writers, verify
exclusive access and take a fresh, restorable backup including linked history.
The earlier UI attempt failed preparing its history pack before any deletion.
Verify that preparation first. Rehearse on the fresh snapshot and budget for
backup, staging, WAL, rollback and external history on their actual volumes.

Choose compaction alone to preserve all history or explicitly select tool
reduction before a single offline rewrite. Verify integrity, protected digests
and recovery before cutover. Keep the original on any mismatch. Monitor
deadlines, committed retirements, blocked reasons, logical removals, reusable
pages and total disk usage including backups independently.
