---
status: active
system: tasks
created: 2026-12-28
owners:
  - Kandev
---

# Ad hoc session prompts

## Overview

The task system owns workflow delivery and session assignment. A user can open
a separate conversation on a task during review and ask for design advice.
The reviewer keeps its assignment even if the new conversation becomes primary.

An ad hoc session is an additional conversation started through New session
or a separately spawned helper. New session has this meaning even from a
stopped session, plan recovery or empty workspace. A helper borrowing a
prepared task session owns only that submission. Starting the task itself remains subject to
[ordinary start rules](workflow-step-agent-start-ownership.md).
A workflow can create a session or explicitly assign a destination for an
entry. Sharing a task, agent profile or active tab does not establish assignment.

## Requirements

### REQ-TASKS-AD-HOC-SESSION-PROMPTS-001: Preserve the requested conversation

**Intent:** Users can delegate work independently of the current step.

#### Acceptance criteria

- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.1:** On desktop and phone, New session shall deliver the user's instruction once with its attachments. The agent input and reloaded chat shall agree on visible content. Workflow instructions, step text and step-imposed plan guidance shall be absent with or without a template placeholder.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.2:** A prepared ad hoc session shall retain the same isolation on first send. Explicit plan mode, ordinary task context, applicable initial brief, saved references and attachment-only input shall retain their existing delivery rules. A promptless preparation shall send nothing, including for passthrough. Attachment-only launches shall not substitute the task description. The requested profile and settings shall survive conflicting step settings, even when the profile was preselected.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.3:** After deferral, restart or retry, an eligible ad hoc submission shall retain its original instructions exactly once even if the step changes. Cancelled or superseded input shall stay suppressed. Recovery without authorized input shall never turn a preview into a submission.

- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.4:** Invalid combinations of additional-session creation with existing-session control or workflow actions shall return validation errors before creating a session or claiming input.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.5:** After a launch acknowledgement and interruption before dispatch, recovery shall retain authorized input. An already accepted delivery shall not repeat. Uncertain delivery or missing attachment data shall remain blocked from automatic replay.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-001.6:** An ad hoc start or prepare on an Office-owned task, including a helper launch, shall return a validation error before claiming input or creating, reusing, or changing a session.

### REQ-TASKS-AD-HOC-SESSION-PROMPTS-002: Separate transition requests from delivery

**Intent:** Users can still ask an auxiliary agent to advance the task.

#### Acceptance criteria

- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.1:** Opening or focusing an ad hoc session shall leave workflow assignments intact. Automatic prompts and queued handoffs shall reach only the managed destination once. Respect explicit targets first. For implicit continuation use a current committed route, valid binding, then eligible managed reuse in that order. With only auxiliary tabs, create a managed recipient where policy permits. If an exact target is unavailable or creation fails or is disallowed, workflow start shall report failure without sending to an unrelated tab or consuming its input.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.2:** On an unrouted step without an owner requirement, an eligible ad hoc agent shall retain signal-based and automatic completion. Each valid transition shall preserve its actual source and route the next prompt independently. On a routed step, a non-owner shall neither signal completion nor advance through automatic turn completion. Missing required ownership shall block the signal. Valid owners retain completion and stale signals remain ineffective.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.3:** Initial task starts, explicit workflow launches, managed reuse and replacement shall retain existing template, plan, skip and single-use fallback behavior. A helper launch shall retain its caller's prompt.

- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.4:** Manual move preview, execution, initial-session targeting and promotion from a work-in-progress queue shall exclude unrelated auxiliary sessions, even when first, latest, primary or using the same profile.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.5:** When an allowed turn-start action changes the workflow, the auxiliary conversation shall keep its own user message and remain usable. Only the managed recipient shall receive the step prompt. A blocked start shall follow existing failure rules without redirecting input.
- **AC-TASKS-AD-HOC-SESSION-PROMPTS-002.6:** When a step entry keeps its managed session and sends no automatic prompt, an ad hoc session that is primary shall stay primary. The entry shall still record the managed session as the step's recipient.

## Out of scope

Conversation forks, historical message repair, new workflow permissions, changes to agent settings
and changes to the layout of Chat or New session.
