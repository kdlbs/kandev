# ADR-2026-12-14-workflow-move-session-overrides: Allow one-off profile and session settings on human workflow moves

**Status:** accepted
**Date:** 2026-12-14
**Area:** backend, frontend, workflow
**Related requirements:** [One-off step setting overrides on advance](../specs/tasks/requirements/workflow-move-step-overrides.md)
**Supersedes:** Amendment 2026-09-01, first bullet, of [ADR-2026-08-13-workflow-move-overrides](2026-08-13-workflow-move-overrides.md)

## Context

The 2026-09-01 amendment removed `agent_profile_id` from move entry options.
A profile change creates a durable session, so its effect outlives the move.
The amendment also ruled out per-move model selection.

Users still need to advance into an auto-starting step on a different agent or
model. Today they have three options: edit the shared workflow, hand off
without advancing, or switch the model after the step's first turn has already
started.

## Decision

1. Extend the existing typed `EntryOptions` with `agent_profile_id`, `model`,
   `config_options`, `session_mode`, `plan_mode`, and `auto_start`. Apply them
   through the existing transient `OverlayStep` copy. The durable step is never
   written.
2. Accept that an overridden profile creates or reuses a durable session. This
   is the same result as entering a fixed-profile step. The move is one-off
   because it does not change the workflow or the task's workflow agent
   replacements; the session it routes to persists.
3. Store a model or agent-option override as the recipient session's durable
   runtime override, the same storage the chat model selector uses. It is not
   reverted on step exit.
4. The overridden profile takes precedence over the task replacement, the step
   profile, the session target, and the workflow default for that entry only.
5. Accept the new fields only from human move surfaces (stepper, chat and
   passthrough controls, HTTP, and WebSocket). `move_task_kandev` rejects them,
   so an agent cannot choose its own successor profile or model through a move.
   Active-turn `PendingMove` records therefore never carry them, and no
   migration is needed.

## Consequences

- One move contract and one form cover both prompt and session overrides.
- A profile override can add a session tab, as a fixed-profile step does. The
  preview shows that before the user submits.
- A model override persists after the step. The form copy says so, and a later
  `configure_session` rule can restore the original configuration.
- The workflow step model gains one transient, non-serialized marker. A durable
  fixed profile and a move-supplied profile therefore resolve differently
  against task replacements.

## Alternatives considered

- **Revert model overrides on step exit.** Rejected by the user. It also needs
  new per-step snapshot state and exit-time reapplication.
- **Allow agents to set these fields.** Rejected for now. Agent-chosen profile
  or model changes need their own authorization and cost policy.
- **Add a separate "advance with settings" endpoint.** Rejected for the same
  reason as in the 2026-08-13 ADR: the destination and its options belong to
  one request.
