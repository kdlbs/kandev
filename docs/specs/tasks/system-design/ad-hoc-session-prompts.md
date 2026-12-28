---
status: current
system: tasks
requirements:
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-001
  - REQ-TASKS-AD-HOC-SESSION-PROMPTS-002
---

# Ad hoc session prompt delivery

## Purpose and boundaries

Tasks owns both prompt composition and workflow destination selection. The
agent runtime continues to deliver the composed input. The existing chat
renderer consumes the same stored message on desktop and phone.

## Requirement mapping

| Requirement | Design |
| --- | --- |
| REQ-TASKS-AD-HOC-SESSION-PROMPTS-001 | [Launch and persistence](#launch-and-persistence), [Composition and replay](#composition-and-replay) |
| REQ-TASKS-AD-HOC-SESSION-PROMPTS-002 | [Transition and destination](#transition-and-destination) |

## Launch and persistence

Give session.launch an optional ad_hoc boolean for additional start and
prepare requests. Set it in new-session-form-actions.ts through
buildStartRequest for every profile, including synchronous passthrough.
Keep shared builder defaults unchanged. Apply this to every NewSessionDialog caller including session-stopped-banner,
preview-plan-recovery and dockview-watermark. Leave session.fork in
conversation_fork.go unchanged. Validate after ResolveIntent, including
inferred intents, before side effects. Allow only start or prepare with
empty or user_action activation. Reject SessionID, WorkflowStepID, AutoStart,
session_open, session_focus, unknown activation, internal RecoveryAction
and every other intent. RecoveryAction is server-only. Reject a supplied
recovery_action key on ad hoc wire requests before typed decoding discards
it. Map invalid combinations to ws.ErrorCodeValidation in wsLaunchSession
in orchestrator/handlers/handlers.go.
Keep all existing task and launch authorization checks. This field conveys
creation purpose only. Clients cannot nominate a workflow owner or set
PreserveWorkflowSourceBinding. Map server-side helper creation to the same
direct prompt policy while retaining its current prepared-primary reuse rules.

Reject ad hoc start, prepare and helper launch requests for Office-owned tasks
with a validation error before attachment claims or session mutations. Office
launches remain scheduler-managed; their one-live-session rules do not support
an independently prepared auxiliary session.

Carry purpose through launchStartUntilAccepted, launchStart, startTask and
launchPrepare. Persist a server-owned ad hoc marker in the new session's
metadata at insertion, before acceptance, including workspace retry. Never
copy it from task metadata or a predecessor. Keep SessionMetaKeyOrigin
independent because executor_execute.go assigns task_initial by row order
and can remove that value on retry. Do not mark an existing managed row
permanently ad hoc when a helper reuses it. Bind that exception to the
submission. Do not reuse a prepared workflow primary for a new user tab.

An omitted flag preserves the [ordinary start](workflow-task-start-context.md)
contract for existing clients. Historical rows and old queue payloads lack
reliable creation purpose. Preserve their legacy behavior without guessing
from timestamps, a preview, the selected profile, primary status or copied
route metadata. No schema migration or transcript rewrite.

### Durable acceptance

Extend PreparedSessionSeed in task/models/prepared_session_seed.go including
Empty and ApplyToMetadata. For a real ad hoc submission create a bounded
NewInitialPromptSubmission from authorized input after attachment claim.
Seed it with the marker and preview in the same insert, including synchronous
start and workspace retry, before onAccepted can release the caller.
launchStartUntilAccepted currently sets only a preview. Record dispatch
attempt and provider acceptance using the existing initial submission
callbacks on fresh start as well as prepared start. Acknowledging session
creation does not settle the submission. In initial_submission_recovery.go
exclude marked sessions from legacyInitialSubmissionSource preview conversion.
Honor accepted, uncertain and blocked states. Preserve existing legacy rules
for old rows. Refuse partial replay of inline or unavailable attachments.

Add an optional server-authored DirectPrompt boolean to the persisted
InitialPromptSubmission JSON. Include it in submission comparisons and
round trips. Before insertion carry the same choice in the first ceiling
payload alongside PreserveWorkflowSourceBinding. When a helper borrows a
prepared primary, atomically claim its submission with DirectPrompt before
acceptance without changing row purpose. Never overwrite another pending
submission. If the claim conflicts use a fresh helper row. Keep this choice
bound to that attempt through second-stage deferral, queue send-now,
fresh recovery and dynamic relaunch. A later managed turn ignores it.

## Composition and replay

Resolve prompt purpose before step lookup, binding, fallback claims or
composition. For new ad hoc starts bypass workflow target reuse and source
rebinding. In PrepareTaskSession bypass the stored-step fallback. In startTask and
startCreatedSession bypass workflow profile resolution, switch tagging,
step configuration and forced workflow promotion even without ProfileExplicit.
Keep ordinary user focus and profile defaults. Guard task.Description
fallback for attachment-only input at both starts. A passthrough prepare
upgraded by shouldUpgradePassthroughPrepare may open the terminal but must
suppress initial dispatch. Never turn preparation into a description send. Pass an
empty prompt step to prepareFreshTaskPrompt and the direct branch of
applyWorkflowAndPlanModeWithPromptContextOptions. Preserve user plan mode,
attachments, MCP context, direct saved references and applicable
[brief admission](initial-task-brief.md). Keep passthrough free of hidden
reference blocks. SkipStepPrompt retains workflow instructions and can drop
input. preserveDirectPrompt still prefixes a template. Neither isolates a tab.

Use the same decision for first send to CREATED, waiting sessions and
composeFreshStartWorkflowPrompt before workflow validation or entry binding.
Never rebuild a direct submission from a newer step, task description or
display preview. Preserve existing promptless and attachment admission rules.
Carry purpose through both ceiling payloads and replay, queued send-now and
dynamic retries where a session lookup alone cannot recover it. Keep accepted
input, references, attachment identity and deduplication together. On marker
write or required read failure abort before dispatch using existing launch
errors. Preserve existing cancellation and supersession fences.

In dynamic_launch.go check buildDynamicContinuation and addDynamicTaskMetadata
as well as the startCreatedSession retry. Preserve normal task context, but
do not synthesize step instructions or replay the user's request twice.

## Transition and destination

A step entry that keeps its managed session and has no automatic start records
the route and binding without changing primary when an ad hoc session holds it.
See `assignKeptWorkflowStepSession` in orchestrator.

Keep [source-specific completion](../../../decisions/2026-11-10-source-specific-step-completion.md),
MCP exposure and completion authorization unchanged. In mcp/handlers retain
stepCompletionOwnerMessage, stepCompletionRoutedOwnerMessage and
completion_guidance.go. An unrouted step requiring a profile or session
target still rejects unverified completion signals. In orchestrator retain
withWorkflowSessionOwnerGuardForCompletion on legacy and engine paths and
the atomic checks in task/repository/sqlite/step_completion_entry.go.
Verify committed destination, entry, owner epoch and source turn. A helper
cannot complete a routed step owned by another session. An ad hoc trigger remains the source
of its own signal. Resolve the delivery session separately before any reset,
handoff claim, queue insertion or automatic start. Prefer the workflow's
existing valid target, route or binding for this task and entry. For implicit
continuation use the previous managed destination. Never promote an auxiliary
session based on primary status, focus, profile equality or the trigger alone.
Explicit management requires a valid workflow assignment for the exact
destination and entry. A client-supplied ID alone cannot establish one.

### Candidate selection and turn start

Use a shared eligibility predicate at these boundaries. Respect exact initial
or named targets without substituting a different session. For an implicit
target try the current committed route, valid binding and eligible managed
reuse in order. Never infer absence from a failed lookup.

- In task/service/service_workflow.go filter the workflow-specific uses of
  resolvePrimaryOrActiveSessionWithEvidence before preflight and publication
  of TaskMovedEventData.SessionID. Preserve recorded trigger attribution.
- Align previewCurrentSession, selectReusableWorkflowSession and the preview
  initial lookup in workflow_move_preview.go with execution. Check snapshots
  and legacy candidates in resolveInitialWorkflowSession, originalTaskSession
  and legacyOriginalTaskSession in workflow_session_target.go and
  workflow_session_config.go. A first auxiliary row is ineligible even with
  task_initial. Never backfill it as a workflow target.
- In event_handlers_workflow.go apply selection to queue promotion in
  handleTaskQueuePromotedWithAutoStartOnCreateClaimed and profile reuse.
  Do not change global active-session queries.
- For ProcessOnTurnStart retain the trigger and evaluate existing rules.
  Resolve the managed subject before prepareWorkflowStepSession, profile
  switching or keepCurrentWorkflowStepSession. Neither park the auxiliary
  session nor record it as a source binding. Keep the Chat request pinned
  to its submitted session in task/handlers/message_handlers.go and
  task_operations.go, including after reload. If it became terminal, use
  existing failure handling instead of redirecting to the active tab. When a
  valid on_turn_start transition builds the next managed prompt, supply the
  task description so `{{task_prompt}}` is expanded for that recipient; the
  helper's submitted message remains on the helper session.

If no eligible destination remains, apply existing workflow creation policy
or surface its start error. Revalidate at admission and queue drain including
replacement, same-step reentry and concurrent moves. Release a failed claim
without redirecting the handoff or duplicating delivery. Keep automatic
fallback, explicit move instructions and already composed prompts on their
existing path. Use existing session and entry diagnostics without logging
prompt bodies. No new UI, permission, metric or background worker.
