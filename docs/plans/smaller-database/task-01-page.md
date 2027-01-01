---
id: "01-page"
specification_version: 1
title: "Simplify the cleanup page"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-004
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.2
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.5
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.6
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 01: Simplify the cleanup page

## Summary

Add a dismiss control to finished cleanup results, replace the old-schedules box with one line, and stop claiming that options changed after a reload.

## In scope

- Per-user, per-database storage of the dismissed run ID, focus return and hidden region.
- On or Off badge, one count line for paused rules, one row for each active rule.
- Edit tracking for the changed-options message.
- Copy in every locale and the public operations guide.

## Out of scope

- Backend status, schedule or migration changes.
- The Database maintenance card and the Backups and Logs tabs.

## Acceptance

- A dismissed result stays hidden after reload, and a new run appears.
- Paused rules use one line, active rules keep every detail, and no empty field appears.
- Desktop and phone have no overflow, and phone targets are at least 44 px.

## ASCII UI preview

See the [full preview](plan.md#ascii-ui-preview).

```text
UI-01  Database tab, desktop, finished run and paused old rules
[ok] Removed 5.4 GB. ...                                      [x]
 > Details
-----------------------------------------------------------------
Database 13.1 GB   Backups 53.9 GB                      (i) Details
...
Automatic cleanup  (Off)                            [Edit schedule]
One-time cleanup does not change this schedule.
2 old schedules are paused.  Review

UI-02  Schedule row, desktop, one active old rule
Automatic cleanup  (Off)                            [Edit schedule]
History compaction                            Next check: 31 Dec, 09:00
  Tool results (3 months), Historical diffs (3 months)
1 old schedule is paused.  Review

UI-03  Phone
[ok] Removed 5.4 GB. ...    [x]
 > Details
-------------------------------
Automatic cleanup  (Off)
One-time cleanup does not
change this schedule.
[Edit schedule]
2 old schedules are paused.
Review
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6509.json",
    "apps/web/components/settings/system/cleanup-model.ts",
    "apps/web/components/settings/system/cleanup-review.test.tsx",
    "apps/web/components/settings/system/cleanup-run-panel.tsx",
    "apps/web/components/settings/system/cleanup-schedule-rows.test.tsx",
    "apps/web/components/settings/system/cleanup-schedule.tsx",
    "apps/web/components/settings/system/cleanup-workspace-hooks.ts",
    "apps/web/components/settings/system/database-cleanup-results.test.tsx",
    "apps/web/components/settings/system/database-cleanup.test.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/e2e/tests/system/database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts",
    "apps/web/hooks/domains/system/use-database-size-warning.ts",
    "apps/web/hooks/domains/system/use-dismissed-cleanup-run.test.ts",
    "apps/web/hooks/domains/system/use-dismissed-cleanup-run.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "dismiss",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.5"
      ],
      "owner": "01-page",
      "setup": "Mock a succeeded run, a running run and a failed shrink.",
      "action": "Dismiss the finished result, reload, then report a new run ID. Look for the control on the other two states.",
      "expected": "The first result stays hidden, the new run appears, focus moves to the period control, and the running and retry-shrink states have no dismiss control.",
      "check": "use-dismissed-cleanup-run.test.ts, database-cleanup-results.test.tsx and both Playwright files",
      "surfaces": [
        "desktop/result",
        "phone/result"
      ]
    },
    {
      "id": "old-schedules",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-004.2"
      ],
      "owner": "01-page",
      "setup": "Mock two paused rules, one without categories, then one active and one paused rule.",
      "action": "Open the page, select Review and close the editor.",
      "expected": "Paused rules show one count line. The active rule shows its categories and next check. The editor opens with the replacement warning, and focus returns to Review.",
      "check": "cleanup-review.test.tsx and both Playwright files",
      "surfaces": [
        "desktop/schedule",
        "phone/schedule"
      ]
    },
    {
      "id": "changed-options",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.6"
      ],
      "owner": "01-page",
      "setup": "Finish an operation with a selection that differs from the defaults.",
      "action": "Reload, then change the period.",
      "expected": "No changed-options message appears after the reload. It appears after the edit, and review stays unavailable until a new check.",
      "check": "database-cleanup-results.test.tsx and database-cleanup.spec.ts",
      "surfaces": [
        "desktop/analysis"
      ]
    }
  ]
}
```

## Verification

The most likely failure is a dismissal that also hides the next run, or one that hides the only shrink retry. `dismiss` covers both.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/settings/system hooks/domains/system)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check && pnpm run i18n:parity)
(cd apps/web && pnpm e2e:run --project chromium e2e/tests/system/database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome e2e/tests/system/mobile-database-cleanup.spec.ts)
```

## Files likely touched

- `.changelog/pr-6509.json`
- `apps/web/components/settings/system/cleanup-model.ts`
- `apps/web/components/settings/system/cleanup-review.test.tsx`
- `apps/web/components/settings/system/cleanup-run-panel.tsx`
- `apps/web/components/settings/system/cleanup-schedule-rows.test.tsx`
- `apps/web/components/settings/system/cleanup-schedule.tsx`
- `apps/web/components/settings/system/cleanup-workspace-hooks.ts`
- `apps/web/components/settings/system/database-cleanup-results.test.tsx`
- `apps/web/components/settings/system/database-cleanup.test.tsx`
- `apps/web/components/settings/system/database-cleanup.tsx`
- `apps/web/e2e/tests/system/database-cleanup.spec.ts`
- `apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts`
- `apps/web/hooks/domains/system/use-database-size-warning.ts`
- `apps/web/hooks/domains/system/use-dismissed-cleanup-run.test.ts`
- `apps/web/hooks/domains/system/use-dismissed-cleanup-run.ts`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `docs/public/operations.md`

## Dependencies

None.

## Risks

- Existing tests assert the old state sentence and must change with the badge.

## Parallelism

`parallel-safe`

## Inputs

- The linked requirements and the matching design sections.
- The existing tests beside the listed files.

## Results

Implemented as designed. The result can be dismissed, paused old rules are one
line with **Review**, and the schedule state is a badge. The dismiss control
shares the first row with its message on phones.

- Component, hook, type and translation checks pass.
- The desktop and phone cleanup specs pass, with visual checks in light and dark.

```json
[
  {
    "id": "dismiss",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "e8e3e7a5758515783f69862b4ff9623278299bc42249f891e60f48c65b5e54b5",
    "observed": "The result hid after dismissal and a reload, and a new run appeared. Both browser specs passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-mobile.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log": "640fb75bd929ea6fffa70b6586939bf2e020d0d74c2be63f07d11294f0f6dee3",
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-mobile.log": "c320be109f587dc02e9b7e7805594831652b3b3c6383a0e434b82b478dee5ae7",
      "/root/.cache/kdev-control/runs/smaller-database/chromium-ok-paused-light.png": "5bb12452837d56a67284cf495615af496d99c17c24d1df25c67051de6d259fdc",
      "/root/.cache/kdev-control/runs/smaller-database/mobile-chrome-ok-paused-light.png": "107b821160f0fe88d766a14db4a0db7ad98c4f5d9bab8dcd8332ef930b608f43"
    },
    "verdict": "pass",
    "review": {
      "desktop/result": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/chromium-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "One control hides the finished result without a dialog",
        "visual_verdict": "pass",
        "visual": "The control aligns with the result message and the card has even dividers"
      },
      "phone/result": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/mobile-chrome-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same control hides the result with one tap",
        "visual_verdict": "pass",
        "visual": "The 44 px control stays on the first row beside the message"
      }
    }
  },
  {
    "id": "old-schedules",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "e8e3e7a5758515783f69862b4ff9623278299bc42249f891e60f48c65b5e54b5",
    "observed": "Paused rules took one line, active rules listed categories and next check, and Review opened the editor. Both browser specs passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-mobile.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log": "640fb75bd929ea6fffa70b6586939bf2e020d0d74c2be63f07d11294f0f6dee3",
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-mobile.log": "c320be109f587dc02e9b7e7805594831652b3b3c6383a0e434b82b478dee5ae7",
      "/root/.cache/kdev-control/runs/smaller-database/chromium-failed-active-light-sched.png": "5f88eef54ac04b448a95621a0bc5b0d6bf48565266977a509dc77de1841a8a6b",
      "/root/.cache/kdev-control/runs/smaller-database/mobile-chrome-ok-paused-light-sched.png": "4ff2ee5b716d1213fc1a2a7153040a55a26de0eb1cae5ee6b6ccd8cf06669223"
    },
    "verdict": "pass",
    "review": {
      "desktop/schedule": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/chromium-failed-active-light-sched.png",
        "simplicity_verdict": "pass",
        "simplicity": "One line replaces the box of paused rules and keeps one Review action",
        "visual_verdict": "pass",
        "visual": "Text sizes match and the next check aligns with the edit action"
      },
      "phone/schedule": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/mobile-chrome-ok-paused-light-sched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The paused count and Review fit on one line",
        "visual_verdict": "pass",
        "visual": "The badge, action and link do not wrap or clip"
      }
    }
  },
  {
    "id": "changed-options",
    "attempt": 1,
    "revision": "6faccc9b2c50",
    "digest": "e8e3e7a5758515783f69862b4ff9623278299bc42249f891e60f48c65b5e54b5",
    "observed": "The message stayed absent on load and appeared after an edit. The component test and browser spec passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/smaller-db-e2e-desktop.log": "640fb75bd929ea6fffa70b6586939bf2e020d0d74c2be63f07d11294f0f6dee3",
      "/root/.cache/kdev-control/runs/smaller-database/chromium-ok-paused-light.png": "5bb12452837d56a67284cf495615af496d99c17c24d1df25c67051de6d259fdc"
    },
    "verdict": "pass",
    "review": {
      "desktop/analysis": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/chromium-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "The period and check action stay the only primary choices",
        "visual_verdict": "pass",
        "visual": "No stale message appears beside the check action"
      }
    }
  },
  {
    "id": "dismiss",
    "attempt": 2,
    "revision": "bf9ccc73a45a",
    "digest": "8ec734935cef2c7cd4b585a223ecc737952c271483e5861eed3cd03ed00c8ee2",
    "observed": "The result hid after dismissal and a reload, and a new run appeared. Both browser specs passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-mobile.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log": "f7e246786fdc749741ac74fb3e69e1512e5a2b615cb9aab3402aef9ef10de5f0",
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-mobile.log": "e4b3c53bb8433afb0d37243599762b2bbb424dd3b1131dee79d2d51ae8d39541",
      "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-ok-paused-light.png": "fed0081ddeaa018de9618865906af4a1755f11ee0b21ca0f18900ab00930afb6",
      "/root/.cache/kdev-control/runs/smaller-database/badge/mobile-chrome-ok-paused-light.png": "107b821160f0fe88d766a14db4a0db7ad98c4f5d9bab8dcd8332ef930b608f43"
    },
    "verdict": "pass",
    "review": {
      "desktop/result": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "One control hides the finished result without a dialog",
        "visual_verdict": "pass",
        "visual": "The control aligns with the result message and the card has even dividers"
      },
      "phone/result": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/badge/mobile-chrome-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same control hides the result with one tap",
        "visual_verdict": "pass",
        "visual": "The 44 px control stays on the first row beside the message"
      }
    },
    "resolution": "Reran after the badge began to count active preserved rules."
  },
  {
    "id": "old-schedules",
    "attempt": 2,
    "revision": "bf9ccc73a45a",
    "digest": "8ec734935cef2c7cd4b585a223ecc737952c271483e5861eed3cd03ed00c8ee2",
    "observed": "Paused rules took one line, active rules listed categories and next check, the badge showed On while one was active, and Review opened the editor. Both browser specs passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log",
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-mobile.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log": "f7e246786fdc749741ac74fb3e69e1512e5a2b615cb9aab3402aef9ef10de5f0",
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-mobile.log": "e4b3c53bb8433afb0d37243599762b2bbb424dd3b1131dee79d2d51ae8d39541",
      "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-failed-active-light-sched.png": "6c5d1d59ad2ef2b4c1b28c44908d607fba278dad9a4a95894586cfd7f3a3f13e",
      "/root/.cache/kdev-control/runs/smaller-database/badge/mobile-chrome-ok-paused-light-sched.png": "4ff2ee5b716d1213fc1a2a7153040a55a26de0eb1cae5ee6b6ccd8cf06669223"
    },
    "verdict": "pass",
    "review": {
      "desktop/schedule": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-failed-active-light-sched.png",
        "simplicity_verdict": "pass",
        "simplicity": "One line replaces the box of paused rules and keeps one Review action",
        "visual_verdict": "pass",
        "visual": "Text sizes match and the next check aligns with the edit action"
      },
      "phone/schedule": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/badge/mobile-chrome-ok-paused-light-sched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The paused count and Review fit on one line",
        "visual_verdict": "pass",
        "visual": "The badge, action and link do not wrap or clip"
      }
    },
    "resolution": "Reran after the badge began to count active preserved rules."
  },
  {
    "id": "changed-options",
    "attempt": 2,
    "revision": "bf9ccc73a45a",
    "digest": "8ec734935cef2c7cd4b585a223ecc737952c271483e5861eed3cd03ed00c8ee2",
    "observed": "The message stayed absent on load and appeared after an edit. The component test and browser spec passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/smaller-database/badge/smaller-db-e2e-desktop.log": "f7e246786fdc749741ac74fb3e69e1512e5a2b615cb9aab3402aef9ef10de5f0",
      "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-ok-paused-light.png": "fed0081ddeaa018de9618865906af4a1755f11ee0b21ca0f18900ab00930afb6"
    },
    "verdict": "pass",
    "review": {
      "desktop/analysis": {
        "capture": "/root/.cache/kdev-control/runs/smaller-database/badge/chromium-ok-paused-light.png",
        "simplicity_verdict": "pass",
        "simplicity": "The period and check action stay the only primary choices",
        "visual_verdict": "pass",
        "visual": "No stale message appears beside the check action"
      }
    },
    "resolution": "Reran after the badge began to count active preserved rules."
  }
]
```
