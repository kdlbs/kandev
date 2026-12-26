---
id: "02-explain-recovery"
specification_version: 1
title: "Explain uncertain delivery"
status: done
wave: 1
depends_on: []
finishes_after: ["01-settle-handoffs"]
plan: plan.md
requirements:
  - REQ-TASKS-RESUME-PROMPT-QUEUE-005
system_design:
  - ../../specs/tasks/system-design/resume-prompt-queue.md
acceptance_criteria:
  - AC-TASKS-RESUME-PROMPT-QUEUE-005.3
---

# Task 02: Explain uncertain delivery

## Summary

Map the active queue reason in the shared recovery flow. Explain the risk before any action and clear stale copy on resolution.

## In scope

Use i18next in every shipped locale and regenerate derived catalogs. Exercise the existing banner and chat actions with keyboard and touch.

## Out of scope

No production data repair, new recovery action or automatic replay.

## Acceptance

- Only the current open queue reason receives specific copy.
- The active recovery surface explains duplicate risk, actions fit, warnings disappear and one queued entry remains.

## ASCII UI preview

UI-01. Open task with uncertain delivery, AC-TASKS-RESUME-PROMPT-QUEUE-005.3. Use the same explanation in each recovery surface. When chat owns recovery,
show the card alone to avoid duplicate controls.

```text
Task warning
Queued message delivery is uncertain
Kandev paused retries to avoid sending the message twice.
Check the conversation before resuming, as the message may return to the queue.
[Retry]

Chat recovery card
Queued message delivery is uncertain
Kandev paused retries to avoid sending the message twice.
Check the conversation before resuming, as the message may return to the queue.
[Resume session]  [Start fresh session]
```

Keep the existing banner and scrolling chat positions and authorized actions.
On phones wrap text and stack actions in the same order within the viewport.
Keep focus visible, announce the reason, and use existing busy states.
Wording and spacing are illustrative. Both warnings clear on resolution.
Check UI-01 with the desktop and phone recovery journeys.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6259.json",
    "apps/web/lib/session-recovery-flow.ts",
    "apps/web/lib/session-recovery-flow.test.ts",
    "apps/web/components/task/chat/automatic-recovery-presentation.test.tsx",
    "apps/web/components/task/chat/session-recovery-model.ts",
    "apps/web/components/task/ensure-session-error.tsx",
    "apps/web/e2e/helpers/queued-handoff-recovery.ts",
    "apps/web/e2e/tests/session/session-recovery.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-recovery.spec.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "active-reason",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-005.3"
      ],
      "owner": "02-explain-recovery",
      "setup": "Open, resolved and unrelated blocks",
      "action": "Project each state and switch sessions",
      "expected": "Only the current open queue reason receives specific copy",
      "check": "Vitest session-recovery-flow.test.ts, shows only the active uncertain queue reason",
      "surfaces": []
    },
    {
      "id": "desktop-resume",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-005.3"
      ],
      "owner": "02-explain-recovery",
      "setup": "Seed isolated blocked task with Auto-run off and one retained claim",
      "action": "Open task, activate Resume once and reload",
      "expected": "The active recovery surface explains duplicate risk, actions fit, warnings disappear and one queued entry remains",
      "check": "Run desktop Playwright session recovery spec and inspect before and after captures with UI review checklist",
      "surfaces": [
        "desktop/blocked",
        "desktop/resolved"
      ]
    },
    {
      "id": "phone-resume",
      "ac": [
        "AC-TASKS-RESUME-PROMPT-QUEUE-005.3"
      ],
      "owner": "02-explain-recovery",
      "setup": "Seed isolated blocked task with Auto-run off and one retained claim",
      "action": "Open task, activate Resume once and reload",
      "expected": "The active recovery surface explains duplicate risk, actions fit, warnings disappear and one queued entry remains",
      "check": "Run phone Playwright session recovery spec and inspect before and after captures with UI review checklist",
      "surfaces": [
        "phone/blocked",
        "phone/resolved"
      ]
    }
  ]
}
```

## Verification

A generic banner can contradict a specific card. Inspect both after a cold reload and verify that neither survives resolution. Retain the failing baseline and passing output for each scenario.
Inspect UI-01 at 1280x800 and 390x844 for wrapping, action order, focus and overflow. Retain screenshots for each state.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/session-recovery-flow.test.ts components/task/chat/{session-recovery-context.test.tsx,session-recovery-model.test.ts,session-recovery-card.test.tsx,automatic-recovery-presentation.test.tsx})
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium -- --project mobile-chrome --retries=0 tests/session/session-recovery.spec.ts tests/session/mobile-session-recovery.spec.ts --grep 'uncertain queued delivery')
git diff --check
```

## Files likely touched

- `apps/web/lib/session-recovery-flow.ts`
- `apps/web/lib/session-recovery-flow.test.ts`
- `apps/web/lib/recovery-display.ts`
- `apps/web/components/task/chat/session-recovery-model.ts`
- `apps/web/components/task/ensure-session-error.tsx`
- `apps/web/e2e/tests/session/session-recovery.spec.ts`
- `apps/web/e2e/tests/session/mobile-session-recovery.spec.ts`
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

Can start with the existing reason. Finish integrated checks after 01-settle-handoffs.

## Risks

A generic banner can contradict a specific card. Inspect both after a cold reload and verify that neither survives resolution.

## Parallelism

sequential

## Inputs

[Requirement 005](../../specs/tasks/requirements/resume-prompt-queue.md)
and [queued handoff design](../../specs/tasks/system-design/resume-prompt-queue.md#queued-handoff-delivery-across-restart).
See Scenarios for source files and fixtures.

## Resume

```json
{"progress": "Implemented and verified.", "files": "See scenario inputs.", "evidence": "See Results for focused checks and hashes.", "remaining": "None in this work order.", "next": "Retain evidence for integration."}
```

## Results

```json
[
  {
    "id": "active-reason",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "9062bfa25359cfb30e94889d34cb2a79c3b5fa2263c047e3c13693c94f27950f",
    "observed": "Missing open queue block selector.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/web-red.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/web-red.log": "0a2f0021b033af075c52ba84c448efdb9590a26ea5d9b11ef6105ec9cf564f15"
    },
    "verdict": "fail"
  },
  {
    "id": "active-reason",
    "attempt": 2,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "9062bfa25359cfb30e94889d34cb2a79c3b5fa2263c047e3c13693c94f27950f",
    "observed": "75 tests passed including banner, active queue reason, unrelated and cleared blocks.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/web-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/web-final.log": "20bfa729761340aa3c937f38310d1ac8326b09a14d4ea1a61cbbeacc05c61293"
    },
    "verdict": "pass",
    "resolution": "Project the open queue reason through the existing banner and chat owners."
  },
  {
    "id": "desktop-resume",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "9062bfa25359cfb30e94889d34cb2a79c3b5fa2263c047e3c13693c94f27950f",
    "observed": "Isolated backend restart showed uncertain delivery. Keyboard activation resolved the block and one original entry survived reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/browser-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/browser-final.log": "0a252b3d858c6941d2f6b3bbd7ccb3b480af9b806e45d9543e794ead897f52b6",
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/desktop-blocked.png": "6eea0adcbebbca8764bab7af9ac3dafff5ea6d0957095b257a56caa857d17060",
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/desktop-resolved.png": "8d88415578e72f09ce65ce5cb6dde005f7599a13c9535fa618eafaace629745f"
    },
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/queued-handoff-2cd69/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Single warning explains duplicate risk directly above Resume.",
        "visual_verdict": "pass",
        "visual": "Side-by-side actions fit below the warning at 1280x800."
      },
      "desktop/resolved": {
        "capture": "/root/.cache/kdev-control/runs/queued-handoff-2cd69/desktop-resolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "One queued message and the composer replace recovery controls.",
        "visual_verdict": "pass",
        "visual": "The queue count remains visible above the unobscured composer with no stale warning."
      }
    },
    "proof_environment": "local Playwright",
    "simulated_provider": true
  },
  {
    "id": "phone-resume",
    "attempt": 1,
    "revision": "d6a48f3b1afa1cf2c053e036ade41c092a2fa580",
    "digest": "9062bfa25359cfb30e94889d34cb2a79c3b5fa2263c047e3c13693c94f27950f",
    "observed": "Isolated backend restart showed uncertain delivery. Tap resolved the block and one original entry survived reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/browser-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/browser-final.log": "0a252b3d858c6941d2f6b3bbd7ccb3b480af9b806e45d9543e794ead897f52b6",
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/phone-blocked.png": "cfacc3464b52c86eceb339775d321ec542dc7a47555c85b157633e05f12350f9",
      "/root/.cache/kdev-control/runs/queued-handoff-2cd69/phone-resolved.png": "f1481bf3da2be3e90b4eea96369871f9c86eab1f6269c3b22155036118e0a879"
    },
    "verdict": "pass",
    "review": {
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/queued-handoff-2cd69/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Single warning explains duplicate risk directly above Resume.",
        "visual_verdict": "pass",
        "visual": "Stacked touch targets and wrapped explanation fit within 390x844."
      },
      "phone/resolved": {
        "capture": "/root/.cache/kdev-control/runs/queued-handoff-2cd69/phone-resolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "One queued message and the composer replace recovery controls.",
        "visual_verdict": "pass",
        "visual": "The queue count remains visible above the unobscured composer with no stale warning."
      }
    },
    "proof_environment": "local Playwright",
    "simulated_provider": true
  },
  {
    "id": "active-reason",
    "attempt": 3,
    "revision": "4013a943670c4e428f8818e9ac7c4a31f9c4bcc1",
    "digest": "f9b386456e174615ab096c4dd4b298bb18e41c9dd55a93849709db1d813ce3a4",
    "observed": "76 tests passed, including a standalone queue warning before any failed recovery attempt.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-web.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-web.log": "1f0f70ec6ab5fbfa15aa2d6fd77b8a78b402897c88acdc9193405e0940d56faa"
    },
    "verdict": "pass",
    "resolution": "Reran on the rebased branch after addressing review feedback."
  },
  {
    "id": "desktop-resume",
    "attempt": 2,
    "revision": "4013a943670c4e428f8818e9ac7c4a31f9c4bcc1",
    "digest": "f9b386456e174615ab096c4dd4b298bb18e41c9dd55a93849709db1d813ce3a4",
    "observed": "Isolated backend restart showed uncertain delivery. Keyboard activation resolved the block and one original entry survived reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-browser.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-browser.log": "3b14672897254524517bbfa28c4d14d378e0f928cb14a8127d464d5e879e0131",
      "/root/.cache/kdev-control/runs/pr6259-fixup/desktop-blocked.png": "4f53e9f7975c2c4c0060d627040f7cd159b8c0b0051739fc3b18071917ca2c37",
      "/root/.cache/kdev-control/runs/pr6259-fixup/desktop-resolved.png": "9c54d044e582bf87375025265e52057345469801421b35b9a7a0bd353d1bae24"
    },
    "verdict": "pass",
    "review": {
      "desktop/blocked": {
        "capture": "/root/.cache/kdev-control/runs/pr6259-fixup/desktop-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Single warning explains duplicate risk directly above Resume.",
        "visual_verdict": "pass",
        "visual": "Side-by-side actions fit below the warning at 1280x800."
      },
      "desktop/resolved": {
        "capture": "/root/.cache/kdev-control/runs/pr6259-fixup/desktop-resolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "One queued message and the composer replace recovery controls.",
        "visual_verdict": "pass",
        "visual": "The queue count remains visible above the unobscured composer with no stale warning."
      }
    },
    "proof_environment": "local Playwright",
    "simulated_provider": true,
    "resolution": "Reran on the rebased branch after addressing review feedback."
  },
  {
    "id": "phone-resume",
    "attempt": 2,
    "revision": "4013a943670c4e428f8818e9ac7c4a31f9c4bcc1",
    "digest": "f9b386456e174615ab096c4dd4b298bb18e41c9dd55a93849709db1d813ce3a4",
    "observed": "Isolated backend restart showed uncertain delivery. Tap resolved the block and one original entry survived reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-browser.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6259-fixup/rebased-browser.log": "3b14672897254524517bbfa28c4d14d378e0f928cb14a8127d464d5e879e0131",
      "/root/.cache/kdev-control/runs/pr6259-fixup/phone-blocked.png": "04ee8f1acff06c016fde82734b63d8f0ebc4693b38a78d69b257c98c05161e17",
      "/root/.cache/kdev-control/runs/pr6259-fixup/phone-resolved.png": "1b3753e22f982a560d832af0a020e3f6e8ecc7eee95f660a68fe964a81f20528"
    },
    "verdict": "pass",
    "review": {
      "phone/blocked": {
        "capture": "/root/.cache/kdev-control/runs/pr6259-fixup/phone-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Single warning explains duplicate risk directly above Resume.",
        "visual_verdict": "pass",
        "visual": "Stacked touch targets and wrapped explanation fit within 390x844."
      },
      "phone/resolved": {
        "capture": "/root/.cache/kdev-control/runs/pr6259-fixup/phone-resolved.png",
        "simplicity_verdict": "pass",
        "simplicity": "One queued message and the composer replace recovery controls.",
        "visual_verdict": "pass",
        "visual": "The queue count remains visible above the unobscured composer with no stale warning."
      }
    },
    "proof_environment": "local Playwright",
    "simulated_provider": true,
    "resolution": "Reran on the rebased branch after addressing review feedback."
  }
]
```
