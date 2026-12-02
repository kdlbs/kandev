---
status: draft
system: agents
requirements:
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-001
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-002
  - REQ-AGENTS-AGENT-POSTED-MESSAGES-003
---

# Agent Posted Messages System Design

## Purpose and boundaries

Agents owns the `post_message_kandev` built-in MCP tool, its guidance, the
ordering of posted messages in the agent output stream, and the narration kind
on thinking output.

This design uses, but does not own:

- The durable agent delivery journal and its projection into
  `task_session_messages` (Tasks persistence).
- Transcript rendering, search, and sharing of `message` and `thinking` rows
  (Tasks and UI).
- MCP profile capabilities and the built-in package catalog
  ([built-in MCP management](builtin-mcp-management.md)).
- The question flow ([user-question turn boundary](../../tasks/requirements/user-question-turn-boundary.md)).
- The claude-agent-acp wire format (external).

## Requirement mapping

| Requirement | Design section |
| --- | --- |
| `REQ-AGENTS-AGENT-POSTED-MESSAGES-001` | [Components](#components-and-responsibilities), [Data and contracts](#data-and-contracts), [Ordered posting](#ordered-posting), [Failure and recovery](#failure-and-recovery), [Security](#security) |
| `REQ-AGENTS-AGENT-POSTED-MESSAGES-002` | [Agent guidance](#agent-guidance) |
| `REQ-AGENTS-AGENT-POSTED-MESSAGES-003` | [Narration kind](#narration-kind) |

## Why posts go through the agent output stream

The task-session MCP server runs inside agentctl, in the same process as the
agent adapter. `process.Manager.forwardUpdates` is the single consumer that
persists every adapter event into the delivery journal in order. The backend
projects journal events in sequence and assigns `created_at` at projection
time, so stream order becomes transcript order.

A direct backend write, which is how clarification messages are created, can
land before streamed text that is still in the journal. Posting through the
same stream removes that race.

`forwardUpdates` persists each adapter event synchronously through the
manager's ordered delivery writer before it reads the next one. Once the
agent's `post_message_kandev` tool call has been persisted, every earlier agent
event is already in the journal. The post is then persisted through the same
writer, which is also how OpenCode plugin observations join the stream.

## Components and responsibilities

| Component | Responsibility |
| --- | --- |
| Executor profile resolution (`internal/orchestrator/executor`) | Adds `CapabilityPostMessage` wherever it adds `CapabilityUserQuestion`, only when the session's agent profile snapshot has `agent_name = "claude-acp"` (the agent type; `agent_id` is the row UUID). It reconciles the capability again on every launch, including a profile prepared before the session's agent changed, so a switch in either direction adds or removes the tool. `PromptOffersPostMessage` answers prompt sites from the same prepared or retained binding the launch uses. |
| MCP profile (`internal/mcp/profile`) | Defines `CapabilityPostMessage` (`"post-message"`). |
| MCP server tool (`internal/mcp/server`) | Registers `post_message_kandev` when the profile has `CapabilityPostMessage` and the publisher reports durable delivery. The input schema rejects unknown arguments. Uses the Claude-specific `ask_user_question_kandev` wording only in that case. Passes content unchanged to an injected `PostedMessagePublisher` and returns `{message_id}`. Without a publisher, the tool is not registered. |
| agentctl wiring (`cmd/agentctl`) | Passes the process manager as the publisher through a `ServerOption`. |
| Process manager (`internal/agentctl/server/process`) | Owns the ordering barrier, which `forwardUpdates` feeds with every committed event. `PublishPostedMessage` claims a tool call, validates content, persists the post through the ordered delivery writer, and publishes it. It replies after the durable commit. `SettlePostedMessages` holds a question until pending posts are committed and projected. Posting requires a durable delivery journal. |
| Stream event (`internal/agentctl/types/streams`) | A message event with a fresh canonical message ID, a fixed protocol message ID, and posted-message data. |
| Delivery projection (`internal/task/repository/sqlite`) | Keeps the event's canonical ID as the message ID. Copies the route and ordering tags into message metadata. Treats the post as a segment boundary, so later streamed text never joins the row above it. |
| Transcript renderer (`apps/web`) | Renders the posted `message` row through the existing agent-message path. A `post_message` Kandev tool renderer shows a compact, non-expandable row. |
| System prompt (`internal/sysprompt`) | New `IncludePostMessageTool` option for the task context and an equivalent flag for the Office context, set from `PromptOffersPostMessage` at each prompt-building site. When set, the question-tool section uses the Claude wording and adds the `post_message_kandev` entry. Otherwise it is unchanged. |

## Data and contracts

### Tool input

```json
{
  "type": "object",
  "properties": {
    "content": {"type": "string", "description": "Markdown to post verbatim."}
  },
  "required": ["content"],
  "additionalProperties": false
}
```

- `content`: 1 to 32,768 UTF-8 bytes, with at least one non-whitespace
  character. The process manager validates after claiming the call, so a
  rejected call still consumes its own tool call.
- Annotations: not read-only, not destructive, not idempotent.

### Tool result

```json
{"message_id": "<canonical message id>"}
```

### Publisher interface

```go
type PostedMessagePublisher interface {
    PublishPostedMessage(ctx context.Context, content string) (messageID string, err error)
    SettlePostedMessages(ctx context.Context)
    PostedMessagesAvailable() bool
}
```

### Persisted message

| Field | Value |
| --- | --- |
| `id` | Canonical message ID generated by agentctl |
| `author_type` | `agent` |
| `type` | `message` |
| `content` | Submitted content, unchanged |
| `turn_id` | Current turn, resolved by the projection like other stream messages |
| `metadata.posted_via` | `"post_message_kandev"` |
| `metadata.posted_ordering` | `"confirmed"` or `"unconfirmed"` |
| `metadata.durable_delivery`, `delivery_stream_id`, `delivery_sequence` | Existing projection fields |

Kandev does not render either tag. Diagnostics can query them to measure how
often agents post and how often the barrier times out.

## Ordered posting

1. The agent reports text, thinking, and then a `tool_call` for
   `post_message_kandev`. `forwardUpdates` persists each event in order.
2. After `forwardUpdates` persists a top-level tool call whose tool name,
   title, or normalized name is exactly `post_message_kandev` or the
   Kandev-qualified `mcp__kandev__post_message_kandev`, it adds the call to a
   bounded FIFO of unclaimed post calls. Duplicate starts and calls that start
   in a terminal status are not added. A terminal tool update for an unclaimed
   call removes it, so a call rejected before publishing cannot pair with a
   later post. A new prompt generation or a turn's completion or error retires
   every unclaimed call. After a post times out, the next post call in the same
   generation is treated as that post's late call and is not claimable.
3. The agent invokes the MCP tool. `PublishPostedMessage` claims the oldest
   unclaimed post call. If none exists, it waits up to 2 seconds for one.
4. It validates the content, then persists the post event through the ordered
   delivery writer. The event copies the claimed call's session ID, prompt
   generation, and submission ID for turn attribution. `posted_ordering` is
   `confirmed` when a call was claimed and `unconfirmed` after a timeout.
5. After the durable commit it publishes the event and returns the canonical
   message ID. Events the agent reports after the tool returns are persisted
   after the post.

Claude can issue `post_message_kandev` and `ask_user_question_kandev` in one
tool-call batch, and then runs both MCP calls at once. Before it creates a
question, the `ask_user_question_kandev` handler calls `SettlePostedMessages`.
That call first claims the question's own reported tool call, the same way a
post claims its call. The agent reports a batch's tool calls in order, so once
the question's call is observed, every post call before it in the batch has
been observed too, even when the question's MCP call arrives before those
notifications are processed. A question call that ends in a terminal update
without reaching the tool is discarded, and a call that arrives after a timed-out
settle is consumed as that question's orphan. Settling then waits until the
barrier holds no unclaimed post call and no claimed call awaiting its commit.
It then waits until the backend's delivery acknowledgement covers the latest
committed post, which the backend sends only after projection. Concurrent
publishers can commit out of order, so the latest committed position never
moves back on the same stream; a commit on a new stream replaces it after a
stream rotation. The whole wait is bounded by the same 2-second timeout. The question
card therefore follows the posted Markdown
(`AC-AGENTS-AGENT-POSTED-MESSAGES-001.13`). The ask tool call row was reported
before either MCP call ran, so it sorts before the posted Markdown. The chat
groups consecutive tool calls, so this does not change what the user reads.
The guidance also tells the agent to wait for the post result before asking,
so batching is the exception.

The claimed tool call is itself a segment boundary for streamed text, so text
after the post starts a new message row. Text cannot append to a row above the
post.

Expected transcript order for the target workflow:

```text
[agent]         <any text before the call>
[tool activity] Posted message          (compact, no content)
[agent]         <posted Markdown>
[question]      <ask_user_question card>
```

## Narration kind

claude-agent-acp converts SDK `thinking` and `thinking_delta` chunks to
`agent_thought_chunk` with only the text. Kandev's pinned 0.109.0 and the latest
0.113.0 (checked 2026-12-01) both skip `signature_delta` and forward no block
kind, so Kandev cannot detect narration today.

Upstream state on 2026-12-01:

- No claude-agent-acp issue or PR asks to forward the thinking kind or
  signature. Searched issues and PRs for narration, signature, thinking kind,
  thinkingDisplay, summarized, and thought chunk.
- anthropics/claude-code#95764 (narration blocks) and #106043 (summaries
  confuse models) are open.
- A comment on #95764 reports that Claude Code stores narration blocks as
  `thinking` with `thinkingDisplay: "updates"`.

Verified on 2026-12-02 with SDK 0.3.331, the Claude Code build bundled with
claude-agent-acp 0.113.0:

- Claude Code requests `thinking.display: "updates"` by default. In that mode
  the API withholds reasoning text and returns text only for progress-update
  (narration) blocks. The stream frame's `thinking_display` field (marked
  `@internal`) records the display mode Claude Code put in the request, and
  every block in a session carries the same value (965 stored sessions checked:
  854 all `updates`, 111 all `omitted`).
- The API thinking block has only `type`, `thinking`, and `signature`. With
  full summaries on (`summarized`), reasoning and narration arrive with the
  same shape, so neither Claude Code nor claude-agent-acp can tell them apart.
  Only an Anthropic API change could.
- So there is no per-block kind for claude-agent-acp to forward, and no
  upstream request was sent.

The upstream work order was therefore cancelled. A Kandev-only label for the
default `updates` mode, where every thinking row with text is a narration
summary, is tracked as a nice-to-have in kdlbs/kandev#5631.

The design below assumed an explicit kind and is deferred with requirement 003:

- The ACP adapter reads the agreed `_meta` key on `agent_thought_chunk` and maps
  the narration value to a `ThinkingKind` field on the reasoning event. Unknown
  values are ignored.
- The projection stores `metadata.thinking_kind = "narration"` on the thinking
  row. A kind change inside one block starts a new row, so ordinary thinking
  and narration never merge.
- The web thinking renderer shows a localized label for narration, such as
  "Summary: the original text was not delivered", and keeps the text
  expandable. Rows without the kind render unchanged.

Kandev does not decode signatures. If upstream forwards only the raw signature,
the package needs a separate decision before implementation.

## Agent guidance

`post_message_kandev` description:

> Post Markdown to this session's chat as an agent message, verbatim. Use it
> only for text the user must read, such as the explanation behind a
> question. When a question follows, wait for this call's result, then call
> ask_user_question_kandev next with no prose in between. Do not use it for
> routine progress or status updates.

The `ask_user_question_kandev` description replaces "Put full reports, logs,
and repeated conversation outside this call, before it" with: post anything
longer through `post_message_kandev` first, wait for its result, then call the
question tool with no prose in between. The `context` and `context_paragraphs`
argument descriptions stay the same for every agent, to keep tool discovery
small.

`userQuestionSection` in `internal/sysprompt/sysprompt.go` gets a Claude
variant with the same change and a one-line `post_message_kandev(content)`
entry. The entry names the required `content` argument because Claude Code
loads MCP tool schemas lazily: before its first call the agent sees only the
tool name and can guess another argument name. The Office entry names it as
`Required: content.` The variant is no longer than the default section, so the rendered prompt stays
within its recorded budget. The Office context lists `post_message_kandev`
beside `ask_user_question_kandev` when the launch offers it, because Office
agents use only listed tools. Other
agents keep today's tool descriptions and prompt text, because the defect is
specific to the Anthropic API path behind `claude-acp`. `sysprompt_sync_test`
and the instruction budget tests must stay green.

## Failure and recovery

- Validation failure returns a tool error and publishes nothing.
- A barrier timeout posts with `posted_ordering = "unconfirmed"` and a warning
  log.
- A journal commit failure returns a tool error. The manager's existing
  storage-failure path handles the submission. No row appears because the
  projection never sees the event.
- Context cancellation while waiting for a tool call, or before the ordered
  writer admits the event, publishes nothing. Once the writer admits the
  event, its commit is not revocable, as for every agent event. A cancelled
  caller can then get an error for a post that still appears.
- Without a durable delivery journal (a legacy agentctl peer or a Kubernetes
  `emptyDir` runtime) the tool is not registered.
  `TaskSessionPostMessageGuidance` then omits the guidance whenever the
  session has a running execution whose negotiated delivery capability is
  legacy or not durable. The first launch prompt is built before the
  execution exists and follows the MCP profile alone, so on such a runtime it
  can still name the tool; the agent then falls back to the question's
  `context` (`AC-AGENTS-AGENT-POSTED-MESSAGES-002.4`).
- If the agent output stream has stopped, the tool returns an error.
- The tool has no idempotency key. A retry after a lost response can post a
  duplicate. This matches other non-idempotent Kandev tools.

## Persistence

No schema change. The post is an ordinary journal event and message row and
follows existing replay, retention, and backup behavior. Journal replay after a
restart projects it again with the same canonical ID, which stays idempotent.

## Security

- agentctl hosts one MCP server per session. The tool schema has no session or
  task field, and the publisher writes only to its own stream.
- Content renders through the existing chat Markdown renderer, which does not
  enable raw HTML.
- Only `claude-acp` sessions whose profile also has `CapabilityUserQuestion`
  receive `CapabilityPostMessage` and register the tool. The capability comes
  from backend profile resolution, not from the agent.

## Observability

- One debug log per post with session ID, message ID, byte length, and ordering
  result. Content is never logged.
- A warning log for each barrier timeout.
- `metadata.posted_via`, `metadata.posted_ordering`, and
  `metadata.thinking_kind` support counting by session and agent profile.

## Retirement

`post_message_kandev` works around a model API defect. When the defect is
fixed, remove the tool and its guidance.

Trigger: all of the following hold.

- anthropics/claude-code#95764 is closed as fixed.
- On the pinned claude-agent-acp version, an `/acp-debug` capture of
  Claude Opus 5.5 shows prose written before a tool call arriving as
  `agent_message_chunk`, not as a thinking block.
- Narration counts from `metadata.thinking_kind`, when available, stay at zero
  for supported Claude models.

Removal steps:

1. Remove the tool registration, `PostedMessagePublisher`, the agentctl barrier
   and publish channel, and the catalog entry.
2. Remove `CapabilityPostMessage`, the Claude variants of the
   `ask_user_question_kandev` description and question-tool prompt section, the
   `IncludePostMessageTool` option, and the `post_message_kandev` entry.
3. Keep the `posted_via` and `posted_ordering` projection mapping only if
   journal replay can still contain post events. Otherwise remove it.
4. Keep the compact `post_message` renderer so historical tool rows do not fall
   back to the generic renderer, which would repeat the content.
5. Mark this design and its requirements superseded and update public docs.

No data migration is needed. Posted messages are ordinary agent `message` rows
and keep rendering after removal.

Narration labelling (requirement 003) stays. It is dormant when no narration
blocks arrive, and it remains useful if the fix marks summaries rather than
removing them.

All posting logic lives in new files plus one registration line, one prompt
entry, and one select case in `forwardUpdates`, so removal stays small.

## Related decisions

- None. The design reuses the delivery journal and MCP boundaries.
