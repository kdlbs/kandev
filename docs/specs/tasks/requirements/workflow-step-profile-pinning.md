---
status: draft
system: tasks
created: 2026-12-28
owners:
  - kandev
---

# Workflow Step Profile Pinning Requirements

## Overview

A task keeps the workflow agent profiles it started with, and a user can choose
a different agent for one step of that task when moving to it. The tasks system
owns this contract because it selects the session that executes each step.

Without pinning, editing a step's agent in Settings changes tasks in progress.
A later step that should continue the Implement conversation then starts a new
one, because the recorded session no longer matches the edited profile.

## Terminology

- **Pinned profiles:** The step agent profiles and workflow default profile
  recorded for one task, with each step's agent rules.
- **Step choice:** A profile selected for one step of one task during a move.
- **Baseline profile:** The profile a step uses without a step choice: the
  profile of a matching [agent rule](workflow-conditional-agent.md), then the
  pinned profile, or the workflow's current profile for an unpinned task.
- **First agent start:** The first admitted start of a workflow agent on a task.
  Creating or opening a task, preparing its workspace, waiting for capacity, and
  opening a separate agent tab are not agent starts.

## Requirements

### REQ-TASKS-WORKFLOW-PROFILE-PINNING-001: Pinned workflow profiles

**Intent:** Keep tasks in progress stable when shared workflow settings change.

**User story:** As a user, I want to edit a workflow's agents without changing
the agents or conversations of tasks already in progress.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.1:** At the first agent start, the
  system shall record the workflow default profile and the profile of every step
  without a session target. The starting session shall use the recorded values
  unless the caller named a profile for it.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.2:** When a workflow's step profile or
  default profile changes, a pinned task shall keep its recorded profiles. A
  later step targeting an earlier step's session shall continue that session
  under the existing lifecycle rules.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.3:** A task without a first agent start
  shall follow current workflow settings, including when a session was prepared
  or a start is waiting for capacity.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.4:** A task whose workflow agent started
  before this capability was installed shall keep following current workflow
  settings. Later starts shall not pin it, even after its sessions are deleted.
  If removed history prevents the upgrade from ruling out an earlier start, the
  task shall also stay unpinned.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.5:** Changes to prompts, step order,
  automation, session targets, and session start or end behavior shall continue
  to reach pinned tasks. A step added later shall use its current profile, then
  the pinned default.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.6:** When a pinned task changes
  workflow, the system shall record the destination's current profiles with that
  change. Returning to an earlier workflow shall record its current profiles.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.7:** Pins shall survive reload, restart,
  failed starts, and concurrent task updates. Concurrent first starts shall
  produce one record. Other tasks and workflow settings shall not change.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.8:** When a pinned profile is missing,
  disabled, or unusable, the system shall report the existing profile error. It
  shall not silently use another profile.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-001.9:** Step disclosures and move previews
  shall name the profile the task will use, not the edited workflow profile.

### REQ-TASKS-WORKFLOW-PROFILE-PINNING-002: Step choice during a move

**Intent:** Use a different agent for one task's step without editing the workflow.

**User story:** As a user, I want to pick Haiku for Implement on this task, so
that Implement and the steps continuing its session use Haiku.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.1:** The move options of a step
  that selects its own agent or uses the workflow default shall offer an Agent
  picker as the first field. Its first item shall be Workflow default, naming the
  baseline profile. A saved or selected choice shall state that it applies only
  to this task.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.2:** A step with a session target shall
  state in its outcome summary which step's or initial session it continues, and
  shall have no picker. A completing step without agent work shall have no picker.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.3:** Moving with a step choice shall
  save it for that task and step in the same operation as the move. The
  destination shall use it, subject to its session start behavior.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.4:** Later steps targeting that step's
  session shall continue the session created or reused with the choice.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.5:** The choice shall apply to later
  entries of that step until the user changes or resets it. A move that does not
  change the picker shall leave the saved choice unchanged.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.6:** Selecting Workflow default shall
  remove the choice when the user moves. A saved choice shall remain distinct from
  Workflow default, including when both name the same profile. Choices for other
  steps shall remain.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.7:** The system shall reject a missing,
  disabled, unauthorized, or executor-incompatible profile, and a choice for a
  step that cannot have one. Rejection shall leave the step and saved choices
  unchanged, and the open form shall keep the selection and show the error. The
  same outcome shall apply when the step's profile settings change while the
  move is being validated.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.8:** Changing the picker shall refresh
  the move preview. Before the move, nothing shall be saved or started.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.9:** Step choices shall work for pinned
  and unpinned tasks. Workflow settings and other tasks shall not change.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.10:** Fine-pointer, keyboard, and touch
  users shall have the same picker, Workflow default item, and error feedback. The desktop
  disclosure shall remain open while its picker is in use. Phone targets shall
  measure at least 44 CSS pixels, with content contained in the move options
  drawer opened from the next-step control or a task's actions.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.11:** New text and accessible names shall
  support every shipped locale.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.12:** Move options shall show, in order, the
  Agent picker when available, optional instructions, and a collapsed More options
  section with the clear-context and skip-prompt options. The section shall open
  when either option is selected. No text shall describe the agent choice as
  applying once.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.13:** One outcome line shall state whether the
  move starts a new session or continues a named step's session. Collapsed steps
  shall also name the agent. Expanded options shall omit that name when the picker
  shows it. Session, profile, model, and dispatch details shall stay hidden until
  the user activates an information control.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.14:** The picker shall omit profiles that cannot
  run on the task. If a selected profile becomes unavailable, it shall remain
  visible with an error that names it and asks for another agent.
- **AC-TASKS-WORKFLOW-PROFILE-PINNING-002.15:** The phone drawer shall be titled with the
  destination, such as Move to Implement. It shall show the outcome line directly
  above one full-width Move action and remain dismissible by its standard gesture,
  outside tap, and Escape.

## Existing contracts

- [Creation-time agent replacements](workflow-agent-overrides.md)
- [Session lifecycle](workflow-profile-session-lifecycle.md)
- [Move preview](workflow-move-preview.md)
- [Change workflow](change-workflow.md)
- [Design](../system-design/workflow-step-profile-pinning.md)
- [Implementation plan](../../../plans/workflow-step-profile-pinning/plan.md)

## Out of scope

- Pinning prompts, step order, automation, or session policies.
- Pinning tasks that started before the capability was installed.
- Freezing the contents of an agent profile, such as its model.
- Changing a step's agent without moving, or on a session-target step.
- The picker in the command palette, bulk moves, plugins, and MCP tools, and in
  direct moves that do not open move options. Those moves use a saved choice when
  one exists.
