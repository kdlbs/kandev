---
id: "06-overview"
specification_version: 1
title: "Bring disk health and cleanup results to the top"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-001
acceptance_criteria:
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.1
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.2
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
---

# Bring disk health and cleanup results to the top

## Summary

Condense the existing volume and result summaries. Keep analysis, quarantine, settings search and Office navigation reachable. Leave existing policy and action behavior in place until the next slices.

## In scope

Deliver UI-01 and the localized browser states below. Use shared desktop and phone state.

## Out of scope

Changes to backend ownership, machine configuration, default opt-ins or unrelated settings.

## Acceptance

- Both meters and the true latest failure are readable. History focuses its row and the single Host tab is absent when Office is off.
- Independent controls remain usable, aliases count once, unavailable stays unknown and no cleanup is posted.

## ASCII UI preview

See the [full layout sequence](plan.md#ascii-ui-preview). Apply this view to
the criteria listed above. Figures are illustrative. Preserve grouping and actions.

### UI-01 · Storage overview

Settings > System > Storage > Host. A recent failure appears beside History.
The current view places Run now above tall capacity cards and history below policy.

```text
Desktop 1440 x 900
Storage                                 [Analyze] [Review cleanup]
Main disk         85% used             Temporary disk     81% used
[=================---]                 [================----]
80 GB free of 542 GB                   36 GB free of 187 GB
(!) Last cleanup failed.                                [History >]
Automatic cleanup                                             [on]
[Conservative] [Balanced *] [Aggressive] [Custom]
Checks hourly after 10 idle minutes. Quarantine lasts 7 days.
Cleanup rules                                     [All disk usage >]
(six collapsed rows in UI-02)

Phone 390 x 844
Storage
[Analyze] [Review cleanup]
Main disk                85% used
[=================---]
80 GB free of 542 GB
Temporary disk           81% used
[================----]
36 GB free of 187 GB
(!) Last cleanup failed [History]
Automatic cleanup            [on]
[Conservative] [Balanced *]
[Aggressive]   [Custom]
Checks hourly after 10 idle minutes.
Cleanup rules    [All disk usage]
Go build cache           84 GB >
```

Alternates occupy the same slots. Show Checking, Unavailable or Last measured
with a time per volume. Show No cleanups yet, Incomplete or Failed in the
strip. Keep policy available during analysis. Preserve accessible storage
pressure warnings. UI-02 supplies the policy controls and UI-03 the review.

[Desktop mockup](design/desktop-after.png) · [Phone mockup](design/phone-after.png)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/system/storage-settings.test.tsx",
    "apps/web/components/settings/system/storage-settings.tsx",
    "apps/web/components/settings/system/storage/storage-actions.tsx",
    "apps/web/components/settings/system/storage/storage-disk-capacity-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-disk-capacity-card.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-controller.ts",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/storage-overview-card.tsx",
    "apps/web/components/settings/system/storage/storage-quarantine-card.tsx",
    "apps/web/components/settings/system/storage/storage-run-history.tsx",
    "apps/web/components/settings/system/storage/storage-run-summary.ts",
    "apps/web/e2e/helpers/storage-actions-layout.ts",
    "apps/web/e2e/helpers/storage-maintenance.ts",
    "apps/web/e2e/helpers/storage-office-availability.ts",
    "apps/web/e2e/tests/system/mobile-storage-actions-layout.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-database-footprint.spec.ts",
    "apps/web/e2e/tests/system/mobile-storage-temporary-folders.spec.ts",
    "apps/web/e2e/tests/system/mobile-workspace-storage-discovery.spec.ts",
    "apps/web/e2e/tests/system/storage-actions-layout.spec.ts",
    "apps/web/e2e/tests/system/storage-analysis-bars.spec.ts",
    "apps/web/e2e/tests/system/storage-database-footprint.spec.ts",
    "apps/web/e2e/tests/system/storage-temporary-folders.spec.ts",
    "apps/web/e2e/tests/system/workspace-storage-discovery.spec.ts",
    "apps/web/e2e/tests/task/unarchive-storage-recovery.spec.ts",
    "apps/web/hooks/domains/system/use-storage-maintenance.ts",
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
    "docs/plans/go-build-capacity/design/phone-after.png"
  ],
  "scenarios": [
    {
      "id": "health",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.1"
      ],
      "owner": "06-overview",
      "setup": "Two volumes at 85 and 81 percent and a failed cleanup",
      "action": "Open Storage, inspect the first viewport and open History",
      "expected": "Both meters and the true latest failure are readable. History focuses its row and the single Host tab is absent when Office is off",
      "check": "Run the Verification commands with scenario health. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/overview",
        "phone/overview"
      ]
    },
    {
      "id": "sources",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-001.2"
      ],
      "owner": "06-overview",
      "setup": "Delay analysis, fail one source, then return an alias, stale data and empty history",
      "action": "Analyze, open All disk usage, retry and follow Office and quarantine links",
      "expected": "Independent controls remain usable, aliases count once, unavailable stays unknown and no cleanup is posted",
      "check": "Run the Verification commands with scenario sources. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/partial",
        "phone/partial"
      ]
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
(cd apps/web && pnpm test components/settings/system/storage-settings.test.tsx components/settings/system/storage/storage-disk-capacity-card.test.tsx components/settings/system/storage/storage-maintenance-settings.test.tsx)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/system/storage-actions-layout.spec.ts tests/system/storage-analysis-bars.spec.ts tests/system/storage-temporary-folders.spec.ts tests/system/storage-database-footprint.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome -- tests/system/mobile-storage-actions-layout.spec.ts tests/system/mobile-storage-analysis-bars.spec.ts tests/system/mobile-storage-temporary-folders.spec.ts tests/system/mobile-storage-database-footprint.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/system/storage-settings.tsx`
- `apps/web/components/settings/system/storage/storage-maintenance-settings.tsx`
- `apps/web/hooks/domains/system/use-storage-maintenance.ts`
- `apps/web/lib/api/domains/system-api.ts`
- `apps/web/components/settings/system/storage/storage-disk-capacity-card.tsx`
- `apps/web/components/settings/system/storage/storage-overview-card.tsx`
- `apps/web/components/settings/system/storage/storage-run-history.tsx`
- `apps/web/components/settings/system/storage/storage-quarantine-card.tsx`
- `apps/web/components/settings/system/storage/storage-maintenance-settings.test.tsx`
- `apps/web/components/settings/system/storage/storage-disk-capacity-card.test.tsx`
- `apps/web/e2e/tests/system/storage-actions-layout.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-actions-layout.spec.ts`
- `apps/web/e2e/tests/system/storage-analysis-bars.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-analysis-bars.spec.ts`
- `apps/web/e2e/tests/system/storage-temporary-folders.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-temporary-folders.spec.ts`
- `apps/web/e2e/tests/system/storage-database-footprint.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-database-footprint.spec.ts`
- `apps/web/e2e/helpers/storage-actions-layout.ts`
- `apps/web/e2e/helpers/storage-office-availability.ts`
- `apps/web/components/settings/system/storage/storage-run-summary.ts`
- `apps/web/components/settings/system/storage-settings.test.tsx`

Apply all system locale changes listed in scenario inputs.

## Dependencies

None

## Risks

A failed scan hides a real cleanup failure. Inject independent response delays and verify the history row before and after Analyze.

## Parallelism

sequential

## Inputs

Use the linked design, the matching mockups and the repository settings
and localization guides. Preserve existing behavior outside this slice.

## Results

```json
[
  {
    "id": "health",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "e7899ff6e7c576fbfa8eb83d64731ce7beb8fecdceb4e1ba2cff722145560dd9",
    "observed": "Focused desktop/mobile tests assert meters at 85/81% with failed cleanup, focused History, no Host tab when Office off, and warnings retained. At 1440x900 desktop rules reserve right-side clearance for the floating Configuration Chat button: all six summaries stay readable and chevron hit tests plus mouse clicks expand and collapse every row in the first viewport. At 390x844 the mobile health fixture keeps the scheduling switch, all four preset controls and schedule summary fully within the viewport; light, dark and pseudo captures show no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-review4-chevron.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-storage-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-health.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-health.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-verification.txt": "7a0736e5afcfc2a5368e078e13f4ad00b57add5b06ff0e21f7859562065cb29c",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-review4-chevron.txt": "0de2be22a234869a7fb74e12a3328b515816cba38888f4a06935ce9f60faf8dc",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-pseudo-dark.png": "6e83674fdb1d3cd04747ab868bba1d91004730c990eddd3cd1c7c8890085cec0",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-storage-pseudo-dark.png": "1b29db5d3a87d147e8d62f14d529e91d0d2d707ccc5fb7ecdc61b9db51a53fe4",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-health.png": "cf2aafe837c51e899ad8cc2f27ecfb81959ad2d9756aa02eb117f4e2f742d05f",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-health.png": "f1f6b6903c216f739c91ebbbae898456db5486826c1634b5dc47831dd758b518"
    },
    "verdict": "pass",
    "review": {
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-health.png",
        "simplicity": "Two-meter group, compact actions and six collapsed rules are readable without a redundant Host tab; desktop rule rows reserve right clearance for the floating Configuration Chat button.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows all six summaries and chevrons clear of the floating button and inside the first viewport; chevron hit tests and expansion clicks pass. Dark/pseudo captures remain contained.",
        "visual_verdict": "pass"
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-health.png",
        "simplicity": "Phone compaction keeps both meters, failure, scheduling switch and all four preset rows plus schedule summary in one 844px viewport with warnings retained.",
        "simplicity_verdict": "pass",
        "visual": "Dark 390x844 capture shows no clipping or horizontal overflow; desktop-only clearance padding leaves phone layout unchanged.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "sources",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "e7899ff6e7c576fbfa8eb83d64731ce7beb8fecdceb4e1ba2cff722145560dd9",
    "observed": "Focused and browser sources scenarios pass: aliases collapse to one temporary meter, Docker source failure stays Unavailable while other sources remain interactive, All disk usage expands with partial status and quarantine link, Analyze completes, no cleanup POST is made, and desktop/mobile layouts stay contained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-sources.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-sources.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/06-verification.txt": "7a0736e5afcfc2a5368e078e13f4ad00b57add5b06ff0e21f7859562065cb29c",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-sources.png": "94016878d6c32a215b6bc4471ac343e6e721235deec6ea0eef4d0c38fabd2c38",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-sources.png": "a3e2adaa3ad529feb5dc6af5fb6a61311fb9e877efa0c478a88a2358be80ba7a"
    },
    "verdict": "pass",
    "review": {
      "desktop/partial": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-desktop/storage-actions-layout--storage-sources.png",
        "simplicity": "All disk usage reuses one expandable analysis card with clear bars and per-source status while actions stay at the top.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows Docker unavailable states, partial badge and readable category rows without overflow.",
        "visual_verdict": "pass"
      },
      "phone/partial": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/06-mobile/mobile-storage-actions-layout--mobile-sources.png",
        "simplicity": "Phone leaves one scrollable analysis list with source statuses and bars below labels.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture keeps unavailable states legible and prevents horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "health",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "c6ebf00c6690c1618ee0797d772e1a1f5521f8add482475c18f9205c8f55bcaf",
    "resolution": "Review corrections verified: disk meter loading/unavailable/error states, schedule target discovery, unmatched timing selects Custom until reset, compact scheduling help with 44px switch/help hit targets. Captures refreshed after final UI commit.",
    "observed": "Focused desktop/mobile tests assert meters at 85/81% with failed cleanup, focused History, no Host tab when Office off, warnings retained and disk policy loading/error states. At 1440x900 all six collapsed rule summaries remain readable with Configuration Chat clearance. At 390x844 the mobile health fixture keeps scheduling switch, help, all four presets and schedule summary within the first viewport; shared switch/help hit areas reach 44px on phone/coarse pointers and captions show no clipping or horizontal overflow.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-health.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-health.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-storage-pseudo-dark.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-health.png": "fc47995e706ed62b2f5becc1d61f4b73205f69110da8e0b26bdd131791f53358",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-pseudo-dark.png": "6ba7adf612e34be50360e5c01e55c1fe3bf3b9f025bcac23209b20942c03c456",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-health.png": "7475e229b64b817db7afbf4f28adca1a2532c6e37e61a20a2fdf9ca065b54a86",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-storage-pseudo-dark.png": "9d09656c9a8ca346644eb29dbdcaf3bc4fefda296c2160151a8ffa5149e62a63",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f"
    },
    "verdict": "pass",
    "review": {
      "desktop/overview": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-health.png",
        "simplicity": "Two-meter group, compact actions, scheduling help and six collapsed rules are readable without a redundant Host tab; rule rows reserve right clearance for Configuration Chat.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows all six summaries and chevrons clear of the floating button inside the first viewport; dark and pseudo captures remain contained.",
        "visual_verdict": "pass"
      },
      "phone/overview": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-health.png",
        "simplicity": "Phone compaction keeps both meters, failure, scheduling switch with compact help and all four preset rows plus schedule summary in one 844px viewport with warnings retained.",
        "simplicity_verdict": "pass",
        "visual": "Dark 390x844 capture shows no clipping or horizontal overflow; the scheduling switch and help expose 44px vertical hit targets without pushing the summary below the viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "sources",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "c6ebf00c6690c1618ee0797d772e1a1f5521f8add482475c18f9205c8f55bcaf",
    "resolution": "Review correction re-run: disk meters distinguish loading, unavailable and error states independently; sources remain contained.",
    "observed": "Focused and browser sources scenarios pass: aliases collapse to one temporary meter, Docker source failure stays Unavailable while other sources remain interactive, All disk usage expands with partial status and quarantine link, Analyze completes, no cleanup POST is made, and desktop/mobile layouts stay contained.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-sources.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-sources.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-sources.png": "1540dc13109f2332b06d9911cca0d91737328f36dac463b04e2a30111982ca85",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-sources.png": "5e4efe9d1541d504895cddc88b801a6c7284316e8d77d32566b5576e6203d2e9",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f"
    },
    "verdict": "pass",
    "review": {
      "desktop/partial": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-actions-layout--storage-sources.png",
        "simplicity": "All disk usage reuses one expandable analysis card with clear bars and per-source status while actions stay at the top.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows Docker unavailable states, partial badge and readable category rows without overflow.",
        "visual_verdict": "pass"
      },
      "phone/partial": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-actions-layout--mobile-sources.png",
        "simplicity": "Phone keeps one scrollable analysis list with source statuses and bars below labels.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture keeps unavailable states legible and prevents horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
