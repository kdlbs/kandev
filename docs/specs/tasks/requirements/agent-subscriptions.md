---
status: draft
system: tasks
created: 2026-12-24
owners:
  - kandev
---

# Agent Subscriptions Requirements

## Overview

Delivery status: session and task subscriptions are shipped (PR 6188).
Change-request events and plugin sources are not.

Agent subscriptions let an agent session ask Kandev to wake it when something
else changes: another session finishes or needs input, another task ends, or a
linked pull or merge request finishes its checks or receives feedback. The agent subscribes through MCP,
ends its turn, and receives a queued message when the event happens.

The task system owns this contract because the subscriber, the delivery
queue, and the session and task targets are task primitives. Change-request
observation stays with the GitHub and GitLab integrations; this capability
consumes their published updates. The per-PR automation switches defined in
[CI and PR automation](../../ui/requirements/ci-pr-automation.md) keep their
behavior and are not replaced. Plugins can add their own target kinds and
events through
[plugin subscription sources](../../plugins/requirements/agent-subscription-sources.md);
subscription, delivery and panel rules here apply to those targets too.

Unavailability has three distinct outcomes, all visible in the
Subscriptions panel:

- A temporary provider outage keeps the subscription active. The panel shows
  when the change request was last observed, and wakes resume with the next
  successful observation.
- Permanent loss of the target ends the subscription with a recorded reason.
  A deleted or archived task or session also delivers the final `ended`
  wake; an unlinked change request does not.
- Loss of the subscriber session falls back to another session of the
  subscriber task. If no session can receive the wake, it stays pending and
  visible until one can.

## Terminology

- **Subscriber:** The agent session that created the subscription through its
  session-bound MCP server.
- **Target:** The task session, task, linked change request, or plugin
  target being watched.
- **Change request:** A GitHub pull request or GitLab merge request linked to
  a task.
- **Wake:** A message queued to the subscriber session when a subscribed event
  happens.
- **Watching session:** A session that is the subscriber of at least one
  active subscription.
- **Settled:** A session whose latest turn completed without error, with no
  pending question or permission request, no queued messages, no
  [background work](../../agents/requirements/background-work.md) it is
  parked on, no active `wait` subscriptions of its own, and no undelivered final
  notice from one of its own `wait` subscriptions. An `observe` subscription
  does not itself block settlement; its actual queued messages still do. Each of these is a **blocker**.
  A turn that ends in a recoverable failure produces `failed`, not
  `settled`. Settled is a condition of current state, checked again whenever
  a blocker clears.
- **Activity cycle:** The period from a target becoming active (any of its
  sessions starting a turn) to it becoming settled. Each cycle produces at
  most one `settled` event. A new turn starts a new cycle and supersedes an
  unsettled one.

## Requirements

### REQ-TASKS-AGENT-SUBSCRIPTIONS-001: Subscribe and unsubscribe through MCP

**Intent:** Agents can register and remove interest in a target without
polling or blocking a turn.

**User story:** As an agent coordinating work, I want to subscribe to a
session, task or change request, so that I can end my turn and be woken when
it changes.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.1:** When a session calls
  `subscribe_kandev` with a target and one or more supported events, the
  system shall create an active subscription owned by the calling session and
  return its ID, a target label, the subscribed events and the target's
  current state as one value from a fixed set per target kind, without
  waiting for any event.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.2:** When the same subscriber subscribes
  again to the same target, the system shall update the event set of the
  existing active subscription and return the same ID.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.3:** The system shall reject a
  subscription whose target is the calling session, is in another workspace,
  does not exist, is already ended, or names an event the target kind does not
  support, with an error that states the reason. It shall also reject a
  blocking `wait` that creates any dependency cycle among session or task
  targets, including the caller's own task and cycles longer than two edges.
  Observation alone shall not create a settlement dependency.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.4:** The system shall reject a new
  subscription when the calling session already owns 20 active subscriptions.
  Re-subscribing to an existing target at the limit shall succeed. Concurrent
  requests shall never leave more than 20 active subscriptions or an accepted
  blocking wait cycle, including concurrent creates and mode changes.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.5:** When a session calls
  `unsubscribe_kandev` with one of its own active subscription IDs, the system
  shall end it with reason `unsubscribed`. An ID owned by another session
  shall be rejected as not found.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.6:** When a session calls
  `list_subscriptions_kandev`, the system shall return its active
  subscriptions with target, label, events, mode and last wake.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.7:** The subscription tools shall be an
  optional built-in tool package, selected by default for task and automation
  sessions and removable through built-in package policy. When a session's
  package selection excludes it, the session shall not receive the tools or
  their prompt guidance.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.8:** Every rejection shall return a
  stable error code and a one-sentence message. Only transient failures shall
  be marked retryable.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.9:** The package's three tool definitions
  together shall not exceed 1,600 bytes, and its prompt guidance shall not
  exceed 160 bytes.

- **AC-TASKS-AGENT-SUBSCRIPTIONS-001.10:** New subscriptions shall default
  to `observe`; explicit `wait` shall hold the subscriber unsettled until
  removed or ended, including after a wake. Existing subscriptions shall
  retain their previous blocking behavior on upgrade. Re-subscribing without
  a mode shall preserve the existing mode. Explicit mode changes shall be
  atomic with event changes; rejection shall leave the old row unchanged.
  Subscribe and list responses shall report the effective mode.

### REQ-TASKS-AGENT-SUBSCRIPTIONS-002: Session and task events

**Intent:** A subscriber learns when a session or task reaches a state that
needs its attention.

**User story:** As a coordinating agent, I want to know when a worker session
is done, stuck on a question, failed or gone, so that I can continue without
polling.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.1:** When a subscribed target session
  becomes settled, the system shall produce one `settled` event for that
  activity cycle.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.2:** While any blocker remains, the
  system shall not produce `settled`. When the last blocker clears, in any
  order, and no new turn has started, the system shall produce the event once.
  When a new turn starts first, the earlier cycle shall produce no event.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.3:** When the target session raises a
  clarification question or permission request, the system shall produce one
  `needs_input` event per pending request.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.4:** When the target session fails, the
  system shall produce one `failed` event per failure occurrence.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.5:** When the target session completes,
  is cancelled or is deleted, or its task is archived or deleted, the system
  shall produce an `ended` event and end the subscription, whether or not
  `ended` was requested.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-002.6:** For a task target, the system shall
  produce `needs_input` and `failed` for any of the task's sessions. It shall
  produce `settled` once per task activity cycle, when at least one session
  in the task is settled and every other session is settled or ended. It shall produce `ended` when the task is archived
  or deleted.

### REQ-TASKS-AGENT-SUBSCRIPTIONS-003: Change request events on GitHub and GitLab

**Intent:** An agent can wait for its pull request or merge request checks
and reviews without polling the provider.

**User story:** As an agent that opened a pull request, I want to be woken
when checks finish or reviewers respond, so that I can fix failures or
address feedback.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.1:** The system shall accept a change
  request target only when it identifies a GitHub pull request or GitLab merge
  request linked to the subscriber's task and not detached. Otherwise the
  error shall tell the agent to link it first. It shall accept URLs with
  trailing subpaths, queries or fragments, treat host, owner, repository and
  project path case-insensitively, and reject a merged, closed or locked
  change request as already ended.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.2:** When every reported check or pipeline of
  the current head commit is finished and a later observation confirms it, the
  system shall produce one `checks_finished` event with counts and a result:
  `failed` if any check failed, else `passed`, or `skipped` if all were. A
  failure while other checks are unfinished shall not produce it.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.3:** When reviews, comments or unresolved
  review threads increase, or the review or approval state changes, the system
  shall produce a `new_feedback` event describing what changed. It shall not
  produce a second event for the same observed feedback.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.4:** When the change request is merged or
  closed, the system shall deliver a final notice and end the subscription.
  When it is unlinked or detached from the task, the system shall end the
  subscription without a wake. Both shall also apply when the change happened
  while the backend was stopped.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.5:** The system shall observe subscribed
  change requests even when no per-PR automation switch is enabled, including
  GitHub pull requests linked only by URL.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.6:** The existing five per-PR automation
  switches shall keep their current storage, controls and prompts.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.7:** When checks are unfinished, none is running
  and nothing changed for ten minutes, the system shall produce one
  `checks_stalled` event for `checks_finished` subscribers. It shall state the
  time without updates, name unfinished checks and quote their descriptions,
  so the agent can investigate what blocks CI, such as a missing label.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.8:** After either event the subscription shall stay
  active and silent until checks change. A change on the same head commit, such
  as after adding a label, shall lead to a new event.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.9:** Time without provider observations shall not
  count as time without CI updates.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-003.10:** Subscribing shall report the current CI state,
  including `checks_stalled`. Provider text shall be bounded, quoted and
  treated as untrusted.

### REQ-TASKS-AGENT-SUBSCRIPTIONS-004: Wake delivery

**Intent:** Wakes reach the subscriber reliably without disturbing its work.

**User story:** As an agent, I want wakes to arrive as queued messages after
my current turn, so that my work is never interrupted.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.1:** The system shall deliver the latest retained
  occurrence per subscription and event kind as a durable queued message to the subscriber session. It shall not
  interrupt a running turn, and it shall start the session's next turn when
  the session is idle.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.2:** The wake shall state the target,
  event, event-specific detail, subscription ID and occurrence ID, and say how
  to unsubscribe, or that the subscription ended. It shall not exceed 600
  characters.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.3:** When a newer event of the same kind
  for the same subscription arrives before the earlier wake is delivered, the
  system shall replace the queued wake with the newer one.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.4:** When the subscriber session
  ended or was deleted and its task is still active, the
  system shall deliver the wake to another session of that task and record it
  as the recipient. A watched session shall not receive its own wake. When
  no session can receive it,
  the wake shall stay pending, the panel shall show it as pending, and the
  system shall deliver it when a session becomes eligible.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.5:** When the subscriber task is archived
  or deleted, the system shall end its subscriptions with a recorded reason
  and discard undelivered wakes. When a task moves to another workspace, the
  system shall end every subscription where that task is subscriber or target.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.6:** After a backend restart, the system
  shall re-evaluate active subscriptions and produce events recoverable from
  current persisted state, including the final `ended` wake for a task
  or session target deleted or archived meanwhile. Delivery of retained occurrences is at least once: a recorded occurrence
  shall not be reproduced while its key remains in bounded deduplication
  state. Eviction can permit replay. Transitions no longer represented in
  persisted state need not be reconstructed. A crash between
  queue acceptance and recording may repeat that one wake with the same
  occurrence ID.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.7:** When a subscription ends by
  unsubscribe, user removal, subscriber archive or delete, or transfer, the
  system shall not deliver its queued or in-flight wakes, including wakes
  already reserved for dispatch, for structured and passthrough sessions
  alike. The final notice of the subscription's own terminal event shall
  still be delivered.

- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.8:** Transient persistence or dispatch
  admission failures shall retry automatically with bounded backoff, without
  requiring another target event, user action or process restart. Recovery
  shall survive restart and retain cancellation, ownership and supersession
  guards in both structured and passthrough delivery. Removing a subscription
  shall prevent subsequent retries from delivering it. No eligible recipient
  shall remain a distinct pending condition, not a delivery failure.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-004.9:** Tool guidance and wake text shall
  identify wakes as coalesced notifications and instruct the agent to read
  current target state. The contract shall not promise every transition,
  unbounded deduplication or an event ledger.

### REQ-TASKS-AGENT-SUBSCRIPTIONS-005: Subscriptions panel

**Intent:** Users can see which session watches what and remove stale
watches.

**User story:** As a user, I want a task panel listing each session's
subscriptions and who watches it, so that I understand why agents wake up
and can stop unwanted watches.

#### Acceptance criteria

- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.1:** The task view's add-panel menu shall
  offer a Subscriptions panel.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.2:** The panel's Watching tab shall group
  the task's active subscriptions by subscriber session and show target,
  events, last wake, any pending undelivered wake and age. Change-request rows
  shall also show when they were last observed. It shall also list the task's
  change requests with per-PR automation enabled, linking to those switches.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.3:** The Watched by tab shall list active
  subscriptions from any session in the workspace that target this task or one
  of its sessions, with the subscriber's task and session.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.4:** The History tab shall list this
  task's ended subscriptions, newest first, with end reason and time.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.5:** When a user removes a subscription
  and confirms, the system shall end it with reason `removed_by_user`. The
  user must have `task.write` in the workspace. The panel shall offer no
  control to create subscriptions.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.6:** The panel shall update live when
  subscriptions are created, fire or end, and show distinct empty, loading
  and error states with a retry action.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.7:** The active conversation shall show a
  localized Watching chip above the composer beside background work when its
  session owns active subscriptions, counting both observation and wait modes.
  Desktop session tabs and phone session rows shall not show watch indicators.
  The chip shall disappear at zero; existing panel-menu access shall remain.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.8:** On phones, the panel shall open from
  the task views sheet as a full-height view with the same tabs, touch
  targets of at least 44 pixels, and no horizontal scrolling at 375 pixels
  wide.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.9:** All panel copy shall be localized
  in every supported locale.

- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.10:** Watching and Watched by rows shall
  distinguish Observing from Waiting. Pending delivery shall show retry
  progress and prolonged failure without raw internal errors, update live,
  and clear after recovery. Removal shall remain available during retries.
  These states shall preserve desktop and phone access and localization.

- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.11:** Activating the chip shall show the
  current session's subscriptions using the same desktop popover and touch
  summary drawer interaction as background jobs. View all shall open or focus
  the task Subscriptions panel on Watching, grouped by subscriber session, or
  the full-height touch view. Repeated activation shall not duplicate panels.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.12:** Switching conversations shall never
  show another session's count. Before the first successful read no numeric
  count shall be claimed; initial errors shall expose a Subscriptions action
  leading to retry. Refresh errors shall retain known data with a visible
  stale indication. Removing the last watch shall leave the panel usable;
  closing it shall return focus to the chip or composer if the chip is gone.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.13:** The chip shall support keyboard and
  touch activation, visible focus, and an accessible name including the count.
  Phone layouts shall fit at 375 pixels without horizontal scrolling and
  preserve at least 44-pixel tap targets with compact visible controls.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.14:** Each watch in the chip summary shall take
  two lines: the target's current task and session name, or its stored label,
  with its latest state or delivery problem; and only its own conditions.
- **AC-TASKS-AGENT-SUBSCRIPTIONS-005.15:** Panel rows shall use the same
  two-line form. Selecting live rows shall show mode, age and wake count.
  Watched by rows shall name the watcher, and History rows the end reason.
  Session headings shall appear only with several sessions.

## Out of scope

- Users creating subscriptions from the UI.
- Cross-workspace watches.
- User-scheduled wakes and heartbeats, but not internal delivery retries.
- A subscribe shortcut on `create_task_kandev` or `spawn_session_kandev`.
- Changes to the five existing per-PR automation switches or to auto-fix
  and auto-merge.
- Showing "waiting on a watch" in task lists, the board or wait reasons.
- Unlinked change requests, issues, workflow steps and other built-in
  integrations. Others use plugin subscription sources.

## Implementation plans

- [Initial delivery](../../../plans/agent-subscriptions/plan.md).
- [Mode and delivery corrections](../../../plans/agent-subscription-reliability/plan.md).

- [Composer watch chip](../../../plans/subscription-watch-chip/plan.md).
