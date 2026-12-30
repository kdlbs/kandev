---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-001
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-002
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-003
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-004
  - REQ-TASKS-AGENT-SUBSCRIPTIONS-005
---

# Agent Subscriptions System Design

Delivery status: PR 6188 ships session and task subscriptions only.
Change-request events are deferred to a later PR. Plugin subscription sources
are specified as a future extension and are not shipped yet.

## Lifecycle contract

[Mode and delivery lifecycle](agent-subscription-lifecycle.md) defines mode
migration, acyclic blocking waits, automatic retry and coalescing guarantees.
The implementation package is [reliability corrections](../../../plans/agent-subscription-reliability/plan.md).

## Purpose and boundaries

The task system owns subscription identity, evaluation of session and task
events, wake delivery and the Subscriptions panel contract. It reuses:

- the lifecycle message queue and `queueAndDrainLifecyclePrompt` from
  [ADR 0051](../../../decisions/0051-pr-agent-notifications-extend-task-pr-automation.md)
  and [idle queue drain](idle-queue-drain.md);
- the trusted MCP principal from the session-bound MCP server;
- `github.task_pr.updated` and `gitlab.task_mr.updated`, owned by the
  integrations, and the GitHub check evidence defined in
  [GitHub PR check results](../../integrations/system-design/github-pr-check-results.md).
  This design adds one candidate hook to each provider's refresh path but
  does not change how they fetch or persist;
- the per-session background-work parked projection owned by
  [background work](../../agents/system-design/background-work.md).

It does not own the five per-PR automation switches
([CI and PR automation](../../ui/requirements/ci-pr-automation.md)) or the
change-request link tools
([task change link MCP](../../integrations/system-design/task-change-link-mcp.md)).

## Requirement mapping

- `REQ-TASKS-AGENT-SUBSCRIPTIONS-001`: [MCP tools](#mcp-tools), [Admission](#admission), [Security](#security).
- `REQ-TASKS-AGENT-SUBSCRIPTIONS-002`: [Session and task evaluation](#session-and-task-evaluation).
- `REQ-TASKS-AGENT-SUBSCRIPTIONS-003`: [Change-request evaluation](#change-request-evaluation).
- `REQ-TASKS-AGENT-SUBSCRIPTIONS-004`: [Occurrences and delivery](#occurrences-and-delivery), [Ending and fencing](#ending-and-fencing), [Failure and recovery](#failure-and-recovery).
- `REQ-TASKS-AGENT-SUBSCRIPTIONS-005`: [Read API and live updates](#read-api-and-live-updates), [Frontend](#frontend).

## Components and responsibilities

The task store owns persistence and atomic admission. The orchestrator owns
evaluation, delivery and reconciliation. MCP handlers expose subscription
tools; task handlers and the web client provide the panel's read, removal and
live-update path.

## Data and contracts

### Data model

Table `agent_subscriptions` also stores `mode` (`observe` or `wait`), with
migration/default rules in the lifecycle contract. Existing columns:

| Column                                                                  | Type                     | Notes                                                                                                                                               |
| ----------------------------------------------------------------------- | ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`                                                                    | TEXT PK                  | UUID                                                                                                                                                |
| `workspace_id`                                                          | TEXT NOT NULL            | Subscriber workspace; targets must match                                                                                                            |
| `subscriber_task_id`                                                    | TEXT NOT NULL            | Indexed                                                                                                                                             |
| `subscriber_session_id`                                                 | TEXT NOT NULL            | Indexed with `status`                                                                                                                               |
| `target_kind`                                                           | TEXT NOT NULL            | `session`, `task`, `change_request`, `plugin`                                                                                                       |
| `target_key`                                                            | TEXT NOT NULL            | Canonical identity, see below                                                                                                                       |
| `target_task_id`                                                        | TEXT NOT NULL            | Session's task, the task, or the linked change request's task; indexed with `status`                                                                |
| `target_session_id`                                                     | TEXT NOT NULL DEFAULT '' | Empty unless `session`                                                                                                                              |
| `target_url`                                                            | TEXT NOT NULL DEFAULT '' | Display                                                                                                                                             |
| `events`                                                                | TEXT NOT NULL            | JSON array of requested events                                                                                                                      |
| `status`                                                                | TEXT NOT NULL            | `active` or `ended`                                                                                                                                 |
| `end_reason`                                                            | TEXT NOT NULL DEFAULT '' | `unsubscribed`, `removed_by_user`, `target_ended`, `merged`, `closed`, `unlinked`, `subscriber_task_archived`, `task_transferred`, `source_removed` |
| `occurrences`                                                           | TEXT NOT NULL            | JSON per event: `last_key`, `seen_keys` and `pending` (see [Occurrences](#occurrences-and-delivery))                                                |
| `revision`                                                              | INTEGER NOT NULL         | Optimistic concurrency for every update                                                                                                             |
| `last_event`, `last_wake_at`, `last_recipient_session_id`, `wake_count` |                          | Panel summary                                                                                                                                       |
| `last_observed_at`                                                      | TIMESTAMP                | Change requests: last provider observation seen                                                                                                     |
| `created_at`, `updated_at`, `ended_at`                                  | TIMESTAMP                |                                                                                                                                                     |

`target_key` is a non-null canonical string that includes the provider:

- `session:<session_id>`
- `task:<task_id>`
- `github:<host>:<owner>/<repo>#<number>` (lowercase host, owner and repo)
- `gitlab:<host>:<project_path>!<iid>` (lowercase host)

A partial unique index on `(subscriber_session_id, target_key) WHERE
status = 'active'` enforces one active row per subscriber and target. No
nullable column takes part in identity, so the index behaves the same on
SQLite and PostgreSQL. JSON columns are plain `TEXT` decoded in Go. The table
is created in `base_schema.go` and its indexes in `base_migrations.go`, per
`apps/backend/PERSISTENCE-GUIDANCE.md`.

Supported events per target kind:

| Target kind      | Events                             | Terminal notice, always delivered |
| ---------------- | ---------------------------------- | --------------------------------- |
| `session`        | `settled`, `needs_input`, `failed` | `ended`                           |
| `task`           | `settled`, `needs_input`, `failed` | `ended`                           |
| `change_request` | `checks_finished`, `new_feedback`  | `merged`, `closed`                |

`ended` may be listed in `events` for clarity but is implied.

Plugin targets (`plugin:<plugin_id>:<source_key>:<key>`) take their events,
extra columns, admission branch and report flow from
[plugin subscription sources](../../plugins/system-design/agent-subscription-sources.md).
Everything from occurrence recording onward is shared.

### MCP tools

`subscribe_kandev`, `unsubscribe_kandev` and `list_subscriptions_kandev` form
the optional built-in package `kandev-subscriptions`. Their package,
definitions, response shapes, error codes, wake text and token budgets are
specified in the [MCP contract](agent-subscriptions-mcp-contract.md).

The subscriber is `Principal.CallerSessionID`, its task `CallerTaskID`, and
its workspace `WorkspaceID`. There is no caller-supplied subscriber field.
A principal without a session (for example the external MCP endpoint)
receives the `no_session` error.

### Read API and live updates

- `GET /api/v1/tasks/:id/subscriptions` returns
  `{watching, watched_by, history, pr_automation}`. `watching` holds active
  rows where `subscriber_task_id = :id`, each with any pending undelivered
  occurrence and `last_observed_at`. `watched_by` holds active rows where
  `target_task_id = :id` and `target_kind IN (session, task)`. `history`
  holds the 50 newest ended rows where `subscriber_task_id = :id`.
  `pr_automation` lists this task's change requests with any per-PR switch
  enabled, read from the existing options stores.
- `DELETE /api/v1/agent-subscriptions/:id` ends a row with `removed_by_user`
  through [Ending and fencing](#ending-and-fencing). It requires workspace
  access to the row's workspace. Ending an already ended row returns success
  without change.
- The WebSocket event `agent_subscription.changed` carries
  `{workspace_id, subscription_id, subscriber_task_id, subscriber_session_id,
target_task_id, status, revision}`. It is published after every committed
  change. `gateway/websocket/task_notifications.go` forwards it only to
  clients authorized for `workspace_id`.
- `pr_automation` is read through a narrow `TaskPRAutomationSummaryReader`
  interface injected into the task handlers from `backendapp/gateway.go`.
  It is backed by the GitHub and GitLab options stores, because
  `TaskHandlers` holds neither store. The web slice ignores a read whose revisions are older than ones it
  already applied, and refetches after a WebSocket reconnect.
- The web slice keeps the open task's read. Session tabs and phone session
  rows derive their bell count from `watching`, so session read models do not
  change.

## Control flow

### Admission

`subscribe_kandev` runs one store transaction. On PostgreSQL it first takes
`pg_advisory_xact_lock(hashtextextended('agent-subscription-admission:' ||
workspace_id, 0))`. On SQLite the write transaction is already serialized.
Inside the transaction:

1. Validate target kind, events and existence. Reject self-targets, other
   workspaces and ended targets. For `change_request`, see
   [Change-request targets](#change-request-targets).
2. Resolve observe/wait mode and reject blocking dependency cycles under
   the same transaction, as defined in
   [mode and delivery lifecycle](agent-subscription-lifecycle.md#atomic-admission).
3. If an active row exists for `(subscriber_session_id, target_key)`, update
   its events and effective mode atomically and return it, including at the limit.
4. Otherwise count the caller's active rows and reject at 20.
5. Insert the row with a baseline in `occurrences`. The baseline records
   every current key for conditions that are already true, so none of them
   wakes. `settled` has one current key, stored in `last_key`. `needs_input`
   and `failed` can have several, across the sessions of a task or within one
   session, stored in `seen_keys`. An update baselines newly added events the
   same way and keeps the stored keys of events it retains.
6. Commit, then publish `agent_subscription.changed` and return the current
   state.

The baseline is read before the returned state. After commit, the service
evaluates the target once, so a condition that became true between the
baseline read and the commit still wakes. Baseline, live events and
reconciliation derive keys through the same helpers.

### Change-request targets

- **Parsing:** Accept GitHub `https://<host>/<owner>/<repo>/pull/<n>` and
  GitLab `https://<host>/<project_path>/-/merge_requests/<iid>`, ignoring
  any trailing subpath (`/files`, `/diffs`, `/commits`), query or fragment.
- **Key:** `target_key` lowercases the host, owner, repo and GitLab
  `project_path`.
- **Linked row:** The target must match a row for the subscriber task in
  `github_task_prs` or `gitlab_task_mrs`. A row with `detached_at` set counts
  as unlinked, and the error says to link it first.
- **State:** A `merged`, `closed` or GitLab `locked` change request is
  rejected as already ended.

The workspace-scoped lock makes the count and the dependency-cycle check atomic
with the insert. Admission volume is low, so one lock per workspace is
enough.

### Session and task evaluation

**Settled predicate.** A session is settled when all of these hold now:

- state is `WAITING_FOR_INPUT` or `IDLE`;
- its latest turn (`GetLatestTurnBySessionID`) completed without a retained
  turn error. A recoverable failure that returns the session to
  `WAITING_FOR_INPUT` produces `failed`, never `settled`, for that turn;
- no pending clarification or permission request;
- the queue for the session is empty;
- it is not parked on background work;
- it owns no active `wait` subscription, and no ended `wait` subscription whose terminal
  notice is still undelivered (`pending` with `terminal = true`).

Settled is evaluated against current state, never against a stored "held"
flag. The evaluator re-checks affected targets on every signal that can start
or end an activity cycle or clear a blocker:

- `task_session.state_changed`, `message.queue.status_changed`, clarification events, `session.pending_action_changed` and `task_session.activity_changed`: re-check that session and its task.
- A non-terminal subscription end or mode change: re-check its subscriber session and task.
- A terminal notice discarded by the dispatch guard or the end of the turn it started: re-check its subscriber session and task.

A terminal end of a `wait` subscription does not release its blocker by itself. Its queued or reserved
notice remains a blocker until it is discarded or its turn starts.

**Cycle keys.** The `settled` occurrence key identifies the activity cycle:

- **Session target:** the session's latest turn ID. A new turn has a new ID,
  so an unsettled earlier cycle is superseded and never fires.
- **Task target:** a digest of `(session_id, latest_turn_id)` pairs for all
  sessions of the task, sorted by session ID. Any new turn in any session
  changes the digest, whatever the relative order of turn IDs. No extra
  counter is stored because the digest is derived from persisted turns.

A `settled` occurrence fires when the predicate holds and the key differs from
`occurrences.settled.last_key`. For a task, at least one session must be
settled and every other session settled or ended, so cancelling or failing
the last active session never produces `settled`.

**Other events:**

- **needs_input:** Key = pending clarification or permission ID, taken from
  the occurrence extractors used by notifications
  (`clarificationNotificationOccurrence` and
  `permissionNotificationOccurrence` in `backendapp`). Move them to a shared
  helper instead of duplicating them.
- **failed:** Key = failure occurrence ID from `task_session.turn_failed` or
  the state change to `FAILED`.
- **ended (terminal):** On `COMPLETED`, `CANCELLED`, `session.removed`,
  `task.deleted`, or `task.updated` with `archived_at` set. Ends the row with
  `target_ended` and delivers the terminal notice.
- **Task targets** fan out `needs_input` and `failed` from any session of the
  task.

### Change-request evaluation

The evaluator subscribes to `github.task_pr.updated` and
`gitlab.task_mr.updated`. It loads active `change_request` rows by
`target_key`, updates `last_observed_at`, and compares against `occurrences`.

**checks_finished** requires complete evidence for the current head:

- **GitHub:** Evidence comes from `TaskPR.check_summary` (`CheckSummary`)
  whose `HeadSHA` equals `TaskPR.HeadSHA`, with a `Display` observation
  (`CheckDisplayObservation`). Stored rows carry no queued or running
  counters, so the rule uses the fields that exist:

- `Display.State == success`: complete success evidence; counts are `ChecksPassing` of `ChecksTotal`.
- Selected `failure` with no active checks and `ObservedAt` set: complete failure evidence; counts include `FailureRecords`.
- Failure with active checks, or from a rollup/legacy source: not evidence; wait for a selected observation that rules out active checks.
- `pending` or absent `Display`: not evidence.
- Explicit empty state with `Observed > 0` and `Skipped == Observed`: `skipped`, all checks were skipped.
- Explicit empty state with `Observed == 0`: no event, the head has no checks.
- `check_summary.HeadSHA` different from `TaskPR.HeadSHA`: not evidence.

- **GitLab:** the head pipeline for the current `HeadSHA` has a terminal
  status (`success`, `failed` or `canceled`). GitLab keeps a pipeline
  `running` while any job is still active, so a terminal status is complete
  evidence. Counts come from `PipelineJobsTotal` and `PipelineJobsPass`.
- Key = head SHA. The key is recorded only together with complete evidence,
  so a head reported early as failed still fires once when it completes.

**new_feedback:**

- Fingerprint = GitHub `(ReviewCount, CommentCount,
UnresolvedReviewThreads, ReviewState)` or GitLab `(ApprovalCount,
ApprovalState, UnresolvedDiscussions)`.
- Fire when a count increases or a state changes. Key = fingerprint.
- A decrease updates the baseline without a wake.
- GitLab `UnresolvedDiscussions` is only fetched by
  `GetMRAutomationSnapshot`. `handleTaskMRCIAutomation` calls it only when
  auto-fix or auto-merge is on, and `GetMRStatus` leaves it at 0. For an MR
  with an active `new_feedback` subscription and neither switch on, the
  change-request evaluator calls `GetMRAutomationSnapshot` through the
  existing `gitlabMRAutomation` dependency on each `gitlab.task_mr.updated`.
  It persists the count with `Store.UpdateTaskMRUnresolvedDiscussions`
  before computing the fingerprint. When a switch is on, it reuses the count
  the automation pass already stored.

**Terminal and detach:**

- **Merged or closed:** End the row with `merged` or `closed` and deliver the
  terminal notice.
- **Unlinked:** The delete events published by
  `github/service_task_pr_detach.go` (`TaskPRDeletedEvent`) and
  `gitlab/service_task_mr_link.go` (`TaskMRDeletedEvent`) carry only
  `{WorkspaceID, TaskID, AssociationID}`, and GitLab deletes its row first.
  The evaluator therefore reconciles by task: it loads the task's active
  `change_request` rows and compares them with the task's current
  non-detached `github_task_prs` and `gitlab_task_mrs` rows. Rows with no
  match end with `unlinked`, without a wake. The same per-task
  reconciliation runs at startup (see [Failure and recovery](#failure-and-recovery)).

**Provider candidate hooks:**

- **GitLab:** `Poller.runMRLifecycleSync` iterates
  `ListAutomationSubscribedTaskMRs`. The poller gains an injected
  `SubscribedMRProvider` that returns MR identities with active
  subscriptions, merged into the candidate list. The resulting
  `gitlab.task_mr.updated` events drive the discussion fetch above.
- **GitHub:** Watched PRs are already fully refreshed by `checkPRWatches`.
  The lifecycle-only `syncUnwatchedTaskPRs` sweep leaves check and review
  aggregates untouched, so it is not used. Instead, `syncInboxUnwatchedTargets`
  gains an injected `SubscribedPRProvider`. Subscribed URL-only rows go to
  `refreshInboxAssociations` ahead of the 20-row inbox cursor and within the
  same per-tick budget. The full status path then updates the check summary
  and review aggregates and publishes `github.task_pr.updated`.

### Occurrences and delivery

Each fire is an **occurrence**: `occurrence_id = <subscription_id>:<event>:<key>`.
`occurrences[event]` holds `last_key` and an optional `pending` record
`{occurrence_id, state, recipient_session_id, entry_id, terminal}`.

`needs_input` and `failed` on session and task targets also hold `seen_keys`,
because several of their keys can be true at once. A key that equals
`last_key` or is in `seen_keys` never records again. Recording a new key
appends it. The list keeps the 128 newest keys, so an evicted key that is
still true can cause one repeated wake. `seen_keys` is internal and is not
returned by the read API. `last_key` alone identifies the newest recorded
occurrence, and the dispatch guard uses only that.

Delivery records intent before queueing. Newer occurrences can supersede
older ones; only retained notifications have durable delivery:

1. **Record.** A conditional update (`status = 'active'` or, for a terminal
   notice, the row being ended in the same transaction, and matching
   `revision`) sets `last_key` and `pending.state = pending`. A newer
   occurrence of the same event replaces an older pending one. A lost race
   re-reads and re-evaluates.
2. **Resolve recipient.** Use the subscriber session when it is not
   `COMPLETED`, `CANCELLED` or deleted. Otherwise use
   `resolveTaskPRAgentSession` for the subscriber task. If no session is
   eligible, leave `pending.state = pending`. The panel shows the wake as
   pending, and delivery retries on the subscriber task's next
   `task_session.state_changed` and during reconciliation.
3. **Enqueue.** `queueAndDrainLifecyclePrompt` currently discards the
   queued entry and drains before it returns. Split it into
   `queueLifecyclePrompt`, which returns the `*QueuedMessage`, and
   `drainLifecyclePrompt`. `queueAndDrainLifecyclePrompt` becomes their
   composition, so existing PR and MR callers keep their behavior.
   Subscription delivery calls `queueLifecyclePrompt` with coalesce key
   `agent-subscription:<id>:<event>` and metadata
   `NewUserMessageMeta().WithAutoStart(true).WithWorkflowStep("",
"Subscription", "")`, plus `origin=agent_subscription`, `subscription_id`,
   `occurrence_id` and `terminal`. The coalesce key makes a replacing
   occurrence replace the queued entry.
4. **Mark queued.** A conditional update sets `pending.state = queued` with
   `entry_id` and the recipient, and updates `last_event`, `last_wake_at`,
   `last_recipient_session_id` and `wake_count`. If the update loses to an
   end, the service removes the entry it just queued.
5. **Drain.** Call `drainLifecyclePrompt` only after the mark commits. Then
   publish `agent_subscription.changed`.

`pending` states:

- `pending`: recorded but not queued because there is no eligible recipient or delivery is between steps 1 and 4; show the pending-wake badge.
- `queued`: in the lifecycle queue; no badge.
- Cleared: dispatch guard admitted or discarded the entry; no badge.

Another drain trigger, such as a turn completing, can reach the entry before
step 4 commits. The dispatch guard still admits it, because the occurrence ID
already matches in step 1. A `queued` or cleared occurrence counts as
recorded. The queue owns delivery from there, under ADR 0051's durable,
at-least-once, no-interrupt contract.

Wake text is rendered from a server template and names the occurrence so an
agent can recognize a repeat. The format and per-event detail are in
[Wake text](agent-subscriptions-mcp-contract.md#wake-text).

### Ending and fencing

Ending a row and fencing its wakes use one rule. Terminal ends are the
exception: they deliver their own notice.

- **Non-terminal end** (`unsubscribed`, `removed_by_user`,
  `subscriber_task_archived`, `task_transferred`, `unlinked`): one
  conditional update sets `status = ended`, the reason and `ended_at`, and
  clears `pending`. After commit, the service removes each queued `entry_id`
  with `RemoveEntryForSession`. Removal is best effort because an entry may
  already be reserved for dispatch.
- **Terminal end** (`target_ended`, `merged`, `closed`): in the same
  transaction, end the row and record a `pending` occurrence with
  `terminal = true`, then deliver it through the normal steps.
- **Dispatch guard.** One helper, `guardAgentSubscriptionDispatch`, runs for
  `origin=agent_subscription` before a reserved entry reaches the executor.
  Both queue consumers call it next to their existing archive and ownership
  checks:
  - `executeQueuedMessageWithReservation` for structured sessions;
  - `executeQueuedPassthroughMessageWithReservation`, before
    `deliverQueuedPassthroughPrompt`, for passthrough sessions.

  It admits the entry only when:
  - the row's `occurrences[event].pending.occurrence_id` equals the entry's
    `occurrence_id`;
  - the row is active, or the entry is terminal and the row ended with that
    terminal reason; and
  - the recipient session's task is still in the row's `workspace_id`.

  On admission it clears `pending`. Otherwise it calls
  `DiscardLifecycleReservation` and sends nothing. For a terminal entry,
  discard triggers the subscriber's settled re-check. Admission stays a
  blocker until its turn starts, and the turn's end triggers the re-check.

- **Evaluation fence.** Every evaluator write is conditional on `status` and
  `revision`. An evaluation that read an active row before it ended cannot
  record, and anything it queued before the end is caught by the dispatch
  guard.

## Failure and recovery

- **Crash after record, before queue.** Reconciliation finds
  `pending.state = pending` and resumes at recipient resolution.
- **Crash after queue, before mark.** Reconciliation finds
  `pending.state = pending` and re-queues under the same coalesce key,
  replacing the first entry if it is still queued. If another drain already
  admitted the first entry, the guard cleared `pending` and nothing is
  re-queued. A repeat needs the executor dispatch to be lost after
  admission. That repeat carries the same occurrence ID and is the only one
  permitted, matching ADR 0051's at-least-once contract.
- **Startup reconciliation.** After the queue and task services start, the
  reconciler runs once over every active row and every ended row with a
  terminal pending occurrence:
  - A target task or session deleted or archived while the backend was down
    gets a terminal end with its `ended` notice, through the same delivery
    path.
  - A subscriber task that is gone or archived gets a non-terminal end.
  - Settled, needs-input and failed are re-evaluated against current state
    and stored keys.
  - Pending occurrences are retried.
  - Change-request rows get the per-task link reconciliation. Rows whose
    linked row is missing or detached end with `unlinked`. Rows whose linked
    row is already `merged` or `closed` get a terminal end with their notice.
    Other change-request events wait for the next provider update.

  Running reconciliation twice produces no further messages while occurrence
  keys remain retained; evicted keys may replay.

- **Temporary provider outage.** No update arrives, so no event fires. The
  row stays active and the panel shows `last_observed_at`. Provider auth
  errors surface through existing integration health.
- **No eligible recipient.** The occurrence stays pending and visible. It is
  not dropped.
- **Queue rejects because the subscriber task is inactive.** Apply a
  non-terminal end with `subscriber_task_archived`.
- **Transient delivery or evaluator errors.** Retain intent and retry through
  the bounded service-owned loop in [delivery recovery](agent-subscription-lifecycle.md#delivery-recovery).
  A transient read error never ends a row.

## Persistence

The task store owns `agent_subscriptions`. All writes are single-row
conditional updates, except admission, which is one transaction under the
workspace lock. The subscription service's `task.deleted` handler deletes
rows whose `subscriber_task_id` is the deleted task, following the GitHub and
GitLab `store_task_cleanup.go` pattern. Rows whose target task is deleted get
a terminal end rather than deletion, so the subscriber's history stays
readable.

A [cross-workspace task transfer](cross-workspace-task-transfer.md) has no
dedicated event; it publishes `task.updated` with `source_workspace_id`.
`Repository.TransferTask` (`task/repository/sqlite/task_transfer.go`)
therefore applies the non-terminal end with `task_transferred` inside its own
transaction, to every active row where the task is subscriber or target.
This leaves no window in which a row spans two workspaces. After commit the
service removes the queued entries and publishes `agent_subscription.changed`
for each ended row.

Subscriber archive is detected from `task.updated` with `archived_at` set.
No backfill is needed.

## Security

- The subscriber identity comes only from the trusted MCP principal.
- Targets must belong to the principal's workspace. A change request must be
  linked to the subscriber's task. The dispatch guard re-checks the workspace
  at delivery time.
- Unsubscribe and list are limited to the caller's own rows. Another
  session's ID yields "not found".
- HTTP read enforces workspace reach through the task service. Remove requires
  `task.write`; users who cannot access the workspace receive not found.
- Wake text contains titles, states and counts only. It never contains
  provider tokens or comment bodies.

## Observability

- Structured logs on admission, rejection (with reason), end (with reason),
  occurrence record, queue, dispatch-guard discard and pending-without-
  recipient. Each carries subscription, occurrence, task and session IDs.
- Stdlib `expvar` metrics, following `docs/agent-observability.md`
  naming and registered in `orchestrator/agent_subscriptions_metrics.go`:
  - `agent_subscriptions_active`: closed keys `session`, `task` and
    `change_request`.
  - `agent_subscription_wakes_total`: closed event keys.
  - `agent_subscription_wakes_discarded_total`: closed reason keys `ended`,
    `superseded` and `workspace`.

  No task, session or subscription ID is ever a key. The metrics are added
  to `docs/agent-observability.md`.

## Frontend

- **Desktop:** A `subscriptions` dockview panel registered in
  `dockview-panel-content.tsx` and offered in `dockview-add-panel-items.tsx`
  next to Background Work. It has Watching, Watched by and History tabs.
  - Each row has a remove icon button with a confirmation dialog.
  - Rows show a pending-wake badge and, for change requests, "last checked".
  - PR automation rows open the existing PR popover.
- **Phone:** A `subscriptions` entry in `PluginPanelPicker`. When active,
  `session-mobile-layout.tsx` renders a full-height `SubscriptionsMobileArea`
  modelled on `EnvironmentMobileArea`, with the same tabs and stacked rows.
- **Indicators:** A bell icon with the count in `session-tab.tsx` and in
  `mobile-sessions-section.tsx` rows when the session has active rows in
  `watching`. The slice loads when the task opens, so the bell is live before
  the panel is opened.
- **Copy:** New keys under `subscriptions.*` in `src/locales/*/task.json` for
  every supported locale.

## Related decisions

- [Session-owned agent subscriptions](../../../decisions/2026-12-24-session-owned-agent-subscriptions.md)
- [PR agent notifications extend task PR automation](../../../decisions/0051-pr-agent-notifications-extend-task-pr-automation.md)
