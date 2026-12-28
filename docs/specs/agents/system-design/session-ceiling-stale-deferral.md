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
  -> validateCeilingEntry(stored launch)
  -> superseded or permanently unavailable: claim, settle, clear, store again
  -> any other result: ErrCeilingLaunchConflict, stored launch unchanged
```

The check is the one the retry sweep uses, so a refused launch never removes a
record that the sweep would keep. The claim matches the exact record and uses
the replay claim key. A replay or Send Now that owns the record therefore wins.

`dropCeilingDeferral` settles the automation run and the Office caller of the
stale launch before it clears the record. That settlement calls other systems,
so it runs outside the task admission lock. Session-open recovery already owns
the lock when it defers. It keeps the conflict and leaves a stale record to the
sweep.

## Failure and recovery

- A read failure during validation is uncertainty. The stored launch stays and
  the new caller receives the conflict.
- A failed settlement or clear keeps the stored launch, releases the claim, and
  returns the conflict. The sweep retries the drop.
- If a concurrent writer changes the slot, the new launch reads it again and
  applies the same rules to the current record. It makes three
  attempts in total. After the last one, the caller receives the conflict.
- A process exit between the clear and the new write loses the new launch. An
  exit before its first write has the same effect.

## Observability

The drop log names the stale launch with reason `ceiling_superseded`. The
conflict warning appears only when the stored launch stays.
