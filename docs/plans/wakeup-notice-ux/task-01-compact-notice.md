---
id: 01-compact-notice
specification_version: 1
title: Compact stopped-agent notice
status: done
wave: 1
depends_on: []
plan: plan.md
requirements:
  - REQ-AGENTS-WAKEUP-HOLD-002
  - REQ-AGENTS-WAKEUP-HOLD-004
acceptance_criteria:
  - AC-AGENTS-WAKEUP-HOLD-002.3
  - AC-AGENTS-WAKEUP-HOLD-004.3
  - AC-AGENTS-WAKEUP-HOLD-004.5
  - AC-AGENTS-WAKEUP-HOLD-004.7
  - AC-AGENTS-WAKEUP-HOLD-004.8
  - AC-AGENTS-WAKEUP-HOLD-004.9
system_design:
  - ../../specs/agents/system-design/wakeup-hold.md
---

# Task 01: Compact stopped-agent notice

## Summary

Deliver selected B treatment and a dismissible incident without changing agent
execution. Extend existing tests before implementation.

## In scope

Banner, details, dismissal storage, alternate resume affordance, localization,
geometry and focused desktop/phone verification.

## Out of scope

Backend execution, background job reconciliation and cross-device preferences.

## Acceptance

- B remains full-width across count updates and reload, with all details retained.
- Dismissal survives reload only for the matching incident and has no execution side effects.
- Keyboard, phone, localization, pending/error recovery and alternate Resume work.

## UI preview

UI-01 desktop: dedicated full-width banner above composer status actions.
Pause icon; Agent stopped; explanation; Resume agent; Details; Close.
UI-02 phone: title and Close, wrapping explanation, then Resume and Details.
UI-03 dismissed: compact Agent stopped control opens Details and Resume.
UI-04 details: desktop popover or phone drawer; job, started-tool and resume
limitations remain available. Pending disables repeated actions and Close;
failed/uncertain resume retains recovery copy. Chat remains the scroll owner.
The selected B mock defines hierarchy, not literal pixels. Neutral tokens,
no horizontal overflow, and 44px phone hit targets are required.

Full composition: [plan](plan.md#ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/background-work/wakeup-hold.tsx",
    "apps/web/components/task/chat/background-work/wakeup-hold.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-chip.tsx",
    "apps/web/components/task/chat/chat-status-bar.tsx",
    "apps/web/e2e/tests/task/wakeup-hold.spec.ts",
    "apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts",
    "apps/web/e2e/tests/task/wakeup-hold-helpers.ts",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/components/task/chat/background-work/blocked-wakeup-notice.tsx",
    "apps/web/components/task/chat/background-work/background-work-wakeup-hold.test.tsx",
    "apps/web/components/task/chat/chat-status-bar.test.tsx",
    "apps/web/hooks/domains/session/use-wakeup-hold-action.ts",
    "apps/web/lib/local-storage.ts",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "notice-recovery",
      "ac": [
        "AC-AGENTS-WAKEUP-HOLD-002.3",
        "AC-AGENTS-WAKEUP-HOLD-004.3",
        "AC-AGENTS-WAKEUP-HOLD-004.5",
        "AC-AGENTS-WAKEUP-HOLD-004.7",
        "AC-AGENTS-WAKEUP-HOLD-004.8",
        "AC-AGENTS-WAKEUP-HOLD-004.9"
      ],
      "owner": "01-compact-notice",
      "setup": "Seed blocked hold with draft and zero jobs; later hydrate two jobs.",
      "action": "Open details, dismiss, reload, recover Resume; change hold revision and session; test storage failure and pending resume.",
      "expected": "Stable full-width neutral banner; only matching incident dismissed; draft and hold preserved; resume remains available.",
      "check": "Focused component tests and existing desktop/mobile Playwright specs; inspect synthetic captures using UI review guidance.",
      "surfaces": [
        "desktop/banner",
        "desktop/details",
        "desktop/dismissed",
        "phone/banner",
        "phone/details",
        "phone/dismissed"
      ]
    }
  ]
}
```

## Verification

Highest risk: dismissal hides all recovery at zero jobs. Explicitly dismiss,
reload, open the compact control and Resume; independently read back the hold
and assert no prompt was sent by Close. Compare banner bounds before/after count
hydration. Inspect desktop and phone captures for hierarchy and containment.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/background-work/wakeup-hold.test.tsx components/task/chat/background-work/background-work-wakeup-hold.test.tsx components/task/chat/chat-status-bar.test.tsx)
(cd apps/web && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run e2e/tests/task/wakeup-hold.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/task/mobile-wakeup-hold.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py handoff docs/plans/wakeup-notice-ux --phase implement --check-format --json
```

Use the managed runner's fresh production build. Add any extracted helpers and
new tests to scenario inputs before recording proof. Run changed-file lint and
format checks, and publish fresh screenshots using the PR skill.

## Files likely touched

- `apps/web/components/task/chat/background-work/wakeup-hold.tsx`
- `apps/web/components/task/chat/background-work/wakeup-hold.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-chip.tsx`
- `apps/web/components/task/chat/chat-status-bar.tsx`
- `apps/web/e2e/tests/task/wakeup-hold.spec.ts`
- `apps/web/e2e/tests/task/mobile-wakeup-hold.spec.ts`
- `apps/web/e2e/tests/task/wakeup-hold-helpers.ts`

- `apps/web/src/locales/*/task.json`

## Dependencies

None.

## Risks

Storage denial, old dismissal hiding new incidents, focus loss and unavailable
Resume after dismissal. Preserve existing uncertain-action handling.

## Parallelism

sequential

## Inputs

Existing wakeup-hold requirement/design; selected B mock; existing component and
Playwright fixtures. Reuse shipped held-wakeup phone Drawer.

## Results

```json
[
  {
    "id": "notice-recovery",
    "attempt": 1,
    "revision": "e70f73c8d0599d6651add8afb24abcedf70d4bcf (dirty task inputs)",
    "digest": "fa447b11d53914632dfefacc127b59e555b0e41c01735c3dc54cff5dd421e7e8",
    "observed": "39 focused tests and desktop/phone E2E pass; dismissal preserves hold and recovery across reload; banner geometry remains stable.",
    "evidence": [
      ".artifacts/evidence/verification.txt"
    ],
    "sha256": {
      ".artifacts/evidence/verification.txt": "1816929c5cd01aa691e9d8be30e1e4b0bb9a5c50ff88f1512556ee2911c243a4",
      ".artifacts/evidence/wakeup-hold--blocked-desktop.png": "5da08b4b54918012c452ca03a655929e2586561aff0af2fa96cd07c7f24fc0ec",
      ".artifacts/evidence/wakeup-hold--notice-details-desktop.png": "349128051e6fc2405ee613cb8f8615117f4823e2bb095384cec873ed36d2d707",
      ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png": "e21439e1f0ef24fdfd4151e189f0b6f8608f2617e1477b25a5e41787e061ae6c",
      ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png": "b21847a5ec3e6a91a80ad393efdc55aee7b0fe4d762452b2da7364c665f7ba7a",
      ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png": "5052935b3bb03281d984d08cfed7ed3f5e910cea1b9902c38f75a45e8fa72bab",
      ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png": "93d133788a37eeb00a6a4aee3969eeeed8b951da180aef3fa594fa642670ecc9"
    },
    "verdict": "pass",
    "review": {
      "desktop/banner": {
        "capture": ".artifacts/evidence/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/details": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-details-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/dismissed": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/banner": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/details": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/dismissed": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      }
    }
  },
  {
    "id": "notice-recovery",
    "attempt": 2,
    "revision": "66b75b19a098204cbcbf97e05375550ced47cb69 (dirty task inputs)",
    "digest": "b2ba33ef770dceadc7eac63ed4849deea755ab3e3d832771ed50898daf9443ed",
    "observed": "Review fixup: 20 focused component tests, 2 desktop and 1 phone E2E pass; dismissed retry remains visible and desktop Resume returns focus to the composer.",
    "evidence": [
      ".artifacts/evidence/pr-6445-review-fixup.txt"
    ],
    "sha256": {
      ".artifacts/evidence/pr-6445-review-fixup.txt": "fffc89c9fd42ef6450eb461c8c8b039bb0bd20e83606949041f8b7de091c90d6",
      ".artifacts/evidence/wakeup-hold--blocked-desktop.png": "5da08b4b54918012c452ca03a655929e2586561aff0af2fa96cd07c7f24fc0ec",
      ".artifacts/evidence/wakeup-hold--notice-details-desktop.png": "349128051e6fc2405ee613cb8f8615117f4823e2bb095384cec873ed36d2d707",
      ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png": "e21439e1f0ef24fdfd4151e189f0b6f8608f2617e1477b25a5e41787e061ae6c",
      ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png": "b21847a5ec3e6a91a80ad393efdc55aee7b0fe4d762452b2da7364c665f7ba7a",
      ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png": "5052935b3bb03281d984d08cfed7ed3f5e910cea1b9902c38f75a45e8fa72bab",
      ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png": "93d133788a37eeb00a6a4aee3969eeeed8b951da180aef3fa594fa642670ecc9"
    },
    "verdict": "pass",
    "resolution": "Refreshed the implementation proof after addressing PR review feedback.",
    "review": {
      "desktop/banner": {
        "capture": ".artifacts/evidence/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/details": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-details-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/dismissed": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/banner": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/details": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/dismissed": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      }
    }
  },
  {
    "id": "notice-recovery",
    "attempt": 3,
    "revision": "b915adfa5ab48d407de4c07fddf39e96a7e70239 (dirty task inputs)",
    "digest": "d9d5cfdee3bf8760ecf9ccefa09d18ebe0e101ab8f0c98f56ca46b9229857831",
    "observed": "Scheduled wakeup details now use one cause-specific explanation; public recovery guidance describes the conditional new-conversation path. Focused component tests, typecheck, lint and published docs validation pass.",
    "evidence": [
      ".artifacts/evidence/pr-6445-review-copy-followup.txt"
    ],
    "sha256": {
      ".artifacts/evidence/pr-6445-review-copy-followup.txt": "84d2cceca89f544bc1de47df8c436468332154ec16b41d2d7efc6ee543ae9b29",
      ".artifacts/evidence/wakeup-hold--blocked-desktop.png": "5da08b4b54918012c452ca03a655929e2586561aff0af2fa96cd07c7f24fc0ec",
      ".artifacts/evidence/wakeup-hold--notice-details-desktop.png": "349128051e6fc2405ee613cb8f8615117f4823e2bb095384cec873ed36d2d707",
      ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png": "e21439e1f0ef24fdfd4151e189f0b6f8608f2617e1477b25a5e41787e061ae6c",
      ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png": "b21847a5ec3e6a91a80ad393efdc55aee7b0fe4d762452b2da7364c665f7ba7a",
      ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png": "5052935b3bb03281d984d08cfed7ed3f5e910cea1b9902c38f75a45e8fa72bab",
      ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png": "93d133788a37eeb00a6a4aee3969eeeed8b951da180aef3fa594fa642670ecc9"
    },
    "verdict": "pass",
    "resolution": "Addressed top-level CodeRabbit review findings after the first fixup push.",
    "review": {
      "desktop/banner": {
        "capture": ".artifacts/evidence/wakeup-hold--blocked-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/details": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-details-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "desktop/dismissed": {
        "capture": ".artifacts/evidence/wakeup-hold--notice-dismissed-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/banner": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--blocked-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/details": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-details-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      },
      "phone/dismissed": {
        "capture": ".artifacts/evidence/mobile-wakeup-hold--notice-dismissed-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Resume and details remain accessible; dismissal changes only presentation.",
        "visual_verdict": "pass",
        "visual": "Neutral compact presentation, readable text and contained controls."
      }
    }
  }
]
```

The first component run failed in four expected cases before production edits.
Final evidence: 39 component tests, 2 desktop and 1 phone E2E tests passed.
Typecheck, changed-file lint, locale and documentation checks passed.
Initial sandbox cache denial was resolved by an approved isolated E2E retry.
