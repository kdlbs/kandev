---
status: current
system: platform
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-003
---

# Delivery settlement replay

Platform owns the [retention contract](backend-agent-delivery-retention.md).
The orchestrator owns recovery actions. The task repository provides candidates
and verifies settlement under the existing session and delivery locks.

## Restart selection

At the global call in `reconcileDurableQueueStateOnStartup`, collect pending
Queue and Send Now identities once through the message queue service. Index by
session and dispatch attempt. Keep the queue schema and claim parsing inside
its owner. A list failure must propagate before dispatch recovery proceeds.

Add a startup-specific read beside `ListPendingAgentDeliverySettlements`.
Keep the existing session-scoped path and the separate bounded repair for
completed terminals. Use the same SQLite and PostgreSQL query semantics.
Stream compact candidate identities in existing order, joining submission
and workflow key and checking for open recovery blocks and superseding
terminals with indexed lookups. Read current session state and recovery
identity once per distinct session in bulk, using the existing metadata
decoder. Avoid loading transcripts, inbox payloads or all sessions of a task.
Close read cursors before invoking any settlement writes.

Always return pending effects. For `block_resolved`, omit only rows whose
submission already agrees and whose only outstanding dependency is a workflow
receipt. Preserve candidates for any of the following reasons.

- A matching completed workflow receipt allows finalization, or a later
  terminal permits supersession.
- A claim may need acknowledgement, a live or archived block needs resolution,
  or the matching notice needs a phase or stream correction.
- The current terminal can repair active session state. Match the current
  owner and turn so active successors do not reactivate their entire history.

Use claim sets as hints only. On uncertain ownership keep the guarded path.
Propagate database read errors. If session metadata cannot be decoded,
retry that session through the guarded path. Superseded terminals can retire
without inspecting notices. A required clear still propagates decode errors. Materialize only eligible effects for
`settleAgentDeliveryEffect`. Selection grants no authority to write.
Recheck latest sequence, ownership, claim and payload identity, notice and
workflow proof in the existing mutation paths. Races remain retryable on
the next scoped reconciliation or restart. No age cutoff or first-page limit
may hide work. A scan of compact identities can still scale with history.

## Recovery events

In `clearAgentDeliveryRecoveryNotice`, propagate errors first. Call
`publishAgentDeliveryRecoveryState` only when `ClearAgentDeliveryRecovery`
reports a committed change. This includes block-only changes. Settlement separately reports whether it resolved any open or archived
blocks at commit. Publish once for that change even if the notice is absent
or later claim cleanup fails. Coalesce a change to both in the same attempt.
Keep queue notifications and independent state convergence separate.

## Settlement dependencies


For terminal and prompt payload cleanup, require all of the following:

1. Exact terminal identity is within the contiguous projected cursor.
2. Submission state/outcome matches authoritative terminal evidence, including cancellation and superseding terminals.
3. Terminal effect is `completed` with a non-null completion time. `pending` and `block_resolved` are protected.
4. No unresolved Queue or Send Now claim refers to that dispatch attempt/submission.
5. No matching open recovery block or reconnecting/uncertain notice requires this evidence.
6. Required workflow intents are durably applied or a durable guarded no-op records why no transition applies.

Persist submission `fully_settled_at` only at this boundary, plus immutable terminal stream/sequence/turn binding.
This differs from existing `settledAt` in terminal settlement, which timestamps outcome/block resolution rather than all dependencies.
A superseded terminal alone cannot prove full settlement. Preserve terminal-first completion when prompt RPC returns after projection/pruning. Use `session.go` structural JSON CAS for notice updates; reordered keys must not defeat exact-value matching.

Workflow receipts currently lack reliable session identity. New receipts must bind their owning turn/session before any ownership-based cleanup.
Backfill only through a unique existing canonical turn, without parsing arbitrary effect keys as authority.
Unbound legacy receipts remain; report their count. Do not expire them by age.
The retention worker never resolves blocks.
Use the guarded workflow outcome writer. Failed provider turns certify no successful workflow action; deferred recovery still pins needed evidence.
Each evaluated terminal records a session/incarnation/harness/submission/turn-bound authoritative outcome: applied transition or guarded no-op.
Reuse the existing workflow effect key/type and `Outcome` field; fill its existing identity fields and commit `completed` plus timestamp. Do not create a second receipt store.
No-workflow/quick-chat sessions and scheduler-owned Office terminals certify `not_required`; workflow-routed Office turns still require their actual workflow decision.
Successful evaluation with no actions or only RequiresApproval-skipped actions records `no_automatic_transition`; it does not grant approval or consume a later human action.
Clarification, missing completion signals, queued-input drainage, pending moves and read/engine failures remain deferred, never no-op.
On adoption, [automatic reclamation](automatic-delivery-reclamation.md) records a missing completion signal as `no_automatic_transition`.
The writer rechecks exact turn/generation and workflow-policy revision under existing admission plus shared delivery locks; losing that comparison leaves evidence protected.
Persist the receipt with its guarded decision; receipt failure blocks full settlement. Recovery reuses the original bound decision, never evaluates against a successor step.
Retention never creates workflow receipts.
