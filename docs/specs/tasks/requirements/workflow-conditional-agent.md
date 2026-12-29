---
status: active
system: tasks
created: 2026-12-28
updated: 2026-12-29
owners:
  - kandev
---

# Conditional workflow step agent

## Overview

A workflow author can choose a step's agent according to the agent that started
the task. The main use is adversarial review: a task started with Codex is
reviewed by Claude, and a task started with Claude is reviewed by Codex, in one
shared workflow. The tasks system owns this contract because it owns workflow
definitions and step recipient selection. The agents system owns the profiles.

## Terminology

- **Initial agent:** The agent family of the first workflow session whose agent
  ran on the task. It does not change for the life of the task. Sessions that
  were only prepared, launches that failed before the agent ran, and separately
  opened tabs do not count.
- **Agent family:** The agent product, such as Codex or Claude, regardless of
  profile, model, or mode. Dynamic is its own family.
- **Agent rule:** One pair of an initial agent family and the profile to use.
- **Normal agent:** The agent the step uses without rules: the task's
  replacement for that step, the step's fixed profile, the workflow default, or
  the current session, in the existing order.
- **Step choice:** An agent picked for one step of one task during a move, as
  defined by [step profile pinning](workflow-step-profile-pinning.md).
- **First step:** The step the task occupied when its initial agent began to run.
- **Agent override:** One conditional session option that changes the settings of
  an agent family on a step.

## Requirements

### REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001: Select the step agent from the initial agent

**Intent:** One workflow gives each task a reviewer that differs from its author.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.1:** When a task enters a step and
  one rule names its initial agent family, the step shall run with that rule's
  profile. Any profile of the named family shall match.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.2:** When no rule names the initial
  agent, or the initial agent or first step is unknown, the step shall behave
  exactly as if it had no rules. This includes a completing step without agent
  work, which shall keep the current conversation. The initial agent is
  unknown until an agent runs, and stays unknown for tasks whose first session
  predates this feature.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.3:** Rules shall always compare with
  the initial agent, not the previous step's agent. Later sessions, primary
  changes, profile edits or deletion, and restarts shall not change the result.
  Opening a task without running its agent shall not affect the result.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4:** A task's first step shall use
  its normal agent, including when the task returns to it or is transferred to
  an equivalent step in another workspace. Rules never choose the initial agent.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.5:** The selected profile shall
  follow the step's existing session start policy and the source step's end
  policy. Automatic moves, manual moves, manual starts, recovery, and primary
  selection shall agree on the profile, and moves shall agree on the session.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.6:** A matching rule shall take
  precedence over a task's workflow agent replacement. The replacement shall
  still apply as the normal agent when no rule matches. A step choice shall take
  precedence over a matching rule until the user resets it. The move options
  shall name the matching rule's profile as Workflow default.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.7:** Entry shall fail with a visible
  error, before the source session changes, when several rules could apply, when
  the selected profile is missing or outside the workspace, or when it is
  disabled and entry needs a new session. An existing session shall stay usable
  after its profile is disabled, as the
  [disable contract](../../agents/requirements/profile-disable.md) requires.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.8:** The step move preview shall show
  the same profile, session choice, and source-session outcome as the move, and
  report an unavailable profile, without changing any state. This includes a move
  to another workflow.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.9:** If the selected agent fails to
  launch after entry, the error shall appear on its session with the existing
  recovery actions. Kandev shall not start another agent instead. The source
  session shall keep its conversation and the state set by its end policy.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.10:** A task with pinned workflow
  profiles shall keep the rules its steps had when they were pinned. Later rule
  edits shall apply to tasks that are not pinned and to steps added afterwards.
  Moving a pinned task to another workflow shall record that workflow's rules.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.11:** An agent on the task's first
  step shall be able to signal that the step is complete, whether or not that
  step has rules.

### REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002: Configure agent rules

**Intent:** Authors can read and edit the choice where they already pick the agent.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.1:** The step editor shall let an
  author add, change, and remove rules directly below the step's agent selector.
  The selector shall remain the choice for tasks that match no rule. Saved rules
  shall survive reload.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.2:** Family choices shall come from
  configured agent profiles. A family can appear in one rule per step. When all
  families are used, adding another rule shall be unavailable.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.3:** A saved rule whose family or
  profile is no longer available shall stay visible, be marked unavailable, and
  remain editable and removable.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.4:** Rules shall be mutually exclusive
  with an explicit session target and with conditional session options. The
  editor shall withhold the conflicting choice and explain why, only while the
  conflict exists. While a step has agent rules, its agent picker shall leave out
  the conversation choices and state how to get them back. Saving a conflict,
  an incomplete rule, or a duplicate family shall be rejected without a partial save.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5:** Desktop and phone users shall have
  the same capabilities by keyboard and touch. Phone targets shall be at least
  44 pixels, with no horizontal page overflow. Read-only synced workflows shall
  display rules without allowing edits.

### REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-003: Preserve rules when workflows are copied

**Intent:** Shared workflows keep their reviewer choices without guessing.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.1:** Duplicating a workflow or cloning
  a workspace shall preserve rules. A clone shall apply its existing profile
  eligibility checks to rule profiles.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.2:** Export shall describe each rule's
  profile with the existing portable profile descriptor. Readers that do not
  support rules shall reject the document rather than drop the rules.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.3:** Import shall bind each rule to a
  matching local profile. When none matches, import shall omit that rule and
  show a warning naming the workflow, step, and initial agent.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.4:** Repository sync shall follow the
  existing safe failure behavior: a missing or ambiguous rule profile shall
  leave that workflow unchanged and report the reason.

### REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004: Show customized step settings

**Intent:** Authors can review a step without opening settings groups.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.1:** While a step has agent overrides, its
  panel shall list each agent family and the settings it receives next to the
  agent choice.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.2:** Step settings shall list only the options
  that differ from a new step, each with its controls, or state that all are defaults.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.3:** One searchable menu shall offer the options
  that the step does not use and that can apply to it. Adding an option shall give it a
  working value, and removing an option shall restore its default.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.4:** Each step in the workflow overview shall show
  its agent, whether it starts automatically, and its customized settings as text.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-004.5:** Step settings and the overview shall meet the
  keyboard, touch target, overflow, and read-only requirements of
  AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-002.5.

### REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-005: Read and edit the workflow as a flow

**Intent:** Authors can see where tasks go and change common step properties in place.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.1:** The overview shall show every configured move
  between steps with its trigger, including moves backward and past the next step. A step
  without a move to the next step shall read as manual.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.2:** On phones, the overview shall stack the steps
  and describe other moves as text. Selecting a step shall bring its settings into view.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.3:** Selecting the step name shall edit it in place.
  Enter shall keep the change, Escape shall discard it, and focus shall return to the name.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.4:** The step header shall let an author make the
  step the start step, following [start selection](workflow-start-selection.md).
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.5:** Moves shall be edited in one list that names
  each trigger and destination. An author shall be able to change the trigger of a move
  without recreating it.
- **AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-005.6:** Empty step instructions shall take one row
  that opens the editor with the cursor in it. An open editor shall stay open when cleared. A
  read-only workflow shall show that the step has no instructions.

## Out of scope

- Matching a specific profile or model, or the agent of a previous step.
- Matching the concrete agent that a Dynamic initial agent routed to.
- Conditions on anything other than the initial agent.
- Rules for workflow defaults, code-review actions, or Office participants.
- Evaluating rules in the task creation dialog, whose previews keep showing
  each step's normal agent.

## Related contracts

- [Workflow agent replacements](workflow-agent-overrides.md)
- [Conditional session settings](workflow-session-settings.md)
- [Portable profile matching](workflow-portable-profile-matching.md)
- [Workflow move preview](workflow-move-preview.md)
- [Step profile pinning](workflow-step-profile-pinning.md)
- [System design](../system-design/workflow-conditional-agent.md)
