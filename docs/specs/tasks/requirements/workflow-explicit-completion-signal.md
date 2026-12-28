---
status: active
system: tasks
created: 2026-07-22
owners:
  - kandev
---
# Explicit Workflow-Step Completion Signal Requirements

## Overview

Agents need to know who controls progression before they signal completion.

## Requirements

The [completion outcomes contract](workflow-completion-outcomes.md) extends
source identity and result reporting. It narrows duplicate scope to one source
turn without changing the stale-entry or clarification guards below.

### REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001: Explicit Workflow-Step Completion Signal

**Intent:** Preserve the observable task or workflow behavior recorded by the legacy specification.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.1:** When a consumer uses this capability, the system shall provide the observable behavior and exclusions documented below.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.2:** The `step_complete_kandev` response additively carries `advances` (bool), reporting whether the recorded signal can move the task from the calling turn's current step, without changing `accepted:true`. When `advances` is `false`, the response also carries a `note` explaining the signal was recorded but will not move the task. When the current step cannot be resolved, both fields are omitted rather than defaulted, so a caller never receives a guessed value.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.3:** `advances` is `true` only when the current step is `auto_advance_requires_signal` and its `on_turn_complete` declares a move the workflow engine runs on turn completion: `move_to_next`, `move_to_previous`, or `move_to_step` with a non-empty `step_id` that differs from the current step, without `requires_approval: true`. An unguarded self-target is selected before later actions and blocks them, but it does not advance the task. A guarded self-target can fall through to later actions when its guard is not satisfied. A signal-gated step without a move the engine can run returns `accepted:true`, `advances:false`, and a `note` stating that the step has no `on_turn_complete` move that runs automatically, so the signal will not move the task. The signal is recorded and published exactly as for any other accepted call.

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.4:** When an agent resumes independently after its previous turn has closed, a newly created output turn shall identify the task's workflow step and its current entry at creation. A task without a step shall acquire no workflow attribution. Reusing a requested or open turn, or replaying already committed output, shall preserve that turn's original attribution.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.5:** When workflow attribution for a new durable output turn cannot be read safely, projection shall remain uncommitted and available for retry. It shall not publish a partially created turn, message, or completion effect, or acknowledge progress beyond committed projection. Recoverable lock contention shall retry without requiring another user prompt; cancellation shall stop that retry.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.6:** When an asynchronous
  ACP turn ends on a signal-gated Kanban step with its own accepted signal,
  Kandev shall evaluate the configured move during turn settlement. The turn
  and signal must belong to the current workflow entry. When the workflow
  rules allow the move, Kandev shall apply it once without a follow-up message
  or a watchdog retry. A newer turn or a pending user question shall block
  evaluation from the earlier completion event.

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.7:** Only a verified owner shall be asked to signal, for a gated reachable move or gated `disable_plan_mode` cleanup. Cleanup-only guidance shall not imply advancement. Conditions, approval-only moves and events alone shall request none. Discovery shall stay conditional. Manual answers shall cause no pending warning or routing request. The .3 receipt remains configuration-only.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.8:** Desktop and phone settings shall show when the signal choice is inactive without a qualifying move. Removing and restoring the move shall preserve the choice across save and reload. Users shall retain manual navigation.

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-001.9:** Each managed Task and Office conversational dispatch shall refresh step and policy (manual, signal, automatic, event or final), including resume and steering. Other sessions shall be told who owns completion and to withhold signals. Unknown authority or destination shall never invite signaling. Passthrough stays unchanged.

### REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002: Signal-Gated Manual Move Visibility

**Intent:** Keep the normal workflow recovery action available when an explicit
completion signal, rather than a bare turn end, controls automatic advancement.

**User story:** As a user reviewing an idle signal-gated task, I want the
composer to offer the configured next workflow step, so that I can move the task
when the agent did not emit its completion signal.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.1:** When an idle task's
  current step declares an `on_turn_complete` `move_to_next` action and
  `auto_advance_requires_signal=true`, task composer surfaces that normally
  provide the adjacent-next-step action shall show the configured next step.
  This does not extend to `move_to_previous` or `move_to_step`, because the
  existing composer action submits the adjacent next step and cannot represent
  either configured destination safely.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.2:** When a step declares
  the same `on_turn_complete` `move_to_next` action without requiring a
  completion signal, task composer surfaces shall continue to suppress the
  redundant next-step action.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.3:** While the task's agent
  is busy, task composer surfaces shall hide the next-step action and shall
  evaluate its visibility again when the agent becomes idle.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.4:** The signal-gated
  setting shall produce the same next-step visibility after initial hydration,
  workflow snapshot refresh, and live workflow-step updates.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.5:** While the current
  session has a pending durable clarification, task composer surfaces shall
  hide the next-step action even when the session is waiting for input. After
  the clarification barrier clears, the surfaces shall reevaluate visibility
  and show the action when the signal-gated idle conditions are satisfied.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-002.6:** When a task qualifies
  for the adjacent-next-step action, its standard and passthrough composers
  shall name and move to the next step in that task's own workflow, regardless
  of which workflow is selected on the board. If the task's workflow or current
  step is not yet available, the composers shall omit the action until that
  task's data is available; they shall never offer a step from another workflow.

### REQ-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003: Recovery after a step change

**Status:** shipped.

**Intent:** A caller can distinguish a stale completion attempt from a duplicate
signal and recover without completing the wrong step.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.1:** When the calling turn
  belongs to a different step, completion remains rejected. The error identifies
  the turn's step and the current step. No completion signal or event is created.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.2:** The rejection explains
  that retries in the same turn cannot recover. It directs the caller to end
  that turn and have the user resume the session for the current step.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.3:** After a fresh turn starts
  on the current step, a new completion attempt is eligible under the normal
  completion rules. A previous rejection does not permanently disable completion.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.4:** Tool and signal-gated
  prompt instructions distinguish stale rejection from `already_signaled`.
  Completion remains the final action after all current-step requirements are
  satisfied. Pending questions remain barriers. The instructions do not authorize
  a task move as an automatic substitute for a rejected signal.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.5:** User recovery guidance
  explains fresh-turn recovery and the existing manual workflow move option.
  It does not claim that waiting, reconnecting, or retrying the stale turn changes
  its completion eligibility.

- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.6:** When a task leaves and re-enters the same step, a completion attempt from the earlier entry shall be rejected without recording or publishing a signal. A fresh turn in the new entry shall remain eligible. A concurrent move between initial validation and signal recording shall not make the earlier entry eligible.
- **AC-TASKS-WORKFLOW-EXPLICIT-COMPLETION-SIGNAL-003.7:** A recorded completion signal shall authorize only its originating workflow entry, including after restart, delayed delivery, or duplicate invocation. An earlier entry's signal shall neither advance a later entry nor erase or replace its valid signal. A stored signal without provable entry attribution shall not authorize advancement of a known entry; a fresh eligible completion attempt shall be able to replace that legacy signal.

The additions 001.4-001.5 and 003.6-003.7 are the intended repair contract for
[issue #4705](https://github.com/kdlbs/kandev/issues/4705). Implementation and
validation remain tracked by the [repair package](../../../plans/agent-delivery-turn-step-stamp/plan.md).

The original 003.1-003.5 addition specifies recovery guidance. Automatic turn restart, deferred-move
scheduling repairs, and changes to completion authorization are outside its scope.

## Migrated source detail

## Why

Signal-gated Kanban and Office workflows need a reliable distinction between an agent ending a turn and an agent completing the current workflow step. If the completion tool disappears from an agent client's deferred catalog during an MCP reconnect, finished work remains stuck even though Kandev still expects an explicit signal.

## What

- `step_complete_kandev` is a task-session capability. It is registered in `ModeTask` and `ModeOffice`, and is never registered or advertised in `ModeConfig` or `ModeExternal`.
- Task-mode and Office-mode registration is stable for the lifetime of the MCP server. Tool availability alone never requests completion.
- When the session owns an eligible step, dispatch guidance tells the agent to call `step_complete_kandev` as its last action after satisfying every requirement. Ungated Office steps keep the tool available but do not receive this imperative instruction.
- The canonical MCP protocol name is `step_complete_kandev`. Clients may expose a runtime-qualified alias such as `mcp__kandev__step_complete_kandev`; Kandev instructions distinguish the canonical name from client-specific qualification instead of claiming that one display form is universal.
- `step_complete_kandev` carries no vendor-specific eager-load metadata. Agents use their normal MCP catalog or tool-search mechanism to discover it in Kanban task mode.
- Creating or loading an ACP session supplies the local Kandev MCP server. After a transient MCP reconnect, the client can list and call `step_complete_kandev` again without a user message or process restart.
- Kandev does not pin the Claude ACP bridge version as part of this feature. Bridge selection retains the existing unversioned package behavior; diagnostics continue to report the version returned during ACP initialization.
- Existing idempotency, clarification barriers, and re-open semantics remain unchanged. ADR 0015's planned manual "Mark complete & advance" fallback is not currently implemented and is outside this reliability fix.
- The ordinary adjacent-next-step action remains available after an idle turn
  on a signal-gated step whose `on_turn_complete` action is `move_to_next`. It
  uses the existing manual task-move path and does not create a
  `manual_fallback` completion signal. Signal-gated `move_to_previous` and
  `move_to_step` actions remain outside this visibility exception because the
  existing composer action always submits the adjacent next step.
- Explicit user-cancel completion is owned by the [Cancelled Turn Completion](workflow-cancelled-turn-completion.md) spec. When a step opts into that policy, the user's cancel action is a human completion decision and may run `on_turn_complete` without an agent-emitted signal; internal cancellation paths remain non-completing.

## API Surface

### MCP tool

`ModeTask` exposes:

```json
{
  "name": "step_complete_kandev",
  "arguments": {
    "summary": "string",
    "handoff": "string?",
    "blockers": "string?"
  }
}
```

The tool uses the standard MCP definition without `anthropic/alwaysLoad`. Client-side deferred discovery does not change handler authorization, persistence, idempotency, or workflow transition semantics.

### Mode boundary

| MCP mode | `step_complete_kandev` |
|---|---|
| `ModeTask` | Registered |
| `ModeOffice` | Registered |
| `ModeConfig` | Not registered or advertised |
| `ModeExternal` | Not registered or advertised |

## Failure Modes

- If the Kandev MCP transport is temporarily disconnected, the client reports the transport failure and retries its normal connection path. It must not convert the failure into a permanent "tool does not exist" conclusion while the server is reconnecting.
- If a connected client defers the tool from its active context, the agent uses that client's normal tool-search mechanism to resolve the canonical `step_complete_kandev` name.
- If reconnect does not recover, the task stays on the current step. The user can retry the agent or move the task through the normal workflow UI; Kandev never auto-advances from a bare halt on a signal-gated step.
- If an Office step requires a signal, a failure to load or call the tool keeps the task on the current step. The user can retry the agent or move the task through the normal workflow UI.

## Persistence Guarantees

The pending completion signal continues to use `TaskSession.Metadata` as specified by ADR 0015. Tool catalog state is not persisted; it is reconstructed from the session's MCP mode on new session, load, and reconnect. ACP bridge package resolution remains external to session data.

## Scenarios

- **GIVEN** a Kanban task session in `ModeTask`, **WHEN** the client lists or searches tools, **THEN** `step_complete_kandev` is discoverable without vendor-specific eager-load metadata.
- **GIVEN** an owner on a Kanban step with an agent profile and a reachable signal-gated move, **WHEN** its task resolves the step profile as the runner, **THEN** the task remains in `ModeTask`, its first-turn context instructs normal discovery of `step_complete_kandev`, and the task-mode catalog contains the tool.
- **GIVEN** an Office task session in `ModeOffice`, **WHEN** the client lists tools, **THEN** `step_complete_kandev` is discoverable.
- **GIVEN** an ungated Office workflow step, **WHEN** its first-turn context is generated, **THEN** the tool remains available but the context does not instruct the agent to call it as the final action.
- **GIVEN** an Office owner with a reachable signal-gated move, **WHEN** its first-turn context is generated, **THEN** the context instructs the agent to call `step_complete_kandev` as the final action.
- **GIVEN** a task-mode client has connected to Kandev MCP, **WHEN** its MCP connection drops and reconnects, **THEN** the client can list and call `step_complete_kandev` without another user message.
- **GIVEN** a signal-gated workflow step, **WHEN** the agent finishes without calling the tool, **THEN** the task remains on the current step and no automatic transition runs.
- **GIVEN** a step with `auto_advance_requires_signal=true` whose `on_turn_complete` declares a move action the engine runs automatically, **WHEN** an agent calls `step_complete_kandev`, **THEN** the response carries `accepted:true` and `advances:true` with no `note`.
- **GIVEN** a step with `auto_advance_requires_signal=true` whose `on_turn_complete` declares no move action the engine runs (no actions, only `disable_plan_mode`, a `move_to_step` without `step_id`, or only moves marked `requires_approval`), **WHEN** an agent calls `step_complete_kandev`, **THEN** the signal is recorded and the response carries `accepted:true` and `advances:false` plus a `note` stating that the step has no `on_turn_complete` move that runs automatically.
- **GIVEN** a step with `auto_advance_requires_signal=false`, **WHEN** an agent calls `step_complete_kandev`, **THEN** the response carries `accepted:true` and `advances:false` plus a `note` explaining the signal was recorded but will not move the task.
- **GIVEN** the calling turn's step cannot be resolved (workflow controller unset, or the step ID does not exist), **WHEN** an agent calls `step_complete_kandev`, **THEN** the response omits both `advances` and `note` rather than defaulting either.
- **GIVEN** a signal-gated workflow step with a configured `move_to_next` move,
  **WHEN** its agent becomes idle without calling the completion tool, **THEN**
  the normal next-step action is visible in task composer surfaces that provide
  that action.
- **GIVEN** an ungated workflow step with the same configured `move_to_next` move,
  **WHEN** its composer is rendered, **THEN** the redundant next-step action is
  not visible because the turn-complete transition can advance automatically.
- **GIVEN** a signal-gated workflow step with a configured `move_to_next` move,
  **WHEN** its agent is busy, **THEN** the next-step action remains hidden until
  the agent returns to an idle state.
- **GIVEN** a signal-gated workflow step with a configured `move_to_next` move
  and a pending clarification, **WHEN** its session is waiting for input,
  **THEN** the standard and passthrough next-step actions remain hidden until
  the clarification is answered or otherwise cleared.
- **GIVEN** the same session's durable pending-action projection is
  `clarification` while its messages are still hydrating, **WHEN** its session
  is waiting for input, **THEN** both composer surfaces keep the next-step
  action hidden until the message-derived or durable clarification barrier
  clears.
- **GIVEN** the same signal-gated workflow step after its clarification barrier
  clears, **WHEN** its session is idle, **THEN** the standard and passthrough
  next-step actions become eligible again.
- **GIVEN** a signal-gated workflow step with a configured `move_to_previous` or
  `move_to_step` move, **WHEN** its composer is rendered, **THEN** the existing
  adjacent-next-step action remains hidden because it cannot submit the
  configured destination.
- **GIVEN** a signal-gated workflow step that also enables explicit user-cancel completion, **WHEN** the user cancels the active turn, **THEN** the configured completion transition may run without `step_complete_kandev` as defined by the cancelled-turn completion policy.
- **GIVEN** a client that displays fully qualified MCP names, **WHEN** it resolves the completion instruction, **THEN** it can associate canonical `step_complete_kandev` with its qualified runtime alias.
- **GIVEN** Claude ACP initializes, **WHEN** the bridge reports its identity, **THEN** Kandev records the reported bridge name and version in diagnostics without constraining package resolution in this feature.

## Out of Scope

- Changing completion-signal persistence or ordinary halt semantics, or
  implementing ADR 0015's planned signal-writing "Mark complete & advance"
  fallback. The ordinary manual task-move action remains distinct from that
  future fallback. Explicit user-cancel behavior is defined separately by the
  cancelled-turn completion spec.
- Adding vendor-specific eager-load metadata; agents are expected to use normal MCP tool discovery.
- Implementing a generic MCP proxy or replacing the ACP bridge.
