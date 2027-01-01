---
status: active
system: platform
created: 2026-12-15
owners:
  - kandev
---

# Remote executor continuity

## Overview

Platform owns the shared recovery outcome across remote executors. Each provider owns its storage lifecycle. This contract extends [durable delivery](durable-agent-delivery.md) and [restart reconciliation](durable-restart-reconciliation.md) to the decision a user makes before leaving a remote task unattended.

## Terminology

- **Workspace lifetime** describes which events can remove working files, including unpushed edits.
- **Confirmed sync** means that the controller has persisted a contiguous range of output for this session.
- **Limited recovery** means some output may remain available while the worker lives, with no guarantee of replay after interruption.

## Requirements

### REQ-PLATFORM-REMOTE-CONTINUITY-001: Recover output across repeated disconnects

**Intent:** A completed turn can still have missing messages. Users need an accurate record before continuing.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-001.1:** On a journaled remote turn interrupted during catch-up, Kandev shall automatically reconnect to the verified session and present every retained event once in order after reload, without resending the prompt.
- **AC-PLATFORM-REMOTE-CONTINUITY-001.2:** On an unverifiable interval, Kandev shall distinguish missing history from unknown coverage, preserve existing evidence and prevent a completion signal alone from establishing complete history. A mismatched or unreachable owner shall never authorize replacement or cleanup.

### REQ-PLATFORM-REMOTE-CONTINUITY-002: Retain Sprites output

**Intent:** A user returning to the same Sprite needs both working files and conversation history.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-002.1:** New supported Sprites sessions shall retain unacknowledged output across controller restart and helper replacement on the same Sprite. Modified and untracked files shall remain intact.
- **AC-PLATFORM-REMOTE-CONTINUITY-002.2:** When expected storage cannot be opened, Kandev shall block new prompts with a recovery explanation. A missing Sprite shall never appear to be a recovered workspace. Existing sessions with limited recovery shall retain their original identity and history.
- **AC-PLATFORM-REMOTE-CONTINUITY-002.3:** If the original Sprite retains the session files and required history but its controller process is gone, explicit Resume shall restore access to the same conversation without manual shell commands, workspace preparation or prompt resubmission. If process ownership or absence cannot be verified, recovery shall stay blocked and preserve the workspace.
- **AC-PLATFORM-REMOTE-CONTINUITY-002.4:** When a verified interrupted turn leaves an idle agent holding the saved session, explicit Resume shall recover the same conversation without manual process management. Active, foreign or uncertain owners shall remain protected even during simultaneous retries.

### REQ-PLATFORM-REMOTE-CONTINUITY-003: Preserve provider storage boundaries

**Intent:** Users need to know which data survives replacement of remote compute.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-003.1:** SSH task directories, Kubernetes managed or existing persistent claims and retained remote Docker storage shall preserve journal ownership across supported helper or compute replacement. A wrong or absent volume shall never be adopted as the original.
- **AC-PLATFORM-REMOTE-CONTINUITY-003.2:** Ephemeral Kubernetes storage and plugins without proven retention shall report limited recovery. A capable plugin shall retain output only for the declared resource lifetime and reject a foreign owner.

- **AC-PLATFORM-REMOTE-CONTINUITY-003.3:** Internal agent replacement for account fallback, transient retry, prompt readiness recovery or rejected authentication shall preserve the established Local Docker or Remote Docker container and uncommitted workspace files. A successor in the same session shall reopen its retained journal and use its own credentials. Cancellation or bootstrap rollback shall remove only compute allocated by that attempt, preserving attached compute. Explicit reset, archive and deletion retain their cleanup policy. Unverified storage or ownership shall block recovery without replacement or deletion.

### REQ-PLATFORM-REMOTE-CONTINUITY-004: Apply the offline budget consistently

**Intent:** Users need to know whether a turn may run unattended and when it will pause.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-004.1:** All journaled remote turns shall follow the existing [offline budget](detached-mcp-call-wait.md) rules, including stable reattachment, single cancellation of the correct turn, cancellation failure and visible terminal outcome.
- **AC-PLATFORM-REMOTE-CONTINUITY-004.2:** For sessions without durable dispatch tracking, Kandev shall report the lack of automatic cancellation in diagnostics and continue to enforce the supported tool wait limit. Calls of unknown outcome shall never be resent automatically.

### REQ-PLATFORM-REMOTE-CONTINUITY-005: Show recovery guarantees and limits

**Intent:** A user should be able to decide whether to disconnect and whether it is safe to continue.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-005.1:** Before launch and in an active task on desktop and phone, users shall see how long files are retained and whether missed messages can be recovered, including limitations and unknowns. Explain recovery in plain language without exposing offline duration or policy controls.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.2:** After disconnect and reload, users shall see connection progress, last confirmed sync or unknown, independent history integrity and turn outcome, and a safe next action. Notices shall remain readable and operable without clipping on phones and at zoom.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.3:** On desktop and phone, temporary disconnections shall retry automatically within a bounded interval. A verified live session shall reattach without another prompt. When intervention is safe and necessary, a single Resume action shall reconcile delivery before restoring the conversation. Details shall explain blocked cases and the last confirmed state. Reload, repeated clicks and late responses shall not duplicate work or lose drafts.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.4:** Sustained, measured memory pressure shall warn the user and reduce optional background Git polling until recovery. Missing signals or an isolated high percentage shall not imply an out-of-memory kill. Disconnected views shall mark prior samples as stale. User actions and recovery checks shall remain available.

- **AC-PLATFORM-REMOTE-CONTINUITY-005.5:** On desktop and phone, users shall be able to inspect sandbox readiness and the active session’s connection, last save, file lifetime and recovery together from the task cloud. Healthy chat shall omit the extra status row. Where the cloud is absent, a compact Connected control above the input shall expose session facts. Interruptions and required recovery actions shall remain visible in chat even when the sandbox is ready.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.6:** Selecting a remote profile shall provide both estimates through an info button next to the selected executor before launch without adding rows under the executor selector or placing copy beside the launch buttons. Switching profiles shall immediately replace or clear both without displacing workflow controls or losing the draft.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.7:** During first preparation, including after reload, users shall see progress without a lost connection warning. When advancing a workflow starts a new session on a prepared environment, show agent startup progress without an unchecked-history warning, Details notice or Resume action for that fresh launch. This holds through tab changes and reload. Setup and agent launch failures shall surface as failures. A real interruption after attachment, including during resume, shall retain its recovery notice and safe controls on desktop and phone.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.8:** In the task creation picker, each profile with a recovery estimate shall offer both facts through an adjacent info icon on hover, keyboard focus or tap. Opening and dismissing details shall preserve search, selection, draft and menu state. Filtering out a profile shall also remove its help affordance. Other profile pickers shall retain their existing information. Keep routine estimates out of the row text and availability restrictions visible. Profiles without estimates shall have no empty control. In the desktop action row, center the existing workspace hint vertically with Cancel and the launch action. Preserve wrapping and compact phone actions.

- **AC-PLATFORM-REMOTE-CONTINUITY-005.9:** On desktop and phone, when one session is recovering on a ready workspace, the cloud shall describe the workspace and label session facts separately. The affected tab or session picker entry shall indicate progress or attention by name and icon. Routine focus shall show saved history immediately when available and keep tabs and composer stationary. Show workspace wake progress in the existing cloud control and session checks in the affected tab or picker. Reserve a single composer notice for stalled or actionable recovery. The same condition shall never also appear as a task launch failure or competing retry. Healthy siblings shall remain usable through switches, late replies and reload.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.10:** While checking or catching up, users shall be able to read history and edit their own draft. Preserve draft text and retained attachment references across tab changes, reconnection and reload under existing draft rules. Block submission, shortcuts and implicit dispatch until safe. A successful check shall remove the notice without sending the draft. An earlier quota failure shall remain inspectable in history. Current quota, storage, history loss and independent task failures shall retain their causes and permitted actions.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.11:** During active recovery, make the current step and Details accessible from the status control. A short successful check shall produce no warning or extra header row. By 15 seconds without progress explain the delay, and by 60 seconds or a definitive blocker show a specific next step instead of indefinite progress. Only offer Check again for a repeatable check and Resume for an eligible stopped session. Announce transitions once, preserve keyboard focus and support touch, zoom and localized wrapping. Verified recovery shall clear stale attention even after the time limit. Only report an unverified prompt when there is specific evidence for that condition. Offer Review session as the primary action for an unverified prompt and Check again only when safe.
- **AC-PLATFORM-REMOTE-CONTINUITY-005.12:** On desktop and phone, when recovery has a definitive blocker or stall and the user tries to send a nonempty draft by keyboard or the send control, Kandev shall state that the message was not sent and give the current recovery cause, consistent with any visible recovery notice. The attempt shall dispatch nothing and preserve the draft and attachments. Attempts during routine checking or catching up shall stay silent.

### REQ-PLATFORM-REMOTE-CONTINUITY-006: Prove recovery after host shutdown

**Intent:** A user returning after a prolonged outage needs to distinguish continuing work, stopped work and unavailable infrastructure.

#### Acceptance criteria

- **AC-PLATFORM-REMOTE-CONTINUITY-006.1:** After graceful shutdown or abrupt loss of the controller, restarting with the same data shall recover the original eligible execution or its verified terminal result, without duplicating work, discarding workspace edits or reviving an explicitly stopped agent. Restart reconciliation alone shall never launch or resume a stopped agent or dispatch queued messages. Opening a task shall reconnect seamlessly to a verified live agent and respect [open-time preferences](../../tasks/requirements/prevent-agent-autostart-on-open.md) and [queue ownership](../../tasks/requirements/queued-session-ownership.md) for all other cases.
- **AC-PLATFORM-REMOTE-CONTINUITY-006.2:** After a long outage, temporary provider failure or process replacement, Kandev shall reconcile retained history and files separately from process liveness, isolate concurrent sessions and preserve unresolved ownership until verified.

- **AC-PLATFORM-REMOTE-CONTINUITY-006.3:** While a retained remote execution is being verified, idle cleanup shall preserve its ownership, pending work and Stop capability, including across restart. A missing local handle or repeated timeouts shall never establish that the agent stopped. Replacement, archive and Stop shall win over late results.
- **AC-PLATFORM-REMOTE-CONTINUITY-006.4:** When a verified live owner no longer lists an already settled prompt, Kandev shall reattach the same conversation if durable completion and continuous history are independently confirmed. A prior automatic reconnection followed by one verified explicit resume of the same interruption shall not require intervention again. Pending, inconsistent or uncertain work shall remain protected. Concurrent sessions shall recover independently without manual data edits, repeated prompts or duplicate agents.
- **AC-PLATFORM-REMOTE-CONTINUITY-006.5:** Opening an eligible retained conversation on a cold Sprite shall promptly initiate one shared wake attempt and verify each selected session separately, without waiting for the periodic sweep. Preserve authorization, auto-start restrictions and queue ownership. Background inventory, passive inspection and unauthorized access shall never wake a cold Sprite. A cancelled viewer shall not interrupt another eligible viewer's recovery.
- **AC-PLATFORM-REMOTE-CONTINUITY-006.6:** While a session is unavailable, automatic Git reads requiring its live connection shall pause without hiding saved changes or affecting healthy sessions. Resume them after attachment. Diagnostics shall distinguish provider state, controller access, ownership and delivery verification without exposing private data or flooding logs on repeated checks.

## Out of scope

Guarantees after provider deletion or loss of both stores, perpetual compute, offline credential renewal, new backup services, and changes to explicit archive, reset or deletion policy.
