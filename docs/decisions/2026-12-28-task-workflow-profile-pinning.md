# ADR-2026-12-28-task-workflow-profile-pinning: Pin workflow profiles when a task first starts

**Status:** proposed
**Date:** 2026-12-28
**Area:** backend, frontend, workflow

## Context

Tasks read step agent profiles from live workflow settings. Editing a step while
a task runs changes its later routing and breaks reuse of the earlier step's
session. Users also need a different agent for one step of one task.

## Decision

Record the workflow's step and default profiles on the task at its first admitted
agent start. Store them separately from explicit per-task choices, and resolve
explicit choice, then pinned profile, then live settings for unpinned tasks.
Only agent profiles are pinned. Other workflow edits still reach the task.

Accept a profile choice as a separate durable field on a move. Save it in the
existing `workflow_agent_overrides` record. This preserves the
[move options decision](2026-08-13-workflow-move-overrides.md): `entry_options`
stay one-shot and never carry a profile.

Tasks that started before the upgrade remain unpinned. A durable eligibility
value on each task records this, because session rows can be deleted. When removed
history is ambiguous, the task stays unpinned.

## Consequences

Settings edits no longer interrupt tasks in progress. They also no longer repair
them: a pinned task with an unusable profile needs a step choice. A pinned task
can differ from the workflow shown in Settings, so task surfaces must show the
effective profile. Two routing records require one shared resolver.

## Alternatives considered

- **Infer eligibility from sessions at start:** deleting old sessions would pin a
  task that must stay live.
- **Pin at task creation:** backlog tasks would miss intended settings changes.
- **Pin each step on entry:** later steps would still change during the task.
- **Pin the whole workflow:** prompt and automation fixes would not reach tasks.
- **Write pins into the override map:** explicit choices and Workflow
  default would lose their meaning.
- **Reuse a binding despite a changed profile:** only session-target steps would
  be fixed, and re-entering Implement would still switch agents.
- **Put the profile in `entry_options`:** the next entry would lose the choice.
