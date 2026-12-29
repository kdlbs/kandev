# ADR-2026-12-28-delivery-expiry-past-protected-evidence: Expire delivery receipts past protected evidence

**Status:** accepted
**Date:** 2026-12-28
**Area:** backend, protocol

## Context

The [checkpoint decision](2026-10-05-backend-delivery-retirement-checkpoints.md) removes an event only as part of an unbroken eligible prefix.
One protected event therefore keeps every later receipt in its stream.
In a measured database 3,882 terminals had no workflow receipt, and unretired spans held 6.4 million positions.
Of those receipts, 5,887,442 already met the individual age, type, identity and submission checks.
The rows that needed protection used 578 MiB with all indexes, compared with 5.71 GiB after prefix cleanup.

## Decision

Keep `retired_sequence` as the replay checkpoint. It means that every sequence at or below it is closed to replay.
It no longer means that every row at or below it was deleted.

Advance the checkpoint one projected, replay-expired position at a time.
Delete the position when its own proof passes. Otherwise retain its row and effects as protected evidence and continue.
Stop only at a position that time or pending cleanup can still change: a missing or unprojected event, an event inside the replay window or the payload grace, or a payload waiting for compaction or batch capacity.

Judge each event by its own proof. An unsettled terminal protects itself and its submission. It does not protect unrelated nonterminal output.
Retained rows stay until session deletion. Their payloads remain subject to ordinary compaction.
Keep the column, the hash format and retention format 1.

## Consequences

One stuck event costs one row instead of the rest of its stream.
A replay at or below the checkpoint returns the existing expired result, including for a retained row.
Settlement and recovery use the retained terminal, effect, submission and cursor. They do not depend on nonterminal receipts.
Absence below the checkpoint no longer proves which rule removed a row. Aggregate retained and removed counts must be reported at commit.
Code must not use the checkpoint alone as proof of settlement.
The supported rollback binary must pass a test against a database with retained rows below the checkpoint. If it fails, stop and add a format transition before release.

This decision replaces the contiguous-eligibility rule in the checkpoint decision. Its other rules remain in force, including the prohibition on inferred outcomes.

## Alternatives considered

- Keep the prefix rule and release each blocker type separately: every new protected event type can pin streams again.
- Store old receipts in compressed blocks: saves 3.57 GiB in a trial but keeps evidence that is already outside the replay window, and adds a second reader format.
- Add a separate expiry column: needs a second checkpoint in every reader without a different replay result.
- Write a workflow outcome for old terminals: invents a decision and still leaves other blocker types.

## Related records

- [Requirements](../specs/platform/requirements/automatic-delivery-reclamation.md).
- [System design](../specs/platform/system-design/automatic-delivery-reclamation.md).
- [Barrier decision](2026-10-10-delivery-event-retention-barriers.md).
