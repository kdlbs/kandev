---
created: 2026-12-30
status: draft
requirements:
  - REQ-AGENTS-RECOVERY-NOTICE-001
  - REQ-AGENTS-RECOVERY-NOTICE-002
  - REQ-AGENTS-RECOVERY-NOTICE-003
  - REQ-PLATFORM-TURN-CONTINUITY-005
system_design:
  - ../../specs/agents/system-design/recovery-notices.md
  - ../../specs/platform/system-design/acp-prompt-error-continuity.md
legacy_specs: []
---

# Implementation Plan: Recovery notices

## Overview

Replace eight large or repeated error states with short, calm notices. The shape
is the usage-limit bar from the
[handoff error package](../dynamic-handoff-error-retirement/plan.md). Task 01
extracts that bar and moves the two most common states to it. Task 02 stops the
side panels from repeating the failure. Task 03 moves the remaining causes. Task
04 restyles a failed turn in the transcript.

## Scope

### In scope

- Stopped agent, waiting dynamic route, sign-in, storage, managed runtime and
  clone relocation notices.
- Every other cause that `SessionRecoveryCard` renders, so one card has one look.
- Dependent Files, Changes and terminal panels, and retained failed turns.
- Copy in every locale, and the public pages that describe these controls.

### Out of scope

- Backend, eligibility, retry and persistence changes.
- "Still waiting for the agent", storage advisory, "Connection lost", transient
  retry countdown and startup recovery bar. The review found them clear enough.
- `SessionStoppedBanner`, uncertain-delivery controls and
  `SessionBootstrapRecoveryCard`. They are separate surfaces, not among the
  eight states. They keep `RecoveryActions`.
- Publication is deferred to the assigned PR step.

## Technical approach

**Notice (Task 01).** Extract `RecoveryNotice` from `ProviderQuotaRecoveryBar`
and add the pure `recoveryNoticeActions` placement function. `SessionRecoveryCard`
renders the notice for all causes. Causes that Task 03 owns first use their
existing title and text with the default placement, so the product works after
each task. Move the route request logic to `use-dynamic-route-actions.ts`.

**Panels (Task 02).** `WorkspaceUnavailable` already knows when a visible notice
owns the failure. Render one sentence in that branch, and pass the content kind.

**Causes (Task 03).** Add the placement rows, titles and reasons for sign-in,
storage, runtime and relocation. Existing login, settings-link, relocation
progress and confirmation components stay.

**Turn (Task 04).** Render the sentence and existing `TurnErrorActions` in the
default branch of `SettledFailureMessage`. The usage-limit and Codex policy
branches keep their content.

This is the simplest sufficient approach. It moves one shipped layout, keeps all
recovery hooks and adds no new state owner.

### Compatibility

| Surface | Behavior | Evidence | Fallback |
| --- | --- | --- | --- |
| Task Chat, preview Chat, Quick Chat | Shared card and notice | Component and browser tests | Generic title and safe summary |
| Preview Plan tab | Card, or the route notice alone | `preview-plan-recovery.test.tsx` | Same |
| All providers and executors | Same notice; names shown when recorded | Component tests per cause | Generic sign-in or storage text |
| Older records without typed causes | Generic stopped notice | `session-recovery-card.test.tsx` | No inferred cause |
| Usage limit | Unchanged content and test IDs | Existing quota specs | Not applicable |

## Decisions

- 2026-12-30: The user reviewed before and after mocks of eight states and
  approved all of them.
- The mock label "Retry" for a runtime failure is **Retry runtime**, the name the
  runtime requirement and public guide already use.
- The approved menu conflicts with an accepted decision. Its
  [amendment](../../decisions/2026-09-20-active-session-recovery-owner.md) records the change.
- Panels lose View recovery, as in the approved mock. Phone users return with the
  Chat tab.

## ASCII UI preview

```text
UI-01 (before): stopped agent, desktop
  +------------------------------------------------------------------+
  | ! Session recovery failed                     (amber header)     |
  |   The connection was interrupted.                                |
  |------------------------------------------------------------------|
  | [Resume session] [Start fresh session]                           |
  | v Technical details                                              |
  +------------------------------------------------------------------+

UI-01 (after): desktop
  +------------------------------------------------------------------+
  | ! The agent stopped             [Resume] [Use another agent] ... |
  |   The connection was interrupted.                                |
  +------------------------------------------------------------------+
  ... opens: Start fresh session, Technical details

UI-01 (after): phone
  +----------------------------------------+
  | ! The agent stopped                    |
  |   The connection was interrupted.      |
  | [ Resume ] [ Use another agent ]  ...  |
  +----------------------------------------+

UI-02 (before): dynamic route, two surfaces
  | ! This route needs a recovery action.                            |
  |   Error class / code / tries    [Retry now] [Skip now] [Stop]    |
  | ! Session recovery failed ... second card below                  |

UI-02 (after): one notice, same phone layout as UI-01
  +------------------------------------------------------------------+
  | ! The agent couldn't continue        [Try next agent] [Retry] ...|
  |   The provider returned an unknown error.                        |
  +------------------------------------------------------------------+
  ... opens: Stop, Cancel wait (waiting only), other eligible
             actions, Technical details (class, code, tries)

UI-08 (before): Files, Changes or terminal
  | ! Workspace unavailable                 |
  |   This session did not finish setting   |
  |   up its workspace.                     |
  |   View recovery                         |

UI-08 (after): desktop panel and phone tab
  | Files appear when the session resumes.  |   <- muted text only

UI-03 (after): sign-in needed
  +------------------------------------------------------------------+
  | k Sign in to Cursor                      [Restart session] ...   |
  |   Run this command on Worktree, then restart the session.        |
  |   | cursor-agent login                                 Copy |    |
  +------------------------------------------------------------------+

UI-04 (after): disk full
  +------------------------------------------------------------------+
  | ! Not enough disk space      [Open storage settings] [Resume] ...|
  |   1.0 KB free, 2.0 KB needed. Free some space, then resume.      |
  +------------------------------------------------------------------+

UI-05 (after): runtime not installed
  +------------------------------------------------------------------+
  | ! npm blocked this runtime version             [Retry runtime] ..|
  |   Wait until it is old enough, or select an older version.       |
  +------------------------------------------------------------------+

UI-06 (after): files must move first
  +------------------------------------------------------------------+
  | ! Move your files to resume             [Move files and resume]..|
  |   They are safe in an older copy of the repository.              |
  +------------------------------------------------------------------+

UI-03 to UI-06 (after): phone, same order for every state
  +----------------------------------------+
  | ! Not enough disk space                |
  |   1.0 KB free, 2.0 KB needed. Free     |
  |   some space, then resume.             |
  | [ Open storage settings ] [ Resume ] ..|
  +----------------------------------------+

UI-07 (before): one failed turn in the transcript
  ! provider error text in red
  [Dismiss and continue] [Dismiss turn error]
  v Technical details

UI-07 (after): desktop
  ! The agent couldn't finish this turn.  Show details  [Continue] [Dismiss]

UI-07 (after): phone
  ! The agent couldn't finish this turn.
    Show details   [ Continue ] [ Dismiss ]

UI-07 (after): an older failed turn
  ! The agent couldn't finish this turn.  Show details
```

Required: title and reason before actions, one main action, at most one second
action, the shown action order, one notice per failure, neutral surface and no red
text. Icons, spacing and widths are illustrative. The notice replaces the
composer and scrolls inside its existing limit; the transcript scrolls
separately. Phone uses the UI-01 composition for every notice.

| Views | Criteria |
| --- | --- |
| UI-01, UI-02 | Notice 001.1 to 001.6, 002.1, 002.2 |
| UI-03 to UI-06 | Notice 002.3 to 002.7 |
| UI-07 | Turn continuity 005.9, 005.12, 005.15 |
| UI-08 | Notice 003.1 to 003.3 |

## Tests

| Criterion | Evidence |
| --- | --- |
| 001.1 to 001.3, 002.1 | `recovery-notice-actions.test.ts`: placement per cause, nothing lost, empty menu, blocked, missing profile, disclosures |
| 001.4 | `session-recovery-card.test.tsx`: pending, failed attempt and original cause |
| 002.2 | `dynamic-route-recovery.test.tsx`: one owner, waiting, retrying, stale generation |
| 002.3 to 002.7 | `session-recovery-card-authentication.test.tsx`, `session-recovery-storage-copy.test.ts`, `managed-runtime-startup-recovery.test.tsx`, `session-recovery-card-workspace-recovery.test.tsx` |
| 003.1 to 003.3 | `workspace-unavailable.test.tsx`: owned, independent, hidden owner, reconnecting |
| 005.9, 005.12, 005.15 | `turn-error-actions.test.tsx`, `action-message-turn-error-continue.test.tsx` |

Extend these files. Add a file only for the new placement function.

## E2E tests

Existing specs already drive every state. Update their expectations and add the
missing assertions. Desktop runs in `chromium` and phone in `mobile-chrome`.

| Criteria | Specs in `apps/web/e2e/tests/session` |
| --- | --- |
| 001.x, 002.1 | `session-error-recovery-ui`, `mobile-session-error-recovery-ui` |
| 002.2 | `dynamic-unclassified-fallback`, `mobile-dynamic-unclassified-fallback` |
| 002.3 | `session-authentication-recovery`, `mobile-session-authentication-recovery` |
| 002.4 | `delivery-storage-diagnostics`, `mobile-delivery-storage-diagnostics` |
| 002.5 | `managed-runtime-npm-recovery`, `mobile-managed-runtime-npm-recovery` |
| 002.6, 002.7 | `session-resume-recovery`, `mobile-session-resume-recovery` |
| 003.x | `completed-workspace-restoration`, `mobile-workspace-unavailable-recovery` |
| 005.x | `acp-prompt-error-continuity`, `mobile-acp-prompt-error-continuity` |

## Work orders

- [ ] [Task 01: Show one compact recovery notice](task-01-compact-notice.md)
- [ ] [Task 02: Quiet the dependent panels](task-02-quiet-panels.md)
- [ ] [Task 03: Give each cause a clear notice](task-03-cause-notices.md)
- [ ] [Task 04: Quiet the failed-turn row](task-04-failed-turn-row.md)

All tasks edit the same locale files, so a later task makes earlier proof stale.
Run each task's unit tests as it lands. Then record browser proof for all four
in one batch on stable inputs, except the early check in Task 01.

## Verification results

Pending.

## Risks

- This plan starts from the uncommitted usage-limit bar. Commit or merge that
  package first. Otherwise its recorded proof becomes stale.
- Dozens of browser specs and helpers use recovery test IDs. Keep the existing
  IDs on the same actions. An action in the menu needs the menu opened first, so
  add one shared E2E helper for that.
- Merging the route notice into the card can hide route controls if both wait for
  each other. Task 01 tests that exactly one renders, with an early browser check.
- Moving Start fresh session and read-only restore into the menu makes them less
  visible. The menu lists both by name.
- Real provider sign-in, npm policy and full disks are simulated by fixtures.
