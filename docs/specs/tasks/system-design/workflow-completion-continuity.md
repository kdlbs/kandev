---
status: current
system: tasks
created: 2026-12-20
requirements:
  - REQ-TASKS-STEP-AUTHORITY-003
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
  - REQ-TASKS-STEP-AUTHORITY-006
  - REQ-TASKS-STEP-AUTHORITY-007
  - REQ-TASKS-STEP-AUTHORITY-008
  - REQ-TASKS-STEP-AUTHORITY-009
  - REQ-TASKS-STEP-AUTHORITY-010
  - REQ-TASKS-STEP-AUTHORITY-011
owners:
  - kandev
---

# Workflow waits and review continuity

The [entry design](workflow-completion.md) owns movement and common status. This companion covers durable delivery to conversations under the same [requirements](../requirements/workflow-completion.md) and [plan](../../../plans/workflow-completion/plan.md). The shared read budget also implements REQ-TASKS-STEP-AUTHORITY-004. All new tool shapes are proposals.

## Waiting and settlement

REQ-TASKS-STEP-AUTHORITY-006, REQ-TASKS-STEP-AUTHORITY-007 and REQ-TASKS-STEP-AUTHORITY-008

Expose an additive session-bound wait request for typed CI, process, lock, reviewer reply or trusted verification sources with correlation key and finite deadline. Validate resource ownership and current task access. Return registered and yield immediately at the safe turn boundary. Suppress ordinary completion on yield, release inference capacity, preserve task WIP policy. Peer waits belong to their own session and cannot authorize movement. Keep any gate retry separate from a wait wake.

Use task-owned workflow_waits rows keyed by wait ID, unique session incarnation and request key, storing entry, epoch, candidate, source cursor, safe handle, deadline, next attempt, count, lease expiry, state and compact result reference. Index due time. Register before reconciling current state to cover early exits. Subscribe to existing GitHub poller/webhook updates, session message IDs and authenticated verification events. Treat hints as invalidations and reload authority. Reconcile startup, lost events and expired worker leases with the same compare-and-set. Reuse existing service lifecycle and scheduler, no per-wait polling agent.

For automatic verification and waits use one service-owned read per principal, host, candidate and predicates. A cancelled subscriber detaches, remaining subscribers continue. Cancel shared work only after the last detaches or timeout. Use rate_coordinator.go, Retry-After and persisted deadlines. Apply the budgets below. Persist budget across restart. Permanent errors stop immediately. Exhaustion follows the settlement rules below. Explicit authorized retry starts a new bounded cycle under rate limits. Duplicate events never reset budgets.

Use task/handlers/process_handlers.go and agent/runtime/agentctl/client_process.go only for executor-owned handles with durable instance identity, exit lookup and authorized logs. Bind lock tickets to a queue granting observable ownership. On reconnect verify incarnation and exit cursor. Ordinary shell PIDs, unreachable ephemeral output or unobservable host locks return unsupported or lost with manual inspection guidance. Never restart a command or release a lock merely to end observation.

Persist inbox facts before settlement. Under session serialization choose cancellation or revoked identity first, then steering and material corrections, then changes and timeout. Retain every message in arrival order within priority. Settle waiting to ready, superseded, cancelled or expired once by version. Write a dispatch intent with the settlement, relay through QueueMessageWithMetadataForSessionWithClientQueueID and its durable receipt, then mark dispatched. Use a reserved server-generated queue ID. On crash replay that ID. Recheck incarnation, visit, revision, steering sequence and question barrier at dequeue. Reject obsolete success, merge newer input into the pending delivery, preserve unresolved requests for the successor. A busy unsafe mutation finishes before dispatch. A pending question parks delivery until answered or explicitly cancelled. If dispatch already started, steer at the next safe boundary without concurrent runs. Cancellation of observation never stops CI or builds. Closed sessions require explicit reassignment. Stop observers and prune settled data under task retention.

### CI outcomes and message origin

REQ-TASKS-STEP-AUTHORITY-006 also covers the source of the prompt that resumes the agent.

**Compare like observations.** Keep the wait bound to the authorized task PR, open state and exact head. Check these before comparing results. Preserve source replacement, timeout, cancellation and budget outcomes. Never follow a replacement head automatically.

Use the same GitHub comparison rules for discovery, registration, PR events and recovery. Base the opaque `TaskPRWorkflowWaitCursor` on identity and normalized outcome. A failure with checks still running has its own cursor, so the wait reports again when they finish. Checks that restart under a finished failure advance the baseline without a result. Exclude timestamps, totals, passing counts and transport. A raw GraphQL failure can include cancelled jobs. Use complete counters for the same head to recognize pending work. Resolve conflicting results with the existing selection in `selectCurrentPRChecks` and `selectedPRChecksState`. See [check selection](../../integrations/system-design/github-pr-check-results.md). Neither a display label nor an unconfirmed failure aggregate establishes a result.

Keep unknown separate from confirmed pending. A rollup that lacks sufficient evidence is a hint. For ambiguous terminal results, use `GetPRFeedbackForAutomation` for the pinned PR within the existing evaluation budget. Share the read across matching subscribers. Bind the read to the stored GitHub host. Check the returned host, repository, PR, head and observation time before use. Do not fetch feedback on each discovery, increase polling or bypass rate limits. Ignore incomplete reads and stale samples. Retry on the existing schedule. Do not change merge, repair or completion evidence.

Project the cursor and normalized state together through the internal `TaskPRInfo` adapter. Apply one decision in `reconcileClaimedCIWorkflowWait` and `reconcileWorkflowWaitSnapshot`. Compare against the baseline of the claimed evaluation. A changed, confirmed success or failure produces `ci:updated:<state>` once. Describe the observed result and ask the agent to check current runs. Never format a bare `ci:updated` as a state. When evidence cannot establish a change, retain the wait. If registration lacked a reliable baseline, save the first reliable sample without claiming a transition.

On a confirmed return to pending, update the baseline silently so a later repeat failure can wake the session. Use the evaluation version when saving that baseline. Keep the deadline, budget, request digest and original operation receipt. Version the new cursor. Rebase an active legacy cursor silently on the first reliable sample. A change of encoding alone must never trigger delivery.

Before rolling back to a build that predates the versioned cursor, pause new CI wait registrations and let active CI waits finish or cancel them through the wait tool. Check that no registered or waiting CI subscriptions remain before starting an older evaluator on the database. Older builds can mistake a cursor format change for a CI result.

**Preserve the sender.** In `admitWorkflowWaitWake`, retain server queue ownership, wait and settlement IDs. Add an allowlisted `workflow_wait_kind` for all automated wait results. Keep this metadata through `queuedUserMessageRecordFor`, history and live delivery. Keep the prompt role required by agent transports. Reject client assertions of this origin. Validate server ownership, task, session incarnation, wait, settlement and reserved queue identity before dispatch. Preserve question and stale delivery guards.

Retain a reserved notice when the visit lookup fails. Stop dispatch if the transcript write fails. Send Now uses the original server entry for a single notice. Send All keeps workflow notices out of combined prompts. If only workflow notices are queued, dispatch the oldest one separately.

In `insertMessageRow`, distinguish verified workflow delivery from new input before changing correction state or cancelling waits. Verify against the durable dispatch and the deterministic transcript ID from `queuedTranscriptMessageID`. Reuse the identity function across boundaries. Never grant this exception from text, a queue prefix or client metadata alone. Preserve the result of a recorded delivery during later input. A dispatched entry still awaiting transcript insertion remains cancellable. Serialize with normal message insertion and preserve replay idempotency.

**Show attribution.** Extend the shared `workflowMessageInfoFromMetadata` and `WorkflowStepMessageBadge` path for queued previews and delivered chat. Use one static localized text badge such as “Workflow · CI” above the message. Use “Workflow” for verified legacy pairs without a kind. Preserve existing step and peer badges. Do not expose internal IDs, infer identity from prose, or label all server messages as workflow messages. Use the wrapping context row in `TaskChatPanel` on desktop and in the phone session. Keep the label readable without hover, motion or color. Do not change chat scrolling or add a new action.

## Advisory review and completion

REQ-TASKS-STEP-AUTHORITY-011

The optional `review_request` flag offers independent review and carries evidence. Explain its advisory effect in the MCP tool description. No current completion condition requires an agent verdict. The configured human approval condition uses provider evidence. Neither a step name, prompt, candidate nor agent message can change saved policy.

At signal admission remove the candidate disposition conflict in `workflow_revision_handlers.go`. Preserve acknowledgment of actual delivered legacy corrections and the existing owner and new work checks. Keep reviewer identity, version, generation and finding validation on review writes. When the assigned reviewer discovers review sources during the destination step, refresh changed inputs and return the new request directly. Retire the observed request and insert its successor under one task lock and transaction. A failed insert leaves the request available for retry. A competing discovery that lost the update reads the committed successor. Avoid a duplicate prompt to that reviewer. A stale verdict stays invalid and renewal errors affect discovery alone.

Remove candidate approval checks from both transition paths in `event_handlers_workflow.go`, the shared workflow store and the SQL transition transaction. Remove unused guard wiring. Retain the source visit comparison, signal ownership, configured condition evaluation and atomic transition ledger. Recheck a changed PR under its configured rules. Preserve review history and existing receipts. After restart the current owner can submit a fresh signal for a previously refused entry. Never replay a refusal as success, synthesize a pass or auto-move during upgrade. No schema change.

## Review and replay

REQ-TASKS-STEP-AUTHORITY-009 and REQ-TASKS-STEP-AUTHORITY-010

Extend existing handoff metadata with a typed candidate ID and bounded references to a persisted task review record. Capture reviewer session, source visit, review request ID, disposition, outstanding finding IDs, repository identities, PR/head, base tip, relevant tracked and untracked input digests, scenario dependencies and evidence references. Accept structured findings and resolutions through the authorized peer message path. Add optional versioned message metadata with kind (correction, evidence, verdict or reply), request ID, related finding IDs, evidence version and candidate reference. Resolve actor, target and task server-side. Reject forged cross-task references. Treat older messages as distinct work and require acknowledgment before reusing a pending decision. Retain the existing summary, handoff and blockers fields as human-readable context. Validate actor and expected version under the task lock. Only the assigned reviewer can issue or renew its verdict. A contributor may reply with proof. Treat unclassified steering as invalidating until reconciled, never infer approval from text. Advance correction sequence at enqueue, including queued messages before the waiter sees them. Require reviewer disposition to close findings or record approval. No universal explicit PASS setting or change to quorum, stage approval or #4481.

At handoff carry the source review reference to the next owner. For an existing reviewed candidate compare current inputs before use. Head changes including force pushes always retire head-bound proof. Base changes invalidate integration checks and affected review. Reuse only independently fingerprinted unchanged scenarios. Unknown scope requires full renewal. Append-only delivery receipts outside reviewed inputs preserve review. Send changed scope and all open findings to the original reviewer or surface explicit reassignment. Reject late verdicts by request and generation. No review requirement is invented for workflows without review.

Deduplicate transport retries by trusted origin, task, recipient incarnation, source event ID and version. Coalesce an outstanding request by stable finding ID, revision and evidence version. Explicit repeats with the same key update visibility and count. Never collapse arbitrary text or separate human messages. Changed evidence and new findings get distinct versions. On revision change rebase open items with provenance, fence success by exact candidate and retain cancellation tombstones through the replay horizon. Unknown old deliveries must revalidate current state. Bound diagnostic labels to kind, outcome and reason. Count wakes, coalesced requests, model starts while parked, read attempts and repeated command observations, measure correction enqueue to safe delivery. No prompt, URL, path, SHA, token, log body or user ID in metrics.

## Agent contracts

- Register wait_for_event_kandev in the existing task package. Use operation register, cancel or discover. For register require operation_id, kind (ci, process, lock, reviewer_reply or verification), source_ref and deadline. Accept optional cursor. For cancel require operation_id and wait_id. Resolve all references under the authenticated calling session and current turn. No arbitrary commands, URLs or callback addresses. Return status (registered, already_settled, cancelled, unsupported, denied or stale), wait_id when assigned, deadline, reason and next action. Replaying a scoped operation returns its receipt after authorization. Reject conflicting reuse. The sysprompt instructs agents to yield after registration. Persist a turn disposition before acknowledgment, mutually exclusive with completion intent for that turn. Both turn-end paths check it before testing auto_advance_requires_signal, even when false or the wait already settled. A crash or late signal cannot turn that yield into advancement.
- Extend message_task_kandev with optional workflow_message object. Require version 1, kind, request_id and candidate_ref. Permit related_finding_ids (up to 32), evidence_version, and disposition (pass, changes_requested or blocked) only for verdicts where applicable. Evidence requires evidence_version and verdicts require disposition. IDs are opaque and at most 128 bytes each. Bound the object to 8192 bytes and reject unknown fields or unsupported versions before enqueue. Include canonical metadata in the existing operation_id replay comparison. Preserve required prompt, sender attribution, session targeting, delivery mode, question handling and response shape. Clients lacking capability retain plain messages with no typed verdict effect. Authenticate the assigned reviewer independently. Keep message operation acceptance distinct from review approval.
- setStepHandoffCarryMetadata in step_handoff_carry.go and event_handlers_workflow.go transfer the review reference. step_completion_receipt.go handles refusal outcomes. workflow_review_notice.go only covers skipped review, and internal/review supplies review material without owning transition authority.

## Executor evidence

ProcessInfo has no incarnation. Capture the lifecycle-owned InstanceConfig.InstanceID and authenticated session mapping at process registration with the process ID. Bind observations to the adopted control server identity where available. Require a positive X-Instance-ID match on capable process reads using exactInstanceRequest. Instance identity discovery alone advertises capabilities. Reject missing or recycled identity. For locks define only an optional executor capability to observe an owned ticket by queue ID, ticket ID, incarnation and cursor, returning queued, granted, expired or lost. Test a fake implementation and the unsupported default. Do not create a lock service.

## Approval and recovery

REQ-TASKS-STEP-AUTHORITY-003, REQ-TASKS-STEP-AUTHORITY-004 and REQ-TASKS-STEP-AUTHORITY-005

A verified hold explains why completion cannot proceed. It never authorizes
movement. Use the current authorized candidate and latest attempt. For a
required workflow pinned by rule, a verified fork approval gate with
action_required and a successfully decoded empty jobs array yields
workflow_approval_required. Missing or null jobs data stays unknown. Without
jobs, a named status rule alone cannot identify its producer. Leave it
unverified. Ignore optional holds. Never infer approval from a failed read.
Only surface the approval reason and run link after the hold survives snapshot
confirmation; drift returns registration unknown without the stale link.

For a waiting required workflow or uniquely linked waiting required job,
read pending_deployments within budget. Require outstanding reviewer
evidence for the applicable environment. A timer, custom rule or ambiguous
job association cannot prove deployment_approval_required. Never propagate
a run-level wait to a successful required job. Keep required_check_held
for generic holds. All three use inspect_required_checks. Only verified
active execution yields required_check_running with wait_for_checks.
Keep queued results pending. A missing required human review independently
uses approval_missing with request_review.

Add the three specific hold/running codes and checks_access_denied to the
task summary reason allowlist. Use refresh_evidence for a confirmed missing
required CI capability. Do not diagnose access from an ambiguous HTTP error.
Keep the existing actions. Never send provider credentials or raw errors.

In UI-02 on desktop and phone, distinguish workflow approval, deployment
approval and PR review. Show "Required checks are running" only for active
execution. The backend validates host, repository and run ID before exposing
a canonical run link. Otherwise use the safe PR link if available. Choose
"View run" or "View PR" from the actual validated destination. Recheck all
conditions after approval under the existing schedule and budget. Never
approve on the user's behalf. Respect retry_at after exhaustion. A current
empty condition response clears its banner without clearing an independent
wait. Ignore late responses from earlier requests or tasks.

## Read budgets and one delivery

An automatic exit without a matching subscription gets at most 12 evaluations including final validation over 30 minutes. Use exponential delays from 15 seconds with positive jitter capped at five minutes. On exhaustion park the intent and publish one actionable owner status. A later explicit retry must still match the original generation.

The 32-request evaluation ceiling below also applies to standalone verification (384 HTTP requests maximum). A registered explicit CI wait uses its own requested deadline up to 24 hours. Count a registration read and at most one fallback observation per five-minute interval, with positive jitter and no catch-up burst. Permit at most one extra event refresh per interval, combining duplicate hints and restart reconciliation. Reserve one final fresh read for a possible commit. Per 24 hours cap at 578 evaluations. Each evaluation allows 32 provider HTTP requests including pagination and retries, each with a ten-second timeout within a 60-second evaluation deadline. Incomplete evidence blocks. Enforce both budgets and rate limits, persist counters before I/O, and count only feature-attributable reads. No new model turns on pending state or transient failures. Back off errors and surface permanent failure once.

For a 75-minute run with a two-hour explicit deadline, count intervals (0,5] through (70,75]. At most 32 evaluations including registration and final read, hence 1024 HTTP requests. Charge a boundary event once. At 75 minutes with no event use the next permitted fallback. Test a burst, restart and terminal event exactly at minute 75, plus separate correction and timeout variants. Do not spend final validation on pending checks. Deadline expiry settles locally without a provider call and admits one timeout message for a still-current recipient.

When a gate and explicit CI wait coincide, share the observer and use the explicit observation schedule. The automatic intent retains its own 30-minute lifetime. Expiry parks it silently while the wait is live. Later success wakes the owner once for fresh intent. A still-valid automatic move consumes the matching wait in its commit and suppresses a wake. Otherwise use a single settlement ID per recipient incarnation, subscription and generation. Claim it before queueing. A peer message satisfying the wait is itself the delivery. Record its queue ID in settlement and attach compact evidence there. Never issue a parallel synthetic wake. On simultaneous correction and success retain steering and recheck at dequeue. Expected wakes are zero after movement and one for success without movement, timeout or superseding correction.

## Public reference lifecycle

06 adds operation discover to wait_for_event_kandev with optional kind filter and no required source_ref. Return bounded authorized sources with kind, safe label, source_ref, cursor and expiry, plus active wait IDs. The task service issues opaque handles from persisted linked candidate, owned process, message request or authenticated verification registration. Bind them to workspace, task, caller incarnation, source generation and expiry. Reauthorize at registration, observation and wake. Registration pins the resolved identity until settlement. Never accept arbitrary locators. Repeated discovery returns the same still-valid handle. A stale response directs rediscovery, and retry after a lost registration response uses the same operation_id. No automatic substitution of another revision.

Before structured review, 04 uses task metadata generations and ordinary inbox sequence only. Any new human or untyped peer work retires pending intent. Require durable delivery to the intended session and a fresh owner decision after that sequence. For legacy corrections sent to a peer, correlate the reply via the existing operation receipt and destination conversation. With multiple possible requests, require the owner to acknowledge the exact pending IDs returned by discovery via optional acknowledged_message_ids on step_complete_kandev after delivery. Before discovery exists, return pending IDs on blocked completion and require the same acknowledgment. Do not match by prose. Mark the sequence acknowledged with that decision. Queue admission alone never clears work. 06 supports reply waits on retained message operation IDs without typed review. No typed verdict is inferred.

09 extends discovery with candidate_ref, review request IDs, open finding IDs and current evidence version for authorized participants. The task service mints candidate_ref from the persisted offered candidate and its generation. Retain the identity across the authorized handoff, rotate on relevant changes and return stale on old submissions. Only the current owner can explicitly offer a candidate for independent review through an optional review_request=true on step_complete_kandev (default false, same-turn first payload wins). On movement mint the request ID and persist it with the candidate and handoff. No prior candidate_ref is required for the initial offer. The recipient reads both from discovery. For a renewal retain the request lineage, issue a fresh request ID and notify the original reviewer. Bind the reviewer to the distinct recipient of that committed route once assigned. Hold ambiguous or self assignment for explicit reassignment. Existing workflows without a request stay unchanged. Use the original reviewer for renewal even when another session now owns delivery. A verdict records judgment only. Only a separate owner completion can advance a signal-gated step. A legacy acknowledgment cannot resolve typed findings.

Public journey: an authorized operator starts a configured harmless custom test script with POST /api/v1/task-sessions/:id/processes/start and {kind: custom, script_name, repo_id}. Read process.id and confirm it through the session process list. Discover the corresponding session-scoped source by returned public process ID, register, yield, disconnect the backend and reattach to the surviving local agentctl instance. Release the fixture, read exit status, bounded output and authorized log reference exactly once. No process restart. OpenCode shell calls without managed handles remain unsupported.

Using public MCP only, offer review, discover the assigned request and candidate, send a correction through message_task_kandev, discover the reply source, register and yield. Send revised evidence and rediscover the current candidate before a verdict and separate owner completion. Repeat stale handles, unauthorized discovery and lost acknowledgments. Use public CI discovery from an authorized linked PR. Tests must never inject opaque references or reviewer identity into storage.
