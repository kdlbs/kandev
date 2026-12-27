# ADR-2026-12-24-session-owned-agent-subscriptions: Deliver Agent Subscriptions as Session-Owned Lifecycle Wakes

**Status:** proposed
**Date:** 2026-12-24
**Area:** backend, frontend, MCP, workflow, GitHub, GitLab, plugins

## Amendment

[ADR 2026-12-26](2026-12-26-agent-subscription-wait-modes.md) changes the
original all-watches-block rule to explicit wait mode, adds bounded automatic
retries and clarifies coalescing and bounded replay. The original rationale
below is historical where it conflicts with that accepted amendment.

## Context

Delivery status: this ADR describes the planned extension points as well as
the initial delivery. PR 6188 ships session and task subscriptions only;
GitHub/GitLab change-request events are deferred, and plugin sources are not
shipped yet.

Agents that coordinate work need to react to changes they do not control:
another agent session finishing its turn, a sibling task being archived, or
a pull request's checks finishing. Today an agent can only poll through MCP
reads or ask the user to come back later. Polling burns turns and tokens, and
an agent that ends its turn has no way to be woken by a later change.

Kandev already has durable, non-interrupting delivery for server-originated
prompts. [ADR 0051](0051-pr-agent-notifications-extend-task-pr-automation.md)
routes per-PR lifecycle prompts through the lifecycle message queue, and the
GitHub and GitLab pollers already observe linked change requests. Those
switches belong to the task and the user. They do not record which agent asked
for an update, and they cannot target another session or task.

t3code and Paseo both expose MCP watch tools that return immediately and wake
the agent later with a queued message. Paseo also keeps a watching agent in a
"waiting" state so its own subscribers are not told it is done while it waits.

## Decision

Kandev adds **agent subscriptions**. A subscription is created by an agent
through MCP and is owned by the calling session. The trusted MCP principal
supplies the subscriber; callers never pass a subscriber identity.

A subscription targets one of:

- a task session (`settled`, `needs_input`, `failed`, `ended`);
- a task (the same events aggregated across its sessions); or
- a change request linked to the subscriber's task, on GitHub or GitLab
  (`checks_finished`, `new_feedback`, with a final notice on merge or close);
  or
- a plugin target, of a kind and with events declared by an installed
  plugin's `subscription_sources` manifest contribution.

Plugins only report what happened. A plugin validates and names its targets
when an agent subscribes, and reports occurrences through an idempotent Host
v2 command authorized per workspace by the `agent_subscription_sources`
capability. Kandev owns the subscription rows, deduplication, recipients,
wake text and fencing, exactly as for built-in targets. Plugins cannot create
subscriptions, pick recipients, see subscriber identities or add events to
built-in targets. Uninstalling a plugin ends its subscriptions with a final
notice; a disabled or unapproved plugin leaves them active without wakes.

Subscribe calls return immediately with the target's current state. The
server evaluates subscriptions from existing signals: task session state and
turn events, clarification and permission requests, task archive and delete
events, and the `github.task_pr.updated` and `gitlab.task_mr.updated` events.
It records each matching event as a durable occurrence before queueing it,
then delivers it as a lifecycle prompt through the existing durable queue
path, split so the occurrence is marked queued before the queue drains.
Delivery never interrupts a running turn and coalesces per subscription and
event kind. It is at least once: a recorded occurrence is never produced
again, but a crash between queueing and marking may repeat one wake with the
same occurrence ID. Ending a subscription fences its undelivered wakes at
dispatch time in both the structured and passthrough queue consumers, except
the subscription's own terminal notice.

New pull request events use this subscription model instead of new per-PR
automation switches. The five existing per-PR switches keep their current
behavior and storage.

A session that owns at least one active subscription is **watching**.
`settled` is a condition of current state: turn ended, no pending input, no
queued messages, not parked on background work and not watching. It is
re-checked whenever one of those blockers clears and fires once per activity
cycle. This prevents a
coordinator from being told a worker is done while the worker is still waiting
on its own CI watch.

Subscriptions end on explicit unsubscribe, when their target can no longer
produce events, or when the subscriber task is archived or deleted. Ended rows
remain readable as history until the subscriber task is deleted. The task view
gains a Subscriptions panel that shows, per session, what it watches and who
watches it. Users can remove subscriptions but cannot create them.

## Consequences

- Agents can coordinate across sessions and tasks without polling.
- One new table (`agent_subscriptions`) in the task store. Rows are deleted
  with the subscriber task and ended when a task moves to another workspace.
- One new subscription service in the orchestrator consumes existing events
  and the lifecycle queue. No new scheduler, poller or delivery transport.
- The GitLab poller must include subscribed merge requests in its candidate
  pass. The GitHub URL-only sweep must give subscribed PRs the full status
  refresh so check and review aggregates are current.
- The plugin protocol gains one optional plugin RPC and two Host v2 exact
  commands, and the manifest gains `subscription_sources`. Plugins without
  the contribution are unaffected. A plugin that stays unavailable also keeps
  its watchers from settling until a user removes the subscription.
- Three tools ship as the optional built-in package `kandev-subscriptions`,
  selected by default for task and automation sessions, so Core and every
  agent that never subscribes pay no added context. Plugin sources reuse the
  same tools. Tools are available to structured and passthrough sessions
  alike; wakes arrive as normal queued prompts.
- Hold-until-watches-end makes `settled` later, never earlier. A watcher with
  a forgotten subscription delays its subscribers until the subscription ends,
  so each session has a bounded number of active subscriptions and the panel
  lets users remove stale ones.

## Alternatives Considered

1. **Add new per-PR switches for checks and feedback.** Rejected because
   switches are task-owned user settings. They cannot name the requesting
   session, target other tasks or sessions, or end on their own.
2. **Blocking wait tools.** Rejected because a blocked tool call holds a turn
   open, times out on most agent transports, and cannot survive restarts.
3. **A separate event bus or webhook delivery for agents.** Rejected because
   ADR 0051 already provides durable, non-interrupting delivery with
   archive and ownership guards.
4. **A digest window per subscriber.** Rejected because coalescing by
   subscription and event kind already bounds queued wakes without adding a
   timer.
5. **Report `settled` on every turn end.** Rejected because a session that is
   still waiting on its own watch is not done from its subscribers' view.
6. **Plugins deliver wakes through their own MCP tools and
   `SendTaskMessageExact`.** Rejected because each plugin would reimplement
   identity, deduplication, fencing and recovery, and its watches would be
   invisible to the panel and to `settled`.
7. **Plugins emit events with `EmitEvent` for the host to match.** Rejected
   because `EmitEvent` is best-effort and ungated, so reports could be lost
   or sent by plugins without workspace approval.
