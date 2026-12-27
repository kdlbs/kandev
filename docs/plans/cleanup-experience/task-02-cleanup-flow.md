---
id: "02-cleanup-flow"
specification_version: 1
title: "Redesign the cleanup journey"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-005
  - REQ-SYSTEM-PAGE-DATABASE-CLEANUP-006
acceptance_criteria:
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3
  - AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3
system_design:
  - ../../specs/system-page/system-design/database-cleanup.md
---

# Task 02: Redesign the cleanup journey

## Summary

Recompose storage, selection, estimates, custom ages, review, progress, result, schedule and details. Preserve consent, permissions and recovery, localize every state and refresh affected public cleanup instructions.

## In scope

Recompose storage, selection, estimates, custom ages, review, progress, result, schedule and details. Preserve consent, permissions and recovery, localize every state and refresh affected public cleanup instructions.

## Out of scope

No retention policy, schema or API changes. No Git export changes.

## Acceptance

- Present one current action and an accurate estimate.
- Keep review and dialogs usable by touch and keyboard.
- Show truthful phase outcomes and only safe retries.

## ASCII UI preview

UI-01: Data & Logs / Database, desktop. Today the nested failure and repeated error precede a second full form. Replace that stack with one current section. AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3 and AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Last result (open after a terminal run; collapsed only during new work)
Backup failed. Nothing was removed.                         [Analyze again]
------------------------------------------------------------------------
Storage and cleanup               Updated recently    Details   Manage backups
Database        Reusable     Backups      Recovery      Size warning
------------------------------------------------------------------------
Clean up old details
[30 days v]       [Finished or archived tasks v]
[x] Tool results and terminal output              42 items      180 MB
[x] Historical diffs                               8 items       34 MB
[x] Completed cleanup job details                  0 items        0 MB
214 MB eligible    Disk savings depend on shrink.       [Review cleanup]
------------------------------------------------------------------------
Automatic cleanup   Off                                         Edit >

Same action area, other states
Choose categories                                             [Analyze]
Checking tool results...  24 checked                           [Cancel]
Nothing eligible                                       [Change period]
Analysis incomplete. Review unavailable.                 [Analyze again]
```

After a run is accepted, move focus to its status. Move the run region into
view when its state changes and when a saved result is restored after reload.

UI-02: Desktop review and subsequent inline states. AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3.

```text
Review one-time cleanup                                     [x]
214 MB removable content                              50 items
Scope    Finished or archived tasks
Permanent losses
Tool results ... 180 MB       Historical diffs ... 34 MB
Always kept: conversations, attachments and usage history
[x] Create and verify a backup first
    Destination, backup space and full-restore consequences
[ ] Shrink database after cleanup
    Shrink space and temporary write impact
--------------------------------------------------------------
                              [Cancel] [Run cleanup once]

Backing up...  >  Verify  >  Clean up              [Cancel]
Backup failed. Nothing was removed.          [Analyze again]
  > Details    Database unchanged / Disk use up 32 KB
Cleanup complete. 50 items removed.               [Details]
Shrink failed after cleanup. 50 removed.     [Retry shrink]
```

UI-03: Phone page and review drawer. Same criteria and transitions as UI-01 and UI-02.

```text
Last result (open after terminal run; collapsed only during new work)
Backup failed. Nothing was removed.                [Analyze again]
------------------------------------------------------------------------
Storage         Updated recently                  Details
Database        Reusable        Backups        Recovery
Manage backups   Size warning
------------------------------------------------------------------------
Clean up old details
[Period                   v]
[Task scope               v]
[x] Tool results and terminal output
    42 items          180 MB
[x] Historical diffs
     8 items           34 MB
214 MB eligible
[      Review cleanup      ]
Automatic cleanup    Off   >

Review one-time cleanup      [x]
25.8 KB removable content · 1 item
Scope and effective cutoffs
Permanent losses and what stays
[x] Create and verify backup first
    Destination, needed and available space
    Restore impact
[ ] Shrink database after cleanup
    Needed and available space
------------------------------
[Cancel]    [Run cleanup once]
```

Grouping, action priority and state transitions are required. Figures and copy are examples. Use existing spacing and typography tokens, dividers instead of nested outlines and tabular digits. Use compact timestamps, align category counts and amounts, and wrap category amounts below labels on phones. Lead review with impact, then scope, losses and protected data; show capacity with each backup or shrink choice. Pin dialog headings and safe-area action footers around a scrolling body. Custom ages, details and schedule use the same frame with their own actions. Show one current action and one error in the currently open surface. Test UI-01 through UI-03 in the two system browser specs below.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6311.json",
    "apps/web/components/settings/system/cleanup-analysis-panel.tsx",
    "apps/web/components/settings/system/cleanup-custom-ages.tsx",
    "apps/web/components/settings/system/cleanup-dialog-shell.tsx",
    "apps/web/components/settings/system/cleanup-model.ts",
    "apps/web/components/settings/system/cleanup-review-capacity.test.tsx",
    "apps/web/components/settings/system/cleanup-review.test.tsx",
    "apps/web/components/settings/system/cleanup-review.tsx",
    "apps/web/components/settings/system/cleanup-run-panel.tsx",
    "apps/web/components/settings/system/cleanup-schedule.tsx",
    "apps/web/components/settings/system/cleanup-selection-controls.tsx",
    "apps/web/components/settings/system/cleanup-storage-summary.tsx",
    "apps/web/components/settings/system/cleanup-test-fixtures.tsx",
    "apps/web/components/settings/system/cleanup-workspace-hooks.ts",
    "apps/web/components/settings/system/database-cleanup.test.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/components/settings/system/database-details.tsx",
    "apps/web/e2e/tests/system/database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts",
    "apps/web/hooks/domains/system/use-database-cleanup.ts",
    "apps/web/lib/types/database-cleanup.ts",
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
      "id": "analysis",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3"],
      "owner": "02-cleanup-flow",
      "setup": "Admin with mixed ages and uneven category sizes",
      "action": "Edit custom ages, analyze, change scope and deliver old result late, then reanalyze",
      "expected": "One current estimate, aligned counts, retained selections and no stale review",
      "check": "UI-01 and UI-03",
      "surfaces": ["desktop-analysis", "phone-analysis"]
    },
    {
      "id": "incomplete",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3"],
      "owner": "02-cleanup-flow",
      "setup": "Delayed, empty, partial and offline responses",
      "action": "Cancel a scan, reconnect and retry each state",
      "expected": "One next action, no partial approval, keyboard focus reaches retry",
      "check": "UI-01 and UI-03",
      "surfaces": ["desktop-incomplete", "phone-incomplete"]
    },
    {
      "id": "confirm",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"],
      "owner": "02-cleanup-flow",
      "setup": "Fresh estimate with unknown then sufficient space",
      "action": "Open review, dismiss, reopen and submit once, reload during backup",
      "expected": "Focus returns on dismiss; accepting a run moves focus to status, and its terminal receipt and safe action remain in view after reload; exactly one verified backup-and-shrink run removes only the old fixture detail",
      "check": "UI-02 and UI-03 plus independent cleanupStatus and readRetentionMessage",
      "surfaces": ["desktop-confirm", "phone-confirm"]
    },
    {
      "id": "failure",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"],
      "owner": "02-cleanup-flow",
      "setup": "Failed backup, untouched receipt and positive disk delta",
      "action": "Reload and use the visible Analyze again action",
      "expected": "One failure, nothing removed, no saved backup claim, no automatic run, and the receipt plus Analyze again action stay in view after reload",
      "check": "UI-02 and UI-03",
      "surfaces": ["desktop-failure", "phone-failure"]
    },
    {
      "id": "partial",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"],
      "owner": "02-cleanup-flow",
      "setup": "Partially committed cancellation then completed cleanup with failed shrink",
      "action": "Reload and inspect the visible receipt, then retry shrink on the shrink-failed run",
      "expected": "Committed counts remain visible, only shrink is requested, no duplicate cleanup run, and the partial or shrink-failed receipt stays in view after reload",
      "check": "UI-02 and UI-03 and request log",
      "surfaces": ["desktop-partial", "phone-partial"]
    },
    {
      "id": "dialogs",
      "ac": ["AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"],
      "owner": "02-cleanup-flow",
      "setup": "Admin with existing schedule then read-only member",
      "action": "Open details, custom ages and schedule, dismiss without saving, switch role",
      "expected": "Reachable actions, unchanged schedule and no member mutations",
      "check": "UI-01 and UI-03 plus schedule readback",
      "surfaces": ["desktop-dialogs", "phone-dialogs"]
    }
  ]
}
```

## Verification

Capture each state at 1280x800 and 390x844 on isolated fixtures. Check dark and light, long translations, zoom, focus return, scrolling and 44px touch targets. Record screenshots and independent readbacks. Use real success and controlled failure responses.

```bash
(cd apps/web && pnpm exec vitest run components/settings/system/{database-cleanup,database-cleanup-results,cleanup-review,cleanup-review-capacity}.test.tsx && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/system/database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-database-cleanup.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/system/cleanup-analysis-panel.tsx`
- `apps/web/components/settings/system/cleanup-custom-ages.tsx`
- `apps/web/components/settings/system/cleanup-dialog-shell.tsx`
- `apps/web/components/settings/system/cleanup-model.ts`
- `apps/web/components/settings/system/cleanup-review-capacity.test.tsx`
- `apps/web/components/settings/system/cleanup-review.test.tsx`
- `apps/web/components/settings/system/cleanup-review.tsx`
- `apps/web/components/settings/system/cleanup-run-panel.tsx`
- `apps/web/components/settings/system/cleanup-schedule.tsx`
- `apps/web/components/settings/system/cleanup-selection-controls.tsx`
- `apps/web/components/settings/system/cleanup-storage-summary.tsx`
- `apps/web/components/settings/system/cleanup-test-fixtures.tsx`
- `apps/web/components/settings/system/cleanup-workspace-hooks.ts`
- `apps/web/components/settings/system/database-cleanup.test.tsx`
- `apps/web/components/settings/system/database-cleanup-results.test.tsx`
- `apps/web/components/settings/system/database-cleanup.tsx`
- `apps/web/components/settings/system/database-details.tsx`
- `apps/web/hooks/domains/system/use-database-cleanup.ts`
- `apps/web/lib/types/database-cleanup.ts`
- `apps/web/src/locales/en/system.json`
- `apps/web/src/locales/fr/system.json`
- `apps/web/src/locales/ja/system.json`
- `apps/web/src/locales/ko/system.json`
- `apps/web/src/locales/pseudo/system.json`
- `apps/web/src/locales/pt-pt/system.json`
- `apps/web/src/locales/zh-cn/system.json`
- `apps/web/src/locales/zh-hk/system.json`
- `apps/web/src/locales/zh-tw/system.json`
- `apps/web/e2e/tests/system/database-cleanup.spec.ts`
- `apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts`
- `docs/public/operations.md`

## Dependencies

None.

## Risks

A late receipt could obscure fresh analysis or imply zero deletions after partial success. Test out-of-order responses and committed counts.

## Parallelism

Independent within wave 1.

## Inputs

[Cleanup requirements](../../specs/system-page/requirements/database-cleanup.md) and [design](../../specs/system-page/system-design/database-cleanup.md). Reuse the fixtures listed above.

## Results

Implemented the cleanup journey around the current estimate and one primary action. The latest terminal receipt is expanded on entry and after reload; it collapses only when a new analysis starts. A fresh analysis remains reviewable even when status retains an older run receipt. Failure and partial receipts show the impact and one safe next action, and a shrink retry never starts a duplicate cleanup. Backup failure states that nothing was removed and cannot imply a saved backup from a positive disk delta.

Desktop and phone checks cover the actual open review surface, fresh persisted result without a disclosure click, stale and incomplete analysis, failed backup after resetting the scenario mode, partial cancellation, shrink retry without a duplicate run, dialogs, member access, keyboard operation, touch targets, dark/light themes, pseudo-locale wrapping, and 125% zoom. Final production E2E bundle build passed; Chromium suites passed 6 desktop and 4 mobile tests. Focused Vitest passed 28 tests in 4 files. Typecheck, i18n, targeted oxlint, format checks, and `git diff --check` passed.

UI review passed separately for simplicity and visual quality on each of the six desktop and six phone scenario surfaces. Fresh screenshot paths and hashes are included in the per-surface review records and evidence file.

```json
[
  {
    "id": "analysis",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Component and desktop/mobile browser checks cover age and scope changes, late analysis invalidation, one current estimate, and disabled review for unusable analysis states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-analysis-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-analysis-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-analysis-light-1280x800.png": "e5a675618b27e1c980c5e77770c2245eff402f48fc7d7fae1f50dff774f40e4f",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-analysis-light-390x844.png": "a7babf980a2d48bfec54cceb9474c8b8c876af6d7512428bcaf8bf56ba8def45"
    },
    "verdict": "pass",
    "review": {
      "desktop-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-analysis-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current estimate, item count, and Review cleanup action occupy one clear card.",
        "visual_verdict": "pass",
        "visual": "The 1280x800 capture keeps the estimate and primary action legible at the selected scroll position."
      },
      "phone-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-analysis-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The estimate and Review cleanup action stay together, with schedule controls below.",
        "visual_verdict": "pass",
        "visual": "At 390x844, category values and the full-width primary action fit the phone layout."
      }
    }
  },
  {
    "id": "incomplete",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Progress cancellation, failed, consumed, offline, transport-error, partial, empty, and stale states have focused coverage. Chromium and mobile confirm no partial approval and clear next actions; keyboard focus returns to the period control.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-incomplete-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-incomplete-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-incomplete-light-1280x800.png": "de6a7238001193061747c8e8830c790118a2f016668b72c2c97311e8750c923e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-incomplete-light-390x844.png": "e0e159ca463cd7f1602eed36286ce8f6056cf9806e78a0cb6c4362a590b035c9"
    },
    "verdict": "pass",
    "review": {
      "desktop-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-incomplete-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stale analysis message supplies one next action and keeps review unavailable.",
        "visual_verdict": "pass",
        "visual": "The status and Analyze again action are readable in the desktop viewport."
      },
      "phone-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-incomplete-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stale state gives a single next action while keeping review unavailable.",
        "visual_verdict": "pass",
        "visual": "The phone status wraps cleanly and the period control remains reachable."
      }
    }
  },
  {
    "id": "confirm",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Capacity and consent gates pass. Desktop submits exactly one backup-and-shrink run, validates its request, reloads the receipt, and independently checks removed and protected fixture records. Phone confirmation persists the selected backup choice and checks the same records.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-confirm-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-confirm-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-confirm-light-1280x800.png": "2d5c0428544347d4ce185a45df291e9267d2135f23914f1827acfb583f51e2ba",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-confirm-light-390x844.png": "6f3974250a8aefd291fefb266af86bcdc41c6c3b8c0b866bf429424b921c846b"
    },
    "verdict": "pass",
    "review": {
      "desktop-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-confirm-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The persisted receipt groups backup, cleanup, shrink, and measured changes under one summary.",
        "visual_verdict": "pass",
        "visual": "Phase labels and byte values remain legible on the desktop surface."
      },
      "phone-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-confirm-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The completed receipt shows verified backup and committed cleanup details together.",
        "visual_verdict": "pass",
        "visual": "The receipt text wraps inside the 390px viewport and remains vertically scrollable."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Controlled backup failure shows one error, no detail removal, and no saved-backup claim from positive disk use. Light and dark desktop/phone, pseudo-locale, and 125% zoom captures are recorded.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-failure-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-failure-dark-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-dark-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-pseudo-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-pseudo-zoom125-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-failure-light-1280x800.png": "3aafc3ad82a447d751c4fea87df09fffc8741dc377a27b9c7c825da2e626643d",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-light-390x844.png": "6a6546eaf73468792bc23b1db38e2629b57372ca7b1d3b858ac38c781c166ab1",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-failure-dark-1280x800.png": "3570065c8602215420b4ad978c791880ff3c571ca7a6664a1c01908b7448120d",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-dark-390x844.png": "521468570964318d7bfe8bb1a956176b3ce0fb933572e233acdf2d3ce56e44ce",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-pseudo-390x844.png": "08f422f6197fa9917f58d60dd4588e7e534629f54952b195cd4648e2f964b208",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-pseudo-zoom125-390x844.png": "96dd0e74e0eff2dc470d08ec83bd61d5914068463dc54128c14a28abab100ad5"
    },
    "verdict": "pass",
    "review": {
      "desktop-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-failure-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed backup is secondary to the estimate and states that no details were removed.",
        "visual_verdict": "pass",
        "visual": "The single error and disk-use disclaimer remain legible in light and dark captures."
      },
      "phone-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-failure-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The collapsed receipt expands to one error, explicit outcome, and safe Analyze again action.",
        "visual_verdict": "pass",
        "visual": "Long pseudo text wraps at phone width, and the 125% zoom assertion reports no horizontal overflow."
      }
    }
  },
  {
    "id": "partial",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Partial cancellation retains its committed row count. The shrink-failed receipt retries only the shrink operation; the request log confirms zero duplicate cleanup runs on desktop and phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-partial-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-partial-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-partial-light-1280x800.png": "136af357353fe4703c849682f19c0930e4a0bc7dddacbe4eb54a1adf8068e91c",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-partial-light-390x844.png": "31b2fcb46e275ae963c25a68d43a9c5f66e85a110b0cdcf8373d13bfa30b0eeb"
    },
    "verdict": "pass",
    "review": {
      "desktop-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-partial-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "Committed rows stay visible after cancellation; the later receipt offers shrink retry only.",
        "visual_verdict": "pass",
        "visual": "The partial outcome and retry label are readable without duplicating cleanup actions."
      },
      "phone-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-partial-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The partial receipt preserves its committed count and keeps shrink retry separate.",
        "visual_verdict": "pass",
        "visual": "The count and retry control fit the phone width and remain touch operable."
      }
    }
  },
  {
    "id": "dialogs",
    "attempt": 1,
    "revision": "0b859feca5c1d1e73233fca028958d0e922bd9e5",
    "digest": "66600da6bcf1b1a828abbd3315845326b8451171c8d34df630de25328c9a1a56",
    "observed": "Details, custom ages, and schedule controls work on desktop and phone. Canceling age edits and dismissing enabled schedule edits leaves the values unchanged. Member access exposes no cleanup controls and sends no mutation requests.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-dialogs-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-dialogs-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/02-cleanup-flow.md": "0ad0ea5a00c3c333a1b3b2c9c13c520fb79ea26352acd18f43263d518063ffcf",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-dialogs-light-1280x800.png": "68017dee71b5076fcd6061dfcf5e6f3d4ff222bbabde35a37aadf9bbf6ca45a1",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-dialogs-light-390x844.png": "92b20953d4d6c3d9702e39b8b5511e8d19eda0da700ea5ccd6460c69a7708d93"
    },
    "verdict": "pass",
    "review": {
      "desktop-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/desktop-cleanup-dialogs-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom ages use one labeled form with Cancel and Apply in a fixed footer.",
        "visual_verdict": "pass",
        "visual": "The 1280x800 dialog shows its heading, fields, and actions without clipping."
      },
      "phone-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227/ui/phone-cleanup-dialogs-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "Custom ages use a scrollable drawer with the actions kept in its footer.",
        "visual_verdict": "pass",
        "visual": "At 390x844 the drawer header and footer remain visible around the scrolling fields."
      }
    }
  }
]
```
