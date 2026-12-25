---
id: "01-render"
specification_version: 1
title: "Bound local PDF rendering"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PDF-VIEWER-001
acceptance_criteria:
  - AC-PLUGINS-PDF-VIEWER-001.1
  - AC-PLUGINS-PDF-VIEWER-001.2
  - AC-PLUGINS-PDF-VIEWER-001.3
  - AC-PLUGINS-PDF-VIEWER-001.4
system_design:
  - ../../specs/plugins/system-design/pdf-viewer.md
---

# Task 01: Bound local PDF rendering

## Summary

Prove that the pinned PDF.js worker can render an admitted document locally
under the host budget. This order has no user interface. Its test harness
uses an offscreen canvas and a real browser worker.

## In scope

- Prepare the dedicated plugin checkout from the official template. Follow
  its instructions for dependency pins. Check host and SDK prerequisites.
- Build the display library, worker and required local assets. Preserve licenses.
- Implement generation-scoped loading, page jobs, bounds, typed failures and
  idempotent disposal. Generate small deterministic fixtures in tests.

## Out of scope

Registration, controls, host installation and public distribution.

## Acceptance

1. A real worker renders the expected pixels without detaching the input or loading document URLs.
2. Measured allocations and timeouts enforce the design limits before over-allocation.
3. Disposed jobs cannot publish or prevent a new document from opening.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/components/task/plugin-file-preview.tsx",
    ".tmp/pdf-viewer/render.sha256"
  ],
  "scenarios": [
    {
      "id": "local-document",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.1",
        "AC-PLUGINS-PDF-VIEWER-001.2"
      ],
      "owner": "01-render",
      "setup": "Serve packaged library assets to a local Chromium harness with a three-page PDF containing a link and a form.",
      "action": "Load the admitted bytes, render page one offscreen and attempt to activate the document action.",
      "expected": "Page count is three, pixels match the fixture, source digest and length are unchanged and only local package assets load.",
      "check": "node --test tests/document.test.js / local document. Record worker identity, network allowlist, pixel sample, storage and console checks.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "bounds",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.3"
      ],
      "owner": "01-render",
      "setup": "Use damaged, locked, oversized, extreme-image and long PDFs. Block worker loading and stall a page job separately.",
      "action": "Run each through the loader and open a good document after each failure.",
      "expected": "Distinct failure codes, no password callback UI or automatic retry, no over-budget canvas and one successful fresh load.",
      "check": "node --test tests/document.test.js / bounded failures. Record deadline, peak accounted bytes and allocation refusals.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "dispose",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.4"
      ],
      "owner": "01-render",
      "setup": "Delay the read, worker startup and first render in separate runs.",
      "action": "Dispose twice, mount a second generation and release the first completion.",
      "expected": "Only the second generation publishes pixels. No old worker, timer or render remains.",
      "check": "node --test tests/document.test.js / dispose during rendering. Capture generation events and live resource counts.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the host root after the plugin checkout is ready. Ensure the
template's Playwright Chromium is available. The plugin build script must
support building the worker and test entry independently of the reader.

```bash
set -eu
export PDF_PLUGIN="${PDF_PLUGIN:-$PWD/../kandev-plugin-pdf}"
mkdir -p .tmp/pdf-viewer
systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 --quiet bash -ec '
  cd "$PDF_PLUGIN"
  npm ci --ignore-scripts
  node scripts/build-ui.mjs --renderer
  node --test tests/document.test.js
'
(cd "$PDF_PLUGIN" && sha256sum package.json package-lock.json scripts/build-ui.mjs src/document.js tests/document.test.js tests/fixtures.mjs) > .tmp/pdf-viewer/render.sha256
```

The main risk is an image that expands beyond the budget before a canvas
check. Measure source copies, decoder limits and graphics allocation requests
on both sides of the limit. Test a stalled worker against the ten-second
deadline. Record the test output, request trace and observed peak. A missing
image on a purportedly successful page fails the check. If decoding cannot
be bounded, stop this order and document the limitation.

## Files likely touched

In the plugin repository, `package.json`, `package-lock.json`,
`scripts/build-ui.mjs`, `src/document.js`, `tests/document.test.js`
and `tests/fixtures.mjs`. Include any additional implementation inputs in
the digest before collecting evidence.

## Dependencies

None. Requires a separate plugin checkout with template tools.

## Risks

Worker and library versions must match. A mock worker can hide wrong asset paths.

## Parallelism

Sequential.

## Inputs

Use the [design](../../specs/plugins/system-design/pdf-viewer.md), the
[plan](plan.md), the template's `recipes/file-viewer/register.test.js`
and the STL plugin's `scripts/build-ui.mjs` as references.

## Results

```json
[
  {
    "id": "local-document",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "pre-implementation",
    "observed": "node --test tests/document.test.js failed to import the missing renderer.",
    "evidence": [
      ".tmp/pdf-viewer/red-render.txt",
      ".tmp/pdf-viewer/render3.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/red-render.txt": "cbf2678af409b29e26d052460ba528699f44e70db15acc89103c665d672a4ade",
      ".tmp/pdf-viewer/render3.log": "c8b37122f792ccf41bb67f4ce2ed232d588a13be1af026df3487cb30841542d2"
    },
    "verdict": "fail"
  },
  {
    "id": "local-document",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "20df32d6557f696fcf7a9c05df69846339b1bf45602d140db1a0e86300ece6fe",
    "observed": "A real module worker rendered three pages' metadata and the expected blue sample on page one. Original bytes remained intact and storage stayed empty.",
    "evidence": [
      ".tmp/pdf-viewer/render-initial.txt",
      ".tmp/pdf-viewer/render-initial.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-initial.txt": "4f0975ff726d2a403d4e1425e8df2b57f0fa94e8bca5dfbf4ae42b0ba429af42",
      ".tmp/pdf-viewer/render-initial.sha256": "25803f9a7cd34b03965e2c5b2df47848a011d92652b2cf3d91e7accddc79a896"
    },
    "verdict": "pass",
    "resolution": "Built the worker bundle, preserved typed errors and detected partial operator streams. Ran the complete Verification block with Chromium 149 via PDF_TEST_CHROMIUM."
  },
  {
    "id": "bounds",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "pre-implementation",
    "observed": "node --test tests/document.test.js failed to import the missing renderer.",
    "evidence": [
      ".tmp/pdf-viewer/red-render.txt",
      ".tmp/pdf-viewer/render3.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/red-render.txt": "cbf2678af409b29e26d052460ba528699f44e70db15acc89103c665d672a4ade",
      ".tmp/pdf-viewer/render3.log": "c8b37122f792ccf41bb67f4ce2ed232d588a13be1af026df3487cb30841542d2"
    },
    "verdict": "fail"
  },
  {
    "id": "bounds",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "20df32d6557f696fcf7a9c05df69846339b1bf45602d140db1a0e86300ece6fe",
    "observed": "A 2048-square image rendered. The oversized image failed explicitly. Five large canvases fit, then allocation stopped at 268322656 accounted bytes. Worker timeout fired near 10 seconds. These are estimates, not process RSS.",
    "evidence": [
      ".tmp/pdf-viewer/render-initial.txt",
      ".tmp/pdf-viewer/render-initial.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-initial.txt": "4f0975ff726d2a403d4e1425e8df2b57f0fa94e8bca5dfbf4ae42b0ba429af42",
      ".tmp/pdf-viewer/render-initial.sha256": "25803f9a7cd34b03965e2c5b2df47848a011d92652b2cf3d91e7accddc79a896"
    },
    "verdict": "pass",
    "resolution": "Built the worker bundle, preserved typed errors and detected partial operator streams. Ran the complete Verification block with Chromium 149 via PDF_TEST_CHROMIUM."
  },
  {
    "id": "dispose",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "pre-implementation",
    "observed": "node --test tests/document.test.js failed to import the missing renderer.",
    "evidence": [
      ".tmp/pdf-viewer/red-render.txt",
      ".tmp/pdf-viewer/render3.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/red-render.txt": "cbf2678af409b29e26d052460ba528699f44e70db15acc89103c665d672a4ade",
      ".tmp/pdf-viewer/render3.log": "c8b37122f792ccf41bb67f4ce2ed232d588a13be1af026df3487cb30841542d2"
    },
    "verdict": "fail"
  },
  {
    "id": "dispose",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "20df32d6557f696fcf7a9c05df69846339b1bf45602d140db1a0e86300ece6fe",
    "observed": "Abort during read, startup and paint produced AbortError. A fresh document opened successfully.",
    "evidence": [
      ".tmp/pdf-viewer/render-initial.txt",
      ".tmp/pdf-viewer/render-initial.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-initial.txt": "4f0975ff726d2a403d4e1425e8df2b57f0fa94e8bca5dfbf4ae42b0ba429af42",
      ".tmp/pdf-viewer/render-initial.sha256": "25803f9a7cd34b03965e2c5b2df47848a011d92652b2cf3d91e7accddc79a896"
    },
    "verdict": "pass",
    "resolution": "Built the worker bundle, preserved typed errors and detected partial operator streams. Ran the complete Verification block with Chromium 149 via PDF_TEST_CHROMIUM."
  },
  {
    "id": "local-document",
    "attempt": 3,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "da8b21ac135a40ddb5d5c9935294ed1a544c168e40fd5c9350fb949a04665e99",
    "observed": "A real module worker rendered three pages' metadata and the expected blue sample on page one. Original bytes remained intact and storage stayed empty.",
    "evidence": [
      ".tmp/pdf-viewer/render-final.txt",
      ".tmp/pdf-viewer/render-20261221.sha256",
      ".tmp/pdf-viewer/red-extraction.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-final.txt": "b81f14a5665fb6ee33018d2f94db9ae7d2b6e0297b740772be3b9a0ce88eb062",
      ".tmp/pdf-viewer/render-20261221.sha256": "36f9c3c0a8d28193e69113cb200922e33b8e8ec222abc08b14b360eb86d08a62",
      ".tmp/pdf-viewer/red-extraction.log": "ef4c587d9fbc8aeef316372134bbe69f0d5b6f80256352fad3263ce80eb8b455"
    },
    "verdict": "pass",
    "resolution": "Retested on SDK 0.4.0. Stalled text extraction now cancels its own stream. The next page remains readable."
  },
  {
    "id": "bounds",
    "attempt": 3,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "da8b21ac135a40ddb5d5c9935294ed1a544c168e40fd5c9350fb949a04665e99",
    "observed": "A 2048-square image rendered. The oversized image failed explicitly. Five large canvases fit, then allocation stopped at 268322656 accounted bytes. Worker timeout fired near 10 seconds. These are estimates, not process RSS.",
    "evidence": [
      ".tmp/pdf-viewer/render-final.txt",
      ".tmp/pdf-viewer/render-20261221.sha256",
      ".tmp/pdf-viewer/red-extraction.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-final.txt": "b81f14a5665fb6ee33018d2f94db9ae7d2b6e0297b740772be3b9a0ce88eb062",
      ".tmp/pdf-viewer/render-20261221.sha256": "36f9c3c0a8d28193e69113cb200922e33b8e8ec222abc08b14b360eb86d08a62",
      ".tmp/pdf-viewer/red-extraction.log": "ef4c587d9fbc8aeef316372134bbe69f0d5b6f80256352fad3263ce80eb8b455"
    },
    "verdict": "pass",
    "resolution": "Retested on SDK 0.4.0. Stalled text extraction now cancels its own stream. The next page remains readable."
  },
  {
    "id": "dispose",
    "attempt": 3,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "da8b21ac135a40ddb5d5c9935294ed1a544c168e40fd5c9350fb949a04665e99",
    "observed": "Abort during read, startup and paint produced AbortError. A fresh document opened successfully.",
    "evidence": [
      ".tmp/pdf-viewer/render-final.txt",
      ".tmp/pdf-viewer/render-20261221.sha256",
      ".tmp/pdf-viewer/red-extraction.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/render-final.txt": "b81f14a5665fb6ee33018d2f94db9ae7d2b6e0297b740772be3b9a0ce88eb062",
      ".tmp/pdf-viewer/render-20261221.sha256": "36f9c3c0a8d28193e69113cb200922e33b8e8ec222abc08b14b360eb86d08a62",
      ".tmp/pdf-viewer/red-extraction.log": "ef4c587d9fbc8aeef316372134bbe69f0d5b6f80256352fad3263ce80eb8b455"
    },
    "verdict": "pass",
    "resolution": "Retested on SDK 0.4.0. Stalled text extraction now cancels its own stream. The next page remains readable."
  },
  {
    "id": "local-document",
    "attempt": 4,
    "revision": "PDF publication candidate on host 53e9dccbfb",
    "digest": "9d5d814d9c49721443f4fe0f437d893448656faf9d211516943c0676ac5ee8a2",
    "observed": "A real module worker rendered three pages' metadata and the expected blue sample on page one. Original bytes remained intact and storage stayed empty.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/render.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/render.sha256": "ed8c3c82da4d81b5d2e685a1c5d99776696321d269a54ff2953c2e918ca9605d"
    },
    "verdict": "pass",
    "resolution": "Retested with the locked reader dependencies after removing the sample recipes and updating the Kandev checkout."
  },
  {
    "id": "bounds",
    "attempt": 4,
    "revision": "PDF publication candidate on host 53e9dccbfb",
    "digest": "9d5d814d9c49721443f4fe0f437d893448656faf9d211516943c0676ac5ee8a2",
    "observed": "A 2048-square image rendered. The oversized image failed explicitly. Five large canvases fit, then allocation stopped at 268322656 accounted bytes. Worker timeout fired near 10 seconds. These are estimates, not process RSS.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/render.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/render.sha256": "ed8c3c82da4d81b5d2e685a1c5d99776696321d269a54ff2953c2e918ca9605d"
    },
    "verdict": "pass",
    "resolution": "Retested with the locked reader dependencies after removing the sample recipes and updating the Kandev checkout."
  },
  {
    "id": "dispose",
    "attempt": 4,
    "revision": "PDF publication candidate on host 53e9dccbfb",
    "digest": "9d5d814d9c49721443f4fe0f437d893448656faf9d211516943c0676ac5ee8a2",
    "observed": "Abort during read, startup and paint produced AbortError. A fresh document opened successfully.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/render.sha256"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/render.sha256": "ed8c3c82da4d81b5d2e685a1c5d99776696321d269a54ff2953c2e918ca9605d"
    },
    "verdict": "pass",
    "resolution": "Retested with the locked reader dependencies after removing the sample recipes and updating the Kandev checkout."
  }
]
```
