# ADR-2026-12-15-move-set-as-original-configuration: Let an explicit move option redefine a task's original session configuration

**Status:** rejected
**Date:** 2026-12-15
**Area:** backend, frontend, workflow
**Related requirements:** [One-off step setting overrides on advance](../specs/tasks/requirements/workflow-move-step-overrides.md)
**Amends:** Decision paragraph 1 of [ADR-2026-08-01-workflow-session-original-configuration](2026-08-01-workflow-session-original-configuration.md)

## Context

A task's original session records an immutable original effective
configuration. Workflow `restore_original` rules return the session to it. The
snapshot is immutable so that profile edits and provider events cannot change
what a running task restores.

A one-off move can change the original session's model, and that model stays
until something changes it. When a later step carries `restore_original`, it
returns the session to the profile's model. A user who chose a model for the
rest of the workflow then has to override the model again on that later move.

The startup capture also did not keep its documented order. A runtime model
override applied at startup, from a move override or a start-step session
rule, replaced the profile model before the snapshot was captured.

## Decision

1. A human move may set `set_as_original: true` together with `model` or
   `config_options`. After those values apply to the task's original session,
   Kandev replaces the same entries in the recorded original configuration.
   It keeps every other recorded value.
2. This explicit move option is the only way to change the snapshot after
   capture. Profile edits, provider events, runtime overrides, and workflow
   rules still never change it.
3. When the move's recipient is not the task's original session, Kandev leaves
   the snapshot unchanged and shows the existing session-configuration warning.
   Workflow rules act only on the original session, so changing another
   session's snapshot would have no effect.
4. The startup capture records the profile model, or the provider default when
   the profile names none, whenever a runtime model override drives the
   startup model.
5. `set_as_original` is a human-only field. `move_task_kandev` rejects it like
   the other session override fields.

## Consequences

- A user can make a chosen model the target of later `restore_original` steps
  with one checkbox on the move that sets it.
- The snapshot is no longer strictly write-once. Its writers are the startup
  capture and this explicit option.
- Start-step session rules no longer become a task's original model.
- The option applies to the original session only, so the form offers it only
  when the preview reports that session as the recipient.

## Alternatives Considered

- Task-level model pin that outranks workflow rules: rejected because it
  changes the meaning of `restore_original` for every workflow author.
- Re-override on each later move: kept as a workaround, but it requires
  knowing which later steps restore.
- Apply the option to whichever session receives the entry: rejected because
  workflow rules never read a non-original session's snapshot.

## Outcome

Rejected before release. Manual testing showed that the option only helps on
the task's original session, the only session `restore_original` reads, and
nothing else in Kandev can redefine that snapshot, including the chat model
picker. A move's model override now behaves like a chat model change: it stays
on the session, and a later `restore_original` rule undoes it. The original
snapshot stays write-once as
[ADR-2026-08-01-workflow-session-original-configuration](2026-08-01-workflow-session-original-configuration.md)
decides.

Decision 4 shipped as a fix to that ADR's documented capture order, not as a
new decision: when a runtime model override drives the startup model, the
capture records the profile's model or the provider default. Whether
`restore_original` should also work on sessions other than the original is
tracked in kdlbs/kandev#5945.
