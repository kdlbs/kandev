---
status: draft
system: agents
created: 2026-12-01
owners:
  - kandev
---

# Agent Posted Messages Requirements

## Overview

Some model APIs replace prose that an agent writes before a tool call with a
short server-written summary. Claude Opus 5.5 returns that summary as a
`thinking` block, so Kandev shows it as Thinking and the original text never
reaches the operator. Text placed directly before `ask_user_question_kandev`
is lost most often, so the operator answers a question whose explanation they
never saw. Tool arguments always arrive verbatim.

Kandev therefore gives agents a tool that posts Markdown to the calling
session's chat as an ordinary agent message, in order with the rest of the
agent's output. When the agent integration identifies a summary block, Kandev
also tells the operator that the original text was not delivered.

Agents owns this contract because it is part of the agent-facing built-in MCP
surface and of agent output normalization. Tasks and Office consume the
resulting messages through their existing transcripts.

Source: [kdlbs/kandev#5612](https://github.com/kdlbs/kandev/issues/5612) and
upstream report anthropics/claude-code#95764.

## Terminology

- **Posted message:** An agent message that a tool call writes to the chat,
  instead of the agent's streamed prose.
- **Calling session:** The task session bound to the MCP server that receives
  the tool call.
- **Agent output stream:** The ordered sequence of text, thinking, and tool
  events that Kandev records for one agent session.
- **Route tag:** Message metadata that records that a message reached the chat
  through the posting tool.
- **Narration block:** A thinking block whose text the model API wrote as a
  summary of agent prose it did not deliver.

## Requirements

### REQ-AGENTS-AGENT-POSTED-MESSAGES-001: Post an agent message through a tool

**Intent:** Text that the operator must read reaches the chat verbatim and in
order, whatever the model API does to prose between tool calls.

**User story:** As an operator, I want the explanation an agent writes before a
question to appear in the chat exactly as written and in the right place, so
that I can answer the question with the context the agent intended.

#### Acceptance criteria

- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.1:** When a Claude ACP agent
  (`claude-acp`) whose MCP process can ask operator questions calls `post_message_kandev` with Markdown
  content, the system shall append one agent message with that content to the
  calling session's chat and return its message ID.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.2:** The posted message shall store the
  submitted content byte for byte. Kandev shall not trim, summarize, or rewrite
  it.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.3:** The posted message shall render,
  live and after reload, with the same Markdown presentation as streamed agent
  text on desktop and phone. Transcript search, shared-task artifacts, and
  `get_task_conversation_kandev` shall treat it as ordinary agent text.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.4:** The posted message shall carry a
  route tag in its metadata that identifies `post_message_kandev` as the
  delivery route, and an ordering tag that records whether the ordering barrier
  in 001.10 was confirmed or timed out. Neither tag shall change how the message
  renders.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.5:** The posted message shall belong to
  the calling session's current turn. The tool shall accept no caller-selected
  task or session and shall never post to another session.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.6:** When the content is empty, contains
  only whitespace, or exceeds 32 KiB of UTF-8, the tool shall return a
  validation error and create no message.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.7:** Posting a message shall not end the
  turn, request operator input, move the task between workflow steps, or start
  a queued message.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.8:** The tool call itself shall appear
  only as compact tool activity that does not repeat the posted content.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.9:** Only sessions whose agent is
  `claude-acp` and whose MCP profile offers `ask_user_question_kandev` shall
  advertise `post_message_kandev`. Sessions of every other agent, profiles
  without the question tool, and runtimes without durable agent output shall
  neither list nor accept it. A session whose agent changes before launch
  shall gain or lose the tool to match its new agent.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.10:** The posted message shall enter the
  agent output stream after every text, thinking, and tool event that the agent
  reported before the matching `post_message_kandev` tool call, and before any
  event the agent reports after that call returns. The transcript order shall
  match the stream order live, after reload, and after restart.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.11:** When the agent has not reported
  the matching tool call within a bounded wait, the system shall still post the
  message, set the ordering tag to unconfirmed, and log the timeout. The
  call-relative order in 001.10 then does not apply: the message enters the
  stream after every event committed before the wait ended, and before every
  later event. The transcript keeps that order live, after reload, and after
  restart.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.12:** The tool shall report success only
  after the message is committed to durable agent output. When the commit fails,
  the tool shall return an error and no message shall appear.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-001.13:** When the agent reports a
  `post_message_kandev` call and an `ask_user_question_kandev` call in one
  batch, the question shall not be created until the posted message is
  committed, or until a bounded wait passes. The posted message shall appear
  before the question card.

### REQ-AGENTS-AGENT-POSTED-MESSAGES-002: Route pre-question context through verbatim channels

**Intent:** Agents put text the operator needs before answering into a channel
that arrives verbatim, not into prose before the question call.

**User story:** As an operator, I want agents to deliver their explanation
through a channel that survives narration summaries, so that every question
arrives with its context.

#### Acceptance criteria

- **AC-AGENTS-AGENT-POSTED-MESSAGES-002.1:** The `ask_user_question_kandev`
  tool description and the task system prompt shall direct agents to send
  longer pre-question material through `post_message_kandev` and to keep short
  background in the question's context. They shall not tell agents to put that
  material in prose before the call. The `context` and `context_paragraphs`
  argument descriptions carry no placement guidance for any agent. This guidance shall be included by
  default, with no opt-in, in every session that offers `post_message_kandev`.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-002.4:** Sessions that do not offer
  `post_message_kandev` shall receive no reference to it in tool descriptions
  or the system prompt, except on a session's first launch prompt before its
  execution exists to report delivery durability. Once a session's execution
  reports that it has no durable agent output, its later prompts shall not
  name the tool; on that first launch prompt the agent falls back to the
  question's context.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-002.2:** The `post_message_kandev`
  description and system-prompt entry shall limit the tool to text the operator
  must read, shall direct agents to call `ask_user_question_kandev` next with no
  prose in between when a question follows, and shall discourage routine
  progress or status updates.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-002.3:** The added guidance shall stay
  within the existing system-prompt instruction budget checks.

### REQ-AGENTS-AGENT-POSTED-MESSAGES-003: Identify narration blocks

> Deferred (2026-12-02): the explicit per-block kind these criteria assume does
> not exist upstream. Narration labelling is tracked as a nice-to-have in
> kdlbs/kandev#5631.

**Intent:** The operator can tell a server-written summary apart from the
agent's own reasoning and knows that the original text was not delivered.

**User story:** As an operator, I want summary blocks labelled as summaries of
undelivered text, so that I know to ask for the original instead of trusting a
one-line summary.

**Dependency:** claude-agent-acp 0.109.0 (pinned) and 0.113.0 forward only thinking text and drop
the block signature and kind. This requirement takes effect only when the
agent integration reports the block kind (see the plan's upstream work order).

#### Acceptance criteria

- **AC-AGENTS-AGENT-POSTED-MESSAGES-003.1:** When the agent integration reports
  that a thinking block is a narration block, the system shall record that kind
  on the stored thinking message.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-003.2:** A narration thinking message shall
  render, live and after reload on desktop and phone, with a localized label
  stating that it is a summary and that the original text was not delivered.
  Its text shall stay available.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-003.3:** When the kind is absent or
  unrecognized, the thinking message shall render as ordinary Thinking. Kandev
  shall never label a block as narration without an explicit kind from the
  integration.
- **AC-AGENTS-AGENT-POSTED-MESSAGES-003.4:** Narration kind shall be visible in
  stored metadata so diagnostics can count narration blocks per session and
  agent profile.

## Out of scope

- Recovering the original prose behind a narration block.
- Decoding undocumented signature formats inside Kandev.
- Reading agent CLI transcript files from the executor filesystem.
- Posting to another task, another session, or a parent task. Cross-task
  messaging remains `message_task_kandev`.
- Attachments, rich-output components, or editing and deleting posted messages.
- A user-visible indicator of the route or ordering tags.
