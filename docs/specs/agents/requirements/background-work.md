---
status: active
system: agents
created: 2026-09-27
owners:
  - kandev
---

# Agent Background Work

## Purpose and ownership

Agents owns workload identity and provider capabilities. Storage, runtime and UI
share one model for Codex, ACP and future native Claude support. ACP exposes
only verified facts and operations.

Retired Codex draft IDs: REQ-AGENTS-CODEX-BG-001, REQ-AGENTS-CODEX-BG-002,
REQ-AGENTS-CODEX-BG-003. Related contracts below remain authoritative.

## Terms

- **Workload:** session-owned shell, subagent or monitor, distinct from a task,
  workflow step or independent session.
- **Run:** one workload execution. A child can run repeatedly.
- **Capability:** verified provider data or operation for this workload, state and permissions.
- **Unknown:** unverified liveness. Counts as neither live nor successful.

## Requirements

### REQ-AGENTS-BACKGROUND-WORK-001: Shared capabilities and compatibility

**Intent:** Make provider differences explicit without separate product surfaces.

- **AC-AGENTS-BACKGROUND-WORK-001.1:** When supported workloads are reported by different adapters, the system shall show the same kinds, lifecycle meanings, and action semantics without requiring users to select a protocol-specific viewer.
- **AC-AGENTS-BACKGROUND-WORK-001.2:** When a provider cannot supply an operation, output stream, hierarchy, reasoning summary, or usage attribution, the system shall indicate its unavailability and shall not fabricate data or attempt an alternative process-control mechanism, except for [verified commands after Stop](wakeup-hold.md).
- **AC-AGENTS-BACKGROUND-WORK-001.3:** When a peer omits or disables the launch contract, existing chat, inline subagent history, background accounting, and admission behavior shall continue; new controls shall not execute.
- **AC-AGENTS-BACKGROUND-WORK-001.4:** When Codex native support is enabled, its supported capabilities shall be established against the selected protocol version; enabling this feature shall not enable unrelated provider experiments or override an explicit operator restriction.
- **AC-AGENTS-BACKGROUND-WORK-001.5:** All shipped profiles shall provide background inspection in managed sessions. The [Platform retirement contract](../../platform/requirements/background-work-graduation.md) governs legacy settings.

### REQ-AGENTS-BACKGROUND-WORK-002: Identity and reliable lifecycle

**Intent:** Observe independent work across turns and reconnects without confusing ownership.

- **AC-AGENTS-BACKGROUND-WORK-002.1:** When a root turn finishes while a child or command continues, that workload shall remain visible under its original session and origin turn without producing another root completion or creating a Kandev task/session. Late child output and status updates shall neither open a root turn nor make a settled session busy, including after reload.
- **AC-AGENTS-BACKGROUND-WORK-002.2:** Duplicate, delayed or reordered observations shall represent each workload and run once and never affect a successor or another session.
- **AC-AGENTS-BACKGROUND-WORK-002.3:** When a browser reconnects or the backend/runtime restarts, retained history shall remain inspectable; unverified live work shall become unknown until the provider establishes current state. Failed or incomplete discovery shall not imply completion.
- **AC-AGENTS-BACKGROUND-WORK-002.4:** Show provider-supplied parentage. Leave missing or ambiguous parents unresolved.
- **AC-AGENTS-BACKGROUND-WORK-002.5:** Count each child run once across source calls. Keep completed runs discoverable after all activity ends.
- **AC-AGENTS-BACKGROUND-WORK-002.6:** After successful Codex ACP resume, a confirmed shell exit shall clear active status and preserve one history entry with outcome, exit code, output and owner across reloads. Silence, omission or incomplete resume cannot prove exit.

### REQ-AGENTS-BACKGROUND-WORK-003: Scoped workload controls

**Intent:** Control a specific workload without disturbing unrelated work.

- **AC-AGENTS-BACKGROUND-WORK-003.1:** When an authorized user stops a command or interrupts a child with an advertised capability, only the selected workload/run shall be targeted; the root conversation and sibling workloads shall remain unaffected.
- **AC-AGENTS-BACKGROUND-WORK-003.2:** When a workload advertises input support, users shall be able to submit input and, separately when supported, close stdin. Unsupported input controls shall not be actionable.
- **AC-AGENTS-BACKGROUND-WORK-003.3:** When a control is stale, unauthorized, unsupported, or targets disconnected work, the system shall reject it before dispatch. A lost response shall be shown as uncertain and shall not cause automatic input replay or imply termination.
- **AC-AGENTS-BACKGROUND-WORK-003.4:** When a child requests approval or clarification, the existing permission/question flow shall identify that child and preserve cancellation and resolution ownership. Resolving a child request shall not resolve a sibling request.

### REQ-AGENTS-BACKGROUND-WORK-004: Output, history, and usage

**Intent:** Inspect available evidence without confusing logs with an interactive terminal or costs with estimates.

- **AC-AGENTS-BACKGROUND-WORK-004.1:** When output is available, users shall see retained command output or child transcript content and any newly supported streamed output, with explicit unavailable, gap, and truncation states. Reconnect shall not duplicate already displayed content.
- **AC-AGENTS-BACKGROUND-WORK-004.2:** When inspecting command output, users shall have ANSI-color-safe text rendering, search within retained output, pause/resume auto-scroll, and local clear. Clear shall not stop the process or delete durable conversation history.
- **AC-AGENTS-BACKGROUND-WORK-004.3:** When child summaries, tool activity, or reasoning summaries are exposed by the provider, the shared viewer shall reuse their normalized transcript representation; unavailable private reasoning shall not be inferred or promised.
- **AC-AGENTS-BACKGROUND-WORK-004.4:** When usage can be attributed to a child, the viewer shall use the existing accounting source, distinguish reported/estimated/unavailable values, and avoid adding the same measurement to parent and child totals twice.
- **AC-AGENTS-BACKGROUND-WORK-004.5:** After Clear, new retained output shall appear, even if the window rolls or auto-scroll is off. Clear affects only earlier output in that view, session, workload and run.
- **AC-AGENTS-BACKGROUND-WORK-004.6:** While auto-scroll is off, new output or truncation shall not move visible text. Output shall append up to a limit; the view shall say when newer output is hidden. Resume shall show the latest output.

### REQ-AGENTS-BACKGROUND-WORK-005: Desktop and phone experience

**Intent:** Make background work easy to inspect while keeping chat available.

- **AC-AGENTS-BACKGROUND-WORK-005.1:** Above the input, count running jobs in the unanimated [combined chip](subagent-navigation.md). Keep the chip mounted to toggle a Background activity popover on desktop or inset bottom drawer on phone/coarse pointers, with View all, Close on touch drawers, and one row per running job (spinner, compact name, elapsed time, accessible kind/count, visible Monitor).
- **AC-AGENTS-BACKGROUND-WORK-005.2:** Background updates shall preserve typing, drafts, and existing send, queue, steering, and root-cancel rules. Explicit same-turn input follows the [Platform steering contract](../../platform/requirements/explicit-turn-steering.md).
- **AC-AGENTS-BACKGROUND-WORK-005.3:** Desktop jobs open or activate central tabs with concise distinguishing titles, reachable close and overflow selection. Cap tabs at 180 CSS px at standard text size. Closing preserves the job. View all opens a separate overview. Phone details use full height with Back, visible actions and keyboard and safe-area clearance.
- **AC-AGENTS-BACKGROUND-WORK-005.4:** Loading, empty, disconnected, unsupported, and failed states shall be identifiable without color. Phone and coarse-pointer actions shall have 44px minimum hit areas. Each view shall have one vertical scroll owner and return focus on dismissal.
- **AC-AGENTS-BACKGROUND-WORK-005.5:** Labels, feedback, counts, and accessible names shall use all supported locales with correct pluralization.
- **AC-AGENTS-BACKGROUND-WORK-005.6:** Active shall list running and waiting jobs. History shall list terminal and unknown jobs. Counts shall precede search, which filters the selected tab. Unknown jobs shall disclose unavailable activity.
- **AC-AGENTS-BACKGROUND-WORK-005.7:** Truncate list titles while preserving actions and status. Wrap full detail text including unbroken tokens. Keep desktop status and output controls together where they fit. Prevent horizontal overflow.
- **AC-AGENTS-BACKGROUND-WORK-005.8:** Start closed per session. Updates preserve open state, draft, search, selection and inspection. Chip toggle, Escape, outside dismissal or drawer Close hides the summary without stopping work. At zero dismiss it and return displaced focus to the composer.
- **AC-AGENTS-BACKGROUND-WORK-005.9:** In managed sessions, the desktop panel menu and phone Views menu shall open the overview independently of the chip. After loading, select Active if running or waiting work exists and History otherwise.
- **AC-AGENTS-BACKGROUND-WORK-005.10:** The desktop overview shall use its dock tab for the title. The entire job row shall open detail by pointer, touch, or keyboard and disclose empty or unavailable output.
- **AC-AGENTS-BACKGROUND-WORK-005.11:** Shell details shall offer verbatim command copy. Desktop shall start with a one-line command preview and let users expand it. Phone shall display the full wrapped command. A command shall remain associated with the invocation that established it; a replacement run without command evidence shall not inherit a prior run's command.

### REQ-AGENTS-BACKGROUND-WORK-006: Delivery and compatibility evidence

**Intent:** Prevent a provider-specific success from being mistaken for portable support.

- **AC-AGENTS-BACKGROUND-WORK-006.1:** When enabling the feature for Codex, contract tests shall prove discovery, targeted termination, isolated child interruption, output fallback, and reconnection against the pinned schema, with real-provider evidence distinguished from deterministic fake-server coverage.
- **AC-AGENTS-BACKGROUND-WORK-006.2:** When an ACP adapter supplies existing normalized observations, it shall use the shared viewer with unsupported controls absent. A provider-neutral conformance fixture shall exercise supported and unsupported capabilities without protocol-name branches in the UI.
- **AC-AGENTS-BACKGROUND-WORK-006.3:** When running through local, Docker, SSH, or Kubernetes executors, controls and observations shall use the owning runtime; a remote process identifier shall never be treated as a host OS process identifier.

### REQ-AGENTS-BACKGROUND-WORK-007: OpenCode background shell continuity

**Intent:** Keep OpenCode jobs identifiable after their launch tool finishes.

- **AC-AGENTS-BACKGROUND-WORK-007.1:** When OpenCode confirms a detached shell launch, the system shall retain one workload with its original conversation, command, and launch association.
- **AC-AGENTS-BACKGROUND-WORK-007.2:** When the launch tool completes while its shell remains active, the system shall distinguish launch completion from workload completion.
- **AC-AGENTS-BACKGROUND-WORK-007.3:** When OpenCode reports a job outcome, the system shall update that job once and retain its available output and exit status.
- **AC-AGENTS-BACKGROUND-WORK-007.4:** When completion delivery or current liveness is unavailable, the system shall show that limitation without reporting successful completion or verified running activity.
- **AC-AGENTS-BACKGROUND-WORK-007.5:** When a new foreground turn starts, jobs from earlier turns shall retain their identity and remain inspectable.
- **AC-AGENTS-BACKGROUND-WORK-007.6:** When the supported v2 plugin reports an owned shell outcome, the workload shall retain its actual terminal state and available exit code.
- **AC-AGENTS-BACKGROUND-WORK-007.7:** When that outcome arrives after a foreground response or during another turn, it shall settle the original job without changing that turn.
- **AC-AGENTS-BACKGROUND-WORK-007.8:** When the plugin lacks output or live-activity evidence, the system shall retain those limitations. An unknown job can settle only from actual outcome evidence.
- **AC-AGENTS-BACKGROUND-WORK-007.9:** When the plugin is absent, disabled, incompatible, or loses an outcome, ordinary ACP prompting and inspection shall retain their existing behavior.

### REQ-AGENTS-BACKGROUND-WORK-008: OpenCode automatic follow-up delivery

**Intent:** Deliver job and scheduled follow-ups.

- **AC-AGENTS-BACKGROUND-WORK-008.1:** When automatic follow-ups are enabled and a supported OpenCode connection resumes the agent after a job result, the response shall appear once in the original conversation.
- **AC-AGENTS-BACKGROUND-WORK-008.2:** When an automatic response starts or ends, its activity and completion shall belong to that response and preserve foreground prompt ownership.
- **AC-AGENTS-BACKGROUND-WORK-008.3:** When a user message races an automatic response, the system shall serialize delivery without losing, duplicating, or moving either message to another conversation.
- **AC-AGENTS-BACKGROUND-WORK-008.4:** When a connection loses events or changes ownership, the system shall preserve history and disclose uncertain activity until fresh provider evidence resolves it.
- **AC-AGENTS-BACKGROUND-WORK-008.5:** When an older OpenCode version lacks continuous delivery, existing prompting shall remain available and automatic follow-up delivery shall be reported as unavailable.
- **AC-AGENTS-BACKGROUND-WORK-008.6:** Repeated Stop on an automatic response shall interrupt it once. Desktop and phone shall confirm only verified termination and allow retry on uncertainty.
- **AC-AGENTS-BACKGROUND-WORK-008.7:** After manual Stop, the [wakeup hold](wakeup-hold.md) applies. With verified native control, block automatic model and tool calls while held. Preserve jobs and results.
- **AC-AGENTS-BACKGROUND-WORK-008.8:** Ending the hold restores future wakes. Preserve queue order, deduplication and session isolation.
- **AC-AGENTS-BACKGROUND-WORK-008.9:** Hold presentation follows the [wakeup hold](wakeup-hold.md).

### REQ-AGENTS-BACKGROUND-WORK-009: OpenCode background-work experience

**Intent:** Keep background work visible while the main conversation remains usable.

- **AC-AGENTS-BACKGROUND-WORK-009.1:** When OpenCode jobs have verified live activity, the session shall show working-in-background activity through the shared background-work experience.
- **AC-AGENTS-BACKGROUND-WORK-009.2:** When the foreground turn is idle, a user shall be able to send another prompt while its background jobs continue.
- **AC-AGENTS-BACKGROUND-WORK-009.3:** When OpenCode has an active foreground prompt without steering support, additional input shall queue and shall not claim immediate delivery.
- **AC-AGENTS-BACKGROUND-WORK-009.4:** When users inspect OpenCode jobs on desktop or phone, they shall use the shared viewer, retain their draft, and see only supported controls.
- **AC-AGENTS-BACKGROUND-WORK-009.5:** When all OpenCode jobs become terminal, the active count shall clear while completed history remains reachable.
- **AC-AGENTS-BACKGROUND-WORK-009.6:** When a job fails, the viewer shall show its failure independently from any later agent recovery attempt.

### REQ-AGENTS-BACKGROUND-WORK-010: Claude background workload state

**Intent:** The background jobs count reflects work that is still running.

- **AC-AGENTS-BACKGROUND-WORK-010.1:** When the agent process that owns a workload has ended, including through replacement, idle reclaim, or a backend restart, every non-terminal workload of that session shall become terminal with an unknown outcome. Verified liveness shall still be required before settlement.
- **AC-AGENTS-BACKGROUND-WORK-010.2:** When the connected Claude bridge advertises background task lifecycle support, a detached shell shall settle from the lifecycle event that names its launch tool, retaining the reported outcome. The launch tool completing shall not settle it. **Not yet delivered:** the capture confirms the bridge frames, but the pinned ACP SDK cannot represent them, and advertising the capability changes transcript and follow-up-turn behavior. Process-end settlement (`010.1`) applies. See the [rejected proposal](../../../decisions/2026-11-01-claude-async-task-lifecycle-capability.md); a new proposal requires SDK support (or a safe raw-frame path) and a product decision on the follow-up turn.
- **AC-AGENTS-BACKGROUND-WORK-010.3:** When neither task lifecycle support nor attributed shell termination evidence is available, a detached shell shall stay open until process-end evidence applies. An unattributed completion signal shall not settle a specific workload.
- **AC-AGENTS-BACKGROUND-WORK-010.4:** Task lifecycle support shall add no background job controls, and it shall not change transcript content, turn completion, or prompt admission.
- **AC-AGENTS-BACKGROUND-WORK-010.5:** When all workloads of a session become terminal, the active count shall clear on desktop and phone and completed history shall remain reachable.
- **AC-AGENTS-BACKGROUND-WORK-010.6:** When a verified version of `@agentclientprotocol/claude-agent-acp` reports a tool-scoped terminal exit for a tracked detached shell, only that workload shall leave the running count. Supported versions shall be `0.97.0` and stable releases from `0.107.0`, including runtime-updated ones. An unavailable outcome shall remain unavailable. Launch completion and mismatched or malformed evidence shall leave the workload open.
- **AC-AGENTS-BACKGROUND-WORK-010.7:** When Claude reports matching terminal evidence for a tracked Monitor, only that Monitor shall leave the running count. Its history shall retain the reported outcome and its original session and turn, including after foreground idle and prompt handoff.
- **AC-AGENTS-BACKGROUND-WORK-010.8:** When Claude registers an active Monitor, the composer chip above chat shall count it. The running-work summary shall identify it as a Monitor. Its active status shall survive foreground idle, prompt completion, handoff, and page reload while the same runtime retains the watch.
- **AC-AGENTS-BACKGROUND-WORK-010.9:** When a terminal workload observation matches a Monitor transcript tool call by session and source-call ID, that card shall stop showing a watching state. Each sibling card shall reflect only its own matching workload, including after reload.
- **AC-AGENTS-BACKGROUND-WORK-010.10:** When a verified Claude bridge's detached-shell launch result names that job's output file in the current session, users shall see its output live and after it ends in the shared bounded viewer. Without a valid file, output shall stay unavailable. Controls, transcript, turns, and settlement shall not change.

[OpenCode continuity](../system-design/background-work-opencode.md) includes
the [v2 plugin](../system-design/opencode-kandev-plugin.md) for 007.6 through
007.9. Background activity never authorizes concurrent prompts, workflow moves
or goal completion.

## Exclusions and related contracts

No new Claude-native adapter, invented ACP extension, distributed scheduler,
new task/session creation, arbitrary host PID control, process restart/re-run,
child prompting/steering, or replacement of ordinary user terminals is included.
Input is part of the shared contract, but Codex background stdin is unsupported
unless independently proven for thread-owned commands in the pinned version.

- [Design](../system-design/background-work.md)
- [Claude jobs](claude-background-jobs.md)
- [Job timing](background-work-timing.md)
- [Stuck turn and queue delivery repair](../../../plans/stuck-turn-queue-delivery/plan.md)
- [Native Codex requirements](codex-app-server.md)
- [Subagent invocation history](subagent-context-persistence.md)
- [Existing subagent presentation](../../ui/requirements/subagent-observability.md)
- [Usage](../../costs/requirements/conversation-usage.md)
- [Prompt admission](../../tasks/requirements/queue-admission.md)
- [Session activity projection](../../platform/requirements/background-work-liveness.md)
