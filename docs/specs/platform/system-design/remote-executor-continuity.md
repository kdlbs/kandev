---
status: current
system: platform
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-002
  - REQ-PLATFORM-REMOTE-CONTINUITY-003
  - REQ-PLATFORM-REMOTE-CONTINUITY-004
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
---

# Remote executor continuity design

## Purpose and boundaries

Platform coordinates [remote recovery](durable-agent-reattachment.md), [delivery](durable-agent-delivery.md) and [storage diagnostics](delivery-storage-diagnostics.md). Executor adapters select storage and prove ownership. The native harness controls its own credentials and process lifetime. No provider uptime or backup guarantee follows from journal support.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-PLATFORM-REMOTE-CONTINUITY-001` | Control flow |
| `REQ-PLATFORM-REMOTE-CONTINUITY-002` | Persistence |
| `REQ-PLATFORM-REMOTE-CONTINUITY-003` | Persistence |
| `REQ-PLATFORM-REMOTE-CONTINUITY-004` | Failure and recovery |
| `REQ-PLATFORM-REMOTE-CONTINUITY-005` | Data and contracts |
| `REQ-PLATFORM-REMOTE-CONTINUITY-006` | Components and responsibilities |

## Components and responsibilities

Keep the remote detach branch in `Manager.StopAgentWithReason` independent of standalone survival. On restart, inventory saved executions through `remote_recovery.go`. Use existing pending recovery guards and retry backoff. Verify provider resource, workspace owner, execution, session, incarnation, harness generation and stream with the authenticated control path before adoption. Keep run-owned sessions with their existing owner. Fence stale retries against explicit Stop, archive and replacement.

Controller startup is reconciliation only. Never invoke Start, native Resume or queue dispatch as a side effect of inventory or replay. Preserve independently authorized workflow execution. On task open, attach to the verified running stream without another prompt. For stopped sessions apply the existing open-time preference and queued-session guards. Explicit Resume keeps the ACP conversation and implicitly settles only eligible unknown submissions under [undelivered prompt recovery](../requirements/undelivered-prompt-recovery.md). Never resend an uncertain prompt or discard unresolved evidence.

A running match can reattach. A verified stopped match can settle retained output and offer the existing Resume on the same workspace. Keep Details read-only. Add no new retry or recovery commands. Unknown connectivity retains the guard. Only a confirmed missing Sprite can offer Start fresh in this flow because Resume cannot restore a destroyed filesystem. Warn that branch recreation cannot recover unpushed edits. Require explicit selection. Timeouts, authorization failures and unavailable journals never qualify. Disable automatic fresh provisioning in the missing-Sprite reconnect path when it would conceal a lost task environment. Keep the prior resource reference and history. Recheck ownership before a user-requested replacement.

## Data and contracts

Extend existing executor profile and task-session projections with an optional recovery summary. Preflight derives expected storage from the selected profile. Runtime evidence overrides estimates. Show unknown until verified. Include workspace lifetime (resource, persistent volume, ephemeral or unknown), output (journaled, limited, unavailable or unknown), effective budget minutes and cancellation support, connection (connected, disconnected, reconnecting, catching up or stopped), last committed sync time, history (verified through cursor, incomplete or unverified), turn disposition and safe action. Treat these as independent fields. Never infer output protection from disk capacity, process status or workspace presence.
Storage-health changes and committed message progress refresh the recovery summary. A dismissed storage failure has no effect on a healthy session. Reserve a generation in the database so a restarted controller advances it even if the system clock moves backward. Clients preserve the highest revision when a delayed page response arrives. Transport failures leave the same revision eligible for a later publication attempt.


Use the existing session read and WebSocket notification pattern with session identity, generation and monotonic revision. Ignore stale updates, reload the authorized snapshot after reconnect and clear prior session state on switch. Derive sync time from committed delivery receipts, never a heartbeat. Use unknown if unavailable. Reuse existing loss records and saved executor metadata for durable facts. No new event ledger. Older clients ignore additions and older servers leave capabilities unknown.

Keep budget minutes and cancellation support in runtime diagnostics. Omit the advanced policy and its controls from task creation, chat and recovery details. Show one actionable warning in chat when recovery needs attention. Use one details popover or mobile sheet for context. Preserve drafts and focus. Localize with i18next in every locale. Wrap SimpleStatusMessage text within the viewport, keep warnings legible, and announce state transitions once. Never expose a retry that resubmits a prompt of unknown outcome.

For REQ-PLATFORM-REMOTE-CONTINUITY-005, remove both under-selector estimates. Reuse the selected profile estimate, including limited and unknown states. Remove stale text on selection change. Keep a single scrolling form and safe-area actions. Use a sibling info button beside the selected executor with a hover and focus popover, explicit click and phone sheet. Support dismissal and focus return.

For AC-PLATFORM-REMOTE-CONTINUITY-005.8, remove the inline recoveryDescription from task creation option labels. Reuse ExecutorRecoveryEstimateInfo with the row's normalized estimate as a sibling of its selectable target. Keep interactive controls outside option semantics. Preserve command filtering and keyboard navigation. Opt in from task creation only. Keep the shared option hook's existing default for subtasks, automation, coordinators and quick chat. In desktop Combobox and TouchExecutorProfileSelector use the same filtered membership for each option and its help. Place help above the picker using existing overlay layers. Isolate pointer activation and Escape. Dismiss only the inner tooltip or nested phone sheet first. Preserve the outer drawer, search and focus. Apply md:self-center at the desktop footer call site only, leaving the short viewport caller untouched. Scope help to this picker, associate the accessible name with the profile and return focus on dismissal. A tap opens the existing phone sheet without selecting the profile. Leave disabled reasons and the selected trigger intact. Center only the supporting notice within the desktop footer row with responsive self-alignment. Retain the stacked layout and short viewport notice placement.

Compose the existing session facts from RemoteContinuitySummary inside ExecutorEnvironmentDisclosure for the active matching task and session. Keep sandbox status and its dot sourced from environment evidence, and save time from confirmed sync only. Preserve provider fields and reset confirmation outside read-only session facts. Open via the existing ExecutorSettingsButton hover card, keyboard and phone sheet. Clear facts on session switch, including while open. Suppress the healthy chat row only when a matching disclosure is reachable. Otherwise expose a compact Connected trigger above the composer with the same session facts. Never collapse actionable recovery, incomplete history or failed storage into a hover state. Keep consequential limitations visible before launch.

In projectRecoveryConnection, preserve explicit recovery and runtime evidence first. Project preparing for a CREATED session only with positive evidence of current preparation and no prior attachment, running row, saved stream or recovery evidence. A start claim may already exist before environment setup. Match the current start claim or active prepare_attempt against ownership and terminal evidence, excluding stale or completed markers. A parked session without an active launch must stay idle. Keep the separate STARTING attempt check. Reconcile tagged and untagged summaries against the same session and active preparation in the web view. On a confirmed first setup failure before delivery, do not infer uncertain history or a recovery Resume from stopped alone. Keep applicable setup actions and real recovery evidence. Distinguish a reserved execution ID from confirmed attachment. Check durable session evidence on reload. Never classify a failed lookup as proof of fresh launch. Extend the DTO, web union and summary parser together. In RemoteContinuitySummary defer to existing progress for preparing only, preserving explicit storage, history and launch errors. Refresh on attach or failure through existing revision ordering. No timeout, new retry or change to prompt admission. A resumed session with an existing stream must retain its interruption notice.

A workflow step can start a new agent after the shared environment is ready. Scope startup to the target session and launch attempt. Do not infer a previous attachment from the task, inherited environment, queued prompt or sibling session. For a confirmed fresh launch keep preparation semantics through agent startup even if a runtime row exists or the first delivery cursor is missing. Keep history unverified internally. A stopped snapshot alone does not authorize Resume during launch. Derive no recovery action for ordinary startup and refresh the summary at success or failure.

In ComposerStatusNotices and summarizeRecoveryView reconcile the current session’s launch progress with delayed recovery summaries. While a fresh launch is active, suppress both the generic unverified advice and its controls, including when a stale stopped summary arrives. Never offer a duplicate Resume during an in-flight start. Preserve explicit data loss, blocked storage, real recovery and terminal failures. Keep the original session’s evidence when switching tabs. Do not gate by environment readiness or a fixed delay.

## Control flow

1. On creation pass the existing delivery owner and stream identity to agentctl. Record expected retention on the exact new execution. Confirm negotiated delivery version and durable status before dispatch. Preserve legacy classification for pre-upgrade executions without a durable promise.
2. On recovery use the backend's contiguous committed receipt as the replay cursor. Retain the existing journal protocol, bounded replay pages and live handoff. Deduplicate by owner, stream and sequence. Acknowledge only committed contiguous data. If interrupted after projection but before acknowledgement, re-read the receipt and resume without dispatching again.
3. Reconcile through the observed high-water mark before declaring catch-up complete. Reject stale generations. A pruned interval enters existing loss recovery. Unknown legacy coverage stays unverified even if a terminal event arrived. A previously journaled or newly required stream cannot fall through to legacy acceptance on a missing route or changed storage response.

### Resume after Sprite process loss

A Sprite can retain its disk after every process exits. On explicit Resume, verify the recorded Sprite, workspace and required journal bindings before repairing the shared agentctl listener. Keep fresh setup separate. In the Sprites executor, probe inside the VM before waiting for health. Reuse a healthy controller. Only a successful remote inspection confirming both a refused loopback connection and absence of the controller process allows startup. A command timeout, unreadable process state, occupied port or ambiguous identity leaves recovery pending.

Serialize startup per Sprite across sessions. Recheck under the lock and start only the installed Kandev controller with its original loopback port, workspace and launch policy. Skip custom or unverifiable launches. Preserve logs, honor cancellation and bound the attempt by the existing launch deadline. Never rerun checkout or prepare scripts. Record the probe and startup outcome without command output or credentials.

After health succeeds, apply normal instance, agent liveness and journal admission checks independently for each session. Listener recovery alone grants no permission to replace a live helper, settle delivery or send a prompt. Preserve the existing recovery action on failure. Inventory and background status probes never initiate this repair.

### Interrupted turn with a live process

For explicit Resume, reconcile delivery first through the original stream and cursor. Treat journal ownership mismatch as unresolved until the exact task, session, execution, incarnation, generation and retained stream are independently matched. A provider process may outlive its turn. Require positive interrupted or terminal evidence, a drained prompt gate, no active agent work and an unchanged owner. Check and stop only the matching idle agent under the same admission guard that excludes new prompts. A client-side status check followed by an unconditional stop is unsafe. Wait for confirmed stop, then use existing owner-checked idle reclaim and resume the native conversation. Preserve workspace tools. Reattach active work instead. Block on unknown evidence, ownership change or timeout. Serialize retries and discard responses after Stop, archive or a newer generation.

### Remote recovery presentation

Keep one recovery flow across supported remote providers. Use existing retry and Resume services behind the same card. Bound automatic reattachment by the existing retry budget. Never auto-resume a stopped agent or send a queued prompt. Reuse an in-flight recovery on duplicate input. Show progress in existing status controls while checking, Resume only when admissible, and Details for cause, last sync, history integrity and next action. Preserve Stop in the existing task controls. Show Start fresh only for confirmed deletion with separate confirmation and an unpushed-file warning. Never claim files or history survived before verification. Use the chat notice on desktop and a wrapped action area above the phone composer with a scrollable Details sheet. Restore focus, draft and scroll position on dismissal.

### Remote resource evidence

Sample through the existing remote metrics path. Scope observations to execution and boot identity. Use finite cgroup limits when present, available memory trends, pressure stalls when readable and changes in OOM kill counters. A new counter alone cannot identify a victim. Missing telemetry stays unknown. Start with three consecutive constrained samples with corroborating stalls or reclaim activity, clear after three healthy samples, and test noisy and stale sequences. Do not classify transport loss alone as memory pressure. Slow only periodic Git reads with a bounded delay, retain explicit refresh and liveness traffic, and restore normal frequency after recovery. Keep the last timestamped sample through disconnect and clear it on owner change. Record bounded diagnostic reasons without identifiers in metric labels.

## Persistence

- Sprites and plugins currently share `agentctlInstanceRequest`. Select paths in their respective callers. For a new Sprite, prepare a private writable directory outside the checkout on the retained Sprite filesystem, under the helper's resolved home, scoped by validated DurableJournalOwnerID. Reopen the same delivery.bbolt on helper replacement. Fail closed on missing expected state. Never initialize over an existing owner.
- When explicit Resume needs a new helper on a retained Sprite, verify that the previous helper belongs to the same task and session and that its agent is stopped. Reclaim it through agentctl's idle admission check before opening the retained journal. A live or unverified owner blocks replacement.
- Separate an idle delivery stream from the operations carried over it. Idle reclaim can close the retained stream after the agent stops. Active stream requests and workspace processes block reclaim until they drain.
- A verified SSH or Kubernetes session can adopt an existing pre-marker journal at its canonical path. The helper validates the database and recorded session identity before writing the owner marker. A lost or foreign owner still fails closed.
- SSH keeps its task-relative journal. Kubernetes keeps `applyKubernetesDurableJournalPath` for managed PVC and existing claim, preserving split-v1 and legacy roots. Verify claim identity on pod replacement. Ephemeral storage stays limited. A PVC preserves files, never a running process by itself.
- Remote Docker creates a named daemon-local journal volume for each newly provisioned container. A sibling that attaches to the same verified container records that volume and its own session directory. Verify the retained mount before restart and confirm container absence before a replacement. A stable container name prevents separate replacements from sharing a writable volume. Existing container-local journals stay with their original container. See the [remote journal ownership decision](../../../decisions/2026-12-15-remote-journal-ownership.md).
- For plugins, use an optional versioned resource capability for a retained private root and resource identity. Validate the returned scope through the existing plugin control boundary. Omission keeps legacy behavior. No implicit upgrade, filesystem probing outside the resource or assumption of provider support.
- Keep established storage on disconnect, stop, failed recovery and controller restart. Use existing terminal cleanup and journal retirement barriers after verified ownership and final settlement. Roll back only resources created by a failed new launch. Downgrade requires draining new durable owners before running a controller that cannot read their retention metadata.

## Failure and recovery

Follow [detached MCP wait](../requirements/detached-mcp-call-wait.md), especially 004.5, 004.7 and 004.11. The default is 15 minutes. A stable 30-second attachment resets the clock. Brief flaps cannot extend it. Only durable dispatch registers an in-flight turn. Preserve the existing single decision under the tracker mutex, terminal ordering, cancellation failure handling and no resend of uncertain calls. Budget expiry never authorizes workspace destruction. Legacy sessions can exhaust tool waits while their turn continues.

Storage full, inaccessible, corrupt or missing must surface the existing storage or loss diagnosis. Block unsafe admission and preserve the original journal. Retry transient provider failures through the existing manager. Do not retry destructive operations or start another agent on ambiguity.

## Security

Resolve roots within provider-owned storage. Reject traversal, symlink escape, foreign claims, stale labels and identity collisions. Enforce existing workspace authorization on every read and action. Never forward provider credentials to browser diagnostics. Isolate synthetic outage fixtures from real tasks.

## Observability

Record provider type, capability, transition, retry reason and gap classification in bounded structured diagnostics. Keep identifiers out of metric labels. Exclude message bodies, tokens and filesystem paths. Correlate test-only receipts, process identity, file hashes and dispatch count in private evidence.

## Release compatibility

Use the saved per-owner binding as the rollout boundary. No runtime switch changes an existing owner. Disabling replay mid-turn could abandon acknowledged state. Limit initial deployment to disposable owners, halt new launches on a regression and keep the compatible controller available until all affected owners settle. Verify the old controller can handle remaining records before downgrade.

## Related decisions

- [Remote journal ownership](../../../decisions/2026-12-15-remote-journal-ownership.md)

- [Delivery loss recovery](../../../decisions/2026-10-11-honest-delivery-loss-recovery.md)
- [Delivery retirement](../../../decisions/2026-10-05-backend-delivery-retirement-checkpoints.md)
- [Kubernetes storage](../../../decisions/2026-11-30-kubernetes-split-pvc-storage.md)

## Returning to a shared remote workspace

### Retained ownership and historical delivery (AC-PLATFORM-REMOTE-CONTINUITY-006.3 and AC-PLATFORM-REMOTE-CONTINUITY-006.4)

Use the exact session and execution pair in HasPendingRemoteRecovery. Under the existing lifecycle and queue admission locks in reclaimIdleSessionAdmitted, exclude pending owners before probing or committing cleanup. Revalidate at the conditional write. CleanupStaleExecutionBySessionIDIfCurrent can return nil for an untracked execution. Require positive cleanup or independent proof of absence before repairing liveness, settling background work or logging release. Keep terminal, local, explicit Stop and provider-confirmed absence paths distinct. For previously misclassified stopped rows, allow guarded inspection of the original retained owner with intact bindings. Require positive proof of a live match and exclude explicit stops, terminal decisions and successor claims. Never infer eligibility from a resume token. If provenance is ambiguous keep the guard.

In remoteRecoveryDeliveryStatus keep RecoverySourcePresent and its revision as identity evidence. Carry the explicit phase through RemoteRecoverySnapshot and compare it on revalidation. A false RecoverableDeliveryPending alone does not establish settlement. After authenticated agent-session inspection in remote_recovery_stopped.go, distinguish two questions in validateRemoteRecoveryDeliveryEvidence.

1. Does this exact live owner match the pinned workspace, execution, native conversation, stream, incarnation and harness generation? Always require the existing checks. Reject mismatches even for historical work.
2. Must the remote submission still be listed? Require the existing match for unresolved work. For a missing entry only, allow the live reattach path to proceed to ordinary replay if the exact settled record matches a durable terminal submission, with no outstanding turn, conflict, unresolved delivery block or newer uncertain work. Read authoritative submission and cursor evidence under existing repository serialization. Preserve the historical record and revision. A null payload-retirement timestamp alone neither proves nor refutes completed work. Never synthesize a receipt, advance a cursor or apply this exception to stopped-owner replacement.

For an older interrupted_unknown submission use the same read-only predicate in the live recovery candidate filter and final owner verification. Stopped settlement and other recovery paths retain the single-resume rule. Preserve the existing single explicit resume case. Also accept exactly two resolved agent_delivery records for the same session, incarnation, generation, submission and matching nonempty pinned stream. Require an unknown_prompt_outcome resolved by durable_delivery_reconnected followed by unresolved_durable_work resolved by resume. Require submission creation at or before the first block, each creation at or before its resolution, first resolution before second creation and final resolution before the settled submission. Compare actual timestamps independent of query order. Reject any other combination, open block, ambiguous ordering or conflicting evidence. Apply this test to every older interruption. Preserve the original outcome and all records.

Require contiguous projected coverage through authenticated high-water before enabling send. Use existing recovery for a gap or storage failure. Re-read owner and delivery revision before publishing attachment. If evidence changes, discard stale results and reconcile the latest owner under guard. Retain Stop and retry after repeated failures. An old controller losing contact, a local stopped row or the UI timeout cannot release ownership. No live database repair, metadata deletion, provider-specific model check or schema migration is required.

### Foreground Sprite acquisition (AC-PLATFORM-REMOTE-CONTINUITY-006.5)

Route authorized conversation activation and explicit recheck through the existing session recovery service and manager. Keep status reads, hover, background inventory and passive subscribers side-effect free. Respect the [session opening decision](../../../decisions/2026-09-18-session-open-resumes-conversation.md), capacity, workspace access, queue destination and auto-start preference before initiating compute. Resolve provider account, saved Sprite name, backend and task environment generation before any wake. Use the existing Sprites command transport for a bounded, harmless command on a confirmed cold resource. Reuse running or warm controller inspection directly. No shell setup, workspace creation, install, new prompt or provider fallback. An unknown provider state stays unknown. Follow existing explicit controller repair rules only after verified absence.

Coalesce concurrent wake requests by provider binding, environment generation and Sprite. The manager owns one cancellable operation bounded by the existing launch deadline, independent of the short inventory probe. A cancelled caller stops waiting. Cancel when the last eligible waiter leaves or the resource changes. Recheck identity after wake and signal the pending manager attempt immediately. Join an existing per-session check, then re-probe once if it observed the pre-wake state. Give each sibling its own authenticated attach and replay. Serialize with explicit Stop and ignore results for retired owners. Test two waiters, cancelling the first during wake, then cancelling all and replacing the environment. Leave other providers on their native transports.

### Reporting and interaction (AC-PLATFORM-REMOTE-CONTINUITY-005.9 through AC-PLATFORM-REMOTE-CONTINUITY-005.11 and AC-PLATFORM-REMOTE-CONTINUITY-006.6)

Extend RecoverySummaryDTO and the web summary parser with optional stage, sanitized reason, last progress time and recheck eligibility. Keep connection, turn, history, send_blocked and safe_action independent. Project pending ownership ahead of a stale stopped row in buildRecoverySummary. Publish through task_session.recovery_summary_changed on meaningful transitions and refresh the authorized snapshot after socket reconnect. Use existing generation and revision ordering. Old clients retain conservative send and action fields. Missing fields on old servers confer no new action. Scope refusal handling by task, session and attempt. A guard refusal requests fresh status without setting a terminal launch error.

| Evidence | Selected composer | Safe interaction |
| --- | --- | --- |
| Waking, attaching or replaying | No routine notice. Status control offers Details | Edit draft, no dispatch |
| No progress for 15 seconds | Explain the wait in the status control | Keep Details available |
| No progress for 60 seconds or definitive obstruction | Replace spinner with cause and next step | Check again only for a safe check, otherwise show the prerequisite |
| Verified stopped and resumable | One recovery action | Resume through existing admission |
| Verified ready | Remove recovery controls | Restore ordinary permissions, no auto-send |

In classifyRemoteRecoveryReason use recovery_blocked for otherwise unclassified proof or registration failures. Reserve missing_submission for explicit missing prompt evidence. Preserve specific transport and identity errors. Route a guard refusal to the current session summary. Keep genuine launch errors visible.

In TaskPageRecoveryFeedback remove the routine wake row. Show a spinner in the existing cloud slot during wake and use the affected session indicator for verification. Expose the step and Details by keyboard and touch, with polite announcements and no focus change. Use the picker on phones. In RemoteContinuitySummary show one actionable notice for a blocker or stall. For missing_submission use a neutral surface, amber icon, short heading and guidance to review before resending. Review session opens existing Details. Wrap actions on phones. Keep cached Changes visibly marked with a compact stale indicator and accessible explanation until refreshed. Localize all copy. Clear temporary status after verified attachment.

These thresholds govern presentation only. Measure from foreground activation or genuine progress such as wake completion or cursor movement. Repeated polls, identical revisions, tab switches and failed retries do not restart the clock. Carry elapsed evidence across reload. Use the existing authorized retry path for Check again with an explicit inspect-only intent. Older servers must never interpret it as Resume, so expose it only with positive support. Coalesce clicks, retain background reconciliation and Stop. Details remains read-only. Distinguish cold, provider unavailable, controller unreachable, owner mismatch, missing submission and replay gap. Log stage changes, elapsed time and bounded outcomes once per transition. Omit raw provider errors, paths, prompts and credentials. Pause automatic session.git.commits and session.cumulative_diff reads only for affected sessions, serve marked cached data and refresh once on recovery. Preserve explicit inspection and unrelated errors.

Follow [active session recovery ownership](../../../decisions/2026-09-20-active-session-recovery-owner.md). In summarizeRecoveryView and ComposerStatusNotices derive one presentation shared with RemoteContinuitySummary. Suppress only correlated guard duplicates in EnsureSessionError and the generic recovery card. Keep genuine startup failures, active quota prerequisites and history gaps visible. The transient region includes a draft-only editor using existing session storage. Guard Enter, send, shortcuts, queued dispatch and continuation controls at admission as well as in the UI. Never claim a draft is saved until persisted. Preserve prior error details in the transcript. Clear stale state on verified recovery and ignore replies for another selection.

Keep the cloud tied to workspace evidence, explicitly label the selected session in ExecutorEnvironmentDisclosure and mark affected entries in desktop tabs and the phone switcher with accessible status. Use one polite status region per selected session. Reuse RecoveryDetailsControl for keyboard popover and touch drawer with focus return. Use an inset bottom drawer with fixed title, one scroll body, dynamic viewport limit and safe-area clearance. Preserve transcript position and draft through dismissal and resize. Keep 28px desktop controls, at least 44px phone or coarse targets, wrapping labels and localized copy in all locales.

## Docker recovery corrections

For AC-PLATFORM-REMOTE-CONTINUITY-003.3, classify internal replacement reasons in
`recovery_stop.go` and share named constants with orchestration. Preserve both
Docker runtimes for account fallback, transient retry, readiness recovery and
rejected grants. Cancelled startup follows `attachedExistingCompute`, like
bootstrap rollback. Keep explicit cleanup destructive. Preserve runtime tracking
when process stop is unconfirmed. Replacement launch-failure settlement reuses
the worker's session-specific cancel-guard ownership; it must not reacquire that
same lock or borrow ownership from another session. In `prepareRemoteDockerReconnectJournal`, verify
the volume and owner before checking the canonical session journal path through
the Docker API. Existing paths request reopen, absent paths request initialization;
inspection errors block. Local Docker uses the same path check when inferring initialization, preserving explicit reopen decisions. Agentctl still validates journal ownership and contents.

For AC-PLATFORM-REMOTE-CONTINUITY-001.1 and 001.2, Remote Docker implements the
existing `deliveryInstanceReconnector` contract using the authenticated attachment
portion of restart recovery. Stage the connection without publishing it; retain
`RemoteInstanceRefresh` commit/abort semantics under manager lifecycle ownership.
Stop, cancellation and another published connection win over late attachment.
Abort closes only staged resources. Reuse the SSH recovery budget in
`deliveryBudget` for disconnected Remote Docker peers. Never create compute,
start an agent or resend the prompt in this path. Preserve legacy delivery
semantics and require durable evidence for journaled streams.

The [Docker recovery fix package](../../../plans/docker-recovery-fixes/plan.md)
records regressions and race verification for these corrections.
