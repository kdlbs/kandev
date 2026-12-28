---
status: current
system: agents
updated: 2026-12-28
requirements:
  - REQ-AGENTS-SESSION-CEILING-001
---

# Stale Ceiling Deferral Replacement System Design

## Purpose and boundaries

This design extends the
[session concurrency ceiling design](session-concurrency-ceiling.md). It covers
one case: the ceiling refuses a launch while the task already holds a different
deferred launch. A task has one deferral slot.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-SESSION-CEILING-001` (criteria 4 and 16) | [Replacement](#replacement), [Failure and recovery](#failure-and-recovery) |

## Replacement

```text
refused launch
  -> deferCeilingRefusal finds a different stored launch
  -> release the task admission lock
  -> evaluateCeilingDropReasons(stored launch)
  -> drop reason found: claim, settle, clear, store again
  -> any other result: ErrCeilingLaunchConflict, stored launch unchanged
```

The check is the one the retry sweep uses, so a refused launch removes the
records that the sweep would drop, such as a superseded workflow entry or a
deleted session, and no others. Only the claim owner can add a workflow binding
to a claimed record. The claim matches the exact record and uses
the replay claim key. A replay or Send Now that owns the record therefore wins.

`dropCeilingDeferral` settles the automation run and the Office caller of the
stale launch before it clears the record. That settlement calls other systems,
so it runs outside the task admission lock. Session-open recovery already owns
the lock when it defers. It keeps the conflict and leaves a stale record to the
sweep.

## Failure and recovery

- A read failure during the drop check is uncertainty. The stored launch stays and
  the new caller receives the conflict.
- A failed settlement or clear keeps the stored launch, releases the claim, and
  returns the conflict. The sweep retries the drop.
- If a concurrent writer changes the slot, the new launch reads it again and
  applies the same rules to the current record. It makes three
  attempts in total. After the last one, the caller receives the conflict if a
  different launch holds the slot. If the last write was lost, the caller
  receives a write failure instead, because nothing is known to be queued.
- A process exit between the clear and the new write loses the new launch. An
  exit before its first write has the same effect.

## Observability

The drop log names the stale launch and its drop reason, the same one the retry
sweep records. The
conflict warning appears only when the stored launch stays.
