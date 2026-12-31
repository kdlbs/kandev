---
status: current
system: tasks
requirements:
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-001
  - REQ-TASKS-CROSS-WORKSPACE-TRANSFER-005
---

# Repository bindings during cross-workspace task transfer

This design implements AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7–001.9. The [transfer design](cross-workspace-task-transfer.md) owns authorization, transaction ordering, receipts, and replay. The [workspace system](../../workspaces/README.md) remains the owner of repository registrations and physical checkouts.

## Resolve and reserve

After authorization and receipt replay, enumerate all active destination
candidates using the new-task identity rules, not its initializer, auto-import,
default branches, or oldest-match lookup. Prefer immutable provider repository
identity in its canonical provider/host scope; use verified remote identity
only where no stronger identity exists. Never downgrade a mismatched
authoritative ID to a URL match. Local registrations must resolve to the same
physical Git backing. Require a unique one-to-one mapping for the complete
set of registrations; equal display names do not count as evidence.
Workspace entries are named after registrations, so a task with several
repositories or folders also needs equal names, and a further repository linked
into a local workspace root needs the same registered directory. On-demand and
sparse checkouts need Git credentials that Kandev manages in the destination, as
they do for a new task. A move checks what task creation checks. Other settings
of the destination, such as its provider connection for a public host, secrets,
profile inputs and default executor, apply to the next start, which reports a
missing one without losing the task or its conversation.

Preflight expensive reads outside SQL. Bind the proof to source placement,
the exact repository/environment/checkout inventory, and registration
identity and revisions. Under the existing workspace-first transfer
reservation, re-read the inventory and the entire candidate set and verify
each live reference is to an active registration in the expected source.
A destination-owned reference before transfer is still a source inconsistency.
A changed proof is a conflict, not permission to use a stale mapping. Reserve
every catalog input and write relation up front (PostgreSQL `NOWAIT`, existing
SQLite writer transaction); do not introduce a late table lock.

## Repository reference catalog

Use one explicit catalog for inventory, reservation and mutation. Reach
environment slots through the moving task's owned environments **and** the
environments of its sessions. Use left joins so missing required registrations
do not disappear. Blank optional IDs are not references.

| Relation | Transfer treatment |
| --- | --- |
| `task_repositories`, `task_sessions` | Remap live `repository_id` values in place. Keep branch and session identity; reject bound branch policies, remote contributions and managed contribution destinations. |
| `task_environment_repos` | Remap every slot in an in-scope environment, regardless of status or `deleted_at`: retained rows are still used by reactivation and archived-branch maintenance. Verify exclusive task ownership, stable environment generation and retained branch backing. Keep each slot ID, status and checkout fields; reject key collisions, including with non-active slots. |
| `task_delivery_ledger`, `github_pr_watches`, `github_task_prs`, `gitlab_mr_watches`, `gitlab_task_mrs` | Rebind observation-only rows under their unchanged identities, with destination repository and workspace IDs where stored. Require exact provider host/resource identity and compatible destination configuration; reject key collisions and configurations with unproven mutation quiescence. |
| `task_review_findings` | Rebind live checkout anchors only when the checkout is preserved and the review capture has settled. |
| `turn_repository_changes` and transcript, change set, and archive history | Keep settled historical provenance unchanged. Refuse unfinished capture or cleanup that can still use source repository authority. |
| PR/MR automation settings and state, environment recovery operations | Refuse a switch that is on, a repair that is queued or running for a linked pull request, and a running recovery. Remap settled rows in place; a leftover row under the destination repository trades places with the live one, so no row is dropped. |
| `github_fork_ci_approval_claims` | Refuse a claim without an outcome. A settled claim belongs to its workspace and stays there unchanged. |
| Environment recovery claims and artifacts; plugin/inventory records with repository authority | Treat active work as busy. Do not copy or migrate authority or unresolved artifacts. Decline an unsupported binding rather than dropping it. |

Fail closed on unclassified operational references reachable through task,
owner task, session, environment or change set, including real repository
foreign keys under other names. Enumerate typed embedded references only;
do not search text or immutable history for IDs. Unknown relations unrelated
to the moving task do not block it.

## Admit only quiescent repository context

- **Work:** An active or pending start, resume, passive workspace execution,
  queued delivery, preparation, cleanup, reset, relocation, recovery or
  unfinished capture blocks. A stopped UI status, empty in-memory registry,
  or exit of a setup shell is not proof by itself. Use persisted admissions,
  task/environment barriers and authoritative runtime inventory. Recheck
  under the same reservation that admits new writers. If an admission needs
  source context before its first persistent write, it must first acquire
  an existing visible launch/environment reservation with the expected task
  workspace. Where the product cannot prove this, do not
  admit that shape. Session preparation, launch, resume and
  dynamic route actions take that reservation in `task_runtime_creations` before
  they read repositories or persist launch state, and hold it until the execution is registered or rolled
  back. A launch or recovery request reads the task before its access check and
  takes the reservation after it, so a move during the check refuses the request.
  Provider automation takes it before it reads its options, and drops an event
  that was read in another workspace. Other work continues when the
  reservation cannot be stored, since writers and registration check placement
  again; provider automation does not. Attaching, adopting,
  removing or rebasing a task's repositories and creating its first branch take
  the same reservation, in the workspace their caller was authorized for, before
  they prepare anything. It also holds a task whose last repository is removed
  meanwhile. A live holder renews its reservation; work whose reservation is
  lost is canceled. Passive runtime creation takes it before it reads secrets or calls a
  backend. The row
  carries only task, session and expiry. It is removed when creation ends and
  expires on its own if the controller stopped, after which execution
  registration still checks placement. Unfinished workflow waits, work without its own run, prompts of
  unknown outcome, unfinished turn content and refs of expired turns that still
  have to be removed also count as live.
- **Storage:** Accept an unmaterialized attachment or a local checkout
  independently usable from both workspaces under existing storage rules.
  Reuse read-only worktree identity checks: actual common directory, branch
  registration, slot, root ownership and survivability if the source
  registration is removed. Keep physical proof stable against Kandev writers
  until commit using existing admission; if that cannot be done, refuse.
  Apply the backing check to every slot with a nonempty `worktree_path`,
  `worktree_branch`, `worktree_recovery_head_sha`, `worktree_source_clone_path`
  or `worktree_source_common_dir`, regardless of status or which refs and paths
  still exist. Verify that retained storage metadata identifies the same
  physical Git backing the destination uses. A source-only managed clone is
  unsupported context; provider identity alone does not preserve local refs
  or objects. Only slots with none of those fields qualify for mapping without
  a backing check.
  If a retained slot has neither recorded clone path nor common directory,
  verify the physical backing at the current source registration's local
  path, which existing readers use for legacy slots. Missing metadata is
  not a match. Refuse unproved backing; a proved different backing is
  `repository_context_unsupported`.
  A source-scoped `.kandev-workspace.json` marker or source-owned path that
  must change makes a materialized root unsupported. Judge paths, containment
  and markers where the directory physically is, after resolving symbolic links.
  Several branches of one repository can have checkouts named after its
  registration ID; refuse a retained checkout whose name the destination
  registration would change. Absent markers are not
  ownership proof. Do not rewrite markers, relabel legacy roots, relocate
  storage, materialize a checkout, run setup or run Git hooks as part of a move.
- **Creators:** An issue or review watch deletes the tasks it created by ID when
  their issue or change request closes and when it is reset. An automation that
  keeps one task per pull request archives or deletes it when that closes.
  Refuse a repository-backed task that one of them still records, or that names
  an existing one in its creation metadata, as `workspace_relation_unmapped`.
  The metadata is written with the task row and covers a creator that has not
  recorded its task yet. Refuse hidden automation runs, coordinator
  conversations and agent chats in the same way. A task that an open automation
  run has to start or continue, or that its creation still has to start, is
  busy. Judge that by the run and by the task's sessions, because the markers
  can outlive both.
- **Conversation:** A supported stopped Local/Worktree session must have
  proved teardown and usable native continuation data independent of source
  compute, read by the same rules a resume uses. A waiting conversation with
  finished turns and no such data is unsupported. An environment without a recorded executor type is the default host
  executor. Keep its stopped conversation handle, provider/profile and
  transcript. The normal destination resume must load that conversation on
  new compute with destination credentials. Refuse a row that still needs a
  source executor, sandbox, credential-bearing runtime state or unproved
  detached processes. No runtime handoff marker or resume protocol change.
- **Provider:** Rebind read-only observations and settled automation. Reject
  a live/unsettled action or automation that can still dispatch without a
  shared ownership check. A disabled option alone is not proof an earlier
  send ended: queue entries, open turns, the reservation that automation holds
  while it merges, and the recorded repair state prove it. If persisted evidence cannot exclude an outstanding provider
  mutation, refuse the move; do not cancel, resend, transfer fork-CI claims
  or introduce a provider settlement protocol. Destination observations
  require only the normal provider configuration, not the source's tokens.
  That means a destination connection to the record's host (public GitHub works
  without one) and the repository path the record already observes. A GitHub
  pull request in a parent repository keeps that relation. A registration that
  names no provider, such as a local checkout of a self-hosted project, is
  identified by its remote URL. The provider hosts
  the destination is connected to are part of the proof and are read again
  under the reservation.
- An active provider record without a repository keeps none, but its host must
  stay reachable through the destination connection as well.

The existing repository-free eligibility and preservation path is unchanged.

## Commit and fence stale writers

After the guards pass, update all live IDs and task placement in the existing
transaction, before the final preservation census and receipt. Preserve
stable row identities and verify the resulting operational references,
including non-active environment slots, point only to the destination.
A storage/provider read failure is not proof of
unsupported context. There are no disk or network side effects in the
transaction and no handoff work after commit.

Use the task-row boundary on both sides: attachments, session bindings,
`SQLiteStore.CreateWorktree` (including upsert/reactivation), reconstruction,
review capture and delivery/watch/association writers validate their captured
workspace and the current registration owner before effects or persistence,
as applicable. Resolve an environment through its canonical task owner and
lock/re-read before validating a persisted write. For launch/resume and
Files/Changes/shell reconstruction, check expected workspace before acquiring
source runtime authority. The writer admitted first is visible to transfer;
if transfer wins, an old attempt fails and a fresh destination request resolves
current bindings. Never silently substitute destination authority into stale
work. Validate broker issue/redeem/reissue against current task and repository
ownership, not just the registration's scope; do not carry any previously
issued usable source credential across an admitted transfer. A redemption checks
placement again after the provider answered, before it releases the credential.

A write of the whole task row carries the workspace and workflow of its
snapshot. Compare that workspace with the locked row and refuse a snapshot read
before the move.
A row keeps its identity across a move, so a write that names only the row ID
also names the registration it was prepared for: poll results, watch resume and
attachment compensation skip or refuse a rebound row. So do provider refreshes
and the removal of one repository. A writer that read its workspace separately
from its repository checks both, and an action on a watch applies only to the
binding it was authorized for. Every writer takes the task row before any
narrower lock. A failed task creation deletes its task only while the task is
still in the workspace it was created in. A launch or resume that finds the task
moved changes no session or task state. Replacing the attachment
set checks the workspace even when the new set is empty. Automation options,
automation state and approval claims use the same fence.

The persisted write checks the registration's workspace against the task's
under the task-row lock. A foreign registration is accepted only while the task
still has it attached. A transfer rebinds every attachment, so no stale writer
can meet that condition; it keeps tasks usable that moved before transfers
rebound repositories. Registration of a new execution compares the workspace it
was prepared for, and only for a task with repositories, including a detached
one that a session or checkout still names: a repository-free
conversation keeps reporting under its original workspace after a move.

A repository-free transfer takes no reservation on the repository catalog or
the work-admission tables. Every writer that could attach a repository also
takes the reserved task row.

## Rejection and replay

| Guard | Authorized Web reason |
| --- | --- |
| Destination registration not unique, required host configuration absent, or candidate set or registration proof changed since preflight | `repository_mapping_required` (retryable) |
| Live, pending or unproved repository work, or inventory, environment generation or admission changed since preflight | `repository_runtime_busy` (retryable) |
| Provider automation that is on or unsettled, or retained recovery artifacts | `repository_records_retained` (retryable) |
| Existing cleanup or recovery reservation holds the task | `cleanup_active` (retryable) |
| Confirmed source drift, shared/foreign environment, managed or source-owned root, unsupported resume context, incompatible or unclassified binding | `repository_context_unsupported` (terminal) |

Confirmed source drift requires a persisted operational reference that
resolves outside the expected source under reservation. A changed snapshot
alone is not drift. Keep the existing `source_changed` rule for mismatched
request placement or generation, independent of stale repository proof.

Use the existing serialized Web rejection and audit rules. A stale proof or
operational error is not grounds for a terminal barrier. Exact receipt replay
does not touch bindings, open storage or acquire new authority. No MCP error
text, launcher failure semantics, queue settlement, or primary-session policy
changes.
