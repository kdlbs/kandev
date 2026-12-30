---
status: active
system: tasks
created: 2026-08-31
updated: 2026-12-29
owners:
  - kandev
---

# Workflow Step Profile Session Lifecycle Requirements

## Overview

The task system selects the task session that executes each workflow step.
It owns this contract because a step's recipient determines task-session ownership.
Each step chooses three related settings:

- The initial agent, an earlier step's agent session, or an agent profile.
- How the step obtains a session when it starts after a profile switch.
- What happens to its session when the workflow leaves it for another profile.

These settings let one workflow continue context for repeated work and use a
fresh conversation for independent work.

## Terminology

- **Profile switch:** A workflow transition that changes the effective agent
  profile.
- **Start behavior:** The destination step chooses whether to reuse an available
  session or start a new session.
- **End behavior:** The source step chooses whether to complete or park its
  session.
- **Parked session:** A nonterminal session whose runtime is stopped. Its
  conversation remains available.
- **Profile re-entry:** A profile switch to an agent profile that already has a
  session on the task.

Inspection of parked sessions and deferred destination launches is specified in
[queued session ownership](queued-session-ownership.md). Selecting a conversation
for reading is not a workflow re-entry or an explicit request to execute it.

## Requirements

### REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001: Configurable step profile-session lifecycle

**Intent:** Let a workflow author configure each step's conversation boundary
with a conversation-preserving default and explicit completion when required.

**User story:** As a workflow author, I want each step to define how its session
starts and ends, so repeated stages use the intended context.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.1:** When a profile-only destination step selects
  **Reuse an available session**, Kandev shall reuse the newest eligible
  nonterminal session for that profile. When no session is available, Kandev
  shall create a new session. Explicit targets use requirement 002's exact
  conversation selection rules.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.2:** When a destination step selects
  **Start a new session**, Kandev shall create a fresh conversation. It shall not
  reuse another session for that profile.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.3:** When a source step selects
  **Complete the session**, Kandev shall complete its session during a profile
  switch. Kandev shall not automatically reuse that completed session later.
  Explicit conversation follow-ups follow
  [task completion](task-completion.md), without changing workflow ownership.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.4:** When a source step selects
  **Park the session**, Kandev shall stop its runtime and keep the session
  nonterminal. The conversation shall remain available for reuse or manual
  follow-up. If the deliberate stop closes the agent stream, Kandev shall not
  present the parked session as a failed recovery.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.5:** For existing profile-only steps,
  consecutive steps with the active session's profile shall keep that session
  when the destination uses the default or **Reuse an available session** start
  behavior. A profile-only destination with **Start a new session** shall
  always create a fresh conversation, even when its profile matches the active
  session. Explicit initial-session and earlier-step targets follow requirement
  002, including fresh conversations with the same profile.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.6:** When Kandev parks a session
  during a profile switch, its completion or stopped event shall not repeat
  transition actions for the destination step.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.7:** When a workflow step is saved,
  reloaded, exported, imported, or synchronized, its start and end settings
  shall round-trip. Missing or invalid values shall use **Reuse an available
  session** and **Park the session**. An explicitly saved **Complete the
  session** value shall remain selected and shall retain its completion
  behavior.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.8:** When an author edits a mutable
  workflow, one step selector shall show the recipient, a search field, and the
  choices. A setting below the choices shall state the current start and end
  behavior. That setting shall remain
  visible while the choices scroll or search has no results. It shall present separate **When this
  step starts** and **When this step ends** choices with visible explanations.
  For a new or unset step, **Park the session** shall be selected by default on
  desktop and phone surfaces.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.9:** When the selector shows an agent
  profile, it shall show the same agent logo used by the new-task profile
  selector. The workflow-default choice shall use the generic agent icon.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.10:** When a synchronized workflow is
  read-only, Kandev shall show the selected profile and both lifecycle settings.
  It shall not allow changes.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.11:** When Kandev cannot prepare the
  destination session or record a parked switch, it shall stop the switch. The
  current session shall remain recoverable, and Kandev shall show the error.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.12:** Changing one step's start or end
  setting shall not change another step's settings. A workflow can use all four
  start-and-end combinations.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.13:** On a phone viewport, the
  selector shall use a touch-sized trigger and an inset bottom drawer. The
  drawer shall have one scroll region, safe-area spacing, keyboard-safe
  navigation, and no document-level horizontal overflow.

- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.14:** If destination validation rejects an automatic transition after a turn completes, the current conversation shall accept another message without cancellation. The workflow step and primary session shall remain unchanged. This recovery shall not stop a newer turn or reopen a terminal session. Desktop and phone shall receive the recovered session state through the existing update channel.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.15:** A replay of one accepted profile-switch entry shall not allocate another destination session after that entry has recorded an allocation, including when the recorded destination is failed, terminal, or has uncertain ownership. A distinct accepted entry may select a fresh destination according to its start setting. This requirement concerns destination allocation; it does not authorize startup or prompt replay.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.16:** When executor admission refuses the destination conversation's executor selection, a manual step move shall fail before the workflow step changes and shall return an error that names the unavailable executor profile as the reason. A deleted executor profile is one such refusal. A switch that fails after it has started shall return the task to its state from before the switch. The task shall never remain in a preparing state without a destination session.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.17:** When a profile switch parks a session whose launch is still in flight, the in-flight launch shall yield: it shall not mark the session or task failed, show a launch failure, release the task workspace, or mark the session's dynamic route for action. The switch shall complete and launch the destination session with the step's profile. Only a parking record that names the launching session as its source shall qualify. If the session remains `WAITING_FOR_INPUT`, a new parking stamp shall supersede a launch that observed an older stamp, even when the session state did not change. A later launch that observed the current stamp shall not be superseded by that same record. Any other unexpected session state shall remain a launch failure.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.18:** When a queued message or queued plan comment starts a turn whose `on_turn_start` action switches the task to another profile session, Kandev shall record and prompt that message exactly once on the session the switch made primary, with its attachments moved the same way as the rest of the queue. It shall not lose or duplicate the message, and it shall not record or prompt it on the departing session. If the switch fails and the source session stays primary, the message shall stay queued on its original session without being recorded or prompted.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.19:** When a queued message starts a turn whose `on_turn_start` action moves the task to a step with a different agent profile, and the source step parks its session, Kandev shall park the source session and finish the queued dispatch. The dispatch shall not stall, and the session's queue shall not stay blocked behind it.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.20:** When a task enters a completing step that has no explicit target, no step agent profile, no task-level profile replacement for that step, and no on-enter actions, Kandev shall keep the current session as the step's recipient. The workflow default profile shall not create, reuse, or promote another session, retire the source session, or block the move through its readiness. Steps with their own profile, a replacement, an explicit target, or on-enter actions keep the routing in criteria 001.1 to 001.5 and requirement 002.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-001.21:** A profile switch shall not change the state of a task that is already `COMPLETED`, `FAILED`, or `CANCELLED`. It shall show its preparing state only for a nonterminal task. This keeps a task completed by its completing step entry (`AC-TASKS-COMPLETION-001.2`) completed after the switch.

### REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002: Explicit workflow session recipients

**Intent:** Return a later step's prompt to the intended conversation without
requiring its profile to be known when the workflow is authored.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.1:** Every step shall offer
  **Initial agent session**. It shall refer to the task's original agent,
  resolved when the task obtains its first session, regardless of later
  primary-session or workflow-default changes.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.2:** The selector shall offer each
  earlier step that starts its own conversation, labelled by step and by the
  agent it uses. This includes steps that use the default agent or agent rules.
  Steps that continue another conversation, and steps with no agent, no
  automatic start, and no agent settings, shall not be offered.
  Two steps using the same profile shall remain distinct choices. Workflow
  editing shall not imply that these sessions already exist.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.3:** With **Initial agent session**
  and **Reuse an available session**, a parked original conversation shall
  receive the step prompt. An unrelated newer session with the same profile
  shall not replace it.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.4:** With an earlier-step target and
  **Reuse an available session**, the latest successfully selected conversation
  for that source step shall receive the prompt if it remains eligible.
  Re-entering the source step shall update that choice for later steps.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.5:** With either explicit target and
  **Start a new session**, Kandev shall create a fresh conversation using that
  target's logical profile, even when the active session uses the same profile.
  It shall keep the identity of the original task conversation unchanged.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.6:** When the referenced conversation
  is absent or terminal but its profile is known, **Reuse an available session**
  shall create a fresh conversation for that profile. It shall not revive a
  terminal conversation or select an unrelated conversation. The selector shall
  explain this fallback and the need to park a conversation for later reuse.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.7:** When a step changes sessions,
  its predecessor's end setting shall govern the departing session. Reusing
  the already-active target shall keep it active. Each successful entry shall
  deliver the step prompt once to the selected session and show it as primary.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.8:** Saving, reloading, duplicating,
  exporting, importing, and synchronizing a workflow shall preserve target
  meaning. Runtime bindings shall survive restart but shall not be copied to
  another task. Existing workflows without explicit targets shall retain their
  profile resolution and lifecycle behavior.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.9:** An invalid, foreign, removed,
  or no-longer-earlier source step shall produce a visible configuration error.
  Unknown target kinds or conflicting routing choices shall be rejected.
  Runtime resolution failures shall stop entry without sending to another agent.
  The editor shall identify each affected step and let the author choose another
  valid target, clear the target, or undo the source change before saving.
  It shall not silently retarget a step when its source is moved or removed.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.10:** If a task skips the referenced
  step, Kandev shall create a conversation from the agent that step would use
  for the task. If that step has no agent of its own, Kandev shall continue the
  task's original conversation.
  It shall not execute the skipped step's prompt or actions. If the source
  step's effective profile for this task changes, later entries shall use the new
  profile with a fresh conversation instead of an incompatible earlier binding.
  On a [pinned task](workflow-step-profile-pinning.md), settings edits do not
  change the profiles recorded in its pin.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.11:** Desktop and phone selectors
  shall expose the same targets, lifecycle controls, explanations, and saved
  state. A phone shall use the existing inset drawer pattern, touch targets of
  at least 44 px, one scrolling list, and no document horizontal overflow.
  Synced workflows shall expose these values for inspection without editing.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.12:** Conditional **Override session options** shall remain a separate behavior. The editor and API shall
  prevent combining it with an explicit session target. Choosing a target shall
  not silently discard existing conditional rules.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.13:** When the original session fails
  before its target entry commits a recipient route, such as a worktree setup
  failure at task creation, automatic retry and **Start fresh session** shall
  retry that session while the task remains on the same step and workflow entry.
  The retry shall keep the pending initial prompt and the step instructions.
  A different session, a later entry, a changed step, or an earlier-step target
  without its committed route shall still be refused.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14:** When an ordinary step create or
  update that names an earlier step as its session target or pull source overlaps
  a request that deletes that step, only the first one to commit shall succeed. The other shall be refused without
  storing any change. Workflow import and synchronization are outside this
  guarantee.

### REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-003: Focus the recipient after a manual step move

**Intent:** Show the conversation selected by the step that the user enters.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-003.1:** After a user moves the open task to a step, Kandev shall select that entry's committed recipient. This applies to new and reused conversations, including a destination with the same profile. A session pin established before the move shall not prevent this selection.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-003.2:** Desktop shall activate the recipient's conversation tab. Phone shall show its chat and selected session in the session picker. Selecting the session shall not send another prompt or start another execution.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-003.3:** A later manual session selection, task departure, closed preview, or newer move shall cancel the earlier pending focus. Returning to the same task shall not restore that intent. Background transitions shall retain their existing selection policy.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-003.4:** Delayed, repeated, and reordered updates shall focus the matching recipient at most once. An unrelated session, stale entry, foreign session, or prepared route shall not qualify. Missing or ambiguous identity shall preserve the current view.
- **AC-TASKS-WORKFLOW-PROFILE-SESSIONS-003.5:** A failed move shall preserve the selected conversation and show the existing error. A queued entry without a committed recipient shall preserve selection until its recipient becomes available, subject to criterion 003.3. A step with no recipient shall not create one for navigation.

## Implementation plans

- [Spawned-session binding isolation](../../../plans/spawn-session-workflow-binding/plan.md)

- [Dynamic workflow completion repair](../../../plans/dynamic-workflow-completion/plan.md)

- [Manual workflow session focus](../../../plans/workflow-session-focus/plan.md)

- [Destination executor admission](../../../plans/workflow-switch-executor-admission/plan.md)

- [Initial-session first-launch retry](../../../plans/initial-session-first-launch-retry/plan.md)

- [Completing-step session continuity](../../../plans/completing-step-session-continuity/plan.md)

## Example

A task starts with Sol, which the user selects at task creation. Plan parks
its session on exit. Implement selects Luna. Review selects **Initial agent
session** and **Reuse an available session**. The Review prompt reaches the
original Sol conversation. Selecting **Start a new session** on Review instead
creates a fresh Sol conversation. Selecting **Implement · Luna** returns to
Implement's eligible conversation, subject to Implement's end setting.

## Out of scope

- A workflow-wide lifecycle setting or workflow-wide override.
- Lifecycle settings on transition edges.
- Reusing a session from a different agent profile.
- Keeping an inactive agent process or executor backend running.
- Automatic revival of a terminal session. Explicit completed-chat follow-ups
  belong to [task completion](task-completion.md); existing FAILED/CANCELLED
  recovery keeps its own rules.
- Automatically removing parked or historical sessions.
- Changing Office agent-session ownership or automation thread policies.
- Moving conditional model settings into this selector.
- Choosing arbitrary session tabs while editing a reusable workflow.
- Referencing later steps, indirect target chains, or concurrent recipient fan-out.
