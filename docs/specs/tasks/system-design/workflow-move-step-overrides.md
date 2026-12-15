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

| Requirement                                  | Design sections                                                                |
| -------------------------------------------- | ------------------------------------------------------------------------------ |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-001` | [Contract](#contract), [Transport and consumption](#transport-and-consumption) |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-002` | [Overlay](#overlay), [Profile precedence](#profile-precedence)                 |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-003` | [Session configuration](#session-configuration)                                |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-004` | [Overlay](#overlay), [Validation](#validation)                                 |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-005` | [Validation](#validation)                                                      |
| `REQ-TASKS-WORKFLOW-MOVE-STEP-OVERRIDES-006` | [Frontend](#frontend), [Preview](#preview)                                     |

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
  values, as well as the reserved `model` and `mode` keys. This matches
  `cleanSessionConfigOptions`, so model and mode travel only through their own
  fields.
- Add `HasSessionOverrides()`, which reports any of the six new fields. Add
  `HumanOnlyFields()`, which returns the JSON names of the six new fields that
  are set, in a stable order, for error messages.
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

| Field                     | Overlay effect on the copy                                                                                                                                                                                                                        |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `AgentProfileID`          | Set `copy.AgentProfileID`. Set `copy.SessionTarget = nil`. Remove any `configure_session` action, because `ValidateWorkflowStep` forbids it alongside a fixed profile. Mark the copy with `StepEntryOverride.Profile`.                            |
| `Model` / `ConfigOptions` | Remove any `configure_session` action. Copy the values to the copy's `StepEntryOverride`. The orchestrator applies them directly; see [Session configuration](#session-configuration).                                                            |
| `SessionMode`             | Replace every `set_session_mode` action with one action whose `config.mode` is the override. Add one if the step has none. It therefore applies wherever the durable `set_session_mode` action applies: when an existing session enters the step. |
| `PlanMode` true / false   | Add or remove `enable_plan_mode`. A fresh launch adds the default plan prefix when the durable step has no `enable_plan_mode`, because only a durable plan step supplies its own planning prompt.                                                 |
| `AutoStart` true          | Add `auto_start_agent` if it is missing. The skip-without-instructions rule then runs again and removes it, which implements AC-004.4.                                                                                                            |
| `AutoStart` false         | Remove `auto_start_agent`.                                                                                                                                                                                                                        |

`wfmodels.WorkflowStep` gains one unexported transient field, read and written
through `EntryOverride()` and `SetEntryOverride()`. Because the field is
unexported, it cannot reach JSON, YAML, step events, or persistence:

```go
// StepEntryOverride marks a step copy built by move.OverlayStep.
type StepEntryOverride struct {
    Profile       bool              // AgentProfileID came from the move
    Model         string
    ConfigOptions map[string]string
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
overlays the loaded step with the launch's `EntryOptions` first.

## Validation

All validation runs before the task changes.

| Check                                                                     | Owner                                                                                                                                                                                                                                            | Error                                                                                                                                           |
| ------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| Any `HumanOnlyFields()` on `move_task_kandev`                             | `mcp/handlers/config_task_handlers.go`, after normalization                                                                                                                                                                                      | New `move.ErrEntryOptionsHumanOnly`, with a validation message listing the fields                                                               |
| Effective auto-start or existing session                                  | `task/service.validateMoveEntryOptions`                                                                                                                                                                                                          | Uses `move.EffectiveAutoStart(targetStep, entryOptions)` instead of the durable `auto_start_agent` check, and keeps `ErrEntryTargetUnavailable` |
| `AgentProfileID` names an existing, enabled profile                       | `task/service.validateMoveEntryOptions`, through the service's `AgentProfileReader`                                                                                                                                                              | New `move.ErrEntryProfileUnavailable`                                                                                                           |
| Any session override on an Office task                                    | `task/service.validateMoveEntryOptions`                                                                                                                                                                                                          | `ErrEntryOptionsUnsupported`                                                                                                                    |
| `model`, `config_options`, or `session_mode` with a passthrough recipient | `task/service.validateMoveEntryOptions`. The recipient profile follows routing: the one-off profile, then the task's fixed-step replacement, then the step's own profile (none for an explicit session target), then the current primary session | `ErrEntryOptionsUnsupported`                                                                                                                    |
| Destination credentials, executor admission, and profile readiness        | The orchestrator `workflowMovePreflight`, called with `move.OverlayStep(targetStep, entryOptions)`                                                                                                                                               | The existing preflight error mapping                                                                                                            |

Agent profiles are not workspace-scoped, so no workspace check applies.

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

## Frontend

- `components/task/workflow-move-step-settings-model.ts` owns the draft:
  `WorkflowMoveStepSettingsDraft` holds `agentProfileId`, `model`,
  `configOptions`, `sessionMode`, `planMode` (`"default" | "on" | "off"`), and
  `autoStart` (`"default" | "on" | "off"`). `WorkflowMoveOptionsDraft` carries
  it as `stepSettings`, and `workflowMoveOptionsPayload` omits every default.
- `lib/api/domains/workflow-move-session-overrides.ts` mirrors the backend
  normalization of the six fields. `normalizeWorkflowMoveEntryOptions` merges
  its result, so the preview key and the move request see the same values.
- `components/task/workflow-move-step-settings.tsx` is a collapsible section
  rendered by `WorkflowMoveOptionsFields` whenever its caller passes a task
  context: the shared Dialog and Drawer form with a preview target, the
  stepper popover, and the step disclosure. It has these controls:
  - Profile select: **Step default** plus eligible profiles from the existing
    `useHandoffProfiles(taskId)` list.
  - Model and agent options through `SessionConfigSetRuleSettings`, the body
    of `components/settings/workflow-session-config-rule-card.tsx`, so the
    move form and the step editor share one model picker.
  - Mode select from the recipient agent's `available_modes`.
  - Plan mode and Start agent segmented controls.
- The recipient agent is the selected profile's agent. With no profile
  selected, it is the move preview's predicted recipient. While a profile
  override is set, the preview reports the overridden profile, so the section
  keeps the last recipient it saw without an override as the step default.
- A profile change whose recipient belongs to another agent clears model,
  options, and mode, because those values belong to one agent.
- A passthrough recipient hides the model and mode controls. An Office task
  hides the whole section.
- The preview request already sends the draft's `entry_options`, so the
  existing debounced preview refresh covers the new fields.
  `useWorkflowMovePreviewForTarget` lets the shared form read the preview
  state that also supplies the recipient.
- On touch devices, the section renders inside the existing `useTouchDrawer`
  Drawer as one column with 44-pixel targets.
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
- Preview tests for the overridden profile and model.
- Vitest tests for the payload builder and the step-settings section. A
  Playwright scenario on desktop and on mobile.
