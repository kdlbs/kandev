---
status: draft
system: tasks
created: 2026-12-31
owners:
  - kandev
---

# Workflow Early Stop Requirements

## Overview

A step that needs a completion signal stays open when its agent ends a turn without
one. This capability lets such a step prompt the agent again, so that autonomous work
does not wait for a person after every early stop.

The task system owns this contract because it owns steps, sessions and
[completion signals](workflow-explicit-completion-signal.md).

## Terminology

- **Step agent:** The session that owns the current workflow step.
- **Early stop:** The step agent's turn ended normally, without a completion signal for
  the current step entry.
- **Continuation:** A prompt that Kandev sends to the step agent after an early stop.
- **Initial agent:** The task's first session, as recorded by the workflow.

## Requirements

### REQ-TASKS-WORKFLOW-EARLY-STOP-001: Configure continuation for a step

**Intent:** A workflow author decides which steps continue on their own, and how often.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EARLY-STOP-001.1:** A step that waits for a completion signal and
  moves on completion shall offer an option to continue after an early stop. It shall
  be off for new, existing and imported steps that do not set it.
- **AC-TASKS-WORKFLOW-EARLY-STOP-001.2:** The option shall hold a limit from 1 to 20
  continuations and who is asked after the limit: the user or the initial agent.
  Adding the option shall set 5 and the user.
- **AC-TASKS-WORKFLOW-EARLY-STOP-001.3:** Saving any other limit or recipient shall fail
  with an error that names the field, and shall leave the step unchanged.
- **AC-TASKS-WORKFLOW-EARLY-STOP-001.4:** Export, import, duplication, workflow sync,
  templates and configuration tools shall preserve the option.
- **AC-TASKS-WORKFLOW-EARLY-STOP-001.5:** Desktop and phone settings shall offer the same
  option with controls that are reachable by touch and keyboard.

### REQ-TASKS-WORKFLOW-EARLY-STOP-002: Continue only when nothing is pending

**Intent:** The step agent resumes unfinished work, and is never prompted while it is
properly waiting.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EARLY-STOP-002.1:** After an early stop on a step with the option,
  the system shall send one continuation to the same session. It shall ask the agent
  to finish the step, to signal completion if it is done, and to ask the user if it is
  blocked or was told to pause.
- **AC-TASKS-WORKFLOW-EARLY-STOP-002.2:** The system shall not send a continuation while
  the session has a pending question or permission, a queued message, background work, a
  registered wait or a blocking subscription. When the last of these clears without a
  new turn, it shall evaluate the stop again.
- **AC-TASKS-WORKFLOW-EARLY-STOP-002.3:** When the step agent messaged another session of
  the task during the stopped turn, the system shall not send a continuation until that
  session settles. A reply starts a new turn and replaces the stop. When the message
  went to another task, the system shall not send a continuation for that stop.
- **AC-TASKS-WORKFLOW-EARLY-STOP-002.4:** The system shall not send a continuation after a
  user cancellation, a failed turn, a completion signal, or a step change, or while the
  session's queue is paused.
- **AC-TASKS-WORKFLOW-EARLY-STOP-002.5:** One stopped turn shall cause at most one
  continuation, including after a restart or repeated events. A user message that
  arrives first shall replace the continuation.
- **AC-TASKS-WORKFLOW-EARLY-STOP-002.6:** A continuation shall never complete or move the
  step. Sessions that do not own the step shall not receive one.

### REQ-TASKS-WORKFLOW-EARLY-STOP-003: Stop at the limit and ask for help

**Intent:** A session that cannot progress reaches someone who can help.

#### Acceptance criteria

- **AC-TASKS-WORKFLOW-EARLY-STOP-003.1:** The system shall count continuations for each
  entry into a step. A direct user message to the step agent shall reset the count.
- **AC-TASKS-WORKFLOW-EARLY-STOP-003.2:** Each continuation shall appear in the
  conversation with the step name, its number and the limit.
- **AC-TASKS-WORKFLOW-EARLY-STOP-003.3:** At the next early stop after the limit, the
  system shall send no continuation. When the user is asked, the task shall wait for
  input as it does today, and the conversation shall state that the limit was reached.
- **AC-TASKS-WORKFLOW-EARLY-STOP-003.4:** When the initial agent is asked, the system
  shall send it one message for each count. The message shall identify the stopped
  session and step, and ask it to reply to that session or to ask the user.
- **AC-TASKS-WORKFLOW-EARLY-STOP-003.5:** When the initial agent is the step agent, has
  ended, or was already asked for this count, the user shall be asked instead.

## Out of scope

- Detecting whether a turn made progress.
- Changes to turn-finished notifications. Each stopped turn still sends one.
- Steps without a completion signal, and Office workflows.
