---
id: "02-gallery"
specification_version: 1
title: "Render an opt-in gallery through the host menu"
status: done
wave: 2
depends_on: ["01-menu-contract"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-KIT-001
system_design:
  - ../../specs/plugins/system-design/ui-kit.md
acceptance_criteria:
  - AC-PLUGINS-UI-KIT-001.1
  - AC-PLUGINS-UI-KIT-001.2
  - AC-PLUGINS-UI-KIT-001.3
---

# Task 02 Render an opt-in gallery through the host menu

## Summary

Wire the host menu and provide an installable gallery. Keep plugin code independent of application imports.

## In scope

Use the design's menu props and host primitives. Build gallery.ts with type-only
SDK imports into a local test archive in ui-kit-helpers.ts. Register route,
navigation and catalogs. Document the install, interaction, supported styling,
custom-content obligations and uninstall through docs-maintainer. Make the
same helper accept a supplied external archive with distinct expected identity
and fail on missing requested input. Keep both modes independently runnable.

## Out of scope

No new host permissions, release stamping, marketplace publication or audit.

## Acceptance

- A missing adapter leaves a localized usable page. Ambiguous choices cannot fire.
- Both browser projects prove the named interaction, live theme and locale, state previews and recovery.

## ASCII UI preview

UI-01 Desktop, sidebar > Gallery, results visible with the menu open.

```text
Gallery                         [Preview v]
-------------------------------------------
Sample results                  | Results |
  Item 1                        | Loading |
  Item 2                        | Empty   |
  ...                           | Error   |
                                | Save (disabled) |
```

UI-02 Phone, navigation sheet > Gallery, same state.

```text
[Menu] Gallery
---------------------
Sample     [Preview v]
  Item 1
  ...
+--------------------+
| Results            |
| Loading            |
| Empty              |
| Error              |
| Save (disabled)    |
+--------------------+
```

UI-03 Both layouts, mutually exclusive body states.

```text
(o) Loading sample
    No results
(!) Preview failed    [Preview v] -> Retry
    Sample results > Item 1
    Menu unavailable
```

AC-PLUGINS-UI-KIT-001.2 through .4 use these views in both plugins.
Keep host navigation fixed. Put the trigger first in the scrolling body
on both layouts. The error annotation refers to the same trigger with
Retry added first. Keep one menu scroller, clear the safe area and restore
keyboard focus. Follow the shared menu's inset treatment below 640px and
anchor above it. Labels, sample rows and spacing are illustrative.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/package.json",
    "apps/packages/plugin-sdk/sdk-release.json",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "scripts/pluginsdk/pack-candidate.mjs",
    "scripts/pluginsdk/pack-config.json",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "docs/plans/plugins/PLUGIN-API.md",
    "apps/web/lib/plugins/host-api.ts",
    "apps/web/components/plugins/mobile-plugin-nav-section.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/helpers/animations.ts",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/components/settings/plugins/use-plugin-actions.ts",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "apps/web/components/plugins/plugin-action-menu.tsx",
    "apps/web/components/plugins/plugin-action-menu.test.tsx",
    "apps/web/components/plugins/plugin-action.test.tsx",
    "apps/packages/ui/src/dropdown-menu.tsx",
    "apps/packages/ui/src/button.tsx",
    "apps/web/app/globals.css",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/components/plugins/plugin-page.tsx",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/e2e/fixtures/plugins/ui-kit/gallery.ts",
    "apps/web/e2e/fixtures/plugins/ui-kit/manifest.yaml",
    "apps/web/e2e/tests/plugins/ui-kit-helpers.ts",
    "apps/web/e2e/tests/plugins/ui-kit.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-ui-kit.spec.ts",
    "docs/public/plugins-authoring.md"
  ],
  "scenarios": [
    {
      "id": "menu-guard",
      "owner": "02-gallery",
      "ac": [
        "AC-PLUGINS-UI-KIT-001.1"
      ],
      "setup": "Mount with duplicate ids, empty items and an older injected host separately.",
      "action": "Try to open each menu and then navigate away.",
      "expected": "Invalid triggers disabled, no callbacks. Missing adapter shows unavailable message and navigation remains usable.",
      "check": "Run plugin-action-menu tests and gallery fallback with the adapter omitted in an isolated render.",
      "surfaces": [
        "desktop/unavailable",
        "phone/unavailable",
        "desktop/disabled",
        "phone/disabled"
      ]
    },
    {
      "id": "gallery-preview",
      "owner": "02-gallery",
      "ac": [
        "AC-PLUGINS-UI-KIT-001.2",
        "AC-PLUGINS-UI-KIT-001.3"
      ],
      "setup": "Install the gallery alone with a long list and retain the current task identity.",
      "action": "Open from main navigation. Tab, Enter, arrow past disabled, Escape, reopen and select. Tap near both edges, rotate with menu open, scroll to the final row. Switch light to dark while mounted. Verify English to pt-pt on the mounted control in Vitest and reload the installed page with the Portuguese locale. Select loading, empty, error and Retry. Leave, uninstall and revisit navigation.",
      "expected": "Named menu, disabled skipped, no event on dismissal, one event per choice, visible focus returns, translated labels retain state, readable icon and status, Retry restores results. No overflow or clipped targets, no remaining link or changed task.",
      "check": "Run both managed projects below. Inspect roles, activeElement, callback counts, styles, bounds and edge hits at desktop, Pixel 5, landscape, 639/640 and 767/768px including fine pointer. Check 28px desktop and 44px phone/coarse targets, internal scroll and safe area. Compare captures with previews.",
      "surfaces": [
        "desktop/light-results",
        "desktop/dark-menu",
        "desktop/translated-menu",
        "desktop/loading",
        "desktop/empty",
        "desktop/error",
        "desktop/recovered",
        "desktop/dismissed",
        "desktop/removed",
        "phone/light-results",
        "phone/dark-menu",
        "phone/translated-menu",
        "phone/loading",
        "phone/empty",
        "phone/error",
        "phone/recovered",
        "phone/dismissed",
        "phone/removed",
        "phone/rotated",
        "phone/scrolled",
        "desktop/narrow-fine"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

Run from the root after the fresh workspace bootstrap in order 01.
Preserve private logs, captures per surface and input hashes. For rendered
checks compare UI-01 through UI-03 and assess usability and visual quality
separately. Record first failures and rechecks.

```bash
(cd apps/web && pnpm exec vitest run components/plugins/plugin-action{,-menu}.test.tsx)
(cd apps/web && pnpm exec oxlint components/plugins/plugin-action-menu{,.test}.tsx lib/plugins/host-api.ts e2e/tests/plugins/{ui-kit-helpers,ui-kit.spec,mobile-ui-kit.spec}.ts e2e/fixtures/plugins/ui-kit/gallery.ts)
(cd apps/web && pnpm run i18n:check)
node scripts/validate-public-docs.mjs
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/plugins/ui-kit.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/plugins/mobile-ui-kit.spec.ts)
git diff --check
```

## Files likely touched

Host API, plugin-action-menu component and tests, gallery fixture, managed browser specs and helper, plugins-authoring.md listed above.

## Dependencies

01-menu-contract.

## Risks

The portal can lose focus or clip a translated last item on rotation. Test with the menu already open and inspect the actual focused element after dismissal.

## Parallelism

Sequential.

## Inputs

Use the linked design and the paths in Scenarios. Keep new runtime inputs
in sync with the manifest before collecting proof.

## Results

Missing host export failed first. Invalid input now disables the trigger. An older host renders the unavailable message with the list intact on both layouts.

Both managed projects passed after correcting the archive platform list, category metadata, exact selectors, simulated bundle URL and edge coordinates. Phone geometry measured after entrance motion. Twelve component tests passed including once-only activation and live English to Portuguese state retention. Browser checks exercised localized startup, menu dismissal, loading, empty, retry and removal.

Follow-up verification

Missing host export failed first. Invalid input now disables the trigger. An older host renders the unavailable message with the list intact on both layouts.

Desktop click-away now focuses the neighboring field and accepts typed text. Escape and keyboard selection restore trigger focus. Phone touch selection and rotation passed. Before the fix Chromium reported the page intercepted pointer events.
On merged host commit `18d634fa8f5cfd9cce0d309194949c32a18fa346`, all 12 action/menu tests, focused Oxlint, i18n and public-doc checks passed. The managed gallery journey passed on desktop chromium and mobile-chrome. Existing visual captures were retained because this merge changed the SDK release record, not the gallery rendering inputs.

Thirteen new runtime cases failed before the fix. In the passing suite invalid JavaScript choices, including missing, null and non-string IDs or labels, disabled the trigger. Both managed layouts preserved results with a disabled trigger or unavailable adapter.

Chromium and mobile-chrome passed on the installed gallery. Desktop click-away preserved input focus, Escape and selection refocused the trigger, and touch targets, rotation, scrolling, Portuguese labels, theme changes, state recovery and removal passed. Reviewed both sets of captures.

```json
[
{
  "id": "menu-guard",
  "attempt": 1,
  "revision": "1640bbdc1d42d7e0d140f798ecfdefab5065ab3f + working tree",
  "digest": "963ee3ca0626c48976255b535cc0f361a21fc87463abcc16a92d2792b38d36c2",
  "observed": "Missing host export failed first. Invalid input now disables the trigger. An older host renders the unavailable message with the list intact on both layouts.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/named/desktop/log",
    "/root/.cache/kdev-control/runs/r02/named/phone/log",
    "/root/.cache/kdev-control/runs/r02/commit-failed.log",
    "/root/.cache/kdev-control/runs/r02/red2",
    "/root/.cache/kdev-control/runs/r02/two3",
    "/root/.cache/kdev-control/runs/r02/stable",
    "/root/.cache/kdev-control/runs/r02/public",
    "/root/.cache/kdev-control/runs/r02/adjacent2",
    "/root/.cache/kdev-control/runs/r02/desktop1",
    "/root/.cache/kdev-control/runs/r02/desktop2",
    "/root/.cache/kdev-control/runs/r02/desktop3",
    "/root/.cache/kdev-control/runs/r02/desktop4",
    "/root/.cache/kdev-control/runs/r02/phone1",
    "/root/.cache/kdev-control/runs/r02/phone-edge"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/named/desktop/log": "3fe61e7fc58cc7acaf637620285b152f851e20a690c0e74cbc65e5f9636e60bc",
    "/root/.cache/kdev-control/runs/r02/named/phone/log": "abcb959ab62717f8be37d8189ed0d97c5467a4cc3f234c51e3fd5844a4ea6a18",
    "/root/.cache/kdev-control/runs/r02/commit-failed.log": "9cfe479574652336b156210861be4cceb5517951d7fedaef12123d91f00502d5",
    "/root/.cache/kdev-control/runs/r02/red2": "56a5b7f73a14ee828e267b505c598c672e6ec2c49c6b751a19d360fb69aa4fdb",
    "/root/.cache/kdev-control/runs/r02/two3": "a478f3125a324e3ebbeb45b49bb5c4cac745eccb7cfc793c0a92beb65f99da55",
    "/root/.cache/kdev-control/runs/r02/stable": "6413f7de95e9a33d266b5d08cf25985bfb84879e900fe4858a76c3cf7b1481fb",
    "/root/.cache/kdev-control/runs/r02/public": "b98dc9a9bc971d156919bdd1333a27ee5950eb5d6482837151e6833a9e23abae",
    "/root/.cache/kdev-control/runs/r02/adjacent2": "6130b0a77a7f053457498dccd4aafb29f5115beee951ba76711c84a8962f44b2",
    "/root/.cache/kdev-control/runs/r02/desktop1": "4c7d42a9a6c215e0aae4436b7a45d9b2a6ef63b3077c2a8dce590bd03a20e70d",
    "/root/.cache/kdev-control/runs/r02/desktop2": "97b1ddc354c3d7539c79457dfdbcd08db3e0bd2848bef5fac532efd15acd12c1",
    "/root/.cache/kdev-control/runs/r02/desktop3": "01eaf529c04a1b3c8d606993055207bc1ebf431bd1023ae96a4a7ed016ada331",
    "/root/.cache/kdev-control/runs/r02/desktop4": "d99fc5d5da0e9fd0427954835ddbd7924a851eaa0091cf299dccb42909a1dba9",
    "/root/.cache/kdev-control/runs/r02/phone1": "f9cbdbc9cce098be2e8108b79987f59b53a69266cf8813b5e284baa122796222",
    "/root/.cache/kdev-control/runs/r02/phone-edge": "a9b4f2e837909b7fae0e72ceac251d823151e5399363bc51adc75c043cdf26ec",
    "/root/.cache/kdev-control/runs/r02/named/desktop/unavailable.png": "52ff46a347f8b3cb590ea3761d8fdde772f9521f0a3ab2310fb51474ce7418bd",
    "/root/.cache/kdev-control/runs/r02/named/phone/unavailable.png": "0e04bdebad48641ede4197a06f99c2a617cd24f2d6abd08f132cf2c7b4f20e18",
    "/root/.cache/kdev-control/runs/r02/named/desktop/disabled.png": "e662e3417a8db74d37610843c81f1c2160fd40c5aed3e3171f3ae90203d5786c",
    "/root/.cache/kdev-control/runs/r02/named/phone/disabled.png": "e6fb951b80b3cb8698fc0f0e4e7fbd7a603e7638d9e030a26fd3a9e9b60d5a62"
  },
  "verdict": "pass",
  "review": {
    "desktop/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "phone/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "desktop/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."},
    "phone/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."}
  }
},
{
  "id": "gallery-preview",
  "attempt": 1,
  "revision": "1640bbdc1d42d7e0d140f798ecfdefab5065ab3f + working tree",
  "digest": "963ee3ca0626c48976255b535cc0f361a21fc87463abcc16a92d2792b38d36c2",
  "observed": "Both managed projects passed after correcting the archive platform list, category metadata, exact selectors, simulated bundle URL and edge coordinates. Phone geometry measured after entrance motion. Twelve component tests passed including once-only activation and live English to Portuguese state retention. Browser checks exercised localized startup, menu dismissal, loading, empty, retry and removal.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/named/desktop/log",
    "/root/.cache/kdev-control/runs/r02/named/phone/log",
    "/root/.cache/kdev-control/runs/r02/commit-failed.log",
    "/root/.cache/kdev-control/runs/r02/red2",
    "/root/.cache/kdev-control/runs/r02/two3",
    "/root/.cache/kdev-control/runs/r02/stable",
    "/root/.cache/kdev-control/runs/r02/public",
    "/root/.cache/kdev-control/runs/r02/adjacent2",
    "/root/.cache/kdev-control/runs/r02/desktop1",
    "/root/.cache/kdev-control/runs/r02/desktop2",
    "/root/.cache/kdev-control/runs/r02/desktop3",
    "/root/.cache/kdev-control/runs/r02/desktop4",
    "/root/.cache/kdev-control/runs/r02/phone1",
    "/root/.cache/kdev-control/runs/r02/phone-edge"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/named/desktop/log": "3fe61e7fc58cc7acaf637620285b152f851e20a690c0e74cbc65e5f9636e60bc",
    "/root/.cache/kdev-control/runs/r02/named/phone/log": "abcb959ab62717f8be37d8189ed0d97c5467a4cc3f234c51e3fd5844a4ea6a18",
    "/root/.cache/kdev-control/runs/r02/commit-failed.log": "9cfe479574652336b156210861be4cceb5517951d7fedaef12123d91f00502d5",
    "/root/.cache/kdev-control/runs/r02/red2": "56a5b7f73a14ee828e267b505c598c672e6ec2c49c6b751a19d360fb69aa4fdb",
    "/root/.cache/kdev-control/runs/r02/two3": "a478f3125a324e3ebbeb45b49bb5c4cac745eccb7cfc793c0a92beb65f99da55",
    "/root/.cache/kdev-control/runs/r02/stable": "6413f7de95e9a33d266b5d08cf25985bfb84879e900fe4858a76c3cf7b1481fb",
    "/root/.cache/kdev-control/runs/r02/public": "b98dc9a9bc971d156919bdd1333a27ee5950eb5d6482837151e6833a9e23abae",
    "/root/.cache/kdev-control/runs/r02/adjacent2": "6130b0a77a7f053457498dccd4aafb29f5115beee951ba76711c84a8962f44b2",
    "/root/.cache/kdev-control/runs/r02/desktop1": "4c7d42a9a6c215e0aae4436b7a45d9b2a6ef63b3077c2a8dce590bd03a20e70d",
    "/root/.cache/kdev-control/runs/r02/desktop2": "97b1ddc354c3d7539c79457dfdbcd08db3e0bd2848bef5fac532efd15acd12c1",
    "/root/.cache/kdev-control/runs/r02/desktop3": "01eaf529c04a1b3c8d606993055207bc1ebf431bd1023ae96a4a7ed016ada331",
    "/root/.cache/kdev-control/runs/r02/desktop4": "d99fc5d5da0e9fd0427954835ddbd7924a851eaa0091cf299dccb42909a1dba9",
    "/root/.cache/kdev-control/runs/r02/phone1": "f9cbdbc9cce098be2e8108b79987f59b53a69266cf8813b5e284baa122796222",
    "/root/.cache/kdev-control/runs/r02/phone-edge": "a9b4f2e837909b7fae0e72ceac251d823151e5399363bc51adc75c043cdf26ec",
    "/root/.cache/kdev-control/runs/r02/named/desktop/light-results.png": "d0d619f10c113d78f3ee14865fd07458c8a8e491717fc18fe0015dbe4fd5d305",
    "/root/.cache/kdev-control/runs/r02/named/desktop/dark-menu.png": "fc67c8ec923ca55be4b19f8ea41564a90965ed176f0835fa2f8e5cbc5bb0f0ec",
    "/root/.cache/kdev-control/runs/r02/named/desktop/translated-menu.png": "e75982d7dfad1cf8395255778ea5edd40dcbff1c254060374ef27265624a47db",
    "/root/.cache/kdev-control/runs/r02/named/desktop/loading.png": "004dc7feca19666f495974aac5809719a97dabdcbe0d712a85cfbf97ac51ee53",
    "/root/.cache/kdev-control/runs/r02/named/desktop/empty.png": "3250acfd59cb6963c4a7a1385b9c359c0ff4278b40e5614ff1518961c03039f1",
    "/root/.cache/kdev-control/runs/r02/named/desktop/error.png": "715f705b1e8e43f7e49b494bbf17af042151247640251d60741f6d89dc7c5d44",
    "/root/.cache/kdev-control/runs/r02/named/desktop/recovered.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/named/desktop/dismissed.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/named/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/named/phone/light-results.png": "e67db1f7204b00bd365f4e5bc36dd909ba7e031dd07f4e1d67103bfeb1dde4fd",
    "/root/.cache/kdev-control/runs/r02/named/phone/dark-menu.png": "d0c731fa710726419cc94efb5c8b91d7b26a608ef162a0e6d288ecebc5dda2d8",
    "/root/.cache/kdev-control/runs/r02/named/phone/translated-menu.png": "6bfbf26df3ff47e7157a39ab93cf7136969ca79b2b03149b86d01b4e71b0d8c3",
    "/root/.cache/kdev-control/runs/r02/named/phone/loading.png": "fc81ea942eef94adb3514202e547e4821ba344995b6bbc1dca5f19e4e97381c6",
    "/root/.cache/kdev-control/runs/r02/named/phone/empty.png": "76295fcd6e5aad92ce11bac5baeb879e55c96f53451c5393705868679d02a19e",
    "/root/.cache/kdev-control/runs/r02/named/phone/error.png": "81ab0d999ef6a29ad9c960db134edf4dad7197af4a2938e45abc31f5991b176e",
    "/root/.cache/kdev-control/runs/r02/named/phone/recovered.png": "8e70f023aec46404afa6b503b5c18af8cf87d5758bd29e365d0793af4a6c30f4",
    "/root/.cache/kdev-control/runs/r02/named/phone/dismissed.png": "4ce9b5bcf9fb2ef5f2c7d5df00e7b369cde8c8059a34d351305ba7a258c242dd",
    "/root/.cache/kdev-control/runs/r02/named/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/named/phone/rotated.png": "61c3989fb9c29cb214c9fe1acc3c8f0df44ee9052a02973b7400f5b443ec5d60",
    "/root/.cache/kdev-control/runs/r02/named/phone/scrolled.png": "be2574db2c5390b8ac9219b1c5a83f062b1edd773c117e365317b7770a98ec88",
    "/root/.cache/kdev-control/runs/r02/named/desktop/narrow-fine.png": "db3946f6c8fe089915f2eff60ce75bbf8b5c351f269cce85841d51161e351af9"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/named/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/named/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."}
  }
},
{
  "id": "menu-guard",
  "attempt": 2,
  "resolution": "Allowed desktop pointer events outside the menu and checked focus and touch behavior again.",
  "revision": "3fe3d86ae6f74fa0b7e3b21bcf4c77b993275179 + working tree",
  "digest": "7fc591837732de030e49a91d97883be3b7024c46b6df14e84a62da64fbcac2c5",
  "observed": "Missing host export failed first. Invalid input now disables the trigger. An older host renders the unavailable message with the list intact on both layouts.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/context",
    "/root/.cache/kdev-control/runs/r02/focus-unit",
    "/root/.cache/kdev-control/runs/r02/focus-stable"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/log": "9b1f46a36dc648df25ea3f9b39abd7df67010e094b1ff4ab602a3163ff40227d",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/log": "108d7ab3cbf19dd3e7607fa0fc727abb1b216cc38218cdb939049e378347c8e6",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log": "96e72ffa426616495c160f6f64e43b35f237b556d08ecc14d72a4a7a14b69c0b",
    "/root/.cache/kdev-control/runs/r02/focus-red/context": "4b857b213579d4fb521b314227a92312769019b8bf2e21bdc52921575121492e",
    "/root/.cache/kdev-control/runs/r02/focus-unit": "246e285fdd8eee3aa80ddd072b237c06b0475024238b1925a4cf03ffdfcc2014",
    "/root/.cache/kdev-control/runs/r02/focus-stable": "6413f7de95e9a33d266b5d08cf25985bfb84879e900fe4858a76c3cf7b1481fb",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/unavailable.png": "52ff46a347f8b3cb590ea3761d8fdde772f9521f0a3ab2310fb51474ce7418bd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/unavailable.png": "0e04bdebad48641ede4197a06f99c2a617cd24f2d6abd08f132cf2c7b4f20e18",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/disabled.png": "ca77076d302c37236c973af329ab4ac4f868ffcd210bc32398b3293cef077026",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/disabled.png": "e6fb951b80b3cb8698fc0f0e4e7fbd7a603e7638d9e030a26fd3a9e9b60d5a62"
  },
  "verdict": "pass",
  "review": {
    "desktop/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "phone/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "desktop/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."},
    "phone/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."}
  }
},
{
  "id": "gallery-preview",
  "attempt": 2,
  "resolution": "Allowed desktop pointer events outside the menu and checked focus and touch behavior again.",
  "revision": "3fe3d86ae6f74fa0b7e3b21bcf4c77b993275179 + working tree",
  "digest": "7fc591837732de030e49a91d97883be3b7024c46b6df14e84a62da64fbcac2c5",
  "observed": "Desktop click-away now focuses the neighboring field and accepts typed text. Escape and keyboard selection restore trigger focus. Phone touch selection and rotation passed. Before the fix Chromium reported the page intercepted pointer events.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/context",
    "/root/.cache/kdev-control/runs/r02/focus-unit",
    "/root/.cache/kdev-control/runs/r02/focus-stable"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/log": "9b1f46a36dc648df25ea3f9b39abd7df67010e094b1ff4ab602a3163ff40227d",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/log": "108d7ab3cbf19dd3e7607fa0fc727abb1b216cc38218cdb939049e378347c8e6",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log": "96e72ffa426616495c160f6f64e43b35f237b556d08ecc14d72a4a7a14b69c0b",
    "/root/.cache/kdev-control/runs/r02/focus-red/context": "4b857b213579d4fb521b314227a92312769019b8bf2e21bdc52921575121492e",
    "/root/.cache/kdev-control/runs/r02/focus-unit": "246e285fdd8eee3aa80ddd072b237c06b0475024238b1925a4cf03ffdfcc2014",
    "/root/.cache/kdev-control/runs/r02/focus-stable": "6413f7de95e9a33d266b5d08cf25985bfb84879e900fe4858a76c3cf7b1481fb",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/light-results.png": "d1b36f64279c9461fcc991924cf5be831c3ff1da1379b954bdfa4e1dda88f119",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dark-menu.png": "43047ca691bdd5460a9a896a504fc4802affb038aa465d722b2c6282aa14909b",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/translated-menu.png": "ed7cf1b03d4c7840aa21211752d3186a720ef353a6e64e68262af18d4e10f916",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/loading.png": "004dc7feca19666f495974aac5809719a97dabdcbe0d712a85cfbf97ac51ee53",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/empty.png": "3250acfd59cb6963c4a7a1385b9c359c0ff4278b40e5614ff1518961c03039f1",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/error.png": "715f705b1e8e43f7e49b494bbf17af042151247640251d60741f6d89dc7c5d44",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/recovered.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dismissed.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/light-results.png": "e67db1f7204b00bd365f4e5bc36dd909ba7e031dd07f4e1d67103bfeb1dde4fd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dark-menu.png": "d0c731fa710726419cc94efb5c8b91d7b26a608ef162a0e6d288ecebc5dda2d8",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/translated-menu.png": "6bfbf26df3ff47e7157a39ab93cf7136969ca79b2b03149b86d01b4e71b0d8c3",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/loading.png": "fc81ea942eef94adb3514202e547e4821ba344995b6bbc1dca5f19e4e97381c6",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/empty.png": "76295fcd6e5aad92ce11bac5baeb879e55c96f53451c5393705868679d02a19e",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/error.png": "81ab0d999ef6a29ad9c960db134edf4dad7197af4a2938e45abc31f5991b176e",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/recovered.png": "8e70f023aec46404afa6b503b5c18af8cf87d5758bd29e365d0793af4a6c30f4",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dismissed.png": "4ce9b5bcf9fb2ef5f2c7d5df00e7b369cde8c8059a34d351305ba7a258c242dd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/rotated.png": "61c3989fb9c29cb214c9fe1acc3c8f0df44ee9052a02973b7400f5b443ec5d60",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/scrolled.png": "be2574db2c5390b8ac9219b1c5a83f062b1edd773c117e365317b7770a98ec88",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/narrow-fine.png": "db3946f6c8fe089915f2eff60ce75bbf8b5c351f269cce85841d51161e351af9"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."}
  }
},
{
  "id": "menu-guard",
  "attempt": 3,
  "revision": "18d634fa8f5cfd9cce0d309194949c32a18fa346",
  "digest": "8dfb5024492e6ba875c9743d1e17cc57f84aedd16a91c31dc35d684377706238",
  "observed": "On the merged base, the host contract and all 12 action/menu component tests passed, with focused Oxlint and diff checks. Existing disabled and unavailable surface captures were retained because the merge did not change UI rendering inputs.",
  "resolution": "The published #6240 base changed apps/packages/plugin-sdk/sdk-release.json, which is an input to these work orders. Refreshed the packed candidate and affected checks on merged commit 18d634fa8f5cfd9cce0d309194949c32a18fa346; no UI rendering input changed.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract-oxlint.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/menu-components.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/ui-kit-oxlint.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract.log": "8cd39b931aaca17d88f37ecd01d6c24262930c62186023c310155c1c6355c8ea",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-contract-oxlint.log": "401ed30ee49fc5465c628716f604f192d77839b7f98b9c77a975b2f8bde927c6",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/menu-components.log": "1b5807504d2ffb2f23d0e0147964d9206eef1fdb8469e323b3c3912a3d731bfa",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/ui-kit-oxlint.log": "a3551f0cd00981e1619068b554710940897a5c68758238194f5942e0d6ffc4c0",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log": "85b9d2bc89b838ddfdf9bb76c37b82a2d7c9b84765277d0947acde3fc3fe6532",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/unavailable.png": "52ff46a347f8b3cb590ea3761d8fdde772f9521f0a3ab2310fb51474ce7418bd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/unavailable.png": "0e04bdebad48641ede4197a06f99c2a617cd24f2d6abd08f132cf2c7b4f20e18",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/disabled.png": "ca77076d302c37236c973af329ab4ac4f868ffcd210bc32398b3293cef077026",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/disabled.png": "e6fb951b80b3cb8698fc0f0e4e7fbd7a603e7638d9e030a26fd3a9e9b60d5a62"
  },
  "verdict": "pass",
  "review": {
    "desktop/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "phone/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample still works without the menu.","visual_verdict":"pass","visual":"Plain inline status replaces the unavailable trigger."},
    "desktop/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."},
    "phone/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/disabled.png","simplicity_verdict":"pass","simplicity":"Ambiguous input leaves no actionable choice.","visual_verdict":"pass","visual":"The inactive trigger is muted without hiding the sample."}
  }
},
{
  "id": "gallery-preview",
  "attempt": 3,
  "revision": "18d634fa8f5cfd9cce0d309194949c32a18fa346",
  "digest": "8dfb5024492e6ba875c9743d1e17cc57f84aedd16a91c31dc35d684377706238",
  "observed": "On the merged base, the gallery passed desktop chromium and mobile-chrome managed journeys, with component tests, focused Oxlint, i18n and public-doc checks. Existing visual surface captures remain applicable because the merge changed the SDK release record, not gallery rendering.",
  "resolution": "The published #6240 base changed apps/packages/plugin-sdk/sdk-release.json, which is an input to these work orders. Refreshed the packed candidate and affected checks on merged commit 18d634fa8f5cfd9cce0d309194949c32a18fa346; no UI rendering input changed.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/menu-components.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/ui-kit-oxlint.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/i18n.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/public-docs.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/gallery-desktop.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/gallery-phone.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/menu-components.log": "1b5807504d2ffb2f23d0e0147964d9206eef1fdb8469e323b3c3912a3d731bfa",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/ui-kit-oxlint.log": "a3551f0cd00981e1619068b554710940897a5c68758238194f5942e0d6ffc4c0",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/i18n.log": "bea1e0bb85b0128da8120cd41bf46a62ba9f37413dc7fe4d33931083bccf63fa",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/public-docs.log": "ced9fe1bbd2692ad89ac17af81003d94a645fda32d01040f4e27df119ae9b968",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/gallery-desktop.log": "094cb92dca189a6f5d49b171a4ef7c86017f8a6905f79fd8bc091294070a6856",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/gallery-phone.log": "03d6c9775c629ef536ae57a4eb86a93fdbf5697c30c5129acfed5b39c3a71f95",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/diff-check.log": "85b9d2bc89b838ddfdf9bb76c37b82a2d7c9b84765277d0947acde3fc3fe6532",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/light-results.png": "d1b36f64279c9461fcc991924cf5be831c3ff1da1379b954bdfa4e1dda88f119",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dark-menu.png": "43047ca691bdd5460a9a896a504fc4802affb038aa465d722b2c6282aa14909b",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/translated-menu.png": "ed7cf1b03d4c7840aa21211752d3186a720ef353a6e64e68262af18d4e10f916",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/loading.png": "004dc7feca19666f495974aac5809719a97dabdcbe0d712a85cfbf97ac51ee53",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/empty.png": "3250acfd59cb6963c4a7a1385b9c359c0ff4278b40e5614ff1518961c03039f1",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/error.png": "715f705b1e8e43f7e49b494bbf17af042151247640251d60741f6d89dc7c5d44",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/recovered.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dismissed.png": "a4bf16131df6e1b368a4166d79f6903fce041dcf9905a033f859e7ac6d3aa229",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/light-results.png": "e67db1f7204b00bd365f4e5bc36dd909ba7e031dd07f4e1d67103bfeb1dde4fd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dark-menu.png": "d0c731fa710726419cc94efb5c8b91d7b26a608ef162a0e6d288ecebc5dda2d8",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/translated-menu.png": "6bfbf26df3ff47e7157a39ab93cf7136969ca79b2b03149b86d01b4e71b0d8c3",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/loading.png": "fc81ea942eef94adb3514202e547e4821ba344995b6bbc1dca5f19e4e97381c6",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/empty.png": "76295fcd6e5aad92ce11bac5baeb879e55c96f53451c5393705868679d02a19e",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/error.png": "81ab0d999ef6a29ad9c960db134edf4dad7197af4a2938e45abc31f5991b176e",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/recovered.png": "8e70f023aec46404afa6b503b5c18af8cf87d5758bd29e365d0793af4a6c30f4",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dismissed.png": "4ce9b5bcf9fb2ef5f2c7d5df00e7b369cde8c8059a34d351305ba7a258c242dd",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/rotated.png": "61c3989fb9c29cb214c9fe1acc3c8f0df44ee9052a02973b7400f5b443ec5d60",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/phone/scrolled.png": "be2574db2c5390b8ac9219b1c5a83f062b1edd773c117e365317b7770a98ec88",
    "/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/narrow-fine.png": "db3946f6c8fe089915f2eff60ce75bbf8b5c351f269cce85841d51161e351af9"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/focus-gallery/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."}
  }
},
{
  "id": "menu-guard",
  "attempt": 4,
  "revision": "d113f531924e89cf656c714fb88fd47a2ac63149",
  "digest": "49e7cc09f7043be7aa588f13d2b1fd678b70e58d3f402b06c20954860de109d1",
  "observed": "Thirteen new runtime cases failed before the fix. In the passing suite invalid JavaScript choices, including missing, null and non-string IDs or labels, disabled the trigger. Both managed layouts preserved results with a disabled trigger or unavailable adapter.",
  "resolution": "Rechecked on main without the Changes extension or audit ADR. The host now validates JavaScript input before rendering choices.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/dec30/red.log",
    "/root/.cache/kdev-control/runs/r02/dec30/vitest.log",
    "/root/.cache/kdev-control/runs/r02/dec30/web.log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery-ts.exit",
    "/root/.cache/kdev-control/runs/r02/dec30/i18n.log",
    "/root/.cache/kdev-control/runs/r02/dec30/lint.exit",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/dec30/red.log": "07000b5ac25b5dfd6037186cb5939ec4ae932fb4a5ac60d4468824c490c3618a",
    "/root/.cache/kdev-control/runs/r02/dec30/vitest.log": "e7fed7847142207b82416775833d7c4b5a113a4f42240eef7bcaff0e59dbe46d",
    "/root/.cache/kdev-control/runs/r02/dec30/web.log": "5171c12bb087e834f28a5d30c34352045165147a3d9096b81cd5c8f3cb6fb324",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery-ts.exit": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
    "/root/.cache/kdev-control/runs/r02/dec30/i18n.log": "d25642a52501f8b2dbd304699f51f3ec0b66d12d7105426516cfaa8cb4e8ac45",
    "/root/.cache/kdev-control/runs/r02/dec30/lint.exit": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log": "79653ae672644b36c4c54b3d75f62675b72fabdef5c633ffd643c4a95cf29b7f",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/log": "f03437a9b98da0c606b90d73e7b186002d6f2680d1cbb333f4a9502e48d357f3",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/log": "08dd62b0600885eadc618b2d73387a684d75f219dcb88fac58c40af18c0a4a24",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/unavailable.png": "52ff46a347f8b3cb590ea3761d8fdde772f9521f0a3ab2310fb51474ce7418bd",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/unavailable.png": "0e04bdebad48641ede4197a06f99c2a617cd24f2d6abd08f132cf2c7b4f20e18",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/disabled.png": "ca77076d302c37236c973af329ab4ac4f868ffcd210bc32398b3293cef077026",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/disabled.png": "e6fb951b80b3cb8698fc0f0e4e7fbd7a603e7638d9e030a26fd3a9e9b60d5a62"
  },
  "verdict": "pass",
  "review": {
    "desktop/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample can still be read on older hosts.","visual_verdict":"pass","visual":"An inline status replaces the unavailable menu."},
    "phone/unavailable": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/unavailable.png","simplicity_verdict":"pass","simplicity":"The remaining sample can still be read on older hosts.","visual_verdict":"pass","visual":"An inline status replaces the unavailable menu."},
    "desktop/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/disabled.png","simplicity_verdict":"pass","simplicity":"An ambiguous list cannot open.","visual_verdict":"pass","visual":"The trigger is muted and content remains visible."},
    "phone/disabled": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/disabled.png","simplicity_verdict":"pass","simplicity":"An ambiguous list cannot open.","visual_verdict":"pass","visual":"The trigger is muted and content remains visible."}
  }
},
{
  "id": "gallery-preview",
  "attempt": 4,
  "revision": "d113f531924e89cf656c714fb88fd47a2ac63149",
  "digest": "49e7cc09f7043be7aa588f13d2b1fd678b70e58d3f402b06c20954860de109d1",
  "observed": "Chromium and mobile-chrome passed on the installed gallery. Desktop click-away preserved input focus, Escape and selection refocused the trigger, and touch targets, rotation, scrolling, Portuguese labels, theme changes, state recovery and removal passed. Reviewed both sets of captures.",
  "resolution": "Rechecked on main without the Changes extension or audit ADR. The host now validates JavaScript input before rendering choices.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/dec30/red.log",
    "/root/.cache/kdev-control/runs/r02/dec30/vitest.log",
    "/root/.cache/kdev-control/runs/r02/dec30/web.log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery-ts.exit",
    "/root/.cache/kdev-control/runs/r02/dec30/i18n.log",
    "/root/.cache/kdev-control/runs/r02/dec30/lint.exit",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/log",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/dec30/red.log": "07000b5ac25b5dfd6037186cb5939ec4ae932fb4a5ac60d4468824c490c3618a",
    "/root/.cache/kdev-control/runs/r02/dec30/vitest.log": "e7fed7847142207b82416775833d7c4b5a113a4f42240eef7bcaff0e59dbe46d",
    "/root/.cache/kdev-control/runs/r02/dec30/web.log": "5171c12bb087e834f28a5d30c34352045165147a3d9096b81cd5c8f3cb6fb324",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery-ts.exit": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
    "/root/.cache/kdev-control/runs/r02/dec30/i18n.log": "d25642a52501f8b2dbd304699f51f3ec0b66d12d7105426516cfaa8cb4e8ac45",
    "/root/.cache/kdev-control/runs/r02/dec30/lint.exit": "9a271f2a916b0b6ee6cecb2426f0b3206ef074578be55d9bc94f6f3fe3ab86aa",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log": "79653ae672644b36c4c54b3d75f62675b72fabdef5c633ffd643c4a95cf29b7f",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/log": "f03437a9b98da0c606b90d73e7b186002d6f2680d1cbb333f4a9502e48d357f3",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/log": "08dd62b0600885eadc618b2d73387a684d75f219dcb88fac58c40af18c0a4a24",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/light-results.png": "d1b36f64279c9461fcc991924cf5be831c3ff1da1379b954bdfa4e1dda88f119",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/dark-menu.png": "cdc2704568af8d4a3e0f56374a70d5bb2d35e5cb36ec412fc6d6bcd24c1383ca",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/translated-menu.png": "e75982d7dfad1cf8395255778ea5edd40dcbff1c254060374ef27265624a47db",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/loading.png": "45f3a58d70e1edc9d7888c25fdbae3af4a5663e8c331c86fcb735c3a86cc3ac9",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/empty.png": "5a71417f0f3e63baef46cc463f8ff86d5da1cceab19aa3c11d544b9b5a7e38ef",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/error.png": "0785b2691e4d3baa680d27012edfacf98c29f8a541d3085372bf77538f6514f8",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/recovered.png": "86c37ee0777aa30cd2711678292a6c4eb5c8744e7c682a4a25f073816d013541",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/dismissed.png": "86c37ee0777aa30cd2711678292a6c4eb5c8744e7c682a4a25f073816d013541",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/removed.png": "d5e3e02d3d0bdb1395582387f3982938cb730f42f2e3bdf248343962f5436d11",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/light-results.png": "e67db1f7204b00bd365f4e5bc36dd909ba7e031dd07f4e1d67103bfeb1dde4fd",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/dark-menu.png": "d0c731fa710726419cc94efb5c8b91d7b26a608ef162a0e6d288ecebc5dda2d8",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/translated-menu.png": "6bfbf26df3ff47e7157a39ab93cf7136969ca79b2b03149b86d01b4e71b0d8c3",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/loading.png": "fc81ea942eef94adb3514202e547e4821ba344995b6bbc1dca5f19e4e97381c6",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/empty.png": "76295fcd6e5aad92ce11bac5baeb879e55c96f53451c5393705868679d02a19e",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/error.png": "81ab0d999ef6a29ad9c960db134edf4dad7197af4a2938e45abc31f5991b176e",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/recovered.png": "8e70f023aec46404afa6b503b5c18af8cf87d5758bd29e365d0793af4a6c30f4",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/dismissed.png": "ffa293b502f57111808554bfc0f5c6b9f9b25852701c4dd11bcc57b686572d3d",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/removed.png": "5a4062b99b20a7929155838d49c2504ea6ced54d4c3327816dd029591aa45bd8",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/rotated.png": "61c3989fb9c29cb214c9fe1acc3c8f0df44ee9052a02973b7400f5b443ec5d60",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/scrolled.png": "be2574db2c5390b8ac9219b1c5a83f062b1edd773c117e365317b7770a98ec88",
    "/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/narrow-fine.png": "db3946f6c8fe089915f2eff60ce75bbf8b5c351f269cce85841d51161e351af9"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"Preview appears before the sample results.","visual_verdict":"pass","visual":"The heading and filenames are distinct on the light surface."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"All preview choices are available in one list.","visual_verdict":"pass","visual":"The muted Save item contrasts with the enabled choices."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese names follow the same order as the English choices.","visual_verdict":"pass","visual":"The translated choices fit within the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without hiding the menu control.","visual_verdict":"pass","visual":"The progress indicator is next to the status label."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/empty.png","simplicity_verdict":"pass","simplicity":"The empty state clearly distinguishes zero results from failure.","visual_verdict":"pass","visual":"The empty message fits without overlapping the trigger."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview stays available for recovery.","visual_verdict":"pass","visual":"The destructive alert color separates the error from results."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in place.","visual_verdict":"pass","visual":"The error disappears and filenames are visible again."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal preserves the results.","visual_verdict":"pass","visual":"The trigger and original list are visible again."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning to the workbench requires no extra cleanup.","visual_verdict":"pass","visual":"The sample destination has disappeared from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/light-results.png","simplicity_verdict":"pass","simplicity":"Preview appears before the sample results.","visual_verdict":"pass","visual":"The heading and filenames are distinct on the light surface."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"All preview choices are available in one list.","visual_verdict":"pass","visual":"The muted Save item contrasts with the enabled choices."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese names follow the same order as the English choices.","visual_verdict":"pass","visual":"The translated choices fit within the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without hiding the menu control.","visual_verdict":"pass","visual":"The progress indicator is next to the status label."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/empty.png","simplicity_verdict":"pass","simplicity":"The empty state clearly distinguishes zero results from failure.","visual_verdict":"pass","visual":"The empty message fits without overlapping the trigger."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview stays available for recovery.","visual_verdict":"pass","visual":"The destructive alert color separates the error from results."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in place.","visual_verdict":"pass","visual":"The error disappears and filenames are visible again."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal preserves the results.","visual_verdict":"pass","visual":"The trigger and original list are visible again."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning to the workbench requires no extra cleanup.","visual_verdict":"pass","visual":"The sample destination has disappeared from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/rotated.png","simplicity_verdict":"pass","simplicity":"The same choices stay available through rotation.","visual_verdict":"pass","visual":"The landscape menu stays inside the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample remains reachable.","visual_verdict":"pass","visual":"The list scrolls within the page below navigation."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/gallery/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"The preview control works in a narrow layout with a mouse.","visual_verdict":"pass","visual":"The trigger and results fit the narrow content area."}
  }
}
]
```
