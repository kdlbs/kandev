---
status: active
system: platform
created: 2026-10-02
updated: 2026-12-25
owners:
  - Kandev
---

# Provider interruption continuation requirements

## Overview

Recover an interrupted interactive conversation without resending instructions
that have already produced work. Platform owns shared recovery admission,
scheduling, cancellation, and feedback. Agents owns provider capability
translation; Tasks owns conversation records, prompt admission, and workflow
transitions.

This extends [Provider Error Recovery](provider-error-recovery.md) with a
separate continuation contract. Its original-prompt replay fence remains in
criteria `.8` and `.15`; eligible post-output recovery uses the normal
continuation path described here, without an installation opt-in.

Continuation permits output and successfully completed foreground tools,
including shell, write, and MCP tools. On a supported retained Cursor runtime,
recognized transport loss also permits continuation with pending foreground tools.
Cursor owns subsequent inspection and retries of that work. Kandev does not
guarantee that the tools stopped, that their results remain available, or that
Cursor avoids repeated or overlapping actions. The same Cursor conversation receives the internal prompt
`continue`; that prompt does not appear in Kandev chat history. Continuation does
not authorize original-prompt replay or promise exactly-once agent actions.

These restrictions govern transport-loss continuation and native restoration.
The separate [capacity contract](transient-turn-runtime-continuity.md#req-platform-turn-continuity-003-continue-after-model-capacity-errors) permits completed effects on the same usable runtime.
It does not authorize restoration or original-prompt replay after those effects.

## Terminology

- **Replay:** Resend the original user prompt following a failed attempt.
- **Continuation:** Restore the same provider conversation and send a new
  instruction to continue its unfinished work using existing history.
- **Recovery episode:** The original interruption and its automatic recovery
  attempts, ending on successful turn completion, cancellation, supersession,
  exhaustion, or a refusal to proceed.
- **Completed foreground work:** Every observed foreground tool has an
  unambiguous provider-reported successful completion. Completion says that
  the tool finished; it does not say that the action is safe to repeat.

## Requirements

### REQ-PLATFORM-INTERRUPTION-CONTINUATION-001: Safe conversation continuation

**Intent:** Temporary provider failures should not require intervention
when conversation restoration and the interrupted work are unambiguous.

#### Acceptance criteria

- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.1:** A current,
  high-confidence short-retryable provider failure in a supported
  concrete-profile task session shall permit continuation after assistant or
  thought output when the provider conversation is restorable and all foreground
  tool outcomes are known and successful, or meet criterion `001.8`. Unsupported providers, passthrough,
  dynamic routing, Office, and utility invocations shall retain their existing
  policies.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.2:** A turn containing only
  successfully completed foreground tools shall be eligible regardless of
  tool category, including writes, shell commands, and MCP invocations.
  Criterion `001.8` permits observed pending foreground tools on a retained
  Cursor runtime. Outside that exception, pending tools require manual recovery.
  [OpenCode storage failure recovery](opencode-storage-failure-recovery.md)
  defines a separate exception for failed tools.
  Failed, provider-cancelled, unknown, malformed, or conflicting outcomes,
  active background work, subagents, and unresolved or denied permissions
  shall require manual recovery. Missing or stale evidence shall never
  authorize continuation.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.3:** Automatic continuation shall
  preserve the task session, workspace, provider conversation, selected
  execution profile, model, mode, and permission settings. It shall retain
  the transcript and tool results already persisted by Kandev. The
  [runtime continuity contract](transient-turn-runtime-continuity.md) preserves
  a proven usable runtime; otherwise, restore the provider's saved history
  under the same native session ID. It shall send
  the exact context-independent prompt `continue` instead
  of the original prompt or its attachments, and never silently create a fresh
  conversation or switch providers. Failed restoration shall preserve the
  saved conversation identity.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.4:** Existing original-prompt
  replay shall remain restricted to known attempts with no output or tool
  activity. Continuation eligibility shall not make such attempts replay-safe
  or change dynamic fallback eligibility.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.5:** Recovery shall begin only
  after the interrupted provider prompt has settled. Provider-owned recovery
  that resumes output before settlement shall not start a second recovery
  loop. Ambiguous continuation-prompt acceptance shall require manual recovery
  rather than resending the continuation.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.6:** Automatic `continue`
  shall be an internal dispatch, absent from user-message rows, live chat,
  paginated history, reload, other viewers, and desktop or phone prompt history.
  An explicit user-authored message containing `continue` shall remain visible.
  Recovery status, accepted-turn identity, attempts, and agent output shall
  remain observable.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.7:** Supported short-retryable
  resource exhaustion and provider availability failures shall use the same
  continuation admission and episode owner as transport interruptions. Their
  presentation shall retain the actual condition and shall not claim that a
  connection dropped without transport evidence. Hard quota/authentication
  errors and unknown diagnostics shall not enter this path.

- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.8:** After recognized transient
  transport loss settles a prompt on a supported retained Cursor runtime,
  pending foreground tools shall not prevent automatic continuation.
  This includes a turn with both completed and pending tools.
  Kandev shall preserve the same conversation and send the existing internal
  `continue` instruction without waiting for tool termination or a terminal result.
  Cursor shall remain responsible for deciding how to inspect or retry the work.
  Missing tool results do not establish failure, rollback, or safe repetition.
  Known failed/cancelled tools, permissions, background work, and ownership
  exclusions in `001.2` remain applicable. Runtime replacement does not qualify
  for this exception. Other failure categories retain their existing policy.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.9:** Pending-tool continuation
  shall preserve observed tool history and completed results without inventing
  successful tool completion. Kandev shall not replay the original user request
  or directly redispatch a tool. Its recovery guarantees concern prompt ownership
  and dispatch count, not the number of actions Cursor chooses to execute.
  Older components without this continuation policy shall retain their prior
  pending-tool behavior.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.10:** A current-prompt Cursor
  `session/prompt` error returned by the peer shall be recognized as transient
  transport loss (`agent_transport_lost`) when it has code `-32603`, message
  exactly `Internal error`, and `data` that is an object containing only the
  string field `details` equal to `WritableIterable is closed`. Kandev shall
  present a fixed Kandev-authored Cursor diagnostic naming the stream closure,
  attach the prompt's continuation evidence, and retain the runtime. Criteria
  `001.2` and `001.8` then decide continuation. A bare `-32603`, a missing,
  `null`, or differently shaped `data`, extra fields, another `details` value,
  another adapter, a local failure, or a stale prompt shall keep manual
  recovery. A successful result for the same request shall settle normally
  without continuation, and Kandev shall not infer completion from
  Cursor-internal logs. Raw `data` shall not cross the
  [diagnostic boundary](provider-error-recovery.md); this exact envelope and
  criterion `001.11` are the only exceptions to provider error criterion `.24`.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-001.11:** The recognition, evidence,
  retention, and negative-shape rules of criterion `001.10` shall also apply
  when `details` equals
  `[canceled] http/2 stream closed with error code CANCEL (0x8)`. Kandev shall
  present the same fixed HTTP/2 stream-reset diagnostic used for the
  `RetriableError` message form of this failure. A turn with output or tool
  activity shall never replay its original prompt. Context cancellation,
  deadline, and user cancellation shall not match.

### REQ-PLATFORM-INTERRUPTION-CONTINUATION-002: Bounded recovery ownership

**Intent:** Recovery should survive a brief connectivity gap while remaining
bounded and subordinate to user actions.

#### Acceptance criteria

- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.1:** One recovery episode shall
  own at most five additional automatic attempts, shared by conversation
  restoration and continuation. Its nominal delays shall be 5, 10, 20, 40,
  and 60 seconds. A confirmed transient restoration failure before prompt
  dispatch shall consume an attempt and use the next delay; hard,
  unclassified, and ambiguous failures shall stop automatically. Model output
  alone shall not replenish the episode budget.
  Eligible retained-runtime model-capacity recovery uses the narrower
  [capacity timing amendment](transient-turn-runtime-continuity.md#req-platform-turn-continuity-003-continue-after-model-capacity-errors)
  instead; transport-loss restoration retains this five-attempt policy.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.2:** Cancel, stop, archive,
  delete, start fresh, a new user prompt, and model or profile changes shall
  supersede pending automatic work. Late callbacks shall not resume the old
  episode or affect its successor. Cancelling waiting recovery shall expose
  the normal composer when runtime continuity is proven, or manual recovery
  actions otherwise; cancelling dispatched continuation shall stop that turn
  through the ordinary cancellation path.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.3:** Browser reload or multiple
  viewers shall not dispatch additional attempts. Backend shutdown shall
  cancel recovery. After backend restart, an abandoned process-local recovery
  episode shall expose manual recovery and no live countdown, without
  automatically repeating an uncertain dispatch.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.4:** An interrupted turn shall
  remain identifiable as interrupted. Starting recovery shall not report
  successful task completion, advance a workflow, drain queued work ahead of
  recovery, or complete a CI-fix outcome. Normal successful continuation shall
  return to existing completion processing exactly once.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.5:** Supported interruption
  continuation shall be available in every shipped profile without enabling a
  feature toggle or setting an environment variable. Former configuration
  values and stored overrides, including false values, shall not disable it.
  Continuation shall still require the safety and ownership evidence in
  criteria `001.1` through `001.5`.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-002.6:** Feature Toggles and the
  public feature-state response shall omit
  `features.providerInterruptionContinuation`. Its former key and environment
  variable shall remain permanently reserved against reuse. Upgrade shall
  preserve existing conversations and stored overrides without rewriting
  history or redispatching an interrupted turn solely because recovery is now
  available by default.

### REQ-PLATFORM-INTERRUPTION-CONTINUATION-003: Accurate recovery feedback

**Intent:** Users should know whether recovery is waiting, reconnecting,
continuing, exhausted, or deliberately unavailable.

#### Acceptance criteria

- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.1:** Desktop and phone task chat
  shall show at most one current recovery notice. Before confirmed resumed
  activity, it shall contain the selected
  provider, mode of recovery, scheduled attempt, maximum attempts, countdown
  when waiting, and visible Cancel action. Reconnecting and continuing shall
  have distinct labels; a countdown shall not imply browser-owned retry.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.2:** A failure for which no
  automatic attempt was dispatched shall not say retries were exhausted.
  Manual recovery shall distinguish unsafe or unknown work, unsupported
  restoration, missing evidence, cancellation, and exhaustion. Only a genuinely
  exhausted episode shall claim exhaustion; its displayed count shall reflect
  attempts actually started. Historical failure records shall remain readable
  after the former release toggle is removed.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.3:** Success, cancellation,
  exhaustion, supersession, or shutdown shall retire actionable retry notices.
  Reload and another viewer shall not resurrect a resolved countdown after
  successful cleanup. A failed cleanup shall retain diagnostics and remain
  eligible for later cleanup without creating another actionable notice.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.4:** Phone recovery shall remain
  inline in Chat, use one vertical scroll owner, expose controls of at least
  44px, wrap technical details, and avoid horizontal document overflow. Status
  changes shall be announced without stealing focus or announcing every
  countdown tick. All product copy shall be localized.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.5:** When activity from the
  accepted continuation confirms that the agent resumed work, Chat shall dismiss
  the recovery notice and its Cancel action before the turn ends. The active turn
  shall use the normal running indicator and the composer's Cancel agent control.
  Dismissal shall preserve the failure diagnostics, retry budget, and dispatch and
  cancellation behavior defined by `002.1` and `002.2`.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.6:** A running session state or
  accepted continuation alone shall not establish resumed activity.
  At least one non-empty assistant or reasoning output, or attributable foreground
  tool event, shall establish resumed activity for that accepted continuation.
  Previous executions, previous prompts, historical output, provider diagnostics,
  and background or nested work shall not clear a current recovery warning.
  Ambiguous activity shall retain the existing feedback until valid evidence arrives.
- **AC-PLATFORM-INTERRUPTION-CONTINUATION-003.7:** Live updates, reload, and
  another viewer shall apply the same dismissal rule in desktop and phone Chat.
  If a subsequent interruption enters recovery, Chat shall show its current failure
  and remaining attempts. Activity from an earlier attempt shall leave the new
  warning visible until confirmation for the current continuation or recovery
  settlement.

## Out of scope

- Original-prompt replay after completed tools, and automatic continuation
  after unknown or invalid tool evidence outside criterion `001.8`.
- Exactly-once execution guarantees for arbitrary agent actions.
- Detecting Wi-Fi changes, altering host networking, HTTP compatibility modes,
  provider purchase/authentication, or interpreting inactivity as a failure.
- New provider switching, dynamic candidate policies, persistent retry jobs,
  response-attempt transcript retraction, or unverified provider support.

## System design and delivery

- [System design](../system-design/provider-interruption-continuation.md)
- [Hidden continuation and truthful Cursor errors plan](../../../plans/cursor-hidden-continuation/plan.md)

- [Original implementation package](../../../plans/provider-interruption-continuation/plan.md)
- [Continuation graduation package](../../../plans/provider-interruption-continuation-graduation/plan.md)

- [Pending-tool continuation package](../../../plans/cursor-pending-tool-continuation/plan.md)
- [Resumed activity feedback package](../../../plans/continuation-resumed-feedback/plan.md)
- [Confirmed continuation notice dismissal package](../../../plans/continuation-notice-dismissal/plan.md)
- [Cursor prompt-stream loss package](../../../plans/cursor-prompt-stream-closed/plan.md)
- [Cursor prompt HTTP/2 reset package](../../../plans/cursor-prompt-http2-reset/plan.md)
