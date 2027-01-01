---
created: 2026-12-31
status: done
requirements:
  - REQ-AGENTS-CLAUDE-SESSION-LIMIT-001
system_design:
  - ../../specs/agents/system-design/claude-session-limit-classification.md
legacy_specs: []
---

# Implementation Plan: Usage-limit history row

## Overview

After a session stops at a usage limit and is resumed, the transcript must say
what happened and let the user continue the unfinished turn. One work order
covers it, because the row and its action share one component and one check.

## Root cause

`RecoveryHistoryView` in `action-message-recovery-history.tsx` builds its summary
from the message content. For an ACP v2 limit that content is the stable text
"ACP v2 agent reported a foreground error". When the message has an attempt or
execution ID, `typed` is set and `detailText` also uses the content, so the
saved `error_output` is never shown. The badge then says "Resolved", although a
resume only reloads the agent and the interrupted turn stays unfinished.

## Reproduction evidence

- A real session stopped at a Claude five-hour limit. Its stored message had
  `failure_kind: provider_quota_limited`, the provider message, the model and
  the reset time. After Resume, the transcript showed only the generic text and
  three identifiers, and no turn started.
- The code path above is unchanged on `a26fdb844b`.
- No failing test was run during planning, because workspace dependencies are not
  installed. The work order starts with that test.

## Scope

### In scope

- The history row for `provider_quota_limited` failures of any provider.
- **Continue** on that row.
- One new sentence in every locale and one public documentation change.

### Out of scope

- The usage-limit bar and the behavior of **Resume**.
- Retained failed turns, automatic handoffs and history rows for other failures.
- Automatic continuation, backend, schema and settings changes.
- Publication is deferred to the assigned PR step.

## Technical approach

**Row.** Add `messages/usage-limit-history-row.tsx`. It follows
`RetainedTurnFailureRow`: icon, sentence, Show details, then the action. The
expanded details render below the flex header at the row's available width.
`RecoveryHistory` returns it for the limit kind and keeps its current view for
everything else. Reuse `chat:providerQuotaTitle`, `chat:providerQuotaModel`,
`formatSessionErrorDetails` and the fields of `historicalRecoveryPresentation`.
Add one whole-sentence key, `chat:usageLimitHistorySentence`, with the provider
as a parameter.

**Continue.** Render `TurnErrorActions` with a new `showDismiss` property that
defaults to `true`. The row passes `false`, because its error is already retired.
`useContinueTurnError` stays unchanged. It blocks a busy, blocked or queued
session, sends `continue` once per error and reports a rejected message.

**Eligibility.** Add the pure helper `canContinueAfterRecovery(messages, comment)`
to `hooks/processed-message-filtering.ts`, beside the boot helpers it uses.

| Later messages                | Continue                |
| ----------------------------- | ----------------------- |
| Successful resuming boot only | Shown                   |
| Fresh-start boot              | Absent                  |
| User message or agent output  | Absent                  |
| Newer recovery failure        | Absent on the older row |
| No successful boot            | Absent                  |

This is the simplest sufficient solution. It adds no stored state, because the
transcript already records each fact.

## Decisions

- 2026-12-31: The user chose the quiet row with **Continue** after noting that a
  plan upgrade or an early reset can end a limit before its stated time.
- 2026-12-31: **Resume** stays unchanged, because some users resume to give
  different instructions.

## UI mocks

- `ui-01`: desktop, closed and open details. Criteria 001.16 and 001.17.
- `ui-02`: phone, closed and open details, then the row after Continue. Criteria
  001.16 and 001.17.

Required: one row in the failure's position, sentence before Show details before
**Continue**, details closed at first, and no badge or warning colour. The open
details have no copy button. On phone, Show details and **Continue** share one
line below the sentence and align with its text. A rejected submission shows its
feedback below the two controls without moving them. Continue uses the
outline style of the existing failed-turn row. Icon and spacing are illustrative.

## Tests

| Criterion          | Evidence                                                                                                    |
| ------------------ | ----------------------------------------------------------------------------------------------------------- |
| 001.16             | `usage-limit-history-row.test.tsx`: the quiet limit title and closed, readable details                      |
| 001.17 eligibility | `can-continue-after-recovery.test.ts`: each row of the table above                                          |
| 001.17 action      | `usage-limit-history-row.test.tsx`: one submission, a rejected submission, a passed and a future reset time |

## E2E tests

| Criterion      | Test                                                                                  |
| -------------- | ------------------------------------------------------------------------------------- |
| 001.16, 001.17 | `apps/web/e2e/tests/session/provider-quota-recovery.spec.ts` (`chromium`)             |
| 001.16, 001.17 | `apps/web/e2e/tests/session/mobile-provider-quota-recovery.spec.ts` (`mobile-chrome`) |

## Work orders

- [x] [Task 01: Show the usage-limit history row](task-01-history-row.md)

## Verification results

- The four focused Vitest files passed: 49 tests total. The new fresh-start then
  resume sequence is ineligible for Continue, and the Japanese sentence keeps
  its translated punctuation.
- Web typecheck, changed-file Oxlint, `i18n:check` and `i18n:ratchet` passed.
- The managed E2E runner passed all 4 desktop and all 4 phone provider-quota
  cases. With a long unbroken diagnostic, the expanded panel stays within the
  chat bounds on both viewports and the document has no horizontal overflow.
  Fresh captures cover desktop details, phone details, the closed phone row and
  the phone row after Continue.
- QA compared the running app with the approved mocks at 1280, 820, 390 and
  320 px in light and dark. It removed an extra copy button, aligned the phone
  controls with the sentence, kept the controls in place after a rejected
  submission and matched the Traditional Chinese wording to the usage-limit bar.
- Temporary browser probes passed for a rejected submission and retry, two
  viewers that activate **Continue** together, a later fresh start and keyboard use.
- Docs catalog validation, full spec lint, public
  docs validation (63 pages), the 63 public-doc validator tests and
  `git diff --check` passed.
- The browser journeys use a seeded usage limit and mock agent; they do not
  exercise a live provider limit.

## Risks

- `continue` relies on the agent's restored conversation. The fresh-start rule
  prevents the known case without one.
- Existing sessions with a stored limit also get the new row. This is intended,
  and older failures do not offer the action.
- Browser tests seed the limit. No real provider limit is exercised.
