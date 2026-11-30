---
created: 2026-11-30
status: implemented
requirements:
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-002
  - REQ-PLATFORM-INTERRUPTION-CONTINUATION-003
system_design:
  - ../../specs/platform/system-design/provider-interruption-continuation.md
legacy_specs: []
---

# Dismiss the confirmed continuation notice

## Overview

Dismiss the inline recovery notice when the accepted continuation resumes work.
The normal running indicator and composer Cancel agent control cover the active
turn on desktop and phone. One work order delivers the renderer change, tests,
and user guidance. [GitHub issue #5585](https://github.com/kdlbs/kandev/issues/5585)

## Evidence and root cause

`retryNoticeVisible` returns true for `retrying` continuation notices with any
recognized phase, including `continuing` while the session is `RUNNING`.
`TransientRetryNotice` uses the persisted confirmation to render **Agent resumed**
and keeps the card's Cancel action. Terminal recovery cleanup retires the notice.

The smallest reproduction is the existing `ActionMessage` test with `RUNNING`,
continuation mode, continuing phase, and `recovery_activity_confirmed: true`.
The [desktop `read-hold` and phone `pending-v3-hold` cases](task-01-dismiss-confirmed-notice.md#verification)
reproduce it in Task Chat with a real persisted marker. The desktop case also
reproduces it after reload and in a second viewer.

Platform owns the shared recovery lifecycle and the resulting Chat feedback.
`AC-PLATFORM-INTERRUPTION-CONTINUATION-003.5` and `003.7` define the updated lifetime.
`003.1`, `003.4`, and `003.6` cover the pending notice, phone controls, and
confirmation rules. `002.1` and `002.2` govern retry ownership and cancellation.
[Requirements](../../specs/platform/requirements/provider-interruption-continuation.md#req-platform-interruption-continuation-003-accurate-recovery-feedback)

## Scope

### In scope

- Derive notice visibility from the current persisted message. Apply it on live updates, reload, and a second viewer.
- Remove the superseded neutral card rendering and its locale key. Keep the normal running indicator and composer action available.
- Cover the phase transition and later recovery on desktop and phone. Update the Interruption continuation section of the public session guide during implementation.

### Out of scope

- Recovery admission, attempt budgets, native dispatch, notice storage and retirement, and cancellation handlers.
- Recovery for legacy replay, launch failures, and other manual recovery actions.

## Technical approach

Call `continuationActivityConfirmed` from `retryNoticeVisible`. It recognizes
boolean `true` on a retry row in continuation mode and continuing phase.
`SettledActionMessage` already returns `null` when this predicate hides the row.
`MessageListFooter` renders that child alongside the normal `AgentStatus`.
This path serves desktop and phone without any viewer-local dismissal state.
[System design](../../specs/platform/system-design/provider-interruption-continuation.md#confirmed-continuation-activity)

The persisted status and its actions remain available to the backend recovery
owner. A subsequent admitted failure writes new phase metadata to the notice and
uses the remaining budget for that episode. The next render uses those metadata.
The composer Cancel agent control keeps sending `agent.cancel`. While the
confirmed continuation still owns the running turn, the backend reuses that
recovery owner's cancellation context and settlement, so the turn settles
without evaluating `on_turn_complete` and keeps the `cancelled` recovery
disposition. Settlement runs inside the cancellation operation while the
per-session guard is held, after turn reconciliation and before the operation
releases other callers. It verifies the captured continuation still owns the
settled session and that no replacement turn is active. Other turns keep ordinary
cancellation. The pending card's Cancel action uses `session.recover` with
`cancel_retry`.

Apply the guard to Cursor transport-loss continuation and retained-capacity
continuation that publishes the same marker. Rows with absent or malformed
confirmation follow current phase visibility. Existing replay retries follow
their current state-based visibility.

## ASCII UI preview

**UI-01 · Desktop Task Chat, after continuation activity**

```text
Current                              Proposed
+--------------------------------+   +--------------------------------+
| Continued output               |   | Continued output               |
| Agent is running               |   | Agent is running               |
| Agent resumed         [Cancel] |   |--------------------------------|
|--------------------------------|   | Composer        [Cancel agent] |
| Composer        [Cancel agent] |   +--------------------------------+
+--------------------------------+
```

**UI-02 · Phone Task Chat, after continuation activity**

```text
Current                   Proposed
+---------------------+   +---------------------+
| Continued output    |   | Continued output    |
| Agent is running    |   | Agent is running    |
| Agent resumed       |   |---------------------|
| [Cancel           ] |   | Composer            |
|---------------------|   |      [Cancel agent] |
| Composer            |   +---------------------+
|      [Cancel agent] |
+---------------------+
```

For a pending attempt, the notice still sits between the transcript status and
composer. On phones it uses the shipped inline recovery pattern with a separate
touch-sized action. The single transcript scroll region and safe-area composer
support ongoing Chat. The phone Cancel agent target is at least 44 px. Spacing
and button labels in the sketches represent the existing controls. The desktop
and phone Playwright cases check `003.1`, `003.4`, `003.5`, and `003.7`.

## Tests

- `003.5` and `003.7` use `hides a confirmed continuation and shows the next attempt` in `action-message.test.tsx`. The first card-absence assertion is the RED check.
- `003.1`, `003.5`, and `003.6` use the existing phase and marker tests in `interruption-recovery-feedback.test.ts` and the malformed-marker cases in `action-message.test.tsx`.
- `002.1`, `002.2`, `003.6`, and `003.7` use `TestInterruptionContinuationActivity*` in `provider_interruption_activity_test.go`. These tests cover the same episode, accepted prompt identity, and stale callbacks.
- `002.2` and `003.5` use `TestCancelAgentConfirmedContinuationKeepsWorkflowStep` in `provider_interruption_cancel_workflow_test.go`. It enables cancellation-triggered workflow completion and checks `WAITING_FOR_INPUT`, an unchanged workflow step, and the cancelled recovery disposition.
- `002.2` also uses `TestContinuationSettlementSkipsReplacedTurn`. It proves guarded settlement leaves a successor turn open and persists no cancellation disposition for the replaced continuation.

## E2E tests

- `chromium` extends `provider-interruption-continuation.spec.ts` with `read-hold`. Check the active turn, notice dismissal, reload, a second viewer, composer cancellation, and a later interruption in that session.
- `mobile-chrome` extends `mobile-provider-interruption-continuation.spec.ts` with `pending-v3-hold`. Check the same outcomes, the 44 px composer action, and document overflow.
- Both projects retain their pre-dispatch Cancel cases. See the [work order](task-01-dismiss-confirmed-notice.md#verification) for exact test names and commands.

## Work orders

- [x] [Task 01 · Dismiss the confirmed notice](task-01-dismiss-confirmed-notice.md)

## Verification results

Baseline at `d28a66056fdc`:

- The two existing focused Vitest files passed all 75 tests. They currently assert the confirmed card is visible.
- Two desktop Playwright cases and two phone cases passed with the current card behavior and waiting cancellation.
- A temporary phone case verified a 44 px composer Cancel agent target, a successful `agent.cancel`, and a new warning after `/continuation-output` in the same session. The temporary test was removed.
- The existing `TestInterruptionContinuationActivity*` Go tests passed. They cover the retry budget, stale evidence, publication ordering, and capacity metadata.
- The spec catalog, specification linter, PR documentation coverage, and package reference checks passed.

Implementation and rendered verification passed on 2026-11-30:

- RED: the focused Vitest run failed 2 of 75 cases. The predicate still returned `true` for a confirmed running continuation, and the component still rendered the neutral `Agent resumed` card.
- GREEN: `(cd apps && pnpm --filter @kandev/web test components/task/chat/messages/interruption-recovery-feedback.test.ts components/task/chat/messages/action-message.test.tsx)` passed all 75 tests.
- `go -C apps/backend test -trimpath ./internal/orchestrator -run '^TestInterruptionContinuationActivity' -count=1` passed.
- `go -C apps/backend test -trimpath ./internal/orchestrator -run '^TestCancelAgentConfirmedContinuationKeepsWorkflowStep$' -count=1` passed after routing plain composer cancellation through the confirmed continuation's recovery settlement. Before the routing fix, the same test failed by observing the task move to `step2`.
- `go -C apps/backend test -trimpath -race ./internal/orchestrator -run 'TestCancelAgentConfirmedContinuationKeepsWorkflowStep|TestCancelAgent_TriggersConfiguredTurnComplete|TestInterruptionContinuationActivity' -count=1` passed.
- `go -C apps/backend test -trimpath ./internal/orchestrator -count=1` passed the full orchestrator package.
- Fixup review: settlement now runs inside the guarded cancellation operation after turn reconciliation. `TestContinuationSettlementSkipsReplacedTurn` proves a successor turn stays open; the full orchestrator package, the race-focused cancellation/continuation subset, and Go changed-file lint passed again.
- `(cd apps/web && pnpm i18n:check)` passed with all locales complete and pseudo in sync.
- `(cd apps/web && pnpm exec eslint e2e/tests/session/provider-interruption-continuation.spec.ts e2e/tests/session/mobile-provider-interruption-continuation.spec.ts)` passed.
- `(cd apps/web && pnpm e2e:run --host --project chromium tests/session/provider-interruption-continuation.spec.ts -- --grep 'desktop: confirmed continuation dismisses recovery feedback|desktop: Cancel while waiting prevents native restore')` passed both cases.
- `(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-provider-interruption-continuation.spec.ts -- --grep 'phone: confirmed continuation dismisses recovery feedback|phone: pending-tool continuation can be cancelled before dispatch')` passed both cases.
- `node --test scripts/validate-public-docs.test.mjs`, `node scripts/validate-public-docs.mjs` (56 pages), `python3 scripts/list-docs.py validate` (470 decisions, 2147 specifications), `python3 scripts/lint-spec-files.test.py` (36 tests), and `python3 scripts/lint-spec-files.py --all` passed.
- Web typecheck, full Oxlint with denied warnings, and `git diff --check` passed.

## Risks

- A browser absence assertion can pass before Chat loads. First verify the continued output and running status, then check notice absence in each viewer.
- The new warning can be short-lived. Assert it on the original page as soon as the mock reports its waiting phase.
- A later attempt can reuse the notice row ID in the same episode. Exercise metadata replacement in the component test and keep the backend ownership test.
