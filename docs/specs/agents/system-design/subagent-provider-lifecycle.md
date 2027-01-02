---
status: current
system: agents
requirements:
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-001
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-002
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-003
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-004
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-005
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-007
  - REQ-AGENTS-BACKGROUND-WORK-004
---

# Subagent Provider Lifecycle System Design

## Purpose and boundaries

Provider-specific interpretation stays in `dialect_<agent>.go` and small adapter state files
in `apps/backend/internal/agentctl/server/adapter/transport/acp/`, under ADR-0044. Chat keeps
using `SubagentTaskPayload` and `tool-subagent-message.tsx`. Background liveness, prompt
admission, and session activity stay with their existing owners.

## Requirement mapping

| Requirement                         | Design section                                                                                                    |
| ----------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `REQ-AGENTS-SUBAGENT-LIFECYCLE-001` | [Codex outcomes](#codex-outcomes)                                                                                 |
| `REQ-AGENTS-SUBAGENT-LIFECYCLE-002` | [Copilot dialect](#copilot-dialect)                                                                               |
| `REQ-AGENTS-SUBAGENT-LIFECYCLE-003` | [Claude settlement and resume](#claude-settlement-and-resume)                                                     |
| `REQ-AGENTS-SUBAGENT-LIFECYCLE-004` | [Control labels](#control-labels)                                                                                 |
| `REQ-AGENTS-SUBAGENT-LIFECYCLE-007` | [Native ACP child cancellation](#native-acp-child-cancellation)                                                   |
| `REQ-AGENTS-BACKGROUND-WORK-004`    | [OpenCode child output](#opencode-child-output-in-background-work), [job details](#child-activity-in-job-details) |

## OpenCode background children

For REQ-AGENTS-SUBAGENT-LIFECYCLE-006, add the boolean
`clientCapabilities._meta["opencode/child-session-updates"]` only on the interactive
`opencode-acp` connection, independently of job display. Preserve other metadata.
Allow exactly `opencode/session/child_update` through the SDK extension notification
option for this dialect. Enqueue through the same ordered worker as tool frames.
Keep legacy `task`, shell launches and plugin claims on their current paths.

OpenCode 2.6.6 envelopes carry `rootSessionId`, `parentSessionId`, `childSessionId`,
`depth`, optional `title` and either `type: status` with `status` or `type: update`
with `update`. Check the bound root and connection generation. Reject blank IDs,
cycles, conflicting parents and inconsistent depth. Validate inner child metadata on tool updates and message chunks
and validate child-prefixed call IDs before activating a child, accumulating
child output, or resolving a pending launch. Resolve late parents by ID
within a bounded pending set scoped to the binding. Drop unresolved data on
eviction or replacement without exposing child content at root.

Recognize `subagent` with structured `agent`, `description` and `prompt` on
the call or incremental input. An explicit non-subagent name or title keeps
the call on the ordinary path. Within a validated child envelope account for
OpenCode's exact child title prefix and child-prefixed call ID. Keep emitted
IDs stable. Correlate by native child ID from structured launch metadata when
available or the exact provider launch receipt in that tool's text content.
Never match by timing, free-form assistant text or agent name. Join either
arrival order; when a launch correlation establishes a parent, drain buffered
descendants in arrival order and emit their events. An unlinked child with
valid ancestry can own a card keyed by
its session ID. Enrich that same card on a later match, suppressing duplicate
launch presentation. Optional input `sessionID` targets an existing child.
A follow-up alone cannot attest a new live run. A failed launch remains an
inspectable failed tool result without creating a job; a completed launch
without child evidence also remains inspectable without a job; unrelated
results stay on the ordinary tool-result path.

Retain the originating turn, immediate parent's emitted card ID and one stable
work ID per confirmed child run across prompt completion. A created record
establishes identity. Running attests activity. Launch success and prompt end
do not settle it. Map completed, failed and interrupted to completed, failed
and cancelled workload outcomes respectively. Keep the reported card outcome.
Terminal evidence wins over stale updates within a run. Reuse a known card for
a confirmed new round after an explicit follow-up, with a distinct job identity.
A resolved follow-up call ID cannot arm another round; a later round uses a new
call ID. Discard stale bindings on session replacement or teardown and use existing
unknown-state recovery for lost work: active cards and their jobs retire as
Unknown without synthesizing a terminal outcome. Serialize binding replacement
with notification dispatch so an accepted terminal outcome is not dropped
across a generation change. Never synthesize success from silence.

Emit existing `SubagentTaskPayload` updates with child identity and explicit
running tool status while active. Turn completion leaves a card open while its
normalized background-work evidence is detached and not ended; only the
child's terminal report settles that card. Route child tool calls and results through
normalization with `ParentToolCallID` set to the immediate card. Keep child-owned
tool calls and tools whose immediate parent card is a live detached child out of
foreground prompt-end cancellation and turn-completion sweeps, while ordinary
foreground tools still clean up. Accumulate
bounded assistant output on the child's result and stream it to the child's
job as described below. Never emit it as a root message. Keep child control,
usage and completion frames out of the parent prompt path. Use the existing
subagent context writer and typed `WorkloadRunObservation` for each job,
including nested jobs whose tool ownership is child. Preserve durable origin
when a successor prompt starts. When a child's durable parent origin is missing
or conflicts, still record its observation and settlement but leave the workload
origin unset rather than borrowing the active turn; retain any existing row
origin. Keep ordinary late tools on the non-creating origin path. Do not
broaden the Claude/mock stamping rule.

The existing desktop and phone cards expand through the message parent index.
Keep nested cards expandable at every reported level and refresh ancestors
when a descendant changes. Read settled status and history from persisted
messages and jobs on reload. Preserve normal prompt admission and the existing
[background liveness](../../platform/requirements/background-work-liveness.md)
and parked projection rules. A provider child may run in-process without a
live OS descendant. Its card and job are independent of that probe.

### OpenCode child output in Background Work

This section applies
[AC-AGENTS-BACKGROUND-WORK-004.1 and .3](../requirements/background-work.md#req-agents-background-work-004-output-history-and-usage)
to OpenCode children. Every child card and job observation declares discovery
`events_only`, output `stream` and transcript `true`. Actions, parentage,
reasoning summaries and attributable usage stay unavailable. Other
inspection-only providers keep their declarations.

Send assistant text as existing `WorkloadOutputChunk` values keyed by the
child's current work and run ID. Set the event's `ParentToolCallID` to the
child's card so existing hold and ownership rules treat it as child history.
Offsets count delivered UTF-8 bytes from the start of the run and reset with
a new work ID. Emit the running observation before the first chunk.

Buffer text until a newline, 1 KiB, a child tool frame, a terminal status or
retirement. The append path rewrites the retained job row, so one write per
token is not acceptable. No timer is used: a short unfinished line can wait
for a newline, tool frame, output buffer threshold, terminal event, session
replacement, or adapter close. Flush before the terminal or Unknown
observation. Separate text that resumes after a tool frame with a blank line.

The child's result text and its 64 KiB limit do not change. Tool activity
continues through the normalized message writer. The shared viewer reads it
through the [child activity contract](#child-activity-in-job-details).

### Child activity in job details

When a subagent job declares `transcript: true` and has a `source_call_id`,
desktop and phone details show an Activity section above its text output.
The section lists messages whose `parent_tool_call_id` equals that call ID,
using the existing parent index and `MessageRenderer`. Nested children keep
their expandable cards. No provider check, message copy or new API is needed.

The detail reads pages through the existing session messages endpoint and
keeps their rows and cursor local to the job view. It receives live message
updates and deletions through the existing session subscription. If initial
subscription registration fails, Retry re-registers the session before reading
history. On a conversation delivery gap, replace the local newest page and
clear cached live updates so older rows cannot retain stale statuses; keep
Load older available while server history remains, even if the source card is
already loaded. Activity page reads leave the chat's raw history and compact
timeline untouched. Show loading and failure with Retry. Omit the section
when the loaded source card has no children. Without the capability, details
keep their current layout.

A card can span follow-up rounds. Activity therefore covers the whole child
session, while text output stays scoped to the selected run. Output search
and Clear apply only to text output. The detail keeps one scroll owner.

## Cursor background children

For REQ-AGENTS-SUBAGENT-LIFECYCLE-005, advertise `clientCapabilities._meta.subagents = {}` on the Cursor interactive ACP v1 connection. Preserve existing capability metadata. Cursor 2026.10.19-6bbf2c4 confirms support in `agentCapabilities.sessionCapabilities.subagents`. Negotiate completion independently of the Background Work display setting.

Decode Cursor's parent-session `subagent_spawned` and `subagent_state_update` discriminators at the wire boundary. The pinned SDK's `subagent_update` is a different discriminator. Preserve receive order with ordinary tool updates and the prompt response. Accept lifecycle evidence only for the bound Cursor session. Keep child-session messages out of the parent transcript.

Join the launch and spawn using `_meta.cursor.toolCallId`. Use `rawOutput.isBackground` to distinguish a background dispatch. Key the job by native session binding and `subagentSessionId`; the legacy `cursor/task.agentId` can differ. Preserve the originating turn. Emit existing inspection-only subagent workload observations once for running and terminal state, with terminal precedence across duplicate or reordered frames. Release transient bindings on session replacement and apply existing unknown-state handling for lost ownership. A successful launch remains distinct from a successful child.

Cursor owns delivery of the parent's follow-up before `session/prompt` returns. Kandev renders the parent response through the ordinary message path. A child state update never submits a prompt or releases foreground admission.

## Wire evidence

These agents were captured live on 2026-10-30 and 2026-11-01 at their
then-pinned versions. The table is historical wire evidence, not the current
managed pin set.

| Agent          | Spawn                                                          | Child calls                                              | End evidence                                                |
| -------------- | -------------------------------------------------------------- | -------------------------------------------------------- | ----------------------------------------------------------- |
| Codex 2.2.2    | `spawnAgent`, title-less update carrying the child             | Not emitted                                              | `wait` and `closeAgent` `rawInput.agentsStates`             |
| Copilot 1.0.88 | `rawInput.{agent_type,name,prompt,mode}`, no `_meta`           | `_meta["github.com/copilot"].agentId`, not on the parent | Parent `rawOutput.content`; background prose has `agent_id` |
| Claude 0.81.2  | `_meta.claudeCode.toolName == "Agent"`; `toolResponse.agentId` | `parentToolUseId`                                        | Prompt end; `task-notification` usage has no child identity |

In a parallel Copilot capture, the first child call belonged to the second parent. Arrival order
is therefore not a link. Claude's `asyncTasks` capability explicitly ignores subagent tasks.

## Codex outcomes

`trackToolCallPayload` records `wait` and `closeAgent` tool IDs in per-session Codex control
state when a validated Codex frame carries a `senderThreadId`. Their update frames have no title,
so this state identifies them.

A new `codexControlCardUpdates(n)` step in `handleACPUpdate` runs before the control row's own
event. When a tracked control update has `status: completed`, it reads `agentsStates`:

1. Each child resolves through `findCodexSubagentByChildLocked`. Unknown children are ignored.
2. `fillCodexStatus` applies only through the existing `codexSubagentStatusRank`, so a terminal
   state is never downgraded. A non-empty `message` sets `ResultText`.
3. For `closeAgent`, a receiver that is still non-terminal becomes `shutdown`, because the captured
   frame reports `running` at the moment of closure.
4. Each changed card emits `EventTypeToolUpdate` with its `emittedToolCallID`, stamped by
   `stampUpdateTurnIdentity`.

The control row keeps its own event. `codexSubagentSignalFromFrame` does not change, so capacity
evidence and the recognition rules in the wire-compatibility contract stay the same.

## Copilot dialect

`dialect_copilot.go` defines `newCopilotACPDialect`, selected in `newACPDialect` for
`copilot-acp`.

- `subagentFrame` accepts a nonblank `agent_type` and `prompt`. Description, name, and type map
  onto the frame. The chat card shows type, name, and description in its header; expanded Copilot
  content shows the result and child calls, followed by the prompt. `mode: "background"` sets
  `IsAsync`. `agent_type` is read only here, so other agents are unaffected.
- A new dialect hook, `subagentResult(rawOutput)`, reads `rawOutput.content` for a foreground
  result. For a background launch it matches `agent_id: <uuid>` in the same text and sets
  `AgentID` and status `async_launched`. A mismatch leaves the card without an ID.

`adapter_copilot_subagents.go` holds per-session state: open foreground cards, background
cards by agent ID, background launches whose ID is not yet known, and bindings from child ID to
card. For a child call:

1. An existing binding wins.
2. A background card with the same ID binds.
3. If any background launch has no known ID, the relationship is ambiguous and stays top-level.
4. Otherwise exactly one open, unbound foreground card binds, excluding the calling card itself.
5. Otherwise `ParentToolCallID` stays empty and the call may bind later under the same rules.

Completion removes a card from the open set but keeps its binding. Session clear releases the
state. `stampSubagentBackgroundWork` remains limited to Claude and mock, so Copilot cards never
create liveness state.

## Claude settlement and resume

`adapter_claude_subagents.go` records, per session, each Claude subagent card with an agent ID,
including foreground cards, with its tool call ID, output file, and prompt generation. The record
also tracks whether the card was async, whether its durable background-work row has already been
settled, and which prompt resumed it.

**Stable workload identity.** Claude subagents keep their launch `toolCallID` as their durable
`BackgroundWork.WorkID` from the initial `tool_call` through `async_launched`, foreground
completion, and prompt-end settlement. `stampSubagentBackgroundWork` preserves any existing
`WorkID` instead of replacing it with `SubagentTaskPayload.AgentID` when `toolResponse` arrives,
and `adapter_tools.go` stamps `emittedToolCallID` onto new Claude subagent `BackgroundWork`
identities. `SubagentTaskPayload.AgentID` remains populated for `SendMessage` resume matching,
report basename checks, `task_session_subagents`, and card metadata. This guarantees one
`task_session_background_work` row per Claude `Agent` call for both async and foreground
subagents.

**Settlement.** The prompt completion path in `adapter_prompt.go`, after `claimPromptTurnCompletion`
confirms ownership and before it emits `EventTypeComplete`, calls
`settleClaudeSubagents(sessionID, generation, stopReason, a.promptTurnWasHandedOff(turn))`.
`promptTurnWasHandedOff` reports whether ownership was actually transferred to a successor prompt
in `tryTransferPromptTurn` (`promptTurnState.transferred`), not whether `EventTypeForegroundIdle`
merely armed handoff eligibility (`turn.handedOff`). On `@agentclientprotocol/claude-agent-acp`
v1, `session/prompt` stays open (`Turn.deferredSettle`) until every spawned subagent of the turn
finishes and the follow-up cycle completes, unless a successor prompt hands the turn off or the
user cancels it. `settleClaudeSubagents` therefore acts only for `end_turn` when the prompt was
not transferred to a successor. Async cards started by that prompt and foreground cards resumed
during that prompt get status `completed` and a tool update. Other foreground cards and other stop
reasons leave cards as they are. A newly readable non-empty report replaces the existing result;
a missing report preserves that result.

**Report.** Settlement reads the final report on a bounded best-effort basis:

- `filepath.Base(outputFile)` must equal `<agentId>.output`, so the agent-reported path can only
  name that subagent's file. Symlinks are followed, as the provider's task file is one.
  Only regular files are read, and each read is abandoned after 2 seconds so a stalled
  path cannot delay settlement.
- Read at most the final 256 KiB, parse JSON lines from the end, and take the text blocks of
  the last `type: "assistant"` entry.
- The file format is private to Claude. Any read or parse failure leaves `ResultText` empty and
  logs at debug. Agentctl reads it so that remote executors work without host file access.

**Resume.** A `SendMessage` tool call whose `rawInput.to` equals a recorded `AgentID` increments
`SubagentTaskPayload.ResumeCount`, sets status `running`, and records the current generation for
settlement. Child calls keep nesting through the original `parentToolUseId`. `SendMessage` reports
`to` on an update frame, so the check runs on calls and updates, once per tool call ID.

**Workload settlement and liveness isolation.** Initial prompt-end settlement of an async Claude
subagent (`record.wasAsync && !record.backgroundWorkSettled`) attaches a typed terminal
`streams.WorkloadRunObservation` (`WorkID: record.toolCallID`, `SourceCallID: record.toolCallID`,
`Kind: subagent`, `State: completed`, non-nil `FinishedAt`, and subagent title) on
`AgentEvent.BackgroundWork` and marks `record.backgroundWorkSettled = true`. In the orchestrator,
`recordBackgroundWorkObservationFromToolPayload` prefers `payload.Data.BackgroundWork`, settling
the single durable row to `completed` with `finished_at` set and publishing the committed
projection. Meanwhile, `NormalizedPayload.BackgroundWork` remains unchanged so
`isSubagentPresentationUpdate` continues preventing `trackBackgroundToolUpdate` from mutating
in-memory `turnActivity` (`ActiveSubagentCount`, `foreground_activity`, or prompt admission).
Resume (`SendMessage`) and post-resume re-settlement updates omit `AgentEvent.BackgroundWork` and
stay presentation-only so they never reopen or duplicate durable rows. `buildObservationFromNormalized`
also derives a subagent title fallback (`Description` -> `Name` -> `SubagentType`) when tool title
and name are absent and sets `FinishedAt` on terminal normalized observations so foreground Claude
subagents settle with `finished_at` set as well.

## Native ACP child cancellation

Covers AC-AGENTS-SUBAGENT-LIFECYCLE-007.1 and AC-AGENTS-SUBAGENT-LIFECYCLE-007.2. An `idle`
child state whose background list is reported empty, with stop reason `cancelled`, maps to
tool status `cancelled` in `projectSubagent` and to run state `interrupted` in
`subagentRunState`. An absent background field is unknown: it claims no cancelled status and
leaves the tool status unset. Both mappings are needed: the card reads the tool status and the
job reads the run state. Other stop reasons and children with background work are unchanged.
Replayed frames stay history and emit no event. Process replacement settles the work they
would describe; see [process end](background-work.md).

## Control labels

`GenericPayload.SubagentControl` is a closed set: `wait`, `close`, `message`, `read`, `list`,
`resume`. Dialects set it by exact provider tool name.

| Agent   | Tool                                                             | Value                                           |
| ------- | ---------------------------------------------------------------- | ----------------------------------------------- |
| Codex   | `wait`, `closeAgent`, `sendInput`, `followupTask`, `resumeAgent` | `wait`, `close`, `message`, `message`, `resume` |
| Copilot | `read_agent`, `write_agent`, `list_agents`                       | `read`, `message`, `list`                       |
| Claude  | `SendMessage`, from `_meta.claudeCode.toolName`                  | `message`                                       |

Codex tools also require the validated collaboration input fields, so another tool named `wait`
is untouched. `tool-call-message.tsx` maps the value through `t()` to a label, and falls back
to `prettifyToolTitle`.

## Failure and recovery

All inputs are parsed defensively. A frame that fails recognition keeps its current generic
rendering. Adapter state is process-local: after a restart, an old card keeps its last persisted
status and stops appearing active when no turn is running.

## Persistence

`ResumeCount` is a new optional JSON field in existing message metadata. No schema change.

## Security

`ResultText` is untrusted display content and uses the existing subagent rendering. The output-file
basename check limits which agent-reported path agentctl reads, and the agent already has the same
file access as agentctl.

## Observability

Existing ACP event logging applies. Report-read failures log at debug level.

## Related decisions

- [ACP compatibility dialects](../../../decisions/0044-acp-agent-compatibility-dialects.md)
- [Foreground idle busy signal](../../../decisions/0049-fine-grained-foreground-idle-busy-signal.md)
