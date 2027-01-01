# ADR-2026-12-31-continue-steps-that-stop-early: Prompt Again When a Step Stops Early

**Status:** proposed
**Date:** 2026-12-31
**Area:** backend, frontend, workflow

## Context

[ADR 0015](0015-explicit-completion-signal-for-auto-advance.md) made a step wait for
an explicit completion signal. It accepted stuck steps as the failure mode, because a
person can recover them in one click. Workflows that run without a person watching
have no such recovery. One implementer ended two turns within a minute each, with
work outstanding and no blocker.

## Decision

A signal-gated step can opt in to continuation. When its agent ends an ordinary turn
without the signal and nothing is pending, Kandev prompts the same session again, up
to a limit. Then it asks the task's initial agent, or leaves the step to the user.

Continuation only sends a prompt. It never records a signal or moves the task, so ADR
0015 still decides when a step is complete. The default is off.

## Consequences

- Autonomous steps recover without a supervising agent.
- A session that cannot progress uses up to the limit in extra turns.
- An agent that answers the user mid-step is also prompted. The prompt tells it to ask
  the user when told to pause, and an open question blocks continuation.

## Alternatives considered

- **Subscriptions set on a workflow step:** `settled` also fires on proper completion,
  so a supervising agent would spend a turn on every success.
- **Prompt guidance only:** kept as well, but it cannot recover an agent that ignores it.
- **Advance the step after the limit:** rejected. Unfinished work would reach review.
