---
id: "01-explain-refused-sends"
specification_version: 1
title: "Explain refused sends"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.10
  - AC-PLATFORM-REMOTE-CONTINUITY-005.12
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---

# Task 01: Explain refused sends

## Summary

Show "Message not sent" with the recovery cause when a blocked session refuses a send.
Cover the composer gate that stops the reported case and the admission gate behind it.

## In scope

- The shared cause helper and both refusal paths.
- Enter, the desktop send button and the phone send button.
- Focused unit tests and the existing restart journeys.

## Out of scope

- Send authorization, recovery retries, queue actions and plugin submission.
- New copy or locale keys.

## Acceptance

- Sending a nonempty draft to a blocked or stalled session shows the toast with the cause the notice uses, dispatches nothing and keeps the draft and attachments.
- Checking, slow and catching-up sessions stay silent and blocked.
- Sends disabled for any other reason behave as before.

## ASCII UI preview

UI-01: Refused send. See the [full preview](plan.md#ascii-ui-preview). Covers AC-PLATFORM-REMOTE-CONTINUITY-005.12.

```text
! The saved session belongs to a different owner.  [Details]
[ keep this draft                          (^) dim ]
Enter, click or tap (^):
  +------------------------------------------------+
  | x Message not sent                             |
  |   The saved session belongs to a different     |
  |   owner.                                       |
  +------------------------------------------------+
```

The phone uses the same order with wrapped text and a 44px send target.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/session-recovery-flow.ts",
    "apps/web/lib/session-recovery-flow.test.ts",
    "apps/web/hooks/domains/session/use-recovery-progress-clock.ts",
    "apps/web/components/task/chat/remote-continuity-view.ts",
    "apps/web/components/task/chat/use-composer-props.ts",
    "apps/web/components/task/chat/use-composer-props.test.tsx",
    "apps/web/components/task/chat/use-chat-input-container.ts",
    "apps/web/components/task/chat/use-chat-input-container.test.ts",
    "apps/web/components/task/chat/chat-input-area.tsx",
    "apps/web/components/task/chat/chat-input-area.test.tsx",
    "apps/web/components/task/chat/chat-input-container.tsx",
    "apps/web/components/task/chat/chat-input-container.test.tsx",
    "apps/web/components/task/chat/chat-input-body.tsx",
    "apps/web/components/task/chat/chat-input-body.test.tsx",
    "apps/web/components/task/chat/composer-submit-handlers.ts",
    "apps/web/components/task/chat/chat-input-toolbar.tsx",
    "apps/web/components/task/chat/chat-input-toolbar.test.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-desktop.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-mobile.tsx",
    "apps/web/components/task/chat/chat-input-toolbar-primitives.tsx",
    "apps/web/e2e/helpers/remote-continuity-restart.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-ui.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-transport.ts",
    "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
    "docs/public/sessions-and-review.md"
  ],
  "scenarios": [
    {
      "id": "refusal-gates",
      "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.10", "AC-PLATFORM-REMOTE-CONTINUITY-005.12"],
      "owner": "01-explain-refused-sends",
      "setup": "Sessions with a reason, a reason plus lost workspace, a stall, routine checking and an unrelated disabled reason",
      "action": "Submit nonempty and empty drafts through the editor, send control and submit handler",
      "expected": "Only blocked nonempty attempts report the notice's cause, submission is never called and other disabled sends stay disabled",
      "check": "Focused Vitest files",
      "surfaces": []
    },
    {
      "id": "refused-send-journey",
      "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-005.10", "AC-PLATFORM-REMOTE-CONTINUITY-005.12"],
      "owner": "01-explain-refused-sends",
      "setup": "The restart fixture with a saved draft and attachment, first checking and then blocked with provider_timeout",
      "action": "Attempt to send in each state with Enter on desktop and a tap on phone",
      "expected": "Silence while checking, then Message not sent with The provider timed out, zero message.add requests, and the draft and attachment kept",
      "check": "Managed Playwright restart journeys",
      "surfaces": ["desktop/blocked", "phone/blocked"]
    }
  ]
}
```

## Verification

Write the `chat-input-body.test.tsx` refusal case first. It must fail because Enter does nothing.
The most likely failure is feedback added only in `useSubmitHandler`, which unit tests accept and users never see. The browser journey exposes it.
The phone send control is `aria-disabled`, so Playwright needs a forced tap. Confirm the event reaches the control and measure at least 44px.
Inspect the toast and composer at both viewports for overlap and wrapping.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/session-recovery-flow.test.ts components/task/chat/chat-input-area.test.tsx components/task/chat/chat-input-body.test.tsx components/task/chat/chat-input-container.test.tsx components/task/chat/chat-input-toolbar.test.tsx components/task/chat/use-composer-props.test.tsx components/task/chat/use-chat-input-container.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --shards 1 --project chromium tests/system/restore-reconnect.spec.ts -- --grep 'remote continuity restart')
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/system/mobile-restore-reconnect.spec.ts -- --grep 'remote continuity restart')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- The source and test files in the scenario inputs, except `use-recovery-progress-clock.ts` and `remote-continuity-view.ts`, which are reused.
- `docs/public/sessions-and-review.md`: one sentence beside the blocked recovery description.

## Dependencies

None.

## Risks

- A callback supplied for another blocker would make that disabled send clickable.

## Parallelism

`sequential`

## Inputs

- [Refused send feedback](../../specs/platform/system-design/remote-executor-continuity.md#refused-send-feedback-ac-platform-remote-continuity-00512).
- `session-recovery-flow.ts`: `priorityWarningMessageKey`, `deriveRecoveryProgressFlow`.
- `remote-continuity-view.ts`: `recoveryViewAdviceKey`, the notice precedence to match.
- `chat-input-area.tsx`: `useSubmitHandler`, `ChatInputAreaContents`.
- `use-chat-input-container.ts`: `computeDerivedState`, the gate that stops the reported case.
- `chat-input-body.tsx`: `ChatInputEditorArea`, `wrappedSubmit`, `toolbarSubmit`.
- `chat-input-toolbar-primitives.tsx`: `SendSubmitButton`.
- `chat-input-area.test.tsx`: `useSubmitHandler recovery admission`, the silent checking test to keep.
- `remote-continuity-restart.ts`: `verifyCheckingDraftAndWake`, `verifyBlockedDetailsAndCloud`.

## Results

Passed `pnpm run typecheck`, Oxlint on changed files, Prettier check, `list-docs.py validate`, `lint-spec-files.py --all` and `git diff --check`.
Deviation: `composer-submit-handlers.ts` was added to keep `chat-input-body.tsx` within its line limit.

```json
[{"id": "refusal-gates", "attempt": 1, "revision": "4c2295370ce2 plus uncommitted diff", "digest": "77c5ed4b319e2a3c85e3c0e785d7d46b89d0773c9f38931153bf7164eb78fcec", "observed": "153 focused Vitest cases pass. The Enter refusal case failed first with onRefusedSubmit called 0 times.", "evidence": ["/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/vitest.log"], "sha256": {"/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/vitest.log": "742362323d7f548a194272a5c81dd9c46f7754755a6e1895b60fbdba2bffdeab"}, "verdict": "pass"}, {"id": "refused-send-journey", "attempt": 1, "revision": "4c2295370ce2 plus uncommitted diff", "digest": "77c5ed4b319e2a3c85e3c0e785d7d46b89d0773c9f38931153bf7164eb78fcec", "observed": "Checking stayed silent. Blocked send showed Message not sent with The provider timed out, sent no message.add, kept draft and attachment.", "evidence": ["/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-desktop.log", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-phone.log"], "sha256": {"/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-desktop.log": "cadaeeb0aacdbc3270775d707d399da63e87bb157010d2385661131727474717", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-phone.log": "a764ae9e570e928fed7763002b98d3d953681e2ec4593c5d3ec6c4a7961c406e", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/desktop.png": "5f2cb7ec71afca5de0c6818e49271222200195a3eb69409ccbf6630852f109ff", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/phone.png": "74f216f4ae94a472a58348df41afb3a34d166c157aad3206a9a9c93dcce2a5d8"}, "verdict": "pass", "review": {"desktop/blocked": {"capture": "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/desktop.png", "simplicity_verdict": "pass", "simplicity": "One existing toast repeats the notice cause", "visual_verdict": "pass", "visual": "Toast sits bottom left, clear of the composer text"}, "phone/blocked": {"capture": "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/phone.png", "simplicity_verdict": "pass", "simplicity": "One existing toast repeats the notice cause", "visual_verdict": "pass", "visual": "Toast wraps cleanly; it covers the toolbar until dismissed, which is existing toast placement"}}}, {"id": "refusal-gates", "attempt": 2, "resolution": "Rerun after PR review fixes changed inputs", "revision": "095a14671c37 plus review fixes", "digest": "bbbc0d38bee81216db3e7f2d8f2698e8f86eaf1ca7fb32393ba58e92ce299025", "observed": "153 focused Vitest cases pass after review fixes. The desktop send-control name assertion failed first.", "evidence": ["/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/vitest-2.log"], "sha256": {"/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/vitest-2.log": "91611bcf8ca7e3cb9817688f5477156eb81447cde3467268ea4990e6d7f0309c"}, "verdict": "pass"}, {"id": "refused-send-journey", "attempt": 2, "resolution": "Rerun after PR review fixes changed inputs", "revision": "095a14671c37 plus review fixes", "digest": "bbbc0d38bee81216db3e7f2d8f2698e8f86eaf1ca7fb32393ba58e92ce299025", "observed": "Checking stayed silent. Blocked send showed Message not sent with The provider timed out, sent no message.add, kept draft and attachment.", "evidence": ["/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-desktop-2.log", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-phone-2.log"], "sha256": {"/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-desktop-2.log": "d3474abbfce432838be7d534394f77bb4eab718327b232a2316765dff0b40c3b", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/e2e-phone-2.log": "b8bfb7639e1b9ee782e1b1c7d3697329d14ebcf5b96b8764529c27b2341c2204", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/desktop-2.png": "ba9f6c6bfc3c92809ca18303b2c044a09c978b613ab348f3a9a46a037780949d", "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/phone-2.png": "2e61ef9e2bd3efa9b7b531e4563957836b69439a09e51f7fd979e38aa983a16d"}, "verdict": "pass", "review": {"desktop/blocked": {"capture": "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/desktop-2.png", "simplicity_verdict": "pass", "simplicity": "One existing toast repeats the notice cause", "visual_verdict": "pass", "visual": "Toast sits bottom left, clear of the composer text"}, "phone/blocked": {"capture": "/root/.kandev/tasks/https-github-com-kdl_4c9ne2xa/.kandev-artifacts/runs/refused-send/phone-2.png", "simplicity_verdict": "pass", "simplicity": "One existing toast repeats the notice cause", "visual_verdict": "pass", "visual": "Toast wraps cleanly; it covers the toolbar until dismissed, which is existing toast placement"}}}]
```
