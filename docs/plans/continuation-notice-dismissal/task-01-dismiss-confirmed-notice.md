---
id: "01-dismiss-confirmed-notice"
title: "Dismiss the confirmed notice"
status: completed
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-002
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-003
acceptance_criteria:
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-002.1
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-002.2
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-003.1
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-003.4
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-003.5
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-003.6
  - AC-PLATFORM-INTERRUPTION-CONTINUATION-003.7
system_design:
  - ../../specs/platform/system-design/provider-interruption-continuation.md
---

# Task 01 · Dismiss the confirmed notice

## Summary

Use the persisted confirmation to dismiss the recovery notice in Task Chat.
Route active-turn cancellation through the existing composer control. A later
interruption can display a new warning in the same session.

## In scope

- Use `continuationActivityConfirmed` inside `retryNoticeVisible` to hide the confirmed notice through `SettledActionMessage`.
- Remove the now-unreachable neutral card branch and `continuationActivityResumed` locale key. Retain the pending warning's phase announcements and translated copy.
- Extend current component and Playwright cases. Update the Interruption continuation section in `docs/public/sessions-and-review.md` with the dismissal and Cancel agent behavior.

## Out of scope

- Backend retry state, persisted message shape, cancellation handlers, and recovery diagnostics.
- Changes to the Chat layout and interaction design beyond the inline notice's lifetime.

## Acceptance

1. Waiting, reconnecting, and continuing without confirmation show recovery feedback and its Cancel action. Missing, false, malformed, or out-of-phase markers follow existing phase visibility.
2. Confirmed activity hides the notice and its Cancel action before turn settlement on desktop and phone. Live Chat, reload, and a second viewer show the running indicator and composer Cancel agent control.
3. The composer control stops the active turn and returns to usable Chat. When cancellation-triggered workflow completion is enabled, the continued turn still settles to `WAITING_FOR_INPUT` without moving or completing the task. Later recovery shows its own warning. Recovery retains its attempt budget and diagnostic metadata.

## ASCII UI preview

**UI-01 · Desktop Task Chat, after continuation activity**

```text
+--------------------------------+
| Continued output               |
| Agent is running               |
|--------------------------------|
| Composer        [Cancel agent] |
+--------------------------------+
```

**UI-02 · Phone Task Chat, after continuation activity**

```text
+---------------------+
| Continued output    |
| Agent is running    |
|---------------------|
| Composer            |
|      [Cancel agent] |
+---------------------+
```

For `003.4`, `003.5`, and `003.7`, check the single transcript scroll region
and the existing composer. The Playwright phone case measures the Cancel agent
target. The [full preview](plan.md#ascii-ui-preview) shows the current cards
and the proposed layout.

## Implementation

1. Replace the old neutral-card component case with `hides a confirmed continuation and shows the next attempt`. First assert absence for an attested running continuation. Rerender the same row ID with an unconfirmed attempt 2. Check the warning, counter, and Cancel action.
2. Change the existing predicate test to expect confirmed notice absence. Keep the checks for unconfirmed phases, strict marker handling, replay, and settled sessions. Run the two Vitest files before the correction to record RED.
3. Apply the visibility guard. Simplify the remaining warning component. Remove the key from the source locales. Regenerate the Traditional Chinese and pseudo locales.
4. Rename the existing Playwright hold cases to the titles in the commands below. Wait for the persisted marker and rendered continued output. Assert running status and absence of both card and recovery Cancel. Repeat after reload and in a second viewer. Keep the native trace, message identity, and hidden-prompt assertions.
5. Click or tap the composer Cancel agent control. Observe the session-scoped `agent.cancel` result and a usable composer. Verify the backend reuses the confirmed continuation's recovery cancellation and settlement. Keep the desktop explicit user `continue` check. On phone, measure a 44 px or greater target and keep the overflow check.
6. In the same session, send `/continuation-output` after the prior turn settles. Wait for a new waiting status row with no confirmed marker. Assert its recovery warning and Cancel control. Use the component test and existing Go budget test for a retry in the same episode.

## Verification

Run from the repository root. Use the fresh desktop build for the immediately
following phone command. Capture the active desktop and phone Chat views using
the existing screenshot attachments and compare them with the previews.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps && pnpm --filter @kandev/web test components/task/chat/messages/interruption-recovery-feedback.test.ts components/task/chat/messages/action-message.test.tsx)
go -C apps/backend test -trimpath ./internal/orchestrator -run '^TestInterruptionContinuationActivity' -count=1
go -C apps/backend test -trimpath ./internal/orchestrator -run '^TestCancelAgentConfirmedContinuationKeepsWorkflowStep$' -count=1
(cd apps/web && pnpm i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium tests/session/provider-interruption-continuation.spec.ts -- --grep 'desktop: confirmed continuation dismisses recovery feedback|desktop: Cancel while waiting prevents native restore')
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-interruption-continuation.spec.ts -- --grep 'phone: confirmed continuation dismisses recovery feedback|phone: pending-tool continuation can be cancelled before dispatch')
(cd apps/web && pnpm exec eslint e2e/tests/session/provider-interruption-continuation.spec.ts e2e/tests/session/mobile-provider-interruption-continuation.spec.ts)
node --test scripts/validate-public-docs.test.mjs
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.test.py
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/components/task/chat/messages/interruption-recovery-feedback.ts`
- `apps/web/components/task/chat/messages/interruption-recovery-feedback.test.ts`
- `apps/web/components/task/chat/messages/transient-retry-notice.tsx`
- `apps/web/components/task/chat/messages/action-message.test.tsx`
- `apps/web/src/locales/{en,ja,ko,pt-pt,zh-cn,zh-hk,zh-tw,pseudo}/chat.json`
- `apps/web/e2e/tests/session/provider-interruption-continuation.spec.ts`
- `apps/web/e2e/tests/session/mobile-provider-interruption-continuation.spec.ts`
- `docs/public/sessions-and-review.md`

## Dependencies

The existing activity confirmation and hold fixtures provide the signal and
reproduction. Use `SessionPage.agentStatus`, `cancelAgentButton`, and
`transientRetryCard` for the rendered assertions.

## Risks

The ordinary `agent.cancel` action reports normal turn cancellation. Assert its
acknowledgement and the idle composer. The pending recovery Cancel cases still
assert the `cancel_retry` outcome. Begin the later interruption after settlement.

## Parallelism

`sequential`

## Inputs

- [Continuation requirements](../../specs/platform/requirements/provider-interruption-continuation.md)
- [Confirmed continuation activity design](../../specs/platform/system-design/provider-interruption-continuation.md#confirmed-continuation-activity)
- [Prior resumed activity package](../continuation-resumed-feedback/plan.md)
- [GitHub issue #5585](https://github.com/kdlbs/kandev/issues/5585)

## Results

Implemented and verified on 2026-11-30.

- RED: `interruption-recovery-feedback.test.ts` expected `retryNoticeVisible("RUNNING", confirmed)` to be `false` and received `true`; `action-message.test.tsx` expected the confirmed card to be absent and found the neutral notice. The focused run failed 2 of 75 cases.
- GREEN: the same focused Vitest command passed all 75 cases after `retryNoticeVisible` began using `continuationActivityConfirmed` and `TransientRetryNotice` rendered only the warning variant.
- Removed `chat:continuationActivityResumed` from the source catalogs and regenerated the Traditional Chinese and pseudo locales. `pnpm i18n:check` passed.
- Plain composer `agent.cancel` now reuses the confirmed continuation's recovery cancellation context and settlement when that accepted prompt still owns the running turn. The focused backend regression enables cancellation-triggered workflow completion, settles to `WAITING_FOR_INPUT`, keeps the workflow step unchanged, and leaves the `cancelled` recovery disposition available. It failed on `step2` before the routing fix. Ordinary cancellation for other turns still triggers configured completion.
- Review fixup moved settlement inside the guarded cancellation operation after turn reconciliation and before the operation releases other callers. Settlement verifies the captured continuation still owns the settled session and that no replacement turn is active. `TestContinuationSettlementSkipsReplacedTurn` proves a successor turn is left open with no cancellation disposition.
- Documentation now describes dismissal, the normal running indicator, the composer Cancel agent control, and the no-advance cancellation outcome.
- Desktop Playwright: the confirmed `read-hold` continuation hides the card and recovery Cancel before settlement, after reload, and in a second viewer; composer Cancel agent settles the turn; a later `/continuation-output` interruption shows its own warning. The pre-dispatch `session.recover` Cancel case still passes.
- Phone Playwright: the confirmed `pending-v3-hold` continuation applies the same dismissal, reload, and second-viewer rule. The composer Cancel agent target measures at least 44 px, cancellation returns usable Chat, and a later `/continuation-output` warning keeps the document free of horizontal overflow. The pre-dispatch Cancel case still passes.
- The focused Go continuation-activity suite, the confirmed-continuation cancellation regressions (including replacement-turn protection), their race run with ordinary cancellation coverage, the full orchestrator package, web typecheck, Oxlint, ESLint on both E2E specs, public-doc validation, spec catalog validation, spec linter, and `git diff --check` passed.
