---
id: "08-review"
specification_version: 1
title: "Review selected cleanup before running it"
status: done
wave: 3
depends_on: ["06-overview", "07-rules"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-003
acceptance_criteria:
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.1
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.2
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
---

# Review selected cleanup before running it

## Summary

Connect header and resource actions to one accessible review with scoped submission and result readback. Update public operations guidance and replace obsolete instant-run test expectations.

## In scope

Deliver UI-03 and the localized browser states below. Use shared desktop and phone state.

## Out of scope

Changes to backend ownership, machine configuration, default opt-ins or unrelated settings.

## Acceptance

- No run request or new history entry. Unknown replaces unreliable estimates and focus returns on dismissal.
- Each confirmation dispatches once with only go_cache. No other provider runs and unselected sentinels survive. Partial and failed jobs remain distinguishable.
- UI-01 through UI-03 agree with settings readback, scoped request, actual remaining files and persisted run outcome. Preserve the recovery path after a failed job.

## ASCII UI preview

See the [full layout sequence](plan.md#ascii-ui-preview). Apply this view to
the criteria listed above. Figures are illustrative. Preserve grouping and actions.

### UI-03 · Review cleanup

Open from the header or a resource. Replace immediate Run now with review.
Show only eligible or clearly disabled choices. The sample starts from Go.

```text
Desktop dialog
Review cleanup                                             [x]
[x] Go build cache                         Estimated 39 GB
    Remove older entries first.
[ ] Task workspaces                                 928 MB
    Move orphaned workspaces to quarantine for 7 days.
[ ] Temporary files                                  44 MB
    Quarantine inactive Kandev files.
(!) Cache deletion is permanent. Go can rebuild these files.
                                  [Cancel] [Clean selected]

Phone bottom drawer
Review cleanup                 [x]
[x] Go build cache      Est. 39 GB
    Remove older entries first.
[ ] Task workspaces         928 MB
    Quarantine for 7 days.
[ ] Temporary files          44 MB
    Quarantine inactive files.
(!) Cache deletion is permanent.
[Cancel]          [Clean selected]

Both layouts
No selection       [Cancel] [Clean selected disabled]
Unsaved settings   Save or reset to review cleanup.
Busy               [Cancel] [Run anyway] (only if permitted)
Pending            [Cleaning...]
Partial or failed  [View history] [Close]
```

Keep title and footer visible around one scrolling list. Use the existing
phone drawer and safe areas. Return focus to the invoker. An unknown
estimate reads Unknown. Omit misleading totals. Keep independent destructive
confirmations and show recovery status after dismissal.

[Desktop mockup](design/desktop-review.png) · [Phone mockup](design/phone-review.png)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6015.json",
    "apps/backend/internal/system/storage/operations.go",
    "apps/web/components/settings/system/storage-settings.test.tsx",
    "apps/web/components/settings/system/storage-settings.tsx",
    "apps/web/components/settings/system/storage/storage-actions.tsx",
    "apps/web/components/settings/system/storage/storage-adoption-field.tsx",
    "apps/web/components/settings/system/storage/storage-cleanup-review.tsx",
    "apps/web/components/settings/system/storage/storage-confirmation-dialogs.test.tsx",
    "apps/web/components/settings/system/storage/storage-confirmation-dialogs.tsx",
    "apps/web/components/settings/system/storage/storage-disk-capacity-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-disk-capacity-card.tsx",
    "apps/web/components/settings/system/storage/storage-docker-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-go-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-controller.ts",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-root.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-rules.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.tsx",
    "apps/web/components/settings/system/storage/storage-policy-disclosure.tsx",
    "apps/web/components/settings/system/storage/storage-policy-fields.tsx",
    "apps/web/components/settings/system/storage/storage-policy-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-presets.test.ts",
    "apps/web/components/settings/system/storage/storage-presets.ts",
    "apps/web/components/settings/system/storage/storage-quarantine-card.tsx",
    "apps/web/components/settings/system/storage/storage-review-options.ts",
    "apps/web/components/settings/system/storage/storage-run-history.tsx",
    "apps/web/components/settings/system/storage/storage-run-summary.ts",
    "apps/web/components/settings/system/storage/storage-setting-help.tsx",
    "apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx",
    "apps/web/components/settings/system/storage/use-storage-policy-draft.ts",
    "apps/web/components/settings/system/storage/use-storage-review.ts",
    "apps/web/e2e/helpers/storage-actions-layout.ts",
    "apps/web/e2e/helpers/storage-maintenance.ts",
    "apps/web/e2e/helpers/storage-office-availability.ts",
    "apps/web/e2e/tests/auth/mobile-system-data-storage-member-gating.spec.ts",
    "apps/web/e2e/tests/auth/system-data-storage-member-gating.spec.ts",
    "apps/web/e2e/tests/docker/storage-maintenance.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-actions-layout.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-database-footprint.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-maintenance.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-temporary-folders.spec.ts",
    "apps/web/e2e/tests/system/mobile-workspace-storage-discovery.spec.ts",
    "apps/web/e2e/tests/system/storage-actions-layout.spec.ts",
    "apps/web/e2e/tests/system/storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/system/storage-database-footprint.spec.ts",
    "apps/web/e2e/tests/system/storage-maintenance.spec.ts",
    "apps/web/e2e/tests/system/storage-temporary-folders.spec.ts",
    "apps/web/e2e/tests/system/workspace-storage-discovery.spec.ts",
    "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts",
    "apps/web/hooks/domains/system/use-storage-maintenance-terminal-refresh.test.tsx",
    "apps/web/hooks/domains/system/use-storage-maintenance.test.tsx",
    "apps/web/hooks/domains/system/use-storage-maintenance.ts",
    "apps/web/lib/api/domains/system-api.test.ts",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/lib/types/system-storage.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/projects.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pseudo/sidebar.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/projects.json",
    "apps/web/src/locales/zh-hk/sidebar.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/projects.json",
    "apps/web/src/locales/zh-tw/sidebar.json",
    "apps/web/src/locales/zh-tw/system.json",
    "apps/web/src/locales/zh-tw/task.json",
    "docs/plans/go-build-capacity/design/desktop-after.png",
    "docs/plans/go-build-capacity/design/desktop-expanded.png",
    "docs/plans/go-build-capacity/design/desktop-review.png",
    "docs/plans/go-build-capacity/design/phone-after.png",
    "docs/plans/go-build-capacity/design/phone-expanded.png",
    "docs/plans/go-build-capacity/design/phone-review.png",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "no-dispatch",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.1"
      ],
      "owner": "08-review",
      "setup": "Use a recording transport with dirty policy, empty selection, stale analysis and read-only access in turn",
      "action": "Open review, deselect all, attempt submit, cancel by keyboard or touch and revoke authority before confirming",
      "expected": "No run request or new history entry. Unknown replaces unreliable estimates and focus returns on dismissal",
      "check": "Run the Verification commands with scenario no-dispatch. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/cancel",
        "phone/cancel"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "scoped",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.2"
      ],
      "owner": "08-review",
      "setup": "Seed disposable Go and workspace candidates, a quarantine sentinel and a busy response",
      "action": "Start from Go, confirm twice rapidly, cancel force once and then explicitly authorize the same scope in a new attempt",
      "expected": "Each confirmation dispatches once with only go_cache. No other provider runs and unselected sentinels survive. Partial and failed jobs remain distinguishable",
      "check": "Run the Verification commands with scenario scoped. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/busy",
        "phone/busy"
      ],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "storage-journey",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-003.2"
      ],
      "owner": "08-review",
      "setup": "Seed isolated volumes, responsive policy, history and a disposable cache above its trigger",
      "action": "Analyze, save and reload a preset, expand Go, review and submit Go alone, then open the completed history row",
      "expected": "UI-01 through UI-03 agree with settings readback, scoped request, actual remaining files and persisted run outcome. Preserve the recovery path after a failed job",
      "check": "Run the Verification commands with scenario storage-journey. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/review",
        "phone/review"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from the root with a disposable backend. Install once per fresh checkout.
Use the scenario IDs as test titles in the paired browser specs. Run focused
tests before browser actions. Inspect screenshots at 1440 x 900 and 390 x 844,
light and dark, plus a long pseudo-locale. Exercise keyboard and touch, check
hit areas and horizontal overflow, and record separate simplicity and visual
quality verdicts for each required state. Keep proof private.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/settings/system/storage/storage-confirmation-dialogs.test.tsx components/settings/system/storage/storage-maintenance-settings.test.tsx hooks/domains/system/use-storage-maintenance.test.tsx lib/api/domains/system-api.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/system/storage-maintenance.spec.ts tests/system/storage-actions-layout.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome -- tests/system/mobile-storage-maintenance.spec.ts tests/system/mobile-storage-actions-layout.spec.ts)
```

## Files likely touched

- `apps/backend/internal/system/storage/operations.go`
- `apps/web/components/settings/system/storage-settings.tsx`
- `apps/web/components/settings/system/storage/storage-adoption-field.tsx`
- `apps/web/components/settings/system/storage/storage-cleanup-review.tsx`
- `apps/web/components/settings/system/storage/storage-confirmation-dialogs.test.tsx`
- `apps/web/components/settings/system/storage/storage-confirmation-dialogs.tsx`
- `apps/web/components/settings/system/storage/storage-disk-capacity-card.test.tsx`
- `apps/web/components/settings/system/storage/storage-disk-capacity-card.tsx`
- `apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx`
- `apps/web/components/settings/system/storage/storage-maintenance-settings.tsx`
- `apps/web/components/settings/system/storage/storage-overview-card.tsx`
- `apps/web/components/settings/system/storage/storage-policy-card-root.tsx`
- `apps/web/components/settings/system/storage/storage-policy-card.test.tsx`
- `apps/web/components/settings/system/storage/storage-policy-card.tsx`
- `apps/web/components/settings/system/storage/storage-policy-fields.tsx`
- `apps/web/components/settings/system/storage/storage-presets.test.ts`
- `apps/web/components/settings/system/storage/storage-presets.ts`
- `apps/web/components/settings/system/storage/storage-quarantine-card.tsx`
- `apps/web/components/settings/system/storage/storage-run-history.tsx`
- `apps/web/components/settings/system/storage/storage-run-summary.ts`
- `apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx`
- `apps/web/e2e/tests/system/mobile-storage-actions-layout.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-maintenance.spec.ts`
- `apps/web/e2e/tests/system/storage-actions-layout.spec.ts`
- `apps/web/e2e/tests/system/storage-maintenance.spec.ts`
- `apps/web/hooks/domains/system/use-storage-maintenance.test.tsx`
- `apps/web/hooks/domains/system/use-storage-maintenance.ts`
- `apps/web/lib/api/domains/system-api.test.ts`
- `apps/web/lib/api/domains/system-api.ts`
- `docs/public/operations.md`

Apply all system locale changes listed in scenario inputs.

## Dependencies

06-overview, 07-rules

## Risks

An empty array currently selects every provider. Before wiring a live action, prove no-dispatch and scoped using a recording transport. Never point destructive tests at a user installation.

## Parallelism

sequential

## Inputs

Use the linked design, the matching mockups and the repository settings
and localization guides. Preserve existing behavior outside this slice.

## Results

```json
[
  {
    "id": "no-dispatch",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "10db43e304c4737e120e14ec08357e524ac8b98fb7ee05c8d3a010d092b79854",
    "observed": "Focused and browser no-dispatch scenarios pass: dirty policy disables Review cleanup with a hint, Reset restores it, empty selection disables Clean selected and dispatch, keyboard/touch cancel hides overlay and returns focus, pending/revoked admin authority blocks confirmation, and a recording route observes zero run POSTs with no history entry.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-no-dispatch.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt": "8f94ebe14b18caf577a197e107fd1c4f4516850abb55e8691436702a2c194970",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-no-dispatch.png": "858dd2ad83d6727aaa3f251ea9e494c8b5e6729a73fe209a2ae9299f7935658f",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png": "bd78330dd4fb1eb892b71db3b2f1eaa7108ce502f4706f50124aa42e592629ff"
    },
    "verdict": "pass",
    "review": {
      "desktop/cancel": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-no-dispatch.png",
        "simplicity": "Review dialog keeps title and fixed footer around one scrolling checkbox list with clear disabled options and blocked reason.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows empty selection, disabled Clean selected, permanent-deletion notice and no layout overflow.",
        "visual_verdict": "pass"
      },
      "phone/cancel": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png",
        "simplicity": "Phone uses a bottom drawer with fixed title/footer, touch-sized checkboxes and reachable Cancel/Clean selected.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows empty selection message, disabled action and safe-area footer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "scoped",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "10db43e304c4737e120e14ec08357e524ac8b98fb7ee05c8d3a010d092b79854",
    "observed": "Focused and browser scoped scenarios pass: busy 409 preserves the immutable Go selection and shows active work while Cancel prevents force dispatch; a fresh review confirmation sends exactly {resources:[\"go_cache\"]} once, workspace option stays disabled, accepted job closes review, and partial/failed outcomes remain distinguishable with View history/Close recovery.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-busy.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-busy.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt": "8f94ebe14b18caf577a197e107fd1c4f4516850abb55e8691436702a2c194970",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-busy.png": "4402c64a3c4e1d51188545ce1ca4cd2649e626e1791364aeb02819c04da5ea4d",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-busy.png": "2a28f2cbbfd7e76797b29010cea863ab6a4049054900d2f22566406172fe7a29"
    },
    "verdict": "pass",
    "review": {
      "desktop/busy": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-review-busy.png",
        "simplicity": "Busy callout sits above the fixed footer, keeps the Go checkbox visibly selected and disabled, and offers force only where permitted.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows clear active-work list and Run anyway action without obscuring the review list.",
        "visual_verdict": "pass"
      },
      "phone/busy": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-review-busy.png",
        "simplicity": "Phone busy drawer preserves the selected disabled Go option and keeps destructive permanent notice and footer actions reachable.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows readable busy message, selected checkbox and safe-area actions with no overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "storage-journey",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "10db43e304c4737e120e14ec08357e524ac8b98fb7ee05c8d3a010d092b79854",
    "observed": "Attempt 1 desktop readback passed, but the phone portion used a mocked job and injected history row without isolated cache-file readback (unverified on phone in attempt 1); see attempt 2 for real desktop and phone isolated-cache readback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-journey-review.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-journey-review.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/08-verification.txt": "8f94ebe14b18caf577a197e107fd1c4f4516850abb55e8691436702a2c194970",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-journey-review.png": "2a90476362a1244965fab3df78d63a1240db989344990a44c9d7991665d9ec09",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-journey-review.png": "4b333350f5411496f7458e9de73995e5c1c636bcf60742e3028d282ce5c6013b"
    },
    "verdict": "pass",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-desktop/storage-maintenance--storage-journey-review.png",
        "simplicity": "Review dialog starts from Go only, shows Estimated reclaim target and permanent-deletion warning before scoped confirmation.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows readable estimate, disabled unavailable scopes and fixed Cancel/Clean selected footer without overflow.",
        "visual_verdict": "pass"
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/08-mobile/mobile-storage-maintenance--mobile-storage-journey-review.png",
        "simplicity": "Phone drawer displays scoped Go selection with touch-sized rows and fixed safe-area footer actions.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows selected Go estimate, permanent-deletion notice and reachable Cancel/Clean selected with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "no-dispatch",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "0342ff7e49fb0d2d288dac75f6a146e0a0f232aab219c8214e3ba8fc8e69b147",
    "resolution": "Review corrections verified: stable Clean selected accessible name, dirty review actions disabled, focus suppression on View history and focus recovery; captures refreshed after final UI commit.",
    "observed": "Focused, browser and auth-gating no-dispatch scenarios pass: dirty policy disables Review cleanup with a clear reason, Reset restores it, empty selection disables Clean selected without dispatch, keyboard/touch cancel hides overlay and returns focus, member controls stay inert, pending/revoked authority blocks confirmation, and no run POST occurs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/auth-gating.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-no-dispatch.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-no-dispatch.png": "3a0245d27412fb1a80076acd5e0c9276ca1d7d91d8f537a68a91382d6139f1e5",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png": "923e829cf583b0cddaedc77bece1c3fbd5e93fe72d131b592fc6730d6fb9bc84",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/auth-gating.log": "47e237b536c3e441b514934e4aac5dbe86078456124f01783e1161164577c979"
    },
    "verdict": "pass",
    "review": {
      "desktop/cancel": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-no-dispatch.png",
        "simplicity": "Review dialog explains unsaved settings and keeps desktop focus/cancel behavior clear while unavailable scopes remain visibly disabled.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows readable scoped options, disabled confirmation and no overflow.",
        "visual_verdict": "pass"
      },
      "phone/cancel": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-no-dispatch.png",
        "simplicity": "Phone bottom drawer keeps touch-sized Cancel and disabled Clean selected reachable above safe areas.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows empty-selection message, disabled action and safe-area footer without horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "scoped",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "0342ff7e49fb0d2d288dac75f6a146e0a0f232aab219c8214e3ba8fc8e69b147",
    "resolution": "Review corrections verified: acceptedSelection/invalidation split, skipped-provider partial outcome, force eligibility matches handler, job metadata excluded from provider summary, phone force/cancel/retry helper. Captures refreshed after final UI commit.",
    "observed": "Focused and browser scoped scenarios pass: busy 409 preserves the immutable selection and force requires a matching busy selection, accepted selection is tracked independently from invalidation, skipped selected providers remain open as partial using job result metadata while job-only run_id/state keys are ignored, fresh confirmation sends exactly selected resources once, and recovery actions stay available.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/docker-storage.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-busy.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-busy.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-busy.png": "28d14b730de990843785d0f1996b25ed6fcc4b1cf0b075a235daa79c1117f113",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-busy.png": "4c2ff84228b257a717e1ab410e2deeb04c8f70d04c03c8d7a400a473b0d4e9a5",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/docker-storage.log": "adeb899be8c72b1c2bceecef1cf7fdd57e38e5513f39f10d77f4b5418d929553"
    },
    "verdict": "pass",
    "review": {
      "desktop/busy": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-review-busy.png",
        "simplicity": "Busy callout sits above the fixed footer, keeps the Go checkbox visibly selected and disabled, and offers force only where permitted.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows clear active-work list and Run anyway action without obscuring the review list.",
        "visual_verdict": "pass"
      },
      "phone/busy": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-review-busy.png",
        "simplicity": "Phone busy drawer preserves the selected disabled Go option and keeps permanent notice and footer actions reachable.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows readable busy message, selected checkbox and safe-area actions with no overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "storage-journey",
    "attempt": 2,
    "revision": "d4a197793cd34baa4a5a77fdb5922d9ba49576de",
    "digest": "0342ff7e49fb0d2d288dac75f6a146e0a0f232aab219c8214e3ba8fc8e69b147",
    "resolution": "Review correction verified: phone journey now runs the real cleanup path with isolated cache readback instead of mocked job/history. Captures refreshed after final UI commit.",
    "observed": "Integrated journey passes on both desktop and phone against the real backend with isolated seeded Go cache readback: Balanced preset saves and reloads, analysis refreshes ownership, review preselected only Go, one scoped go_cache request removed the seeded artifact (16 GB reported), persisted history row and latest outcome strip agree, and phone history row expands to Removed: 16 GB. Docker container cleanup review also passes on the real container path.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/docker-storage.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-journey-review.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-journey-review.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-journey-review.png": "204e24092879610e47094294dfbf9d46b6118016412f9fdc4c22c884eca38210",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-journey-review.png": "45343869723dd319ff2d511e264f0ac0bd55dc9eb98a6bd30eb7a01d58dfc967",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/docker-storage.log": "adeb899be8c72b1c2bceecef1cf7fdd57e38e5513f39f10d77f4b5418d929553"
    },
    "verdict": "pass",
    "review": {
      "desktop/review": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-journey-review.png",
        "simplicity": "Review dialog starts from Go only, shows Estimated reclaim target and permanent-deletion warning before scoped confirmation.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows readable estimate, disabled unavailable scopes and fixed Cancel/Clean selected footer without overflow.",
        "visual_verdict": "pass"
      },
      "phone/review": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-journey-review.png",
        "simplicity": "Phone drawer displays scoped Go selection with touch-sized rows and fixed safe-area footer actions; real cleanup and history readback passed afterward.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows selected Go estimate, permanent-deletion notice and reachable Cancel/Clean selected with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
