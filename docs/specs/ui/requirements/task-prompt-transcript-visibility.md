---
status: active
system: ui
created: 2026-08-22
owners:
  - kandev
---

# Task transcript history visibility requirements

## Overview

Task transcripts open on a bounded newest window and load older history as the
user navigates upward. A bounded window is not the start of the conversation.
The transcript must not substitute the task description for an unloaded user
prompt, and upward navigation must not require routine use of a manual loader.

## Terms

- **Visible start:** The first stored user prompt, normally prompt `#1`.
- **Task-description fallback:** A synthetic user row used only for legacy
  history that contains no stored user prompt.
- **Preload region:** The area near the oldest loaded edge where upward
  pagination can continue without another user action.
- **Text part:** A persisted user or agent transcript row whose message type is
  `message` or `content`, including a legacy row without an explicit type.
  Tool calls, thinking, progress, status, and other activity rows are not text
  parts for lazy-load batch sizing.

## Requirements

### REQ-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001: Task transcript history visibility

**Intent:** Users can navigate continuously from the newest response to the
first prompt without mistaking a bounded history window for the conversation
start.

#### Acceptance criteria

- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.1:** When older session history remains and the loaded window contains no user-authored message, the transcript shall not show the task description as a user prompt.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.2:** The transcript shall show each stored user prompt at its chronological position after that prompt is loaded.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.3:** When prompt `#1` is loaded, the transcript shall treat it as the visible start and shall not expose older internal rows through transcript pagination or an older-page control.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.4:** When legacy history is exhausted without a stored user prompt or a session preview, the transcript shall show a non-empty task description as the first user prompt and shall not add an empty fallback.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.5:** When the user reaches the oldest loaded edge, the transcript shall load older history without a separate button action.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.6:** After an older page commits, the transcript shall continue loading while the oldest-page sentinel remains in the preload region, whether the page extends a collapsed activity group or adds a standalone row.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.7:** Automatic older-history loading shall stop when the sentinel leaves the preload region, prompt `#1` is loaded, persisted history is exhausted, or a request fails to make progress.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.8:** When an older-page request fails or makes no progress while older history remains, the transcript shall show a retry control. Routine successful pagination shall not show this control.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.9:** The transcript shall keep the reader's current visual position stable while older content is inserted.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.10:** Opening a task shall request only the bounded newest window until the user navigates upward.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.11:** Desktop and mobile transcripts shall provide the same history boundary, continuous upward loading, recovery, and scroll-position behavior.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.12:** When a previously opened session is revisited after more than one message page was persisted while it was inactive, the transcript shall reconcile to a contiguous newest window and upward pagination shall reach every persisted user prompt without gaps or duplicate rows.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.13:** When an upward lazy-load operation sizes its batch, it shall target 20 newly loaded text parts. Tool calls and other activity rows shall not advance that target; the operation can stop earlier when prompt `#1` is loaded, persisted history is exhausted, a request makes no progress, or its bounded safety limit is reached.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.14:** When a previously hidden transcript becomes visible with its restored viewport at the oldest loaded edge and older history remains, the transcript shall resume older-history loading without requiring the user to move away from and return to that edge.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.15:** When the task-description fallback has no valid persisted message timestamp, the transcript shall omit that row's timestamp affordance and shall not render an invalid-date placeholder.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.16:** From the first frame of a fresh workflow replacement session, desktop and phone chat shall retain available startup progress and errors without presenting the task description as a user message, including after reload or a failed start. A submitted step prompt shall appear once when available.
- **AC-UI-TASK-PROMPT-TRANSCRIPT-VISIBILITY-001.17:** Opening the original session shall preserve its submitted preview and attachments until the stored prompt appears. Switching back to an existing session shall preserve its own conversation.

## Exclusions

- Backfill or repair of missing persisted message records.
- Changes to backend message ordering or cursor contracts.
- Loading the complete transcript before the user navigates upward.
- Rendering internal rows that precede stored prompt `#1`.
