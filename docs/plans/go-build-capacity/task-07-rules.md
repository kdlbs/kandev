---
id: "07-rules"
specification_version: 1
title: "Simplify automatic cleanup and resource settings"
status: done
wave: 2
depends_on: ["06-overview"]
finishes_after: ["02-retain"]
plan: "plan.md"
requirements:
  - REQ-SYSTEM-PAGE-STORAGE-CONTROLS-002
acceptance_criteria:
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.1
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.2
  - AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.3
system_design:
  - ../../specs/system-page/system-design/storage-controls.md
---

# Simplify automatic cleanup and resource settings

## Summary

Build the preset editor and six localized disclosures. Preserve confirmation gates, custom values and error recovery. Use the shared draft and save bar.

## In scope

Deliver UI-02 and the localized browser states below. Use shared desktop and phone state.

## Out of scope

Changes to backend ownership, machine configuration, default opt-ins or unrelated settings.

## Acceptance

- Only four timing fields change, saved values match a separate settings GET, and no new permission or job appears.
- Usage, trigger and 45 GB goal differ, risks stay visible, adopted path survives and each existing setting remains reachable.
- The invalid row opens with focus and an error. The draft survives, correction saves and the phone keyboard leaves the action reachable.

## ASCII UI preview

See the [full layout sequence](plan.md#ascii-ui-preview). Apply this view to
the criteria listed above. Figures are illustrative. Preserve grouping and actions.

### UI-02 · Rules and expanded Go cache

From Automatic cleanup choose a preset or expand a rule. The current view
exposes all timing inputs, paths and dependency names together.

```text
Desktop
Automatic cleanup                                             [on]
[Conservative] [Balanced *] [Aggressive] [Custom]
Checks hourly after 10 idle minutes. Quarantine lasts 7 days.
Cleanup rules                                    [All disk usage >]
Go build cache                        Clean above 60 GB    84 GB v
  Manage Go cache                                            [on]
  Start cleanup above                                    [60 GB v]
  Remove older entries first. Stop at 45 GB when possible.
  Clean during active builds                                [off]
  Active builds may fail. Cache deletion is permanent.
  [Advanced options v]                            [Review cleanup]
Task workspaces                           After 3 days     2.4 GB >
Docker                                 Build cache only   2.52 GB >
Workspace dependencies              Archived workspaces           >
Temporary files                                     Off     64 MB >
Quarantine                              Keep for 7 days   0.28 GB >

Phone
Automatic cleanup             [on]
[Conservative] [Balanced *]
[Aggressive]   [Custom]
Go build cache             84 GB v
Clean above 60 GB
  Manage Go cache             [on]
  Start cleanup above    [60 GB v]
  Target 45 GB when possible.
  Clean during active builds [off]
  Active builds may fail.
  Cache deletion is permanent.
  [Advanced]      [Review cleanup]
Task workspaces           2.4 GB >
After 3 days
(other rows continue vertically)

Custom or dirty, both layouts
Check every [1 hour]   Require idle [10 min]
Unsaved changes             [Reset] [Save]
Invalid interval: Choose 1 to 168 hours.
```

Use the shared settings save bar. Reveal invalid rows and retain edits.
Disabled rules keep their values. Advanced holds the path and adoption flow.
Phone stacks custom inputs and places each summary under its label.

[Desktop mockup](design/desktop-expanded.png) · [Phone mockup](design/phone-expanded.png)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/system/storage-settings.tsx",
    "apps/web/components/settings/system/storage/storage-adoption-field.tsx",
    "apps/web/components/settings/system/storage/storage-docker-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-go-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-maintenance-settings.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-root.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card-rules.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.test.tsx",
    "apps/web/components/settings/system/storage/storage-policy-card.tsx",
    "apps/web/components/settings/system/storage/storage-policy-disclosure.tsx",
    "apps/web/components/settings/system/storage/storage-policy-fields.tsx",
    "apps/web/components/settings/system/storage/storage-policy-rule-details.tsx",
    "apps/web/components/settings/system/storage/storage-presets.test.ts",
    "apps/web/components/settings/system/storage/storage-presets.ts",
    "apps/web/components/settings/system/storage/storage-setting-help.tsx",
    "apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx",
    "apps/web/components/settings/system/storage/use-storage-policy-draft.ts",
    "apps/web/e2e/helpers/storage-maintenance.ts",
    "apps/web/e2e/tests/system/mobile-storage-maintenance.spec.ts",
    "apps/web/e2e/tests/system/storage-maintenance.spec.ts",
    "apps/web/hooks/domains/system/use-storage-maintenance.ts",
    "apps/web/lib/api/domains/system-api.ts",
    "apps/web/lib/types/system-storage.ts",
    "apps/web/lib/types/system.ts",
    "apps/web/src/locales/en/system.json",
    "apps/web/src/locales/fr/system.json",
    "apps/web/src/locales/ja/system.json",
    "apps/web/src/locales/ko/system.json",
    "apps/web/src/locales/pseudo/system.json",
    "apps/web/src/locales/pt-pt/system.json",
    "apps/web/src/locales/zh-cn/system.json",
    "apps/web/src/locales/zh-hk/system.json",
    "apps/web/src/locales/zh-tw/system.json",
    "docs/plans/go-build-capacity/design/desktop-expanded.png",
    "docs/plans/go-build-capacity/design/phone-expanded.png"
  ],
  "scenarios": [
    {
      "id": "preset",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.1"
      ],
      "owner": "07-rules",
      "setup": "Start with a custom saved interval and every sensitive permission off",
      "action": "Choose each preset, reset once, save Balanced and reload from a fresh page",
      "expected": "Only four timing fields change, saved values match a separate settings GET, and no new permission or job appears",
      "check": "Run the Verification commands with scenario preset. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/preset",
        "phone/preset"
      ]
    },
    {
      "id": "rule",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.2"
      ],
      "owner": "07-rules",
      "setup": "Use a 60 GB trigger, protected bytes and saved external cache consent",
      "action": "Open the Go deep link, toggle advanced options and inspect all six rows",
      "expected": "Usage, trigger and 45 GB goal differ, risks stay visible, adopted path survives and each existing setting remains reachable",
      "check": "Run the Verification commands with scenario rule. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/expanded",
        "phone/expanded"
      ]
    },
    {
      "id": "invalid",
      "ac": [
        "AC-SYSTEM-PAGE-STORAGE-CONTROLS-002.3"
      ],
      "owner": "07-rules",
      "setup": "Use a long translated label and an edited Custom schedule",
      "action": "Enter zero, collapse and try Save, then correct with keyboard and touch",
      "expected": "The invalid row opens with focus and an error. The draft survives, correction saves and the phone keyboard leaves the action reachable",
      "check": "Run the Verification commands with scenario invalid. Inspect the rendered state and independent readback described above.",
      "surfaces": [
        "desktop/invalid",
        "phone/invalid"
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
(cd apps/web && pnpm test components/settings/system/storage/storage-policy-card.test.tsx components/settings/system/storage/storage-presets.test.ts)
(cd apps/web && pnpm run i18n:zh-hant && pnpm run i18n:pseudo && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --host --project chromium -- tests/system/storage-maintenance.spec.ts)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome -- tests/system/mobile-storage-maintenance.spec.ts)
```

## Files likely touched

- `apps/web/components/settings/system/storage-settings.tsx`
- `apps/web/components/settings/system/storage/storage-maintenance-settings.tsx`
- `apps/web/hooks/domains/system/use-storage-maintenance.ts`
- `apps/web/lib/api/domains/system-api.ts`
- `apps/web/components/settings/system/storage/storage-policy-card-root.tsx`
- `apps/web/components/settings/system/storage/storage-policy-card.tsx`
- `apps/web/components/settings/system/storage/storage-policy-fields.tsx`
- `apps/web/components/settings/system/storage/storage-adoption-field.tsx`
- `apps/web/components/settings/system/storage/storage-workspace-dependency-settings.tsx`
- `apps/web/components/settings/system/storage/storage-policy-card.test.tsx`
- `apps/web/e2e/tests/system/storage-maintenance.spec.ts`
- `apps/web/e2e/tests/system/mobile-storage-maintenance.spec.ts`
- `apps/web/components/settings/system/storage/storage-presets.ts`
- `apps/web/components/settings/system/storage/storage-presets.test.ts`

Apply all system locale changes listed in scenario inputs.

## Dependencies

Start after 06-overview. Finish after 02-retain and verify its actual 75 percent goal before exposing the target.

## Risks

A timing shortcut can enable destructive permissions. Compare the full saved settings before and after and prove all unrelated fields are identical.

## Parallelism

sequential

## Inputs

Use the linked design, the matching mockups and the repository settings
and localization guides. Preserve existing behavior outside this slice.

## Results

```json
[
  {
    "id": "preset",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "92a8cd6291e6d450cebbcc7deadafcc7763b35ba640ed1e742f3b980aa12ad91",
    "observed": "Focused and browser preset flows pass: presets change only four timing fields, Reset returns Custom, Balanced saves with separate GET readback and reload, no sensitive permission or job changes. The radio group supports roving focus and ArrowLeft/ArrowRight/Home/End selection; choosing Custom (End or pointer/touch) keeps current timing values while selecting Custom and showing interval/idle fields, including after a saved Balanced preset reload. Reviewer reference reproduction confirms End selects Custom, focuses Custom and makes custom fields visible.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-preset.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-preset.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt": "e00be434d21998bc7344320efd61511da43ffc640c96075ce13ef046e2a39098",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-preset.png": "4a858d20b1dd194346aa2fd5779e03b16afee386b7bf54e62606f9a19ab1438e",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-preset.png": "b80e248d81f68598c730e815e048280986ad9e812a2921facbcbd3c3a649b06b"
    },
    "verdict": "pass",
    "review": {
      "desktop/preset": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-preset.png",
        "simplicity": "One segmented preset row, schedule summary and draft summary replace scattered timing inputs; save bar belongs to the shared settings shell.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows clear selected Balanced state and save controls without overflow.",
        "visual_verdict": "pass"
      },
      "phone/preset": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-preset.png",
        "simplicity": "Phone uses a two-column preset radio grid with touch-sized controls and the shared bottom save bar; choosing Custom keeps values and reveals fields.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows selected Balanced, summaries and reachable Save/Reset with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "rule",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "92a8cd6291e6d450cebbcc7deadafcc7763b35ba640ed1e742f3b980aa12ad91",
    "observed": "Focused and browser rule tests pass: 60GB trigger, 84GB usage and 45GB goal are distinct, deletion risk stays visible, Advanced reveals adopted path, all six rules expand with their existing controls reachable, and Go selected manual cleanup opens the review.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-rule-expanded-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-rule-expanded-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-rule-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-rule-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--go-cache-expanded.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt": "e00be434d21998bc7344320efd61511da43ffc640c96075ce13ef046e2a39098",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-rule-expanded-dark.png": "2fa3a63d7a2d462c758d39b6631ecaec2da56e68b02ccf0f25b6e7764f35397f",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-rule-expanded-dark.png": "fbfe7ac0efa320a3c6949fc90b6c91a7a7ba60f5d008f44263aab8d4fea9d0a6",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-rule-pseudo-dark.png": "2b0f44a0eb5513151fe91ed6da174ca2f31265943ec36ee1809358e8b6cd022e",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-rule-pseudo-dark.png": "22b2826ff13af1282e63107a576f2152e8f933d931458f44d6b9bac45230d204",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--go-cache-expanded.png": "3695e3f7776abc62e8dcd1d0074948ea9261a0d5e0bfb1ae7673411c46180615",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png": "b5d31707766c19b11302a415e7d2e4f033645c9cce5b4b60d7710026aaab7b13"
    },
    "verdict": "pass",
    "review": {
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--go-cache-expanded.png",
        "simplicity": "Expanded Go row groups manage toggle, trigger, explicit 45GB goal, busy risk, Advanced path and review action in a clear compact disclosure.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900, dark and pseudo captures keep all rows aligned and labels contained without overflow.",
        "visual_verdict": "pass"
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity": "Phone stacks rule controls with full-width inputs, touch-sized switches and 45GB target under the trigger.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844, dark and pseudo captures keep the row header, risk text, Advanced path and Review cleanup readable without overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "invalid",
    "attempt": 1,
    "revision": "5222000876b3a58b7690e00ae1f4278e978d56a4 (working tree)",
    "digest": "92a8cd6291e6d450cebbcc7deadafcc7763b35ba640ed1e742f3b980aa12ad91",
    "observed": "Focused and browser invalid tests pass: custom interval 0 collapses then Save reopens the owning schedule row, focuses interval with aria-invalid and localized range message, keeps edited idle value 12, correction saves through settings GET readback, and phone Save stays reachable above the keyboard safe area.",
    "evidence": [
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-invalid.png",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-invalid.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/evidence/07-verification.txt": "e00be434d21998bc7344320efd61511da43ffc640c96075ce13ef046e2a39098",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-invalid.png": "4a3c61ab37d8a95f844edfd2a6d6d6a39fe13e31fe3f815288ddc7041f42043f",
      "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-invalid.png": "be4f3c09a637f0e0c09d43afa34a48b46b7477ef7fb7a43a3e8ba3af45c4d02c"
    },
    "verdict": "pass",
    "review": {
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-desktop/storage-maintenance--storage-invalid.png",
        "simplicity": "Inline validation stays in the Custom schedule group with focused field and draft summary, while other rules remain collapsed and reachable.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows red error state, retained 12 value and fixed save bar with no overlap or overflow.",
        "visual_verdict": "pass"
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/go-build-capacity-review4/captures/07-mobile/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity": "Phone keeps the error adjacent to the input and leaves the shared bottom Save bar visible while rules continue below.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows readable error copy, retained draft and touch-sized Save with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "preset",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "48d21d3f17c12853b4238a2133503bca3aba69164e821a7f2924fb0f53c1fe96",
    "resolution": "Review corrections verified: manual timing edits persist Custom until reset/reload via resetRevision; scheduling target restored; captures refreshed after final UI commit.",
    "observed": "Focused and browser preset flows pass: presets change only four timing fields, Reset returns Custom, Balanced saves with GET readback and reload, manual timing edits keep Custom selected even when edited values match a named preset, reset/reload restores the saved-derived preset, and radio roving focus works by keyboard, pointer and touch.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-preset.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-preset.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-preset.png": "2cb4b56d2255056e631424b9c1fb03e36a5e225b3fb6e9b31bfb09572e8a5641",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-preset.png": "4e5f034f0c654c19a7d4cb304ffe91fe478584224b198f05a6519fc481a20949",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f"
    },
    "verdict": "pass",
    "review": {
      "desktop/preset": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-preset.png",
        "simplicity": "One segmented preset row, schedule summary and draft summary replace scattered timing inputs; save bar belongs to the shared settings shell.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows clear selected Balanced state and save controls without overflow.",
        "visual_verdict": "pass"
      },
      "phone/preset": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-preset.png",
        "simplicity": "Phone uses a two-column preset radio grid with touch-sized controls and the shared bottom save bar; choosing Custom keeps values and reveals fields.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows selected Balanced, summaries and reachable Save/Reset with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "rule",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "48d21d3f17c12853b4238a2133503bca3aba69164e821a7f2924fb0f53c1fe96",
    "resolution": "Review corrections verified: schedule/rule discovery targets, duplicate temporary summary removed, managed-container summary, Go enabled dirty comparison, switch hit targets, rule help preserved. Captures refreshed after final UI commit.",
    "observed": "Focused and browser rule tests pass: 60GB trigger, 84GB usage and 45GB goal are distinct, deletion risk stays visible, Advanced reveals adopted path, all six rules expand with existing controls reachable, switches provide 44px phone/coarse hit targets, Go enabled dirty comparison is correct and Go selected manual cleanup opens review.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-rule-expanded-dark.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-rule-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--go-cache-expanded.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-rule-expanded-dark.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-rule-pseudo-dark.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--go-cache-expanded.png": "3695e3f7776abc62e8dcd1d0074948ea9261a0d5e0bfb1ae7673411c46180615",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-rule-expanded-dark.png": "2fa3a63d7a2d462c758d39b6631ecaec2da56e68b02ccf0f25b6e7764f35397f",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-rule-pseudo-dark.png": "5564c6d690bf5843b379a4ed25a571bdb847df58046ccdc0fe78571fe8f3d7ec",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png": "18febcabfa83d3e49ca22d7b2267daba76dc7a9bb1f8c2533c34dec85ff12cf5",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-rule-expanded-dark.png": "17da6402c72ab9322ebbd52ccc67221545089d43e62eb34858371972ffa955a5",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-rule-pseudo-dark.png": "4ec9016f26b40a42a9baf3f24615f0da9b854ed2d4a00c19722fbb00676b6c7b",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f"
    },
    "verdict": "pass",
    "review": {
      "desktop/expanded": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--go-cache-expanded.png",
        "simplicity": "Expanded Go row groups manage toggle, trigger, explicit 45GB goal, busy risk, Advanced path and review action in a clear compact disclosure.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900, dark and pseudo captures keep all rows aligned and labels contained without overflow.",
        "visual_verdict": "pass"
      },
      "phone/expanded": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-go-cache-expanded.png",
        "simplicity": "Phone stacks rule controls with full-width inputs, touch-sized switches and 45GB target under the trigger.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844, dark and pseudo captures keep the row header, risk text, Advanced path and Review cleanup readable without overflow.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "invalid",
    "attempt": 2,
    "revision": "4bc62fd9d98c807efca7c49d0a7cf2229269d7d2 (working tree)",
    "digest": "48d21d3f17c12853b4238a2133503bca3aba69164e821a7f2924fb0f53c1fe96",
    "resolution": "Review corrections verified: disabled-field focus recovery, Docker field validation independent of enable switches, Go dirty comparison; captures refreshed after final UI commit.",
    "observed": "Focused and browser invalid tests pass: custom interval 0 reveals the owning schedule row, focuses interval with aria-invalid and localized range message, keeps edited idle value, correction saves through settings GET readback, fields enabled by Go management switch remain validated independently, and phone Save stays reachable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-invalid.png",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-invalid.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-invalid.png": "170fc75a0c7a32457b92da8389a136d1747cb96aabb2a8724de8c29d72bdbdd3",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-invalid.png": "b105c7b192077dfa86c10e4f0487dc9c43afea52e0519bdfad20ac5c17d28f5d",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-i18n.txt": "028dbb6eb238fee7fe3b2c288912ceb81418a3ce11e7ae7aa5cab2d2ae433950",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-typecheck.txt": "245af9e48cdc17b40b8b608fa8e6d173437dd3a659162f10ac1ef65728f82146",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/evidence/web-unit.txt": "9f265b1a27c8b6be3bf37c4369f99fdc7440174dfd38519f21cbd8f0507109de",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-desktop.log": "21eff3bcd51f8222329f86c534018f9c07c992a6b607356427fb524d2f4dbcd1",
      "/root/.cache/kdev-control/runs/ez7-corrections-1/logs/06-08-mobile.log": "e4f88a0d66afcf2f4a5ddeb1e420c7fabd3f31e0654ee6f5745b9b31783ab49f"
    },
    "verdict": "pass",
    "review": {
      "desktop/invalid": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/desktop/storage-maintenance--storage-invalid.png",
        "simplicity": "Inline validation stays in the Custom schedule group with focused field and draft summary, while other rules remain collapsed and reachable.",
        "simplicity_verdict": "pass",
        "visual": "Light 1440x900 capture shows red error state, retained value and fixed save bar with no overlap or overflow.",
        "visual_verdict": "pass"
      },
      "phone/invalid": {
        "capture": "/root/.cache/kdev-control/runs/ez7-corrections-1/captures/mobile/mobile-storage-maintenance--mobile-storage-invalid.png",
        "simplicity": "Phone keeps the error adjacent to the input and leaves the shared bottom Save bar visible while rules continue below.",
        "simplicity_verdict": "pass",
        "visual": "Light 390x844 capture shows readable error copy, retained draft and touch-sized Save with no horizontal overflow.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
