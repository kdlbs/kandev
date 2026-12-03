---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002
  - REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-003
---

# Workflow Step Profile Session Lifecycle System Design

## Purpose and boundaries

The task and workflow system owns session recipients and task-session lifecycle.
Each step owns its recipient and two lifecycle settings. The explicit-target
extension below is dated 2026-09-09; profile-only behavior remains compatible.

The destination owns selection; the source owns retirement. Runtime owns
process launch, resume, and stop. Task environments remain shared.

The workflow engine selects transitions and steps; this change adds no action,
event, or workflow state. The orchestrator handoff carries both step settings.

Conditional original-session settings remain separate. They change one
session's model settings without switching profiles.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-001` | [Data and contracts](#data-and-contracts), [Control flow](#control-flow), [Failure and recovery](#failure-and-recovery), [Combined step agent selector](#combined-step-agent-selector) |
| `REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-002` | [Explicit recipient contract](#explicit-recipient-contract), [Recipient bindings](#recipient-bindings), [Explicit routing flow](#explicit-routing-flow), [Combined step agent selector](#combined-step-agent-selector) |
| `REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-003` | [Manual move recipient focus](#manual-move-recipient-focus) |

## Components and responsibilities

- `workflow/models.WorkflowStep` owns `AgentProfileID`,
  `ProfileSessionStartPolicy`, and `ProfileSessionEndPolicy`.
- `workflow/models.StepDefinition` carries the same settings in templates.
- The workflow repository persists both settings on each `workflow_steps` row.
- `workflow/models.StepPortable` carries both settings through export, import,
  templates, and workflow sync.
- Workflow step request and response DTOs carry both settings through create,
  update, duplication, boot data, and WebSocket updates.
- The transition integration supplies the source and destination steps to the
  orchestrator session handoff.
- The destination start setting controls reusable-session lookup.
- The source end setting controls completion or parking.
- Terminal callbacks consume matching stop intents, retire that execution, and
  skip failure or workflow handling.
- The workflow step draft and coordinated save path own the profile and both
  lifecycle settings.
- `WorkflowStepAgentProfileSelector` shows the profile and lifecycle settings
  in one surface.

## Data and contracts

The step stores two independent enums:

| Field | Value | Behavior |
| --- | --- | --- |
| `profile_session_start_policy` | `reuse` | Reuse the newest eligible nonterminal session. Create one when none is available. |
| `profile_session_start_policy` | `new` | Always create a session with a fresh provider conversation. |
| `profile_session_end_policy` | `complete` | Complete the source session before runtime stop. |
| `profile_session_end_policy` | `park` | Keep the source session nonterminal and stop its runtime. |

The schema defaults are `reuse` and `park`. Domain constructors,
repository scans, request updates, templates, portable import, and sync use the
same defaults for missing or unknown values.

The `park` default preserves the source conversation when an author has not
made an explicit destructive lifecycle choice. An explicit `complete` value
continues to complete the source session and remains unchanged when loaded.

The current implementation uses the two independent lifecycle fields. The
earlier combined `profile_session_policy` contract was replaced; removing it
is not work in the explicit-recipient package. There is no precedence rule
between the retired contract and these fields.

The portable step uses `profile_session_start_policy` and
`profile_session_end_policy`. These optional lifecycle fields use export
version 1. Explicit recipient targets use version 2, as specified below;
the lifecycle-field compatibility rule does not apply to target routing.

A parked source session retains its session ID, task environment, executor
profile, messages, ACP resume token, and workflow-switch provenance. Its
`CompletedAt` value remains empty. It becomes non-primary after destination
promotion.

Before runtime stop, session metadata stores a workflow-switch stop intent. The
intent contains the exact agent execution ID and a unique stamp. Matching
callbacks consume the intent with stamped compare-and-set semantics. The
consumed tombstone remains durable.

## Control flow

1. Obtain the source step and destination step for the transition.
2. Resolve the destination step's effective profile. A completing step with
   no target, own or replacement profile, or on-enter action resolves none;
   preparation, preflight, and primary selection share that predicate.
3. For a profile-only step, an empty effective profile always keeps the
   current session. Otherwise preserve it when the start policy is `reuse` and
   the profile matches the active session; with `new`, create a fresh
   conversation even when the profile matches. For an explicit target, use the
   explicit routing flow below, including same-profile fresh sessions.
4. Normalize the destination start setting and the source end setting.
5. If the start setting is `reuse`, select the newest eligible nonterminal
   matching session. Exclude the source session.
6. If the start setting is `new`, do not perform a reusable-session lookup.
7. Preflight executor admission, then managed Git credentials, for the
   selected or new destination (a new one inherits the source's bindings).
8. Prepare and promote the destination session before source mutation. Write
   `SCHEDULING` only for a nonterminal task.
9. If the end setting is `complete`, mark the source `COMPLETED`. Then stop
   its runtime.
10. If the end setting is `park`, persist the execution-stamped stop intent.
    Set the source to `WAITING_FOR_INPUT` and clear `CompletedAt`.
11. Release the source lifecycle guard before runtime stop. If the caller owns
    the guard, schedule the stop after the lifecycle operation returns.
12. Consume only the old execution's stamped intent; treat its stream close as
    teardown acknowledgement and skip normal terminal processing.

Legacy transitions and manual moves resolve both steps and pass them to session
preparation. Every entry path, including direct engine entry, must retain the
source step ID or normalized end setting for explicit recipient changes too.

The workflow engine core is unchanged; its orchestrator handoff carries both
sides of the transition.

## Failure and recovery

[Profile readiness](workflow-profile-readiness.md) defines Dynamic-profile validation and completed-turn recovery after preflight rejection.

Destination preparation and credential validation fail before source mutation.
The current session remains primary and recoverable; see
[destination admission](workflow-profile-readiness.md#destination-executor-admission).

If a park intent cannot be persisted, Kandev stops the switch before source
retirement. It does not change the end setting to `complete`.

If runtime stop fails after parking is committed, Kandev reports the error and
retains the stamped intent. A retry can stop the same execution. A delayed
callback cannot advance the destination step.

A reuse candidate that becomes terminal before promotion is not revived. If a
prepared route has recorded that candidate for the accepted profile entry, the
orchestrator does not create a replacement for the same entry, even when the
start setting is `reuse`. A distinct accepted entry may allocate a fresh
destination under its start setting. Completed sessions remain excluded from
automatic workflow reuse. Explicit conversation follow-ups use
[task completion](task-completion.md). They do not promote the historical
session or advance the current workflow.

Changing a step setting affects later transitions only.

## Persistence

The two lifecycle columns and their replayable SQLite/PostgreSQL migrations
already exist. Create, read, list, and update queries include both fields.
The new step-column work is the nullable explicit recipient target below.

Step export, import, templates, duplication, and synchronized YAML preserve both
enums. Sync equality includes both fields.

The stop-intent metadata remains on the session. Matching callbacks keep the
consumed tombstone across delayed delivery and restart. A newer park operation
writes a new execution ID and stamp.

## Combined step agent selector

The selector keeps one entry point for the agent profile and session lifecycle.
The closed trigger shows:

- The selected agent logo and profile label.
- `Reuse on start · Complete on end`, or the applicable compact summary.

When the step uses the workflow default, the trigger shows the generic agent
icon. A selected profile uses `AgentLogo` with `profile.agent_name`. Profile
rows use the same logo and label treatment as the new-task selector.

The desktop popover has this hierarchy:

1. A fixed **Session lifecycle** row shows the compact start and end summary
   above search and recipient choices. It is outside search filtering and the
   scrolling list, so many profiles cannot hide it.
2. The list groups **Workflow sessions** (initial, then earlier steps) and
   **Agent profiles** (existing default and explicit profile choices).
   Earlier-step rows use `Step name · Profile label`; the initial row uses a
   generic icon and explains that task creation determines the agent.
3. The lifecycle view explains that the start setting selects the target's
   conversation and the end setting applies when leaving that conversation.
   Profile-only choices preserve the current session for same-profile `reuse`;
   `new` replaces it even when profile IDs match.
4. **When this step starts** offers:
   - **Reuse an available session.** Continue the most recent available session
     for this target. If none is available, start a new session. For an explicit
     target, do not imply that any session with the same profile qualifies.
   - **Start a new session.** Always start a new conversation for this step.
5. **When this step ends** offers:
   - **Complete the session.** Close this session. The workflow cannot reuse it
     later.
   - **Park the session.** Stop the agent but keep the conversation available
     for reuse or manual follow-up.
6. The Back control returns to the profile list.
7. The existing **Save changes** action persists all three step settings.

The component does not use the old combined labels, such as **Park and reuse the
previous session**. Those labels mix source and destination behavior.

Profile health, workflow-default fallback, conditional-session incompatibility,
and dirty tracking remain workflow-specific. The selector can reuse
hierarchical picker primitives without using model-specific data types.

A synchronized workflow permits opening and navigating the selector but disables
mutations. When a step has a conditional `configure_session` action, recipient
changes remain disabled with visible guidance to remove the rules first.
Initial targeting does not mean restoring original ACP model settings.

The closed trigger shows the explicit target's label, including source step
name, rather than displaying an empty profile as **No profile override**.
Draft derivation uses the full edited step list supplied through
`workflow-pipeline-editor-panels.tsx`. Rename and profile edits update labels
immediately; invalid references remain visible until repaired. The save
coordinator owns save/discard, including changes across multiple steps.

When a draft reorder, source removal, or override removal invalidates a target,
keep the selected source visible with an error and identify each dependent step.
Provide **Choose another target**, **Use no profile override**, and the existing
discard/undo path. Disable Save until the final draft is valid. A replacement
target preserves the start/end policies. Undo restores the previous reference.
Use target repair updates before the source mutation when each intermediate
state is valid; if no safe save order exists, ask the author to repair/save the
dependent steps first. Do not silently clear references or invent an atomic
multi-step API. Server rejection preserves the remaining draft and names the
affected steps, including edits made by another client. Synced workflows show
the error and direct repair to the source file, with no local mutation controls.

## Mobile design contract

- **Desktop outcome:** The step header opens a popover for the profile and both
  lifecycle settings.
- **Mobile entry point:** The same trigger appears in the step card.
- **Nearest shipped exemplar:** The new-task profile selector supplies
  `AgentLogo` treatment. `ModelConfigSelector` supplies nested navigation.
- **Hierarchy:** A fixed lifecycle row precedes search and grouped recipient
  choices. **Session lifecycle** opens one focused view with both groups.
- **Presentation:** A phone uses an inset bottom drawer. A desktop uses a
  popover.
- **Geometry:** Each phone row has a 44 px active dimension. The drawer uses
  `100dvh` constraints, one internal scroll region, and safe-area padding.
- **Surface rationale:** This is a temporary configuration choice, so the
  existing inset drawer fits. Reuse `MobilePickerSheet`, which already has
  settings consumers, and add a fixed-content slot for lifecycle/search above
  its scrolling children. Do not copy its shell. Its implementation is currently
  `components/task/mobile/mobile-picker-sheet.tsx`; moving it to a shared path
  is optional and must preserve every consumer. Keep desktop density separate
  from coarse-pointer hit areas. The search keyboard reduces the list viewport;
  lifecycle navigation stays outside that list.
- **Responsive selection:** Retain `useResponsiveBreakpoint` for this
  click/search selector's phone drawer and wider popover. Test coarse-pointer
  tablet containment and touch targets. `useTouchDrawer` is the existing choice
  when a disclosure requires a pointer-driven drawer alternative; it is not a
  required second responsive path for this selector. Do not add a parallel hook.
- **Navigation:** Back returns to the profile list. Close returns focus to the
  trigger. The keyboard does not cover profile search.
- **Shared logic:** Both viewports share filtering, normalization, draft updates,
  dirty tracking, and save behavior.
- **Mobile evidence:** Playwright selects both lifecycle settings, saves,
  reloads, and checks containment and horizontal overflow.

## Explicit recipient contract

Add optional `session_target` to `WorkflowStep`, `StepDefinition`, step DTOs,
frontend HTTP/WS types, and workflow drafts:

```json
{"session_target": {"kind": "initial"}}
{"session_target": {"kind": "step", "step_id": "implement-step-id"}}
```

Absence means the existing `agent_profile_id` resolution path. A nonempty
`agent_profile_id` and `session_target` are mutually exclusive. Target kinds
are a closed union. `initial` forbids `step_id`; `step` requires it. Unknown or
malformed values are errors, never default routing. Clearing the field with
explicit null returns to legacy routing; PATCH omission preserves it.

Both REST and MCP use the same controller target validation. Add target schema
and forwarding support in `internal/mcp/server/config_handlers.go`, then request
decoding/mapping in `internal/mcp/handlers/config_workflow_handlers.go`. Extend
`workflow_step_parity_test.go` with explicit target create/update/clear cases;
its existing payloads do not exercise the new field. Preserve omission versus
null through each layer, including emitted `workflow_step.*` payloads.

A `step` target must name an earlier position in the same workflow, whose
configuration has a direct profile override and no target of its own. This
bounded source rule avoids recursive references. Workflow transition cycles
remain supported; source availability is conditional on the path taken.
Deletion, reorder, and profile removal must validate incoming references.
Coordinated saves repair dependents before removing their source. A failed or
partial save must preserve unsaved drafts and expose the validation error.

Persist the target as nullable JSON in `workflow_steps.session_target` using
the repository's existing JSON conventions and replayable migrations on both
databases. Do not overload event actions or `agent_profile_id` with sentinels.
Keep the full workflow schema and the task repository's stub `workflow_steps`
projection in `base_schema.go` aligned. Audit lifecycle-column insert paths in
`defaults.go` and `workspace_bootstrap.go`, and the mapping in
`config/workflows/loader.go`. An intentionally omitted target in built-in rows
must yield the documented legacy null default, with a regression test. Inspect
task `workflow.go` for workflow-deletion cleanup; `builtin_workflow_step_rows.go`
only finds IDs and is not a target-column mapping that needs an automatic edit.
Portable steps represent a source with `step_position`, following
`pull_from_step_position`; two-pass import allocates IDs, then resolves targets.
Duplicate positions and unresolved references are errors. Duplication and
template instantiation remap source IDs through the existing `RemapStepID` map.
Sync equality and remapping include targets.

Export workflows containing explicit targets with portable version 2. Continue
reading version 1 and emitting it for workflows without targets. Update the
single version gate, `workflow/models.WorkflowExport.Validate` in `export.go`;
`workflowsync/service.go:parseExport` already calls it. Keep decoding and schema
docs aligned. A reader that cannot
interpret routing must reject the version rather than ignore the target and
send prompts to the wrong agent. A mixed export uses version 2 for its envelope.
Reject non-null `session_target` fields in a version 1 document. Recognizing
version 2 never bypasses closed-kind or source-reference validation.

## Recipient bindings

### Initial provenance and entry routing

`originalTaskSession` resolves original identity. First-session creation
atomically saves write-once `workflow_initial_session` metadata with `session_id`
and logical `agent_profile_id`. The snapshot survives session deletion and
workflow changes. A replacement cannot acquire the original marker or change
the snapshot. Task duplication strips it. Historical IDs cannot resolve across tasks.

Older tasks use conservative marker and timestamp resolution. Backfill only
unambiguous identity. Missing or ambiguous provenance produces a visible error.
Neither the current primary nor mutable assignment defines the original.
Before deletion, snapshot the original identity. Without that identity, fresh
fallback cannot claim to recover the missing profile.

Task metadata keeps one bounded `workflow_session_route` for the latest entry:
operation identity, destination step, target/profile snapshot, source and
destination session IDs, and phase (`prepared` or `committed`). This retry record
does not define recipient provenance. Conditional repository operations use
existing transition and lifecycle serialization. Session insertion and the
prepared route commit together. Promotion and the committed phase advance
together. Preflight credentials before these transactions. Runtime calls stay
outside them. Runtime continuation and source cleanup require separate ownership
checks.

Profile destinations reject obsolete entries before replacing the route. A newer
accepted profile entry may replace an unfinished or committed route; this gate
does not reconcile the prior runtime. Task deletion removes the route and
duplication strips it. A deleted or terminal profile destination cannot be
reused. The same accepted profile entry cannot allocate again when its recorded
destination is missing, failed, terminal, or has uncertain ownership;
re-admission is refused. Only a distinct accepted profile entry may allocate a
fresh destination under its start setting. The fence does not restart a runtime
or replay a prompt. Explicit initial/step targets keep their separate
replacement rules.

Test prepared/committed restart and rollback on both
databases. Extend existing task metadata transaction helpers; do not assume
unconditional `SetTaskMetadataKey` provides compare-and-set or write-once safety.

### Source-step bindings

Task-owned `task_workflow_session_bindings` identifies each source step's
selected session. Its key is `(task_id, target_key)`. Fields retain `workflow_id`,
logical `agent_profile_id`, nullable `session_id`, and step-entry identity.
The internal target key is `step:<workflow-step-id>`. Initial provenance remains
in the task snapshot.

Each successful entry to a direct-profile step records its selected session
against that step. This includes keeping the current session and reusing a
session originally created elsewhere. Re-entry replaces that step's binding.
A Review entry targeting Implement reads Implement's binding; Review does not
rewrite it. If reuse falls back to a new conversation, later Review entries
still resolve against the source step's binding. This makes the source reference
literal, not a moving alias for every conversation using its profile.

`handleSpawnSession` sets server-only
`LaunchSessionRequest.PreserveWorkflowSourceBinding` for every spawn, including
calls without verified `SpawnOrigin`. `launchStart` carries this value into
`startTaskOptions`. When true, `startTask` skips its source-binding write.
The current-step fallback still supplies launch configuration.
`seam1StartPayload` and `replayCeilingLaunchStart` retain the value as
`preserve_workflow_source_binding`. An absent value defaults to false.
Ordinary starts, implicit initial starts, and workflow re-entry retain their
existing binding behavior. `SpawnOrigin` remains attribution data.

Persist bindings with the routing commit before any entry prompt or source
retirement. Reuse the existing task transition and step-entry serialization and
operation IDs for idempotence. Retried delivery of one entry reads its committed
destination; it must not create another session for `new`. Stale operations
cannot overwrite a later step binding. Asynchronous `session_step_history` is
audit data and must not become routing authority.

Session deletion clears the binding's session pointer but retains profile
identity for the documented fresh-session fallback. Task deletion removes its
bindings. Workflow/source-step deletion removes affected step bindings after
reference validation. The initial snapshot survives a task changing workflows.
Bindings never copy into duplicated tasks or workflow exports. Extend the
existing `task` required-store descriptor and fixed conformance adapter;
do not add another schema owner.

## Explicit routing flow

1. Resolve a typed destination containing target kind, source identity, logical
   profile, and an optional exact session ID. Initial uses its immutable snapshot;
   step uses its latest binding and the source step's current direct profile.
2. If no source binding exists because the step was skipped, use its configured
   profile with no candidate. A profile change invalidates the old candidate.
   Do not run the source step's entry actions.
3. For `reuse`, validate the exact candidate's task, profile, nonterminal state,
   and existing lifecycle eligibility. Never call newest-by-profile lookup for
   explicit targets. Missing or terminal candidates mean fresh creation;
   lookup errors or unresolvable profiles abort rather than masquerading as absence.
4. For `new`, discard the candidate even when its profile matches the active
   profile. Reusing the exact active session performs no retirement. Any change
   of session uses the source step's end setting, including same-profile changes.
5. Preflight the selected session's executor and credentials. Fresh creation
   retains the existing task environment and executor inheritance. Resolve
   dynamic logical profiles through the existing dynamic-launch path, never
   snapshotting a transient execution candidate as the logical profile.
6. Prepare/promote and persist the destination with the entry identity and any
   source-step binding update. On failure, retain the source and previous
   binding. Recheck eligibility at promotion; a candidate that became terminal
   uses the existing fresh-creation fallback.
7. Transfer queued prompts and pending moves, retire the departing session with
   existing stamped stop intent and rollback behavior, then execute entry actions
   with the destination ID. Preserve completion-signal and question barriers.

Use the same target resolver for `preflightWorkflowStepCredentials`,
`prepareWorkflowStepSession`, manual moves, queued moves, automatic advancement,
direct engine entry, and no-session task start. Carry the resolved selection
through preflight and preparation, then revalidate under the lifecycle guard.
Do not independently choose different candidates on either side of preflight.
Transport checks apply after recipient resolution for ACP and passthrough.

Initial task start binds the first session once; a start step targeting initial
must not create a throwaway session and immediately replace it. Subsequent
entries honor `new`. The source step is required whenever an existing session
is retired. Initial targeting with conditional `configure_session` remains
invalid; that feature still acts only on the immutable original session.

Explicit resolution failures use existing workflow/session error surfaces and
leave prompts undelivered. Log target kind, source step, destination session,
logical profile, and reuse/fresh reason without prompt content or credentials.
Validate source workflow membership on writes and reads, and task/session pairs
before promotion. A corrupt binding cannot route across tasks or users.

## Verification design

Backend tests prove these four combinations:

| Start | End | Expected result |
| --- | --- | --- |
| `reuse` | `complete` | Reuse an eligible destination and complete the source |
| `new` | `complete` | Create a destination and complete the source |
| `reuse` | `park` | Reuse an eligible destination and park the source |
| `new` | `park` | Create a destination and park the source |

Focused persistence tests prove separate defaults and round-trip behavior.
Portable, template, duplication, and sync tests prove that each field remains on
its step.

Transition tests prove that the source end setting and destination start setting
come from different steps. They cover legacy, manual, queued, and direct engine
entry paths. Existing tests retain delayed callback, durable intent, stop error,
promotion race, and queue rollback coverage.

Frontend tests prove logos, profile search, separate start and end choices,
compact summaries, dirty state, read-only behavior, and desktop/mobile parity.

Desktop E2E saves different lifecycle combinations on multiple steps. Runtime
identity proves reuse versus new session and complete versus park. Mobile E2E
uses both choice groups and checks focus, touch size, safe areas, and overflow.

## Security

Existing workflow authorization and sync read-only guards protect both fields.
Session selection stays task-scoped and profile-matched. Stop-intent metadata
contains internal identifiers but no credentials or prompt content.

## Observability

Profile-switch logs include source step ID, destination step ID, start setting,
end setting, source outcome, and destination outcome. Stop-event suppression
logs include session ID, execution ID, and intent stamp.

## Implementation plans

- [Spawned-session binding isolation](../../../plans/spawn-session-workflow-binding/plan.md)
- [Queued session ownership](../../../plans/queued-session-ownership/plan.md)
  records the original parking and admission implementation through the paired
  [inspection and queue design](queued-session-ownership.md). Stop-intent
  tombstones remain callback evidence, not current activation policy.
  The [session-open decision](../../../decisions/2026-09-18-session-open-resumes-conversation.md)
  supersedes parking-based recovery suppression. Opening an earlier conversation
  follows normal recovery without changing its workflow recipient role.
- [Explicit session targeting](../../../plans/workflow-session-targeting/plan.md)
- [Same-profile fresh-session repair](../../../plans/workflow-same-profile-new-session/plan.md)
- [Completing-step session continuity](../../../plans/completing-step-session-continuity/plan.md)

## Manual move recipient focus

Requirement `REQ-TASKS-WORKFLOW-PROFILE-SESSIONS-003` maps to this section.
This extension was implemented on 2026-09-19. Tasks owns it because workflow
entry routing determines the recipient. UI owns its existing panel primitives.

### Entry correlation

`useWorkflowStepMove` currently discards the move response. Background handlers
preserve nonterminal pins, and Dockview can preserve another panel on insertion.
Neither mechanism expresses the user's manual move intent.

Add optional `workflow_entry_identity` to the HTTP move response and its web
types. Capture the committed transition identifier in `MoveTaskWithOptions`
before its task refresh. Format it with the existing workflow entry identity
convention. Do not derive it from the refreshed task or treat `move_id` as the
route operation ID. A no-op move omits the identity.

Use `workflow_session_route.entry_identity`, `destination_step_id`,
`destination_session_id`, and `phase` from the accepted task projection.
Require the response identity, requested step, committed phase, and task-owned
session to match. Carry committed route metadata through the existing
`task.updated` publication after promotion if that publication omits it.
Preserve existing stale-projection guards. Do not predict the recipient from
preview data, session creation order, primary promotion alone, or profile name.

### Local intent and presentation

Add one ephemeral focus intent per active task presentation, owned by shared
store actions. Record request sequence, presentation token, task, workflow,
destination step, and manual navigation revision when the move starts.
Bind its entry identity only after the matching response succeeds. Reconcile
against already-received state and subsequent updates, in either order.

Cancel on error, unmount, presentation change, task departure, later explicit
session selection, or replacement by a newer request. Selection away and back
still cancels. Reuse the manual navigation revision that `setActiveSession`
already advances; do not infer user action from automatic Dockview callbacks.

After the destination row is available, clear the earlier pin and update active
session plus remembered selection atomically. Retain a one-shot presentation
request until the target panel exists. Dockview consumes it after session-panel
creation and bypasses preserved-panel restoration for this request only.
Phone consumes the same request to select chat and close the step picker.
Acknowledgement clears it. Never reuse the short tab-pointer intent TTL for an
asynchronous workflow entry. Session selection cannot call launch or send APIs.

### Mobile, recovery, and compatibility

Reuse `session-mobile-layout.tsx` and `MobileSessionsPicker`: direct chat is the
primary content, and the inset picker remains a temporary session choice.
Keep the existing transcript scroll owner, dynamic viewport, safe-area spacing,
and touch geometry. Do not autofocus the composer or open the phone keyboard.

No database migration, routing change, or new runtime flag is required. Intent
is browser-local and disappears on reload. Old servers without entry identity
retain existing selection behavior. Reconnect reconciliation uses accepted task
and session projections and cannot revive cancelled intent. Missing, malformed,
foreign, or ambiguous targets preserve selection. Existing errors remain visible.

See the [implementation plan](../../../plans/workflow-session-focus/plan.md)
for the desktop/phone preview and race coverage. Existing routing diagnostics
remain sufficient; no new metric or prompt logging is required.

## Related decisions

- [Make workflow step profile-session switching explicit](../../../decisions/2026-08-31-workflow-profile-session-switch-policy.md)
- [Task model unification](../../../decisions/0004-task-model-unification.md)
- [Agent model unification](../../../decisions/0005-agent-model-unification.md)
