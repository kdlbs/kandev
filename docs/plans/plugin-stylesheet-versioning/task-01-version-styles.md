---
id: "01-version-styles"
specification_version: 1
title: Version declared plugin styles
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements: [REQ-PLUGINS-STYLES-001]
acceptance_criteria: [AC-PLUGINS-STYLES-001.1, AC-PLUGINS-STYLES-001.2]
system_design: [../../specs/plugins/system-design/stylesheet-versioning.md]
---

# Task 01 – Version declared plugin styles

## Summary

Extend the two URL mappings together. Verify the browser uses the release's
styles on activation and startup with the same package path.

## In scope

Use the bundle version for each style, retaining declaration order, unrelated
query parameters and fragments. Extend existing unit cases before changing code.

## Out of scope

Plugin repositories, content hashes, HTTP cache policy and new UI.

## Acceptance

- Both projections agree on escaped versions, including build metadata, and preserve empty lists as omitted.
- New release CSS takes effect on activation and survives reload at the same address.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/backendapp/plugins_test.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/web/lib/plugins/active-plugin.ts",
    "apps/web/lib/plugins/active-plugin.test.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "apps/backend/cmd/plugin-fixture/fixture-package/ui/bundle.js",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/tests/plugins/plugin-stylesheet-flow.ts",
    "apps/web/e2e/tests/plugins/plugin-stylesheet.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-plugin-stylesheet.spec.ts"
  ],
  "scenarios": [
    {
      "id": "style-urls",
      "ac": ["AC-PLUGINS-STYLES-001.1", "AC-PLUGINS-STYLES-001.2"],
      "owner": "01-version-styles",
      "setup": "Use two versions with the same paths and records with multiple or absent styles.",
      "action": "Build boot and runtime URLs twice and after changing version.",
      "expected": "Ordered URLs agree, encode the version and change only on upgrade. Absent styles stay omitted.",
      "check": "Focused Go and Vitest projection assertions below",
      "surfaces": []
    },
    {
      "id": "style-upgrade",
      "ac": ["AC-PLUGINS-STYLES-001.1", "AC-PLUGINS-STYLES-001.2"],
      "owner": "01-version-styles",
      "setup": "Use two temporary fixture archives with different versions and distinguishable CSS for one visible control at the same style path.",
      "action": "Load the first release, activate the second in the same tab, then reload without clearing cache.",
      "expected": "The control adopts the new computed style. Only the current link remains and its URL survives reload.",
      "check": "Managed Playwright projects below with link href and computed style assertions",
      "surfaces": ["desktop/upgrade", "desktop/reload", "phone/upgrade", "phone/reload"]
    }
  ]
}
```

## Verification

The main risk is fixing startup alone. Observe the link and control before any
reload, then compare after reload. Capture both viewport states and review the
visible control for clipping and lost styling. Record URL and computed property
values with the test results. Use the existing fixture archive as input for
temporary variants and clean up after the flow. Run from the repository root.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/backendapp -run '^TestBootActivePlugins')
(cd apps/web && pnpm exec vitest run lib/plugins/active-plugin.test.ts)
(cd apps/web && pnpm e2e:run --project chromium tests/plugins/plugin-stylesheet.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/plugins/mobile-plugin-stylesheet.spec.ts)
git diff --check
```

## Files likely touched

The two mappings, their adjacent tests and the three browser test files in
Scenarios. Read the host, handler and fixture as integration inputs.

## Dependencies

None.

## Risks

A successful CSS response alone cannot establish that the current style won.

## Parallelism

Sequential.

## Inputs

[Requirements](../../specs/plugins/requirements/stylesheet-versioning.md)
and [release URLs](../../specs/plugins/system-design/stylesheet-versioning.md#release-urls).

## Results

The initial browser run exposed a malformed fixture manifest. The second showed
that the runner can supply an absolute link URL. The passing runs preserved the
manifest indentation and checked the URL path and query through the browser URL
parser. Both retries reused the managed build because only the test changed.

```json
[
  {
    "id": "style-urls",
    "attempt": 1,
    "revision": "0615f7a456182efd4dc89f1c698d4b9d33a55577 with worktree inputs bound by digest",
    "digest": "565ff0e7ba9048adf1f710bd553b2d0f82f358021d0bc57476e8ed14a09b5bc8",
    "verdict": "pass",
    "observed": "Focused Go tests and all eight Vitest cases passed. The frontend case failed before the URL change because both styles lacked the installed version.",
    "evidence": [
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/style-urls.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/style-urls.log": "4abb0eeb070a0f92afd7f782ca2497595f089498f67b1c70cc696e4ecf4e363b"
    }
  },
  {
    "id": "style-upgrade",
    "attempt": 1,
    "revision": "0615f7a456182efd4dc89f1c698d4b9d33a55577 with worktree inputs bound by digest",
    "digest": "565ff0e7ba9048adf1f710bd553b2d0f82f358021d0bc57476e8ed14a09b5bc8",
    "verdict": "pass",
    "observed": "One Chromium desktop and one mobile Chrome test passed. The control changed from 1px to 2px letter spacing with version 2.0.0 in the same document. Both retained one current link and 2px after reload. Captures confirm the heading is legible on both viewports.",
    "evidence": [
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop.log",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone.log",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop.log": "9c434ff6ef433c46eb25dbe50b9e93f59fae1d7196b24a62ea76c29c27126472",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone.log": "e9155e49add4e6d5861fda4ae985d16cd4f402b3ac523257065c6d9423bb08c9",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop.png": "a70e62bf43821215e1248113b34525ac4d3fb8129c4b6404b06435e6f55dba96",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone.png": "2d36b5c4ea945ec8cac7f84e67a2eff36fab55fec044f35fca6b90f2036f2f86",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade.png": "9b500938d68980583d20f790eea2c6e4712e861267af6df170db061f3bd21018",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade.png": "2313907ece0b428be643348ff78e4841546264dc646ba603f1b484c3d87a287b"
    },
    "review": {
      "desktop/upgrade": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "phone/upgrade": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      }
    }
  },
  {
    "id": "style-urls",
    "attempt": 2,
    "revision": "4f68c4f705b9df42359ae5df955cef9a9769959c with fixup inputs bound by digest",
    "digest": "621557d636ce955e72d6abd31522e94c0fe7d8ccb246bd8eec29a8891ce38abe",
    "verdict": "pass",
    "observed": "Focused Go tests and all eight Vitest cases passed. The frontend case failed before the URL change because both styles lacked the installed version.",
    "evidence": [
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/style-urls-fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/style-urls-fixup.log": "79d18dde53f26eb0d5e3db8d4b4501cb726945eb21e6703b801a376f6bf99cd4"
    },
    "resolution": "Review identified differing query key order. The extended Vitest case failed before sorting and passed afterward."
  },
  {
    "id": "style-upgrade",
    "attempt": 2,
    "revision": "4f68c4f705b9df42359ae5df955cef9a9769959c with fixup inputs bound by digest",
    "digest": "621557d636ce955e72d6abd31522e94c0fe7d8ccb246bd8eec29a8891ce38abe",
    "verdict": "pass",
    "observed": "One Chromium desktop and one mobile Chrome test passed. The control changed from 1px to 2px letter spacing with version 2.0.0 in the same document. Both retained one current link and 2px after reload. Captures confirm the heading is legible on both viewports.",
    "evidence": [
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-fixup.log",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-fixup.log",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-fixup.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-fixup.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade-fixup.png",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade-fixup.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-fixup.log": "74564a634f635a0966dc672d375ed6bb8d21d18d001bdb481660af64fc83dc3c",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-fixup.log": "446f1415ea86864411a30b25f6e5928b91e28f2e4d017b166bb7f2f97fdc3818",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-fixup.png": "a70e62bf43821215e1248113b34525ac4d3fb8129c4b6404b06435e6f55dba96",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-fixup.png": "2d36b5c4ea945ec8cac7f84e67a2eff36fab55fec044f35fca6b90f2036f2f86",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade-fixup.png": "db3a738b96b55258d466731c2520efec0df9fecca03c2b152c0491924205c756",
      "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade-fixup.png": "2313907ece0b428be643348ff78e4841546264dc646ba603f1b484c3d87a287b"
    },
    "review": {
      "desktop/upgrade": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-upgrade-fixup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "desktop/reload": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/desktop-fixup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "phone/upgrade": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-upgrade-fixup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      },
      "phone/reload": {
        "capture": "/root/.cache/kdev-control/runs/plugin-stylesheet-versioning/phone-fixup.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The existing settings hierarchy identifies the plugin and provides access to its controls.",
        "visual": "The fixture heading uses the new spacing and is legible at the tested width."
      }
    },
    "resolution": "Both managed browser scenarios passed again on the fixup build."
  }
]
```
