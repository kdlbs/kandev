---
status: active
system: tasks
created: 2026-12-14
owners:
  - kandev
---

# One-Off Step Setting Overrides on Advance Requirements

## Overview

When a user advances a task to another workflow step, Kandev applies that
step's durable settings. The existing one-time move options can reset context,
skip the step prompt, and append instructions. They cannot change the agent
profile, model, or other session settings for one advance.

A user who wants a different model for one auto-starting step has three
partial options. They can edit the workflow, which changes every later task.
They can hand off, which changes the agent without advancing. They can advance
and then switch the model, but by then the auto-started turn is already
running on the step's model.

These requirements extend the existing one-time move options with step-level
session settings. A human can then advance once with a different agent
profile, model, agent options, session mode, plan mode, or auto-start choice.
The workflow definition does not change.

The base move-option contract (reset context, skip step prompt, instructions,
transports, and exactly-once consumption) stays in
[`workflow-step-move-overrides`](../../workflow-step-move-overrides/spec.md).
This document adds fields and precedence rules on top of it.

## Terms

- **Entry override:** One optional field of a move's `entry_options` object
  that replaces a target step's durable setting for this one entry.
- **Recipient session:** The session that receives the target step's entry
  actions and prompt after Kandev applies profile routing.
- **Step default:** The value the target step would apply with no entry
  override. This includes task-level workflow agent replacements and the
  workflow default profile.
- **Human move surface:** The workflow stepper, the chat and passthrough
  next-step controls, the single-task **Move to** step menus and their **Move
  with options** forms (sidebar and task switcher context menus, the command
  palette, and the phone task sheets), the task move HTTP endpoint, and the
  WebSocket task move action.

## Requirements

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001: Override fields

**Intent:** Change the agent and session settings for one advance without
editing the workflow.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1:** A human move's
  `entry_options` shall accept these optional fields in addition to
  `reset_context`, `instructions`, and `skip_step_prompt`: `agent_profile_id`,
  `model`, `config_options` (a map of agent option ID to value),
  `session_mode`, `plan_mode` (true or false), and `auto_start` (true or
  false).
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.2:** An omitted field shall leave
  the step default in effect. `plan_mode: false` and `auto_start: false` shall be
  explicit overrides, distinct from omission.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.3:** No move shall change the
  target step, the workflow, the task's workflow agent replacements, or the
  agent profile definition.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.4:** Kandev shall consume the new
  fields once, at the same point as the existing entry options. This covers
  direct moves and WIP-queued moves that are admitted later.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002: Agent profile override

**Intent:** Let one advance run on a different agent profile.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.1:** With `agent_profile_id` set,
  the step entry shall route to that profile. It takes precedence over the
  task's workflow agent replacement, the step's fixed profile, the step's
  session target, and the workflow default profile.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.2:** Kandev shall create, reuse,
  or switch to the recipient session through the existing fixed-profile session
  routing. It shall apply the target step's session start and end policies, or
  their defaults when the step has none.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.3:** The resulting session shall
  persist after the move, like a session created by a fixed-profile step. Later
  steps shall route by their own settings.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.4:** An unknown or disabled
  profile, or one scoped to a workspace other than the task's, shall reject the
  move before the task changes, and the move preview shall reject it the same
  way. When the task, its session or its workspace selects an executor, the
  overridden profile shall also be checked against that executor before the
  task changes, as a workflow change checks a replacement profile; otherwise
  the launch checks it against the executor it resolves. The destination credential and executor preflight shall check the
  overridden profile. When the task has no session and the entry will start
  one, the executor admission and managed credential checks shall run for the
  task's launch executor before the task changes.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002.5:** If Kandev cannot prepare the
  overridden profile's session at entry, it shall not run the step on another
  profile. The previous session shall stay recoverable, matching
  AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.3.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003: Model and agent option override

**Intent:** Change the model or agent options for one advance, before the entry
prompt runs.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.1:** With `model` or
  `config_options` set, Kandev shall apply the values to the recipient session
  before it dispatches the step's auto-start prompt. This also applies when the
  recipient session is new.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.2:** For this entry, the override
  shall replace any matching `configure_session` rule on the target step.
  Unnamed settings shall keep their current values.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.3:** Kandev shall store applied
  values as durable session runtime overrides, as the chat model selector does.
  They shall stay active after the task leaves the step, until a later step
  rule or the user changes them.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.4:** When a model or option cannot
  be applied, the step shall still enter. The session shall show the existing
  session-configuration warning that names the setting, including when the
  step or session cannot be read before launch. Kandev shall not roll
  back the move or redeliver the prompt.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.5:** Kandev shall reject `model`,
  `config_options`, and `session_mode` before the task changes when the
  recipient is a CLI passthrough session. Kandev shall reject every field in
  AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1 except the existing three for an
  Office task, whose agent and settings come from its assignee. The recipient
  follows routing: the profile override, then a step session target that
  names an existing session, then the task's workflow agent replacement, then
  the step's own profile, then the current session. Kandev shall also reject
  `session_mode` when the task has no agent session, because a first start
  uses the profile's mode.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003.6:** Kandev shall reject
  `config_options` whose keys are equal after surrounding whitespace is
  trimmed.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004: Entry behavior overrides

**Intent:** Override the step's session mode, plan mode, and auto-start for one
advance.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.1:** `session_mode` shall replace
  the step's `set_session_mode` action for this entry, or add one when the step
  has none.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.2:** `plan_mode: true` shall
  enable plan mode for this entry. When the step has no `enable_plan_mode`
  action of its own, its prompt was not written for planning, so the entry
  prompt shall also carry Kandev's default planning instructions.
  `plan_mode: false` shall turn plan mode off for this entry. This suppresses
  the step's `enable_plan_mode` action and clears plan mode that the session
  carries from an earlier step or from the chat. Plan mode a move turns on
  shall show in the chat input as it does for a step that enables plan mode.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.3:** `auto_start: true` shall start
  an agent turn on entry with the normal step prompt composition. This includes
  steps that do not auto-start. `auto_start: false` shall not send the step
  prompt. Instructions shall follow the existing path for a step without
  auto-start: they are queued to the recipient session and delivered as their
  own turn once that session is idle. A move that switches to another session
  starts that agent with the step prompt, even on a step that does not
  auto-start, unless `auto_start` is false.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.4:** When `skip_step_prompt` is set
  without instructions, Kandev shall start no turn, even if `auto_start` is
  true. The existing skip semantics take precedence over a forced start that
  has no prompt.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.5:** The existing recipient rule
  shall use the effective auto-start after overrides. A move with agent-facing
  options shall be rejected without changing the task when it has neither an
  existing session nor an entry that starts an agent. A skipped step prompt
  without instructions does not start an agent.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004.6:** When a task waits on a
  dependency with a recorded start-when-unblocked request, a move's entry
  options shall apply to that deferred start. A profile or plan mode override
  replaces the value in the stored request, and the remaining options apply as
  they do to any first start. A later move while the task still waits shall
  replace the earlier move's options. Kandev shall consume the options once,
  when the deferred start launches. A deferred start shall use only the options
  of the move that was pending when it began, and a failed launch shall restore
  them unless a later move replaced them. A move whose entry starts no agent
  shall cancel the deferred start when the task unblocks, including when the
  unblocked entry resumes through a pending WIP queue promotion. When a later
  move commits after a deferred start began, that start shall neither return
  the task to its earlier step nor create a session. It shall hand the start to
  the current entry.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005: Human-only surfaces

**Intent:** Keep agents from changing their own profile or model through a move.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.1:** The task move HTTP endpoint
  and the WebSocket task move action shall accept every field in
  AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.2:** `move_task_kandev` shall
  reject a call that sets any field in AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001.1
  except the existing three. The validation error shall name each rejected
  field, and the task shall not change. The existing `reset_context`,
  `instructions`, `skip_step_prompt`, and legacy `prompt` behavior shall remain
  unchanged.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005.3:** A misspelled or unknown
  field shall still fail closed on every surface.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006: Options form and preview

**Intent:** Let users choose overrides where they advance, and show the effect
before they submit.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.1:** The shared move options form
  in the stepper, chat, and passthrough next-step surfaces, and in the
  single-task **Move to** step menus and **Move with options** forms, shall
  show the move preview and a
  collapsed **Step settings** section below the existing options. It shall
  contain an agent profile selector, the shared model and agent-option
  selector, a session mode selector, and **Plan mode** and **Start agent**
  On/Off switches.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7:** Each control shall open on
  the value the entry would use if that control were not overridden, given the
  other overrides already chosen. The agent profile shows the predicted
  recipient profile. The model, options, and mode show the recipient session's
  predicted settings after entry, including a model chosen earlier in the chat
  and the step's own session rule. Plan mode and Start agent show whether the
  entry would turn plan mode on and send the step prompt. When **Start agent**
  is forced On for a task with no session, the profile and model show what
  that start uses. When the preview cannot predict a value, the control shall
  show **Step default**.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.2:** The model, agent-option, and
  mode choices shall come from the capability data of the agent that will
  receive the entry. That is the overridden profile when one is selected and
  the predicted recipient otherwise. Changing to a profile of another agent
  shall clear the model, option, and mode selections.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.3:** The existing move preview
  shall reflect the selected overrides. This includes the predicted recipient
  session, the effective model and options, plan mode, and whether a turn
  starts. A turn does not start when the entry reuses a started session that
  already received a prompt and composes no prompt text: the step has no
  prompt, the move has no instructions, the workflow has no prompt, and plan
  mode stays off. It shall also report the defaults that
  AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.7 displays.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.4:** The form shall submit only
  values that differ from the displayed default. Choosing the default value
  shall send no override, including when another choice later changes the
  default to the chosen value. A form with no overrides selected shall submit the
  same payload as today. A move requested before changed settings settle with
  the preview, from any surface and whether or not the section is expanded,
  shall wait and send the settled values. The direct **Move here** and
  next-step actions shall stay available without opening the form.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.5:** On touch devices, the section
  shall open in the existing Drawer as one column, with 44-pixel touch targets
  and no document-level horizontal scrolling. All copy shall be localized in
  every supported locale.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.6:** The form shall hide the
  session mode, model, and option controls for passthrough recipients, the
  session mode control when the task has no agent session, and the whole Step
  settings section for Office tasks.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.9:** Each control whose value
  differs from its displayed default shall be marked in amber and show a reset
  icon button named **Use step default** that returns it to the default. The
  section header shall count changed controls, one per control, and show
  **Reset all** while any control is changed. **Reset all** shall return every
  control to its default.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006.10:** When **Start agent**
  defaults to On only because the move switches to another agent session, the
  control shall say so.

### REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007: Original session configuration

**Intent:** Keep **Restore original** returning to the settings the
conversation started with, and **Restore user settings** returning to the
user's own chat choices. A move's model override is a workflow write: it stays
on the session, and neither restore treats it as a starting value or a user
choice.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.1:** When a conversation starts
  with a runtime model override, from a move override or a start-step session
  rule, its recorded starting configuration shall hold the profile's model and
  options, or the provider's pre-selection model when the profile names none,
  not the override.
- **AC-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007.2:** A move's model and agent
  options shall not be recorded as the user's manual settings, so a later
  **Restore user settings** step returns the conversation to the user's latest
  manual choice, not to the move's model.

## Out of scope

- Overrides on `move_task_kandev` and other agent-initiated moves.
- Overriding the step prompt text itself. Users can combine
  `skip_step_prompt` with `instructions` for that.
- Session target, profile session start or end policy, WIP limit, transitions,
  completion behavior, auto-archive, review runs, and Office participant runs.
- Executor, credential, MCP server, or permission configuration overrides.
- Reverting a model or option override when the task leaves the step.
- Saving overrides as workflow defaults or user preferences.
- Bulk moves and automatic workflow transitions.

## Related documents

- [Workflow step move overrides](../../workflow-step-move-overrides/spec.md)
- [Workflow stage moves](workflow-stage-moves.md)
- [Workflow session settings](workflow-session-settings.md)
- [Task workflow agent overrides](workflow-agent-overrides.md)
- [Workflow move preview](workflow-move-preview.md)
- [ADR-2026-12-14-workflow-move-session-overrides](../../../decisions/2026-12-14-workflow-move-session-overrides.md)
