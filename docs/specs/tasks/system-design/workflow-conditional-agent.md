---
status: current
system: tasks
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-003
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-005
---

# Conditional workflow step agent design

## Purpose and boundaries

Tasks own the rule contract, its evaluation, and its portability. This design
adds one input to [fixed-profile routing](workflow-step-fixed-profile-routing.md).
Session reuse, retirement and launch retain their existing policies. Entry also checks the selected profile before switching sessions.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001` | [Initial agent](#initial-agent), [Resolution](#resolution), [Eligibility](#eligibility), [Failure and recovery](#failure-and-recovery) |
| `REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-002` | [Rule contract](#rule-contract), [Editor](#editor) |
| `REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-003` | [Portability](#portability) |
| `REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-004` | [Step settings](#step-settings) |
| `REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-005` | [Workflow overview](#workflow-overview), [Step header and moves](#step-header-and-moves) |

## Rule contract

Rules are one `on_enter` action in the existing `workflow_steps.events` JSON:

```json
{
  "type": "select_agent_profile",
  "config": {
    "rules": [
      { "initial_agent_name": "codex-acp", "agent_profile_id": "<profile id>" }
    ]
  }
}
```

This follows `configure_session`, the existing family rule, and
`run_code_review`, the existing action that stores a profile ID. It needs no
column or migration, and existing step create, update, snapshot, WebSocket,
external API, and MCP payloads already carry it. A dedicated column would touch
every step reader and writer and give no additional guarantee.

`workflow/models` owns parsing beside `ParseConfigureSessionRules`.
`ValidateStepEventsWithRouting` rejects:

- more than one action per step, an empty rule list, or a blank field;
- a duplicate `initial_agent_name`;
- coexistence with `session_target` or `configure_session`.

A fixed `agent_profile_id` is allowed and is the fallback. The action is a
routing declaration, not an effect. `stepentry.ownershipTable` classifies it
like `configure_session`, and `dispatchOnEnterActions` treats it as already
handled. The engine does not compile it. `StepRunsOnEntry` is unaffected.

## Initial agent

The initial agent is a write-once task metadata value, `workflow_initial_agent`,
separate from `WorkflowInitialSessionSnapshot`. The snapshot identifies the first
*created* session for session targeting, and that session may never run.

| Value | Meaning |
| --- | --- |
| Absent | The task's first session predates this feature. Never recorded. |
| `{}` | A workflow session exists, but no agent has run. |
| `agent_name`, `workflow_step_id` | The initial agent family and the first step. |

The transaction that inserts the first workflow session and its snapshot writes
`{}`. The first workflow session to enter `RUNNING` replaces it, in the
transaction that writes the state. `RUNNING` is the earliest state that proves
the agent started: preparation never reaches it, and a failed launch goes from
`STARTING` to `FAILED`. All `RUNNING` writers share one repository helper, which
ignores separately opened tabs.

- `agent_name` is the logical family from the session's profile snapshot. It
  stays stable after profile deletion. A Dynamic profile records the Dynamic
  family, not its routed candidate. Routing replaces the session's profile
  snapshot with the candidate, so a session with a route generation above zero
  records Dynamic.
- `workflow_step_id` is the task's step in that transaction. It is empty when the
  agent ran outside a workflow.

A family that cannot be resolved is recorded as empty, so a later agent cannot
take its place. Full-row task writes keep the stored value, because their copy
may predate the first run. PostgreSQL writers lock the task row before the
session row.

Rules are skipped when either field is empty or missing, or when
`workflow_step_id` equals the step being resolved. Without the first-step check,
a start step with a matching rule would launch Codex, then resolve to Claude on
the next read of the same step.

Tasks from before this change ignore rules for life. Inferring the family alone
would be possible, but the first step is not reliably recoverable, and a wrong
guess would switch the agent on return to that step. No backfill is attempted.

Moving to another workflow leaves the value unchanged. The old step has no
counterpart there, so rules apply normally, and returning restores the match.
Workspace transfer is the exception, described in [Portability](#portability).

## Resolution

Add one read-only orchestrator helper that returns the matched profile, no
match, or an error. It reuses the family classification behind
`selectConfigureSessionRuleWithResolver`, extracted to accept family names, so
hand-authored names such as `Claude` resolve the same way in both features.

The helper takes the task and the destination step. It does not compare their
workflows, because preview and preflight run while a moving task still names its
old workflow. Step IDs are unique across workflows. Task replacements keep their
workflow check, because they belong to one workflow.

Order for a step without a session target:

1. The agent chosen for that step in a move.
2. The matching rule's profile.
3. The task's creation-time replacement for that step.
4. The pinned or live step profile, then the matching workflow default.
5. The existing current-session or task-level fallback.

A step choice and a creation-time replacement share `workflow_agent_overrides`.
`SetWorkflowStepChoice` marks its binding with `chosen: true`; the creation path
leaves it unset. A record without the marker is a replacement. Older binaries
ignore the field. The rule helper returns no match for a chosen step, so
resolution, eligibility, and preview need no separate check.

In the preview's `step_agent`, a matching rule supplies the baseline with source
`step`. `has_saved_choice` excludes a replacement that a rule outranks, because
the step does not use it.

A pinned task reads rules from its workflow profile snapshot, which records them
as `agent_rules` for each captured step, in the same statement as the profiles.
A captured step without that field has no rules. A step absent from the snapshot,
an unpinned task, and a preview of a move to another workflow use live rules.

Rules come before replacements because a replacement is grouped by source
profile. Replacing Codex for Implement also replaces it for a Review step whose
fallback is Codex, and must not disable that step's rule.

`resolveStepAgentProfileForTask` owns steps 1 to 4 and gains an error result.
These readers must use it or the shared helper:

| Reader | Change |
| --- | --- |
| `resolveWorkflowStepProfileForTask`, `resolveStepAgentProfileForTaskID` | Propagate the error |
| `stepProfileInputs` and `resolveTaskAgentProfile` (`session_ensure.go`) | Resolve a match before consulting the ordinary `agentprofile.Input` fallback |
| `autoStartTaskForLoadedStep` | Abort launch on error; it is normally sessionless and uses the normal agent |
| `recordWorkflowSourceBinding`, `resolveWorkflowSessionTargetProfile` | Bind and look up the resolved profile |
| `previewStepAgentProfile` | Same result with read-only initial-session lookup |
| `completingEntryKeepsCurrentSession` | Ignore the declaration unless a rule matches |
| `workflowReviewProfileID` | Resolve for the task instead of reading `step.AgentProfileID` |
| `workflowStepRequiresSessionOwner` (MCP) | A step with rules requires an owner, except the first step or an unknown initial agent, where rules select nothing |

The coordinator and MCP task-creation readers describe tasks that have no
session, so the normal agent remains correct there.

`completingEntryKeepsCurrentSession` currently treats any `on_enter` action as
agent work. It must exclude `select_agent_profile` from that count and then ask
the rule helper. A match routes to the rule profile, like a fixed profile on a
completing step. A miss or skip leaves the declaration absent, so an otherwise
idle completing step keeps the finishing conversation instead of moving to the
workflow default. Entry, preview, and primary selection share this result.
The no-action early return in `processOnEnter` must ignore the declaration too.

## Eligibility

Existing preflight checks executor admission and Git credentials, and returns
early when the current session already has the profile. It does not check the
profile. Add one eligibility check for profiles selected by a rule. It uses a
narrow injected lookup over the agent settings store and runs after the session
choice is known:

| Profile state | Reuse current or parked session | New session |
| --- | --- | --- |
| Missing or deleted | Reject | Reject |
| Bound to another workspace | Reject | Reject |
| Disabled | Allow | Reject |
| Enabled | Allow | Allow |

The disabled row preserves `AC-AGENTS-PROFILE-DISABLE-001.5`: existing sessions
stay usable. Starting new work with a disabled profile would defeat the switch.

`preflightFixedWorkflowStepCredentials` runs the check before its same-profile
early return, so a manual move fails before the step changes.
`prepareWorkflowStepSession` repeats it before keeping, promoting, or replacing
a session, which covers automatic moves and changes made since preflight.
`previewStepAgentProfile` callers report failure as `profile_unavailable`.
Launches without a source session apply the new-session column. Resolution
itself does not check eligibility, so primary selection and recovery still
recognize an existing session. Steps whose profile did not come from a rule
keep their current behavior.

## Failure and recovery

- **No match or unknown provenance:** Behave as if the step had no rules. Log
  unknown provenance with task and step IDs, and add a move-preview notice.
- **Ambiguous family or several rules resolving to one family:** Return an error.
  The editor writes canonical IDs, so only hand-authored rules can cause this.
- **Task or session read failure:** Return the error. Never treat it as no match.
- **Ineligible selected profile:** Return an error naming the step and profile.
  Never retry with the normal agent.
- **Launch failure after successful entry:** The destination session owns the
  error and its existing recovery actions. The source session has already
  followed its end policy: a parked source can be reopened, and a completed
  source keeps its history. Do not undo the policy or pick another agent.

All other errors occur before the source session changes, through the existing
transition paths. Primary-session selection keeps its existing warn-and-skip
behavior on a resolution error.

## Portability

`BuildWorkflowExportWithError` replaces each rule's `agent_profile_id` with an
`agent_profile` descriptor, using the same conversion as review profiles. Add
export version 5, emitted only when a workflow contains rules. Readers accept
versions 1 to 5 and reject the action in earlier versions. If a rule profile
cannot be described, export fails with the step and family named.

Import reverses the conversion with option- and name-aware matching. It drops
an unmatched rule, removes the action when no rule remains, and returns an
`ImportWarning` with code `agent_rule_profile_unmatched`, the workflow, step,
and `agent_name`. Browser preview and import results show it through the
existing warning surface. Per-rule replacement pickers are not added.

`preflightSyncStep` checks rule descriptors and rejects the whole workflow on a
missing or ambiguous match. An existing binding for the same family is
preferred while it still matches. Workspace clone adds rule profiles to
`validateGraphProfiles`. Task transfer adds them to
`validateTransferEffectiveProfile`, because the destination step can select them.
Browser duplication already copies `events`.

An equivalent destination lane has a different step ID, so an unchanged
initial agent would activate a rule the task had been ignoring. In the transfer
transaction, update only its `workflow_step_id`:

1. If it equals the source step, set it to the destination step.
2. Otherwise, if the first step's name is unique in both workflows, set it to
   the destination step with that name.
3. Otherwise leave it. The first step has no counterpart to return to.

`agent_name` never changes. Lane equivalence already compares
normalized `events`, so a lane with different rules is still rejected.

## Editor

`WorkflowStepAgentProfileSelector` stays the fallback control. A new
`workflow-step-agent-rules.tsx` renders rule rows directly beneath the start
sentence, with pure helpers in a sibling module modelled on
`workflow-session-config-shared.ts`. Each row has a family select, the existing
responsive profile picker, and a remove action. Reuse `buildAgentChoices` and
`useHealthyAgentProfiles`, and retain unavailable saved values as options.

Adding a rule preselects the first unused family and an eligible profile of a
different family when one exists. A line below the rules says that other agents
use the choice above. With a session target or conditional session options, one
sentence naming the cause replaces the add action. With rules present, the
agent picker omits session targets and states how to get them back, and agent
overrides are not offered. A step that already holds a session target keeps it
visible. Clearing rules
is always an explicit user action.

Edits use the existing step draft, dirty tracking, and coordinated save, which
already serialize `events`. The move-preview revision key already projects
`on_enter` types and configuration. The task creation dialog is unchanged.

### Step settings

`workflow-step-options.ts` describes every optional setting once: its group, its
stored value, whether the step uses it, whether it can apply, and the updates
that add and remove it. `StepOptionsSection` renders the options in use as a
list and offers the rest in one searchable menu. Nothing new is stored.

- An option is in use when its value differs from a new step. Adding one writes
  a working value: a limit of 1, the previous step as feeder, or 24 hours before
  archiving. Plan mode also adds its exit action, with a checkbox to turn it off.
- Options that cannot apply are not offered: cancellation needs a completion
  move, task completion needs the final step, and a clean context needs a step
  without a fixed profile.
- Agent overrides are offered in the same menu, but shown by
  `SessionOverrideSummary` below the agent sentence, because they belong to the
  agent choice. It resolves model and option names from the agent catalog and
  falls back to the stored value. Its Edit action opens the existing editor.

### Workflow overview

`WorkflowStepCards` draws one card per step with its agent, automatic start, and
customized settings. `workflow-step-flow.ts` derives moves from the step events.
A move to the next step is the arrow between two cards. Other moves use lanes
below the cards, packed so that overlapping moves do not share a lane. Each lane
has a text alternative with its route. Reordering keeps its drag handle and
keyboard support.

Phones stack the cards and list the other moves as text inside the card, because
lanes would need horizontal scrolling. Selecting a card there scrolls the step
panel into view.

### Step header and moves

The name is a button that opens the existing name input. The start step checkbox
sits on the same row. The actions menu keeps Rename and Delete.

`WorkflowStepRulesEditor` lists every move as trigger and destination. Changing
a trigger moves the stored action to the new event, and only events without a
move are offered. The completion phrase keeps its own condition menu.

### Phone composition

The nearest exemplar is the event-rule list in `WorkflowStepRulesEditor`. Rows
stay inline, because rules are few and belong to the sentence above. Labels and
controls wrap in one column, the settings page remains the only scroll owner,
and the profile picker keeps its existing phone sheet, safe-area handling, and
focus return. The add-option menu uses the same sheet. Touch targets are at least 44 pixels; desktop controls use the
existing 28-pixel phrase size. Copy covers every supported locale.

## Security

Rules add no permission. Workflow edit authorization, workspace-scoped profile
checks, and credential preflight apply to the selected profile. Errors name
agent families and steps, not profile configuration.

## Observability

Log the initial family and selected profile when switching on a step with rules. No new
metric is needed.
