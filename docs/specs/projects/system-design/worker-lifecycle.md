---
status: draft
system: projects
requirements:
  - REQ-PROJECTS-WORKERS-001
---

# Project worker lifecycle

## Purpose and boundaries

Projects owns the relationship, review decision and handoff. Task services own
session delivery and archival. Executors own cleanup. Preserve the feature
flag, host worktrees, selected repositories and shared Markdown context from
[Agent Projects](https://github.com/kdlbs/kandev/pull/3920).

## Requirement mapping

For REQ-PROJECTS-WORKERS-001, .1 covers membership, .2 delivery, .3 launch
policy, .4 review and .5 recovery.

## Membership and transport

Keep the PR's host worktrees, remote-backed repositories, profile eligibility,
feature flag and workflow-free membership. Local fixtures use bare remotes.
Resolve all callers from authenticated session or workspace operator identity.
Check workspace access, feature, active project, role, bound session and direct
parent on every mutation and replay. No cross-project reads, generic task tools
or workspace Coordinator identity. Treat reports as data, never authorization.

Under `/api/v1/workspaces/:id/agent-projects`, POST creation and PATCH
`/:projectID` accept `delegation_mode: advisory|enforced` (default advisory).
GET detail returns that field, `enforced_eligible:boolean`,
`ineligible_reason:string|null`, workers and history. Under that detail URL,
POST `/workers` creates a worker. POST `/workers/:workerID/{accept,request-changes,cancel-cleanup,retry-cleanup}`
takes the corresponding review body below, deriving worker ID from the route.
GET `/history?cursor=...` returns `{items,next_cursor}` ordered by acceptance
time then report ID. Each item contains worker_task_id, generation, report_id,
summary, artifacts, accepted_at, archive_state and a permission-checked
history link. Keep archived reports accessible when their worker leaves the tree.
Use the existing authenticated WS connection with a new project-scoped
`agent_project.changed` invalidation carrying workspace_id, project_id and
optional worker_task_id. Refetch authorized detail and open history on receipt
or reconnect. No second WS mutation path. Return 403 for denied actions,
404 for out-of-scope targets, 409 for stale state and 422 for invalid input.

### Project MCP contracts

IDs and strings are nonempty, generation is a positive integer. Reject unknown
fields. Validate size and path limits through existing message/context services.
Shared worker response W contains worker_task_id, generation, state,
auto_archive, latest_report_id (nullable), blocked_reason (nullable) and
allowed_actions. Dispatch through the same services as HTTP.

- Extend `create_agent_project_worker_kandev` and POST /workers with
  {title,prompt,tier:economy|frontier,repositories?,auto_archive?:boolean}
  returning W. Preserve the PR repository selector. Default false, immutable
  after creation, visible in detail before acceptance.
- Worker-only `report_agent_project_worker_kandev` takes
  {submission_id,summary,artifacts:string[]} and returns
  {report_id,generation,delivery:pending|queued|delivered}. Derive worker
  and turn from the caller. Same key and payload return the original result.
  Changed payload with the same key conflicts.
- Worker-only `ask_parent_question_kandev` retains its existing question
  schema and blocking answer result. Extend `message_agent_project_worker_kandev`
  {worker_task_id,message,reply_to_question_id?} returning {status:answered|queued}.
  An ID means answer only, never fall back to a revision. Ordinary follow-ups
  pass the same revision guard as operator chat.
- Coordinator-only `accept_agent_project_worker_kandev`,
  `revise_agent_project_worker_kandev`, `cancel_agent_project_cleanup_kandev`
  and `retry_agent_project_cleanup_kandev` take {worker_task_id,report_id,
  generation,request_id} and return W. Revision also requires message.
  Map respectively to accept, request-changes, cancel-cleanup and retry-cleanup.
- Coordinator-only `read_agent_project_notes_kandev` takes {} and returns
  {content,revision}. `write_agent_project_notes_kandev` takes
  {content,expected_revision} and returns {revision}. Bind to canonical
  notes.md through context_store, reject symlink escape and stale writes.

## Delivery

Keep the existing Autopilot check and prompt for ordinary tasks. Branch before
that check only for authenticated project workers with parent-question
capability and verified direct coordinator. Never set Autopilot. Reuse
question registration, wait, cancellation and ownership validation. Render
“Reply with message_agent_project_worker_kandev using worker_task_id=<child>,
reply_to_question_id=<question> and message=<answer>.” Resolve only a live
matching question for that child session, once. Reject expired IDs.

For reports and project questions bypass dispatchTaskMessage even when idle.
Commit an outbox entry with report or question registration. Order per project
by sequence. Call QueueMessageWithMetadataForSession for the coordinator
session with stable event ID, sender, project and report/question IDs.
Deduplicate admission in the queue persistence transaction using a durable
event receipt retained after dequeue. Check session incarnation, live question
and membership before replay. Never retarget stale entries silently. Keep
pending on backpressure and surface retry. Mark queued on admission, delivered
on persisted message consumption. Reconcile receipts after crashes.
Call DrainQueuedMessageIfAutoRun only for live delivery or explicit open/resume,
respecting manual hold, busy turns and clarification barriers. Boot may recover
records but never launch. A worker ending a turn alone emits no report.
Invalidate expired question entries without unblocking unrelated barriers.

## Launch policy

Advisory preserves provider behavior. Enforced permits only the scoped project
catalog, notes, worker summaries and user questions. No native repo reads,
diff inspection, shell, editor or subagents. Ask workers for review evidence.
Reject mode edits with a busy coordinator or pending input. Otherwise stop
and invalidate the old process and provider resume token before committing
the change. Start fresh on next input with project context and visible history.
On failure preserve prior mode and draft. Never reuse advisory credentials
for an enforced resume or alter a worker profile.

Copilot ACP 1.0.116 is a candidate only. Its CLI help lists
`--available-tools <names...>`, `--excluded-tools <names...>`,
`--disable-builtin-mcps` and `--deny-tool shell write`. Use a positive
available-tools list of the verified resolved project MCP names, disable
built-ins and deny shell and write. An exclusion list alone cannot cover new
native tools. Reject custom CLIFlags including --allow-all-tools, --allow-all,
-y, --allow-tool, alternate MCP configuration or permission overrides.
Isolate persisted approvals, plugins and environment. Set
AutoApprovePermissionsOverride=false on execute and resume. Deny every
permission request except validated project calls, including unknown tools.
Native reads can bypass permission prompts. Existing Coordinator permission
policy alone cannot enforce this contract.

Default eligibility false. Require a tested exact binary version and digest,
host ACP launch shape, verified MCP name mapping and proof of effective tool
filtering on fresh and resumed ACP sessions before enabling a route. Recheck
identity, arguments and effective restrictions before each launch or reuse.
If ACP ignores filters, the catalog cannot be verified, or the route changes,
fail closed before user input with a localized reason. Never downgrade.

## Persistence and review

Use additive SQLite and PostgreSQL migrations through the shared task migration
registry, with TEXT identifiers, BIGINT counters and epoch milliseconds,
BOOLEAN flags and JSON encoded as TEXT. Backfill existing workers at generation
one with opt-in false. Add agent_projects.delegation_mode and next_event_seq.
Create the following tables with project-scoped foreign keys and indexes on
pending delivery and cleanup state.

- project_worker_reviews(worker_task_id PK, project_id, generation, auto_archive,
  state, latest_report_id, blocked_reason, cleanup_epoch).
- project_worker_reports(id PK, worker_task_id, generation, turn_id,
  submission_id, summary, artifacts_json, created_at), unique(worker_task_id,
  generation, submission_id). Only the latest successful turn is reviewable.
- project_worker_events(id PK, project_id, seq, session_id, incarnation, kind,
  source_id, delivery), unique(project_id, seq) and unique(kind, source_id).
  project_queue_receipts(event_id PK, message_id UNIQUE, consumed_at).
- project_worker_actions(worker_task_id, request_id, payload_hash, result_json),
  primary key(worker_task_id, request_id). Return recorded result on identical
  retry, conflict on mismatched payload.
- project_worker_handoffs(report_id PK, project_id, worker_task_id, generation,
  summary, artifacts_json, accepted_at, archive_state), unique(worker_task_id,
  generation). Retain independently of checkout and worker archive.

Serialize all worker input admission and review decisions via SQLite write
transaction or Postgres row lock. On queue admission advance generation once,
invalidate old report and move to working. Successful latest report plus
completed turn moves working to reviewable. Reject acceptance on pending input,
question, failed or cancelled run, stale generation/report or missing parent.
Accept atomically records action and handoff, projects history and sets accepted
for ordinary workers or archive_pending for opted-in workers. Accepted ordinary
workers display Accepted and allow manual archive or a later revision with
prior handoff intact. Pending cleanup fences all input. Blocked cleanup rejects
direct chat while preserving the draft. Retry rechecks the same acceptance.
Cancel cleanup increments cleanup_epoch and returns to accepted with automatic
cleanup disarmed for that report. Request changes then starts a new generation.
A new acceptance can opt into cleanup under the original worker setting.
Project archive freezes delivery and retries, invalidates leases and preserves
history. Restore requires explicit resume or retry. Project deletion cancels
pending jobs and follows confirmed project retention policy. Neither counts as
acceptance. Reject coordinator-only removal outside project lifecycle.

## Archive safety and recovery

Ordinary archive intentionally removes dirty worktrees under
REQ-TASKS-DIRTY-WORKTREE-ARCHIVE-004. Do not change that policy or use
ArchiveTaskTreeIfCurrent, whose guard requires a workflow ID. Add a dedicated
project leaf admission to HandoffService sharing ArchiveTaskTree internals,
with an atomic stamp conditioned on empty workflow, workspace, project,
direct parent, worker, accepted report, generation and cleanup_epoch.
Reject descendants. Never call unguarded manual archive from the reconciler.

After fencing all starts, turns and queued writes, acquire exclusive executor
ownership through removal. Recheck project membership and durable handoff.
Verify every artifact remains retrievable outside the checkout. For each
owned repository require no staged, unstaged, untracked or unpreserved ignored
files, dirty submodules, stashes or unpublished local refs. Fetch the authorized
remote and prove each local tip including HEAD reachable from a durable remote
ref. Local-only repositories, unreachable remotes, unverifiable outputs or
possible concurrent writers block automatic archive. Never delete inherited
or shared storage. If isolation cannot be guaranteed, retain the worker.
Run this preflight before the archive stamp, under the same fence as cleanup.
An ordinary precheck followed by unlocked deletion is unsafe.

Persist archive_blocked with reason on failed preflight. Replay pending
handoffs on explicit recovery with the same identity. After a stamp reconcile
existing archive and cleanup receipts without a second notification. Surface
partial cleanup separately and revalidate ownership before retrying any
removal. Preserve history even if cleanup fails.

## Rendered states and observability

Follow AppNavSheet for phone navigation and the project form for settings.
Place delegation in project settings and immutable opt-in in worker creation.
Use a full-height phone sheet with fixed heading and actions above keyboard
and safe area, one scrolling body, focus return and retained drafts. Use
44px minimum hit areas on phone or coarse pointer only and compact 28px
desktop controls. Localize actions, disabled reasons and recovery in every
locale. Log IDs, generation, queue state and reason codes without prompts,
report bodies or credentials.
