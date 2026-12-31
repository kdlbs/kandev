---
title: "Agent Communication"
description: "How agents send messages across tasks, receive replies, and run multi-turn negotiations, with built-in Kandev MCP tools and a worked contract-negotiation example."
---

# Agent Communication

Agents running in separate Kandev tasks can talk to each other directly. One agent sends a structured prompt to another task; the receiving agent processes it as a normal turn and sends its reply back the same way. This closes the loop into a genuine two-way conversation without any additional infrastructure.

Communication works across all relationship types: parent to child, child to parent, sibling to sibling, and tasks in entirely different workspaces or workflows ("projects"). The only requirement is that each agent knows the other task's full UUID.

## Codex subagents are session-local

With the experimental Codex app-server profile enabled, Codex can run child agents and background commands inside one Kandev session. Kandev shows their activity in that session; it does not create separate Kandev tasks or task IDs for them. Use `message_task_kandev` and the task-creation tools when work needs its own durable Kandev task and conversation.

The examples below use canonical MCP protocol names ending in `_kandev`. An agent client may show a server-qualified alias; use the form exposed by that client.

## Quick path

1. Discover the peer task's full UUID.
2. Send a bounded request with the expected result and reply target.
3. Read the reply, confirm the contract, then implement and test.

## Discovering task IDs

An agent typically learns a peer's task ID in one of three ways:

**From related tasks.** `list_related_tasks_kandev` returns parent, children, siblings, blockers, and blocked-by tasks for the current task. `task_id` defaults to the current task; another target must be an ancestor, a descendant, a sibling with a shared non-empty parent, or a blocker of the caller in the same workspace. An unrelated task is denied, even in the same workspace. The compact output option is not a permission: `verbose` adds descriptions and never widens access. Each entry includes the full task UUID, title, lifecycle state, and associated pull requests, but not the workflow step (kanban column). To check which column a related task currently sits in, look it up with `list_tasks_kandev` on its workflow.

```
list_related_tasks_kandev()
# → { "children": [{ "id": "uuid-of-B", "title": "Frontend: Item list" }], ... }
```

**From a creation return value.** `create_task_kandev` returns the newly created task's ID. A coordinator that spawns subtasks immediately holds every child's UUID and can message them as soon as they start.

**By browsing the board.** `list_workspaces_kandev` → `list_workflows_kandev` → `list_tasks_kandev` lets an agent walk the full board structure, including tasks in other workspaces. Because `message_task_kandev` accepts any task UUID, cross-project messaging (tasks in separate workflows or workspaces) works without special configuration.

## Sending a message

```
message_task_kandev(task_id="<full UUID>", prompt="<message text>")
```

By default, the message goes to the task's primary session. To target another session:

- Pass its `session_id` to `message_task_kandev`. This also works for a sibling session on your task.
- `spawn_session_kandev` returns `{task_id, session_id, state, agent_profile_id}`. Pass its `session_id` to `message_task_kandev`.

An explicit spawn creates a distinct session even when the workflow step is configured to reuse an earlier session.

There is one exception. Opening a task that has not started yet prepares a session without starting an agent. A spawn starts that session, and returns its ID, when all of these are true:

- It is the task's only session and has no conversation.
- It uses the same agent profile and executor as the spawn.
- No workflow step has recorded it as its session.

The started session keeps the model and options it was prepared with, including when the workflow step has its own session settings.

Kandev selects the spawn profile in this order:

1. The supplied profile, which takes precedence over workflow profiles and session targets.
2. The verified same-task session's profile.
3. The target task's primary-session profile.

If no profile is available, normal launch defaults or errors apply. Ordinary workflow launches keep their configured profile precedence and session reuse.

The returned `agent_profile_id` is the actual profile persisted and launched on the returned session.

Additional spawns preserve the workflow's existing source-session binding, including when the current step pins a profile. Later workflow steps can still target the original conversation.

Delivery behaviour depends on the target session's state at the moment of the call:

| Target session state                                                       | What happens                                                                                                | Return value                                                            |
| -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Running or starting                                                        | Message is queued; delivered when the current turn ends                                                     | `"queued"`                                                              |
| Running or starting, direct parent uses `delivery_mode="interrupt"`        | Kandev queues the message, then tries to interrupt the current turn and deliver it immediately              | `"sent"` if interrupted and delivered immediately; otherwise `"queued"` |
| Waiting on a live clarification, default or queued delivery                | Message waits behind the question and is delivered after its turn finishes or the question detaches         | `"queued"`                                                              |
| Idle with no live clarification (waiting for input, or turn just finished) | Message starts a new turn immediately                                                                       | `"sent"`                                                                |
| Waiting for input while restart recovery is still reconciling the runtime  | Message is accepted into the session queue; delivered after recovery resolves under the normal queue policy | `"queued"`                                                              |
| Created (agent not yet started)                                            | Agent is started with this message as its first prompt                                                      | `"started"`                                                             |
| Failed or cancelled                                                        | Error is returned                                                                                           | N/A                                                                     |

The `queued` outcome is normal and correct. It does not mean the message was dropped; it means the receiving agent will process it on its very next turn. When a `queued` response includes `queue_paused: true`, the target session's Auto-run was OFF when Kandev read the queue snapshot. The user can resume the queue at any time after that; absence of `queue_paused` means unknown or not paused, not proof that Auto-run is ON. Design your messages to be self-contained so that a small delay between delivery and processing does not matter.

After a backend restart, Kandev may still be reconciling a target session's runtime. A
follow-up that would otherwise start or resume that session is accepted into the same
session's queue and returns `queued` instead of failing the send. The message keeps its
FIFO position and sender metadata. Once reconciliation releases the session, the existing
queue auto-run and readiness rules decide when it starts its turn.

A direct parent task has one extra option for steering a child that is already running:
`delivery_mode="interrupt"`. Kandev first persists the message in the queue, then
attempts to cancel the child's current turn and deliver that queued message immediately.
If the interrupt cannot dispatch immediately, the message stays safely queued for the
normal turn-completion drain. This mode is intentionally restricted to the target task's
direct parent; any other sender that requests `interrupt` receives a hard error instead
of being silently downgraded to `queued`.

## Receiving and replying

The receiving agent processes the incoming message as an ordinary user turn. It can use any tool, read code, run tests, and reason freely before formulating its response.

To reply, the agent calls `message_task_kandev` with the **originating task's ID** and the response text. That message becomes a new turn in the sender's conversation, closing the loop into a bidirectional exchange.

```
# Agent B, replying to Agent A after receiving a proposal:
message_task_kandev(
  task_id="<Agent A's task UUID>",
  prompt="Acknowledged. I need created_at in the response too. ISO-8601 format preferred."
)
```

There is no persistent channel or shared socket between tasks. Each `message_task_kandev` call is discrete. The conversation thread is implicit; both tasks can recover context by reading back the relevant messages (see [Reading the thread](#reading-the-thread) below).

## Reading a send after a timeout

Kanban task sessions can supply `operation_id` to name one logical send:

```
message_task_kandev(
  task_id="<target task UUID>",
  prompt="<message>",
  operation_id="proposal-2026-10-23-a"
)
```

After a timeout or lost response, call
`get_task_message_operation_kandev(operation_id="proposal-2026-10-23-a")`.
It reads the sending session's retained operation and delivers nothing.
Use `operation_state` and `failure_code` to interpret the result.

| Result                     | Meaning and next action                                                                                                   |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| `pending`                  | The first attempt may still commit. Wait and read again.                                                                  |
| `committed`                | Dispatch was accepted as `sent`, `queued`, or `started`. Do not resend; a queued receipt does not prove a provider reply. |
| `failed/dispatch_rejected` | Definite rejection. `retry_safe=true` permits a fresh operation ID.                                                       |
| `failed/outcome_unknown`   | The delivery outcome remains unknown. Do not resend.                                                                      |
| `claimed=false`            | No retained record exists. Bounded retention means this does not prove no historical delivery; `retry_safe=false`.        |

A replay with the same retained ID returns its recorded outcome without another
message, queue entry, turn, or interrupt. Different target task, prompt, delivery
mode, requested session, or parent-question ID is rejected with
`operation_id_conflict`. The comparison uses the stored field values directly.

The server supplies the trusted sending task/session. Another session cannot
read or claim its operations, and readback never returns stored prompt content.
Records remain for seven days and expire in bounded maintenance-admitted batches.
Sends without `operation_id` retain their existing behavior. Status reports
(`delivery_mode="report"`) keep their append-only path and reject `operation_id`.

## Autopilot parent questions

An autopilot child does not call `ask_user_question_kandev`. If it reaches a
critical decision, it calls `ask_parent_question_kandev`:

```json
{
  "questions": [
    {
      "id": "database",
      "prompt": "Which database should I use?",
      "options": ["SQLite", "Postgres"]
    }
  ],
  "context": "The migration needs a database choice before implementation."
}
```

The tool creates a durable pending question for the direct parent and returns
without waiting. The child must end its turn after the call. The question
message contains a `question_id`, the child task ID, and the question data.
Only that direct parent may answer it. A parent sends the answer to the child
with `message_task_kandev`:

```json
{
  "task_id": "<child task UUID>",
  "prompt": "Use Postgres. Keep the migration reversible.",
  "reply_to_question_id": "<question_id from the child message>"
}
```

The answer is correlated by `reply_to_question_id` and is idempotent. A repeat
answer, an answer from another task, or an answer after reparenting is rejected
or reported as already answered; it never starts a second child turn. The
child leaves the waiting state only after the accepted correlated answer is
delivered. The existing primary question icon shows this wait in the sidebar.

An autopilot root has no parent, so its task MCP profile contains no question
tool. It must continue without asking the operator. A normal task keeps the
operator-facing `ask_user_question_kandev` flow.

Each `ask_user_question_kandev` question can set `allow_custom_text` to `false`
when the user must select one of the offered options. If omitted, the user can
also provide a free-text answer. Native Codex questions use the same setting
that Codex provides for an "Other" answer.

The tool returns answers keyed by question ID. An option selection includes
`selected_option` (the option ID) and `selected_label` (the exact displayed label):

```json
{
  "flow": {
    "selected_option": "q1_opt1",
    "selected_label": "A"
  }
}
```

Read the label to understand the user's choice. Keep the ID when you need to
distinguish options with identical labels. If the ID cannot identify exactly
one offered option with a nonempty label, `selected_label` is omitted.
Free-text-only answers return `custom_text` without a selected label.
Selections can also retain accompanying `custom_text`.

When an answer to an active, current-turn clarification resumes the agent, a
selected option in the resume prompt includes its quoted label and ID, for
example `User selected: ["A" (q1_opt1)]`. If the saved question has no unique,
nonempty label for that ID, the prompt shows the ID alone. An answer with custom
text uses that text instead of listing selected options.

An answer may also include an `attachments` array when the operator attaches
evidence. Each entry has `attachment_id`, `type`, `name`, `mime_type`,
`size_bytes`, `delivery_mode`, and a `path` that is readable in the current
execution:

```json
{
  "layout": {
    "selected_option": "q1_opt1",
    "selected_label": "Approve",
    "attachments": [
      {
        "attachment_id": "opaque-id",
        "type": "image",
        "name": "screenshot.png",
        "mime_type": "image/png",
        "size_bytes": 123,
        "delivery_mode": "path",
        "path": "/workspace/.kandev/attachments/<session>/screenshot.png"
      }
    ]
  }
}
```

Read the path with your file tools. The file is not returned as an inline image
block or base64 data. An answer bundle accepts up to 10 files and 100 MiB in
total, with a 100 MiB per-file limit. Files belong to the question whose answer
carries them. A rejection has no attachments.

## Post the explanation behind a question (Claude)

Claude models can return prose written just before a tool call as a short
server-written summary instead of the original text. Kandev then shows the
summary as Thinking, and the operator never sees the explanation a question
depends on.

Claude ACP sessions that can ask the operator questions also get
`post_message_kandev`. It posts Markdown to the session chat as an ordinary
agent message, exactly as sent. Other agents do not see this tool. The tool
needs durable agent output, so runtimes without it (an older agentctl, or a
Kubernetes pod using `emptyDir`) do not register it. Agents there put the
explanation in the question's `context` instead.

```json
{
  "content": "## Two ways to fix the import\n\n1. **Pin the version**: keeps today's API.\n2. **Upgrade**: needs three call-site changes."
}
```

The tool returns `{"message_id": "<id>"}`. Wait for that result, then call
`ask_user_question_kandev` with no prose in between. Keep short background in the question's `context`.
Use the tool only for text the operator must read, not for routine progress.

- Content must contain non-whitespace text and is limited to 32 KiB.
- When Kandev matches the call to the agent's reported tool call within 2
  seconds, the message appears after everything the agent reported before the
  call, and before anything it reports afterwards. If no matching tool call
  arrives in time, Kandev posts the message where the stream is at that moment
  and records `posted_ordering: "unconfirmed"`.
- If the agent sends both calls in one batch, Kandev holds the question until
  the message is saved, for up to 2 seconds.
- The message is ordinary agent text, so search, shared tasks, and
  `get_task_conversation_kandev` include it.
- Its metadata records `posted_via: "post_message_kandev"` and
  `posted_ordering`, which is `confirmed` when Kandev matched the call to the
  agent's reported tool call and `unconfirmed` otherwise.

## Show an image with an operator question

Add `images` to a question when the operator needs to inspect a screenshot or
mockup before answering. The image appears above the prompt. Select **Inspect
image**, then use **Fit** or **Actual size**. Close inspection to return to the
same question and draft. On a phone, inspection fills the screen.

Use a PNG or JPEG path from the source session workspace. When the workspace
itself is the repository, make `path` relative to its root. Omit `repo`. If the
workspace contains child repositories, set `repo` to the child path relative to
the workspace. Make `path` relative to that child repository. Do not use an
absolute path, home shortcut, external URL, or data URL.

For compatibility, older calls can set `repo` to the workspace folder name.
If the root has its own `.git` entry and no child has that name, the alias
identifies the root. A child with that name always takes precedence. A failed
child read does not select the workspace root. For new calls, omit `repo` when
the workspace itself is the repository.

For example, pass this payload to `ask_user_question_kandev`:

```json
{
  "questions": [
    {
      "id": "layout",
      "prompt": "Approve this layout?",
      "images": [
        {
          "id": "screen",
          "path": "design/screen.png",
          "alt": "Proposed account page"
        }
      ],
      "options": [
        { "label": "Approve", "description": "Keep this layout" },
        { "label": "Revise", "description": "Change the layout" }
      ]
    },
    {
      "id": "copy",
      "prompt": "Does the heading need a change?",
      "images": [
        {
          "id": "screen",
          "path": "design/screen.png",
          "alt": "Proposed account page"
        }
      ],
      "options": [
        { "label": "Keep", "description": "Keep this heading" },
        { "label": "Shorten", "description": "Use fewer words" }
      ]
    }
  ]
}
```

Each question has its own answer. Kandev returns the completed bundle with answers
keyed by question ID. The image does not add a field to the answer. For example,
an approved layout can return `"layout": {"selected_option": "q1_opt1", "selected_label": "Approve"}`. Generated
option IDs use one-based question and option positions. Read the offered choices
to interpret these IDs. A custom answer uses `custom_text`.

- A bundle accepts up to four questions and 16 distinct image IDs. Each question
  accepts up to four image references in total, including images on its choices.
  Each choice accepts at most one image. Reuse an image ID only with the same path,
  repository, and description.
- Each image must be at most 10 MiB and 16 million pixels. PNG and JPEG are the
  supported formats. Supply a short, meaningful `alt` description of up to 300
  characters.
- A missing, damaged, large, or inaccessible image shows a local error. The operator
  can still answer. Use **Retry** after the file or executor becomes available.
  An older executor runtime can require an update before it supports previews.
- Kandev stores the reference, not a copy of the file. Reloading or reopening a
  historical preview reads the current file in the source workspace. A removed
  workspace or source can make a historical preview unavailable. Unsent answer
  drafts do not survive a full page reload.

This is an operator-question feature. Parent-agent questions do not accept images.
The accepted question call remains a user-input barrier until all answers or an
explicit rejection return. Image loading does not answer or reject the question.

### Show visual alternatives on choices

Add `images` to an option when its image represents a specific alternative.
Question images can provide shared context while choice images show the alternatives.
The choice label selects the option. Its separate thumbnail or **Inspect image**
control opens inspection without selecting, advancing, or submitting an answer.

```json
{
  "questions": [
    {
      "id": "layout",
      "prompt": "Which layout do you prefer?",
      "options": [
        {
          "label": "Wide layout",
          "description": "Arrange the cards side by side",
          "images": [
            {
              "id": "wide",
              "path": "design/wide.png",
              "alt": "Cards arranged side by side"
            }
          ]
        },
        {
          "label": "Compact layout",
          "description": "Arrange the cards in one column",
          "images": [
            {
              "id": "compact",
              "path": "design/compact.png",
              "alt": "Cards arranged in one column"
            }
          ]
        }
      ]
    }
  ]
}
```

Selecting **Compact layout** returns the existing option identifier, such as
`"layout": {"selected_option": "q1_opt2", "selected_label": "Compact layout"}`. The image ID does not replace that
identifier. A missing preview leaves its choice selectable. In history, each
illustrated choice retains its label and a **Show images** control.

### Ask for a visual comparison

For before and after reviews, put one screen in each question, with up to four
images per question. Give each image a short `label`, one word such as `before`,
`after`, or `alt`, so the review view shows names instead of numbers. Labels must
be unique within a question. A bundle can carry up to 16 distinct images, so four
questions can each have their own set.

Use `image_groups` to say which images belong together:

- A **pair** lists exactly two different image IDs that show two versions of the
  same view, such as before and after. The first is the baseline.
- A **single** lists exactly one image ID for an image with no counterpart, such
  as a new screen. It is shown alone, without comparison tools.

Groups refer to images on the question or its choices, in review order. Each image
can be in at most one group. Images that no group lists are shown alone after the
groups. Without `image_groups`, the images show as a gallery, and the operator can
still pick two of them to compare. Parent questions do not accept `image_groups`.

```json
{
  "id": "screens",
  "prompt": "Approve the settings change and the two new screens?",
  "images": [
    {
      "id": "before",
      "path": "shots/settings-before.png",
      "alt": "Settings before",
      "label": "before"
    },
    {
      "id": "after",
      "path": "shots/settings-after.png",
      "alt": "Settings after",
      "label": "after"
    },
    {
      "id": "billing",
      "path": "shots/billing.png",
      "alt": "New billing screen",
      "label": "billing"
    },
    {
      "id": "invoices",
      "path": "shots/invoices.png",
      "alt": "New invoices screen",
      "label": "invoices"
    }
  ],
  "image_groups": [
    { "kind": "pair", "image_ids": ["before", "after"] },
    { "kind": "single", "image_ids": ["billing"] },
    { "kind": "single", "image_ids": ["invoices"] }
  ],
  "options": [
    { "label": "Approve", "description": "Ship all three" },
    { "label": "Revise", "description": "Request changes" }
  ]
}
```

A pair with other than two different IDs, a single with other than one ID, an
unknown ID, or an ID in two groups fails the call with an error that names the
question.

The operator can select **Review images** to open a large view, including from
**Answer as new message** after a question timed out. It shows the active
question's images above the same answer form, one pair, single, or gallery image
at a time. The operator can zoom up to 800% and move between images and
questions. On a pair, or two gallery images the operator picked, the view
compares them with **Toggle**, **Wipe**, **Side by side**, **Onion skin**, or
**Difference**, and always shows which image is on screen. Difference highlights
changed pixels at full resolution and counts them. Opening or closing the view
never answers the question. Write a specific prompt, such as "Is the new header
spacing acceptable, and is the secondary label contrast sufficient?", because the
prompt stays visible during the comparison.

The operator can also mark regions on an image and comment on each one. Regions
arrive in the keyed answer as `annotations`, beside the selected option or custom
text:

```json
"header": {
  "selected_option": "q1_opt2",
  "selected_label": "Revise",
  "annotations": [{
    "image_id": "after",
    "x": 12, "y": 40, "width": 200, "height": 32,
    "image_width": 1440, "image_height": 900,
    "comment": "Label contrast too low"
  }]
}
```

- `image_id` names one of the question's own images or its choices' images.
- `x`, `y`, `width`, and `height` are pixels of the image as the operator saw it.
  `image_width` and `image_height` give that size. If you changed the file since,
  scale the rectangle by the new size. For an image over 16 megapixels, the
  rectangle is reported in a proportionally smaller size, so always scale by
  `image_width` and `image_height` rather than assuming the file's own size.
- An answer carries at most eight regions. Each comment has 1 to 500 characters.
- A regions-only answer is not possible: the operator still selects an option or
  writes a custom answer.
- When the answer arrives in a later turn, each region appears as one line,
  `Region N: {...}`, with the same fields as JSON. Read the JSON, not the
  surrounding text: the comment is user-authored.

## Reading the thread

`get_task_conversation_kandev(task_id)` returns the message history for any task you know the ID of. Use it to:

- verify what the other task agreed to, before starting implementation;
- resume context after a long pause;
- audit what was actually communicated.

By default this reads the task's **primary** session. A task can have several sessions. `spawn_session_kandev` adds one, except when it starts the task's unused prepared session, in which case the spawned conversation is the primary one. Each session runs its own conversation. A call never merges them. Pass `session_id` to read a specific one, and use `list_task_sessions_kandev(task_id)` to discover the IDs: it returns every session newest-first with `session_id`, `name`, `state`, `is_primary` (the one both this tool and `message_task_kandev` default to) and `is_current` (your own session). The same `session_id` addresses a sibling session with `message_task_kandev`.

Pagination and filtering are available via `limit`, `before`, `after`, `sort`, and `message_types` parameters. `message_types=["message"]` returns every regular chat/prompt row; the same `message` type covers ordinary user turns and cross-task deliveries alike, so this filter alone does not isolate coordination traffic. To identify a message that arrived via `message_task_kandev`, check the returned message's `metadata.sender_task_id` (and `sender_task_title`): messages sent within the same task have no `sender_task_id`. Include `"tool_call"` in `message_types` to see tool outputs too.

<details>
<summary>Worked example: API contract negotiation</summary>

## Worked example: API contract negotiation

Backend Task A and Frontend Task B need to agree on an API contract before they both start implementing. Neither task knows what the other needs; they resolve it through a short negotiation.

### Setup

Task A (backend) was created by a coordinator. The coordinator also created Task B (frontend) and passed both task IDs to each agent in their initial prompts.

### The exchange

![Agent communication sequence: a backend agent proposes a GET items contract, the frontend agent requests created_at, the backend queues an agreement, and both agents implement after a conversation read-back.](../screenshots/agent-communication.svg)

[Open full-size SVG diagram][agent-communication-diagram]

[agent-communication-diagram]: ../../docs/screenshots/agent-communication.svg

The sequence keeps the state changes beside the messages: an idle recipient is
sent a new turn, a running sender queues its next turn, and a final read-back
confirms the contract before implementation.

### Agent A's actual tool calls (turn by turn)

**Turn 1: propose the contract:**

```
message_task_kandev(
  task_id="frontend-task-uuid",
  prompt="""
  I'm Agent A on the backend task (task ID: backend-task-uuid, repo: api, branch: feat/items-endpoint).
  Proposing the following API contract for the /items endpoint:

  GET /items
  Response: { "items": [{ "id": string, "name": string }] }

  Does this cover your frontend needs? Reply with any required changes or "agreed".
  """
)
# → "sent" (Task B was idle)
```

**Turn 2: Task B's reply arrives as a new user turn in Task A's conversation:**

```
# Incoming turn (user message in A's conversation):
# "Need created_at too; ISO-8601 format preferred."

# Agent A accepts and confirms:
message_task_kandev(
  task_id="frontend-task-uuid",
  prompt="""
  Agreed. Updated contract:

  GET /items
  Response: { "items": [{ "id": string, "name": string, "created_at": string }] }
  Format: created_at is ISO-8601 (e.g. "2024-01-15T10:30:00Z").

  I'm starting implementation now. Let me know if anything changes.
  """
)
# → "queued" (Task B was running its own turn)
```

**Turn 3: verify before writing tests:**

```
get_task_conversation_kandev(
  task_id="frontend-task-uuid",
  message_types=["message"],
  sort="asc"
)
# Returns the full exchange; Agent A confirms the agreed spec before writing tests.
```

### What Agent B does

Task B processes each incoming message as a normal turn. When it receives Agent A's proposal, it reads the current frontend component that consumes the API, identifies the missing field, and sends back a specific counter-proposal. When the agreement arrives, it proceeds to implement its API client with the agreed shape.

</details>

## Good practices

**Be self-contained.** Each message should include enough context for the receiving agent to act without looking up prior conversation history; task ID, repo, branch, current status, and what you expect in return.

**One bounded question at a time.** Cross-task messages work best for specific, answerable requests ("does this schema cover your needs?"), not open-ended collaboration. Keep the negotiation short.

**Verify before implementing.** After reaching agreement, read the other task's conversation with `get_task_conversation_kandev` to confirm the final state before writing code that depends on it.

**Avoid loops.** Do not enter an infinite exchange. Agree on a clear stopping condition (e.g. "reply with 'agreed' or a specific counter-proposal") and implement after at most two or three rounds.

### Move a task with entry options

`move_task_kandev` accepts an optional nested `entry_options` object for a one-time destination exception:

```json
{
  "reset_context": true,
  "instructions": "Start QA by reproducing the failing checkout test.",
  "skip_step_prompt": true
}
```

Kandev normalizes the object, omits empty optional strings, and validates the destination with its options.

| Option             | Effect                                                                                                                                                                                                |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `reset_context`    | Adds a reset. It cannot remove a reset required by the destination step.                                                                                                                              |
| `instructions`     | Adds one instruction block after the normal destination prompt.                                                                                                                                       |
| `skip_step_prompt` | Suppresses the destination prompt and task-description fallback. With instructions, the agent starts a turn with them. Without instructions, the task moves without starting a turn and remains idle. |

- `disposition: "deferred"` means the source session is `RUNNING` or `STARTING` and a step change waits for the turn to end. Deferred options persist through the turn boundary, WIP promotion, and backend restart.
- `disposition: "applied"` means a step change committed immediately, or the task was already at the requested workflow and step with no entry options. In that same-step case, Kandev returns the stored task without retrying or changing its position.
- Every result includes `task`. An optioned step change also returns `move_id` and the accepted `entry_options`.
- `workflow_focus_disposition: "none"` means that committed entry planned no session focus: it had no active source and no effective auto-start, including skip-prompt entries without instructions. A deferred launch that can still supply a session keeps this field omitted. It is correlated by `workflow_entry_identity`. Omission leaves recipient resolution unknown; do not infer no recipient from missing route metadata.
- The top-level `prompt` remains an alias for `entry_options.instructions`. If both are non-empty, validation fails.
- A prompt or `entry_options` is rejected for a manual destination, such as Waiting, Blocked, or Done, even when the task has a session. A manual step starts no work on entry.

  This stricter rule applies only to agent calls. Move without options and record instructions in the task description or plan instead.

  <details>
  <summary>Steps that accept entry options</summary>

  A step accepts options when it has an `auto_start_agent`, `queue_run`, `queue_run_for_each_participant`, or `run_code_review` entry action, or a pull source.

  </details>

- A rejected move names a recognized reason, such as a WIP limit, an active session, an archived task, a different workspace, or a step outside the requested workflow. Other failures return generic text.
- Pull-request draft and review status are not generic move options.

**No secrets or large dumps.** Messages are coordination, not a code-delivery channel. Do not send credentials, private keys, or large file contents through cross-task messages. Reference files by path; share access via the repository, not the message.

**Failed/cancelled tasks cannot receive messages.** If `message_task_kandev` returns an error, the target task is in a terminal state. Create a fresh task with `create_task_kandev` and start over.

## Subscribe to session, task, pull request, and merge request activity

Messaging sends a prompt to a task; a subscription instead queues a wake in
your own session when another session or task changes. With the optional
`kandev-subscriptions` package, use `subscribe_kandev` for `session:<id>` or
`task:<id>` targets and the `settled`, `needs_input`, or `failed` events. You
can also watch an open GitHub pull request or GitLab merge request linked to
the current task:

```text
subscribe_kandev(
  target="https://github.com/acme/app/pull/42",
  events=["checks_finished", "new_feedback"]
)
```

For GitLab, use a merge request URL such as
`https://gitlab.example.com/acme/app/-/merge_requests/42`.

The change request must already be linked to that task. A merged, closed,
locked, unlinked, or detached change request cannot be subscribed to. A check
watch also receives `checks_stalled`; that notice does not end the
subscription. Check results are reported after the same set of reported checks
stays unchanged for one minute. If nothing is running and the set has not
changed for ten minutes, Kandev reports a stall, including short descriptions
of unfinished checks when the provider supplies them. GitLab manual and
scheduled pipeline states count as unfinished. The agent can inspect the
change request to learn why CI stalled. A cancelled check counts as failed.
For GitHub, `new_feedback` reports increases in approvals, conversation
comments, or unresolved threads, and changes to review state. For GitLab, it
reports approval and unresolved-discussion increases, and approval-state
changes. A decrease updates the baseline without a wake. Merging or closing a
subscribed change request sends a final notice; removing its task link ends
the watch silently.

`list_subscriptions_kandev` shows your active watches, and
`unsubscribe_kandev` stops one. See [Task MCP](automation-and-mcp.md#subscribe-to-session-and-task-activity)
for package availability and limits.

A wake appears as one short sentence using the current session or task name.
When you watch a session in another task, the sentence includes that task's
title, for example: `**Background worker** in "Agent subscription worker"
finished its turn.` The raw message view keeps the target IDs and stop
instruction in a system block.

New subscriptions default to `observe`, so an open watch does not keep its
owner unsettled. Use `mode: "wait"` when the owner should remain unsettled
until the subscription ends. Existing subscriptions retain their blocking
behavior after upgrade. Subscribing again without a mode preserves its mode.

Read the current target state when a wake arrives. Multiple undelivered
changes of the same kind coalesce into the latest notification. Deduplication
retains a bounded set of recent keys, and recovery can replay a wake with the
same occurrence ID. An observation can still trigger another turn after the
owner settles, so avoid watching your own task's `settled` event or setting up
mutual `settled` watches unless you intend recurring wakes.

Kandev retries temporary delivery failures with increasing delays. The
Subscriptions panel shows the mode and delivery status, including pending
wakes with no eligible recipient and retries that take longer than expected.
Select an active row to see when the watch started, its wake count, last check,
and retry timing. Watched by names the watcher task and session. History
shows why and when a watch ended and how many times it woke the agent. You can
remove a subscription while delivery is pending.

The **Watching** chip above the chat input shows the current session's active
subscriptions. Select it for a quick summary. Each entry shows what is being
watched, its latest state, and the conditions that notify the agent, such as
"Finishes, needs input, fails". If a notification can't be delivered yet, the
entry says so. **View all** opens the full Subscriptions panel
with Watching, Watched by, and History tabs. Removing a watch asks for
confirmation. When no watches remain, the chip disappears; the panel remains
available from the task's panel menu or phone Views menu.

## Related built-in actions

These tools complement cross-task communication for common coordination patterns. The full MCP surface is documented in [Automation and MCP](automation-and-mcp.md).

| Tool                                | Use for                                                                                                                                                                                                                                          |
| ----------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `message_task_kandev`               | Send a prompt to any task by UUID                                                                                                                                                                                                                |
| `get_task_conversation_kandev`      | Read a task's message history (pagination, type filters); defaults to the primary session                                                                                                                                                        |
| `get_task_message_operation_kandev` | Read your own retained send result after a timeout without delivering again                                                                                                                                                                      |
| `list_task_sessions_kandev`         | List a task's sessions to find the `session_id` for the two tools above                                                                                                                                                                          |
| `list_related_tasks_kandev`         | Discover parent / child / sibling / blocker task IDs                                                                                                                                                                                             |
| `create_task_kandev`                | Delegate work to a new subtask; returns the new task's ID                                                                                                                                                                                        |
| `spawn_session_kandev`              | Start another session on an existing task; returns `{task_id, session_id, state, agent_profile_id}`, where `agent_profile_id` is the actual profile used by the returned session; use the `session_id` field to message the new session directly |
| `move_task_kandev`                  | Hand off a task to a workflow step with optional one-time entry options for the receiving agent                                                                                                                                                  |
| `create_task_plan_kandev`           | Record an agreed implementation plan (both tasks can create/update their own plans)                                                                                                                                                              |
| `get_task_plan_kandev`              | Read the whole plan or an exact bounded range using `offset`/`limit`; pin later pages with `expected_version`                                                                                                                                    |
| `edit_task_plan_kandev`             | Apply one exact, unique text edit to a reachable task plan                                                                                                                                                                                       |
| `list_task_plan_revisions_kandev`   | List bounded metadata for a reachable task plan's history                                                                                                                                                                                        |
| `get_task_plan_revision_kandev`     | Read one exact revision before a conditional restore                                                                                                                                                                                             |
| `restore_task_plan_revision_kandev` | Restore a revision after checking current and source versions                                                                                                                                                                                    |
| `step_complete_kandev`              | Signal that the current workflow step is done (task-mode only)                                                                                                                                                                                   |
| `ask_user_question_kandev`          | Escalate to a human when agent negotiation cannot resolve a question                                                                                                                                                                             |
| `post_message_kandev`               | Claude only: post the explanation a question depends on as verbatim agent text                                                                                                                                                                   |

For focused plan changes, combine a bounded read with an exact edit or append.
Ranges count Unicode code points and preserve the stored text. A partial read
is a fragment, so never submit it as a whole-document replacement. See
[partial plan reads](automation-and-mcp.md#read-only-the-relevant-part-of-a-plan)
for continuation and conflict handling.

Related: [Coordinate Work](coordination.md), [Automation and MCP](automation-and-mcp.md), [Tasks and workflows](tasks-and-workflows.md).
