---
created: 2026-12-20
status: implemented
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
  - ../../specs/platform/system-design/remote-executor-continuity.md
legacy_specs: []
---

# Implementation Plan: Sprite launch and executor picker

## Overview

Repair classification and retry first, then expose the safe failure in chat. The independent picker change can proceed separately. Publication is deferred to the assigned PR step.

## Scope

Cover helper installation, bootstrap feedback and task creation. Exclude live task mutations, new recovery commands and changes to retention policy.

## Technical approach

The December 20 incident passed preflight and failed during upload without a retry. In executor_sprites_transfer.go, runSpriteCommand converts SDK exits to spriteCommandExitError. writeSpriteFileOnce calls safeSpriteCommandError again, losing that type. Generic text also defeats isTransientUploadError in executor_sprites_helpers.go. The original provider cause and generation remain unknown. Reproduce with the pinned clients before attributing a transport fault. Retain the launch budget, cleanup and atomic publication checks.

| Backend | Transport and evidence | Failure handling |
| --- | --- | --- |
| Sprite 1 | Filesystem write and command promotion, verify full bytes | Preserve stage and typed errors |
| Sprite 2 | Streaming stdin, verify size, digest and EOF | Retry only verified transient failures |
| Unknown | No authenticated generation | Fail closed without fallback |

Use existing launch error causes and prepare-progress.tsx for bounded details. In task-create-dialog-options.tsx renderLabelContent(true) adds inline recovery text. Move this to a separate accessible action without nesting a button in a selectable option. Keep other combobox consumers unchanged. The desktop flex row in task-create-dialog-footer-slot.tsx lacks cross-axis centering. Align the notice locally in task-create-dialog-footer.tsx.

The 30-second Sprite 1 HTTP cap is a separate slow-upload risk. The observed transfer failed in about six seconds. Test request timeouts independently from the launch budget and never persist raw transfer errors. Follow synchronous failure through executor/launch_failure.go into the saved error, preparation result and turn outcome. Verify live and reloaded chat with and without a result.

Task creation opts into compact rows in both the desktop combobox and phone drawer. Keep default labels elsewhere. Only the footer call site centers its notice.

## ASCII UI preview

### UI-03: Chat during first remote preparation

Desktop and phone share this progress panel above the disabled composer. On phone the steps wrap in scrolling history.

```text
Before: Uploading agent controller
        Kandev lost the connection ... [Details]
After:  Preparing environment ... [Hide details]
          Uploading agent controller
        [Preparing workspace...]
```

Keep progress disclosure available. No recovery banner, recovery Details or Resume during a verified fresh upload.

### UI-01: Chat after failed installation

Desktop and phone, first launch after reload. Keep the failed step visible in scrolling history. Wrap the reason on phone. Existing eligible actions remain accessible.

```text
Before: The agent finished without a reply.
After:  Environment setup failed
        Could not install agentctl on Sprites.
        [Show details]
        File size did not match.
```

The example reason is illustrative and requires a verified size mismatch. No empty reply or history warning for this state.

### UI-02: Create task with Worktree selected

Desktop menu and fixed action row, before and after. Keep the badge and check column aligned. Show both estimates together only on disclosure.

```text
Before
  Sprites                     Sprites.dev
  Files stay until the workspace is removed ...
  Worktree hint
                    [Cancel] [Start Plan Mode]

After
  Worktree                    Worktree     x
  Local                       Local
  Sprites (i)                 Sprites.dev
          +------------------------------------------+
          | Files stay until the workspace is removed |
          | Missed messages can be restored           |
          +------------------------------------------+
  Worktree hint     [Cancel] [Start Plan Mode]

Phone picker             Tap (i) -> sheet
  Worktree       x       Recovery estimates   [Close]
  Sprites (i)            File lifetime
                         Message recovery
```

The hint stands for the unchanged localized sentence. Center its whole block vertically on desktop. Keep the phone list scrollable and actions fixed outside it. Preserve the existing short viewport notice. Spacing and example labels are illustrative.

## Decisions

2026-12-20. The additional screenshot shows a disconnect during controller upload, before failure. Include this as a separate regression under existing AC-PLATFORM-REMOTE-CONTINUITY-005.7 in order 02. This affects the shared remote projection.

2026-12-20. The linked session retained a start ID and preparation marker. executor_execute.go claims the ID before launching when startAgent is true. Cover both tagged and untagged active preparation and exclude parked tasks. The incident turn did not contain a saved reply_outcome. Verify live and persisted paths independently.

## Tests

Extend TestRemoteContinuityProjectionStartupPreparation in remote_continuity_preparation_test.go for the initial CREATED state and known absence of execution history.

AC-EXECUTORS-SPRITE-RUNTIME-001.4 extends TestSpritesLargeUploadUsesSupportedTransport in executor_sprites_transport_test.go and adds TestSpritesUploadFailureClassification in executor_sprites_upload_test.go. Add TestSpritesUploadBudget in executor_sprites_retry_test.go and TestSpriteSetupFailure in executor_launch_failure_classification_test.go. Verify typed status survives cleanup, transient retry succeeds and terminal errors stop safely.

## E2E tests

AC-PLATFORM-REMOTE-CONTINUITY-005.7 uses task/remote-02-preparation.spec.ts and task/mobile-remote-02-preparation.spec.ts with a remote profile before STARTING, with and without a start claim. Verify the backend summary and absence of warning together.

Run chromium and mobile-chrome with the corresponding desktop and mobile- prefixed specs. AC-EXECUTORS-SPRITE-RUNTIME-001.4 uses chat/sprite-install.spec.ts for failed setup after reload and genuine recovery. AC-PLATFORM-REMOTE-CONTINUITY-005.8 extends task/remote-01-estimates.spec.ts for disclosure, selection and footer geometry.

## Work orders

- [x] [Task 01: Preserve transfer failures and retry safely](task-01-transfer.md)
- [x] [Task 02: Explain a failed Sprite installation](task-02-feedback.md)
- [x] [Task 03: Compact executor choices and align the footer](task-03-picker.md)

## Verification results

After rebasing onto origin/main e60a71ab, focused Go projection and setup-failure tests, 52 web unit tests, TypeScript typecheck, web lint, i18n checks, format hooks and specification validation passed. The phone remote-preparation E2E suite passed seven cases; two controlled Sprite tests were skipped. The desktop suite passed six cases and had one transient interruption-fixture failure; its focused retry passed. Desktop and phone picker E2E and PR capture runs passed. Live disposable Sprite confirmation remains outstanding; CI is pending the draft PR.

## Risks

A fake transport cannot certify provider behavior. Require a successful disposable Sprite launch with a non-sensitive prompt before claiming live resolution. Record unavailable provider access as a gap. Avoid accidental selection on info activation and preserve genuine recovery notices.
