---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006
  - REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007
---

# One-Off Step Setting Overrides on Advance System Design

## Purpose and boundaries

The task system owns workflow moves and step entry. This design adds fields to
the existing typed `EntryOptions` value and applies them through the existing
step overlay. It adds no endpoint, event, table, column, or migration. The
fields travel on the existing transient `MetaKeyWorkflowMovePending` marker,
which already stores `EntryOptions` as JSON.

The agent system still owns profiles and capability data. Durable session
runtime overrides keep their existing owner and storage, which the chat model
selector and `configure_session` already use.

This design supersedes one decision recorded on 2026-09-01: "a move never
changes the agent profile." See
[ADR-2026-12-14-workflow-move-session-overrides](../../../decisions/2026-12-14-workflow-move-session-overrides.md).

## Requirement mapping

| Requirement                                  | Design sections                                                                     |
| -------------------------------------------- | ----------------------------------------------------------------------------------- |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001` | [Contract](#contract), [Transport and consumption](#transport-and-consumption)      |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002` | [Overlay](#overlay), [Profile precedence](#profile-precedence)                      |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003` | [Session configuration](#session-configuration)                                     |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004` | [Overlay](#overlay), [Validation](#validation), [Deferred starts](#deferred-starts) |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005` | [Validation](#validation)                                                           |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006` | [Frontend](#frontend), [Preview](#preview)                                          |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-007` | [Original configuration](#original-configuration)                                   |

## Contract

`internal/workflow/move.EntryOptions` gains these fields:

```go
type EntryOptions struct {
    ResetContext   bool              `json:"reset_context,omitempty"`
    Instructions   string            `json:"instructions,omitempty"`
    SkipStepPrompt bool              `json:"skip_step_prompt,omitempty"`
    AgentProfileID string            `json:"agent_profile_id,omitempty"`
    Model          string            `json:"model,omitempty"`
    ConfigOptions  map[string]string `json:"config_options,omitempty"`
    SessionMode    string            `json:"session_mode,omitempty"`
    PlanMode       *bool             `json:"plan_mode,omitempty"`
    AutoStart      *bool             `json:"auto_start,omitempty"`
}
```

- `ConfigOptions` makes the struct non-comparable. `NormalizeEntryOptions` and
  `HasOverrides` replace `*normalized == (EntryOptions{})` with an explicit
  `isEmpty` helper. Normalization trims strings and drops blank option keys and
  values, as well as the reserved `model` and `mode` keys. Keys that collide
  after trimming fail with `ErrEntryOptionsInvalid`. This matches
  `cleanSessionConfigOptions`, so model and mode travel only through their own
  fields.
- Add `HasSessionOverrides()`, which reports any of the six new fields. Add
  `HumanOnlyFields()`, which returns the JSON names of the six new fields
  that are set, in a stable order, for error messages.
- `Encode/DecodeEntryOptionsJSON` and the strict `UnmarshalJSON` stay as they
  are. Unknown fields still fail closed. Markers written before this change
  decode with the new fields empty.
- Frontend `WorkflowMoveEntryOptions` in `apps/web/lib/api/domains/kanban-api.ts`
  mirrors these fields. `normalizeWorkflowMoveEntryOptions` mirrors the
  backend normalization.

## Overlay

`move.OverlayStep(step, opts)` continues to return a transient copy and never
mutates the durable step. It applies the new fields after the existing prompt,
skip, and reset logic:

| Field                     | Overlay effect on the copy                                                                                                                                                                                                                                                                        |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AgentProfileID`          | Set `copy.AgentProfileID`. Set `copy.SessionTarget = nil`. Remove any `configure_session` action, because `ValidateWorkflowStep` forbids it alongside a fixed profile. Mark the copy with `StepEntryOverride.Profile`.                                                                            |
| `Model` / `ConfigOptions` | Remove any `configure_session` action. Copy the values to the copy's `StepEntryOverride`. The orchestrator applies them directly; see [Session configuration](#session-configuration).                                                                                                            |
| `SessionMode`             | Replace every `set_session_mode` action with one action whose `config.mode` is the override. Add one if the step has none. It therefore applies wherever the durable `set_session_mode` action applies: when an existing session enters the step.                                                 |
| `PlanMode` true / false   | Add or remove `enable_plan_mode`. False also sets `StepEntryOverride.PlanModeOff`, and step entry clears the session's plan mode. A fresh launch adds the default plan prefix when the durable step has no `enable_plan_mode`, because only a durable plan step supplies its own planning prompt. |
| `AutoStart` true          | Add `auto_start_agent` if it is missing. The skip-without-instructions rule then runs again and removes it, which implements AC-004.4.                                                                                                                                                            |
| `AutoStart` false         | Remove `auto_start_agent`.                                                                                                                                                                                                                                                                        |

`wfmodels.WorkflowStep` gains one unexported transient field, read and written
through `EntryOverride()` and `SetEntryOverride()`. Because the field is
unexported, it cannot reach JSON, YAML, step events, or persistence:

```go
// StepEntryOverride marks a step copy built by move.OverlayStep.
type StepEntryOverride struct {
    Profile       bool              // AgentProfileID came from the move
    Model         string
    ConfigOptions map[string]string
    NoAutoStart   bool              // auto_start: false
    ForcedAutoStart bool            // auto_start: true
    PlanModeOff   bool              // plan_mode: false
}
```

It lives in `workflow/models` because `move` imports `models`. It distinguishes
an overlaid profile from a durable fixed profile (see
[Profile precedence](#profile-precedence)) and carries the model and option
values to step entry without adding a parameter to every entry function. `move.ShouldAutoStartAgent`
applies the `AutoStart` override before its existing skip check. Callers that
decide whether a session-less move can launch, including `SessionlessLaunchAllowed`
in the preview, therefore use the effective value.

## Profile precedence

`resolveStepAgentProfileForTask` currently returns the task's
`WorkflowAgentOverrides` replacement before it reads `step.AgentProfileID`.
The new order is:

1. `step.EntryOverride() != nil && step.EntryOverride().Profile` returns
   `step.AgentProfileID`.
2. Task replacement.
3. `resolveStepAgentProfile` (step profile, then workflow default).

`stepProfileInputs` and `completingEntryKeepsCurrentSession` apply the same
first check, so a completing step with an overridden profile still routes. The
existing switch and reuse path (`switchSessionForStepWithPolicies` and
`findReusableSessionForProfile`) does the routing with the copy's normalized
start and end policies, so it creates no session on its own. The fail-closed
behavior of AC-TASKS-WORKFLOW-SESSION-SETTINGS-001.3 carries over without
change.

Each step-entry path must resolve the profile from the overlaid copy, not from
the durable step:

- `handleTaskMoved` with a loaded session (`event_handlers_workflow.go`,
  around line 940). It already overlays before
  `handleTaskMovedWithLoadedSession`.
- WIP promotion (around line 1205). It already overlays before
  `finalizeStepEnter`.
- The session-less auto-start path, `autoStartTaskForLoadedStep` and then
  `autoStartTaskForStep`. Today it passes `moveOptions` to `startTask` but
  resolves the profile from the durable step at line 2266. Overlay the step
  before profile resolution and before the plan-mode lookup.
- `processStepExitAndEnterForDeferredMove`. This path is MCP-only, so the new
  fields never reach it (see [Validation](#validation)), but it already
  overlays and stays correct.

## Session configuration

Add `applyMoveSessionConfig(ctx, taskID, session, opts)` in
`internal/orchestrator/workflow_session_config.go`. It builds a
`sessionConfigurationTarget{model, configOptions}` from the options and reuses
the existing paths:

- When the recipient session is about to launch, call it from the same seam as
  `applyWorkflowSessionConfigBeforeLaunch`, which uses
  `persistWorkflowSessionConfigBeforeStart`. The agent then starts on the
  override.
- For a live recipient session, use `applyLiveWorkflowSessionConfig`, which
  calls the model setter and `SetSessionConfigOptionBySessionID` and then
  `persistWorkflowSessionConfigOverride`.
- Names of failed settings go to `warnWorkflowSessionConfig`. The move is not
  rolled back (AC-003.4).

The step's `configure_session` rule applies only to the task's original
session. The override, by contrast, applies to the recipient session after
routing, which may be a profile-switched session. The overlay removes the
step's `configure_session` action, so the two never both run for one entry.
Persisting through `persistWorkflowSessionConfigOverride` updates the same
durable runtime overrides the chat selector writes. Values therefore survive
later steps (AC-003.3) and do not change the session's immutable original
configuration snapshot.

`resolveWorkflowSessionConfigTarget` returns the override target whenever
`step.EntryOverride()` carries a model or options, so the existing on-enter and
before-launch paths apply it. `applyWorkflowSessionConfigBeforeLaunchForStep`
overlays the loaded step with the launch's `EntryOptions` first. When it cannot
read the step or the session and the move carries a model or options, it
raises the session-configuration warning (`warnMoveSessionConfigUnavailable`).

## Validation

All validation runs before the task changes.

- Any `HumanOnlyFields()` on `move_task_kandev`. Owner: `mcp/handlers/config_task_handlers.go`, after normalization. Error: New `move.ErrEntryOptionsHumanOnly`, with a validation message listing the fields.
- Effective auto-start or existing session. Owner: `task/service.validateMoveEntryOptions`. Error: Uses `move.ShouldAutoStartAgent(targetStep, entryOptions)`, so a skipped prompt without instructions counts as no start, and keeps `ErrEntryTargetUnavailable`.
- `AgentProfileID` names an existing, enabled profile that is global or in the task's workspace and runs on the task's launch executor. Owner: `task/service.ValidateMoveOverrideProfile`, called by `validateMoveEntryOptions` and by the move preview handler. It loads the profile through the service's `AgentProfileReader`, resolves the executor with `workflowChangeExecutor`, authorizes it with `authorizeWorkflowChangeExecutor`, and runs `AgentProfileExecutorValidator`, as a workflow change does for a replacement profile. Without a validator or executor store, or when no session, task metadata or workspace default selects an executor (`errNoEffectiveExecutor`), the executor check is skipped and the launch validates the profile against the executor it resolves. Error: New `move.ErrEntryProfileUnavailable`; a store error other than a missing row is returned as is.
- Any session override on an Office task. Owner: `task/service.validateMoveEntryOptions`. Error: `ErrEntryOptionsUnsupported`.
- `model`, `config_options`, or `session_mode` with a passthrough recipient. Owner: `task/service.validateMoveEntryOptions`. A one-off profile decides first. Otherwise the orchestrator's `MoveRecipientPassthrough` routes the overlaid step like the entry: an explicit step session target uses that session; a completing step with no agent work, or a routed profile equal to the current session's under the reuse policy, keeps the current session; any other routed profile (fixed-step replacement, step profile, workflow default) starts a new session. A workspace-only prepared primary waiting for its start-when-unblocked launch counts as no session (`MoveEntryAwaitsFirstStart`), in validation and preview alike. Error: `ErrEntryOptionsUnsupported`.
- `session_mode` on a task without an agent session. Owner: `task/service.validateMoveEntryOptions`. Error: `ErrEntryOptionsUnsupported`.
- Destination credentials, executor admission, and profile readiness. Owner: The orchestrator `workflowMovePreflight`, called with `move.OverlayStep(targetStep, entryOptions)`. With no session, a step override, and an effective auto-start, it checks executor admission and managed git credentials for the task's launch executor from task metadata. Error: The existing preflight error mapping.

A workspace-scoped profile from another workspace is rejected like a missing
one, so a move or preview never reveals or runs it.

The HTTP and WebSocket handlers already pass `EntryOptions` unchanged and map
these sentinels through `task/handlers/errors.go`. They only need tests.

The preflight receives the overlaid step, so profile readiness, executor
compatibility, and destination checks use the profile that will actually run.

## Transport and consumption

Human moves only:

- Direct move: `prepareWorkflowMoveMarker` serializes the full options onto
  `MetaKeyWorkflowMovePending`. `workflowMovePendingOptions` decodes them, and
  `clearWorkflowMovePending` consumes them once.
- WIP-queued move: the same marker holds until promotion consumes it.
- Ceiling replay: `ceiling_seams.go` and `ceiling_replay.go` already serialize
  `entry_options` as JSON, so the new fields replay unchanged.
- PendingMove (active-turn deferral) exists only for `move_task_kandev`. The
  new fields are rejected there, so PendingMove never carries them. No
  migration is needed.

## Preview

`WorkflowMovePreviewRequest.EntryOptions` is already accepted. The preview
builds `destination := move.OverlayStep(destination, entryOptions)` before
outcome prediction. Profile outcome, auto-start, plan mode, and session-mode
notices then follow the override. `applyPreviewConfigureSession` gains an
override branch. When the overlay carries an `EntryOverride` model or options, it writes the
override as the predicted value, with source `move_override`. The frontend
maps that source to a localized label.

## Preview defaults

The preview response gains `defaults` and `plan_mode`:

```json
{
  "recipient": { "profile_id": "p1" },
  "plan_mode": { "known": true, "enabled": false },
  "defaults": {
    "profile_id": "p1",
    "model": {
      "id": "m1",
      "known": true,
      "mode": "default",
      "config_options": {}
    },
    "plan_mode": { "known": true, "enabled": false },
    "auto_start": { "known": true, "enabled": true }
  }
}
```

- `defaults.profile_id` comes from a pass that keeps only `auto_start`.
- `defaults.model` and `defaults.plan_mode` come from a pass that keeps only
  `agent_profile_id` and `auto_start`. A control's default therefore reflects
  the chosen profile but not its own override. Keeping `auto_start` keeps a
  forced first start eligible, so a task with no session still shows the
  profile and model that start uses.
- `defaults.auto_start` comes from a pass that keeps every session override
  except `auto_start`. Plan mode can turn an otherwise empty entry into a
  turn, so Start agent's default follows the other chosen settings.
- When the request has no session overrides, the main pass supplies the
  defaults without another pass.
- Plan mode is predicted from the overlaid destination alone:
  `enable_plan_mode` on a non-passthrough recipient gives on, and anything else
  gives off. The entry turn and the chat both follow only the destination, so
  `plan_mode` metadata a reused session kept from an earlier step does not
  carry over.
- Auto-start is known for `prompt` (on) and `no_prompt` or `no_session` (off)
  dispatch outcomes. The preview predicts `prompt` for an `auto_start_agent`
  action, and also for a switch from the current session to another one
  (`create_new` or `reuse_other`) on a step with a prompt, unless the move
  sets `NoAutoStart`. This mirrors `launchAfterOnEnterDispatch`, which starts
  the switched-to agent on the step prompt.
- The preview predicts `no_prompt` when the entry reuses a started session
  (`reuse_current` or `reuse_other`, not `CREATED`) and composes an empty
  prompt, mirroring `prepareAutoStartStepPrompt`. The composed prompt is empty
  when the step has no prompt and the move no instructions, the workflow has no
  prompt, the description fallback is spent (`HasUserPromptHistory`) or the
  task has no description, and neither plan mode nor config mode adds a
  preamble. `resolveWorkflowMovePreviewPromptSources` reads these inputs after
  the recipient is routed. It reads prompt history only when the task has a
  description, and only for the target and source sessions. A per-request
  cache on `WorkflowMovePreviewRequest` serves every defaults pass, so a
  preview reads each session's history at most once.
- `defaults.auto_start.reason` is `session_switch` when the default is on but
  the destination has no `auto_start_agent` action, so only the session switch
  starts the agent. The frontend explains the default with that reason.

## Original configuration

- `lifecycle.originalConfigurationSnapshot` records each conversation's
  starting configuration from the pre-rule profile model and model state
  whenever a runtime model drove the startup selection. When the profile names
  no model, the pre-rule state carries the provider's pre-selection model. A
  move's model therefore never becomes a starting value, and the ADR order
  holds for move overrides and start-step rules alike.
- `moveOverrideSessionConfiguration` resolves a move's model and options as a
  `set` operation. Runtime application and move preview share it. The result
  is a workflow write through `persistWorkflowSessionConfigBeforeStart` or the
  live configuration path, which never update `user_session_settings`. A later
  `restore_original` rule returns the conversation to its starting snapshot,
  and `restore_user_settings` to the user's latest manual choice. A move cannot
  redefine either; see the rejected
  [ADR-2026-12-15-move-set-as-original-configuration](../../../decisions/2026-12-15-move-set-as-original-configuration.md).

## Deferred starts

`launchDeferredTask` reads the step entry from its task snapshot: the step
and the marker's `move_id`, or none. One transaction (`TakeTaskDeferredEntry`)
then checks that the task is still on that step with that marker, takes the
deferred record's launch keys, removes the marker and records the latest step
transition. Any mismatch takes nothing and launches nothing, so a start never
launches for an entry a later move replaced, and a snapshot without a marker
never skips a move that arrived after it. Only a successful claim replaces the
stored profile and plan mode with the overrides and passes the options to
`startTask` through an internal `LaunchSessionRequest.entryOptions`. A store
error aborts the launch and leaves the record and the marker in place. A failed
launch returns the launch keys and puts the marker back only when no marker
exists and the latest step transition is still the claimed one
(`RestoreTaskDeferredEntry`), so a newer move wins and a task that left and
re-entered the step does not revive the old move.

The claim travels with the launch as a private
`LaunchSessionRequest.deferredEntryClaim`. Before scheduling or creating a
session, `startTask` checks that the task is still on the claimed step and
that the latest step transition is the claimed one
(`requireDeferredEntryCurrent`); a claimed start never calls
`moveTaskToWorkflowStep`. A mismatch returns `ErrDeferredEntrySuperseded`.
`launchDeferredTask` then restores the claim, which returns the launch keys
but not the old marker, restores its lifecycle tokens, and hands the start to
the current entry (`handOffSupersededDeferredStart`): a task without an
active session, or with only a workspace-only prepared primary, re-enters its
current step as a `task.moved` entry. A task the current entry already
started keeps that session.

When a blocked task unblocks, `consumeIdleWorkflowMove` runs before
`launchDeferredTask`. A pending move whose entry stays idle
(`move.EntryStaysIdle`: `auto_start` false, or a skipped prompt without
instructions) consumes its marker and the deferred record, so the task does
not start. When the unblocked entry resumes through a pending WIP queue
promotion, `autoStartTaskForLoadedStep` applies the same cancellation to a
start-when-unblocked record; a WIP-held start without that intent stays for a
later eligible entry. A later optioned move on a task
that still waits for a start-when-unblocked launch replaces the marker instead
of returning `ErrMoveConflict`, and the task service accepts options for such a
task without a session. On a move, an explicit `auto_start` decides whether the
entry launches the deferred start: off keeps the record for the next agent
step, and on launches it even on a step that normally waits.

## Frontend

- `components/task/workflow-move-step-settings-model.ts` owns the draft:
  `WorkflowMoveStepSettingsDraft` holds the user's changes only:
  `agentProfileId`, `model`, `configOptions`, `sessionMode`, `planMode`
  (`boolean | undefined`), and `autoStart` (`boolean | undefined`). Each
  control renders the draft value when set and the preview default otherwise.
  Choosing the default clears the draft value, so `workflowMoveOptionsPayload`
  sends only real changes. A model or option override replaces the step's
  whole `configure_session` rule, so a change to options alone also sends the
  baseline model and the baseline's other options. When settled defaults change, for example after a
  profile choice, the section clears any On/Off value that now equals its
  default. `stepSettingsRebased` does the same for the model, options, and
  mode: it keeps only values that differ from the new defaults and records
  the new defaults as `modelBaseline`; without a baseline every drafted
  value counts as the user's own. `stepSettingsReconcilePatch` combines these
  patches. The draft's owner applies them through
  `useWorkflowMoveDraftReconciliation`: the shared form, the full stepper
  popover, and the compact step disclosure. Reconciliation therefore runs
  while the section is collapsed or unmounted, and every surface passes
  `workflowMoveDraftReady` to `useWorkflowMoveSubmit`. Defaults never depend on their own control's value, so this
  settles after one pass. A Move click or shortcut while changed step
  settings wait for the preview or this reconciliation stays busy and submits
  the reconciled draft once `stepSettingsSettled` holds
  (`useWorkflowMoveSubmit`'s `ready`); a failed preview does not hold it.
- `lib/api/domains/workflow-move-session-overrides.ts` mirrors the backend
  normalization of the six fields. `normalizeWorkflowMoveEntryOptions` merges
  its result, so the preview key and the move request see the same values.
- `components/task/workflow-move-step-settings.tsx` is a collapsible section
  rendered by `WorkflowMoveOptionsFields` whenever its caller passes a task
  context: the shared Dialog and Drawer form with a preview target, the
  stepper popover, and the step disclosure. The single-task **Move to** step
  menus build that target with `taskMovePreviewTarget` from the opened step's
  task and workflow, so the inline context menu form, the **Move with options**
  Dialog and Drawer, and the phone task sheet form show the same section and
  preview. Bulk moves have no options form. It has these controls:
  - Profile select: **Step default** plus eligible profiles from the existing
    `useHandoffProfiles(taskId)` list.
  - Model and agent options through `SessionConfigSetRuleSettings`, the body
    of `components/settings/workflow-session-config-rule-card.tsx`, so the
    move form and the step editor share one model picker.
  - Mode select from the recipient agent's `available_modes`.
  - Plan mode and Start agent On/Off switches. Start agent shows a hint when
    its default has the `session_switch` reason.
  - Every control whose draft value is set is changed: its label and control
    are amber, and an icon button named **Use step default** clears its draft
    value. `stepSettingsChangedFields` lists changed controls, so the model
    and its agent options count as one. The header shows the count and a
    **Reset all** button, outside the collapsible trigger, that restores the
    empty draft.
- When a step entry turns plan mode on, the orchestrator also writes the
  step's ID to the session's `plan_mode_step_id` metadata and clears it when
  plan mode turns off. The chat panel (`use-chat-panel-state.ts`) applies plan
  mode and its layout when the session has `plan_mode` and the task's current
  step either has `enable_plan_mode` or matches `plan_mode_step_id`, so plan
  mode a one-off move turned on shows in the chat input.
- The recipient agent is the selected profile's agent. With no profile
  selected, it is the move preview's predicted recipient. While a profile
  override is set, the preview reports the overridden profile, so the section
  keeps the last recipient it saw without an override as the step default.
- A profile change whose recipient belongs to another agent clears model,
  options, and mode, because those values belong to one agent.
- A passthrough recipient hides the model and mode controls. A task without
  an agent session hides the mode control and drops a drafted mode. An Office
  task hides the whole section.
- The preview details list the predicted plan mode as On, Off, or unknown.
- The preview request already sends the draft's `entry_options`, so the
  existing debounced preview refresh covers the new fields.
  `useWorkflowMovePreviewForTarget` lets the shared form read the preview
  state that also supplies the recipient.
- On touch devices, the section renders inside the existing `useTouchDrawer`
  Drawer as one column with 44-pixel targets, including the profile and mode
  menu rows.
- All copy goes in `task.json` for every supported locale.

## Failure modes

- Profile preparation fails at entry: the existing fixed-profile failure path
  applies. The step does not run on the old profile, and the previous session
  stays recoverable.
- A model or option is rejected by the agent at entry: the step enters with a
  session-configuration warning, and Kandev retries nothing.
- Backend restart between move commit and entry: existing behavior applies.
  The direct-move marker is not re-overlaid at boot (ADR amendment
  2026-08-29), and a WIP-queued marker is honored at promotion.
- A later move commits while a deferred start is launching: the start stops
  before scheduling with `ErrDeferredEntrySuperseded`, leaves the task where
  the later move put it, and hands the start to the current entry.
- The step or session cannot be read before a launch that carries a move's
  model or options: the agent starts on the profile's settings and the session
  shows the session-configuration warning.
- An old frontend sends no new fields: the behavior matches today.
- A new frontend talks to an old backend: strict decoding rejects the unknown
  fields with a validation error rather than silently ignoring them.

## Verification strategy

- Unit tests in `internal/workflow/move` for normalization, emptiness,
  `HumanOnlyFields`, overlay effects per field, and auto-start precedence.
- Orchestrator tests for profile precedence over a task replacement, the
  session-less auto-start path with a profile override, the model override
  before launch and on a live session, the warning on failure, and
  persistence after leaving the step.
- Task service tests for the effective auto-start recipient rule. MCP handler
  tests for the human-only rejection. HTTP and WebSocket round-trip tests.
- Preview tests for the overridden profile and model, the forced first-start
  defaults, and one prompt-history read per recipient.
- Task service and preview handler tests for workspace-scoped and
  executor-incompatible override profiles.
- Orchestrator tests for an idle move resumed through queue promotion and for
  a move committed after a deferred start's claim, including leaving and
  re-entering the step.
- Vitest tests for the payload builder and the step-settings section. A
  Playwright scenario on desktop and on mobile.
