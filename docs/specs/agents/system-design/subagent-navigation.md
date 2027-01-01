---
status: current
system: agents
requirements:
  - REQ-AGENTS-SUBAGENT-NAVIGATION-001
  - REQ-AGENTS-SUBAGENT-NAVIGATION-002
  - REQ-AGENTS-SUBAGENT-NAVIGATION-003
  - REQ-AGENTS-SUBAGENT-NAVIGATION-004
  - REQ-AGENTS-SUBAGENT-NAVIGATION-005
created: 2026-12-30
owners:
  - kandev
---

# Subagent Navigation System Design

## Context and boundaries

Kandev normalizes each provider's subagent frames into a `subagent_task`
message and stores one row per launch in `task_session_subagents`. Child
messages carry `parent_tool_call_id`. Background workloads exist for only some
providers, so they cannot be the list of agents. This design reads the stored
launches as that list and uses workloads only for state and controls.

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-SUBAGENT-NAVIGATION-001` | [Chip and summary](#chip-and-summary) |
| `REQ-AGENTS-SUBAGENT-NAVIGATION-002` | [Chat row](#chat-row) |
| `REQ-AGENTS-SUBAGENT-NAVIGATION-003` | [Agent details](#agent-details) |
| `REQ-AGENTS-SUBAGENT-NAVIGATION-004` | [Agents panel](#agents-panel) |
| `REQ-AGENTS-SUBAGENT-NAVIGATION-005` | [Agent roster](#agent-roster), [Provider coverage](#provider-coverage) |

## Agent roster

### Read contract

`GET /api/v1/task-sessions/:id/subagents` returns every running or unsettled
launch and the newest 100 settled ones. The task service authorizes the
session, reads `ListSubagentContextsBySession`, and joins each launch to its
card message through the existing tool-call index. Each row contains:

| Field | Meaning |
| --- | --- |
| `tool_call_id`, `parent_tool_call_id` | Identity and nesting. `tool_call_id` is the key. |
| `source_message_id` | Card message, used to show the launch position. |
| `turn_id` | Turn that holds the card. |
| `title`, `subagent_type`, `model`, `total_tokens`, `tool_use_count`, `duration_ms` | Reported metadata. Absent stays absent. |
| `agent_id`, `child_session_id` | Match keys for workloads. |
| `tool_status`, `agent_status`, `is_async` | Reported evidence for state. |
| `observed_at`, `settled_at`, `updated_at` | Order and elapsed time. |
| `result_preview`, `has_details` | First nonempty result line up to 200 characters, and whether details exist. |
| `waiting` | The agent has a pending permission request that the user must answer. |

When executions reuse a tool call ID, the latest observation represents it. A
row with no status, outcome or settle time, which a resume replay produces, never
replaces a row that has one.

`GET /api/v1/task-sessions/:id/subagents/:callId/messages` returns the card
message and a page of its direct children, newest page first, with the existing
message DTO and `before`/`limit` cursor. It filters on `parent_tool_call_id`
inside the session index and rehydrates externally stored payloads. No table
or column is added. A call ID outside the session returns not found.

Two indexes on the message table, one on `parent_tool_call_id` and one partial
index on permission requests, keep the roster reads that run on every update
from scanning the transcript.

An agent view can open a launch that the list no longer holds, or when the list
read fails. It then describes the agent from the `card` of the message read.

After a successful `RecordSubagentContext` write, the task service publishes
`session.subagent.updated` with the same row. It is routed to subscribers of
that session like `session.background_work.updated`. It publishes the row again
when a permission request of that agent is added or settled. A publish failure
does not affect the message write. The client reads the list again after it reconnects.

### State

The web client holds roster rows per session and derives state in one pure
function, used by the row, chip, panel and details:

1. A matching subagent workload decides: running, waiting, completed, failed,
   interrupted (shown as stopped) or unknown. An ended or unknown workload does
   not retract an outcome that the launch reported.
2. Otherwise a detached launch without an outcome is started.
3. Otherwise a terminal `tool_status` gives completed, failed or stopped.
4. Otherwise the agent is running while the turn that holds its launch is
   active, including a turn paused on a request for the user, or while its row
   has `waiting` set. A later turn does not revive it. It is unknown in every
   other case.
5. A running agent whose row has `waiting` set is waiting. The server reports it
   because a hidden chat stops updating its own messages.

A workload matches on source call ID, agent ID or child session ID. These are
the rules of `matchSubagentContext`. A subagent workload with no stored launch
still produces one entry. The chip counts running and waiting agents.

A resumed ACP v2 child can run again after its launch row settled. Its workload
state takes precedence, which keeps the list correct.

## Provider coverage

| Provider path | Identity | Messages | Outcome | Change |
| --- | --- | --- | --- | --- |
| Claude, ACP v1 | Task tool call | Yes | Yes, including detached | None |
| Codex, ACP v1 extension | Thread relation | Yes, when the thread streams | Yes | None |
| Codex, native app server | Thread relation | No | Yes | None |
| OpenCode | Child session | Yes | Yes | None |
| Copilot, Auggie | Agent or tool call | Copilot yes, Auggie result only | Yes | None |
| Cursor | Child task | No | Yes | None |
| Any agent on ACP v2 | `subagent_update` | Yes | Idle or running only | Record the child session ID |
| Grok, ACP v1 extension | Child session | Yes | Yes, including detached | New dialect mapping |
| Antigravity, ACP v1 | Tool call | No | Launch only | New dialect mapping |

Captures on 2026-12-30 used Grok 2.0.25 and Antigravity ACP Server 1.6.4. Both
select ACP v1 even when v2 is offered. Neither sends the standard v1
`subagent_update`, with or without the client capability. Claude and Codex
implement that update, but their current v1 mappings already provide the same
data, so Kandev does not advertise the capability on v1.

`projectSubagent` in the ACP v2 adapter sets `ChildSessionID` on its payload so
that a child without a launch reference still matches its workload.

### Grok

A launch is a tool call whose `_meta["x.ai/tool"].name` is `spawn_subagent`.
The adapter also accepts the `_x.ai/session_notification` extension for the
`subagent_spawned` and `subagent_finished` updates only.

- The child's first `user_message_chunk` carries `_meta.taskCallId`, which binds
  its session to the launch card. The spawn event has no call ID, so frames that
  arrive between the two wait in a small bounded buffer.
- Updates from a bound child use the root session ID and the card's
  `ParentToolCallID`. The echoed prompt, usage, title, mode and command updates
  of a child are dropped.
- Updates from any other session ID are dropped with a diagnostic. Before this
  change they entered the main conversation.
- A completed launch call is an outcome only when `rawOutput.type` is
  `SubagentCompleted`. Any other completed launch is detached, whatever its
  `run_in_background` input says.
- Spawn and finish events emit a subagent workload with transcript support. The
  finish event supplies the outcome, result, duration and tool count. A zero
  token count is treated as unreported. An unrecognized status is unknown.
- A background child can finish after the parent turn ends. Its finish event is
  accepted then, and Grok starts a follow-up turn on its own.

### Antigravity

A launch is a tool call named `invoke_subagent`. Its input supplies the role,
type and prompt. The call completes when the agent starts, so the adapter marks
it as a detached launch. No later frame reports the agent's messages or outcome.

## Chip and summary

`BackgroundWorkChip` and its `SummarySurface` remain the owner. They receive
the derived agents and the workloads that are not subagents.
`summarizeBackgroundWork` keeps command-wait text for the background segment.

The chip has two segments: running agents and background work. A failure adds
neither a segment nor visibility, so the chip leaves when nothing runs and no
command wait exists. No failure is discarded: stored launches keep an agent's
state and workload history keeps a job's state, exit code and output.

A command wait is different, because its result explains why the session is
paused. `summarizeBackgroundWork` supplies that result as the background
segment. When a wait covers only subagents and no agent runs, the segment uses
the result of the whole wait instead of a zero count. The segment uses the
standard activity icon. `selectSummaryAgents` still uses the newest user message
to choose recent agents for the open summary.

The background work overview also stops listing subagents, because the Agents
list owns them. A saved background tab for a subagent renders agent details.

## Chat row

`ToolSubagentMessage` becomes one native button with a fixed line height. The
latest step comes from the newest loaded child message; when none is loaded it
is omitted. The finished row uses `firstResultLine`. `stripSubagentTypePrefix`
remains. Metadata chips, prompt and nested messages move to details. Pending
permissions and questions of descendants render as siblings below the button
through the existing message renderers. A permission request stores the
`parent_tool_call_id` of the tool call that needs it, because the chat timeline
omits child tool calls. The server uses it to report the waiting state. The
client uses it to place the request and to include it in the agent's own
messages. The row of a direct agent renders its request. A nested agent has no
chat row, so its request is a chat item moved below the outermost agent's row.

Search results and Show in chat can target a message that has no chat row. The
timeline read returns the target's ancestry in `path`. The row of the outermost
agent on that path stands for the target, so navigation scrolls to and
highlights that row.

## Agent details

`AgentDetailPanel` renders one agent from the message endpoint merged with live
session messages by message ID. OpenCode streams child text as workload output
instead of messages, so that text is rendered as the agent's prose when a
matched workload has output. It uses the chat message adapters, so tools,
diffs and nested agents look the same. It does not use the terminal output
viewer. The desktop panel is a Dockview component with ID
`subagent:<session>:<tool call>` opened through the existing side-panel action
in the center group. Show in chat uses `scrollTranscriptToMessage`. Stop uses
the matched workload's capability and the existing workload action.

Phone and coarse-pointer tablet layouts present the same content through the
background work mobile surface with its Back stack.

## Agents panel

The `subagents` Dockview component is one instance per workbench and follows
the active session. `useSyncAgentsPanel` follows `dockview-todo-panel-sync.ts`:
it waits for settings and roster loading, adds an inactive tab to
`RIGHT_TOP_GROUP`, and does nothing during restore, maximize or when that group
is absent. It records automatic presence and user closure per session in
browser session storage, with the other panel state in `lib/local-storage.ts`. Programmatic
removal is not recorded as a user closure.

Where the chat has no panels, such as the task preview, View all opens the same
list in a drawer: on the right on desktop and at the bottom on a phone.

The panel is fixed and restorable but is not a reusable layout placement.

## Failure and recovery

- A roster read that starts before the session subscription is ready can miss an
  update. When the subscription becomes ready, the client reads again after any
  running read ends. Views share that read. The newer `updated_at` wins when a
  list row and a live row differ.
- A failed roster read keeps previous rows and offers Retry in the panel.
  The chat row still works from its message.
- A failed page read keeps loaded messages and offers Retry.
- Rows arriving out of order are resolved by `updated_at`.
- Details read their newest page again when the session stream recovers, because
  a permission answer reaches the client through that recovery.
- A failed launch shows the provider's error text as its result.
- After an agent process ends without outcomes, open launches become unknown.

## Security

Both reads use `AuthorizeSessionAccess`. Child content is rendered by the same
sanitizing message components as the chat. Provider captures are sanitized
before they become fixtures: no prompts, paths, account data or tokens.

## Observability

Existing `subagent_context_total` counters cover writes. Dropped child
notifications log one bounded diagnostic with agent ID and count, no content.
