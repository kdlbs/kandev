---
status: active
system: platform
created: 2026-10-11
updated: 2026-12-06
owners:
  - kandev
---

# Durable restart reconciliation requirements

## Overview

Platform owns recovery of delivery state across backend and shared-runtime restarts.
This extends [durable agent delivery](durable-agent-delivery.md), particularly
REQ-PLATFORM-DURABLE-AGENT-DELIVERY-006 and its restore-only criteria .20 through .24.
Existing ownership, archived/Office/automation admission, journal durability, and native-state
availability restrictions remain effective. These additions define automatic repair while preserving durable owner proof.

## Requirements

### REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-001: Automatic repair of provable inconsistencies

**Intent:** A recoverable mismatch after restart must not require manual database editing.

**User story:** As a user, I want my existing sessions to recover after restart, so that
inconsistent delivery records do not strand their saved conversations.

#### Acceptance criteria

- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.1:** Backend restart or confirmed shared-runtime replacement shall automatically reconcile uniquely provable disagreements between retained journal records, SQL submissions, recovery blocks, and execution records. This includes an abandoned journal dispatch whose matching SQL submission is uncertain, a dead execution recorded as active, stale recovery presentation after verified restoration, and both stores still dispatching without recovery metadata or block identities after host loss. A matching idle replacement that already loaded the native conversation shall be reused after historical owner death is proven.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.2:** Repair shall preserve session, native conversation, workspace, retained output, payload identity, and historical uncertainty. It shall not resubmit an interrupted prompt, replay tools, invent a terminal outcome, release queued work, or require browser interaction.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.3:** Recovery shall validate every unresolved submission in the affected session before acknowledging uncertainty. One matching record shall not override conflicting or unverifiable evidence. Missing ownership, process-termination, native-state, or payload evidence shall leave that session inspectably blocked while unrelated eligible sessions recover.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.4:** Successful automatic restoration or explicit native Resume shall persist and publish a newer restored recovery snapshot with resolution of the matching delivery block. Desktop and phone shall show the ordinary available composer after recovery and reload, without an obsolete interruption banner. A distinct later instruction shall use normal admission; the old interrupted submission remains non-replayable.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.5:** Repeated reconciliation and crashes between journal and SQL writes shall converge from retained progress without duplicate restore, fabricated completion, or clearing independent recovery causes. Restored sessions shall not repeatedly consult retired runtime handles or rediscover resolved historical recovery as new uncertainty. A newer notice for an identical source may refresh an unallocated checkpoint; allocating a candidate pins its source. Later partial failure notices shall preserve the same submission's known stream binding; existing partial fences require authenticated owner and payload evidence before repair.

- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.6:** When authenticated
  evidence proves that an agent stopped in its retained remote workspace,
  restart reconciliation shall project its retained output before settling
  the stopped execution. If an open turn lacks a proven outcome, preserve
  its interruption and allow ordinary Resume when the existing admission
  checks pass. A formerly active session shall then show that it needs
  Resume. Settlement shall leave the agent stopped and preserve queued work.
  For a failed Remote Docker or plugin session without a delivery source,
  an exact authenticated stopped agentctl association can release the startup
  guard. A failed tokenless Remote Docker session can also release its guard
  when the executor proves that the exact recorded container exited during the
  outage. If the recorded plugin provider confirms settled suspension of the
  exact retained environment, recovery can mark its runtime stopped. This
  applies to sessions outside `STARTING` and `RUNNING` with no delivery source.
  These dispositions preserve the workspace and session state. A running or
  unknown agent, a missing agentctl instance inside a running container, and
  ambiguous provider evidence keep the guard.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.7:** When the startup recovery
  guard refuses manual Resume with a retryable result, Kandev shall report the
  temporary block. Kandev shall preserve the session and task state, open turns,
  recovery evidence, and pending queue.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.8:** When the retryable startup
  recovery guard defers an otherwise eligible `message_task` follow-up, Kandev
  shall add the message to the addressed session's queue. Kandev shall return
  `queued` after the insert succeeds. The existing queue policy controls when
  the message can start a turn.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.9:** A guarded plugin executor
  session shall show the outcome of the latest failed recovery attempt on
  desktop and phone. The message shall distinguish an unavailable recorded
  provider from other recovery failures. Operators shall see the blocked
  session and failing stage at the default log level. Later verified recovery
  shall admit new requests under the normal session checks.

### REQ-PLATFORM-RETAINED-AGENT-RECOVERY-001: Reuse an agent after stream loss

**Intent:** Preserve a running agent and its workspace when its updates stream
fails or a user resumes a session with a leftover agent.

**User story:** As a user, I want my retained agent and workspace to remain
available after a temporary stream failure, so that I can continue my saved
conversation without losing workspace tools.

#### Acceptance criteria

- **AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.1:** When a durable updates stream
  closes because of a transport error while its agent is still running, Kandev
  shall re-attach to the same agent and replay from the persisted cursor within
  bounded retries. A legacy stream shall report the drop because it cannot
  replay a completion that was emitted while disconnected.
- **AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.2:** A re-attach attempt shall not
  replace or cancel a live stream or another pending dial. A newer startup
  shall end a stale attempt. An exhausted re-attach shall report the drop
  against the prompt that was active when the stream closed.
- **AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.3:** When Resume reaches an
  agentctl instance that refuses configuration because an earlier agent is
  still running, Kandev shall stop only that agent process and keep workspace
  tools running. Kandev shall wait a bounded time for the agent to exit and
  retry configuration once. A cancelled launch shall report the cancellation.
  An agent that does not stop shall produce a specific error that tells the
  user to stop it and resume again.
- **AC-PLATFORM-RETAINED-AGENT-RECOVERY-001.4:** When a retained helper refuses
  built-in MCP preparation because it already holds a binding, Kandev shall
  adopt the binding only after the helper confirms an exact profile match. A
  different binding or any other failure shall keep the refusal.

### REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-002: Convergent interrupted-session recovery

**Intent:** All recovery entry paths apply the same honest disposition after hard
crash or graceful shutdown, without repeated incident-specific database repair.

**User story:** As a user, I want my saved conversation to become usable when its
owner is safely recoverable, even when recovery bookkeeping is inconsistent.

#### Acceptance criteria

- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.1:** Graceful shutdown during an active durable prompt shall preserve uncertainty when teardown releases the call without terminal proof. Deterministic provider rejection and retained terminal effects remain authoritative; request cancellation cannot prevent durable settlement.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.2:** Native recovery shall preserve differing historical journal labels and SQL uncertainty while acknowledging exact unproven history. It shall neither invent completion/cancellation nor redispatch the old instruction, including queue-origin instructions.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.3:** Restart, runtime replacement, ordinary resume launch, explicit Resume, and new prompt/queue admission shall consume one consistent recovery disposition. Complete authenticated inventory and source-owner proof are required; live or unknown independent ownership remains protected.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.4:** Missing stream associations, absent notices and stale already-restored earlier notices shall converge through guarded exact proof and atomic resolution. Repeated restart and interruption during recovery shall reuse retained progress and admit a distinct new instruction when all independent gates pass.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.5:** Every supported reachable cross-store state shall have a tested safe disposition at dispatch, terminal, acknowledgement, teardown, restoration and publication boundaries. Incomplete/conflicting evidence shall surface the actual cause and supported recovery action without fabricating certainty.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.6:** A delivery notice already marked recovered whose execution was later lost shall not strand the session. Explicit Resume on the current ready native execution shall restore that notice through the same authenticated retirement transaction, preserving its historical execution, submission, payload, and unknown outcome. A settled notice for that unresolved submission, foreign generation or stream, or missing retirement evidence shall keep recovery blocked. A separate, proven terminal incident follows criterion .9.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.7:** A foreground handoff without terminal evidence shall not establish successful durable completion. After restart, the submission shall remain eligible for reconciliation. A later terminal event shall settle only its original submission, including after a successor starts.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.8:** An older completion label without terminal proof shall not permanently block the saved conversation. After verified owner termination and native restoration, authenticated matching uncertainty shall permit recovery. Recovery shall preserve historical labels and payloads without asserting a successful outcome or repeating the instruction. Every unresolved record must pass validation. Live work, conflicting evidence, unavailable proof, and independent recovery restrictions shall remain protected.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.9:** A proven terminal incident shall not prevent automatic recovery of a later interrupted prompt in the same saved conversation. Obsolete recovery bookkeeping for that incident shall become historical without changing its outcome. Recovery shall validate every unresolved record and preserve independent restrictions. A terminal label alone, an active recovery candidate, or conflicting ownership shall not establish eligibility.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.10:** After automatic recovery or explicit native Resume of an eligible interrupted session, desktop and phone shall show the normal chat input and one informational chat message about the interruption. This includes ordinary interrupted restarts without an earlier terminal incident. Resume and Retry connection shall not appear as required steps for that recovered incident. Repeated restoration of the same incident and reload shall retain one message. A user can submit a distinct new instruction through normal admission. Recovery shall preserve an unsent draft and shall not resend the interrupted instruction.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.11:** The first startup after an upgrade shall recover existing restart-interrupted sessions through the same automatic path, including sessions already shown as failed. Recovery shall reuse the saved native conversation when the provider can resume it and ownership permits recovery. It shall not require a new interruption, a new instruction, task focus, or a manual recovery action. Obsolete bookkeeping shall not exclude an otherwise eligible session because it predates the upgrade.

### REQ-PLATFORM-DURABLE-RESTART-RECONCILIATION-003: ACP-first recovery over incomplete delivery records

**Intent:** Treat the provider's resumable native ACP session as the source of truth for user conversation continuity when Kandev's own delivery or process-identity records are incomplete, legacy, or inconsistent, while never resending interrupted prompts or taking over a confirmed-live owner.

**User story:** As a user, when my agent session still has a resumable ACP conversation after a crash or upgrade, I want Kandev to recover it automatically (or let me click Resume) instead of stranding my session or forcing me to discard my conversation context.

#### Acceptance criteria

- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.1:** A confirmed-live historical owner (local process `StateAlive`, active Windows Job Object with running processes, active in-process dispatcher or pending prompt, or confirmed-live remote owner) shall continue to block takeover and preserve attachment and Stop controls. A confirmed-exited or reused local process (`StateExited` / `StateReused`, including legacy pre-v0.106.0 Windows identities without a Job Object name) and incomplete or missing local delivery bookkeeping without a confirmed-live owner shall not strand a resumable native conversation. This amends the missing-process-evidence fail-closed restriction of AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.12 and AC-PLATFORM-DURABLE-AGENT-DELIVERY-008.2, the missing ownership or process-termination evidence restriction of AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.3, and the complete authenticated inventory requirement of AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-002.3 when no confirmed-live owner is present.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.2:** Startup reconciliation, boot delivery readiness, lazy resume, and new-prompt admission (`message_task` and composer) shall automatically recover an eligible non-archived, non-Office, non-automation session whose native ACP conversation loads into an idle replacement execution whenever no historical owner is confirmed alive. Settlement shall retire unsettled session journal submissions, mark stale non-terminal SQL submissions `interrupted_unknown`, resolve open `agent_delivery` recovery blocks, persist and publish a `restored` recovery snapshot, transition `FAILED` sessions to `WAITING_FOR_INPUT`, and emit one informational interruption notice without resending the interrupted prompt, inventing completion or cancellation, auto-releasing queued prompts, or clearing unrelated non-delivery blocks.
- **AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-003.3:** Explicit user `Resume` on an `agent_delivery` recovery block (including `uncertain`, `unknown_prompt_outcome`, `unresolved_durable_work`, and `recovery_identity_incomplete` states) shall attempt native ACP session load and clear broken or incomplete Kandev delivery records through the same no-resend, live-owner-protected settlement path whenever no confirmed-live owner is running. Desktop and phone shall keep `Resume` available on non-reconnecting `agent_delivery` blocks (preserving `Retry connection` and `Stop` where live/reconnecting, phone touch targets >= 44px, and a single chat scroll owner). Recovery shall fall back to `Continue from saved history` only when native ACP `session/load` itself fails (`native_state_missing`, `native_resume_unsupported`, `workspace_incompatible`).

## Technical design and delivery records

- [System design](../system-design/durable-restart-reconciliation.md).
- [Implementation package](../../../plans/journal-growth-restart-reconciliation/plan.md).
- [Proposed pruned-history recovery](pruned-delivery-recovery.md) defines an
  additional restoration contract when acknowledged events are absent from
  both stores. Current reconciliation does not establish that missing receipt.

- [Convergence design](../system-design/session-recovery-convergence.md).
- [Convergence implementation](../../../plans/session-recovery-convergence/plan.md).
- [Foreground handoff recovery fix package](../../../plans/foreground-handoff-durable-recovery/plan.md).
- [Automatic restart recovery repair](../../../plans/automatic-restart-session-recovery/plan.md).
- [ADR: ACP-first delivery recovery](../../../decisions/2026-12-02-acp-first-delivery-recovery.md).
- [ACP-first delivery recovery design](../system-design/acp-first-delivery-recovery.md).
- [ACP-first delivery recovery fix plan](../../../plans/acp-first-delivery-recovery/plan.md).
- [Restart recovery admission fix plan](../../../plans/restart-recovery-admission/plan.md).
- [Retained plugin executor resume](../../../plans/plugin-executor-recovery-5743/task-01-retained-plugin-checkout.md).
- [Plugin recovery diagnostics](../../../plans/plugin-executor-recovery-5743/task-03-plugin-recovery-diagnostics.md).
