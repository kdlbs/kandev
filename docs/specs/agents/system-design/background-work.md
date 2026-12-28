---
status: current
system: agents
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-001
  - REQ-AGENTS-BACKGROUND-WORK-002
  - REQ-AGENTS-BACKGROUND-WORK-003
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-006
  - REQ-AGENTS-BACKGROUND-WORK-010
---

# Agent Background Work System Design

## Ownership and existing boundaries

Agents normalize observations and own identity and capabilities under the
[normalization decision](../../../decisions/2026-09-27-provider-neutral-background-work.md).
Tasks persist the projection, Platform transports it and React renders it.
[native Codex](codex-app-server.md) is the initial adapter.

- `agentctl/types/streams.BackgroundWorkPayload` is adapter-issued attestation,
  not a public UI model. Existing `shell`, `subagent`, and `monitor` kinds remain.
- `internal/orchestrator/background_work_attestation.go` and existing background
  accounting own admission effects. The new projection never becomes a second
  prompt-admission authority. Preserve [session activity](../../platform/system-design/background-work-liveness.md)
  and [queue admission](../../tasks/system-design/queue-admission.md).
- `task_session_subagents` records a tool invocation keyed by session, execution,
  and call. Its terminal launch-tool status is not proof a spawned child ended.
  Preserve [its history contract](subagent-context-persistence-01.md).
- Existing normalized tool messages, `ParentToolCallID`, subagent result text,
  and `tool-subagent-message.tsx` supply transcript content. A workload references
  these messages, rather than creating a second transcript writer.
- [Conversation usage](../../costs/system-design/conversation-usage.md) owns costs.
- `agentctl/server/shell` owns user terminal shells. Codex background commands
  remain owned by the Codex process; no attachment through ShellManager or host PID.

Sections cover capabilities (001), identity and reconciliation (002), controls
(003), content (004), UI (005), compatibility (006) and Claude workloads (010).

## Capabilities and rollout

Add optional `BackgroundWorkProvider` beside the existing optional adapter
capabilities. It accepts normalized snapshot/control requests and returns typed
observations/errors. Adapters without it continue to work. Existing normalized
observations may feed a read-only projection without implementing controls.
Do not widen every adapter's mandatory interface or add provider switches in
services, websocket handlers, or React. Provider-specific translation belongs
inside `adapter/transport/<protocol>/`.

Capabilities distinguish observation and action:

- Observation: discovery (`snapshot` or `events_only`), output (`stream`,
  `snapshot`, `none`), transcript, parentage, reasoning summary, attributable usage.
- Actions: `stop`, `interrupt`, `write_input`, `close_input`. Each action has
  support plus current availability/reason (`unsupported`, `disconnected`,
  `not_running`, `ownership_unknown`, `operation_pending`). The server intersects
  adapter capability, item capability, session permission, and runtime state.
- Missing fields default to unsupported. Unknown kind/state becomes a read-only
  unknown row, never a command. Unknown action identifiers are rejected.
  Other jobs remain accessible in the shared list without pretending to be shells.

[Platform](../../platform/system-design/background-work-graduation.md) retires
the shared switch. Managed launches set `agentBackgroundWorkEnabled` to true.
Omitted and false launch values retain legacy behavior. Inspection does not
backfill liveness or enable native Codex, OpenCode plugins or Claude prompt
handoff. Session permissions and current provider capabilities govern controls.
A targeted stop with both work and run IDs must match the same terminal.

## Identity and persistence

Introduce a task-owned inspection model `BackgroundWork` with opaque `work_id`,
`task_id`, `session_id`, session incarnation, `kind`, title, optional origin-turn
and source-message references, optional `parent_work_id`, and current `run_id`.
Run state includes `running`, `waiting`, `completed`, `failed`, `interrupted`,
`ended`, `unknown`; nullable started/finished times, optional exit code, capabilities,
monotonic revision, and evidence provenance. Waiting requires an explicit
provider wait/approval indication; silence is not waiting. Never replace missing
times, exit codes, or usage with zero.

Add `task_session_background_work` and `task_session_background_runs` through
existing task repository migrations, cascading on session deletion. A backend-only
binding records protocol namespace, provider scope/thread/work IDs, source
execution, current connection generation, source call IDs, and provider run ID.
Do not serialize these bindings as control addresses. The binding maps one child
thread to one workload and each child turn to a run; several collaboration calls
can reference the same child without inflating counts. Shell item/process
bindings include the owning provider thread and execution scope. A Kandev work ID
is not a native ID and `ChildSessionID` remains provider correlation only.

Use unique constraints on session/incarnation plus adapter-supplied stable scope
and workload key; run uniqueness adds the provider run key. Adapters without
stable cross-reconnect identity use execution-scoped keys and do not guess a
resume join. A verified stable binding may reattach to a replacement execution
while preserving the work/run IDs. Transport loss/replacement fences the old
connection before new controls are admitted. Keep immutable origin-turn ownership;
unknown origins stay unknown. Nested parent links must belong to the same session
and cannot form cycles. Buffer early unbound observations at the adapter (at most
256 per connection); overflow marks reconciliation needed instead of guessing.

Link historical invocations by source call. Preserve messages and invocation
metrics across idempotent SQLite and PostgreSQL migrations. Test both stores.
Never infer liveness from old messages.

For child output, resolve ParentToolCallID against the invocation in the same
session and execution before selecting a turn. Use its original turn even
after closure. Keep unmatched child output unresolved. Apply this rule to
batched, replayed and live writes. Never merge different owners. Child frames
and launch status reconciliation can update history and workload accounting
but cannot start, wake or settle foreground work. Preserve autonomous root
delivery under [prompt ownership](../../platform/requirements/prompt-completion-ownership.md).

## Lifecycle and reconciliation

Task service reduces typed `streams.AgentEvent` observations. Projection and
accounting use the same adapter-supplied identity. Each applies an observation
once. Attestation comes from the adapter. Deriving a UI row never creates it.

The normalized-tool producer sets `WorkloadRunObservation.LaunchOnly`
(`json:"-"`) for an unverified launch. Task service applies the
[workload observation precedence](background-work-opencode.md#workload-observation-precedence)
before it commits the projection.

Each adapter observation carries immutable execution/connection generation,
work/run identity, and source event cursor. Deduplicate exact replay. Replayed
final items can fill missing content but cannot reopen a terminal run. A successor
run requires explicit new provider-run evidence; delayed events update only their
original run. Stop acknowledgement means pending, not completed. Root completion
neither closes the stream nor clears child work. Full runtime termination can
mark owned runs interrupted only after termination evidence. No projection event
publishes root completion, queues a run, or changes coarse session state.

Codex snapshot discovery follows every `nextCursor` before atomically applying a
complete snapshot. Serialize polls per connection, with a 2s interval and a
bounded 5s whole-poll deadline. Continue only while attached/reconciliation is
needed; cancel on close/replacement. A failed page, timeout, unsupported RPC, or
stale generation cannot remove entries. Fence snapshots against observations
received after the poll began. Only a successful complete live-only snapshot can
establish an earlier process is no longer running; record an ended run with
unknown outcome/exit status when the provider supplies no outcome, not success.
Represent this as terminal `ended` with `outcome_known=false` and render
"Ended (outcome unavailable)"; do not feed a fabricated success to accounting.

On backend start or transport loss, previously live inspection rows become
unknown with controls disabled. Resume queries only the owning session's provider,
reconciles stable bindings, and replaces capabilities for the new connection.
Event-only providers remain unknown until fresh evidence.
The end of the owning agent process is termination evidence for every
non-terminal row of its session. Terminal session transitions, successful idle
suspension, completed teardown, and startup reconciliation attempt settlement
only when the runtime liveness probe confirms no live process. A live process or
failed probe leaves work open; terminal session state and stop acknowledgement
alone are not process-termination evidence. Successful stop evidence is bound to
the exact execution in the durable runtime record; a delayed predecessor
completion cannot settle work owned by a retained successor. Generic recovery
cleanup may preserve a remote process even when it returns success, so it uses
the same liveness and retained-owner guards as startup. These paths never launch
an agent. Settlement holds the existing session lifecycle fence shared by launch
and resume through the database commit. Teardown callbacks wait for that fence;
state-change hooks that may already hold it attempt settlement without waiting.
An execution identity change during the process probe invalidates the observation.

Workload and run settlement commits in one database transaction, with PostgreSQL
session-scoped transaction advisory locking shared by run observations. Only
committed workload observations are returned for publication. Startup discovery
also includes open runs under terminal parents, so older partial settlements
remain repairable. Delayed non-terminal observations cannot reopen terminal
parents or runs, including runs first observed after their parent ended. Late
terminal provider observations may still supply the actual outcome and exit code.
Verified process termination ends unconfirmed work. See Claude [shell
exits](claude-background-shell-terminal-evidence.md), [Monitor
lifecycle](claude-monitor-lifecycle.md), and [subagent
lifecycle](subagent-provider-lifecycle.md). Browser disconnection alone does not imply
provider disconnection. Session reset and deletion fence the incarnation before
clearing client state. Late events cannot recreate it.

Teardown, stale-runtime cleanup, and idle reclaim attempt settlement before
a successor launches. Owned teardown passes the stopped execution ID.
Resume invokes settlement under the lifecycle fence after successful cleanup.

Startup settles after runtime recovery. Stopped rows retain evidence after
PID clearing. A skipped cleanup needs local death proof and a repair matching
execution and timestamp. The idle reaper retries unfinished settlement under
the lifecycle lock for the same stopped execution. Live, uncertain or
recovering owners keep their jobs open.

An event handler never waits on the lifecycle lock because `agent.stopped` may
be published by its owner. That owner settles before relaunch; otherwise a
service-owned bounded worker waits with a cancellable context, and `Service.Stop`
drains it. Before settlement, the worker rechecks process liveness and execution
identity. A live successor remains open until verified process end.

`background_complete` carries no tool identity and also follows Monitor-driven
turns, so it updates only in-memory activity and never settles a durable row.

Persist row updates before emitting `task_session.background_work.updated` through
the existing authenticated session websocket delivery. Events carry full normalized
work/run projections plus revisions, not provider payloads. List/read responses
are paginated; per-work revisions and request-start epochs prevent delayed HTTP
snapshots overwriting newer events or dropping rows introduced during a fetch.
Use the existing session activity-epoch approach as a pattern. Keep completed
history pageable; do not clear the list when active count becomes zero.

The shared client captures the session list before starting each HTTP read.
If its snapshot omits a row added or updated during that read, preserve the
accepted live row. Unchanged omitted rows follow the complete snapshot.
A store-owned read generation admits only the latest read per session across
consumers. Clearing or purging a session invalidates its outstanding reads;
their responses cannot recreate rows or settle a replacement read's loading state.

## Control routing

Proposed public task-owned API, through existing task/session authorization:

- `GET /api/v1/task-sessions/:sessionId/background-work` (cursor/limit).
- `GET /api/v1/task-sessions/:sessionId/background-work/:workId/output` (run, cursor).
- `POST /api/v1/task-sessions/:sessionId/background-work/:workId/actions` with
  `action_id`, `run_id`, observed `revision`, action, and bounded input if applicable.

The action handler calls a task application service, then the optional agent
runtime capability, lifecycle owner, agentctl client, instance-scoped agentctl
handler, and adapter. Add methods through existing executor forwarding; the
browser never contacts remote agentctl or Codex directly. The runtime interface
uses normalized IDs/contracts; the adapter resolves native addresses.

Authorize session/task access before lookup. Resolve only bindings in that
session/incarnation and validate run, capability, revision, and active connection
again at dispatch. Compare control eligibility under a short lock and reserve
an operation token; do not hold locks over RPC. Require a provider operation
that addresses the exact run/process; otherwise the adapter must not advertise
the control. Codex child interrupt sends both exact thread and turn IDs. An old
request must not discover and interrupt a newer turn as a fallback.

Store action receipts keyed by session/incarnation and `action_id`, with request
fingerprint and pending/acknowledged/rejected/uncertain result, in
`task_session_background_actions`. Replays of the same ID return the receipt;
changed payloads conflict. Reserve before dispatch and reject stale targets.
On crash or transport loss after reservation, retain uncertain rather than
redispatch. This is at-most-once attempt behavior, not a guarantee of provider
execution. Use a 10s operation deadline; timeout fences its late response from
changing successor state. Reconcile liveness separately. Never automatically
retry stdin, restart the process, or translate a native process ID to a host PID.

Typed public outcomes: unsupported, forbidden, not_found, stale_target,
unavailable, operation_pending, uncertain. Do not leak provider errors or another
session's existence. Input is UTF-8 text, at most 16 KiB per action, translated by
the adapter to native bytes; close-input is separate. No signal picker, control
sequence buttons, or PTY emulation is promised. Approval/question handling reuses
existing request/thread/turn correlation and session authorization; expose only
references to that existing flow, never a second answer mechanism.

## Content and accounting

For AC-AGENTS-BACKGROUND-WORK-004.5, the existing browser store appends
`WorkloadOutputChunk.chunk` to the retained string and keeps its last 200 \* 1024
JavaScript UTF-16 code units. On each append it copies `chunk.offset` into
`output_offset`; it does not derive a retained-window start from that value.
The backend merge uses Go string byte lengths and its offset is not a JavaScript
index. Do not subtract transport offsets from string lengths.

The session runtime store owns a client-only sidecar per retained session and
workload: its run identity, an output-generation token, and the number of JS
code units evicted since that generation began. A store-local scalar allocates
fresh generation tokens, including after removal and re-addition; no token or
sidecar is a public DTO, wire field, or persisted schema. Each view separately
owns its clear anchor `(session, work, run, generation, end)`. Clear captures
`end = evicted + output.length`; render slices at
`clamp(end - evicted, 0, output.length)` while the anchor identity and generation
match. A missing or mismatched anchor displays the current retained output.
Repeated Clear replaces the anchor. No cleared history is retained.

On a real append, add `max(0, oldOutput.length + chunk.length - cap)` to the
sidecar's evicted count in the same store update as the existing output slice.
An accepted list snapshot with identical resulting output and run, or an accepted
lifecycle update omitting output, preserves the generation and count; a rejected
update changes neither. If an accepted independent snapshot or update actually
replaces output with a different string, create a fresh generation with eviction
count zero. The old view anchor no longer applies, so that replacement is shown
as the current retained output; no content-overlap inference attempts to identify
post-clear text. A changed run also starts a fresh generation. Selecting another
session or workload cannot reuse an anchor. Removing a workload from a list,
clearing background work, or purging its session removes its sidecar; re-addition
gets a fresh generation. A view's Clear does not mutate shared output or another
view's anchor. This specifies the current accepted store transitions, not stale
snapshot ordering or a new reconciliation contract.

The count and token are bounded scalar metadata per retained workload, with no
historical string copy. Keep the existing cap, truncation indication, transport,
and persisted history. Search filters the post-clear view and auto-scroll uses
that view. The store subscription, anchor, and visible-output selection belong
in `hooks/domains/session/use-cleared-background-output.ts`; the detail component
uses that hook. Phone inspection renders raw output without a clear control.

Add normalized workload-output observations for command output where the adapter
can prove ownership and delivery. Source identity includes work, run, stream, and
provider item/cursor; deduplicate streamed versus authoritative final snapshots.
If the provider has no replay-stable output cursor, an adapter-assigned sequence
is valid only within its connection. On resume, rebase from an authoritative
item/output snapshot or expose a gap; never append replayed deltas by guessing
that a new connection sequence denotes new content.
Persist bounded chunks in `task_session_background_output` with assigned offsets:
1 MiB retained per run, 16 MiB per session, 64 KiB maximum normalized chunk.
Evict oldest chunks transactionally, expose first/next offsets and truncation,
and cap per-subscriber buffering at 256 KiB. A slow consumer receives a gap/refetch
signal rather than blocking protocol lifecycle or accumulating unbounded memory.
Close subscription queues on session deletion and socket loss.

Normalize output deltas in the adapter, forward through lifecycle/orchestrator,
and publish `task_session.background_work.output` after persistence. A subscriber
starts with bounded history plus a cursor, deduplicates overlap, and refetches on
a gap. If only final output exists, label it snapshot output. Log timestamps are
observation times unless the provider supplied an actual timestamp. No new log
stream is inferred from terminal-list metadata.

Child messages continue through the existing normalized message writer, with
work/run references added for selection. Reuse existing nested tool/message
renderers and result text. Retain raw private reasoning as unavailable; render
only exposed normalized summaries. Existing transcript retention is unaffected
by bounded command-log eviction. Local Clear advances a viewer cursor, with a
Reset view action to return to retained history; no destructive API is added.
ANSI renderer accepts formatting only, not executable HTML, terminal title or
clipboard escape side effects. Reuse `shell-output-disclosure.tsx` patterns;
do not instantiate an interactive xterm session for a log-only stream.

Subagent details follow the [child activity contract](subagent-provider-lifecycle.md#child-activity-in-job-details).

Usage is a read-only projection from the existing ledger keyed by verified child
thread/turn bindings. Extend the task usage query to filter those bindings when
needed. Do not sum cumulative snapshots or add child totals to an already
inclusive parent total. Preserve estimate/completeness and cost provenance;
unattributed or unavailable cost remains unavailable, never $0. A token stream
is not a committed billable observation. The usage writer remains unchanged
unless a focused attribution regression proves a necessary correction.

## Adapter matrix

Schema baseline: `pkg/codexappserver/schema/v0.154.0/` in PR #3916 at
`b3ead0d0376317215ddcadc48b316b3743782744`. Recheck exact branch/head before
implementation. [Official app-server docs](https://learn.chatgpt.com/docs/app-server#clean-background-terminals)
corroborate discovery/termination, but the pinned schema and reproducible fixtures
are the implementation authority. `analysis.md` is research context, not evidence.

| Adapter | Initial behavior | Evidence and fallback |
| ------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Codex app-server | Typed paginated background list; native targeted terminate; child run events/interrupt; normalized existing child content | Schema and fake RPC round trips required; separately record live observations. Experimental RPCs require initialize experimentalApi. Unknown/unsupported methods disable only their capability. |
| Codex command output | Handle owned `item/commandExecution/outputDelta` where available; reconcile final `aggregatedOutput` | Test stream/final overlap. Missing stream falls back to labelled snapshot output. Discovery alone cannot provide history. |
| Codex background stdin | Not advertised initially | `command/exec/write` targets standalone client-created commands, not proven thread-owned background commands. No SIGINT/SIGTERM/SIGKILL selection or restart fallback. |
| Claude bridge async tasks | Rejected; `010.2` remains undelivered | The capture carries terminal state and launch `toolCallId`, but the pinned SDK decodes `async_task_state_update` as an empty user message. Advertising adds a task-notification follow-up turn without a product decision. Reopen with SDK or safe raw-frame support and approved turn semantics. See [Decision](../../../decisions/2026-11-01-claude-async-task-lifecycle-capability.md). |
| ACP v1 | Normalized subagent and detached-shell observations feed shared inspection | Adapter recognizers supply lifecycle evidence and capabilities. Test observation-only and unavailable data. Verified Claude detached shells stream their provider output file. See [Claude shell output](claude-background-shell-output.md). |
| [ACP v2](acp-v2-preview.md#background-work-projection) | Session snapshots | Read-only inspection. |
| Future Claude native | Same normalized contract required | Adapter implementation deferred. No fabricated capability or protocol-name switch now. |
| Conformance fixture | All normalized capabilities, selective absence, unknown/reordered events | Proves shared routes/UI without claiming real-provider support. |

Do not blindly inject `features.collab`, `features.multi_agent`, or
`features.background_terminals`. Inspect `experimentalFeature/list`, selected
version config schema, current effective configuration, and test actual behavior.
Protocol experimentalApi opt-in is distinct from model feature enablement.
Only explicitly needed, verified per-session overrides may be sent on start,
resume, and fork; preserve operator restrictions and inherited session policy.
If a capability remains unproven, keep it unavailable and record the limitation.

## Shared client and responsive UI

REQ-AGENTS-BACKGROUND-WORK-005 owns desktop and phone inspection. See the
[running/history](../../../plans/background-work-running-history/plan.md) and
[compact inspection](../../../plans/compact-background-jobs/plan.md) delivery
records.

### Shared workload selection

`useBackgroundWork(sessionId)` reads the accepted Zustand list. Reuse shared
selectors over the original observations.

| View                      | Eligible states                                          |
| ------------------------- | -------------------------------------------------------- |
| Composer chip and summary | `running` only                                           |
| Overview Active tab       | `running`, `waiting`                                     |
| Overview History tab      | `completed`, `failed`, `interrupted`, `ended`, `unknown` |

Chip counts are presentation data. Admission, activity, accounting, and
control eligibility use their owning contracts. History preserves Unknown,
and fresh evidence can return it to Active.

### Composer and independent entry

`ChatStatusBar` keeps `BackgroundWorkChip` mounted with one
`useBackgroundWork` subscription and no layout shift. Desktop fine pointers
toggle a nonmodal `@kandev/ui/popover` (`side="top"`, `align="start"`,
`w-96`, `max-w-[calc(100vw-1rem)]`) around `RunningWorkSummary` without a
desktop Close button; chip toggle, Escape, or outside click dismisses it.
Phone and coarse pointers (`isMobile || !isFinePointer`) open an inset bottom
`Drawer` with `View all` beside a 44px Close button. Opening full-height
inspection closes the summary drawer first so drawers never stack; `Back`
reopens it while the job runs. Scope open state to the session.

Keep the quiet status chip with localized plural name and active muted fill
while open. Cap list scroll height (`max-h-56`). Rows show GridSpinner,
compact title, visible Monitor, and optional elapsed time from one clock
(omit missing, invalid, or future `started_at`; reset on run replacement; no
live timer announcements). Keep inspection independent of running count.

Desktop panel menu calls `addBackgroundWorkPanel({sessionId, inCenter: true})`
even when empty; phone Views picker closes before opening the same overview.
Both use the selected session. Passthrough sessions keep existing entry rules.

### Overview tabs and details

`BackgroundWorkOverview` shares tabs, counts, search, and list data across
viewports. Counts precede search. The initial fetch selects Active for running
or waiting work and History otherwise. Tab and search survive reactivation
and live membership changes. A new session resets them.
Keep existing fetch, retry, and empty-state behavior.

Keep the desktop overview title in its dock tab and the phone heading beside
Close. A native row button opens details. Expose the full title, status,
and applicable output notice in its accessible name. Use **No output** for
readable jobs with empty retained output and **Output unavailable** for
unreadable jobs. Either row can open details.

### Width containment

Give overview and summary text tracks `min-w-0` and ellipsis alongside fixed
kind, status, and chevron tracks where shown. Apply the 180 CSS px cap at
standard text size to the Dockview tab wrapper for job details, with close and
overflow managed by the existing dock. The desktop default header recognizes
background-work panels with a `workId`, including layouts saved before the
compact header existed. The overview keeps its own title.

Derive the label in the existing workload presentation module for the summary
and tab header. For a literal `timeout <duration> <executable> <subcommand>`
prefix, show the program and subcommand with the limit, as in
`sprite exec (35s limit)`. Recognize a numeric duration with an optional unit
and default to seconds. Render unrecognized titles with ellipsis where needed
and use the localized kind for a blank title. Treat all provider text as data
and treat `WorkloadRunObservation.title` as provider-supplied display metadata.
Shell observations carry executable text separately in optional `command`;
never derive it from `title`. The dock caps saved tabs, then syncs the observed
label through `api.setTitle`.
Use the existing session/work IDs, tab context actions, and panel activation.

### Command and output layout

`WorkloadDetailView` keeps capability-gated actions and output state. Group
status, exit code if present, search, auto-scroll, clear, and supported actions
in one desktop toolbar when space permits. Wrap groups on narrow panels.
Keep read-only status tied to available job actions and output controls tied
to readable output. The write-input form uses its existing dispatch path.

Show and Copy appear beside a one-line shell command preview when `command` is
present. Bind each command to the `run_id` that established it. Preserve it
through same-run partial updates and clear it when a replacement run omits
command evidence. API reads include the current run ID so clients cannot
restore an earlier command. Show reveals that exact value in the detail
scroller; Copy uses it verbatim with localized feedback. Wrap unbroken tokens with
`overflow-wrap:anywhere`. Older rows without `command` show their title but
hide command actions. Preserve output search, tail following, the per-view
clear anchor, and the panel-width bound.

### Phone composition and focus

Keep full-height phone inspection with `Back` restoring tab, search, scroll,
and row focus (or overview Active/History if a summary job stopped running).
Use `useResponsiveBreakpoint` and `TaskDependencyChip`/`mobile-picker-sheet.tsx`
precedents: fixed header, `100dvh` inspection, one scroll owner, safe-area
clearance, and 44px touch targets (28px on desktop toolbars). Phone shell
details wrap full commands with a touch copy action.

When the final running job leaves an open popover or drawer, dismiss it and
return displaced focus to the composer while keeping open inspection, drafts,
and admission unchanged. Localize all labels, plurals, focus names, and
feedback across catalogs (generate Traditional Chinese with the conversion
tool).

## Observability and validation boundaries

Use `background_work_observations_total` with closed outcome labels
(applied, duplicate, stale, unknown_owner, failed),
`background_work_actions_total` with action and result enums, and
`background_work_reconcile_total` with success/partial/unavailable/stale outcomes.
Do not label metrics with session/work IDs, commands, paths, output, stdin, or
raw errors. Structured diagnostics may include opaque correlation IDs but never
input/output or credentials. Test representative error and success outcomes.

Contract tests cover adapter capability absence, normalized content and ownership,
backend migration/replay, session-auth boundaries, generation races, bounded logs,
receipt uncertainty, and old-peer compatibility. Browser tests cover common UI
with Codex fixtures and ACP observations, not only fabricated Zustand state.
Run executor fake-server fixtures through local/Docker/SSH/Kind; live provider
checks are separately labelled and never inferred from fake success. Current
native-Codex and companion follow-up results remain historical evidence; this
package requires its own exact-head results.

## Implementation package

OpenCode continuous background delivery extends this shared contract through
[its provider design](background-work-opencode.md) and
[implementation package](../../../plans/opencode-background-continuity/plan.md).
It reuses this viewer and preserves the existing admission boundary. OpenCode
2.2.0 alone does not prove post-prompt completion delivery.

[Plan and work orders](../../../plans/agent-background-work/plan.md). The
[clear-window repair](../../../plans/background-work-clear-window/plan.md)
owns the focused correction to local clear.
