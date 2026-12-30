---
status: draft
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-001
  - REQ-TASKS-WORKFLOW-PROFILE-PINNING-002
---

# Workflow Step Profile Pinning System Design

## Purpose and boundaries

The task record owns the profiles that route its workflow steps. This design adds
a pinned record and a durable per-step choice. It reuses session bindings, session
policies, the move transaction, and the preview. It does not own agent profile
contents or workflow settings.

Two causes combine in the reported failure. `resolveStepAgentProfileForTask`
reads the step's live profile. `resolveBoundSourceWorkflowSessionWithProfile`
then rejects a recorded binding whose profile differs, which starts a fresh
session. Stable resolution fixes both; the binding check stays unchanged.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-WORKFLOW-PROFILE-PINNING-001` | [Pinned record](#pinned-record), [Pin eligibility](#pin-eligibility), [Capture](#capture), [Resolution](#resolution), [Workflow change](#workflow-change) |
| `REQ-TASKS-WORKFLOW-PROFILE-PINNING-002` | [Step choice](#step-choice), [Preview contract](#preview-contract), [User interface](#user-interface) |

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| `task/models` | Typed pinned record, decoding, and lookup |
| Task SQL repository | Upgrade classification, write-once capture, recapture on workflow change, protected columns |
| Orchestrator start paths | Request capture after admission, before final profile resolution |
| Orchestrator profile resolver | One precedence used by start, move, target, ensure, and preview |
| Task move service | Validate and save a step choice with the move |
| Move options (web) | Agent picker, outcome line, field order, and preview refresh |

## Data and contracts

### Pinned record

A new nullable TEXT column, `tasks.workflow_profile_snapshot`, stores JSON:

```json
{
  "workflow_id": "wf-1",
  "default_profile_id": "profile-default",
  "steps": [{"step_id": "implement", "profile_id": "profile-luna"}]
}
```

Include every step without `session_target`. An empty `profile_id` means the step
inherits the default; an empty default means neither supplied a profile. NULL
means unpinned. Malformed data returns a routing error, never an empty record.

Keep it separate from `tasks.workflow_agent_overrides`. That map records explicit
user choices and appears as such in the interface. Mixing captured defaults into
it would make every started task look customized and lose the Workflow default.

Only the capture and workflow-change statements write the column. Generic task
updates omit it, so a stale in-memory task cannot erase it. Include it in task
scans and expose it in the task DTO when its workflow matches the task. Task
duplication and exports do not copy it.

Add both columns in this design through the replayable SQLite/PostgreSQL
migration path after the legacy workflow foreign-key rebuild, beside
`workflow_agent_overrides`. Update the store-conformance upgrade fixture and
manifest.

### Pin eligibility

Session rows cannot prove whether a task started, because deleting a session
removes its row. A second nullable TEXT column, `tasks.workflow_profile_pinning`,
holds durable eligibility:

| Value | Meaning |
| --- | --- |
| `eligible` | The first agent start captures the record |
| `live` | The task never pins and follows current settings |
| NULL | Not classified; capture treats it as `live` |

Every task insert writes `eligible`. After all evidence tables exist, startup
classifies only NULL rows in one statement. An interrupted upgrade can therefore
replay, and tasks inserted by an older binary after a rollback are classified on
the next upgrade.

Classify a row as `eligible` only when all evidence says it never started:

- Its state is `TODO` or `CREATED`.
- Every remaining session that is not ad hoc is `CREATED` with no start attempt.
- Its initial-session metadata is absent or names a remaining session.
- It has no usage event and no source-step binding with a removed session.

Every other row becomes `live`. Ambiguous history keeps today's behavior: a task
whose only prepared session was deleted can stay live unnecessarily. One earlier
start leaves no evidence: the task predates initial-session metadata, returned to
`TODO` or `CREATED`, lost every session, and has no usage event or binding. Such
a task cannot be distinguished from an unstarted one and becomes `eligible`.

Generic updates never write this column, and session deletion does not change it.

### Step choice

Move and move-preview requests, over HTTP and WebSocket, add the optional
top-level string `step_agent_profile_id`:

| Value | Meaning |
| --- | --- |
| Omitted | Keep the task's saved choice |
| Nonempty | Use this profile for the destination step |
| Empty string | Remove the destination step's choice |

Decode it as an optional pointer so omission and clearing stay distinct. It stays
outside `entry_options`, which describe one entry and are consumed by it.

Store a choice as that step's entry in `workflow_agent_overrides`, the existing
durable routing record. Replace only the destination's entry. A map for another
workflow is replaced by one for the current workflow. Only an empty request value
removes an entry; the server never infers removal from equal profile IDs.

`source_profile_id` is provenance and records the baseline at selection time.
When there is no baseline, store the chosen profile in both ID fields. The
shipped decoder accepts that form and routes to the replacement, so an older
binary can load and run the task. Never write an empty source. The creation path
still drops self-replacements, so this edit uses its own constructor. Readers
must not treat equal IDs as an absent choice.

## Control flow

### Capture

`startTask` and `StartCreatedSession` call one repository operation after ceiling
admission and before they claim or create the session. A prepared session that is
launched on step entry uses the same operation. `startTask` currently resolves a
preflight profile before admission; it resolves again from the captured record.
A prompt that starts a prepared session applies the record on every attempt, so a
start that failed after capture cannot leave the session on its earlier profile.
Ad hoc sessions keep the profile they were created with.

In one write transaction that follows the existing step-then-task lock order, the
operation exits unless all hold:

1. The task has a workflow, is not an Office task, and has no pinned record.
2. The requested start is not ad hoc and will run an agent.
3. The task's eligibility is `eligible`.

It then reads the workflow default and steps with one statement in that
transaction and writes the record, so concurrent settings edits cannot mix two
versions. A task whose workflow no longer exists stays unpinned. A competing caller reads the winner's record. The start does not infer
eligibility from session history.

An explicit caller profile still controls its own first session. Capture always
records workflow settings, never that caller value. A failed launch keeps the
record, so a retry uses the same profiles.

Session-row insertion is too early because opening a task can insert a `CREATED`
session. The later `STARTING` write is too late because it could record settings
newer than the profile already selected for that launch.

### Resolution

For a step without a session target in the task's workflow, use the first match:

1. The step's entry in `workflow_agent_overrides`. A matching
   [agent rule](workflow-conditional-agent.md#resolution) comes before an entry
   that was not chosen in a move.
2. When pinned, the recorded step profile, then the recorded default.
3. When pinned and the step is absent from the record, the live step profile,
   then the recorded default.
4. When unpinned, the live step profile, then the live default.

Session targets remain authoritative. Resolving a target's source step applies
the same order to that source step, so its effective profile equals the profile
stored in its binding. A step changed from a target to a profile is absent from
the record and follows rule 3. A deleted step has no route.

Put this order behind `resolveStepAgentProfileForTask`. `stepProfileInputs`
supplies the same values to `resolveTaskAgentProfile` and move preview. The
completing-step check and source-binding write use the effective own profile. No
caller reads `step.AgentProfileID` directly for task routing.

### Workflow change

The workflow-changing write already records a step transition with both workflow
IDs. When they differ and the task is pinned, that transaction replaces the
record with the destination's current profiles. This covers manual, bulk,
workflow-deletion, and transfer paths through one boundary. An unpinned task
stays unpinned. The change-workflow agent map keeps its existing behavior.

### Move with a choice

1. Authorize the move, load the current task, and resolve the destination step.
2. Reject a choice combined with `workflow_change`, on a non-move, on a session
   target, or on a completing step without agent work.
3. Reuse change-workflow validation for profile eligibility and executor
   compatibility.
4. Build a candidate task with the edited map. Run the existing session,
   credential, and executor preflight against that candidate.
5. Lock the workflow, its relevant steps, and the task in the existing order.
   Compare the routing inputs validated in step 4 with the current rows.
6. If they match, apply the single-step edit to the locked map and commit it with
   the step or queue transition. If they differ, roll back and return a conflict.
7. Publish the ordinary task update and move events.

The compared inputs are the task's workflow, step, and pinned record; its saved
choice for the destination; the destination's profile and session target; and the
workflow default. Other steps' choices are not compared, so they are preserved
without causing a conflict. Settings writers must serialize with this check on
both databases.

The conflict is a new stable error code because the existing move conflict means
that another move is pending. It leaves the task unchanged. The form keeps its
draft, refreshes the preview, and asks the user to review and retry. The guard
applies whenever the request includes the field, for immediate and
capacity-queued moves. Promotion later resolves the saved choice again.

Generic updates and step admission preserve the locked row's map. Creation,
explicit workflow change, and this edit are its only writers. A move waiting for
capacity keeps the choice because it is task state.

After entry, `recordWorkflowSourceBinding` records the selected session under
the chosen profile. Later steps targeting this step find that session.

### Preview contract

The preview applies the same edited candidate without saving it. Its response
adds `step_agent`:

| Field | Meaning |
| --- | --- |
| `mode` | `choice`, `follows_initial`, `follows_step`, or `none` |
| `effective_profile_id` | Profile after the saved or drafted choice |
| `has_saved_choice` | Whether the task stores a choice for this step, before the draft |
| `baseline_profile_id` | Profile for Workflow default; empty means the current agent |
| `baseline_source` | `step`, `workflow_default`, or `none` |
| `source_step_id` | Followed step when `mode` is `follows_step` |
| `source_step_name` | Display name of the followed step when `mode` is `follows_step` |

The server owns this projection so web code does not duplicate routing. Profile
names come from the existing authorized profile store. Include the drafted
profile in the request key. Include saved choices and the pinned record in the
invalidation revision. Preserve the late-response guard.

## User interface

The approved layout answers one question first: which agent does this step? The
shared move fields use this order on every surface:

1. The Agent picker, when `step_agent.mode` is `choice`.
2. Instructions, marked optional.
3. More options, collapsed, with clear-context and skip-prompt. It opens when
   either value is set and cannot hide a selected value.

This covers the full stepper hover, the compact disclosure and its touch drawer,
and `WorkflowMoveOptionsForm`. Phones have no step disclosure: they open that
form from the next-step control or a task's actions. The same form serves the
desktop next-step popover and task menu dialog. Keep one draft hook for all
surfaces. The two checkboxes keep their labels, payload, and behavior.

### Agent picker

Reuse the Change workflow combobox, field styling, and eligible-profile hook. The
first item is Workflow default with the baseline name in parentheses. When there
is no baseline, name it Current agent. List the other eligible profiles after it;
omit ineligible profiles, and omit the baseline profile unless it is also the
saved choice.

The draft has three states: untouched, choose, and reset. The move omits the
field, sends the profile ID, or sends an empty string respectively. Selecting
Workflow default produces reset when a choice is saved, and untouched otherwise.
There is no separate Reset action.

Use `has_saved_choice`, not profile equality, to select the initial item. A saved
B over a baseline that later becomes B still shows B as a task choice, and
Workflow default remains selectable. Show "Only for this task" below a choice.

### Outcome line and details

Replace the current preview summary wording:

| State | Collapsed step | Expanded options |
| --- | --- | --- |
| New session | Starts a new session · 6 Luna | Starts a new session |
| Continues a source step | Continues Implement's session · 6 Luna | Same |
| Continues the initial session | Continues the initial session · Opus | Same |
| Keeps the current session | Continues the current session · Opus | Same without a picker |
| No session | Existing no-session text | Same |

Name the agent in expanded options whenever there is no picker. Keep existing
unknown, loading, retry, retained-override, and changed-model feedback on this
line; simplifying it must not hide a warning. The information control opens the
existing details inline. Expanding options no longer opens those details.

The touch drawer title names only the destination, and its description is
removed. Keep an accessible drawer description if the primitive requires one.
Place the outcome line above a full-width Move action and remove Cancel there.
Desktop dialogs keep their Cancel action.

### Interaction and errors

The profile list is portaled outside the hover surface. Treat it as part of the
disclosure for pointer leave, outside press, and focus. Escape closes the list
first, then the disclosure, and returns focus. The touch drawer keeps one scroll
owner and safe-area clearance. Desktop fields use 28px and touch targets at least
44px.

An unavailable selection stays visible with "<agent> can't run on this task. Pick
another agent." A routing conflict uses its own message. If the preview fails,
keep the move available and hide only an unknown picker. Keep the last selection
for the open form during refresh. Closing the surface discards the draft.

## Failure and recovery

| Condition | Outcome |
| --- | --- |
| Capture read or write fails | The start fails with the existing launch error; no session is launched |
| Malformed pinned record | Routing error; no fallback to live settings |
| Pinned profile unavailable | Existing profile error; a step choice on the next entry can replace it |
| Invalid step choice | Validation error; task, map, and form remain unchanged |
| Routing inputs change during validation | Conflict error; task and map unchanged; draft kept, reason shown in the form, and preview refreshed |
| Launch fails after a committed move | Task stays on the destination with its choice; existing retry applies |
| Binary rollback | The old version ignores both added columns and follows live settings; it can read and route every saved choice |
| Upgrade after a rollback | Existing pins and eligibility apply again; unclassified tasks are classified. An `eligible` task first started by the older binary pins at its next start |

## Observability

Log capture and recapture with task, workflow, and step count. Add the resolution
source (`choice`, `pinned_step`, `pinned_default`, `live`) to the existing routing
log. Do not log prompts, credentials, or profile contents. No metric is needed.

## Related decisions

- [Pin workflow profiles per task](../../../decisions/2026-12-28-task-workflow-profile-pinning.md)
- [One-shot move options](../../../decisions/2026-08-13-workflow-move-overrides.md)
