---
status: active
system: tasks
created: 2026-09-05
owners:
  - kandev
---

# Clarification response reliability Requirements

## Overview

Users must receive a bounded, unambiguous result when they answer or skip an
active clarification. The response path must remain responsive as unrelated
task-session history grows, and a transient failure must leave the user's
choices recoverable.

Unsubmitted answers also remain recoverable during navigation within the same
browser page. The [system design](../system-design/clarification-response-reliability.md)
defines their lifecycle separately from an accepted response.

The task system owns this contract because it owns clarification authority,
the durable response claim, and the response endpoint. The UI presents the
result on desktop and phone but does not decide whether a bundle was accepted.

## Terminology

- **Pre-claim work:** The durable bundle lookup, authority check, validation,
  and atomic transition that occur before response delivery begins.
- **Retryable failure:** A response attempt that did not establish a durable
  accepted outcome and can be attempted again without duplicate delivery.
- **Ambiguous transport result:** A client-side timeout or connection failure
  where the client did not receive the server's authoritative result.
- **Restart restore:** The background work that reloads an interrupted agent
  conversation after a backend restart, without sending a prompt.

## Requirements

### REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001: Bounded clarification responses

**Intent:** A clarification action must not leave the user watching an
indefinite progress state or force them to re-enter an answer after a transient
failure.

**User story:** As a user answering or skipping an agent question, I want a
bounded and retryable result, so that I can recover without guessing whether my
response reached the agent.

#### Acceptance criteria

- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.1:** When a user submits or
  skips an active clarification, the client shall leave the submitting state
  within 60 seconds. It shall show the accepted outcome, the expired outcome,
  or a retryable error.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.2:** When pre-claim work
  cannot complete within five seconds, the endpoint shall return HTTP 503 with
  machine code `temporarily_unavailable`. It shall not deliver the response.
  It shall leave the still-current bundle answerable.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.3:** When a response attempt
  has an ambiguous transport result, retrying the same answer or rejection
  shall return the established outcome or perform one safe delivery. It shall
  not deliver the response twice.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.4:** When a response attempt
  fails retryably on desktop or phone, the interface shall preserve the user's
  selected answers and stop the progress indicator. It shall expose Retry and
  restore the existing local dismiss and Skip actions.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.5:** On supported SQLite and
  PostgreSQL installations, pending-ID response lookup and claim shall use a
  pending-ID-leading index after fresh initialization or an existing-database
  startup. Unrelated message history shall not require a full message-table
  scan.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.6:** When a user answers a
  question while the restart restore of its session is queued or running, the
  response shall wait up to 20 seconds for that restore. When the restore
  succeeds within that time, the agent shall receive the answer exactly once
  from that one submission. While a response waits, no request shall report the
  question as answered.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.7:** When the restore is
  still unfinished after that wait, the endpoint shall return HTTP 503 with
  machine code `session_resuming`. When the restore has ended and the session
  still needs recovery, the endpoint shall return HTTP 503 with machine code
  `session_recovery_required`. In both cases the question shall stay answerable
  and no answer shall be sent to the agent.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-001.8:** On desktop and phone,
  the interface shall explain each code from `.7` in the user's language and
  keep the behavior in `.4`. For `session_resuming` it shall say that the
  session is still resuming and the answer is kept. For
  `session_recovery_required` it shall tell the user to open the task and
  recover the session before they retry.

### REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002: Unsubmitted answer continuity

**Intent:** Users can inspect other tasks and return to an unfinished question
without entering their answers again.

#### Acceptance criteria

- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.1:** On desktop and phone,
  task or session navigation shall preserve selected options, custom text,
  and the current question for a retained pending bundle. This includes text
  that the user has not committed with Enter or Send.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.2:** A restored draft shall
  belong to the same task, source session, pending bundle, and form mode.
  Another bundle shall start without those answers, including bundles that
  reuse question IDs.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.3:** Navigation and draft
  restoration shall neither submit nor reject a bundle. Existing single-question
  selection and explicit multi-question Submit behavior shall remain unchanged.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.4:** An accepted answer,
  accepted Skip, or authoritative terminal outcome shall prevent restoration
  of that pending draft. A retryable response failure shall preserve its answers.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.5:** Drafts shall remain
  available during client navigation, including a task-page unmount, within
  one browser page. Reload, logout, or a change of authenticated identity or
  authority shall clear them. Returning to an earlier identity shall not
  restore its cleared drafts, including changes while no task page is open.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.6:** The browser shall retain
  at most eight pending-bundle drafts per application instance. Access or edit
  shall refresh recency. A ninth draft shall evict the least recently used
  draft without changing the remaining drafts.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.7:** A desktop/phone layout
  change shall preserve the same draft and question position. Answer retention
  shall not reset unrelated task panels or their pending focus state.

- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.8:** When a newer turn
  supersedes a question in which the user has started an answer, the task chat
  question panel shall stay open with the same choices, text, attachments, and
  position. It shall say that the agent has moved on and that the response will
  be sent as a new message.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.9:** Sending from that panel
  shall use late-answer delivery. Closing it shall send nothing. Until a reload,
  the question's transcript entry shall reopen with the unsent answers.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.10:** When the agent asks
  another question while that panel is open, the panel shall stay in place and
  say that another question is waiting. The new question shall open after the
  user sends or closes the first one.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-002.11:** The retained panel
  shall not block the chat composer, workflow progress, or the agent. A
  superseded question without a started answer shall leave the panel as before.

### REQ-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003: Answer keys follow the chat submit setting

**Intent:** The chat submit setting names the key that sends. A question form in
the same conversation shall not use, or show, a different one.

**User story:** As a user who chose the key that submits chat messages, I want
custom answers to use the same key, so that I do not send too early or press a
shown key that does not send.

#### Acceptance criteria

- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.1:** When the submit setting
  is Cmd/Ctrl+Enter, plain Enter in a custom answer shall add a line. It shall
  neither save the answer, change the question, nor send the form.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.2:** When the submit setting
  is Cmd/Ctrl+Enter, that key in a custom answer shall save the answer and show
  the next question while another question is unanswered. From the last question
  it shall go back to the first unanswered one. It shall send the form when every
  question has an answer.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.3:** When the submit setting
  is Enter, plain Enter shall save the answer and show the next question, or
  send a single question. Cmd/Ctrl+Enter shall send a complete form.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.4:** With a hardware keyboard,
  the shown keys shall match the setting and the platform: the submit key, the
  key for a new line, and the key on the Send action of a single question.
- **AC-TASKS-CLARIFICATION-RESPONSE-RELIABILITY-003.5:** Under both settings,
  Shift+Enter shall add a line, and an over-limit answer shall not be saved or
  sent by any key. Touch devices shall keep Enter as a new line and Send as a button.

## Out of scope

- Changing current-turn authority, detached-resume semantics, or the durable
  at-most-once boundary defined by the active clarification lifecycle.
- Introducing a dedicated clarification table or rewriting existing message
  rows.
- Supporting more than one Kandev backend replica against PostgreSQL.
- Making local dismiss resolve or reject a clarification. Skip remains the
  explicit rejection action.
- Preserving unsubmitted answers across reloads, browser tabs, devices, or
  backend installations.
- Extending Quick Chat or Inbox draft retention beyond their existing contracts.
