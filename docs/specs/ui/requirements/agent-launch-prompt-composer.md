---
status: active
system: ui
created: 2026-08-02
updated: 2026-12-25
owners:
  - kandev
---
# Agent Launch Prompt Composer Requirements

## Overview

Starting another agent inside an existing task is another prompt-authoring flow, but its editor currently supports fewer authoring tools than the prompt editor used to create a task. Users should not lose saved-prompt autocomplete, image and file input, prompt enhancement, or voice input just because the task already exists.

## Requirements

### REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001: Agent Launch Prompt Composer

**Intent:** Starting another agent inside an existing task is another prompt-authoring flow, but its editor currently supports fewer authoring tools than the prompt editor used to create a task. Users should not lose saved-prompt autocomplete, image and file input, prompt enhancement, or voice input just because the task already exists.

#### Acceptance criteria

- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.1:** The New Agent dialog and the session handoff dialog use the same shared prompt composer as task creation, in session mode.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.2:** Typing `@` at the start of the prompt or after whitespace opens the existing mention menu. Selecting a saved custom prompt with Enter, Tab, pointer, or touch replaces only the active mention query with the prompt content and does not launch an agent.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.3:** The launch composer supports the shared task composer capabilities: pasted images, file selection, drag-and-drop attachments, attachment removal, prompt enhancement with retained-result recovery, voice transcription, and configured voice auto-send.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.4:** Copying the initial prompt, choosing blank context, or generating a session summary updates that same composer without losing its authoring tools.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.5:** The Start Agent button and the existing Ctrl/Cmd+Enter shortcut launch with the current prompt and attachments. Enter used to select an open mention result never launches the agent.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.6:** The Start Agent action remains disabled while the prompt is empty, while context is being summarized, while launch is in progress, or when no compatible agent profile is available.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.7:** Desktop and phone layouts expose the same capabilities and launch result. On phone, the existing mobile sessions entry point opens the dialog; the prompt menu follows the shared [composer suggestion overlay requirements](composer-suggestion-overlays.md), and the controls remain touch reachable without horizontal document overflow.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.8:** Agent launch continues to use the existing session launch contract, task environment, context selection, profile compatibility rules, and guarded enhancement delivery.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.9:** Each fresh opening of New Agent or handoff shall select Blank with an empty prompt. Reopening after a previous context choice shall also start Blank. Opening shall not generate a summary or launch an agent.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.10:** A session summary shall start only when the user explicitly selects a session summary option. The selected session supplies the summary. Opening, profile selection, and session-list updates shall not select context or start summarization.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-001.11:** On desktop and phone, handoff shall retain the selected compatible target profile while starting with Blank context. Users can type a prompt and launch without configuring or invoking summarization.

### REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002: Launch without blocking the workbench

**Intent:** Environment and MCP preparation can take many seconds. The user can
continue working as soon as Kandev accepts the new session.

#### Acceptance criteria

- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1:** For profiles using asynchronous agent startup, when Kandev accepts a New Agent or handoff launch, the dialog shall close and the new session shall become active without waiting for environment preparation, MCP preparation, or agent startup. Passthrough profiles shall keep the synchronous launch path so terminal preparation remains visible until the session is ready.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.2:** While an accepted session prepares, its conversation shall show the submitted prompt, attachments, and live preparation progress. Other sessions and panels shall remain usable.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.3:** If Kandev rejects a launch before acceptance, the dialog shall remain open with the prompt, attachments, and selections, and shall show the launch error. Start Agent shall be available again.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4:** If an accepted launch fails, the new session shall show the failure and existing recovery actions, and shall retain the submitted prompt after reload. If the backend restarts before an executor is recorded, Kandev shall report the accepted launch as failed while preserving its prompt. The dialog shall not reopen.
- **AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.5:** Closing the page or losing the connection after acceptance shall not cancel the launch. One submission shall create at most one session.

## Migrated source detail

## Why

Starting another agent inside an existing task is another prompt-authoring flow, but its editor currently supports fewer authoring tools than the prompt editor used to create a task. Users should not lose saved-prompt autocomplete, image and file input, prompt enhancement, or voice input just because the task already exists.

## What

- The New Agent dialog and the session handoff dialog use the same shared prompt composer as task creation, in session mode.
- Typing `@` at the start of the prompt or after whitespace opens the existing mention menu. Selecting a saved custom prompt with Enter, Tab, pointer, or touch replaces only the active mention query with the prompt content and does not launch an agent.
- The launch composer supports the shared task composer capabilities: pasted images, file selection, drag-and-drop attachments, attachment removal, prompt enhancement with retained-result recovery, voice transcription, and configured voice auto-send.
- Copying the initial prompt, choosing blank context, or generating a session summary updates that same composer without losing its authoring tools.
- The Start Agent button and the existing Ctrl/Cmd+Enter shortcut launch with the current prompt and attachments. Enter used to select an open mention result never launches the agent.
- The Start Agent action remains disabled while the prompt is empty, while context is being summarized, while launch is in progress, or when no compatible agent profile is available.
- Desktop and phone layouts expose the same capabilities and launch result. On phone, the existing mobile sessions entry point opens the dialog; the prompt menu follows the shared [composer suggestion overlay requirements](composer-suggestion-overlays.md), and the controls remain touch reachable without horizontal document overflow.
- Agent launch continues to use the existing session launch contract, task environment, context selection, profile compatibility rules, and guarded enhancement delivery.

## Failure modes

- If a saved prompt lookup fails or returns no matches, the typed draft remains editable and the dialog remains open.
- If an attachment is unreadable or exceeds the shared composer limits, the existing attachment feedback is shown and the invalid attachment is not submitted.
- If enhancement completes after the prompt changed or the editor is unavailable, the generated result remains available through the existing Apply or Copy recovery actions instead of overwriting the draft.
- Launch rejection and later startup failure follow AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.3 and 002.4.

## Scenarios

- **GIVEN** a task and a saved custom prompt, **WHEN** the user opens New Agent, types part of the prompt name after `@`, and selects the result, **THEN** the saved prompt content is inserted into the launch composer and no new session exists until the user explicitly starts the agent.
- **GIVEN** the saved-prompt menu is open, **WHEN** the user presses Enter on a result, **THEN** the result is inserted, the dialog stays open, and Enter does not submit the form.
- **GIVEN** a prompt with pasted images or attached files, **WHEN** the user starts the agent, **THEN** the new session receives the current prompt and the accepted attachments through the existing session launch request.
- **GIVEN** prompt enhancement is available, **WHEN** the user enhances an unchanged launch prompt, **THEN** the enhanced result is applied to the same composer; if the prompt changed meanwhile, the result is retained for Apply or Copy.
- **GIVEN** voice mode is configured, **WHEN** the user dictates in the launch composer, **THEN** the transcript is inserted at the caret and configured auto-send starts the agent only after non-empty text was inserted.
- **GIVEN** a prior task prompt or session summary, **WHEN** the user selects that context, **THEN** the resulting text appears in the shared composer and remains editable with saved-prompt, attachment, enhancement, and voice controls available.
- **GIVEN** a phone viewport, **WHEN** the user opens New Agent from the mobile session controls, inserts a saved prompt by touch, and starts the agent, **THEN** the dialog remains viewport-contained without document horizontal overflow and the new session becomes active.
- **GIVEN** a session handoff, **WHEN** the handoff dialog opens, **THEN** it exposes an empty shared launch composer with Blank context and preserves compatible target-profile selection. Summary generation requires a subsequent explicit context selection.

## Compatibility

The 2026-09-11 correction replaces automatic handoff summaries with explicit
context selection, as requested by the user. Existing summary generation,
copy-prompt selection, profile compatibility, and launch contracts remain available.

## System design

- [Agent launch prompt composer](../system-design/agent-launch-prompt-composer.md)

## Implementation Plans

- [Responsive New Agent launch](../../../plans/new-agent-async-launch/plan.md) delivers REQ-002.
- [Shared composer delivery](../../../plans/agent-launch-prompt-composer/plan.md) records the completed composer integration.
- [Blank handoff context](../../../plans/handoff-blank-context/plan.md) delivers AC-001.9 through AC-001.11 and supersedes the earlier automatic-summary expectation.

## Out of scope

- Changing saved-prompt storage, mention search, attachment limits, utility-agent enhancement, voice settings, or the session launch API.
- Changing task creation, subtask creation, task chat, Quick Chat, explicit context-action results, agent profile selection, or environment reuse.
- Adding rich inline chips or external `#` entity references to the plain launch prompt.
