---
status: draft
system: tasks
requirements:
  - REQ-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001
---

# Own-Task Subscription System Design

## Purpose and boundaries

This companion to [agent subscriptions](agent-subscriptions.md) defines how the
evaluator treats a watcher that belongs to the target task. Admission, delivery and
wake text do not change.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-TASKS-AGENT-SUBSCRIPTION-OWN-TASK-001` | [Evaluation](#evaluation) |

## Evaluation

`agentSubscriptionTaskSettled` takes an excluded session ID. It skips that session
in the settled and ended counts and in the turn digest that forms the cycle key.
The key therefore changes only when another session starts a turn.

`evaluateSettledTaskSubscriptions` evaluates each subscription with its exclusion:
the subscriber session when `SubscriberTaskID` equals the target task, otherwise
none. It computes the unexcluded result once and shares it. The admission baseline
and the returned current state use the same exclusion, so a new watch does not wake
for a condition that was already true.

`recordAgentSubscriptionEventForTargets` skips the task target when the event's
session is the subscriber session.

## Compatibility

Existing own-task watches store a digest that includes the watcher. The first
evaluation after an upgrade can differ and cause one extra wake. No migration is
needed.
