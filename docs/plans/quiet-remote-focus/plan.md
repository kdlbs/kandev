---
created: 2026-12-24
status: implemented
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Restore remote tasks quietly on focus

## Overview

The December 24 trace shows a completed last prompt, no open turns and matching local received and projected cursors. The running controller passed the initial proof. The repository returned false. An older interruption had an automatic reconnection and a subsequent explicit resume. The exact-one-row check rejects this pair even if every other check passes. The log does not identify which check ran first or report remote high-water. A broad error fallback incorrectly implicates the latest prompt.

## Scope

Restore the original verified session and present normal progress without disrupting work. Exclude live repairs, schema changes, new retry loops, automatic prompt submission and changes to Sprites transport.

## Technical approach

Apply the [requirements](../../specs/platform/requirements/remote-executor-continuity.md) and [design](../../specs/platform/system-design/remote-executor-continuity.md#retained-ownership-and-historical-delivery-ac-platform-remote-continuity-0063-and-ac-platform-remote-continuity-0064). First share the strict ordered pair check across filtering and final verification in remote_recovery_settled_history.go. Correct classifyRemoteRecoveryReason in remote_recovery_progress.go. Then reconcile TaskPageRecoveryFeedback and RemoteContinuitySummary with the existing selected session state. Reuse cloud and tab controls. Preserve legacy clients and existing reason codes.

| Provider | Transport and proof | Expected result and check |
| --- | --- | --- |
| Sprites | Existing wake and authenticated controller, exact live owner and stream | Quiet focus in simulated warm and cold browser flows |
| Remote Docker | Retained controller with same proof | Real repository lifecycle fixture accepts only verified history |
| Other remote providers | Existing adapter where this proof is already supported | Same shared predicate. No new capability. Missing evidence stays guarded |

## ASCII UI preview

UI-01 Desktop task focus, before and after

```text
Before
Task [cloud]
Waking up the workspace...
[Agent] [Plan]
After
Task [o Waking workspace]                         Analysis
[Agent] [Plan]
Saved conversation                               Changes [Saved]
[Draft                                      Send disabled]
```

UI-02 Phone task focus, checking then ready

```text
[Back] Task [Cloud] [o Agent v]
Saved conversation
[Draft            Send off]

[Back] Task [Cloud] [Agent v]
Saved conversation
[Draft             Send on]
```

UI-03 Unverified prompt only, above the selected composer

```text
Desktop
! We couldn't verify your last saved prompt.    [Check again] [Review session >]
  Review the session first to avoid sending it twice.
Phone
! We couldn't verify your
  last saved prompt.
  Review the session first
  to avoid sending it twice.
[Review session >]
[Check again]
```

UI-01 and UI-02 cover AC-PLATFORM-REMOTE-CONTINUITY-005.9, AC-PLATFORM-REMOTE-CONTINUITY-005.10 and AC-PLATFORM-REMOTE-CONTINUITY-006.6. UI-03 covers AC-PLATFORM-REMOTE-CONTINUITY-005.11. Verify in both Sprite focus projects. Fix header height and let history scroll. Keep status in the existing slot, collapsing the illustrative label when narrow. Expose Details on focus or tap. Use localized primitives, a scrollable phone sheet and 44px touch targets. Only offer a safe recheck. Restore normal send permissions on success.

## Tests

AC-PLATFORM-REMOTE-CONTINUITY-006.4 and AC-PLATFORM-REMOTE-CONTINUITY-005.11 use TestRemoteSettledReattach in remote_recovery_settled_reattach_test.go and TestRemoteProofReason in remote_recovery_progress_test.go. Extend remote-continuity-summary.test.tsx with "shows one actionable recovery notice" and task-page-recovery-feedback.test.tsx with "keeps wake in the header".

## E2E tests

Run sprite-focus.spec.ts and mobile-sprite-focus.spec.ts for UI-01 and UI-02. Run restore-reconnect.spec.ts and mobile-restore-reconnect.spec.ts for UI-03. Record screenshots and request counts. The simulated provider does not prove a live Sprites wake. Use the Go fixture for the actual SQL decision.

## Work orders

- [x] [Task 01: Verify resolved interruptions during reattachment](task-01-verify-history.md)
- [x] [Task 02: Keep routine recovery out of the conversation](task-02-quiet-focus.md)

## Verification results

The fixup verified the desktop status popover, kept the two-record history exception on live attachment and synchronized the external-management tests with archive cleanup.

- Focused lifecycle tests for settled reattachment and stopped recovery passed with `go test -trimpath -tags fts5 -count=1 -run '^(TestRemoteSettledReattach|TestRemoteRecoverySettlesStoppedRetainedAgent)$' ./internal/agent/runtime/lifecycle` from `apps/backend`. The changed-file Go lint reported zero issues.
- The five focused Vitest files passed with 75 tests. The web type check and changed-file lint passed.
- The managed Chromium restart and Sprite focus cases passed. The metrics, Kubernetes status and detached continuity checks passed on focused reruns. The five mobile recovery cases passed.
- The mobile external-management case and both desktop auth cases passed with Playwright retries disabled after the fixture began waiting for archive cleanup to succeed.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check` passed.

Original implementation evidence follows.

The focused Go regressions passed after reproducing both failures. The ordered pair passed two attachment attempts without dispatch or a cursor change. Conflicting histories remained guarded.

The web regressions initially exposed the wake row, restart row and routine composer notice. All 71 focused tests passed after correction. Type checking, changed-file lint, locale checks, specification validation, formatting and diff checks passed. An initial build rejected changing inputs. The clean retry passed. Six Chromium and five mobile Chrome tests passed with simulated provider responses. The mobile restart journey passed again after correcting the review sheet guidance.

At 1280x800 and 390x844 the conversation remained in place during wake. The existing cloud slot shows a spinner with status available on disclosure. The review controls fit side by side at the tested phone width and can wrap. The phone sheet and desktop popover returned focus to the trigger. Tests exercised keyboard submission blocking, draft and attachment persistence, isolated sibling state and safe rechecks. Live Sprites, separate browser zoom levels and assistive technology output were not tested.

## Risks

A false acceptance can duplicate work. A false suppression can conceal real failure. Keep the existing guard until verified replay. Use local focused checks in each order. Leave broad suites to normal CI without counting them as local evidence.
