---
id: "02-chat"
title: "Restore status rows under their prompts"
status: complete
wave: 2
depends_on: ["01-completion"]
plan: "plan.md"
requirements:
  - REQ-UI-EMPTY-TURN-NOTICE-001
acceptance_criteria:
  - AC-UI-EMPTY-TURN-NOTICE-001.1
  - AC-UI-EMPTY-TURN-NOTICE-001.2
  - AC-UI-EMPTY-TURN-NOTICE-001.3
  - AC-UI-EMPTY-TURN-NOTICE-001.4
  - AC-UI-EMPTY-TURN-NOTICE-001.5
  - AC-UI-EMPTY-TURN-NOTICE-001.6
  - AC-UI-EMPTY-TURN-NOTICE-001.7
  - AC-UI-EMPTY-TURN-NOTICE-001.8
  - AC-UI-EMPTY-TURN-NOTICE-001.9
  - AC-UI-EMPTY-TURN-NOTICE-001.10
  - AC-UI-EMPTY-TURN-NOTICE-001.11
  - AC-UI-EMPTY-TURN-NOTICE-001.12
  - AC-UI-EMPTY-TURN-NOTICE-001.13
  - AC-UI-EMPTY-TURN-NOTICE-001.14
  - AC-UI-EMPTY-TURN-NOTICE-001.15
  - AC-UI-EMPTY-TURN-NOTICE-001.17
  - AC-UI-EMPTY-TURN-NOTICE-001.16
system_design:
  - ../../specs/ui/system-design/empty-turn-notice.md
---

# Task 02 · Restore status rows under their prompts

## Summary

Unify live and hydrated projection. Join turns with loaded messages before
filtering. Retain the existing slash parser and configuration precedence.
Use i18next in every locale. Add mock prompt handling for ordinary non-slash
fixture text and a mock-only structured block in the prompt response.
Use one localized warning key for all agents. Render from the saved outcome
even when the active agent changes or its profile is unavailable. Keep the existing slash scenario intact.

## In scope

Under `apps/web/` extend `lib/ws/handlers/empty-turn-notice.test.ts`
with “prefers explicit block over slash hint” (.4–.8, .14). In
`hooks/use-processed-messages.test.ts` add “restores one row in either hydration order”
(.1–.3, .16, .17), including a provider switch before reload. Exercise exclusions and late results in
`hooks/processed-message-filtering.test.ts` and
`lib/ws/handlers/empty-turn-configuration-feedback.test.ts` (.9–.13, .15).

## Out of scope

Historical inference, raw provider logs and workflow changes.

## Acceptance

- One row per eligible prompt survives reconnect, reload, duplicate Core and live delivery, and opening chat after completion.
- Same-turn late output hides the row. Another turn’s output does not. Configuration expiry, cancellations, recovery and passthrough stay unchanged.
- Compare both rendered widths with the preview. Check idle state, keyboard focus, scroll and a successful follow-up.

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

[Combined preview](plan.md#ascii-ui-preview)

## E2E tests

In `apps/web/e2e/tests/chat/empty-turn.spec.ts` (chromium) and
`mobile-empty-turn.spec.ts` (mobile-chrome), add “keeps the correct outcome
under each prompt”. Send a plain prompt with usage_update and end_turn, then
a simulated block through the mock dialect in the same session. Check order, severity and
single counts live, after reconnect and after reload. Submit a visible reply
after each outcome. Keep slash coverage. Confirm cancellation and configuration
produce no durable hint (.1–.8, .12–.17).

## Verification

```bash
make -C apps/backend build
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/ws/handlers/empty-turn hooks/processed-message-filtering hooks/use-processed-messages)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/empty-turn.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-empty-turn.spec.ts)
git diff --check
```

## Files likely touched

Under `apps/web/`:
- `lib/ws/handlers/empty-turn-notice.ts`, `lib/types/http.ts`
- `hooks/{use-processed-messages,processed-message-filtering}.ts`
- `components/task/chat/messages/status-message.tsx`, `src/locales/*/chat.json`

Also `apps/backend/cmd/mock-agent/{handler,scenarios}.go`.

## Dependencies

Task 01 supplies the saved outcome and event contract.

## Risks

A partial page can omit the prompt or a visible reply. Require a committed outcome and a loaded anchor.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/ui/requirements/empty-turn-notice.md) and
[design](../../specs/ui/system-design/empty-turn-notice.md). Decimal references use REQ-UI-EMPTY-TURN-NOTICE-001.

## Results

Completed.

- `readReplyOutcome` and the committed-outcome branch in
  `computeEmptyTurnNotice` prefer `empty`/`content_filtered`, suppress `none`
  and keep a valid live configuration receipt first.
- `hooks/processed-turn-reply-outcomes.ts` indexes the transcript once and joins
  loaded prompts with session-scoped turn outcomes, reuses the live notice
  builder/id, omits unanchored rows, and reconciles existing synthetic rows
  against committed outcomes: `none` removes a stale hint, `content_filtered`
  replaces stale generic text, and configuration receipts are preserved.
  Already-matching rows keep array identity, and late-output supersession stays
  with the existing filter.
- `useChatPanelState` derives outcomes from `turns.bySession` metadata and
  passes available commands for the slash hint.
- Added the localized content-filter warning (all locales), the neutral
  “finished without a reply” copy, and mock `e2e:<scenario>` plain-prompt
  handling plus the explicit `content-filter` fixture.
- Desktop and mobile E2E specs pass: live neutral/filter rows are asserted
  under their own prompts, survive a client reconnect without reload, and are
  restored under the right prompts after reload. A distinct follow-up reply is
  asserted, and the slash hint remains covered.
- E2E waits on session turn completion before asserting notices and verifies
  the persisted `empty`/`content_filtered` outcomes in the backend turn
  snapshot after reload.
- `pnpm run lint`, `pnpm run typecheck`, `pnpm run i18n:check` and the focused
  Vitest suites pass.
