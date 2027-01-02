---
id: "11-metrics-switch-visible"
specification_version: 1
title: "Show the collection switch after Turn on"
status: done
wave: 11
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SETTINGS-COMPOSITION-003
acceptance_criteria:
  - AC-UI-SETTINGS-COMPOSITION-003.7
system_design:
  - ../../specs/ui/system-design/settings-composition.md
---





# Task 11: Show the collection switch after Turn on

## Summary

**Turn on** in the task cloud opens the resource metrics settings. The page centers the whole card, and the switch is its last row, so the switch can be off screen.
Center the marked control when the card is taller than the scroll area. This follows [#6264](https://github.com/kdlbs/kandev/pull/6264).

## In scope

Follow [header tabs and discovery](../../specs/ui/system-design/settings-composition.md#header-tabs-and-discovery).
Choose the scroll element in one helper inside `target.ts`. Use it for the initial scroll and for re-centering.
Restore the check that the switch is in the viewport, which [#6598](https://github.com/kdlbs/kandev/pull/6598) relaxed to the card.

## Out of scope

Changing the card layout, the highlight, the link, focus while the switch is still loading, or targets without a marked control.

## Acceptance

- After **Turn on**, the whole switch is visible on desktop and phone, including after the page finishes loading.
- A group that fits, or that has no marked control, scrolls as before.

## UI mocks

None. No rendered element changes. Only the scroll position does, and the browser tests check it.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/system-metrics-settings-card.test.tsx",
    "apps/web/components/settings/system-metrics-settings-rows.tsx",
    "apps/web/e2e/tests/task/mobile-remote-metrics-collection-off.spec.ts",
    "apps/web/e2e/tests/task/remote-metrics-collection-off-flow.ts",
    "apps/web/e2e/tests/task/remote-metrics-collection-off.spec.ts",
    "apps/web/lib/settings-discovery/target.test.ts",
    "apps/web/lib/settings-discovery/target.ts"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-UI-SETTINGS-COMPOSITION-003.7"
      ],
      "owner": "target.test.ts",
      "setup": "A target with a marked control, first taller than its scroll area, then shorter, and a tall target without a marker",
      "action": "Reveal it, then grow it past the scroll area while it settles",
      "expected": "The marked control is centered only while the target does not fit. The other cases center the target",
      "check": "(cd apps/web && pnpm exec vitest run lib/settings-discovery/target.test.ts components/settings/system-metrics-settings-card.test.tsx)",
      "surfaces": []
    },
    {
      "id": "S2",
      "ac": [
        "AC-UI-SETTINGS-COMPOSITION-003.7"
      ],
      "owner": "Playwright desktop and phone",
      "setup": "A remote task with resource collection off",
      "action": "Open the task cloud and press Turn on",
      "expected": "The whole collection switch is in the viewport",
      "check": "(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/remote-metrics-collection-off.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts)",
      "surfaces": [
        "desktop settings",
        "phone settings"
      ]
    }
  ]
}
```

## Verification

```bash
(cd apps/web && pnpm exec vitest run lib/settings-discovery/target.test.ts components/settings/system-metrics-settings-card.test.tsx)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/remote-metrics-collection-off.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts)
(cd apps/web && pnpm run typecheck)
```

## Files likely touched

- `apps/web/lib/settings-discovery/target.ts`
- `apps/web/lib/settings-discovery/target.test.ts`
- `apps/web/e2e/tests/task/remote-metrics-collection-off-flow.ts`

## Dependencies

None.

## Risks

Settings search opens the same card, so a tall card also opens at the switch from search. The switch already takes the focus there, and it is the only marked control today.

## Parallelism

Independent of the other orders.

## Inputs

`revealSettingsTarget`, `keepTargetCentered`, and `focusTargetWithin` in `target.ts`.

Phone coverage used Playwright Chromium mobile emulation. No physical iOS or Android device was available, so this is not physical-device sign-off.

## Results


```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "c2da6723d0500b0da6fb68375203e3473990d408a3fe716333489d0c3cde6810",
    "observed": "Target discovery centered the marked control only when it fit and centered the target in the other cases.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log": "35c74ae95d0234d14ca7318012314364ec42d19d24fa0bb8faefe377618e762c"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "c2da6723d0500b0da6fb68375203e3473990d408a3fe716333489d0c3cde6810",
    "observed": "The full collection switch was visible after pressing Turn on in desktop and phone task cloud views.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-phone.log",
      "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png",
      "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log": "35c74ae95d0234d14ca7318012314364ec42d19d24fa0bb8faefe377618e762c",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-desktop.log": "2d915ae2854eb3bcc44afcd22c4741fd77081dd3fcd0c0b86735372c2f251c43",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-phone.log": "eed45a5b9d79a8abc1baa9a2feed07dc3b8f30b577e97f0aebc4a42266e03e90",
      "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png": "e89490a25c448384e7927a5ddf04a3d3592df20e2c9355818b146a7cf0adc74f",
      "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png": "573430c45deaff9fe2fa6aa6c5b98acb4602350f81c53b0e599e04aeb0191ed8"
    },
    "verdict": "pass",
    "review": {
      "desktop settings": {
        "capture": "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png",
        "simplicity": "The collection setting is the clear destination after Turn on.",
        "simplicity_verdict": "pass",
        "visual": "The full desktop switch and label are within the viewport.",
        "visual_verdict": "pass"
      },
      "phone settings": {
        "capture": "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png",
        "simplicity": "The collection setting remains the primary visible control on the phone.",
        "simplicity_verdict": "pass",
        "visual": "The full phone switch and label are within the viewport.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 2,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "3b4cb4ffb99dd6299e4961456b44b2f0e92dd5cb367f1867e50d2db02dc5a8f1",
    "observed": "Target discovery centered the marked control only when it fit and centered the target in the other cases.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log": "35c74ae95d0234d14ca7318012314364ec42d19d24fa0bb8faefe377618e762c",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "S2",
    "attempt": 2,
    "revision": "Implementation checkout at 494d76627b with the lint refactors and all declared inputs present.",
    "digest": "3b4cb4ffb99dd6299e4961456b44b2f0e92dd5cb367f1867e50d2db02dc5a8f1",
    "observed": "The full collection switch was visible after pressing Turn on in desktop and phone task cloud views.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-desktop.log",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-phone.log",
      "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png",
      "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-unit.log": "35c74ae95d0234d14ca7318012314364ec42d19d24fa0bb8faefe377618e762c",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-desktop.log": "2d915ae2854eb3bcc44afcd22c4741fd77081dd3fcd0c0b86735372c2f251c43",
      "docs/plans/open-bug-batch/evidence/task-11-metrics-switch-visible-phone.log": "eed45a5b9d79a8abc1baa9a2feed07dc3b8f30b577e97f0aebc4a42266e03e90",
      "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png": "e89490a25c448384e7927a5ddf04a3d3592df20e2c9355818b146a7cf0adc74f",
      "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png": "573430c45deaff9fe2fa6aa6c5b98acb4602350f81c53b0e599e04aeb0191ed8",
      "docs/plans/open-bug-batch/evidence/final-web-lint-refactor-unit.log": "f00f37609a6566a31ed29ab108f44e77550e11fdccf757fa740b25c322c52629"
    },
    "verdict": "pass",
    "review": {
      "desktop settings": {
        "capture": "apps/web/.pr-assets-history/run.FhjiQCVz/assets/remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-desktop.png",
        "simplicity": "The collection setting is the clear destination after Turn on.",
        "simplicity_verdict": "pass",
        "visual": "The full desktop switch and label are within the viewport.",
        "visual_verdict": "pass"
      },
      "phone settings": {
        "capture": "apps/web/.pr-assets-history/run.t1KnaGCP/assets/mobile-remote-metrics-collection-off-shows-resources-without-the-status-bar-setting-and-links-to-collection--resource-collection-on-setting-phone.png",
        "simplicity": "The collection setting remains the primary visible control on the phone.",
        "simplicity_verdict": "pass",
        "visual": "The full phone switch and label are within the viewport.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Refresh the passing receipt after the changed implementation inputs and focused regression checks."
  },
  {
    "id": "S1",
    "attempt": 3,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "6332dca8343f581db1bd752d5ab7798a13a65a78f06051cfa86722872611ced8",
    "observed": "Target discovery centered the marked control only when it fit and centered the target otherwise.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa-web-unit.log": "5aa94e2fc70dae93ff730034b98d1fe95466cc598cf2ddb5057fd85ba9c3b362",
      "docs/plans/open-bug-batch/evidence/qa-web-static.log": "db20aa067650fede5ec4e59fbe97c07c5d9a5ab772732a85891a7cfebf90c7e4"
    },
    "verdict": "pass",
    "resolution": "QA made the browser check require the whole switch in view, then reran both journeys."
  },
  {
    "id": "S2",
    "attempt": 3,
    "revision": "Working tree on 904d9d4e0d7d2253d1c981232f56b757ce22f778 with the QA corrections present.",
    "digest": "6332dca8343f581db1bd752d5ab7798a13a65a78f06051cfa86722872611ced8",
    "observed": "The whole collection switch was in view after Turn on, with a full-visibility check on desktop and phone.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-desktop.png",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-phone.png"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/qa/browser-desktop.log": "ae3d9b6a5f4f699867761e170c33bc2caaaf11a1ab018757dd251b82d0e727ef",
      "docs/plans/open-bug-batch/evidence/qa/browser-phone.log": "b43417785cb49b1e8533e358b5826040f99686316db59f23460db5fd29de0f45",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-desktop.png": "e89490a25c448384e7927a5ddf04a3d3592df20e2c9355818b146a7cf0adc74f",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-phone.png": "573430c45deaff9fe2fa6aa6c5b98acb4602350f81c53b0e599e04aeb0191ed8"
    },
    "verdict": "pass",
    "resolution": "QA made the browser check require the whole switch in view, then reran both journeys.",
    "review": {
      "desktop settings": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-desktop.png",
        "simplicity": "The collection setting is the clear destination after Turn on.",
        "simplicity_verdict": "pass",
        "visual": "The full switch and label are in view.",
        "visual_verdict": "pass"
      },
      "phone settings": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-phone.png",
        "simplicity": "The collection setting is the main visible control.",
        "simplicity_verdict": "pass",
        "visual": "The full switch and label are in view.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "S1",
    "attempt": 4,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/web && pnpm exec vitest run lib/settings-discovery/target.test.ts components/settings/system-metrics-settings-card.test.tsx)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "f2a3da37acba753a54594e56a08bfcf0eec2f1406b3579ba7ac059f06ed98e65",
    "observed": "Settings discovery target and system metrics settings card tests passed as part of the 214-test Vitest run.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 4,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/task/remote-metrics-collection-off.spec.ts)\n(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-remote-metrics-collection-off.spec.ts)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "f2a3da37acba753a54594e56a08bfcf0eec2f1406b3579ba7ac059f06ed98e65",
    "observed": "Managed desktop Chromium and mobile-Chrome metrics journeys passed (1 test each).",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-desktop.png": "e89490a25c448384e7927a5ddf04a3d3592df20e2c9355818b146a7cf0adc74f",
      "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-phone.png": "573430c45deaff9fe2fa6aa6c5b98acb4602350f81c53b0e599e04aeb0191ed8"
    },
    "verdict": "pass",
    "review": {
      "desktop settings": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-desktop.png",
        "simplicity": "The setting label, help text and controls form a clear settings group.",
        "simplicity_verdict": "pass",
        "visual": "The desktop setting controls remain legible and aligned.",
        "visual_verdict": "pass"
      },
      "phone settings": {
        "capture": "docs/plans/open-bug-batch/evidence/qa/resource-collection-on-setting-phone.png",
        "simplicity": "The setting and its controls read as one group on the phone.",
        "simplicity_verdict": "pass",
        "visual": "The phone controls remain legible, with adequate space between settings.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
