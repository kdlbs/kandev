---
status: draft
system: office
requirements:
  - REQ-OFFICE-INBOX-001
---

# Workspace approval defaults

Office owns the inbox, agent identity, defaults and decisions. The task service and
workflow engine consume the same completion decision. This design covers
[the approval criteria](../requirements/inbox.md) .6, .9 and .10.

## Skill proposals

Resolve the Office caller from the authenticated route. Derive authorship on the
server. Check workspace membership, permission and edit ownership before reading
the skill-change flag. Deny a missing governance read with a retryable error.
Keep the existing manager path and direct publication when the setting is off.

For gated writes, persist the proposed content and source metadata in the existing
skill creation approval payload. Include workspace, canonical slug, actor, target,
approved base hash for edits and proposed content hash. Deduplicate concurrent
pending requests by that identity in the approval store. Return the pending
identity to the caller. Leave the published registry and configuration untouched.
Show actor, target and proposed change in Inbox to authorized reviewers only.

In the skill decision handler, recheck target ownership, slug uniqueness and base
hash. Apply only the reviewed version through the existing skill writer. A repeated
decision with an already matching hash is a no-op. A stale base requires a new
proposal. Rejection never writes. Record the decision durably before publication
and expose failed application for idempotent retry after restart. Never mark the
proposal active from queue acceptance alone. Validate both the skill registry
and deployed snapshot after a decision. Audit approval and version IDs without
logging instructions or credentials.

## Human approval

Resolve the task completion default in the shared Office creation path for root,
child and routine-generated work. Exclude hidden chat and run-owned sessions.
Persist the effective human requirement alongside task policy in the create
transaction. Distinguish omission from an authorized explicit override.
Keep existing tasks without this marker unchanged. Abort on lookup or persistence
failure. Explicit agent seats continue to use workflow scope.

Use the existing human decision identity in `dashboard/decisions.go`. No agent
profile represents the human. Include the required human in the task projection,
Inbox and pending computation until an authorized, current review decision
satisfies it. A Done click alone never records that decision. Preserve supersession
on a new review. Use the same predicate on board moves, status edits, runtime and
automatic terminal writes. Recheck the workflow entry at commit. A losing writer
returns the existing conflict and pending identities without releasing blockers.
Refresh the task and inbox on committed decisions. Show pending review and return
focus to the status control on conflict, including on phone.
