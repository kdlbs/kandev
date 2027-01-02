---
status: active
system: ui
created: 2026-05-30
owners:
  - cfl
---
# Empty-Turn Notice and Slash-Command Hint Requirements

## Overview

A completed prompt in structured task chat should explain why no reply appeared.
A provider can withhold the reason, so the chat must distinguish an empty response
from a confirmed content filter.

## Requirements

### REQ-UI-EMPTY-TURN-NOTICE-001: Empty-turn notice and slash-command hint

**Intent:** Give the user a reliable outcome beneath the prompt on desktop and phone.

#### Acceptance criteria

- **AC-UI-EMPTY-TURN-NOTICE-001.1:** When an eligible structured task chat turn completes having produced **no agent output**, the chat shows an unobtrusive inline status notice instead of nothing. If later output arrives for the same turn, the rendered transcript hides that notice.
- **AC-UI-EMPTY-TURN-NOTICE-001.2:** "Output" means at least one agent message that is a tool call (`tool_call`/`tool_edit`/`tool_read`/`tool_search`/`tool_execute`), a native plan/todo (`agent_plan`/`todo`), a permission or clarification prompt (`permission_request`/`clarification_request`), or a non-empty text response (`message`/`content`). Incidental per-turn messages — lifecycle `status`/`script_execution` notices, `log`, `progress`, and `thinking` — do **not** count as output.
- **AC-UI-EMPTY-TURN-NOTICE-001.3:** For new eligible turns the backend shall preserve the outcome. Task chat shall show exactly one compact row under each affected prompt during live delivery, after reconnect or reload, and when opened after completion. Historical turns without an outcome shall gain no inferred row.
- **AC-UI-EMPTY-TURN-NOTICE-001.4:** For an ordinary empty completion the notice shall adapt to the triggering user message.
- **AC-UI-EMPTY-TURN-NOTICE-001.5:** A plain empty completion shall show the neutral status “The agent finished without a reply.”
- **AC-UI-EMPTY-TURN-NOTICE-001.6:** **`/cmd` not in the agent's advertised commands** → "`/cmd` isn't a command this agent recognizes, so it returned no output. Try resending your request as a normal message, without the leading slash."
- **AC-UI-EMPTY-TURN-NOTICE-001.7:** **`/cmd` is advertised but the turn was empty** → "`/cmd` ran but produced no output. Try resending your request as a normal message, without the leading slash."
- **AC-UI-EMPTY-TURN-NOTICE-001.8:** The `/command` token is matched case-insensitively against the agent's advertised commands (`availableCommands.bySessionId`), whose names carry no leading slash; the leading `/` is stripped and the first whitespace-delimited word is taken.
- **AC-UI-EMPTY-TURN-NOTICE-001.9:** A turn that ends in a recoverable agent failure is not an empty turn. Its recovery/error entry is the turn's outcome, so the completed turn reports `had_output=true` and no empty-turn notice is shown for it. The recovery/error entry is the only explanation the user needs; a second notice stacked on top of it is misleading.
- **AC-UI-EMPTY-TURN-NOTICE-001.10:** A recoverable agent failure does not create a second turn whose only content is the recovery status message. The failure's recovery/error entry attaches to the turn that failed, so at most one turn completes for the failure and no empty-turn notice appears for a separate recovery-message turn.
- **AC-UI-EMPTY-TURN-NOTICE-001.11:** For a session known to use CLI passthrough, completion without stored chat output shall not produce an empty-turn notice. Once hydration identifies that mode, the transcript shall also hide any earlier synthetic empty-turn notice. Stored errors and ordinary messages shall remain visible.
- **AC-UI-EMPTY-TURN-NOTICE-001.12:** When a silent turn completion includes a live configuration-command result, task chat shall show that result beneath the command in place of the generic empty-turn notice. The result shall use the completed turn's identity, remain out of saved history, and disappear on reload.
- **AC-UI-EMPTY-TURN-NOTICE-001.13:** A confirmed configuration-command result shall disappear after five visible seconds. An unconfirmed result shall remain readable until dismissed or replaced. Neither result shall move focus or jump the conversation to the latest message.
- **AC-UI-EMPTY-TURN-NOTICE-001.14:** When any structured agent explicitly reports a content-filter block for an otherwise eligible turn, the chat shall show the warning “A content filter blocked the response.” in place of any neutral or slash hint. Usage alone, zero tokens, an unspecified refusal or a plain end of turn shall never establish a block.
- **AC-UI-EMPTY-TURN-NOTICE-001.15:** Only ordinary successful empty completions and confirmed blocks in structured main task chat qualify. Cancellations, orphan cleanup, lifecycle-only turns, quick chat, config chat, configuration receipts and turns with visible results shall retain existing feedback. A temporary receipt shall leave no generic hint after expiry or reload.
- **AC-UI-EMPTY-TURN-NOTICE-001.16:** Both outcomes shall clear the loading indicator and allow the next prompt without shifting focus or forcing a scroll. Duplicate delivery shall leave one row per turn even for consecutive empty prompts.
- **AC-UI-EMPTY-TURN-NOTICE-001.17:** Codex (App Server and ACP), Claude, Copilot and other structured agents shall receive the same feedback for equivalent outcomes, regardless of terminal event format. An ordinary successful empty reply shall qualify even when the agent supplies no filter details. Changing the session’s agent shall leave earlier outcomes unchanged.
- **AC-UI-EMPTY-TURN-NOTICE-001.18:** When the session's latest prompt ended with an empty reply and a loaded question from an earlier turn is still unanswered, the notice shall also state that an earlier question is unanswered and offer a “Show question” action. This applies to live delivery, reload, desktop and phone.
- **AC-UI-EMPTY-TURN-NOTICE-001.19:** “Show question” shall scroll the conversation to the most recent unanswered question, where its existing answer action is available. It shall not send a message, resume the agent, or change the question.
- **AC-UI-EMPTY-TURN-NOTICE-001.20:** The addition in .18 shall not appear on content-filter warnings, configuration results or notices for earlier prompts. It shall not appear for a question that is answered, skipped, cancelled, closed, merged into a newer question or already answered by a late message. If the question is not in the loaded history, the notice shall keep its ordinary text.
