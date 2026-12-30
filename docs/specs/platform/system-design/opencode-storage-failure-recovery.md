---
status: draft
system: platform
created: 2026-12-30
requirements:
  - REQ-PLATFORM-OPENCODE-STORE-RECOVERY-001
---

# OpenCode storage failure recovery system design

## Purpose and boundaries

This design adds one recognized failure to the existing transient retry owner
(`handleTransientFailure`). It adds no new timer, queue, or persisted schema.

## Requirement mapping

| Criteria | Design section |
| --- | --- |
| `.1`, `.8` | [Recognition](#recognition) |
| `.2` to `.5` | [Continuation](#continuation) |
| `.6`, `.7` | [Feedback](#feedback) |

## Recognition

The OpenCode ACP dialect recognizes a peer `session/prompt` error with exactly:

- code `-32603`
- message `Internal error: Failed to execute statement`
- data `{"errorName":"unknown","service":"session"}`

This is the envelope captured from OpenCode 2.6.7. It sets the adapter-owned
`ProviderError.ErrorKind` to `opencode.session_store_failure`. Raw data does not
cross the diagnostic boundary. `routingerr` maps that kind, for `opencode-acp`
only, to the new code `agent_storage_unavailable`: transient, high confidence,
auto-retryable, not fallback-allowed. `isShortRetryable` accepts it for Kanban;
the Office decision must remain unchanged.

The envelope does not name the cause. The server log shows `database is locked`,
but other SQL errors share the message. The five-attempt limit bounds those.

The OpenCode plugin is not used. Its events cover scheduled turns, while the
prompt response already reports this failure.

## Continuation

A new support value, `opencode_live_session_settled_tools_v1`, is emitted by the
OpenCode dialect only for a recognized storage failure. Its snapshot:

- treats `completed` and `failed` as settled;
- tracks outstanding tool IDs, so the 256-tool limit applies to unsettled calls
  and IDs, not to the length of the turn;
- marks unresolved permissions, background shells, subagents, and malformed or
  unmatched updates as ineligible;
- is captured before prompt-end cleanup cancels or settles tool calls.

The orchestrator admits it through a new `agent_store_live` continuation policy,
which requires `PromptFailureDispositionRetainRuntime` and the existing task,
native-ID, execution, generation, queue, and profile checks. It dispatches with
`retryRetainedRuntimeContinuation` and never restores or replaces the runtime.
An older backend rejects the unknown support value; an older agentctl sends no
recognized kind. Both keep manual recovery.

Attempts with no output or effects use the existing replay path.

## Feedback

Retry status and terminal failure messages carry
`failure_code: agent_storage_unavailable`. The web client selects the compact
amber row from that code, reusing the retry card's amber tokens, the existing
Cancel action, `useContinueTurnError`, and turn-error dismissal. Where the
terminal message offers runtime recovery actions, the existing card remains.
The recovering and stopped states are one row: settling the episode retires the
retry notice before the stopped message appears, and the client renders only the
latest of the two.
New copy is localized in every supported locale.

## Persistence

No migration. A pending retry is process-local and follows the existing restart
behavior.

## Observability

Existing retry scheduling logs include task, session, attempt, and delay. Add the
failure code and continuation refusal reason.

## Related decisions

- [Continue after failed tools](../../../decisions/2026-12-30-continue-after-failed-tools-on-store-failure.md)
