---
id: "03-independent-example"
specification_version: 1
title: "Prove the independent example against the same host"
status: done
wave: 3
depends_on: ["01-menu-contract", "02-gallery"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-UI-KIT-001
system_design:
  - ../../specs/plugins/system-design/ui-kit.md
acceptance_criteria:
  - AC-PLUGINS-UI-KIT-001.2
  - AC-PLUGINS-UI-KIT-001.3
  - AC-PLUGINS-UI-KIT-001.4
---

# Task 03 Prove the independent example against the same host

## Summary

Deliver a separate forkable plugin and verify it independently. Reuse the host browser journey without copying host code.

## In scope

Use the separate local Git repository with its own owner ID, manifest,
sample data, catalogs, lock and build scripts. Record local path and immutable Git
revision. Build from a clean clone outside the workspace. Use an exact SDK
candidate from the packed npm archive until Stable is available. Record
archive integrity and package origin. Require the verified public SDK and
resolved host floor for release instructions. Document the example link and
fork, build, install, enable and remove steps in the example README.
Use the external archive option defined in 02. Do not copy its source here.

## Out of scope

No new host permissions, release stamping, marketplace publication or audit.

## Acceptance

- A fresh checkout builds without a sibling Kandev tree or bundled host runtimes.
- Installed independent package passes both journeys. Verify no sample navigation before install and after removal.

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
      "id": "external-preview",
      "owner": "03-independent-example",
      "ac": [
        "AC-PLUGINS-UI-KIT-001.2",
        "AC-PLUGINS-UI-KIT-001.3",
        "AC-PLUGINS-UI-KIT-001.4"
      ],
      "setup": "Clone the local example revision, install its locked dependencies and build in isolation. Record clean host navigation before installing only its archive.",
      "action": "Open from main navigation. Tab, Enter, arrow past disabled, Escape, reopen and select. Tap near both edges, rotate with menu open, scroll to the final row. Switch light to dark while mounted. Verify English to pt-pt on the mounted control in Vitest and reload the installed page with the Portuguese locale. Select loading, empty, error and Retry. Leave, uninstall and revisit navigation.",
      "expected": "Named menu, disabled skipped, no event on dismissal, one event per choice, visible focus returns, translated labels retain state, readable icon and status, Retry restores results. No overflow or clipped targets, no remaining link or changed task. Independent build has no private imports and runs under its own ID.",
      "check": "Run both managed projects below. Inspect roles, activeElement, callback counts, styles, bounds and edge hits at desktop, Pixel 5, landscape, 639/640 and 767/768px including fine pointer. Check 28px desktop and 44px phone/coarse targets, internal scroll and safe area. Compare captures with previews. Retain repository revision, dependency tree, build import graph, SDK and plugin archive SHA256 and installed ID.",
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
        "desktop/narrow-fine",
        "desktop/native",
        "phone/native"
      ],
      "cadence": "integrated",
      "verification_kind": "local"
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
set -eu
: "${EXAMPLE_URL:?local repository}" "${EXAMPLE_SHA:?full revision}"
work=$(mktemp -d)
git clone "$EXAMPLE_URL" "$work/example"
(cd "$work/example" && git checkout --detach "$EXAMPLE_SHA" && test "$(git rev-parse HEAD)" = "$EXAMPLE_SHA" && npm ci && npm ls --all && npm run typecheck && npm run build && npm run package)
export KANDEV_UI_KIT_ARCHIVE="$work/example/dist/plugin.tar.gz"
test -s "$KANDEV_UI_KIT_ARCHIVE"
sha256sum "$KANDEV_UI_KIT_ARCHIVE"
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/plugins/ui-kit.spec.ts)
(cd apps/web && pnpm e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/plugins/mobile-ui-kit.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

External manifest.yaml, package.json, package-lock.json, src/index.ts, build and package scripts and README.md. Retain external hashes in proof. Host paths are read-only inputs.

## Dependencies

01-menu-contract, 02-gallery.

## Risks

No external publication authority is implied. Hosted verification remains an open follow-up per the plan. Reject a fallback to the gallery by verifying the installed owner and sample content.

## Parallelism

Sequential.

## Inputs

Use the linked design and the paths in Scenarios. Keep new runtime inputs
in sync with the manifest before collecting proof.

## Results

A separate local checkout built its own reports plugin with the locked packed SDK. Both managed browser projects installed that archive and exercised its own route, preview choices, localized labels, retry and removal. No hosted or release proof.

Follow-up verification

Desktop click-away now focuses the neighboring field and accepts typed text. Escape and keyboard selection restore trigger focus. Phone touch selection and rotation passed. The clean local Reports rebuild matched the previously tested archive byte for byte. Hosted proof remains open.
On merged host commit `18d634fa8f5cfd9cce0d309194949c32a18fa346`, the clean local Reports checkout at `8335aed6ba9b4bb6670b9b66de1310d53f2bb7f8` passed dependency install/listing, typecheck, build and package verification against SDK 0.11.0. Both managed Reports journeys passed. SDK archive SHA-256 is `4f99b77feddaa893e8a27a375685773248eb44f13a437fdc6b77d35796c9e071`; Reports archive SHA-256 is `082526d703f1b7429141f4e54e1c172b10dde147aa76d0b5e926500afb1bce39`. Hosted verification remains open.

A clean local checkout of Reports at 334520dfa0908fe584330167d3ce06723075ce21 built and verified its archive with the locked candidate. Only TypeScript and the SDK appeared in the npm dependency tree. Chromium and mobile-chrome both installed ui-kit-reports, exercised preview, focus, localization, recovery and removal, and passed. Reviewed desktop and phone captures. Hosted source verification remains open.

```json
[
{
  "id": "external-preview",
  "attempt": 1,
  "revision": "1640bbdc1d42d7e0d140f798ecfdefab5065ab3f + working tree",
  "digest": "6b903d3226a1f0af32c76be5ab6f9f6691c858e557cb75578e74b0e2a3166381",
  "observed": "A separate local checkout built its own reports plugin with the locked packed SDK. Both managed browser projects installed that archive and exercised its own route, preview choices, localized labels, retry and removal. No hosted or release proof.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/independent/desktop/log",
    "/root/.cache/kdev-control/runs/r02/independent/phone/log",
    "/root/.cache/kdev-control/runs/r02/external-build",
    "/root/.cache/kdev-control/runs/r02/external-proof"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/independent/desktop/log": "94fc8d4692e222b77483213a2c6979966e7f90e69312276d6b69d3f9ad891447",
    "/root/.cache/kdev-control/runs/r02/independent/phone/log": "dfcc0b989525eed8e58fd2cc64cfd09b142f9d9765703a42828ee80e74f529a7",
    "/root/.cache/kdev-control/runs/r02/external-build": "5b294c85ecd8f9fad36e721cfe6959a275dde49ad8f6628b306331c0805abff6",
    "/root/.cache/kdev-control/runs/r02/external-proof": "453dd89e7bd82de642d360babdb99915a62665b68cfb1174bbac1d8887390d48",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/light-results.png": "570e034a590bb7db9d3cced43887df3d132babe6274aaf46ce6cdd24d3331e8c",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/dark-menu.png": "bd7ff872734fa19c2eef279e6a19f7801c9bb1340c7ef84f82987d064bc7bc3c",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/translated-menu.png": "9ff9fd25354a7efcff39b9f20d55cbe668127c5383f57856f3da30132e26a415",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/loading.png": "8dc95f6190e29f1ccf0f825262d74f56985f9c31ae044db2e174ba7b5ad1fa63",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/empty.png": "4f80db24f0bbb6df2e30c397a28928ad97821be78f6c3572b7013ab3aa79c698",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/error.png": "f60c7cf6e4a4154b8d0501b1aa12fc907dc66531ac00397a051ae6a1d8d784a2",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/recovered.png": "ef6efac52817fed1d79843ee276cd79525aefe11e9db6c97da483ef4e81f98bb",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/dismissed.png": "ef6efac52817fed1d79843ee276cd79525aefe11e9db6c97da483ef4e81f98bb",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/independent/phone/light-results.png": "3313492992657db86416848070a57e7e2370fae11c416a496ad9d0c18abcd2a4",
    "/root/.cache/kdev-control/runs/r02/independent/phone/dark-menu.png": "8b250c5515b563ad077477012ba07bae8591a1348e0e2395e161ed97f1b55423",
    "/root/.cache/kdev-control/runs/r02/independent/phone/translated-menu.png": "427cad4a1f8666ae1e1100b8251749bfe17f72eaf52dc63cb8a30375e33a202c",
    "/root/.cache/kdev-control/runs/r02/independent/phone/loading.png": "f04b2052e74cff31ebe52651ffd21003807c7bf5c875c1177c9d2eac68371bce",
    "/root/.cache/kdev-control/runs/r02/independent/phone/empty.png": "575ba0f5bf648cb4e0166e20c120d7e059dd7a0525358b7f82cd0cd066c19644",
    "/root/.cache/kdev-control/runs/r02/independent/phone/error.png": "ea26881cffb3262f2bd7ba82d9e10fe62cb200dd0646d45b29a113e58c2b421f",
    "/root/.cache/kdev-control/runs/r02/independent/phone/recovered.png": "e9a8ec6ab16b6f15a3efd872e525ea9ca79c24d01c8c38f428f716d79565ecab",
    "/root/.cache/kdev-control/runs/r02/independent/phone/dismissed.png": "7c1843fdb191709c60abd6c2943c8c7351375ab47d496d38be08e9c5cfbb6ed8",
    "/root/.cache/kdev-control/runs/r02/independent/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/independent/phone/rotated.png": "6456c6d88b53bb88a1a95d6f9361ce1fa5b2735afd5e6fe13ab8ab35012da63a",
    "/root/.cache/kdev-control/runs/r02/independent/phone/scrolled.png": "53fa65136f7df6c8c34507b3a6d270e5f921e9492e68c03a6ea8b9d302bd79e2",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/narrow-fine.png": "8213473f48c8039e4e1343ac617999a5acdc0cc9e2adf874199b527b83ed1816",
    "/root/.cache/kdev-control/runs/r02/independent/desktop/native.png": "34ba31fce5d03c73ff10e74d93f9418a0e46ee4f3871a9067b2bfaee655f2907",
    "/root/.cache/kdev-control/runs/r02/independent/phone/native.png": "ffed761b30efcc9e4b2e502200a1bde4457066074adadae07bd6662317d53104"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."},
    "desktop/native": {"capture":"/root/.cache/kdev-control/runs/r02/independent/desktop/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."},
    "phone/native": {"capture":"/root/.cache/kdev-control/runs/r02/independent/phone/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."}
  }
},
{
  "id": "external-preview",
  "attempt": 2,
  "resolution": "Allowed desktop pointer events outside the menu and checked focus and touch behavior again.",
  "revision": "3fe3d86ae6f74fa0b7e3b21bcf4c77b993275179 + working tree",
  "digest": "9cbed1ae7241956d00f0114c18e4e6a9374cbfb0c86d059aa674067485ed9c61",
  "observed": "Desktop click-away now focuses the neighboring field and accepts typed text. Escape and keyboard selection restore trigger focus. Phone touch selection and rotation passed. The clean local Reports rebuild matched the previously tested archive byte for byte. Hosted proof remains open.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log",
    "/root/.cache/kdev-control/runs/r02/focus-red/context",
    "/root/.cache/kdev-control/runs/r02/focus-build",
    "/root/.cache/kdev-control/runs/r02/external-proof"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/log": "7f3a46edecfefa16f229d3a6c8b326885ea46bb4af9eb5931c8c1bb60eb7124f",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/log": "5d41aff6e6b317bc992d35de8c575705e0c4b6b52a1519edfb402c34564da0ee",
    "/root/.cache/kdev-control/runs/r02/focus-red/desktop/log": "96e72ffa426616495c160f6f64e43b35f237b556d08ecc14d72a4a7a14b69c0b",
    "/root/.cache/kdev-control/runs/r02/focus-red/context": "4b857b213579d4fb521b314227a92312769019b8bf2e21bdc52921575121492e",
    "/root/.cache/kdev-control/runs/r02/focus-build": "888e794fa735af69bea4a7bb9e8f4f292d1202dc72e09480bbcae2ba8fc2710e",
    "/root/.cache/kdev-control/runs/r02/external-proof": "453dd89e7bd82de642d360babdb99915a62665b68cfb1174bbac1d8887390d48",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/light-results.png": "570e034a590bb7db9d3cced43887df3d132babe6274aaf46ce6cdd24d3331e8c",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dark-menu.png": "d9f114a1402466ecf5af41ccacea8f540330e7afadf48f43934f79d67ebff722",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/translated-menu.png": "6909adbe9c4300595c285388ef9c6f2cc3e3d9f5c1bb7b40499636ab5c2e06cb",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/loading.png": "7fd0d46d1e1092780e21d06768f900a9c62551f7bf9f5aa6213e7890db80ac36",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/empty.png": "dbe4f15e60cad6e46c91ab581553519ee87e74e8b595ae7e1d7128c6c677f310",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/error.png": "3c47625d7d82e66453941929480d025fdc133dfa8f142ab1e1012dffd71eb2d2",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/recovered.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dismissed.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/light-results.png": "3313492992657db86416848070a57e7e2370fae11c416a496ad9d0c18abcd2a4",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/dark-menu.png": "8b250c5515b563ad077477012ba07bae8591a1348e0e2395e161ed97f1b55423",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/translated-menu.png": "427cad4a1f8666ae1e1100b8251749bfe17f72eaf52dc63cb8a30375e33a202c",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/loading.png": "f04b2052e74cff31ebe52651ffd21003807c7bf5c875c1177c9d2eac68371bce",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/empty.png": "575ba0f5bf648cb4e0166e20c120d7e059dd7a0525358b7f82cd0cd066c19644",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/error.png": "ea26881cffb3262f2bd7ba82d9e10fe62cb200dd0646d45b29a113e58c2b421f",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/recovered.png": "e9a8ec6ab16b6f15a3efd872e525ea9ca79c24d01c8c38f428f716d79565ecab",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/dismissed.png": "7c1843fdb191709c60abd6c2943c8c7351375ab47d496d38be08e9c5cfbb6ed8",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/rotated.png": "6456c6d88b53bb88a1a95d6f9361ce1fa5b2735afd5e6fe13ab8ab35012da63a",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/scrolled.png": "53fa65136f7df6c8c34507b3a6d270e5f921e9492e68c03a6ea8b9d302bd79e2",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/narrow-fine.png": "8213473f48c8039e4e1343ac617999a5acdc0cc9e2adf874199b527b83ed1816",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/native.png": "34ba31fce5d03c73ff10e74d93f9418a0e46ee4f3871a9067b2bfaee655f2907",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/native.png": "ffed761b30efcc9e4b2e502200a1bde4457066074adadae07bd6662317d53104"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."},
    "desktop/native": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."},
    "phone/native": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."}
  }
},
{
  "id": "external-preview",
  "attempt": 3,
  "revision": "18d634fa8f5cfd9cce0d309194949c32a18fa346",
  "digest": "f5708c7ba2a355b0e95bb40260f24ad958fc51b4e731e82fd0d33e82ee7520b6",
  "observed": "A fresh local Reports checkout at 8335aed6 used the packed 0.11.0 SDK candidate; install, dependency listing, typecheck, build and package verification passed after building plugin-pack from the merged backend. Desktop and mobile managed journeys passed. Existing visual captures remain applicable; hosted proof remains open.",
  "resolution": "The published #6240 base changed apps/packages/plugin-sdk/sdk-release.json, which is an input to these work orders. Refreshed the packed candidate and affected checks on merged commit 18d634fa8f5cfd9cce0d309194949c32a18fa346; no UI rendering input changed.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-candidate.json",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk/kdlbs-plugin-sdk-0.11.0.tgz",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-clone.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-build.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-package.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-current-proof.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/package-lock.json",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/src/index.ts",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/manifest.yaml",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/dist/stage/ui/bundle.js",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/dist/plugin.tar.gz",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-desktop.log",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-phone.log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk-candidate.json": "eef9cbb788b62fc5b9c95f8f691bfdfb81d9ef1b8409236cbad856a4baa155b9",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/sdk/kdlbs-plugin-sdk-0.11.0.tgz": "4f99b77feddaa893e8a27a375685773248eb44f13a437fdc6b77d35796c9e071",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-clone.log": "44e4ca2607a087fadb4e9052d1edee9e5f6330f3079eb894083d745f81fc11cd",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-build.log": "3a3212258b6347fbde432a51cb8091c9d82ea72e10e573547f0d975b438387b0",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-package.log": "1707e1ab9b2fd95e0f6df1062dc171586deffd10c123c339f76ba4960a5682e8",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-current-proof.log": "4685c8a36006e2437878726781b54bf6dccbc9e4851c9b600c70747cddcd7cf0",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/package-lock.json": "63ae2652399ae50b9aff77bbae78c365ee42a458aa5bf714b1d0d675d28d18e8",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/src/index.ts": "66dbe476a0503b4fb8169dc84572cc23228359c75b2239a999c1932ff5319fdf",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/manifest.yaml": "676c205011ee15bba4c704e76a9bc3374e282f7332908cc480c1377da1c439c5",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/dist/stage/ui/bundle.js": "64fd21840802749f86765ed4b9c352a21fe49a19cb9b5b482eea89e608343a41",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports/dist/plugin.tar.gz": "082526d703f1b7429141f4e54e1c172b10dde147aa76d0b5e926500afb1bce39",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-desktop.log": "e8a6e4abcca2d844cd00b928e2642484a71d23f5db8e7693a16ddf052e175207",
    "/root/.cache/kdev-control/runs/r02/refresh-bda9-18d634fa8f5cfd9cce0d309194949c32a18fa346/reports-phone.log": "facb0a2eef88f574d4eec637b88270970c1f43fa7b0a23721cb8283b66ff013e",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/light-results.png": "570e034a590bb7db9d3cced43887df3d132babe6274aaf46ce6cdd24d3331e8c",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dark-menu.png": "d9f114a1402466ecf5af41ccacea8f540330e7afadf48f43934f79d67ebff722",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/translated-menu.png": "6909adbe9c4300595c285388ef9c6f2cc3e3d9f5c1bb7b40499636ab5c2e06cb",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/loading.png": "7fd0d46d1e1092780e21d06768f900a9c62551f7bf9f5aa6213e7890db80ac36",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/empty.png": "dbe4f15e60cad6e46c91ab581553519ee87e74e8b595ae7e1d7128c6c677f310",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/error.png": "3c47625d7d82e66453941929480d025fdc133dfa8f142ab1e1012dffd71eb2d2",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/recovered.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dismissed.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/removed.png": "7dfdf6d80ab4e06280c54c436f573b86685acdadc32225f62961abc715456c95",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/light-results.png": "3313492992657db86416848070a57e7e2370fae11c416a496ad9d0c18abcd2a4",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/dark-menu.png": "8b250c5515b563ad077477012ba07bae8591a1348e0e2395e161ed97f1b55423",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/translated-menu.png": "427cad4a1f8666ae1e1100b8251749bfe17f72eaf52dc63cb8a30375e33a202c",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/loading.png": "f04b2052e74cff31ebe52651ffd21003807c7bf5c875c1177c9d2eac68371bce",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/empty.png": "575ba0f5bf648cb4e0166e20c120d7e059dd7a0525358b7f82cd0cd066c19644",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/error.png": "ea26881cffb3262f2bd7ba82d9e10fe62cb200dd0646d45b29a113e58c2b421f",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/recovered.png": "e9a8ec6ab16b6f15a3efd872e525ea9ca79c24d01c8c38f428f716d79565ecab",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/dismissed.png": "7c1843fdb191709c60abd6c2943c8c7351375ab47d496d38be08e9c5cfbb6ed8",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/removed.png": "54cc4153bafb0f860c4524eddf52afd9a4e653032189d100679f7cc0a3b9f466",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/rotated.png": "6456c6d88b53bb88a1a95d6f9361ce1fa5b2735afd5e6fe13ab8ab35012da63a",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/scrolled.png": "53fa65136f7df6c8c34507b3a6d270e5f921e9492e68c03a6ea8b9d302bd79e2",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/narrow-fine.png": "8213473f48c8039e4e1343ac617999a5acdc0cc9e2adf874199b527b83ed1816",
    "/root/.cache/kdev-control/runs/r02/focus-reports/desktop/native.png": "34ba31fce5d03c73ff10e74d93f9418a0e46ee4f3871a9067b2bfaee655f2907",
    "/root/.cache/kdev-control/runs/r02/focus-reports/phone/native.png": "ffed761b30efcc9e4b2e502200a1bde4457066074adadae07bd6662317d53104"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/light-results.png","simplicity_verdict":"pass","simplicity":"The preview action precedes the sample list.","visual_verdict":"pass","visual":"The heading and secondary rows are distinct on the light background."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"A single list presents the available choices.","visual_verdict":"pass","visual":"The disabled Save row is muted and choices remain legible on dark surfaces."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese action names identify the same choices.","visual_verdict":"pass","visual":"The longer translated labels fit inside the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without losing Preview.","visual_verdict":"pass","visual":"The progress indicator and label are visible."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/empty.png","simplicity_verdict":"pass","simplicity":"No results is distinct from failure.","visual_verdict":"pass","visual":"The empty label fits without competing rows."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview remains reachable after failure.","visual_verdict":"pass","visual":"The failure is visually distinct from list content."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in the same page.","visual_verdict":"pass","visual":"The failure message clears and the list is visible."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal leaves the original rows in place.","visual_verdict":"pass","visual":"The menu no longer obscures the list."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning home requires no cleanup action.","visual_verdict":"pass","visual":"The sample destination is gone from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/rotated.png","simplicity_verdict":"pass","simplicity":"Rotation preserves the open choice list.","visual_verdict":"pass","visual":"The landscape menu stays within the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample can be reached in the body.","visual_verdict":"pass","visual":"Navigation stays above the list and the last row is visible."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"A fine pointer can use the phone layout.","visual_verdict":"pass","visual":"The trigger and list fit the narrow content area."},
    "desktop/native": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/desktop/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."},
    "phone/native": {"capture":"/root/.cache/kdev-control/runs/r02/focus-reports/phone/native.png","simplicity_verdict":"pass","simplicity":"The ordinary workbench opens without setup.","visual_verdict":"pass","visual":"The navigation has no sample entry."}
  }
},
{
  "id": "external-preview",
  "attempt": 4,
  "revision": "d113f531924e89cf656c714fb88fd47a2ac63149",
  "digest": "aacff401d2b52ffd7cb81c05532d3f001fc1cb358c7e072f82d074a54d2b85ce",
  "observed": "A clean local checkout of Reports at 334520dfa0908fe584330167d3ce06723075ce21 built and verified its archive with the locked candidate. Only TypeScript and the SDK appeared in the npm dependency tree. Chromium and mobile-chrome both installed ui-kit-reports, exercised preview, focus, localization, recovery and removal, and passed. Reviewed desktop and phone captures. Hosted source verification remains open.",
  "resolution": "Rechecked on main without the Changes extension or audit ADR. The host now validates JavaScript input before rendering choices.",
  "evidence": [
    "/root/.cache/kdev-control/runs/r02/dec30/build.log",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/log",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/log",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log"
  ],
  "sha256": {
    "/root/.cache/kdev-control/runs/r02/dec30/build.log": "253762f8dfc434cdf7113474f20beac0f8b4f3240bf6282bc9287e72dc5dcf1c",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/log": "199024649aa727b6f5c3872b15024554f6c4863b7e1a3f390dc825f13ae38f33",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/log": "174c34750001b2c8c7005450f69cfe1ea740f43c6fef460ef8597bdc4b558b6e",
    "/root/.cache/kdev-control/runs/r02/dec30/doccheck.log": "79653ae672644b36c4c54b3d75f62675b72fabdef5c633ffd643c4a95cf29b7f",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/light-results.png": "570e034a590bb7db9d3cced43887df3d132babe6274aaf46ce6cdd24d3331e8c",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/dark-menu.png": "d9f114a1402466ecf5af41ccacea8f540330e7afadf48f43934f79d67ebff722",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/translated-menu.png": "6909adbe9c4300595c285388ef9c6f2cc3e3d9f5c1bb7b40499636ab5c2e06cb",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/loading.png": "7fd0d46d1e1092780e21d06768f900a9c62551f7bf9f5aa6213e7890db80ac36",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/empty.png": "dbe4f15e60cad6e46c91ab581553519ee87e74e8b595ae7e1d7128c6c677f310",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/error.png": "3c47625d7d82e66453941929480d025fdc133dfa8f142ab1e1012dffd71eb2d2",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/recovered.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/dismissed.png": "51136f8a0f8cc4c1dc6919aae1f2167ed7406048df98b90390f6f53a797f8e75",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/removed.png": "d5e3e02d3d0bdb1395582387f3982938cb730f42f2e3bdf248343962f5436d11",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/light-results.png": "3313492992657db86416848070a57e7e2370fae11c416a496ad9d0c18abcd2a4",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/dark-menu.png": "8b250c5515b563ad077477012ba07bae8591a1348e0e2395e161ed97f1b55423",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/translated-menu.png": "427cad4a1f8666ae1e1100b8251749bfe17f72eaf52dc63cb8a30375e33a202c",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/loading.png": "f04b2052e74cff31ebe52651ffd21003807c7bf5c875c1177c9d2eac68371bce",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/empty.png": "575ba0f5bf648cb4e0166e20c120d7e059dd7a0525358b7f82cd0cd066c19644",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/error.png": "ea26881cffb3262f2bd7ba82d9e10fe62cb200dd0646d45b29a113e58c2b421f",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/recovered.png": "e9a8ec6ab16b6f15a3efd872e525ea9ca79c24d01c8c38f428f716d79565ecab",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/dismissed.png": "065f406485c05358e006584fd1d3975655928106990eb135501fad33ffdbc831",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/removed.png": "5a4062b99b20a7929155838d49c2504ea6ced54d4c3327816dd029591aa45bd8",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/rotated.png": "6456c6d88b53bb88a1a95d6f9361ce1fa5b2735afd5e6fe13ab8ab35012da63a",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/scrolled.png": "53fa65136f7df6c8c34507b3a6d270e5f921e9492e68c03a6ea8b9d302bd79e2",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/narrow-fine.png": "8213473f48c8039e4e1343ac617999a5acdc0cc9e2adf874199b527b83ed1816",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/native.png": "7d15c95a31de65c09da205a02cdbff07ef1aca400b132a7aee240ab92d9a7f7c",
    "/root/.cache/kdev-control/runs/r02/dec30/reports/phone/native.png": "234c1e794566c4e04280603e6ad0521391cf8dd29a39854091ca807da7a8a05a"
  },
  "verdict": "pass",
  "review": {
    "desktop/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/light-results.png","simplicity_verdict":"pass","simplicity":"Preview appears before the sample results.","visual_verdict":"pass","visual":"The heading and filenames are distinct on the light surface."},
    "desktop/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/dark-menu.png","simplicity_verdict":"pass","simplicity":"All preview choices are available in one list.","visual_verdict":"pass","visual":"The muted Save item contrasts with the enabled choices."},
    "desktop/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese names follow the same order as the English choices.","visual_verdict":"pass","visual":"The translated choices fit within the menu."},
    "desktop/loading": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without hiding the menu control.","visual_verdict":"pass","visual":"The progress indicator is next to the status label."},
    "desktop/empty": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/empty.png","simplicity_verdict":"pass","simplicity":"The empty state clearly distinguishes zero results from failure.","visual_verdict":"pass","visual":"The empty message fits without overlapping the trigger."},
    "desktop/error": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/error.png","simplicity_verdict":"pass","simplicity":"Preview stays available for recovery.","visual_verdict":"pass","visual":"The destructive alert color separates the error from results."},
    "desktop/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in place.","visual_verdict":"pass","visual":"The error disappears and filenames are visible again."},
    "desktop/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal preserves the results.","visual_verdict":"pass","visual":"The trigger and original list are visible again."},
    "desktop/removed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/removed.png","simplicity_verdict":"pass","simplicity":"Returning to the workbench requires no extra cleanup.","visual_verdict":"pass","visual":"The sample destination has disappeared from navigation."},
    "phone/light-results": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/light-results.png","simplicity_verdict":"pass","simplicity":"Preview appears before the sample results.","visual_verdict":"pass","visual":"The heading and filenames are distinct on the light surface."},
    "phone/dark-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/dark-menu.png","simplicity_verdict":"pass","simplicity":"All preview choices are available in one list.","visual_verdict":"pass","visual":"The muted Save item contrasts with the enabled choices."},
    "phone/translated-menu": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/translated-menu.png","simplicity_verdict":"pass","simplicity":"Portuguese names follow the same order as the English choices.","visual_verdict":"pass","visual":"The translated choices fit within the menu."},
    "phone/loading": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/loading.png","simplicity_verdict":"pass","simplicity":"Loading replaces the list without hiding the menu control.","visual_verdict":"pass","visual":"The progress indicator is next to the status label."},
    "phone/empty": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/empty.png","simplicity_verdict":"pass","simplicity":"The empty state clearly distinguishes zero results from failure.","visual_verdict":"pass","visual":"The empty message fits without overlapping the trigger."},
    "phone/error": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/error.png","simplicity_verdict":"pass","simplicity":"Preview stays available for recovery.","visual_verdict":"pass","visual":"The destructive alert color separates the error from results."},
    "phone/recovered": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/recovered.png","simplicity_verdict":"pass","simplicity":"Retry returns to results in place.","visual_verdict":"pass","visual":"The error disappears and filenames are visible again."},
    "phone/dismissed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/dismissed.png","simplicity_verdict":"pass","simplicity":"Dismissal preserves the results.","visual_verdict":"pass","visual":"The trigger and original list are visible again."},
    "phone/removed": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/removed.png","simplicity_verdict":"pass","simplicity":"Returning to the workbench requires no extra cleanup.","visual_verdict":"pass","visual":"The sample destination has disappeared from navigation."},
    "phone/rotated": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/rotated.png","simplicity_verdict":"pass","simplicity":"The same choices stay available through rotation.","visual_verdict":"pass","visual":"The landscape menu stays inside the viewport."},
    "phone/scrolled": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/scrolled.png","simplicity_verdict":"pass","simplicity":"The last sample remains reachable.","visual_verdict":"pass","visual":"The list scrolls within the page below navigation."},
    "desktop/narrow-fine": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/narrow-fine.png","simplicity_verdict":"pass","simplicity":"The preview control works in a narrow layout with a mouse.","visual_verdict":"pass","visual":"The trigger and results fit the narrow content area."},
    "desktop/native": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/desktop/native.png","simplicity_verdict":"pass","simplicity":"No sample setup interrupts the workbench.","visual_verdict":"pass","visual":"The sidebar has no gallery or Reports entry before installation."},
    "phone/native": {"capture":"/root/.cache/kdev-control/runs/r02/dec30/reports/phone/native.png","simplicity_verdict":"pass","simplicity":"No sample setup interrupts the workbench.","visual_verdict":"pass","visual":"The sidebar has no gallery or Reports entry before installation."}
  }
}
]
```
