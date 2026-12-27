---
id: "02-quiet-focus"
specification_version: 1
title: "Keep routine recovery out of the conversation"
status: done
wave: 2
depends_on: []
finishes_after: ["01-verify-history"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-005
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-005.9
  - AC-PLATFORM-REMOTE-CONTINUITY-005.10
  - AC-PLATFORM-REMOTE-CONTINUITY-005.11
  - AC-PLATFORM-REMOTE-CONTINUITY-006.6
---

# Task 02 Keep routine recovery out of the conversation

## Summary

Keep routine recovery out of the conversation under the [remote continuity contract](../../specs/platform/requirements/remote-executor-continuity.md).

## In scope

First reproduce the second row in the existing Sprite focus flow and the duplicated restart refusal with a real selected-session summary. Trace the feedback producers including notices and errors. Correlate by session and attempt. Reuse current recovery clocks, cloud and picker, Changes refresh, Details and action permissions. Update affected tests and all locales.

## Out of scope

Transport retries, new timers, changes to send authorization and unrelated launch errors.

## Acceptance

- Quick recovery shows no warning or extra row. Cached history is readable and saved Changes remain marked until refreshed.
- Preserve editable drafts and attachment references, block all sends during checks and restore normal permissions without dispatch.
- Show a delay explanation at 15 seconds and one actionable notice at 60 seconds or definitive obstruction. Keep true failures and stopped-session controls visible. Distinguish missing prompts from blocked recovery.

See the [combined preview](plan.md#ascii-ui-preview).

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

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/task-page-feedback.tsx",
    "apps/web/components/task/task-page-recovery-feedback.test.tsx",
    "apps/web/components/task/ensure-session-error.tsx",
    "apps/web/components/task/ensure-session-error-guard.test.tsx",
    "apps/web/components/task/remote-cloud-tooltip.tsx",
    "apps/web/components/task/mobile/session-mobile-top-bar.tsx",
    "apps/web/components/task/changes-panel.tsx",
    "apps/web/components/task/chat/remote-continuity-summary.tsx",
    "apps/web/components/task/chat/remote-continuity-summary.test.tsx",
    "apps/web/components/task/chat/remote-continuity-details.tsx",
    "apps/web/components/task/chat/remote-continuity-view.ts",
    "apps/web/lib/recovery-display.ts",
    "apps/web/e2e/helpers/session-entry-recovery.ts",
    "apps/web/e2e/tests/task/remote-03-metrics-helpers.ts",
    "apps/web/e2e/tests/task/sprite-focus-flow.ts",
    "apps/web/e2e/tests/task/sprite-focus.spec.ts",
    "apps/web/e2e/tests/task/mobile-sprite-focus.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task/executor-settings-button.tsx",
    "apps/web/components/task/executor-settings-button.test.tsx",
    "apps/web/components/task/task-page-inner.tsx",
    "apps/web/components/task/sprite-focus-context.ts",
    "apps/web/hooks/domains/session/use-session-git-reads-recovery.test.ts",
    "apps/web/e2e/helpers/remote-continuity-restart.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-ui.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-fixture.ts",
    "apps/web/e2e/helpers/remote-continuity-restart-transport.ts",
    "apps/web/e2e/tests/system/restore-reconnect.spec.ts",
    "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts",
    "apps/web/components/task/task-cloud-availability.tsx",
    "apps/web/components/task/task-layout.tsx",
    "apps/web/components/task/remote-continuity-facts.tsx",
    "apps/web/e2e/helpers/remote-continuity.ts",
    "apps/web/e2e/tests/task/remote-03-metrics.spec.ts",
    "apps/web/e2e/tests/settings/kubernetes-task-environment.spec.ts",
    "apps/web/e2e/tests/kubernetes/kubernetes-agent-sandbox.spec.ts",
    "apps/web/e2e/tests/kubernetes/kubernetes-executor.spec.ts",
    "docs/public/sessions-and-review.md",
    "apps/web/e2e/helpers/session-resume-recovery.ts",
    "apps/web/e2e/tests/auth/external-management-helpers.ts",
    "apps/web/e2e/tests/auth/external-management.spec.ts",
    "apps/web/e2e/tests/auth/mobile-external-management.spec.ts",
    ".changelog/pr-6169.json"
  ],
  "scenarios": [
    {
      "id": "focus",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.9",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.10",
        "AC-PLATFORM-REMOTE-CONTINUITY-006.6"
      ],
      "owner": "02-quiet-focus",
      "setup": "Warm and cold tasks with saved history, cached changes and a healthy sibling",
      "action": "Open, edit, try keyboard send, switch tabs, reload and complete verification",
      "expected": "Stable header and history, draft retained, zero dispatch, one refresh after recovery and sibling still usable",
      "check": "Sprite focus Playwright flows with request spies and layout assertions",
      "surfaces": [
        "desktop/waking",
        "phone/waking",
        "desktop/ready",
        "phone/ready"
      ]
    },
    {
      "id": "attention",
      "ac": [
        "AC-PLATFORM-REMOTE-CONTINUITY-005.9",
        "AC-PLATFORM-REMOTE-CONTINUITY-005.11"
      ],
      "owner": "02-quiet-focus",
      "setup": "Hold verification for 15 and 60 seconds then inject explicit missing evidence or generic blocked proof",
      "action": "Inspect status, open review, retry safely and deliver delayed success",
      "expected": "One truthful notice only at obstruction or stall, no duplicate guard, focus restored and stale notice cleared",
      "check": "Restart Playwright journeys with controlled time and summary transitions",
      "surfaces": [
        "desktop/stalled",
        "phone/stalled",
        "desktop/review",
        "phone/review"
      ]
    }
  ]
}
```

## Verification

Capture before and after screenshots at 1280x800 and 390x844, including the review sheet. Inspect zoom, keyboard focus, touch, wrapping and scroll. Record tab positions, announcements, draft and network counts. The critical risk is hiding a real failure. Inject an unrelated launch error alongside a guard and verify it survives. Retain unknown and stopped controls.

```bash
set -e
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/task/chat/remote-continuity-summary.test.tsx components/task/task-page-recovery-feedback.test.tsx components/task/ensure-session-error-guard.test.tsx components/task/executor-settings-button.test.tsx hooks/domains/session/use-session-git-reads-recovery.test.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project chromium tests/task/sprite-focus.spec.ts tests/system/restore-reconnect.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-sprite-focus.spec.ts tests/system/mobile-restore-reconnect.spec.ts)
git diff --check
```

Use the existing restart journey for draft persistence, timers and review. Use the focused Git reads suite for exact refresh counts.

## Files likely touched

- `apps/web/components/task/task-page-feedback.tsx`
- `apps/web/components/task/task-page-recovery-feedback.test.tsx`
- `apps/web/components/task/ensure-session-error.tsx`
- `apps/web/components/task/ensure-session-error-guard.test.tsx`
- `apps/web/components/task/remote-cloud-tooltip.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/task/changes-panel.tsx`
- `apps/web/components/task/chat/remote-continuity-summary.tsx`
- `apps/web/components/task/chat/remote-continuity-summary.test.tsx`
- `apps/web/components/task/chat/remote-continuity-details.tsx`
- `apps/web/components/task/chat/remote-continuity-view.ts`
- `apps/web/lib/recovery-display.ts`
- `apps/web/e2e/helpers/session-entry-recovery.ts`
- `apps/web/e2e/tests/task/remote-03-metrics-helpers.ts`
- `apps/web/e2e/tests/task/sprite-focus-flow.ts`
- `apps/web/e2e/tests/task/sprite-focus.spec.ts`
- `apps/web/e2e/tests/task/mobile-sprite-focus.spec.ts`
- `apps/web/src/locales/en/task.json`
- `apps/web/src/locales/fr/task.json`
- `apps/web/src/locales/ja/task.json`
- `apps/web/src/locales/ko/task.json`
- `apps/web/src/locales/pseudo/task.json`
- `apps/web/src/locales/pt-pt/task.json`
- `apps/web/src/locales/zh-cn/task.json`
- `apps/web/src/locales/zh-hk/task.json`
- `apps/web/src/locales/zh-tw/task.json`

## Dependencies

Finish after 01-verify-history. UI fixtures can start independently. Verify final reason mapping against the corrected backend before closure.

## Risks

Late summaries can overwrite a healthy sibling or revive a stale warning.

## Parallelism

Sequential.

## Inputs

[Retained ownership and reporting](../../specs/platform/system-design/remote-executor-continuity.md) and the scenario fixtures above.

## Results

```json
[
  {
    "id": "focus",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "174d700be5dad2a673aa31103febe8a18f077dbdfb897d025beec42e9e8a10e3",
    "observed": "Working tree. The page originally rendered wake and restart rows. The focused suites and both managed Playwright projects now show a single wake request and restore saved messages, draft and attachment across reload and sibling switches without implicit send. The Git reads test confirms one refresh for the affected session.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/2.log"
    ],
    "review": {
      "desktop/waking": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/waking.png",
        "simplicity": "No action required during automatic wake.",
        "visual": "Compact spinner occupies the header slot without a second row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/waking": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/waking.png",
        "simplicity": "No action required during automatic wake.",
        "visual": "Compact spinner occupies the header slot without a second row.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/connected.png",
        "simplicity": "Conversation resumes without a decision.",
        "visual": "No progress row remains and history remains readable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/connected.png",
        "simplicity": "Conversation resumes without a decision.",
        "visual": "No progress row remains and history remains readable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/2.log": "ddba23113a1e8c64a4e2e78e66ea7ab2b99061171e3359b712fc9ff047bfe43b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/waking.png": "fca9f0213742f66462bfb299824b71ac50a31bf673b8a1f8ea42d4d58e4eedae",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/waking.png": "060b100119fcce15c397cc1475bea4122912f7ff27c10f3f626f54fbd7c0f258",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/connected.png": "9c853929d80207f5721e7c0e65e881b50cda695de512377f149eff4869a62a76",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/connected.png": "4fef65e281b7a639b060ed51f7e398d1efea17d3d2e99fb96917d4e127cdc5c3"
    }
  },
  {
    "id": "attention",
    "attempt": 1,
    "revision": "1b4e00dfac3a77a79554b545d702d243da197d2a",
    "digest": "174d700be5dad2a673aa31103febe8a18f077dbdfb897d025beec42e9e8a10e3",
    "observed": "Working tree. The composer originally displayed routine progress. Both managed Playwright projects now show slow status in the cloud, a stalled action at 60 seconds, and Review session for explicit prompt uncertainty. Details return focus and recovery clears attention. Unrelated errors and stopped controls remain visible.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/2.log"
    ],
    "review": {
      "desktop/stalled": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/stalled.png",
        "simplicity": "Recheck and inspection remain available.",
        "visual": "The stalled notice sits above the draft with legible controls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stalled": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/stalled.png",
        "simplicity": "Recheck and inspection remain available.",
        "visual": "The stalled notice sits above the draft with legible controls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/review-session.png",
        "simplicity": "The primary action opens session details.",
        "visual": "Muted panel and amber icon separate the guidance from the draft.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/review-session.png",
        "simplicity": "The primary action opens session details.",
        "visual": "Muted panel and amber icon separate the guidance from the draft.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/2.log": "ddba23113a1e8c64a4e2e78e66ea7ab2b99061171e3359b712fc9ff047bfe43b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/stalled.png": "be950dcc59ecec61432975458094af0e42c835733f7e09879111f8fc4de9be00",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/stalled.png": "8669f653dfa4fd2b5424c2fbad00c72ffbb3913e351e3b1614631c1d266bb741",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/desktop/review-session.png": "3c8e85b741b6cb1d7bfaa43334d500c7289d91ac917aed66a940c6da02bef80c",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/phone/review-session.png": "3a7692c0eb4311733d5196e51f8930fbc4c68acc7ff4bca298fab5fdded065a8"
    }
  },
  {
    "id": "focus",
    "attempt": 2,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "b163d15aae9062aa58ac9726bc84216cf3c7424630a9f611c6f4917d55663462",
    "observed": "The restart and Sprite focus journeys passed on desktop and phone. The cloud uses an interactive disclosure and the focused web cases cover split-panel recovery and touch Retry.",
    "resolution": "Verified the review correction in the working tree. Prior results describe the original implementation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-focus.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-adjacent.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-mobile-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-mobile-pass.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-desktop-auth.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-continuity-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-web-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-type-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/waking": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/waking.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "phone/waking": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/waking.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "desktop/ready": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/connected.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "phone/ready": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/connected.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-focus.log": "5917abb0953e08128f78ffb2c2e2747e1fa7b0c0758a9d8306d1e33e1fc22720",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-adjacent.log": "2b4242c2a6f567a41602fef4e802b866acfcf857016576042699999eb623f514",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-mobile-final.log": "4883d529ac26cc63ebaede668a08d4014ea291af4d1f69a7d81545e0fcaeedf5",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-mobile-pass.log": "652d43d7c1258810275d19445083f7be1de429d6175a01557e6c4529df8f170a",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-desktop-auth.log": "1ae1f740a890556fb543523eddf16964a0c513bff329c7ff2e5592286246d5b9",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-continuity-final.log": "1320a0682c49c3d0015972f2fd50a1b8da123daaae355a8bd58640ddc0fa56d2",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-web-final.log": "af6593f9d9dafbaf1655ad660c58d8cf2299a257c531cedbd81c8c797462aabc",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-type-final.log": "b010454d75567994643b4814e515404273bd18872c92cb50f07f5badfce3931b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/waking.png": "3a38e3eef38c8e05580368699624756db076f644ad9533045fb6ceeec56af922",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/waking.png": "060b100119fcce15c397cc1475bea4122912f7ff27c10f3f626f54fbd7c0f258",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/connected.png": "db8d99019d4e02b030fed239f964707c208e0d686ffee90e6681295d5138cf2c",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/connected.png": "4fef65e281b7a639b060ed51f7e398d1efea17d3d2e99fb96917d4e127cdc5c3"
    }
  },
  {
    "id": "attention",
    "attempt": 2,
    "revision": "beebc35d64f279c31d1a62708b1f2b96ab03db58",
    "digest": "b163d15aae9062aa58ac9726bc84216cf3c7424630a9f611c6f4917d55663462",
    "observed": "The restart journeys opened recovery details and retained drafts. Desktop keyboard checks verified initial focus in the popover and focus return on Escape. New captures show the stalled and missing-prompt states.",
    "resolution": "Verified the review correction in the working tree. Prior results describe the original implementation.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-focus.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-adjacent.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-mobile-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-mobile-pass.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-desktop-auth.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-continuity-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-web-final.log",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-type-final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop/stalled": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/stalled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "phone/stalled": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/stalled.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/review-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/review-session.png",
        "simplicity_verdict": "pass",
        "simplicity": "The existing conversation remains available and recovery actions appear when needed.",
        "visual_verdict": "pass",
        "visual": "The status and controls fit the viewport without displacing the routine task view."
      }
    },
    "sha256": {
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-focus.log": "5917abb0953e08128f78ffb2c2e2747e1fa7b0c0758a9d8306d1e33e1fc22720",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-desktop-adjacent.log": "2b4242c2a6f567a41602fef4e802b866acfcf857016576042699999eb623f514",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-mobile-final.log": "4883d529ac26cc63ebaede668a08d4014ea291af4d1f69a7d81545e0fcaeedf5",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-mobile-pass.log": "652d43d7c1258810275d19445083f7be1de429d6175a01557e6c4529df8f170a",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-unarchive-desktop-auth.log": "1ae1f740a890556fb543523eddf16964a0c513bff329c7ff2e5592286246d5b9",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-continuity-final.log": "1320a0682c49c3d0015972f2fd50a1b8da123daaae355a8bd58640ddc0fa56d2",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-web-final.log": "af6593f9d9dafbaf1655ad660c58d8cf2299a257c531cedbd81c8c797462aabc",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/6169-type-final.log": "b010454d75567994643b4814e515404273bd18872c92cb50f07f5badfce3931b",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/stalled.png": "d8f62205b44605fd7d73d131deed436fc445b32c79e6f0e8b3182c73349a8f64",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/stalled.png": "8669f653dfa4fd2b5424c2fbad00c72ffbb3913e351e3b1614631c1d266bb741",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/desktop/review-session.png": "fe5805e4814bc34b75b14e51e5d7999116501dda080a1138ba919ba2bb1458c6",
      "/root/.cache/kdev-control/runs/quiet-focus-b56d/fixup/phone/review-session.png": "3da53f78cd99c69863677976d2ec38efbfd0d5fbf9411760eb7c20fc0976461a"
    }
  }
]
```
