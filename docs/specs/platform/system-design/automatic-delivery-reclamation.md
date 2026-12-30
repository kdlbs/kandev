---
status: current
system: platform
created: 2026-12-28
requirements:
  - REQ-PLATFORM-DELIVERY-RECLAMATION-001
  - REQ-PLATFORM-DELIVERY-RECLAMATION-003
  - REQ-PLATFORM-DELIVERY-RECLAMATION-004
---

# Automatic delivery reclamation

Platform owns delivery identity, the two storage lifetimes and recovery. The
[expiry decision](../../../decisions/2026-12-28-delivery-expiry-past-protected-evidence.md)
changes the [checkpoint decision](../../../decisions/2026-10-05-backend-delivery-retirement-checkpoints.md).
Keep the [write barriers](../../../decisions/2026-10-10-delivery-event-retention-barriers.md),
[backend proofs](backend-agent-delivery-retention.md) and
[journal ownership](durable-agent-delivery.md). No schema, format, wire,
configuration or UI change. The three parts have separate owners and never
grant one another authority.

## REQ-PLATFORM-DELIVERY-RECLAMATION-001: Expiry past protected evidence

### Position outcomes

`planAgentDeliveryStreamExpiry` gives one outcome per position, starting at
`retired_sequence + 1`. It skips rows at or below the checkpoint.

| Outcome | Condition | Effect |
| --- | --- | --- |
| Stop | Row missing, unprojected or above `projected_sequence`. Inside the replay window. Cursor identity mismatch. Inside the payload grace. Payload eligible but not loaded because the batch byte budget is used | Checkpoint stays before this position |
| Remove | Replay expired and the event passes its own existing retirement proof | Delete the inbox row and its exact completed generic effect |
| Retain | Replay expired and any other result | Keep the row and all effects, continue |

Retain covers unsettled terminals, permission events, types outside the
allowlist, `context_compaction_observation`, unproved submissions, incomplete
or unknown effects, unproved accounting, and a payload larger than the full
configured byte limit. Prompt bytes in the same batch do not lower that limit.
A malformed or conflicting hash keeps the existing corruption error.

The grace applies because settlement and accounting can still arrive. A position
that passes its proof but still waits for payload compaction also stops the
checkpoint. A later batch removes it.

Advance the checkpoint to the last removed or retained position. Expected
delete counts must use the removed positions, not `last - first + 1`. Delete
by exact keys. Deletion, checkpoint, counts and progress commit together.

### Independent proof

For nonterminal events remove the `first_terminal_sequence` condition from
`can_retire`. Keep the submission, effect, identity and notice proofs. For
terminals use only `agentDeliveryRetainedTerminalProofSQL` for that terminal.
Do not use an earlier terminal as input. Payload compaction of a terminal also
requires that proof. The search for an earlier unsettled terminal starts after
the checkpoint, so it cannot protect a retained terminal. Other compaction rules
and the prompt proof stay unchanged, except for the shared outcome list below.

The retained terminal proof and both prompt proofs omit `stopped_recovery`,
although settlement accepts it. Use one shared list of accepted outcomes.
`agentDeliveryRetentionControlTypesSQL` omits `mcp_startup_warning`, although
`retentionEventPayloadSupported` accepts it. Align them. Compaction
observations stay outside both lists.

### Readers of the checkpoint

`validateAgentDeliveryCursorEvent` and `loadAgentDeliveryEventTx` return the
expired result at or below the checkpoint. `reconcileExpiredAgentDeliveryReplay`
then acknowledges the projected cursor. These paths need no change.
The native resume queries only check the range of the checkpoint. The prompt
proofs also require full settlement, so a retained unsettled terminal cannot
satisfy them. `verifyTerminalInboxTx` reads the retained terminal row.
Settlement, startup selection and recovery blocks use effects and submissions.

An older format 1 reader starts after `retired_sequence` and ignores retained
rows below it. Verify this with the supported rollback reader before release.

### Bounded discovery

A filtered receipt scan reads every recent receipt before it finds an expired
one. Discovery instead reads bounded, ordered pages of `agent_delivery_cursors`.

1. Seek after the last visited stream. Limit the cursor page first. Join only
   the exact next position through the inbox primary key. Empty and blocked
   streams count toward the visit budget. No outer filter can extend the page.
   A batch visits 40 streams per candidate, at most 2,000, in pages of 200. The
   worker lowers its candidate limit after a deadline, which also lowers this.
2. For a due stream load a sequence range that starts at the checkpoint and is
   limited by the remaining candidate budget. Include raw rows, so direct
   retirement handles events that were not compacted. Receipts and payload
   compaction alternate as the first user of the event budget.
3. Use the same selection in preview, preflight, supplemental and writer paths.
   Reload under the existing session and stream barriers before a decision.
4. Persist the last visited stream even when it produced no candidate. Resume
   after it and return to it after wrap. An idle sweep that fits in one batch
   needs no writer. A longer idle sweep writes one progress row per batch.
   Keep compare-and-swap progress and the worker's high-water check. The worker
   starts another receipt sweep at once when the finished sweep removed data. It
   ends the phase only after a payload batch and a receipt batch in a row find
   nothing. The payload sweep wraps onto protected rows, and one such page must
   not end the phase while receipts wait.

The index `idx_agent_delivery_inbox_retention_receipts` stays, because the
previous release still uses it.

Each batch that finds due work advances a checkpoint, including a batch that
only retains rows. Count that advance as committed work for continuation.

### Diagnostics

Report removed and retained counts after commit. Use bounded reasons: terminal,
permission, unsupported type, submission, effect, accounting and oversize.
Report the discovery source for deadlines. Reuse the worker snapshot and its
sample-limit signal. Never log keys, request data, SQL arguments or identities.

## REQ-PLATFORM-DELIVERY-RECLAMATION-004: Final decision for turns without a signal

Two gates refuse a turn without a matching signal. `allowEngineSignalCompletion`
handles tasks without a committed session route. The workflow owner guard runs
earlier and refuses the session that owns the route for the same reason. Before
this change both returned without a receipt. A later signal runs through `reconcileStepCompletionSignalLocked` without the original
delivery effect, so the terminal never settles.

At both gates, record `no_automatic_transition` for the original bound effect
through `recordDeliveryWorkflowNoOp`, with the evaluated step policy. This is the
actual decision for that turn. Add no outcome and no writer. Then use the
existing settlement path.

Record nothing for an undelivered entry prompt, clarification, a session that
does not own the route, cancellation, a step-load error or a signal whose step
entry could not be read. Record only for a closed turn. A native asynchronous
terminal can complete an open turn. Its later effect uses the same turn key and
`workflowEffectAlreadyApplied` would suppress it.

A late signal has no delivery effect, so the receipt cannot suppress it. A
signal that arrives between the check and the commit uses the same late path.
Keep the existing completion lock order. If the guarded write fails or loses its
policy comparison, leave the terminal protected as today.

This changes the missing-signal rule in
[settlement replay](delivery-settlement-replay.md). Other deferrals stay the same.
Do not repair historical terminals. They no longer hold other receipts, and
their original decision cannot be proved.

## REQ-PLATFORM-DELIVERY-RECLAMATION-003: Agent journal space

Keep the existing CompactIfNeeded acknowledgment path. Schedule a single
opportunistic check per reopened agentctl journal after successful instance
publication. process.NewManager opens the journal, classifies abandoned
dispatches and restores replacement admission before publication. None of
those operations, publishInstance, or backend readiness waits for compaction.
Do not start a fleet-wide directory scan. A surviving executor continues to
own its journal across backend restarts. A force-killed owner may retry on
the next validated reopen, even without a previous clean close.

Use manager lifetime cancellation and BeginOwnedOperation for the attempt.
Check every 30 seconds, at most 10 times. The journal must keep the same
transaction ID for one interval, and no foreground operation may be admitted.
An open agent stream alone does not defer. Cancel at CloseAdmission. Never call CloseAdmissionIfIdle to probe for idle time.
It closes admission. StopForTeardown and Journal.Close initiate no rewrite.
Inspection, fresh journals, live detach and failed publication are excluded.

Require a regular owner-matched file of at most 4 MiB, at least 512 KiB
reusable and at least half the file free. Use reusableJournalPageBytes,
excluding pending pages and outstanding reservations. These internal cutoffs target files below the effective ACK compaction threshold.
Skip if disk evidence is unavailable or capacity cannot cover the full
sibling copy plus existing reserves.

`Journal.ReclaimSmall` copies one read snapshot to the sibling `<journal>.reclaim`
while an already-admitted agent stream may continue; new foreground admissions
wait until the attempt releases them. It checks the snapshot against the 4 MiB
bound before copying any records and checks cancellation at every record. It
releases the snapshot, then takes the exclusive lock only if it is free. Under
that lock it compares the database handle, file identity and transaction ID
with the copy, and rechecks that only its own admission and agent streams remain.
A difference discards the candidate.

The candidate stays open and locked. It replaces the canonical file by rename
while the source is also open and locked, so no other process can own either
file in between. A failed rename leaves the source in use. Sync the directory
before the source closes. `journal.Open` compares the opened file with the
canonical path after it gets the lock. It reports a lock timeout for a replaced
file, because writes to that file would be lost.

Replace the source only when the candidate allocates less space. Skip when the
platform does not report allocated blocks, which excludes Windows. No detached
work may outlive the handle.

Only the holder of the journal lock may create or remove the sibling. It creates
the file exclusively and discards only the file that it still has open. An owner
that opens the journal for writing removes a leftover regular file after it gets
the lock, because no live owner can exist then. A failed removal does not stop
recovery. Repeated kills therefore leave at most one copy. Never remove another
name, a link or a directory.

Exercise abrupt process death before and after rename. A validated reopen
must find a complete file and must not promote a leftover sibling. Verify nested bucket sequences, keys, values and replay.
`agent_delivery_journal_reclaims_total` counts bounded outcomes, and
`agent_delivery_journal_reclaimed_bytes_total` counts released allocation.
Dormant files that never reopen remain outside this lifecycle.
