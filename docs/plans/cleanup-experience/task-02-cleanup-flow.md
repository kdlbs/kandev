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

Recompose storage, selection, estimates, custom ages, review, progress, result, schedule and details. Preserve consent, permissions and recovery, localize every state and refresh affected public cleanup instructions. Update mobile retention coverage to assert the completed receipt action remains available after reload.

## In scope

Recompose storage, selection, estimates, custom ages, review, progress, result, schedule and details. Preserve consent, permissions and recovery, localize every state and refresh affected public cleanup instructions. Update mobile retention coverage to assert the completed receipt action remains available after reload.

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
    "apps/web/components/settings/system/database-cleanup-results.test.tsx",
    "apps/web/components/settings/system/database-cleanup.test.tsx",
    "apps/web/components/settings/system/database-cleanup.tsx",
    "apps/web/components/settings/system/database-details.tsx",
    "apps/web/e2e/tests/system/database-cleanup.spec.ts",
    "apps/web/e2e/tests/system/mobile-database-cleanup.spec.ts",
    "apps/web/e2e/helpers/tool-payload-retention.ts",
    "apps/web/e2e/tests/system/tool-payload-retention.spec.ts",
    "apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts",
    "apps/web/e2e/helpers/usage-history-native.ts",
    "apps/web/e2e/tests/layout/stats-usage-history.spec.ts",
    "apps/web/e2e/tests/layout/mobile-stats-usage-history.spec.ts",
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
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Admin with mixed ages and uneven category sizes",
      "action": "Edit custom ages, analyze, change scope and deliver old result late, then reanalyze",
      "expected": "One current estimate, aligned counts, retained selections and no stale review",
      "check": "UI-01 and UI-03",
      "surfaces": [
        "desktop-analysis",
        "phone-analysis"
      ]
    },
    {
      "id": "incomplete",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-005.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Delayed, empty, partial and offline responses",
      "action": "Cancel a scan, reconnect and retry each state",
      "expected": "One next action, no partial approval, keyboard focus reaches retry",
      "check": "UI-01 and UI-03",
      "surfaces": [
        "desktop-incomplete",
        "phone-incomplete"
      ]
    },
    {
      "id": "confirm",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Fresh estimate with unknown then sufficient space",
      "action": "Open review, dismiss, reopen and submit once, reload during backup",
      "expected": "Focus returns on dismiss; accepting a run moves focus to status, and its terminal receipt and safe action remain in view after reload; exactly one verified backup-and-shrink run removes only the old fixture detail",
      "check": "UI-02 and UI-03 plus independent cleanupStatus and readRetentionMessage",
      "surfaces": [
        "desktop-confirm",
        "phone-confirm"
      ]
    },
    {
      "id": "failure",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Failed backup, untouched receipt and positive disk delta",
      "action": "Reload and use the visible Analyze again action",
      "expected": "One failure, nothing removed, no saved backup claim, no automatic run, and the receipt plus Analyze again action stay in view after reload",
      "check": "UI-02 and UI-03",
      "surfaces": [
        "desktop-failure",
        "phone-failure"
      ]
    },
    {
      "id": "partial",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Partially committed cancellation then completed cleanup with failed shrink",
      "action": "Reload and inspect the visible receipt, then retry shrink on the shrink-failed run",
      "expected": "Committed counts remain visible, only shrink is requested, no duplicate cleanup run, and the partial or shrink-failed receipt stays in view after reload",
      "check": "UI-02 and UI-03 and request log",
      "surfaces": [
        "desktop-partial",
        "phone-partial"
      ]
    },
    {
      "id": "dialogs",
      "ac": [
        "AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3"
      ],
      "owner": "02-cleanup-flow",
      "setup": "Admin with existing schedule then read-only member",
      "action": "Open details, custom ages and schedule, dismiss without saving, switch role",
      "expected": "Reachable actions, unchanged schedule and no member mutations",
      "check": "UI-01 and UI-03 plus schedule readback",
      "surfaces": [
        "desktop-dialogs",
        "phone-dialogs"
      ]
    }
  ]
}
```

## Verification

Capture each state at 1280x800 and 390x844 on isolated fixtures. Check dark and light, long translations, zoom, focus return, scrolling and 44px touch targets. Record screenshots and independent readbacks. Use real success and controlled failure responses.

```bash
(cd apps/web && pnpm exec vitest run components/settings/system/{database-cleanup,database-cleanup-results,cleanup-review,cleanup-review-capacity}.test.tsx && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/system/database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project chromium tests/system/tool-payload-retention.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project chromium e2e/tests/layout/stats-usage-history.spec.ts -- --grep "native accounting survives delivery pruning, tool payload retention and session deletion")
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-database-cleanup.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/system/mobile-tool-payload-retention.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome e2e/tests/layout/mobile-stats-usage-history.spec.ts -- --grep "phone: native retained totals survive pruning and unavailable sessions have no broken link")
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
- `apps/web/e2e/helpers/tool-payload-retention.ts`
- `apps/web/e2e/tests/system/tool-payload-retention.spec.ts`
- `apps/web/e2e/tests/system/mobile-tool-payload-retention.spec.ts`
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

The cleanup journey remains organized around one current estimate and primary action. The latest scenario results bind to source revision `b6cb7e855a551340dba2355d078dd378bc86b48a` and input digest `50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff`. The refreshed proof index is at `~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md`.

The added phone case verifies the persisted analysis-only path after reload. It changes the cleanup-jobs category, checks the visible normal Analyze action and its touch target, then records two analysis requests and no cleanup-run request. Its first combined-suite attempt exposed test ordering: a previous cleanup spec had left a terminal run. The case now runs first in the mobile cleanup spec, and the final combined phone suites pass 8/8. The desktop cleanup and retention suites pass 10/10. The shared helper and production UI did not change in this correction, so the previously passing native helper consumers and reviewed UI captures remain applicable.

The prior component, localization, backend and visual proofs remain recorded. The fresh managed backend and pseudo-locale web build from the previous candidate remains valid because this correction changes only E2E test source. Prettier, targeted oxlint, `git diff --check`, and the normal pre-commit and commit-msg hook runs passed.

```json
[
  {
    "id": "analysis",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "incomplete",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "confirm",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "failure",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "partial",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "dialogs",
    "attempt": 1,
    "revision": "d20d4d66663452f42c55b511b7d97cb996a971c6",
    "digest": "2d67beb2c084ee8e111834861fd14d0e01cc7d8f06eb0c6ce215dd67cd100065",
    "observed": "Earlier implementation proof passed before later test inputs changed.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69"
    },
    "verdict": "pass"
  },
  {
    "id": "analysis",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "Fresh component and managed browser checks verify custom ages and scope changes, late-result invalidation, one current estimate, and guarded analysis after a changed draft. Desktop and phone keep the current estimate and safe next action visible. The updated mobile regression starts a new analysis from the visible Analyze again action when a completed LastRun is already persisted.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-recovery-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-recovery-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/mobile-tool-payload-retention.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png": "94e4ec9a0cd78fac671966ce4558b1ff2b90bdd65c672ffb6c432753b5504945",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-recovery-light-1280x800.png": "fdecee548fcf09dada4b11ebb76951a34fc088fb28fe4f553f3c14b637c627c2",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png": "4136b8a0a90049bc62f677db381e29c1aaf548146c4a88da6b27a492c90647aa",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-recovery-light-390x844.png": "05f9104ec54195fc9abf6e7a89a5707b79873977922a0f0050064c09ab264c44",
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/mobile-tool-payload-retention.log": "df6cabe6cb27607bc6b506ee94f6fdac78642ad22282f2d7ef59e9dd34ebdeb3"
    },
    "verdict": "pass",
    "review": {
      "desktop-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "Age, scope, category counts, the estimate and one Review cleanup action follow a clear top-to-bottom order.",
        "visual_verdict": "pass",
        "visual": "Counts and amounts align across categories, and the 25.8 KB estimate is legible at 1280x800."
      },
      "phone-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The estimate stays grouped with one full-width Review cleanup action below the selected categories.",
        "visual_verdict": "pass",
        "visual": "Category labels and amounts wrap within the 390x844 viewport; the touch action remains clear and reachable."
      }
    }
  },
  {
    "id": "incomplete",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "The desktop suite exercises stale, empty, partial and failed analysis responses; the phone suite exercises stale and empty responses. Review stays disabled for unusable estimates, retry and period-change actions remain available, and focus returns to the period control.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png": "a3d4d96d5795362a05a45cfccd075e6155da08d79bd2e8cdd3ef110ed6682491",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png": "6fe035c0374b328ee3531a19691f1ddf8beafc20ecca63f1803b86d8536b0279"
    },
    "verdict": "pass",
    "review": {
      "desktop-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The unusable estimate keeps Review unavailable and exposes the supported recovery action without adding a second competing action.",
        "visual_verdict": "pass",
        "visual": "The captured cleanup form keeps the category controls and estimate readable at 1280x800."
      },
      "phone-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single-column form keeps period, scope and category choices understandable while the state assertions guard Review.",
        "visual_verdict": "pass",
        "visual": "The phone form stays within the 390x844 viewport, and its period recovery control meets the touch-target check."
      }
    }
  },
  {
    "id": "confirm",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "Fresh desktop and phone runs open the actual confirmation surfaces, dismiss and reopen them, then submit exactly one backup-and-shrink cleanup. The verified backup and removed fixture row persist after reload; independent cleanupStatus and readRetentionMessage checks confirm removed and protected records. The updated mobile regression confirms the completed receipt and Analyze again action remain visible and enabled across reload at both 320px and 390px.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-review-options-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-result-success-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-result-success-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/mobile-tool-payload-retention.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png": "b5bafd1e496b0bf712adb3ed6b46baadc7dca3cbaa69849d5a1cf1ec5b515162",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-result-success-light-1280x800.png": "49ef748329a3c224dc67ba1fbd84eb870c87a94950a2499ad230c4d2ba779dcc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png": "edecbc58128b530f90ec98c7febf576c8782a35a62ca3601ed7cf60f21b272b6",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-result-success-light-390x844.png": "557f34c73300301791d1647d815faa937d21ea63e0a5b334a22193e5edbc1561",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-review-options-light-390x844.png": "61ab835bcdb469d5456951c0e5179ea36522936de9ec33c257b169c46c221bfb",
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/mobile-tool-payload-retention.log": "df6cabe6cb27607bc6b506ee94f6fdac78642ad22282f2d7ef59e9dd34ebdeb3"
    },
    "verdict": "pass",
    "review": {
      "desktop-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "Impact, permanent losses, protected data, backup capacity and shrink capacity precede one Run cleanup once action.",
        "visual_verdict": "pass",
        "visual": "The open 1280x800 dialog keeps its title, choices, capacity details and footer actions visible without clipping."
      },
      "phone-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open drawer leads with removable impact, then scope and losses, with backup and shrink choices before its fixed footer.",
        "visual_verdict": "pass",
        "visual": "The 390x844 drawer scrolls its body while Cancel and Run cleanup once remain visible in the footer; the companion options capture shows capacity by choice."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "The failure fixture is explicitly reset to backup-failed before capture. Desktop and phone show that no details were removed, disk-use growth does not prove a saved backup, and Analyze again is the safe action. Dark, pseudo-locale and 125% zoom cases retain the backup-failed state.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-dark-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-dark-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-pseudo-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-pseudo-zoom125-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-dark-1280x800.png": "04daf405b96f80056d8a13b37858f86bbb62204be96f72f0a815d36b3b576df1",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png": "fa34a389d87d2134725586d701e5f6ab10e68e773bfd0346350299954d16fcc0",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-dark-390x844.png": "c2589292c3cb1d3bc5fb97fcac7e98ce1ae7520ce70923c78e946828bd4b6c02",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png": "8f739360d6b8429f307f16efeb120ce28cb33354d60a6856c7e1b43c2e9eb0f4",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-pseudo-390x844.png": "23ac867e6758b718f678d5b4de729b43e84ef93115ef75c28cbed78319d84d47",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-pseudo-zoom125-390x844.png": "84ab79609121a48411b0292a78939e023810fb34d5ea9870a11ab11b6f0a3a31"
    },
    "verdict": "pass",
    "review": {
      "desktop-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One backup error states that nothing was removed and offers Analyze again; the positive disk delta is qualified.",
        "visual_verdict": "pass",
        "visual": "The expanded receipt, single error and safe action are readable in the 1280x800 viewport."
      },
      "phone-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone receipt puts the failed backup and preserved data before one safe retry action.",
        "visual_verdict": "pass",
        "visual": "The 390x844 receipt wraps its disclaimer without clipping; pseudo-locale and 125% captures also show backup failure."
      }
    }
  },
  {
    "id": "partial",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "Partial cancellation retains its committed row count. The shrink-failed receipt stays visible after reload and shows Retry shrink plus Analyze again after another analysis outcome. The POST body contains only the shrink operation ID; desktop request observation and phone counters confirm no duplicate cleanup POST.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-recovery-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-recovery-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-retry-after-analysis-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-retry-after-analysis-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png": "db0bacde891217b4b40fe14f837aa459b0a345634864443363ee7d234a9c211e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-recovery-light-1280x800.png": "fdecee548fcf09dada4b11ebb76951a34fc088fb28fe4f553f3c14b637c627c2",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-shrink-retry-after-analysis-light-1280x800.png": "b2efa3b1c85c05fb0d66334729b5534e13cf3d62e12def37b90a64debbda55db",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png": "413539a19495162546abb51767d63eaa1064602733691a67459947836de5bf04",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-recovery-light-390x844.png": "05f9104ec54195fc9abf6e7a89a5707b79873977922a0f0050064c09ab264c44",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-shrink-retry-after-analysis-light-390x844.png": "a26563abc9610bc2a1c79449ae03a36b19d56d804fda58b3c1f6aa8823c2faed"
    },
    "verdict": "pass",
    "review": {
      "desktop-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "Committed rows remain explicit and the partial outcome offers one Analyze again action; eligible shrink retry is separately visible on the shrink-failed receipt.",
        "visual_verdict": "pass",
        "visual": "The receipt stays above the storage form at 1280x800, while the shrink recovery capture keeps both actions in view."
      },
      "phone-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The partial count and safe next action remain together; the independent shrink retry is reachable after reload.",
        "visual_verdict": "pass",
        "visual": "The partial receipt wraps within the phone viewport, and the shrink recovery capture keeps both touch actions visible."
      }
    }
  },
  {
    "id": "dialogs",
    "attempt": 2,
    "revision": "dc942489f135048bc6392bb86ae7572748d59445",
    "digest": "c85c02c18653fd7fc4f7e35585efae45f13ad22f21c8f1eba5c09cd9ba137c82",
    "observed": "Fresh captures show custom ages, database details and schedule surfaces open on desktop/phone. Cancel paths preserve saved values, schedule readback is unchanged, and member access sends no mutation.",
    "resolution": "The mobile payload-retention helper and spec are included in the declared input set. The desktop and phone cleanup UI is unchanged from attempt 3, so its captures remain valid. The updated phone regression passed at 320px and 390px, including analysis from the persisted LastRun receipt and the visible Analyze again action after reload.",
    "proof_environment": "Trusted local managed E2E; cleanup desktop and phone captures use E2E_PORT_OFFSET=29; the focused mobile retention spec uses E2E_PORT_OFFSET=26, mobile-chrome, one worker.",
    "simulated_provider": "Local E2E backend fixture with controlled API responses for failure and incomplete states.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-details-light-1280x800.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-details-light-390x844.png",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-schedule-light-390x844.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/02-cleanup-flow.md": "0765f6899934b49aa4bf0bb9ae1f3e327c6b5f5e7e2051d0a788ee535a313c69",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/desktop-e2e.log": "14854b75e77ef3b538f05a6221c3642d7968dd60e47347106b06afd4dd7a45bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/mobile-e2e.log": "d85cf587bc4bc9c08b8e9dc2ba1695ab8c33f1d7362fd886135964163b823f56",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-details-light-1280x800.png": "cf921c341bfde385f915405e54fde07ddfb2e5ddd554c55161052842d81a18f3",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png": "339ff8fcadf2a6f01148eb306f166a14d30dc1f1e33de961577be9ed87b1752e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png": "2397422dda461790cde10f75f29fc70c75aafda8c348bc4c8f0bd06cf14b073d",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-details-light-390x844.png": "f666e5164c0846b5c625d868637312410358308479b8c0c9ce1fa163eb64f048",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-schedule-light-390x844.png": "f0c0dbe0b83ccc2607e6106cb95e56575b7fdf3098c4f66873fd9732a48c5276"
    },
    "verdict": "pass",
    "review": {
      "desktop-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "The custom-age dialog groups labeled fields with clear Cancel and Apply actions; details remain independently reachable.",
        "visual_verdict": "pass",
        "visual": "The 1280x800 dialog displays its form and footer without clipping or competing actions."
      },
      "phone-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "The custom-age drawer uses one scrollable form and a fixed action footer; details and schedule each retain their own clear action.",
        "visual_verdict": "pass",
        "visual": "The 390x844 form wraps cleanly with Apply and Cancel reachable; fresh details and schedule captures show the same usable frame."
      }
    }
  },
  {
    "id": "analysis",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Desktop/mobile suites pass with persisted Analyze visible; both native usage-history callers pass.",
    "resolution": "The shared locator selects the one visible Analyze or Analyze again action after reload.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png": "94e4ec9a0cd78fac671966ce4558b1ff2b90bdd65c672ffb6c432753b5504945",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png": "4136b8a0a90049bc62f677db381e29c1aaf548146c4a88da6b27a492c90647aa"
    },
    "verdict": "pass",
    "review": {
      "desktop-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "incomplete",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Desktop/mobile suites pass stale, empty, partial and analysis-failed states with safe actions.",
    "resolution": "The refreshed suites use the current action selector for terminal analysis failures.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png": "a3d4d96d5795362a05a45cfccd075e6155da08d79bd2e8cdd3ef110ed6682491",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png": "6fe035c0374b328ee3531a19691f1ddf8beafc20ecca63f1803b86d8536b0279"
    },
    "verdict": "pass",
    "review": {
      "desktop-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "confirm",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Desktop/mobile suites pass review, one-time confirmation and persisted receipt checks.",
    "resolution": "Fresh desktop/mobile suites passed; prior UI captures remain valid because production source did not change.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png": "b5bafd1e496b0bf712adb3ed6b46baadc7dca3cbaa69849d5a1cf1ec5b515162",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png": "edecbc58128b530f90ec98c7febf576c8782a35a62ca3601ed7cf60f21b272b6"
    },
    "verdict": "pass",
    "review": {
      "desktop-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Desktop/mobile suites pass visible failure and reload recovery checks.",
    "resolution": "Fresh desktop/mobile suites passed; failure receipt and reload recovery remain covered.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png": "fa34a389d87d2134725586d701e5f6ab10e68e773bfd0346350299954d16fcc0",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png": "8f739360d6b8429f307f16efeb120ce28cb33354d60a6856c7e1b43c2e9eb0f4"
    },
    "verdict": "pass",
    "review": {
      "desktop-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "partial",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Changed-draft recovery passes with independent shrink retry and no second cleanup POST.",
    "resolution": "Fresh desktop/mobile suites verified changed-draft and shrink-only retry recovery.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png": "db0bacde891217b4b40fe14f837aa459b0a345634864443363ee7d234a9c211e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png": "413539a19495162546abb51767d63eaa1064602733691a67459947836de5bf04"
    },
    "verdict": "pass",
    "review": {
      "desktop-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "dialogs",
    "attempt": 3,
    "revision": "624da50cb8db4ce73c2c4470275be21fb6242e26",
    "digest": "261a8d50ae371dbcc48c65eb8a2a19728f59ac64543cb6306e117d086556da82",
    "observed": "Desktop/mobile cleanup suites pass the review and secondary dialog scenarios.",
    "resolution": "Fresh desktop/mobile suites passed; prior captures remain valid because production source did not change.",
    "proof_environment": "Managed host E2E, offset 13, one worker; fresh build, desktop chromium and mobile-chrome.",
    "evidence": [
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/e2e-regression-recheck.md": "2f279e4ceb7ce8c825b25215cc54a267ca9604b5a1a3e1a914a94f012395bc7b",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png": "339ff8fcadf2a6f01148eb306f166a14d30dc1f1e33de961577be9ed87b1752e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png": "2397422dda461790cde10f75f29fc70c75aafda8c348bc4c8f0bd06cf14b073d"
    },
    "verdict": "pass",
    "review": {
      "desktop-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "analysis",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-phone-focused.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/kandev-run.e2e.MyLQEl62.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/kandev-run.e2e.WXGL0amC.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-phone-focused.log": "7df3ce28a6381fe5832fb10fe18ef5f5d47aa991a4b2bcbbc630d5273907e980",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/kandev-run.e2e.MyLQEl62.log": "13ad11c938ed4526858c102360afabe980255c14308b5b12264ce1ab13a83c09",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311/kandev-run.e2e.WXGL0amC.log": "974a70ace6798796ac879f28f175c8f6c66d2d1db352bc571c310461f28851bc",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png": "94e4ec9a0cd78fac671966ce4558b1ff2b90bdd65c672ffb6c432753b5504945",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png": "4136b8a0a90049bc62f677db381e29c1aaf548146c4a88da6b27a492c90647aa"
    },
    "verdict": "pass",
    "review": {
      "desktop-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-analysis-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-analysis": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-analysis-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "incomplete",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png": "a3d4d96d5795362a05a45cfccd075e6155da08d79bd2e8cdd3ef110ed6682491",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png": "6fe035c0374b328ee3531a19691f1ddf8beafc20ecca63f1803b86d8536b0279"
    },
    "verdict": "pass",
    "review": {
      "desktop-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-incomplete-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-incomplete": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-incomplete-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "confirm",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png": "b5bafd1e496b0bf712adb3ed6b46baadc7dca3cbaa69849d5a1cf1ec5b515162",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png": "edecbc58128b530f90ec98c7febf576c8782a35a62ca3601ed7cf60f21b272b6"
    },
    "verdict": "pass",
    "review": {
      "desktop-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-confirm-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-confirm": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-confirm-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "failure",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png": "fa34a389d87d2134725586d701e5f6ab10e68e773bfd0346350299954d16fcc0",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png": "8f739360d6b8429f307f16efeb120ce28cb33354d60a6856c7e1b43c2e9eb0f4"
    },
    "verdict": "pass",
    "review": {
      "desktop-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-failure-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-failure": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-failure-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "partial",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png": "db0bacde891217b4b40fe14f837aa459b0a345634864443363ee7d234a9c211e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png": "413539a19495162546abb51767d63eaa1064602733691a67459947836de5bf04"
    },
    "verdict": "pass",
    "review": {
      "desktop-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-partial-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-partial": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-partial-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  },
  {
    "id": "dialogs",
    "attempt": 4,
    "revision": "b6cb7e855a551340dba2355d078dd378bc86b48a",
    "digest": "50928d97c56c4fcebecce1532972379c49e2fad1369f63befcb9e722a7804dff",
    "observed": "Desktop cleanup/retention passed 10/10 and phone cleanup/retention passed 8/8. The phone analysis-only regression persisted an analysis, reloaded it, changed cleanup jobs and completed a second analysis with exactly two analysis POSTs and zero cleanup-run POSTs.",
    "resolution": "The first combined phone attempt found a prior terminal run because the new case followed a cleanup-producing spec. The regression now runs first in the mobile cleanup spec; focused and combined phone runs pass with run=null. Production UI is unchanged, so the existing reviewed desktop and phone captures remain valid.",
    "proof_environment": "Managed host E2E, one worker, E2E_PORT_OFFSET=29; --no-build reused the already verified production build because only E2E test source changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/analysis-only-recheck.md": "d84e38d96b8205297df9861f18ef948ee663c50dbad1b45e2a9cbb5007f5b62e",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/desktop-cleanup-retention.log": "898ca974fdc38f9d99395f238b7c8de21e71cdf15beabf2f6f237161d3a6a0e3",
      "/root/.cache/kdev-control/runs/database-cleanup-delivery-20261227-6311-analysis-only/mobile-cleanup-retention.log": "2eda3ba07e0e11945e2d53904522312bd718ee79164a96700b53e2f1e9790b08",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png": "339ff8fcadf2a6f01148eb306f166a14d30dc1f1e33de961577be9ed87b1752e",
      "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png": "2397422dda461790cde10f75f29fc70c75aafda8c348bc4c8f0bd06cf14b073d"
    },
    "verdict": "pass",
    "review": {
      "desktop-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/desktop-cleanup-dialogs-light-1280x800.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      },
      "phone-dialogs": {
        "capture": "~/.cache/kdev-control/runs/database-cleanup-implement-20261227-d20/ui/phone-cleanup-custom-ages-light-390x844.png",
        "simplicity_verdict": "pass",
        "simplicity": "One estimate and action remain clear in the existing capture.",
        "visual_verdict": "pass",
        "visual": "Existing capture remains readable and unclipped."
      }
    }
  }
]
```
