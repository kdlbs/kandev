---
status: active
system: agents
created: 2026-11-01
owners:
  - kandev
---

# ACP Session Events Requirements

## Overview

ACP schema 1.28 lets a client receive explicit context-compaction and notice
events instead of inferring them from text or usage changes. Kandev users can see
when an agent compacts its context and can tell provider warnings apart from the
agent's reply. Session notices also accept structured advisory events from native
transports. The agents system owns provider event interpretation. Task storage
and chat consume the normalized result.
Copilot can also report an interrupted tool call as text when a session resumes.

## Terminology

- **Compaction entry:** One chat timeline row for one provider-identified
  compaction, updated in place as it progresses.
- **Notice:** A provider message for the user that is not part of the agent's
  reply.
- **Reporting agent:** An agent that sends the corresponding ACP event after
  Kandev advertises support for it.

## Requirements

### REQ-AGENTS-ACP-SESSION-EVENTS-001: Compatible ACP schema 1.28 bindings

**Intent:** Kandev uses the published fork release without changing existing agent
behavior for agents that do not send the new events.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-001.1:** The backend shall resolve the ACP SDK to
  the merged fork `main` revision of schema 1.28, not to a pull-request revision.
- **AC-AGENTS-ACP-SESSION-EVENTS-001.2:** Remote prompt-error origin evidence shall
  remain available, so a peer-returned error stays distinguishable from a local
  send, decode, deadline, or disconnect failure.
- **AC-AGENTS-ACP-SESSION-EVENTS-001.3:** A config option with a missing or empty
  name that the SDK filters from a response shall not create a session option, and
  Kandev shall report the existing unsupported-model outcome when no usable model
  option remains.

### REQ-AGENTS-ACP-SESSION-EVENTS-002: Context compaction timeline

**Intent:** Users can see when context was compacted, what was retained, and
whether compaction succeeded.

**User story:** As a user following an agent session, I want a compaction shown in
the conversation, so that I can explain a change in the agent's retained context.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-002.1:** When a reporting agent starts a
  compaction, the chat shall show one in-progress compaction entry at that timeline
  position.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.2:** When later events carry the same compaction
  identity, the system shall update that entry in place and shall not create a second
  entry.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.3:** When compaction completes, fails, or is
  cancelled, the entry shall show that outcome. A failed entry shall show the reported
  error when one exists.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.4:** When a summary is reported, whether whole or
  streamed, the entry shall offer it as expandable content. An omitted summary shall
  keep the stored value, and a cleared summary shall remove it.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.5:** When the provider reports a trigger or
  before and after token counts, the entry shall show them. When it does not, the entry
  shall omit them without showing an empty or zero value.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.6:** When a session history is replayed during
  load, replayed compaction events shall not create or change an entry.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.7:** When a page is refreshed or the backend
  restarts, a persisted entry shall retain its last reported state. An entry still in
  progress after its turn ends shall not appear active.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.8:** Standard ACP timeline events alone shall not mutate the compaction count. Provider-specific counting shall require its own validated evidence contract.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.9:** Agents that report compaction as ordinary
  text or tool output shall keep their existing presentation.
- **AC-AGENTS-ACP-SESSION-EVENTS-002.10:** The entry shall be readable and its summary
  operable on desktop and phone, including by keyboard and touch.

### REQ-AGENTS-ACP-SESSION-EVENTS-003: Provider notices

**Intent:** Users can see provider advisories in the same transcript across
supported agents.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-003.1:** Subject to 003.9, 003.10 and 003.14, when an agent reports a supported
  advisory, chat shall show a status row with its title and optional description.
  The row shall be available at startup, during a turn, and while idle.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.2:** The row shall distinguish info, warning, and
  error severity. An unknown severity shall render as info.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.3:** A notice, including one with error severity,
  shall create zero turns, session-state changes, error-recovery actions, unread
  markers, or user notifications.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.4:** Provider notice text shall render as plain
  text and shall not be interpreted as markup.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.5:** After a reconnect, page reload, or backend
  restart, chat shall show each committed notice at its original position.
  Replaying an already delivered notice shall create zero additional rows.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.6:** Each supported recurring condition
  shall have one row. Changed details shall update that row at its first
  position according to the condition's documented behavior. Independent
  advisory occurrences shall have distinct rows, including equal-text occurrences.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.7:** Supported advisories shall include
  Copilot's structured display warnings, including its skill-budget and
  managed-plugin conditions, Codex's session-scoped runtime warnings, and
  Claude's ACP model fallback notices. Other agents that implement the
  standard ACP notice capability shall use the same path.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.8:** The row shall wrap within the transcript
  with at least 4.5:1 text contrast on desktop and phone.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.9:** During task session startup or resume,
  Kandev shall withhold a recognized warning about a temporary difference
  between the recorded and starting models while settings settle. If the
  provider confirms the recorded model as the final model requested for this
  attempt, the warning shall remain absent from live chat and reloaded history
  on desktop and phone, without briefly appearing.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.10:** If the mismatch persists, the requested
  model differs from the recorded model, confirmation is missing or ambiguous,
  or configuration fails or is cancelled, Kandev shall show the original
  warning once per accepted occurrence when the attempt ends or recovers.
  An intentional switch can still carry a provider advisory about prior context.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.11:** Unrecognized advisories, unrelated
  warnings, errors and notices received after configuration settles, including
  during turns, shall retain normal delivery without waiting for model checks.
  Existing diagnostics shall retain the original provider event in all cases.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.12:** A retry, replay or concurrent session
  shall neither duplicate a decision nor use another attempt's model as proof.
  Recovery shall preserve committed outcomes and expose unresolved accepted
  warnings for the surviving session without altering prompt admission.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.13:** When Copilot reports a Connected
  Connectors load warning together with its paired text, chat shall show one
  warning per occurrence and zero assistant messages for the pair. Text received
  without a matching advisory shall follow ordinary message handling.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.14:** In every affected task, chat shall
  present Copilot's known connector load warning without connector details as
  a muted warning triangle and a short localized summary, collapsed by default.
  Opening it in another task shall not hide or expand this row. Other warnings,
  including reports with additional details, shall retain their usual presentation.
- **AC-AGENTS-ACP-SESSION-EVENTS-003.15:** On desktop and phone, users shall
  be able to show and hide the explanation inline by keyboard, click or tap.
  It shall explain that Copilot could not load GitHub-managed connectors,
  local and self-hosted MCP servers remain available, and Copilot did not
  identify the affected connectors. It shall not guess connector names.

### REQ-AGENTS-ACP-SESSION-EVENTS-004: Scoped capability advertisement

**Intent:** Kandev asks for new events only where it can present them.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-004.1:** Interactive ACP sessions shall advertise
  compaction support. They shall advertise notice support when the session can
  preserve and restore delivered notices.
- **AC-AGENTS-ACP-SESSION-EVENTS-004.2:** Probe and utility inference sessions shall not
  advertise either capability, because they do not present these events.
- **AC-AGENTS-ACP-SESSION-EVENTS-004.3:** Kandev shall not advertise subagent-session
  support or native-subagent extensions.

### REQ-AGENTS-ACP-SESSION-EVENTS-005: Debug tooling for ACP capabilities

**Intent:** Developers can reproduce capability-gated agent behavior without a
temporary wire proxy.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-005.1:** When a developer supplies a JSON object of
  client capabilities, `acpdbg` shall merge it into the `initialize` request and record
  the sent frame.
- **AC-AGENTS-ACP-SESSION-EVENTS-005.2:** When the supplied value is not a JSON object,
  `acpdbg` shall fail before starting the agent and explain the expected value.
- **AC-AGENTS-ACP-SESSION-EVENTS-005.3:** When a developer selects a model and the agent
  advertises a model config option, `acpdbg` shall select the model through that option.
  Otherwise it shall use the legacy model request.

### REQ-AGENTS-ACP-SESSION-EVENTS-006: Copilot interrupted-call recovery

After a restart, users need to know whether a pending question was interrupted
or whether a tool may have changed their workspace.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-006.1:** When Copilot sends a recognized
  interrupted-call warning after resume, chat shall show one compact, muted
  status row before the assistant reply. The summary text shall meet 4.5:1 contrast.
- **AC-AGENTS-ACP-SESSION-EVENTS-006.2:** When verified evidence identifies the
  only interrupted call as a Kandev clarification, the summary shall say the
  pending question was interrupted and the conversation can continue.
- **AC-AGENTS-ACP-SESSION-EVENTS-006.3:** When the warning covers any other call,
  multiple calls, or a call of uncertain identity, the summary shall advise
  users to check the tool's effects before retrying.
- **AC-AGENTS-ACP-SESSION-EVENTS-006.4:** The status shall offer the original
  Copilot warning in a collapsed plain-text disclosure. The disclosure shall
  be readable and operable by keyboard or touch on desktop and phone.
- **AC-AGENTS-ACP-SESSION-EVENTS-006.5:** After Copilot successfully resumes
  a conversation, the user shall be able to skip the saved question and receive
  a reply in that conversation. The interruption notice shall be informational,
  with the composer available under the usual turn rules.
- **AC-AGENTS-ACP-SESSION-EVENTS-006.6:** A recognized warning shall appear once
  in the same transcript after reconnect or reload. Ordinary assistant messages
  and unrecognized warning frames shall keep their regular chat presentation.

### REQ-AGENTS-ACP-SESSION-EVENTS-007: Routine Copilot organization plugin notices

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-007.1:** Chat shall omit a Copilot assistant text chunk without a message ID when its text equals
  `Info: Plugins required by your organization admin are ready.` or starts with
  `Info: Updating plugins required by your organization admin:`.
- **AC-AGENTS-ACP-SESSION-EVENTS-007.2:** Other chunks shall follow their
  applicable handling, including the warning rules in requirements 008 and 009.
  Identical text with a message ID and other agents' output remain ordinary chunks.
- **AC-AGENTS-ACP-SESSION-EVENTS-007.3:** A routine notice before a qualified interruption warning shall preserve the warning's classification.

### REQ-AGENTS-ACP-SESSION-EVENTS-008: Copilot managed plugin refresh warnings

**Intent:** Users can see that Copilot continues with its current plugin setup
when a marketplace refresh fails.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-008.1:** The first recognized non-blocking
  Copilot marketplace refresh warning in a live session shall appear as one
  compact status row with muted text and at least 4.5:1 contrast.
  The row shall wrap within the chat transcript on phone and desktop.
- **AC-AGENTS-ACP-SESSION-EVENTS-008.2:** The session shall show one occurrence
  of that warning across retries, session reconnects, page reloads, and backend
  restarts. The row shall retain the position of the first occurrence.
- **AC-AGENTS-ACP-SESSION-EVENTS-008.3:** The first warning and subsequent retries
  shall bypass turn creation and completion, unread badges, the unread divider,
  and user notifications. This applies while the session is idle or has an active turn.
- **AC-AGENTS-ACP-SESSION-EVENTS-008.4:** Ordinary assistant replies, requests for
  input, blocking failures, and unrecognized warning text shall follow their usual paths.

### REQ-AGENTS-ACP-SESSION-EVENTS-009: Copilot skill prompt budget warnings

**Intent:** Users can see when Copilot shortened or omitted skill information
because it exceeded the skill prompt budget.

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-009.1:** When Copilot reports a qualified
  skill prompt budget warning, chat shall show one session status row with its
  reported details. The text shall wrap within the transcript on desktop and
  phone, use plain text, and meet 4.5:1 contrast.
- **AC-AGENTS-ACP-SESSION-EVENTS-009.2:** An identical report shall keep the
  same row. A report with different details shall update that row at the
  first occurrence's position.
- **AC-AGENTS-ACP-SESSION-EVENTS-009.3:** A qualified report and its paired
  text shall create zero assistant messages, turns, unread markers, and user
  notifications. This applies at startup, during a turn, and while idle.
  The active prompt controls session activity and turn completion.
- **AC-AGENTS-ACP-SESSION-EVENTS-009.4:** An unpaired assistant chunk shall
  follow ordinary message handling. Other warning conditions shall follow
  their applicable handling.
- **AC-AGENTS-ACP-SESSION-EVENTS-009.5:** After a reconnect, page reload, or
  backend restart, chat shall show the last committed details at the same
  timeline position. History replay shall preserve that status.

### REQ-AGENTS-ACP-SESSION-EVENTS-010: Keep session setup and names compatible

- **AC-AGENTS-ACP-SESSION-EVENTS-010.1:** Legacy model, usage and vendor flows shall survive schema refresh. Session references shall remain display-only. Markdown plan paths shall survive decoding and older file plans shall remain readable.
- **AC-AGENTS-ACP-SESSION-EVENTS-010.2:** Only eligible discovery shall use session/options. Mode-dependent, model-dependent, legacy and credential-sensitive probes shall retain setup checks.
- **AC-AGENTS-ACP-SESSION-EVENTS-010.3:** Explicit initial settings shall be applied once and verified against setup results. Resumed provider settings shall survive absent user overrides. Speed choices shall remain selectable without breaking unknown categories.
- **AC-AGENTS-ACP-SESSION-EVENTS-010.4:** A successful local rename shall survive remote normalization, refusal or disconnection. Clearing a label shall remain local. No rename shall start an agent or create a feedback loop.

### REQ-AGENTS-ACP-SESSION-EVENTS-011: Route stable instructions separately

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-011.1:** For qualified clients advertising append support, send stable session instructions once via systemPrompt on setup. Preserve the existing prompt path for unsupported, unverified and passthrough sessions.
- **AC-AGENTS-ACP-SESSION-EVENTS-011.2:** Changing task context shall reach the intended turn exactly once. Setup, resume, v1 load, fallback and replay shall preserve instruction behavior and keep internal text out of user-visible transcripts and title candidates.

### REQ-AGENTS-ACP-SESSION-EVENTS-012: Preserve legacy ACP behavior across SDK upgrades

#### Acceptance criteria

- **AC-AGENTS-ACP-SESSION-EVENTS-012.1:** Eligible structured ACP launches shall offer v2 without a provider allowlist. Only a recognized legacy peer may trigger a fresh v1 process. Ambiguous failures shall remain visible.
- **AC-AGENTS-ACP-SESSION-EVENTS-012.2:** Legacy model selection, usage, plans, vendor dispatch, ordering, backpressure, error classification and cancellation shall remain compatible across SDK pins.
- **AC-AGENTS-ACP-SESSION-EVENTS-012.3:** Every SDK adoption shall replay the sanitized baseline and fail on an unexplained difference in normalized events, requests or outcomes. Report unverified providers individually.

## Out of scope

- Native child sessions, inter-session messages and MCP over ACP remain outside this initiative.
- Compaction or notice presentation outside the chat timeline, such as toasts or task
  list badges.
- Provider text inference beyond qualified Copilot recovery and managed plugin warnings.
- Reclassifying assistant messages and turns from earlier deliveries.
- Starting a compaction from the Kandev UI.

## Provider-specific evidence

[Copilot native compaction](copilot-native-compaction.md) defines the separate vendor subscription, counter evidence, and root usage.
Its normalized timeline entries reuse this presentation without giving generic ACP entries counting authority.

The session-label rule in AC-AGENTS-ACP-SESSION-EVENTS-010.4 preserves local tab names. It permits [pending task title adoption](../../tasks/requirements/agent-generated-titles.md) without a session/set_title echo.
