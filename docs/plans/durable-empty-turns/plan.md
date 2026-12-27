---
created: 2026-12-14
status: implemented
requirements:
  - REQ-UI-EMPTY-TURN-NOTICE-001
system_design:
  - ../../specs/ui/system-design/empty-turn-notice.md
legacy_specs: []
---

# Preserve empty and blocked replies in task chat

## Overview

[Issue #5876](https://github.com/kdlbs/kandev/issues/5876) reports four usage-only
turns. Trace a plain prompt through usage_update, end_turn, then reload.
Service.completeTurn closes the turn before computing had_output.
maybeEmitEmptyTurnNotice creates a browser message only. A fresh client lacks
that message. The capture cannot explain a missing live row or establish that
Copilot sent its local filter flag. The existing test sends a slash command
after subscribing and checks only live feedback.

## Scope

Save the terminal outcome first, then render it in structured task chat.
Exclude historical backfill, CLI log inspection, new retries and workflow changes.

## Technical approach

Follow the [design](../../specs/ui/system-design/empty-turn-notice.md) and [acceptance criteria](../../specs/ui/requirements/empty-turn-notice.md).
Use existing metadata in CompleteTurnWithConversationReceipt and CompleteTurn.
Project by turn id with computeEmptyTurnNotice and filterVisibleMessages.
This avoids introducing an agent message that could affect output counts.

| Provider and transport | Evidence | Expected fallback or outcome | Check |
| --- | --- | --- | --- |
| Claude, Codex, Copilot and other ACP dialects | Clean end_turn, optional usage | Ordinary hint for empty prompt result | Table across dialects including issue fixture |
| ACP v2 | Settled matching end_turn | Same ordinary hint | Turn settlement test |
| Codex App Server | Root completed via immediate response or notification | Same ordinary hint without ACP stop reason | Both terminal paths |
| Codex App Server | Interrupted, failed, child or unknown status | No empty row even with no error text | Adapter negative cases |
| Any structured adapter | Explicit normalized content_filtered | Shared warning | Per-agent service cases and mock ACP browser flow |
| Any adapter | Unspecified refusal, cancellation or malformed filter data | No inferred block, preserve ordinary success if independently established | Adapter negative cases |
| CLI passthrough | No chat output | No row | Hydration filter |

## ASCII UI preview

### Task chat after reload (desktop and phone)

Before, only the prompt remains. After, each prompt owns its own row.

```text
You   Summarize the changes
 (i)  The agent finished without a reply.

You   Try again
 (!)  A content filter blocked the response.

[ Message the agent...                       ] [Send]
```

For AC .3, .5, .14 and .16 require one neutral or warning row directly
under its prompt and an idle composer. On phones wrap within the chat column
with the same reading order. Icons and spacing are illustrative. Use localized
text and shared status tokens. Verify both Playwright projects below.

## Tests

Decimal references use REQ-UI-EMPTY-TURN-NOTICE-001.

Under `apps/backend/internal/` start with
`task/service/service_turns_output_test.go` extending TestCompleteTurn_PublishesHadOutput
to assert the saved outcome after a fresh read (.1–.3, .9–.12, .15).
Today only the event carries the boolean. Add TestReplyOutcomeReceipt in
`task/repository/sqlite/reply_outcome_test.go` for atomic replay and retry (.3, .15).
Under `agentctl/server/adapter/transport/` add TestReplyDisposition to
`acp/reply_disposition_test.go` (Claude, Codex, Copilot, mock and unknown
dialects), `acpv2/turn_test.go` and `codexappserver/adapter_test.go`.
Assert ordinary success, excluded terminals and generation isolation. Exercise
both Codex paths, child isolation and interruption without an error message.
In the service table feed identical explicit filter events for each agent and
assert identical stored and published outcomes (.14, .17).

Under `apps/web/` extend `lib/ws/handlers/empty-turn-notice.test.ts`
with “prefers explicit block over slash hint” (.4–.8, .14). In
`hooks/use-processed-messages.test.ts` add “restores one row in either hydration order”
(.1–.3, .16, .17), including a provider switch before reload. Exercise exclusions and late results in
`hooks/processed-message-filtering.test.ts` and
`lib/ws/handlers/empty-turn-configuration-feedback.test.ts` (.9–.13, .15).

## E2E tests

In `apps/web/e2e/tests/chat/empty-turn.spec.ts` (chromium) and
`mobile-empty-turn.spec.ts` (mobile-chrome), add “keeps the correct outcome
under each prompt”. Send a plain prompt with usage_update and end_turn, then
a simulated block through the mock dialect in the same session. Check order, severity and
single counts live, after reconnect and after reload. Submit a visible reply
after each outcome. Keep slash coverage. Confirm cancellation and configuration
produce no durable hint (.1–.8, .12–.17).

## Work orders

- [x] [Task 01 · Record the reply outcome at completion](task-01-completion.md)
- [x] [Task 02 · Restore status rows under their prompts](task-02-chat.md)

## Verification results

Implemented.

- `streams.ReplyDisposition` is normalized in ACP, ACP v2 and Codex App
  Server. ACP maps only a clean `end_turn` to `completed`; ACP v2 does the
  same for a settled matching terminal. Codex App Server preserves the root
  turn status on both the immediate start response and `turn/completed`;
  interrupted or failed turns are `excluded` even without error text. The mock
  ACP dialect supplies the only explicit `content_filtered` marker.
- Lifecycle forwards the disposition on the ready payload, the watcher parses
  it, and the orchestrator binds it to the captured turn and prompt generation
  before settlement. Duplicate or superseded generations cannot supply
  evidence for another prompt.
- The SQLite completion transactions compute the outcome from the same indexed
  turn messages, share the allowlist and configuration-receipt validation, and
  persist `reply_outcome` atomically with `completed_at`. Both the receipt and
  non-receipt writers take the session turn-write authority before the reread.
  Retries preserve the first terminal decision; a failed transaction leaves no
  completion marker. PostgreSQL-gated tests cover lock blocking and concurrent
  duplicate completion with a metadata patch, and pass against a local
  PostgreSQL container.
- Task chat prefers a committed `empty` or `content_filtered` outcome, keeps
  live configuration feedback first, suppresses every `none` outcome, and
  projects one deterministic row under each loaded prompt. Existing live
  synthetic rows are reconciled in place: `none` removes a stale hint,
  `content_filtered` replaces stale generic text, and configuration receipts
  are preserved. The transcript is indexed once per render, avoiding prefix
  copies for long histories. Older servers keep the transient `had_output`
  fallback.
- The mock agent accepts ordinary `e2e:<scenario>` prompt text so browser
  tests exercise a non-slash prompt, and its `content-filter` fixture attaches
  the explicit structured marker.
- Desktop and mobile E2E specs (`tests/chat/empty-turn.spec.ts` and
  `mobile-empty-turn.spec.ts`) pass both projects: slash hint, live
  neutral/filter rows under their own prompts, a reconnect without reload, a
  distinct follow-up reply, and one restored row per prompt after reload.
- Focused backend coverage: `TestReplyDisposition` (ACP), ACP v2 turn tests,
  Codex App Server disposition tests, lifecycle payload/generation tests,
  `TestCompleteTurnWithOutcome*`, and `TestReplyOutcomeReceipt`. Frontend
  coverage: durable outcome notice tests, live/restored row projection and
  stale-row reconciliation tests, no-churn array reuse, filtering exclusions,
  i18n check, lint and typecheck. `make -C apps/backend build`,
  `make -C apps/backend test`, `go build ./...`, the touched Go package tests,
  `pnpm run lint`, `pnpm run typecheck` and `pnpm run i18n:check` pass.

## Risks

Only the mock dialect supplies simulated filter evidence. Verify each real
protocol mapping with a captured or documented structured field. The reported
capture warrants only the neutral row. Codex App Server currently emits a
completion without the native status, so requiring end_turn would miss it.
A duplicate completion must never replace a saved exclusion with an empty hint.
