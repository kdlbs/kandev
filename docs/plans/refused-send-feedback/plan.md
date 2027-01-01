---
created: 2026-12-30
status: completed
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Fix plan: Refused send feedback

## Overview

[Issue 6495](https://github.com/kdlbs/kandev/issues/6495) reports that sending to a session Kandev refuses to reconnect does nothing visible.
One work order explains the refusal at both places that stop the send.
The issue is assigned to `carlosflorencio`.

## Confirmed root cause and reproduction

Two gates refuse the send silently:

1. **Composer gate, the reported case.** `summarizeRecoveryView` sets `sendBlocked`. `composerNeedsRecovery` turns it into `needsRecovery`, and `computeDerivedState` into `submitDisabled`. `ChatInputEditorArea` then replaces Enter with an empty function and disables the send button. `recoveryDraftEditable` keeps the editor usable, so the user can type but gets no response.
2. **Admission gate.** `useSubmitHandler` returns `false` when `isSessionSubmissionBlocked` is true.

A temporary Vitest file chained the real `useComposerProps` and `useChatInputContainer`, typed a draft and submitted. It was removed after the run on `4c2295370ce2`.

| Session state | Notice shown | Reached `useSubmitHandler` |
| --- | --- | --- |
| Healthy control | None | Yes |
| `reconnecting` with `owner_mismatch` | Different owner | No |
| Same, plus `workspace_lost` | Workspace lost | No |
| `owner_mismatch` from an older launch attempt | None | Yes, then refused silently |
| `disconnected` | Lost connection | No, and the editor is disabled |

The patch in the issue changes only the admission gate, so it does not fix the reported case. Its unit test passes because it calls `useSubmitHandler` directly. It also reports the reason ahead of `workspace_lost`, which contradicts the visible notice.

## Requirement conformance

Existing AC-PLATFORM-REMOTE-CONTINUITY-005.10 requires blocking the send but not explaining it. New AC-PLATFORM-REMOTE-CONTINUITY-005.12 defines the feedback. Send authorization is unchanged.

## Scope

### In scope

- One shared cause helper, both refusal paths, and desktop and phone send controls.

### Out of scope

- The owner mismatch itself, recovery retries and which states block sending.
- Whether an older launch summary should block sending at all.
- Queue "send now", Continue and plugin submission, which have separate callers.
- Publication is deferred to the assigned PR step.

## Technical approach

Follow [refused send feedback](../../specs/platform/system-design/remote-executor-continuity.md#refused-send-feedback-ac-platform-remote-continuity-00512).

- `lib/session-recovery-flow.ts`: add `recoveryRefusalMessageKey(session, options)`. Reuse `priorityWarningMessageKey` first, then the blocked `deriveRecoveryProgressFlow` key, so workspace loss, unavailable output and incomplete history outrank the reported reason. Return null in checking, slow and catching-up phases.
- `chat-input-area.tsx`: show the toast from `useSubmitHandler`, and pass `onRefusedSubmit` to `ChatInputContainer` only when a key exists. Use `useRecoveryProgressClock` so stalls match the notice.
- `chat-input-container.tsx` and `chat-input-body.tsx`: forward the callback only when recovery is the blocker. Call it for Enter and the send control when the draft has content.
- Toolbar files: pass the callback to `SubmitButton`. With a callback, use `aria-disabled` instead of `disabled`, keep the disabled appearance and route activation to the callback.

Reuse `task:messageNotSent` and the existing recovery keys, so no locale changes are needed.
Letting refused sends through to `useSubmitHandler` would need fewer props, but it would remove the UI guard the design requires.

## ASCII UI preview

UI-01: Refused send. Covers AC-PLATFORM-REMOTE-CONTINUITY-005.12.

```text
Before, desktop and phone
! The saved session belongs to a different owner.  [Details]
[ keep this draft                          (^) dim ]
Enter or (^): nothing happens

After, desktop
! The saved session belongs to a different owner.  [Details]
[ keep this draft                          (^) dim ]
Enter or (^):
                     +---------------------------------------+
                     | x Message not sent                    |
                     |   The saved session belongs to a      |
                     |   different owner.                    |
                     +---------------------------------------+

After, phone
! The saved session belongs
  to a different owner.
[Details]
[ keep this draft      (^) dim ]
Tap (^):
+------------------------------+
| x Message not sent           |
|   The saved session belongs  |
|   to a different owner.      |
+------------------------------+
```

Required: unchanged composer layout, dimmed send control, draft kept, existing toast. Phone keeps the 44px target. Toast position is illustrative. The nearest mobile exemplar is the current phone composer.

## Tests

| Evidence | Behavior |
| --- | --- |
| `session-recovery-flow.test.ts` | Cause precedence, stall, and no key while checking |
| `chat-input-area.test.tsx` | Admission refusal shows the cause; the checking case stays silent |
| `chat-input-body.test.tsx` | Enter with a refusal calls it, never submission; empty draft does nothing |
| `chat-input-toolbar.test.tsx` | Send control explains a refusal; an ordinary disabled reason stays disabled |
| `use-composer-props.test.tsx`, `use-chat-input-container.test.ts` | Existing recovery gates remain intact |

## E2E tests

Extend `verifyBlockedDetailsAndCloud` and the checking step in `e2e/helpers/remote-continuity-restart.ts`. The existing `restore-reconnect.spec.ts` (chromium) and `mobile-restore-reconnect.spec.ts` (mobile-chrome) run it. Covers AC-PLATFORM-REMOTE-CONTINUITY-005.12.

## Work orders

- [x] [Task 01: Explain refused sends](task-01-explain-refused-sends.md)

## Verification results

See the work order Results: focused Vitest, typecheck, lint, specification checks and the restart journeys on desktop and phone passed.

## Risks

- Only the hook chain was reproduced, not a browser or a real Remote Docker owner mismatch. The browser journey closes the first gap.
- An unconditional `aria-disabled` change would make other disabled sends clickable. The callback must be absent for every other blocker.
- An older launch summary can name an outdated cause. It is still the actual reason the send was refused.
