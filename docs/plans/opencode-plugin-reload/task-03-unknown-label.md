---
id: "03-unknown-label"
specification_version: 1
title: "Show jobs with unknown status"
status: done
wave: 3
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-PLUGIN-008
acceptance_criteria:
  - AC-AGENTS-OPENCODE-PLUGIN-008.1
  - AC-AGENTS-OPENCODE-PLUGIN-008.2
system_design:
  - ../../specs/agents/system-design/opencode-plugin-reload.md
---

# Task 03: Show jobs with unknown status

## Summary

When Kandev cannot confirm any job, the composer shows nothing. Show the number of recent unknown jobs and open their History.

## In scope

- Add the count rule and the label.
- Add copy in all supported locales.
- Change the existing OpenCode browser tests that expect no label.

## Out of scope

- Other agents, the running count, job states and server changes.

## Acceptance

- Five recent unknown jobs show one label that opens History on desktop and phone.
- Older unknown jobs, a running job or a command wait show no such label.
- Sending a message removes the label. Page reload keeps it.

## ASCII UI preview

UI-01: Unknown job label above the composer. See the
[full preview](plan.md#ascii-ui-preview). It covers AC 008.1 and 008.2.

```text
(~) 5 jobs, status unknown
+--------------------------------------+
| Continue working on the task...      |
+--------------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/unknown-jobs-label.tsx",
    "apps/web/lib/background-work/workload-views.ts",
    "apps/web/lib/background-work/workload-views.test.ts",
    "apps/web/hooks/domains/session/use-background-work.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts"
  ],
  "scenarios": [
    {
      "id": "unknown-count-rule",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-008.1"
      ],
      "setup": "Create unknown, running, waiting and ended jobs before and after a user message, and a window without a user message.",
      "action": "Compute the label count.",
      "expected": "Only recent unknown jobs count, and only when no running job or command wait is shown. Another agent type gives zero.",
      "check": "workload-views.test.ts and background-work.test.tsx fail before the change because no label is rendered.",
      "owner": "03-unknown-label",
      "surfaces": []
    },
    {
      "id": "unknown-label-journey",
      "ac": [
        "AC-AGENTS-OPENCODE-PLUGIN-008.1",
        "AC-AGENTS-OPENCODE-PLUGIN-008.2"
      ],
      "setup": "Run the existing OpenCode fixture that leaves three jobs unknown.",
      "action": "Read the label, reload the page, open it, close History, then send a message with no jobs.",
      "expected": "The label shows three jobs with unknown status before and after reload. It opens History with those jobs, keeps the draft, and disappears after the message.",
      "check": "Managed Playwright on chromium and mobile-chrome.",
      "surfaces": [
        "desktop/unknown-label",
        "phone/unknown-label"
      ],
      "owner": "03-unknown-label"
    }
  ]
}
```

## Verification

Write the listed tests first and confirm that they fail for the stated reason.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/background-work/workload-views.test.ts components/task/chat/background-work/background-work.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --project chromium tests/task/opencode-background-work.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-opencode-background-work.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

The files listed as scenario inputs.

## Dependencies

None.

## Risks

- The current tests require that unknown jobs show no composer label. This task changes that rule for OpenCode only.
- Do not use the running icon state or wording for unknown jobs.

## Parallelism

`sequential`

## Inputs

- [Unknown job label](../../specs/agents/system-design/opencode-plugin-reload.md#unknown-job-label)
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`: `BackgroundWorkSummary`, `inspect`, `ProcessIndicator`.
- `apps/web/lib/background-work/workload-views.ts`: `isRunningWorkload`.
- `apps/web/LOCALIZATION.md` and `docs/i18n.md`.
- `apps/web/e2e/tests/task/opencode-background-work.spec.ts`: assertions that `background-work-chip` has count zero.

## Results

```json
[
  {
    "id": "unknown-count-rule",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "57ec1164e4bd51c34eb3c58a256722611487626de64ff46fa5fa1b407891c87a",
    "observed": "Before the implementation the new unit cases failed because countRecentUnknownWorkloads was missing, and the component cases failed because no unknown jobs label rendered.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/unit-red.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/unit-red.log": "5b10f63f5d2f65d78c36d69c60dbc2882cc3bd6f9e0fabf46b20dfb3b44fe0e2"
    },
    "verdict": "fail"
  },
  {
    "id": "unknown-count-rule",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "57ec1164e4bd51c34eb3c58a256722611487626de64ff46fa5fa1b407891c87a",
    "resolution": "Added the pure recent-unknown workload count, wired it through useBackgroundWork for an idle opencode-acp session and the loaded message window, and rendered a plain composer label that opens the existing History panel on desktop and the full-height phone drawer.",
    "observed": "The focused Vitest suites passed 47 tests covering the count boundary, waiting and terminal history, running and command wait suppression, process indicator suppression, another agent type, missing and invalid timestamps, revision deduplication, label rendering, hiding while other summary states are visible, removal at zero, and desktop and phone History opening. Dependency install, i18n:check, typecheck and changed-file lint passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/i18n-check.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/typecheck.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/unit.log": "184adf710d51adc1dbe8f631cd2c5f7e9d769ff608249e2f2e99c6b86af83b48",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/i18n-check.log": "0f51ef6ef52c56a12a215c85a96e3858e708654be5e04a746a5d996ee9bfe00e",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/typecheck.log": "8327d08d9dc73cfec627447b074852b0ef4debc22fdfe63e8cc3803a0d8cdf64"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 1,
    "revision": "9d1780ff19+dirty",
    "digest": "57ec1164e4bd51c34eb3c58a256722611487626de64ff46fa5fa1b407891c87a",
    "observed": "Managed Playwright passed on an isolated instance: chromium 5 passed and mobile-chrome 4 passed. The OpenCode fixture showed '3 jobs, status unknown' before and after reload, opened History with the three unknown jobs on desktop and in the full-height phone drawer, kept the draft through open and close, and removed the label after sending a message. Desktop capture: /home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/desktop-unknown-label.png. Phone capture: /home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/phone-unknown-label.png. Visual verdict is left to the coordinator.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/desktop-unknown-label.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/phone-unknown-label.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/e2e-desktop.log": "3b87b5c3cd533c2c06bc3e0f999c65914b9c7326fef699bfbd83996c613250a4",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/e2e-mobile.log": "d93bea1f40c01c0d9ab90aef53158387e2e97185c9cb0b714cbb3e883848c9d3",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/desktop-unknown-label.png": "c28ff153ca79360ce1d081b61e9f823aafb5585a3b113871a7863b82de469125",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/phone-unknown-label.png": "fefdff69562564d59eac22df53627e046e43b98c1a60a438ba85374abd47f7f8"
    },
    "verdict": "blocked"
  },
  {
    "id": "unknown-count-rule",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "9ad3f7e86b25e995bce5703c2d5a95c275cb28bbebb639caba2a130d611c3b86",
    "resolution": "Repeated after the coordinator UI pass changed the label component and its tests.",
    "observed": "The background work component and library suites passed 149 tests. All locale checks passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-i18n.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unit.log": "68f6b1d94e296707d5c672e61f9c7bacafede347e5cf7a409a53b3b46202abd5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-i18n.log": "0f51ef6ef52c56a12a215c85a96e3858e708654be5e04a746a5d996ee9bfe00e"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 2,
    "revision": "9d1780ff19+dirty",
    "digest": "9ad3f7e86b25e995bce5703c2d5a95c275cb28bbebb639caba2a130d611c3b86",
    "resolution": "The coordinator inspected the captures, added the activity icon that the running summary uses, and kept the label mounted while History is open. Closing the phone drawer now returns focus to the label instead of the composer. Component tests for the icon and the focus failed before the change.",
    "observed": "Managed Playwright passed on isolated instances: 5 chromium tests and 4 mobile-chrome tests. The label shows three jobs before and after reload, opens History with those jobs, keeps the draft, does not focus the phone composer on close, and disappears after the next message.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-e2e-mobile-2.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-history-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-phone.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-history-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-e2e-desktop.log": "34f1d17a331ab167e55fb6f7ab9ecc2c7f0354dc760a58b0146987e19c3a92bc",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-e2e-mobile-2.log": "dbf2660ebbb0f18a840dfe9d821024834dbb65d7a6519d83d0a26821823be09c",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-desktop.png": "28bee62812504af6d963ed7b3f164be4189cfa8b6dadc377f450b6f6c0def508",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-history-desktop.png": "aed9f29f1917775b98cf098b45414a48c4e75511c4f8ad0a304b7795f561cec4",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-phone.png": "de77fbf903bf2b3dcf3a1bef45ff0783720a30b5000b3f30de934688ff655932",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-history-phone.png": "a35675a5fa9ed9ef2389018add6ce575175063e0b390ad75f5861e77dbca4d96"
    },
    "review": {
      "desktop/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-desktop.png",
        "simplicity": "One status item in the existing row, with no new control type, color or layout.",
        "simplicity_verdict": "pass",
        "visual": "Icon, text size, color and alignment match the running summary. The History view lists the three unknown jobs.",
        "visual_verdict": "pass"
      },
      "phone/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-task03/final-unknown-label-phone.png",
        "simplicity": "The same item in the existing row, and one tap opens History.",
        "simplicity_verdict": "pass",
        "visual": "The label fits on one line beside the existing actions without truncation. History opens at full height.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-count-rule",
    "attempt": 4,
    "revision": "9d1780ff19+dirty",
    "digest": "31c9cb7856de5570d7e2cd7da7ad9eeac6817418d740d47ee1a6b8d8f1795899",
    "resolution": "Repeated because the closing pass changed one notice in the shared locale files.",
    "observed": "The background work and status message suites passed 80 tests. All locale checks passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/i18n.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/web-unit.log": "a74259314717f4ba2556e8de5857f8702170d254fffbb0796538a96c2fb28360",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/i18n.log": "0f51ef6ef52c56a12a215c85a96e3858e708654be5e04a746a5d996ee9bfe00e"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 3,
    "revision": "9d1780ff19+dirty",
    "digest": "31c9cb7856de5570d7e2cd7da7ad9eeac6817418d740d47ee1a6b8d8f1795899",
    "resolution": "Repeated because the closing pass changed one notice in the shared locale files.",
    "observed": "Managed Playwright passed on desktop and phone, including the reload, History and draft checks.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-desktop-captures.log": "143cf2df454a2698f68721db9d1bea9aab762e82ef72cde9e3c94aa721c2b82c",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/agent-stream-continuity-task05/coordinator-e2e-mobile.log": "85b2be1d24da1bdc2a25c6f0d6c111240e6bed0684408871eea5964029eb2a42",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-desktop.png": "af5ffe3798eb982825431747466de78c0de8fdd7d8a74d11dc46f31ab25cf008",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-phone.png": "4f7105c1f047ca14e59ada7929c941f338d9c23ead3d691b0876678fdef4c2bc"
    },
    "review": {
      "desktop/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-desktop.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Icon, size, color and alignment match the running summary.",
        "visual_verdict": "pass"
      },
      "phone/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/opencode-plugin-reload-closing/unknown-label-phone.png",
        "simplicity": "The same item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "The label fits on one line beside the existing actions.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-count-rule",
    "attempt": 5,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "11980d1e6877287e44d90f6b4f6672ae502c2ab7e3b2cf01df2749c5c2a7de6b",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "The chat, session hook, background work and subagent suites passed 4723 tests. All locale checks passed.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/i18n.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/web-unit.log": "3dfb4e9eb7466e0c70982dd72f2c4cb312ee675ab3d835187ff158aafa42e363",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/i18n.log": "73364111ab1c6b5d381565ae19ae5e47903b6909615eccf50d1da34c03f370bb"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 4,
    "revision": "acf0e875e5+merge-of-155f14890c",
    "digest": "11980d1e6877287e44d90f6b4f6672ae502c2ab7e3b2cf01df2749c5c2a7de6b",
    "resolution": "Repeated after merging main, which changed contributor files.",
    "observed": "Managed Playwright passed on desktop and phone on the merged tree. The label fits the new status area.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile-captures.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop.log": "34cb6179518544e57d5cd71a5502108cb37238176288baf59f450d7370bcd7f5",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile.log": "c5e04476c01b4fda3c65368a2d336164b54961ac62cc6594e19ffe7fdc2b1f85",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-desktop-captures.log": "879e108d312129ad5c26c859e0c5230edf1ab1dae151698846cf95e2b3352d59",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/e2e-mobile-captures.log": "b9f00b7b6ebe9a4b4fe034b378a919972bce79815aa1dac6496b67f2153bab0c",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png": "85c89f3c5f915acdc7db3da5f3841e18d82fb8088e37a94734629b882909a813",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png": "4f7105c1f047ca14e59ada7929c941f338d9c23ead3d691b0876678fdef4c2bc"
    },
    "review": {
      "desktop/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      },
      "phone/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      }
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-count-rule",
    "attempt": 6,
    "revision": "b4cc3b5946+dirty",
    "digest": "39bac97c7b97d6d7fa47eb1560cf44663b3f9e937af13d69b948af6b0e550eb7",
    "resolution": "Repeated after the PR review fixes changed contributor files.",
    "observed": "Web unit tests and locale checks passed, as did the desktop and phone journeys.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log": "8b7b4119283b00fd0982c72c179de4d442f14c213bcaf0103ae915417c9a2c23",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log": "73364111ab1c6b5d381565ae19ae5e47903b6909615eccf50d1da34c03f370bb",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 5,
    "revision": "b4cc3b5946+dirty",
    "digest": "39bac97c7b97d6d7fa47eb1560cf44663b3f9e937af13d69b948af6b0e550eb7",
    "resolution": "Repeated after the PR review fixes changed contributor files. Captures are from the post-merge run; the later interface change adds screen reader text only.",
    "observed": "Web unit tests and locale checks passed, as did the desktop and phone journeys.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log": "8b7b4119283b00fd0982c72c179de4d442f14c213bcaf0103ae915417c9a2c23",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log": "73364111ab1c6b5d381565ae19ae5e47903b6909615eccf50d1da34c03f370bb",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png": "85c89f3c5f915acdc7db3da5f3841e18d82fb8088e37a94734629b882909a813",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png": "4f7105c1f047ca14e59ada7929c941f338d9c23ead3d691b0876678fdef4c2bc"
    },
    "verdict": "pass",
    "review": {
      "desktop/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      },
      "phone/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "unknown-count-rule",
    "attempt": 7,
    "revision": "2e07a2252a",
    "digest": "b26174154474aa5f803fa42c34c81c18149fa20483e999e12552ad0bf1519e3e",
    "resolution": "Carried over: only plugin startup files changed after these web runs.",
    "observed": "Web unit tests, locale checks and the desktop and phone journeys passed on unchanged web code.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log": "8b7b4119283b00fd0982c72c179de4d442f14c213bcaf0103ae915417c9a2c23",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log": "73364111ab1c6b5d381565ae19ae5e47903b6909615eccf50d1da34c03f370bb",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2"
    },
    "verdict": "pass"
  },
  {
    "id": "unknown-label-journey",
    "attempt": 6,
    "revision": "2e07a2252a",
    "digest": "b26174154474aa5f803fa42c34c81c18149fa20483e999e12552ad0bf1519e3e",
    "resolution": "Carried over: only plugin startup files changed after these web runs.",
    "observed": "Web unit tests, locale checks and the desktop and phone journeys passed on unchanged web code.",
    "evidence": [
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/web-unit.log": "8b7b4119283b00fd0982c72c179de4d442f14c213bcaf0103ae915417c9a2c23",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/i18n.log": "73364111ab1c6b5d381565ae19ae5e47903b6909615eccf50d1da34c03f370bb",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-desktop.log": "f7fe335382a62004d3bd1f7f6bffaf5ac2a74556311a5e131cef322c701b6774",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/pr-fixup/e2e-mobile.log": "86e6e8dd9f9183f390215b0dfa18acba49b62b1ecc9114c0c0d1d0e045079da2",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png": "85c89f3c5f915acdc7db3da5f3841e18d82fb8088e37a94734629b882909a813",
      "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png": "4f7105c1f047ca14e59ada7929c941f338d9c23ead3d691b0876678fdef4c2bc"
    },
    "verdict": "pass",
    "review": {
      "desktop/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-desktop/opencode-background-work-three-identified-launches-stay-inspectable-after-the-foreground-settles--unknown-label-desktop.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      },
      "phone/unknown-label": {
        "capture": "/home/worker/.kandev/tasks/task-id0067a167-d69f_b7n55u3v/.kandev-artifacts/runs/post-merge/assets-phone/mobile-opencode-background-work-independent-panels-entry-keeps-unknown-history-and-the-full-height-detail-honest--unknown-label-phone.png",
        "simplicity": "One status item in the existing row.",
        "simplicity_verdict": "pass",
        "visual": "Aligned with the row actions, on one line, no clipping.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
