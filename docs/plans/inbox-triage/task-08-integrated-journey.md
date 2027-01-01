---
id: "08-integrated-journey"
specification_version: 1
title: "Verify the complete Inbox and update public docs"
status: done
wave: 7
depends_on:
  - "07-updates"
finishes_after:
  - "01-default-off"
plan: "plan.md"
requirements:
  - REQ-UI-INBOX-TRIAGE-001
  - REQ-UI-INBOX-TRIAGE-002
  - REQ-UI-INBOX-TRIAGE-003
acceptance_criteria:
  - AC-UI-INBOX-TRIAGE-001.6
  - AC-UI-INBOX-TRIAGE-002.3
  - AC-UI-INBOX-TRIAGE-002.8
  - AC-UI-INBOX-TRIAGE-003.2
system_design:
  - ../../specs/ui/system-design/inbox-triage.md
---

# Task 08: Verify the complete Inbox and update public docs

## Summary

Prove the orders work together on both layouts and describe the result for users.

## In scope

- One desktop and one phone journey over all item types.
- Public Inbox guidance and its screenshots, if the guide uses them.

## Out of scope

- New behavior.

## Acceptance

- One continuous session clears a mixed Inbox to zero with a correct count at each step.
- Public guides describe the tabs, count, snooze, and how to turn Inbox on.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/app/needs-you-inbox/needs-you-inbox-page-client.tsx",
    "apps/web/components/inbox-history/inbox-history-row.tsx",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/helpers/inbox-pr-attention.ts",
    "apps/web/e2e/helpers/interrupted-prompt-recovery.ts",
    "apps/web/e2e/helpers/session.ts",
    "apps/web/e2e/tests/chat/inbox-history-superseded.spec.ts",
    "apps/web/e2e/tests/chat/inbox-triage-answers.helpers.ts",
    "apps/web/e2e/tests/chat/inbox-triage-journey.helpers.ts",
    "apps/web/e2e/tests/chat/inbox-triage-journey.spec.ts",
    "apps/web/e2e/tests/chat/inbox-triage.helpers.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-history-superseded.spec.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-triage-journey.spec.ts",
    "docs/public/README.md",
    "docs/public/configuration.md",
    "docs/public/integrations.md",
    "docs/public/sessions-and-review.md",
    "docs/public/use-kandev.md",
    "docs/specs/ui/requirements/inbox-history.md"
  ],
  "scenarios": [
    {
      "id": "clear-the-inbox",
      "ac": [
        "AC-UI-INBOX-TRIAGE-001.6",
        "AC-UI-INBOX-TRIAGE-002.3",
        "AC-UI-INBOX-TRIAGE-002.8",
        "AC-UI-INBOX-TRIAGE-003.2"
      ],
      "owner": "08-integrated-journey",
      "setup": "A mixed Inbox with a second client on another route",
      "action": "Answer, allow, ask the agent, snooze, and open an update; let the snooze end; reload",
      "expected": "After each action, the first client shows the updated count; after the second client's next refresh, both show the same count. The snoozed item returns on the other route without a reload; History lists the unanswered question answered late and omits the active question answered directly",
      "check": "inbox-triage-journey and history specs",
      "surfaces": [
        "desktop/journey",
        "phone/journey"
      ]
    }
  ]
}
```

## Verification

The highest-risk journey is a mixed Inbox watched by a second client. The most likely failure is a count that stays after an item is resolved elsewhere. Compare count and rows on the first client after each action and on the second client after its next refresh.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/chat/inbox-triage-journey.spec.ts tests/chat/inbox-history-superseded.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project mobile-chrome tests/chat/mobile-inbox-triage-journey.spec.ts tests/chat/mobile-inbox-history-superseded.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Files likely touched

- The scenario inputs above.

## Dependencies

Starts after [07-updates](task-07-updates.md) and closes after
[01-default-off](task-01-default-off.md).

## Risks

- Snooze expiry needs a controlled server time or a seeded end time, not a real one-hour wait.

## Parallelism

`sequential`: runs after all other orders.

## Inputs

- [Requirements](../../specs/ui/requirements/inbox-triage.md) and [design](../../specs/ui/system-design/inbox-triage.md).
- Fixtures from orders 04 to 07.
- `docs/public/README.md` for guide structure.

## Results


Order 08 is complete. The desktop and phone mixed journeys pass, and the second client catches up on its next visible 60-second refresh. History distinguishes late answers from direct answers; the phone History metadata and actions do not overlap. Specification, public-doc, and public-doc test validators pass.
```json
[
  {
    "id": "clear-the-inbox",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "542a7a84840ae0eda481c6be088c85eabca40fbe661acb3e574ad9f1ce626b50",
    "observed": "Desktop and phone journeys clear the mixed Inbox while the second client updates on its next visible 60-second refresh. The snoozed item returns without a reload; History includes the late-answered question and omits the directly answered active question. Phone History metadata and actions do not overlap.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-all-inbox-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/phone-all-inbox-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-background-refresh-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-desktop-journey.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-phone-journey.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/docs-list-validate.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/spec-lint.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-validate.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-tests.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-all-inbox-e2e.log": "d28e9a77b66abae300fe0e2926580f61b1aa4b3434ca9c8f9105d451fd333cf0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/phone-all-inbox-e2e.log": "2a28d875a0198931ec2e2066891dab388091b49545c3c7eb09eaa017b94a4311",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-background-refresh-e2e.log": "50ebfd97e7eb04cea9a6b61cb2590d9407a2a8aa38b2982670ffe0ad4ea63592",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-desktop-journey.log": "350190275430596ce609abfefb6d4a2d0cf3469b203a910c47dba3ba4e8e1b79",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-phone-journey.log": "2c32b263e4e412ceb26910f7f721dfbb2ddaf7a781100b859e2beabed43d362b",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/docs-list-validate.log": "a809a853a8831829a9496597381a4d623aef1611066eb31154aa4e019e15eaf6",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-validate.log": "ce3cfb9ca47fe9cde28ce74a407082cd156e5b51b2dae5ffb4ad76f2342dc5b0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-tests.log": "411f4669c8e1caaf0bd1b701012bac075fae6f6665554d70de477654b6a8485e",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-desktop-journey.png": "81f00e13e48a2a32f830caa7aa38c9ce12ac0c3790c2b9bc6418be3ec8e806c0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-phone-journey.png": "eaa5b90fb4364b85f568871ef82220e294220c9fc35331f5e8a609216107f0fd"
    },
    "verdict": "pass",
    "review": {
      "desktop/journey": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The mixed Inbox resolves through one list and the count follows each action.",
        "visual_verdict": "pass",
        "visual": "All item kinds, counts, and group labels remain legible during the desktop journey."
      },
      "phone/journey": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone journey keeps one visible action per row and uses the four-tab order.",
        "visual_verdict": "pass",
        "visual": "The mixed list fits the phone viewport without horizontal overflow or overlapping controls."
      }
    }
  },
  {
    "id": "clear-the-inbox",
    "attempt": 2,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d+dirty",
    "digest": "88d76feae5569845f69e432882694097ccd877e979276c7b2b7124738af00fa2",
    "observed": "Desktop and phone journeys clear the mixed Inbox while the second client updates on its next visible 60-second refresh. The snoozed item returns without a reload; History includes the late-answered question and omits the directly answered active question. Phone History metadata and actions do not overlap.",
    "evidence": [
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-all-inbox-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/phone-all-inbox-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-background-refresh-e2e.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-desktop-journey.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-phone-journey.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/docs-list-validate.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/spec-lint.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-validate.log",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-tests.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-all-inbox-e2e.log": "d28e9a77b66abae300fe0e2926580f61b1aa4b3434ca9c8f9105d451fd333cf0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/phone-all-inbox-e2e.log": "2a28d875a0198931ec2e2066891dab388091b49545c3c7eb09eaa017b94a4311",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/desktop-background-refresh-e2e.log": "50ebfd97e7eb04cea9a6b61cb2590d9407a2a8aa38b2982670ffe0ad4ea63592",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-desktop-journey.log": "350190275430596ce609abfefb6d4a2d0cf3469b203a910c47dba3ba4e8e1b79",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/capture-phone-journey.log": "2c32b263e4e412ceb26910f7f721dfbb2ddaf7a781100b859e2beabed43d362b",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/docs-list-validate.log": "a809a853a8831829a9496597381a4d623aef1611066eb31154aa4e019e15eaf6",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/spec-lint.log": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-validate.log": "ce3cfb9ca47fe9cde28ce74a407082cd156e5b51b2dae5ffb4ad76f2342dc5b0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/public-docs-tests.log": "411f4669c8e1caaf0bd1b701012bac075fae6f6665554d70de477654b6a8485e",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-desktop-journey.png": "81f00e13e48a2a32f830caa7aa38c9ce12ac0c3790c2b9bc6418be3ec8e806c0",
      "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-phone-journey.png": "eaa5b90fb4364b85f568871ef82220e294220c9fc35331f5e8a609216107f0fd"
    },
    "verdict": "pass",
    "review": {
      "desktop/journey": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-desktop-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The mixed Inbox resolves through one list and the count follows each action.",
        "visual_verdict": "pass",
        "visual": "All item kinds, counts, and group labels remain legible during the desktop journey."
      },
      "phone/journey": {
        "capture": "/home/worker/.kandev/tasks/check-how-the-inbox_d4bscxj6/.kandev-artifacts/runs/inbox-triage/final-20270101/captures/order08-phone-journey.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone journey keeps one visible action per row and uses the four-tab order.",
        "visual_verdict": "pass",
        "visual": "The mixed list fits the phone viewport without horizontal overflow or overlapping controls."
      }
    },
    "resolution": "Rebound the passing evidence to the completed work-order input list; no implementation behavior changed in this receipt refresh."
  }
]
```
