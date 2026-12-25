---
id: "02-reader"
specification_version: 1
title: "Deliver the installed reader"
status: done
wave: 2
depends_on:
  - "01-render"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLUGINS-PDF-VIEWER-001
  - REQ-PLUGINS-PDF-VIEWER-002
acceptance_criteria:
  - AC-PLUGINS-PDF-VIEWER-001.1
  - AC-PLUGINS-PDF-VIEWER-001.2
  - AC-PLUGINS-PDF-VIEWER-001.3
  - AC-PLUGINS-PDF-VIEWER-001.4
  - AC-PLUGINS-PDF-VIEWER-002.1
  - AC-PLUGINS-PDF-VIEWER-002.2
  - AC-PLUGINS-PDF-VIEWER-002.3
  - AC-PLUGINS-PDF-VIEWER-002.4
  - AC-PLUGINS-PDF-VIEWER-002.5
system_design:
  - ../../specs/plugins/system-design/pdf-viewer.md
---

# Task 02: Deliver the installed reader

## Summary

Register the reader on the existing viewer surface. Test the final package
through real file and chat entry points on desktop and phone.

## In scope

- Replace template behavior and identity. Build a minimal server, manifest,
  localized reader and styles. Stage the matching worker assets and checksums.
- Implement continuous reading, jump, anchored zoom, text selection and search.
  Use the design's cancellation and error handling throughout.
- Add a plugin-owned managed browser runner and document use, limits and recovery.

## Out of scope

Host API changes, agent actions, OCR, edits and remote publication.

## Acceptance

1. The verified archive runs on a disposable host in both entry points.
2. Reading, copying and search work by keyboard and touch at the specified sizes.
3. Denied, replaced and failed previews cannot expose old content or block recovery.

## ASCII UI preview

[Full preview and layout rules](plan.md#ascii-ui-preview). Preserve these
groups and keep the pages as the only scrolling region.

```text
UI-01 Reading a report
Desktop  [<] [3] / 12 [>]  [-] 120% [+] [Fit width] [Fit page] [Find]
         | scrolling pages |
Phone    | scrolling pages |
         [<] [3] / 12 [>] [Zoom] [Find]
Zoom     [-] 120% [+] [Width] [Page] [x]

UI-02 Find in a document
Desktop  [load________] 2 of 5 [Previous] [Next] [Close]
Phone    [load______] [<] [>] [x]
         2 of 5
         Searching... | No matches | No searchable text | Search incomplete

UI-03 Opening and recovery
Both     Opening PDF... | Damaged | Password required
         Viewer unavailable | Timeout | Preview limit
```

UI-01 maps to AC-PLUGINS-PDF-VIEWER-001.1, 002.1, 002.2 and 002.5.
UI-02 maps to 002.3 through 002.5. UI-03 maps to 001.1 through 001.4.
Use the full messages in the plan as examples. Keep disabled states visible.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/components/task/plugin-file-preview.tsx",
    ".tmp/pdf-viewer/render.sha256",
    ".tmp/pdf-viewer/reader.sha256",
    "apps/web/hooks/use-plugin-file-preview.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host-api.ts",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/components/task/chat/messages/kandev/rich-output/file-preview-block.tsx",
    "apps/web/components/task/mobile/mobile-file-viewer-panel.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/mobile-task-views.ts",
    "apps/web/e2e/pages/session-page.ts"
  ],
  "scenarios": [
    {
      "id": "read-report",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.1",
        "AC-PLUGINS-PDF-VIEWER-001.2",
        "AC-PLUGINS-PDF-VIEWER-002.1",
        "AC-PLUGINS-PDF-VIEWER-002.2"
      ],
      "owner": "02-reader",
      "setup": "Install the archive on a disposable host. Seed a mixed-size PDF with known text, a form and an external link. Include a rich FilePreview card.",
      "action": "Open Files, scroll, jump, try an invalid page, zoom and use both fits. Close the tab and expand the card. Try the PDF actions.",
      "expected": "Page one and count appear, controls track the visible page, invalid input preserves position, inert actions cause no requests and the source digest stays unchanged.",
      "check": "e2e/pdf-viewer.mjs / read-report. Assert pixels and page labels, compare anchors, inspect request trace and review UI-01 and UI-03.",
      "surfaces": [
        "desktop/loading",
        "phone/loading",
        "desktop/file",
        "phone/file",
        "desktop/chat",
        "phone/chat",
        "desktop/invalid-page",
        "phone/invalid-page",
        "desktop/zoom",
        "phone/zoom"
      ],
      "cadence": "integrated"
    },
    {
      "id": "recover",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.1",
        "AC-PLUGINS-PDF-VIEWER-001.2",
        "AC-PLUGINS-PDF-VIEWER-001.3",
        "AC-PLUGINS-PDF-VIEWER-001.4"
      ],
      "owner": "02-reader",
      "setup": "Seed an external symlink, protected and broken documents, a budget violation and two reports with distinct text. Delay worker startup or block it in isolated runs.",
      "action": "Cancel, deny, then approve once. Trigger each error and reopen a valid file. Switch files mid-render, collapse, scroll away, reopen and disable then enable twice.",
      "expected": "No read before approval. Messages distinguish each error. Every replacement shows only its own pages. One registration remains and the next preview can load.",
      "check": "e2e/pdf-viewer.mjs / recover. Count reads and live workers, inspect failure messages, stale pixels and UI-03 recovery.",
      "surfaces": [
        "desktop/approval",
        "phone/approval",
        "desktop/denied",
        "phone/denied",
        "desktop/damaged",
        "phone/damaged",
        "desktop/password",
        "phone/password",
        "desktop/timeout",
        "phone/timeout",
        "desktop/limit",
        "phone/limit",
        "desktop/worker-error",
        "phone/worker-error",
        "desktop/reopened",
        "phone/reopened"
      ]
    },
    {
      "id": "find-text",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-001.4",
        "AC-PLUGINS-PDF-VIEWER-002.3",
        "AC-PLUGINS-PDF-VIEWER-002.4"
      ],
      "owner": "02-reader",
      "setup": "Use a report with a repeated phrase across runs on distant pages, an image-only document and a failed text extraction.",
      "action": "Zoom, select and copy. Find the phrase, cycle both ways, replace the query during extraction, clear and switch documents. Search a scan and induce partial results.",
      "expected": "Copied text matches. Highlight and count follow the active result through page recycling. No obsolete matches survive. Status distinguishes empty, unavailable and incomplete text. Reading remains possible.",
      "check": "node --test tests/search.test.js and e2e/pdf-viewer.mjs / find-text. Verify selected and pasted content, matching ranges, live status and UI-02.",
      "surfaces": [
        "desktop/selection",
        "phone/selection",
        "desktop/searching",
        "phone/searching",
        "desktop/match",
        "phone/match",
        "desktop/no-matches",
        "phone/no-matches",
        "desktop/no-text",
        "phone/no-text",
        "desktop/incomplete",
        "phone/incomplete"
      ]
    },
    {
      "id": "controls",
      "ac": [
        "AC-PLUGINS-PDF-VIEWER-002.1",
        "AC-PLUGINS-PDF-VIEWER-002.2",
        "AC-PLUGINS-PDF-VIEWER-002.5"
      ],
      "owner": "02-reader",
      "setup": "Use a long translation and mixed orientations. Test desktop, narrow card, phone and coarse tablet.",
      "action": "Navigate by keyboard and touch, open and dismiss both compact modes, pinch around a marker, pan, resize with Find focused and scroll outside the card.",
      "expected": "Focus returns, the marker stays visible, targets fit and the document has no horizontal overflow. Host scrolling works outside the viewer.",
      "check": "node --test tests/reader.test.js and e2e/pdf-viewer.mjs / controls. Inspect focus, hit tests, target rectangles, viewport bounds and UI-01 and UI-02.",
      "surfaces": [
        "desktop/keyboard",
        "desktop/narrow-card",
        "phone/pinch",
        "phone/keyboard",
        "phone/landscape",
        "phone/fine-pointer",
        "tablet/coarse"
      ]
    }
  ]
}
```

## Verification

Run from the host root. Prepare the template's pinned packaging checkout per
its README. Run the existing SDK check against installed dependencies.
Inspect the archive for the manifest, binary, JS, CSS, worker, auxiliary
assets, notices and generated checksums. Install that exact archive.

```bash
set -euo pipefail
export KANDEV_HOST_SOURCE="$PWD"
export PDF_PLUGIN="${PDF_PLUGIN:-$PWD/../kandev-plugin-pdf}"
(cd "$PDF_PLUGIN" && sha256sum -c "$KANDEV_HOST_SOURCE/.tmp/pdf-viewer/render.sha256")
systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 --quiet bash -ec '
  (cd apps && pnpm install --frozen-lockfile)
  cd "$PDF_PLUGIN"
  npm ci --ignore-scripts
  make sdk-check check-format vet test audit build
  node --test tests/reader.test.js tests/search.test.js
  node scripts/build-ui.mjs
  make verify-package-host
  archive="$(make --no-print-directory -s package-file)"
  test -s "$archive"
  tar -tzf "$archive"
  sha256sum "$archive"
  node scripts/test-host.mjs
'
(
  cd "$PDF_PLUGIN"
  sha256sum manifest.yaml Makefile .kandev-tooling-ref go.mod go.sum README.md AGENTS.md CHANGELOG.md package.json package-lock.json .gitignore LICENSE
  find server src ui scripts tests e2e docs .github .build/ui -type f -print0 |
    LC_ALL=C sort -z | xargs -0 -r sha256sum
) > .tmp/pdf-viewer/reader.sha256
```

The runner must use the installed archive and fresh host builds. Generate
one pair of temporary specs under `apps/web/e2e/tests/<unique-directory>/`.
From `apps/web` run `pnpm e2e:run --host --shards 1 --project chromium tests/<unique-directory>/pdf.spec.ts`,
then the corresponding `mobile-chrome` run with `mobile-pdf.spec.ts`.
Use the managed runner's supported build reuse only with verified fresh
artifacts. Include every generated asset and additional fixture in the input
digest. Recheck both digests before handoff.

Highest risk: a late render or search displays an earlier document after
the user switches files. Hold the first completion until the replacement
is visible. Check text, canvas pixels, highlight count and worker disposal.
Record the permission request sequence without sensitive content.

Follow the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Inspect captures and interaction traces for every named surface. Compare
light and dark themes. Check 320, 360, 390, 767 and 768px widths, Pixel 5,
568 by 320 landscape and a coarse tablet. Measure actual hit areas and
check the keyboard boundary while Find has focus. Confirm a real two-touch
pinch changes the PDF scale. Preserve logs, package digest, browser trace
and per-state captures in the allowed evidence directory. Report emulation
as such. A missing required surface keeps this order open.

## Files likely touched

In the plugin repository, `manifest.yaml`, `Makefile`, `go.mod`, `go.sum`,
`server/`, `src/index.js`, `src/reader.js`, `src/search.js`, `src/translations.js`,
`ui/`, `scripts/test-host.mjs`, package verification scripts, `tests/reader.test.js`,
`tests/search.test.js`, `e2e/pdf-viewer.mjs` and `README.md`.

## Dependencies

`01-render` supplies the measured renderer, worker and fixtures. If its
inputs change, repeat the affected renderer checks before relying on them.

## Risks

A detached worker, missing packaged asset or hidden control can pass a
source-only test. Use a disposable host that supports file viewers.

## Parallelism

Sequential.

## Inputs

Use the [design](../../specs/plugins/system-design/pdf-viewer.md),
`apps/web/e2e/tests/plugins/file-viewer-flow.ts` for fixture patterns
and the STL plugin's `scripts/test-host.mjs` for the runner lifecycle.

## Results

```json
[
  {
    "id": "read-report",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "before-correction",
    "observed": "The host could not show a PDF canvas before registration.",
    "evidence": [
      ".tmp/pdf-viewer/red-host4.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/red-host4.log": "6087c55872174eb71c7a9e3aded29afc33a8d8da3609409fa62cfed4511dffe0"
    },
    "verdict": "fail"
  },
  {
    "id": "read-report",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "a0a8f62c4025760dd2b0ba5f911661b7837136b97dfebc1eb90c8f37f299eaca",
    "observed": "Desktop Chromium and emulated Pixel 5 installed the Linux x64 package. Both chat and Files showed the report. Page changes, invalid input, fits and zoom passed. Source bytes were unchanged.",
    "resolution": "Installed the API 2 file viewer with a real worker and bundled resources.",
    "evidence": [
      ".tmp/pdf-viewer/verification.txt",
      ".tmp/pdf-viewer/reader-20261221.sha256",
      ".tmp/pdf-viewer/full-tests.log",
      ".tmp/pdf-viewer/minimum.log",
      ".tmp/pdf-viewer/minimum-full.log",
      ".tmp/pdf-viewer/browser.txt"
    ],
    "sha256": {
      ".tmp/pdf-viewer/verification.txt": "03ea4086d122d8f8e5f2b5500971d97d193f48c7bea2b63ba16f2fe6e5b11134",
      ".tmp/pdf-viewer/reader-20261221.sha256": "25ef0fdb4a87bab11fadc64a7eaf8295a1db2b01e40b2daf7b2ddf94e3d61ac7",
      ".tmp/pdf-viewer/full-tests.log": "f482bad9cd1ad66ab043e068d854068d98b8576c391a5c72888f850a460024f9",
      ".tmp/pdf-viewer/minimum.log": "df0b79314206fb508025585fcab71bed2a1d830988a2a98236ced0f2f04d1c23",
      ".tmp/pdf-viewer/minimum-full.log": "cff2176279197af5044aab4f969d71110606ac4426fbb58db976518eac31b59e",
      ".tmp/pdf-viewer/browser.txt": "43aa6765ac8528c1acf7589ff7e345e3abf9290561c4a060c40188d0bb728f33",
      ".tmp/pdf-viewer/captures/desktop/loading.png": "5b616ed64f8f141b19322372f9146470ce1e23e61e25fa1256e8bdcc5119a67b",
      ".tmp/pdf-viewer/captures/phone/loading.png": "9f78a719b91282aa7c81c085016a2b47b09aa2f95682d00f0de88995b89a22b9",
      ".tmp/pdf-viewer/captures/desktop/file.png": "49402e829a9ff9607c763e54702abcd8d509853b47d370a7cbc32981be182e89",
      ".tmp/pdf-viewer/captures/phone/file.png": "4377ed2de0d4970a43962ecd7d131f3ba44a5d3ce65077a1b7c0cfe638178f9f",
      ".tmp/pdf-viewer/captures/desktop/chat.png": "6903f5387a99e89a38f718acbda846e7e32984bcf6d158f84ad153fb506191c3",
      ".tmp/pdf-viewer/captures/phone/chat.png": "d1c73fce3f6f8de77b710531bf3eecabc055d7a704313fe20a836544668f12fe",
      ".tmp/pdf-viewer/captures/desktop/invalid-page.png": "48f8a91e5f2192a9cbb814c60c7bcccaa5b78166d8e10b133cdbb011f90ecbc4",
      ".tmp/pdf-viewer/captures/phone/invalid-page.png": "bf4e53e8cefe3d770d8f8d17a967a8e94beb74d63d3a2f9a17ffdbf0c3974b94",
      ".tmp/pdf-viewer/captures/desktop/zoom.png": "bfd50ce4f5261573491112ff8026ae1b27870f86964ab3ca7584ce51208623d1",
      ".tmp/pdf-viewer/captures/phone/zoom.png": "e0bd26035e0154a7d2db148fe6a787d0d3b7c02be94e43552b2af20c5a94a1e0"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": ".tmp/pdf-viewer/captures/desktop/loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "One opening status, no inactive tools.",
        "visual_verdict": "pass",
        "visual": "The message fits the viewer frame."
      },
      "phone/loading": {
        "capture": ".tmp/pdf-viewer/captures/phone/loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "One opening status, no inactive tools.",
        "visual_verdict": "pass",
        "visual": "The message fits the viewer frame."
      },
      "desktop/file": {
        "capture": ".tmp/pdf-viewer/captures/desktop/file.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page navigation and Find are visible on entry.",
        "visual_verdict": "pass",
        "visual": "The page starts below the desktop toolbar or above the phone bar."
      },
      "phone/file": {
        "capture": ".tmp/pdf-viewer/captures/phone/file.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page navigation and Find are visible on entry.",
        "visual_verdict": "pass",
        "visual": "The page starts below the desktop toolbar or above the phone bar."
      },
      "desktop/chat": {
        "capture": ".tmp/pdf-viewer/captures/desktop/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The document stays in one expandable preview.",
        "visual_verdict": "pass",
        "visual": "The frame separates the page from chat."
      },
      "phone/chat": {
        "capture": ".tmp/pdf-viewer/captures/phone/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The document stays in one expandable preview.",
        "visual_verdict": "pass",
        "visual": "The frame separates the page from chat."
      },
      "desktop/invalid-page": {
        "capture": ".tmp/pdf-viewer/captures/desktop/invalid-page.png",
        "simplicity_verdict": "pass",
        "simplicity": "The field keeps the last page and shows the permitted range.",
        "visual_verdict": "pass",
        "visual": "The warning fits below the controls."
      },
      "phone/invalid-page": {
        "capture": ".tmp/pdf-viewer/captures/phone/invalid-page.png",
        "simplicity_verdict": "pass",
        "simplicity": "The field keeps the last page and shows the permitted range.",
        "visual_verdict": "pass",
        "visual": "The warning fits below the controls."
      },
      "desktop/zoom": {
        "capture": ".tmp/pdf-viewer/captures/desktop/zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Fit and zoom share a percentage readout.",
        "visual_verdict": "pass",
        "visual": "The scale is readable and the enlarged sheet stays inside the frame."
      },
      "phone/zoom": {
        "capture": ".tmp/pdf-viewer/captures/phone/zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Fit and zoom share a percentage readout.",
        "visual_verdict": "pass",
        "visual": "The scale is readable and the enlarged sheet stays inside the frame."
      }
    }
  },
  {
    "id": "recover",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "before-correction",
    "observed": "On the earlier web build, a direct disable API call left the open viewer mounted.",
    "evidence": [
      ".tmp/pdf-viewer/host3.log",
      ".tmp/pdf-viewer/fresh1.log",
      ".tmp/pdf-viewer/fresh2.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/host3.log": "65b4fb1d5b71a2b3c614257e476920fef5031f8c9b5e5543a39cc32dd9723b55",
      ".tmp/pdf-viewer/fresh1.log": "271ec851b8519b07f4819fad02f162909db251d363ee8fdcf5752053003bceb0",
      ".tmp/pdf-viewer/fresh2.log": "25979033d646f96ee801d52b05502b9fa57a74ad343ba1b3e776e05d307a3f67"
    },
    "verdict": "fail"
  },
  {
    "id": "recover",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "a0a8f62c4025760dd2b0ba5f911661b7837136b97dfebc1eb90c8f37f299eaca",
    "observed": "Cancellation and denial produced zero external reads. Approval produced one. Revocation removed the preview. Delayed startup and five error states recovered. Two cycles through Settings released workers and reopened one viewer.",
    "resolution": "Verified disable and enable through the supported Settings UI. An earlier test waited for hidden chat and a later one hit the restored consent dialog. Kept external access denied for the restart check. Direct API changes in another client remain a host limitation.",
    "evidence": [
      ".tmp/pdf-viewer/verification.txt",
      ".tmp/pdf-viewer/reader-20261221.sha256",
      ".tmp/pdf-viewer/full-tests.log",
      ".tmp/pdf-viewer/minimum.log",
      ".tmp/pdf-viewer/minimum-full.log",
      ".tmp/pdf-viewer/browser.txt"
    ],
    "sha256": {
      ".tmp/pdf-viewer/verification.txt": "03ea4086d122d8f8e5f2b5500971d97d193f48c7bea2b63ba16f2fe6e5b11134",
      ".tmp/pdf-viewer/reader-20261221.sha256": "25ef0fdb4a87bab11fadc64a7eaf8295a1db2b01e40b2daf7b2ddf94e3d61ac7",
      ".tmp/pdf-viewer/full-tests.log": "f482bad9cd1ad66ab043e068d854068d98b8576c391a5c72888f850a460024f9",
      ".tmp/pdf-viewer/minimum.log": "df0b79314206fb508025585fcab71bed2a1d830988a2a98236ced0f2f04d1c23",
      ".tmp/pdf-viewer/minimum-full.log": "cff2176279197af5044aab4f969d71110606ac4426fbb58db976518eac31b59e",
      ".tmp/pdf-viewer/browser.txt": "43aa6765ac8528c1acf7589ff7e345e3abf9290561c4a060c40188d0bb728f33",
      ".tmp/pdf-viewer/captures/desktop/approval.png": "0868d7e921b694f90dad2cad8bb496a7f688d46e50e2c482419c25698256ed2f",
      ".tmp/pdf-viewer/captures/phone/approval.png": "fa371053a9af6a8afe1cb71a308de6b6f468b47b6b62f68f05d48e53752bcc70",
      ".tmp/pdf-viewer/captures/desktop/denied.png": "a4b4e9f212bc0f6af0a3f3f391c823d40777774793e2b02242a2c4892dc85966",
      ".tmp/pdf-viewer/captures/phone/denied.png": "0534e518f0dc94989e6767828fd82ec8e034afe01070e46bbae7932673db2909",
      ".tmp/pdf-viewer/captures/desktop/damaged.png": "e3e007e3810f729dcadfcc2af9f43a5b370ace4495fdbbc02a2fc6d7fc6126d1",
      ".tmp/pdf-viewer/captures/phone/damaged.png": "cb388b9c47dd802c583f23e9a2a393e5b31ce3b7bfc42b8177696df855c63aa6",
      ".tmp/pdf-viewer/captures/desktop/protected-document.png": "5a8565c2a4ebd6269f2865196824966c73f8d4cc5e52d81bf05cfcd7968984ee",
      ".tmp/pdf-viewer/captures/phone/protected-document.png": "08420f82fbc7dc08871a5438066c9a66565ca7cfee552165df42c4218a4ac1d7",
      ".tmp/pdf-viewer/captures/desktop/timeout.png": "cc8e6bf2003b2d87b43908217df01cf2e664b5cceaa76da5c10d662aecaa1c77",
      ".tmp/pdf-viewer/captures/phone/timeout.png": "0b748036ab0d55dd9c791da581896aaab4a2febf64b5382e537911d91a490538",
      ".tmp/pdf-viewer/captures/desktop/limit.png": "f181311825e7d27943176328bd4531d57ce1908bba7c9624808c3727c5c324eb",
      ".tmp/pdf-viewer/captures/phone/limit.png": "d496743a51f52f41155c4735dc9fe2da33693d68a29b5da86458c6bed0c53709",
      ".tmp/pdf-viewer/captures/desktop/worker-error.png": "f3d0b8c70e6ddcc3a4bf7b3869d42fc6d1e6a02a5d8614b66bde1918aee5ae74",
      ".tmp/pdf-viewer/captures/phone/worker-error.png": "53ca3f5b89977ec3092400bc8e0d8ebb660565af313bcb4c36ef7a7802e39e24",
      ".tmp/pdf-viewer/captures/desktop/reopened.png": "49402e829a9ff9607c763e54702abcd8d509853b47d370a7cbc32981be182e89",
      ".tmp/pdf-viewer/captures/phone/reopened.png": "4377ed2de0d4970a43962ecd7d131f3ba44a5d3ce65077a1b7c0cfe638178f9f"
    },
    "verdict": "pass",
    "review": {
      "desktop/approval": {
        "capture": ".tmp/pdf-viewer/captures/desktop/approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "The host offers a single preview or cancellation.",
        "visual_verdict": "pass",
        "visual": "The dialog separates the path and action buttons."
      },
      "phone/approval": {
        "capture": ".tmp/pdf-viewer/captures/phone/approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "The host offers a single preview or cancellation.",
        "visual_verdict": "pass",
        "visual": "The dialog separates the path and action buttons."
      },
      "desktop/denied": {
        "capture": ".tmp/pdf-viewer/captures/desktop/denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "A retry action stays available.",
        "visual_verdict": "pass",
        "visual": "The denial replaces document content."
      },
      "phone/denied": {
        "capture": ".tmp/pdf-viewer/captures/phone/denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "A retry action stays available.",
        "visual_verdict": "pass",
        "visual": "The denial replaces document content."
      },
      "desktop/damaged": {
        "capture": ".tmp/pdf-viewer/captures/desktop/damaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single message identifies the damaged file.",
        "visual_verdict": "pass",
        "visual": "No sheet or stale controls compete with the message."
      },
      "phone/damaged": {
        "capture": ".tmp/pdf-viewer/captures/phone/damaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single message identifies the damaged file.",
        "visual_verdict": "pass",
        "visual": "No sheet or stale controls compete with the message."
      },
      "desktop/password": {
        "capture": ".tmp/pdf-viewer/captures/desktop/protected-document.png",
        "simplicity_verdict": "pass",
        "simplicity": "The viewer explains why this document cannot open.",
        "visual_verdict": "pass",
        "visual": "The message fits without an unusable password field."
      },
      "phone/password": {
        "capture": ".tmp/pdf-viewer/captures/phone/protected-document.png",
        "simplicity_verdict": "pass",
        "simplicity": "The viewer explains why this document cannot open.",
        "visual_verdict": "pass",
        "visual": "The message fits without an unusable password field."
      },
      "desktop/timeout": {
        "capture": ".tmp/pdf-viewer/captures/desktop/timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can reopen the preview.",
        "visual_verdict": "pass",
        "visual": "The complete recovery instruction fits."
      },
      "phone/timeout": {
        "capture": ".tmp/pdf-viewer/captures/phone/timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can reopen the preview.",
        "visual_verdict": "pass",
        "visual": "The complete recovery instruction fits."
      },
      "desktop/limit": {
        "capture": ".tmp/pdf-viewer/captures/desktop/limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message identifies the preview limit.",
        "visual_verdict": "pass",
        "visual": "No blank sheet hides the status."
      },
      "phone/limit": {
        "capture": ".tmp/pdf-viewer/captures/phone/limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message identifies the preview limit.",
        "visual_verdict": "pass",
        "visual": "No blank sheet hides the status."
      },
      "desktop/worker-error": {
        "capture": ".tmp/pdf-viewer/captures/desktop/worker-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry instruction replaces the reader.",
        "visual_verdict": "pass",
        "visual": "The recovery message has room to wrap."
      },
      "phone/worker-error": {
        "capture": ".tmp/pdf-viewer/captures/phone/worker-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry instruction replaces the reader.",
        "visual_verdict": "pass",
        "visual": "The recovery message has room to wrap."
      },
      "desktop/reopened": {
        "capture": ".tmp/pdf-viewer/captures/desktop/reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "The first page and controls return together.",
        "visual_verdict": "pass",
        "visual": "The new report replaces the previous status."
      },
      "phone/reopened": {
        "capture": ".tmp/pdf-viewer/captures/phone/reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "The first page and controls return together.",
        "visual_verdict": "pass",
        "visual": "The new report replaces the previous status."
      }
    }
  },
  {
    "id": "find-text",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "before-correction",
    "observed": "A clipped text line did not produce the intended search overflow.",
    "evidence": [
      ".tmp/pdf-viewer/host2.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/host2.log": "b30f6a9150aade25578fdd66573ad648f654f61516c89246ea875a2676a0d59e"
    },
    "verdict": "fail"
  },
  {
    "id": "find-text",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "a0a8f62c4025760dd2b0ba5f911661b7837136b97dfebc1eb90c8f37f299eaca",
    "observed": "Selected text pasted into Find. A mixed-case query wrapped from the first to the eighth match and back. The empty, scan and incomplete states were distinct.",
    "resolution": "Used 600 valid short pages to exceed the match budget. Rechecked wrapping, stale results and failed extraction.",
    "evidence": [
      ".tmp/pdf-viewer/verification.txt",
      ".tmp/pdf-viewer/reader-20261221.sha256",
      ".tmp/pdf-viewer/full-tests.log",
      ".tmp/pdf-viewer/minimum.log",
      ".tmp/pdf-viewer/minimum-full.log",
      ".tmp/pdf-viewer/browser.txt"
    ],
    "sha256": {
      ".tmp/pdf-viewer/verification.txt": "03ea4086d122d8f8e5f2b5500971d97d193f48c7bea2b63ba16f2fe6e5b11134",
      ".tmp/pdf-viewer/reader-20261221.sha256": "25ef0fdb4a87bab11fadc64a7eaf8295a1db2b01e40b2daf7b2ddf94e3d61ac7",
      ".tmp/pdf-viewer/full-tests.log": "f482bad9cd1ad66ab043e068d854068d98b8576c391a5c72888f850a460024f9",
      ".tmp/pdf-viewer/minimum.log": "df0b79314206fb508025585fcab71bed2a1d830988a2a98236ced0f2f04d1c23",
      ".tmp/pdf-viewer/minimum-full.log": "cff2176279197af5044aab4f969d71110606ac4426fbb58db976518eac31b59e",
      ".tmp/pdf-viewer/browser.txt": "43aa6765ac8528c1acf7589ff7e345e3abf9290561c4a060c40188d0bb728f33",
      ".tmp/pdf-viewer/captures/desktop/selection.png": "81b1ec5a9c0d67f322d17b95d4ad093591dd4856290ae799f12c080f692e46b2",
      ".tmp/pdf-viewer/captures/phone/selection.png": "4a46f5460502b9a1f4184b66b57805e63db788f9b43a617356197b88eff90fce",
      ".tmp/pdf-viewer/captures/desktop/searching.png": "615b77b4440d4bb4b9eb663c8f3c602815d036ba159eb11b03d481683755ee86",
      ".tmp/pdf-viewer/captures/phone/searching.png": "eb8779c4b6b754d2cd5a17af1bf320a599e8a28159b9d9fdee60f86ec16acc04",
      ".tmp/pdf-viewer/captures/desktop/match.png": "3c3e4d4c63f229a7da96850affb49914ed92b3b91cb12944274930ef16212393",
      ".tmp/pdf-viewer/captures/phone/match.png": "0e495c88595ccf65b9093658266b6883545878a0aaa94871f6128bafa8728b10",
      ".tmp/pdf-viewer/captures/desktop/no-matches.png": "3f63a2fb64a4e21abe1d0dea12d160cfa4ba0ef5e4e005365a671f3604ba7699",
      ".tmp/pdf-viewer/captures/phone/no-matches.png": "e472cf37619b84ae6d0bfb369f6d0e3cccd58696abecf50683f7172f2ef6fae6",
      ".tmp/pdf-viewer/captures/desktop/no-text.png": "0435d9a7f93f8dd95403703e747aa69998388e481af96f85d3f94876fcdebb36",
      ".tmp/pdf-viewer/captures/phone/no-text.png": "49e4dcad6542b7ca348b03ebd185163ac817087e77a380d5fc777ef1cb9f0931",
      ".tmp/pdf-viewer/captures/desktop/incomplete.png": "3ee9d1d017740a5c18151e257417578e135cc6e27451e9eaa45997748176ce57",
      ".tmp/pdf-viewer/captures/phone/incomplete.png": "2730a08610618d517d082a3cf55aa4a1804fdfcf34f2fbbf2de1319d1e24d601"
    },
    "verdict": "pass",
    "review": {
      "desktop/selection": {
        "capture": ".tmp/pdf-viewer/captures/desktop/selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Native text selection is available without an extra tool.",
        "visual_verdict": "pass",
        "visual": "The selection follows the enlarged heading."
      },
      "phone/selection": {
        "capture": ".tmp/pdf-viewer/captures/phone/selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Native text selection is available without an extra tool.",
        "visual_verdict": "pass",
        "visual": "The selection follows the enlarged heading."
      },
      "desktop/searching": {
        "capture": ".tmp/pdf-viewer/captures/desktop/searching.png",
        "simplicity_verdict": "pass",
        "simplicity": "One live status accompanies the query.",
        "visual_verdict": "pass",
        "visual": "The status stays within the toolbar."
      },
      "phone/searching": {
        "capture": ".tmp/pdf-viewer/captures/phone/searching.png",
        "simplicity_verdict": "pass",
        "simplicity": "One live status accompanies the query.",
        "visual_verdict": "pass",
        "visual": "The status stays within the toolbar."
      },
      "desktop/match": {
        "capture": ".tmp/pdf-viewer/captures/desktop/match.png",
        "simplicity_verdict": "pass",
        "simplicity": "The count and next and previous actions stay together.",
        "visual_verdict": "pass",
        "visual": "The outlined highlight follows the selected word."
      },
      "phone/match": {
        "capture": ".tmp/pdf-viewer/captures/phone/match.png",
        "simplicity_verdict": "pass",
        "simplicity": "The count and next and previous actions stay together.",
        "visual_verdict": "pass",
        "visual": "The outlined highlight follows the selected word."
      },
      "desktop/no-matches": {
        "capture": ".tmp/pdf-viewer/captures/desktop/no-matches.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query can be edited directly.",
        "visual_verdict": "pass",
        "visual": "The empty result replaces the count without stale highlighting."
      },
      "phone/no-matches": {
        "capture": ".tmp/pdf-viewer/captures/phone/no-matches.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query can be edited directly.",
        "visual_verdict": "pass",
        "visual": "The empty result replaces the count without stale highlighting."
      },
      "desktop/no-text": {
        "capture": ".tmp/pdf-viewer/captures/desktop/no-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader explains why the search has no text.",
        "visual_verdict": "pass",
        "visual": "The scan stays visible below or above Find."
      },
      "phone/no-text": {
        "capture": ".tmp/pdf-viewer/captures/phone/no-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader explains why the search has no text.",
        "visual_verdict": "pass",
        "visual": "The scan stays visible below or above Find."
      },
      "desktop/incomplete": {
        "capture": ".tmp/pdf-viewer/captures/desktop/incomplete.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader gives no misleading partial total.",
        "visual_verdict": "pass",
        "visual": "The status fits and the document stays available."
      },
      "phone/incomplete": {
        "capture": ".tmp/pdf-viewer/captures/phone/incomplete.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader gives no misleading partial total.",
        "visual_verdict": "pass",
        "visual": "The status fits and the document stays available."
      }
    }
  },
  {
    "id": "controls",
    "attempt": 1,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "before-correction",
    "observed": "The reader modules were missing before implementation.",
    "evidence": [
      ".tmp/pdf-viewer/red-reader.txt"
    ],
    "sha256": {
      ".tmp/pdf-viewer/red-reader.txt": "da04f714f789e644feb78cbe3cda486a6fa69ffff396073aac44198e428177d5"
    },
    "verdict": "fail"
  },
  {
    "id": "controls",
    "attempt": 2,
    "revision": "972ead9 + local PDF changes against 443305d",
    "digest": "a0a8f62c4025760dd2b0ba5f911661b7837136b97dfebc1eb90c8f37f299eaca",
    "observed": "Keyboard focus returned to Find. Widths 320, 360, 390, 767 and 768, a 568 by 320 file panel, a reduced viewport and two-contact pinch were exercised in Chromium. Touch targets measured at least 44 CSS pixels. Phone, keyboard height and tablet conditions were emulated.",
    "resolution": "Added responsive controls and checked the full-height Files panel in landscape. Rechecked the narrow card and translated status.",
    "evidence": [
      ".tmp/pdf-viewer/verification.txt",
      ".tmp/pdf-viewer/reader-20261221.sha256",
      ".tmp/pdf-viewer/full-tests.log",
      ".tmp/pdf-viewer/minimum.log",
      ".tmp/pdf-viewer/minimum-full.log",
      ".tmp/pdf-viewer/browser.txt"
    ],
    "sha256": {
      ".tmp/pdf-viewer/verification.txt": "03ea4086d122d8f8e5f2b5500971d97d193f48c7bea2b63ba16f2fe6e5b11134",
      ".tmp/pdf-viewer/reader-20261221.sha256": "25ef0fdb4a87bab11fadc64a7eaf8295a1db2b01e40b2daf7b2ddf94e3d61ac7",
      ".tmp/pdf-viewer/full-tests.log": "f482bad9cd1ad66ab043e068d854068d98b8576c391a5c72888f850a460024f9",
      ".tmp/pdf-viewer/minimum.log": "df0b79314206fb508025585fcab71bed2a1d830988a2a98236ced0f2f04d1c23",
      ".tmp/pdf-viewer/minimum-full.log": "cff2176279197af5044aab4f969d71110606ac4426fbb58db976518eac31b59e",
      ".tmp/pdf-viewer/browser.txt": "43aa6765ac8528c1acf7589ff7e345e3abf9290561c4a060c40188d0bb728f33",
      ".tmp/pdf-viewer/captures/desktop/keyboard.png": "ca7bd255f7b5478e9565efb338ecb46b1df74f07c8bd9754a938cba13aa4f9a7",
      ".tmp/pdf-viewer/captures/desktop/narrow-card.png": "ef96042fad85f5bba349ff30df3515db879217ac31e986d37ac7985fab6033eb",
      ".tmp/pdf-viewer/captures/phone/pinch.png": "acee6c29720db0097942165a1c063967c2aa3720a968c6e5f601618bc056e8e0",
      ".tmp/pdf-viewer/captures/phone/keyboard.png": "dd4fc228a032ce29eca6a3aecb2c26e4c0aab8566b409863720d6bebea9f4994",
      ".tmp/pdf-viewer/captures/phone/landscape.png": "213b59f3e2cb15361066cd1aa18b11e9da1539d08764862465fbef1a3745b7b5",
      ".tmp/pdf-viewer/captures/phone/fine-pointer.png": "1312d54f1987878a8161c16e3cf6fbfd610bc2915b2e045e9443c8261826f531",
      ".tmp/pdf-viewer/captures/tablet/coarse.png": "0bb6b9e92ed647d8fc27791f3b3b8b6b1bc132f628a790e55efc4da5e04baf1b"
    },
    "verdict": "pass",
    "review": {
      "desktop/keyboard": {
        "capture": ".tmp/pdf-viewer/captures/desktop/keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused query has an adjacent close action.",
        "visual_verdict": "pass",
        "visual": "The focused field stays visible inside the available height."
      },
      "desktop/narrow-card": {
        "capture": ".tmp/pdf-viewer/captures/desktop/narrow-card.png",
        "simplicity_verdict": "pass",
        "simplicity": "Zoom and Find replace the expanded toolbar.",
        "visual_verdict": "pass",
        "visual": "All controls fit at the bottom of the narrow card."
      },
      "phone/pinch": {
        "capture": ".tmp/pdf-viewer/captures/phone/pinch.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two touch points zoom the page without opening a second panel.",
        "visual_verdict": "pass",
        "visual": "The page stays inside the viewer after scaling."
      },
      "phone/keyboard": {
        "capture": ".tmp/pdf-viewer/captures/phone/keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused query has an adjacent close action.",
        "visual_verdict": "pass",
        "visual": "The focused field stays visible inside the available height."
      },
      "phone/landscape": {
        "capture": ".tmp/pdf-viewer/captures/phone/landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Navigation remains accessible in a short file panel.",
        "visual_verdict": "pass",
        "visual": "The bar fits across the bottom without covering the page."
      },
      "phone/fine-pointer": {
        "capture": ".tmp/pdf-viewer/captures/phone/fine-pointer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The compact bar keeps page actions available.",
        "visual_verdict": "pass",
        "visual": "The field and icons fit below the 768 px breakpoint."
      },
      "tablet/coarse": {
        "capture": ".tmp/pdf-viewer/captures/tablet/coarse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page controls remain available in tablet chat.",
        "visual_verdict": "pass",
        "visual": "In the 121 px card, the 44 px controls wrap to three rows and stay reachable."
      }
    }
  },
  {
    "id": "read-report",
    "attempt": 3,
    "revision": "3f7bd7bbd90c11cc09ae8d10b3232d0b82f7b15c on host 53e9dccbfb",
    "digest": "79e27724b6d7b2900f9a6f4ef82b82ce21169f9889685ec03f6e8ab439ce404c",
    "observed": "Desktop Chromium and emulated Pixel 5 installed the Linux x64 package. Both chat and Files showed the report. Page changes, invalid input, fits and zoom passed. Source bytes were unchanged.",
    "resolution": "Rebuilt Kandev and installed the updated archive after removing the sample recipes. Repeated both managed browser projects, including the permission and Settings flows.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/reader.sha256",
      ".tmp/pdf-viewer/publish/browser.txt",
      ".tmp/pdf-viewer/publish/full.log",
      ".tmp/pdf-viewer/publish/unit.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/reader.sha256": "01b2aff7f893896e2357cd8aaa756baf9cd811273330fbf98463c18941f400af",
      ".tmp/pdf-viewer/publish/browser.txt": "db38bfcf346c820258e8b4c5dc462dbb0d8d8afeac48250d8d78e2ab2a189755",
      ".tmp/pdf-viewer/publish/full.log": "1ed649ac0ade8f172074632600a2a84034bf9aa8c35d204d541d2902dc593013",
      ".tmp/pdf-viewer/publish/unit.log": "4c97f89beb8752b4707e8bac30b2abc12e167ab7461cc1525043e45e1c8d844f",
      ".tmp/pdf-viewer/publish/captures/desktop/loading.png": "5b616ed64f8f141b19322372f9146470ce1e23e61e25fa1256e8bdcc5119a67b",
      ".tmp/pdf-viewer/publish/captures/phone/loading.png": "9f78a719b91282aa7c81c085016a2b47b09aa2f95682d00f0de88995b89a22b9",
      ".tmp/pdf-viewer/publish/captures/desktop/file.png": "49402e829a9ff9607c763e54702abcd8d509853b47d370a7cbc32981be182e89",
      ".tmp/pdf-viewer/publish/captures/phone/file.png": "4377ed2de0d4970a43962ecd7d131f3ba44a5d3ce65077a1b7c0cfe638178f9f",
      ".tmp/pdf-viewer/publish/captures/desktop/chat.png": "6903f5387a99e89a38f718acbda846e7e32984bcf6d158f84ad153fb506191c3",
      ".tmp/pdf-viewer/publish/captures/phone/chat.png": "d1c73fce3f6f8de77b710531bf3eecabc055d7a704313fe20a836544668f12fe",
      ".tmp/pdf-viewer/publish/captures/desktop/invalid-page.png": "48f8a91e5f2192a9cbb814c60c7bcccaa5b78166d8e10b133cdbb011f90ecbc4",
      ".tmp/pdf-viewer/publish/captures/phone/invalid-page.png": "bf4e53e8cefe3d770d8f8d17a967a8e94beb74d63d3a2f9a17ffdbf0c3974b94",
      ".tmp/pdf-viewer/publish/captures/desktop/zoom.png": "bfd50ce4f5261573491112ff8026ae1b27870f86964ab3ca7584ce51208623d1",
      ".tmp/pdf-viewer/publish/captures/phone/zoom.png": "e0bd26035e0154a7d2db148fe6a787d0d3b7c02be94e43552b2af20c5a94a1e0"
    },
    "verdict": "pass",
    "review": {
      "desktop/loading": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "One opening status, no inactive tools.",
        "visual_verdict": "pass",
        "visual": "The message fits the viewer frame."
      },
      "phone/loading": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/loading.png",
        "simplicity_verdict": "pass",
        "simplicity": "One opening status, no inactive tools.",
        "visual_verdict": "pass",
        "visual": "The message fits the viewer frame."
      },
      "desktop/file": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/file.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page navigation and Find are visible on entry.",
        "visual_verdict": "pass",
        "visual": "The page starts below the desktop toolbar or above the phone bar."
      },
      "phone/file": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/file.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page navigation and Find are visible on entry.",
        "visual_verdict": "pass",
        "visual": "The page starts below the desktop toolbar or above the phone bar."
      },
      "desktop/chat": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The document stays in one expandable preview.",
        "visual_verdict": "pass",
        "visual": "The frame separates the page from chat."
      },
      "phone/chat": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/chat.png",
        "simplicity_verdict": "pass",
        "simplicity": "The document stays in one expandable preview.",
        "visual_verdict": "pass",
        "visual": "The frame separates the page from chat."
      },
      "desktop/invalid-page": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/invalid-page.png",
        "simplicity_verdict": "pass",
        "simplicity": "The field keeps the last page and shows the permitted range.",
        "visual_verdict": "pass",
        "visual": "The warning fits below the controls."
      },
      "phone/invalid-page": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/invalid-page.png",
        "simplicity_verdict": "pass",
        "simplicity": "The field keeps the last page and shows the permitted range.",
        "visual_verdict": "pass",
        "visual": "The warning fits below the controls."
      },
      "desktop/zoom": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Fit and zoom share a percentage readout.",
        "visual_verdict": "pass",
        "visual": "The scale is readable and the enlarged sheet stays inside the frame."
      },
      "phone/zoom": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/zoom.png",
        "simplicity_verdict": "pass",
        "simplicity": "Fit and zoom share a percentage readout.",
        "visual_verdict": "pass",
        "visual": "The scale is readable and the enlarged sheet stays inside the frame."
      }
    }
  },
  {
    "id": "recover",
    "attempt": 3,
    "revision": "3f7bd7bbd90c11cc09ae8d10b3232d0b82f7b15c on host 53e9dccbfb",
    "digest": "79e27724b6d7b2900f9a6f4ef82b82ce21169f9889685ec03f6e8ab439ce404c",
    "observed": "Cancellation and denial produced zero external reads. Approval produced one. Revocation removed the preview. Delayed startup and five error states recovered. Two cycles through Settings released workers and reopened one viewer.",
    "resolution": "Rebuilt Kandev and installed the updated archive after removing the sample recipes. Repeated both managed browser projects, including the permission and Settings flows.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/reader.sha256",
      ".tmp/pdf-viewer/publish/browser.txt",
      ".tmp/pdf-viewer/publish/full.log",
      ".tmp/pdf-viewer/publish/unit.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/reader.sha256": "01b2aff7f893896e2357cd8aaa756baf9cd811273330fbf98463c18941f400af",
      ".tmp/pdf-viewer/publish/browser.txt": "db38bfcf346c820258e8b4c5dc462dbb0d8d8afeac48250d8d78e2ab2a189755",
      ".tmp/pdf-viewer/publish/full.log": "1ed649ac0ade8f172074632600a2a84034bf9aa8c35d204d541d2902dc593013",
      ".tmp/pdf-viewer/publish/unit.log": "4c97f89beb8752b4707e8bac30b2abc12e167ab7461cc1525043e45e1c8d844f",
      ".tmp/pdf-viewer/publish/captures/desktop/approval.png": "57eba6e12869f1ce795acd2eb72535aedff7e856893e10ab40e864c71535d9fb",
      ".tmp/pdf-viewer/publish/captures/phone/approval.png": "ac4ec1403d4e9e4658bdb73bbf8a94349b4e2a600c37cb2eb8a8d98b03d7fe18",
      ".tmp/pdf-viewer/publish/captures/desktop/denied.png": "ce52025a447b6b65522543f1dbae9ca4ef7e5d53cc4eb3eb2d891cf3057017a6",
      ".tmp/pdf-viewer/publish/captures/phone/denied.png": "0534e518f0dc94989e6767828fd82ec8e034afe01070e46bbae7932673db2909",
      ".tmp/pdf-viewer/publish/captures/desktop/damaged.png": "e3e007e3810f729dcadfcc2af9f43a5b370ace4495fdbbc02a2fc6d7fc6126d1",
      ".tmp/pdf-viewer/publish/captures/phone/damaged.png": "cb388b9c47dd802c583f23e9a2a393e5b31ce3b7bfc42b8177696df855c63aa6",
      ".tmp/pdf-viewer/publish/captures/desktop/protected-document.png": "5a8565c2a4ebd6269f2865196824966c73f8d4cc5e52d81bf05cfcd7968984ee",
      ".tmp/pdf-viewer/publish/captures/phone/protected-document.png": "08420f82fbc7dc08871a5438066c9a66565ca7cfee552165df42c4218a4ac1d7",
      ".tmp/pdf-viewer/publish/captures/desktop/timeout.png": "cc8e6bf2003b2d87b43908217df01cf2e664b5cceaa76da5c10d662aecaa1c77",
      ".tmp/pdf-viewer/publish/captures/phone/timeout.png": "0b748036ab0d55dd9c791da581896aaab4a2febf64b5382e537911d91a490538",
      ".tmp/pdf-viewer/publish/captures/desktop/limit.png": "f181311825e7d27943176328bd4531d57ce1908bba7c9624808c3727c5c324eb",
      ".tmp/pdf-viewer/publish/captures/phone/limit.png": "d496743a51f52f41155c4735dc9fe2da33693d68a29b5da86458c6bed0c53709",
      ".tmp/pdf-viewer/publish/captures/desktop/worker-error.png": "f3d0b8c70e6ddcc3a4bf7b3869d42fc6d1e6a02a5d8614b66bde1918aee5ae74",
      ".tmp/pdf-viewer/publish/captures/phone/worker-error.png": "53ca3f5b89977ec3092400bc8e0d8ebb660565af313bcb4c36ef7a7802e39e24",
      ".tmp/pdf-viewer/publish/captures/desktop/reopened.png": "49402e829a9ff9607c763e54702abcd8d509853b47d370a7cbc32981be182e89",
      ".tmp/pdf-viewer/publish/captures/phone/reopened.png": "4377ed2de0d4970a43962ecd7d131f3ba44a5d3ce65077a1b7c0cfe638178f9f"
    },
    "verdict": "pass",
    "review": {
      "desktop/approval": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "The host offers a single preview or cancellation.",
        "visual_verdict": "pass",
        "visual": "The dialog separates the path and action buttons."
      },
      "phone/approval": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/approval.png",
        "simplicity_verdict": "pass",
        "simplicity": "The host offers a single preview or cancellation.",
        "visual_verdict": "pass",
        "visual": "The dialog separates the path and action buttons."
      },
      "desktop/denied": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "A retry action stays available.",
        "visual_verdict": "pass",
        "visual": "The denial replaces document content."
      },
      "phone/denied": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/denied.png",
        "simplicity_verdict": "pass",
        "simplicity": "A retry action stays available.",
        "visual_verdict": "pass",
        "visual": "The denial replaces document content."
      },
      "desktop/damaged": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/damaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single message identifies the damaged file.",
        "visual_verdict": "pass",
        "visual": "No sheet or stale controls compete with the message."
      },
      "phone/damaged": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/damaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single message identifies the damaged file.",
        "visual_verdict": "pass",
        "visual": "No sheet or stale controls compete with the message."
      },
      "desktop/password": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/protected-document.png",
        "simplicity_verdict": "pass",
        "simplicity": "The viewer explains why this document cannot open.",
        "visual_verdict": "pass",
        "visual": "The message fits without an unusable password field."
      },
      "phone/password": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/protected-document.png",
        "simplicity_verdict": "pass",
        "simplicity": "The viewer explains why this document cannot open.",
        "visual_verdict": "pass",
        "visual": "The message fits without an unusable password field."
      },
      "desktop/timeout": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can reopen the preview.",
        "visual_verdict": "pass",
        "visual": "The complete recovery instruction fits."
      },
      "phone/timeout": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The user can reopen the preview.",
        "visual_verdict": "pass",
        "visual": "The complete recovery instruction fits."
      },
      "desktop/limit": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message identifies the preview limit.",
        "visual_verdict": "pass",
        "visual": "No blank sheet hides the status."
      },
      "phone/limit": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/limit.png",
        "simplicity_verdict": "pass",
        "simplicity": "The message identifies the preview limit.",
        "visual_verdict": "pass",
        "visual": "No blank sheet hides the status."
      },
      "desktop/worker-error": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/worker-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry instruction replaces the reader.",
        "visual_verdict": "pass",
        "visual": "The recovery message has room to wrap."
      },
      "phone/worker-error": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/worker-error.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single retry instruction replaces the reader.",
        "visual_verdict": "pass",
        "visual": "The recovery message has room to wrap."
      },
      "desktop/reopened": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "The first page and controls return together.",
        "visual_verdict": "pass",
        "visual": "The new report replaces the previous status."
      },
      "phone/reopened": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/reopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "The first page and controls return together.",
        "visual_verdict": "pass",
        "visual": "The new report replaces the previous status."
      }
    }
  },
  {
    "id": "find-text",
    "attempt": 3,
    "revision": "3f7bd7bbd90c11cc09ae8d10b3232d0b82f7b15c on host 53e9dccbfb",
    "digest": "79e27724b6d7b2900f9a6f4ef82b82ce21169f9889685ec03f6e8ab439ce404c",
    "observed": "Selected text pasted into Find. A mixed-case query wrapped from the first to the eighth match and back. The empty, scan and incomplete states were distinct.",
    "resolution": "Rebuilt Kandev and installed the updated archive after removing the sample recipes. Repeated both managed browser projects, including the permission and Settings flows.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/reader.sha256",
      ".tmp/pdf-viewer/publish/browser.txt",
      ".tmp/pdf-viewer/publish/full.log",
      ".tmp/pdf-viewer/publish/unit.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/reader.sha256": "01b2aff7f893896e2357cd8aaa756baf9cd811273330fbf98463c18941f400af",
      ".tmp/pdf-viewer/publish/browser.txt": "db38bfcf346c820258e8b4c5dc462dbb0d8d8afeac48250d8d78e2ab2a189755",
      ".tmp/pdf-viewer/publish/full.log": "1ed649ac0ade8f172074632600a2a84034bf9aa8c35d204d541d2902dc593013",
      ".tmp/pdf-viewer/publish/unit.log": "4c97f89beb8752b4707e8bac30b2abc12e167ab7461cc1525043e45e1c8d844f",
      ".tmp/pdf-viewer/publish/captures/desktop/selection.png": "81b1ec5a9c0d67f322d17b95d4ad093591dd4856290ae799f12c080f692e46b2",
      ".tmp/pdf-viewer/publish/captures/phone/selection.png": "f50ad5f0e77ecc53953e19e2b83cfd655427e186ce6f725cdf6b4d69d6bae26f",
      ".tmp/pdf-viewer/publish/captures/desktop/searching.png": "615b77b4440d4bb4b9eb663c8f3c602815d036ba159eb11b03d481683755ee86",
      ".tmp/pdf-viewer/publish/captures/phone/searching.png": "eb8779c4b6b754d2cd5a17af1bf320a599e8a28159b9d9fdee60f86ec16acc04",
      ".tmp/pdf-viewer/publish/captures/desktop/match.png": "b945d5ed3b2cab6cc580617df9a04bd49315a384a53457e8a876c538c74c930d",
      ".tmp/pdf-viewer/publish/captures/phone/match.png": "0e495c88595ccf65b9093658266b6883545878a0aaa94871f6128bafa8728b10",
      ".tmp/pdf-viewer/publish/captures/desktop/no-matches.png": "3f63a2fb64a4e21abe1d0dea12d160cfa4ba0ef5e4e005365a671f3604ba7699",
      ".tmp/pdf-viewer/publish/captures/phone/no-matches.png": "e472cf37619b84ae6d0bfb369f6d0e3cccd58696abecf50683f7172f2ef6fae6",
      ".tmp/pdf-viewer/publish/captures/desktop/no-text.png": "0435d9a7f93f8dd95403703e747aa69998388e481af96f85d3f94876fcdebb36",
      ".tmp/pdf-viewer/publish/captures/phone/no-text.png": "49e4dcad6542b7ca348b03ebd185163ac817087e77a380d5fc777ef1cb9f0931",
      ".tmp/pdf-viewer/publish/captures/desktop/incomplete.png": "3ee9d1d017740a5c18151e257417578e135cc6e27451e9eaa45997748176ce57",
      ".tmp/pdf-viewer/publish/captures/phone/incomplete.png": "2730a08610618d517d082a3cf55aa4a1804fdfcf34f2fbbf2de1319d1e24d601"
    },
    "verdict": "pass",
    "review": {
      "desktop/selection": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Native text selection is available without an extra tool.",
        "visual_verdict": "pass",
        "visual": "The selection follows the enlarged heading."
      },
      "phone/selection": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/selection.png",
        "simplicity_verdict": "pass",
        "simplicity": "Native text selection is available without an extra tool.",
        "visual_verdict": "pass",
        "visual": "The selection follows the enlarged heading."
      },
      "desktop/searching": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/searching.png",
        "simplicity_verdict": "pass",
        "simplicity": "One live status accompanies the query.",
        "visual_verdict": "pass",
        "visual": "The status stays within the toolbar."
      },
      "phone/searching": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/searching.png",
        "simplicity_verdict": "pass",
        "simplicity": "One live status accompanies the query.",
        "visual_verdict": "pass",
        "visual": "The status stays within the toolbar."
      },
      "desktop/match": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/match.png",
        "simplicity_verdict": "pass",
        "simplicity": "The count and next and previous actions stay together.",
        "visual_verdict": "pass",
        "visual": "The outlined highlight follows the selected word."
      },
      "phone/match": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/match.png",
        "simplicity_verdict": "pass",
        "simplicity": "The count and next and previous actions stay together.",
        "visual_verdict": "pass",
        "visual": "The outlined highlight follows the selected word."
      },
      "desktop/no-matches": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/no-matches.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query can be edited directly.",
        "visual_verdict": "pass",
        "visual": "The empty result replaces the count without stale highlighting."
      },
      "phone/no-matches": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/no-matches.png",
        "simplicity_verdict": "pass",
        "simplicity": "The query can be edited directly.",
        "visual_verdict": "pass",
        "visual": "The empty result replaces the count without stale highlighting."
      },
      "desktop/no-text": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/no-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader explains why the search has no text.",
        "visual_verdict": "pass",
        "visual": "The scan stays visible below or above Find."
      },
      "phone/no-text": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/no-text.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader explains why the search has no text.",
        "visual_verdict": "pass",
        "visual": "The scan stays visible below or above Find."
      },
      "desktop/incomplete": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/incomplete.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader gives no misleading partial total.",
        "visual_verdict": "pass",
        "visual": "The status fits and the document stays available."
      },
      "phone/incomplete": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/incomplete.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reader gives no misleading partial total.",
        "visual_verdict": "pass",
        "visual": "The status fits and the document stays available."
      }
    }
  },
  {
    "id": "controls",
    "attempt": 3,
    "revision": "3f7bd7bbd90c11cc09ae8d10b3232d0b82f7b15c on host 53e9dccbfb",
    "digest": "79e27724b6d7b2900f9a6f4ef82b82ce21169f9889685ec03f6e8ab439ce404c",
    "observed": "Keyboard focus returned to Find. Widths 320, 360, 390, 767 and 768, a 568 by 320 file panel, a reduced viewport and two-contact pinch were exercised in Chromium. Touch targets measured at least 44 CSS pixels. Phone, keyboard height and tablet conditions were emulated.",
    "resolution": "Rebuilt Kandev and installed the updated archive after removing the sample recipes. Repeated both managed browser projects, including the permission and Settings flows.",
    "evidence": [
      ".tmp/pdf-viewer/publish/plugin.log",
      ".tmp/pdf-viewer/publish/reader.sha256",
      ".tmp/pdf-viewer/publish/browser.txt",
      ".tmp/pdf-viewer/publish/full.log",
      ".tmp/pdf-viewer/publish/unit.log"
    ],
    "sha256": {
      ".tmp/pdf-viewer/publish/plugin.log": "1f781d89025ffdf888eaa23e4a218b91284b684c4918bb1ea9b8f7c8192fa79b",
      ".tmp/pdf-viewer/publish/reader.sha256": "01b2aff7f893896e2357cd8aaa756baf9cd811273330fbf98463c18941f400af",
      ".tmp/pdf-viewer/publish/browser.txt": "db38bfcf346c820258e8b4c5dc462dbb0d8d8afeac48250d8d78e2ab2a189755",
      ".tmp/pdf-viewer/publish/full.log": "1ed649ac0ade8f172074632600a2a84034bf9aa8c35d204d541d2902dc593013",
      ".tmp/pdf-viewer/publish/unit.log": "4c97f89beb8752b4707e8bac30b2abc12e167ab7461cc1525043e45e1c8d844f",
      ".tmp/pdf-viewer/publish/captures/desktop/keyboard.png": "ca7bd255f7b5478e9565efb338ecb46b1df74f07c8bd9754a938cba13aa4f9a7",
      ".tmp/pdf-viewer/publish/captures/desktop/narrow-card.png": "ef96042fad85f5bba349ff30df3515db879217ac31e986d37ac7985fab6033eb",
      ".tmp/pdf-viewer/publish/captures/phone/pinch.png": "acee6c29720db0097942165a1c063967c2aa3720a968c6e5f601618bc056e8e0",
      ".tmp/pdf-viewer/publish/captures/phone/keyboard.png": "dd4fc228a032ce29eca6a3aecb2c26e4c0aab8566b409863720d6bebea9f4994",
      ".tmp/pdf-viewer/publish/captures/phone/landscape.png": "87e37c4263f8d3f36c67d969dc292fe5cd6a1401131712c8b0fde4dcd5b0a897",
      ".tmp/pdf-viewer/publish/captures/phone/fine-pointer.png": "1312d54f1987878a8161c16e3cf6fbfd610bc2915b2e045e9443c8261826f531",
      ".tmp/pdf-viewer/publish/captures/tablet/coarse.png": "81f01c9dd771a8c3c94d2af64244de3a71d76ef182bc692f925cebebfe6bfb01"
    },
    "verdict": "pass",
    "review": {
      "desktop/keyboard": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused query has an adjacent close action.",
        "visual_verdict": "pass",
        "visual": "The focused field stays visible inside the available height."
      },
      "desktop/narrow-card": {
        "capture": ".tmp/pdf-viewer/publish/captures/desktop/narrow-card.png",
        "simplicity_verdict": "pass",
        "simplicity": "Zoom and Find replace the expanded toolbar.",
        "visual_verdict": "pass",
        "visual": "All controls fit at the bottom of the narrow card."
      },
      "phone/pinch": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/pinch.png",
        "simplicity_verdict": "pass",
        "simplicity": "Two touch points zoom the page without opening a second panel.",
        "visual_verdict": "pass",
        "visual": "The page stays inside the viewer after scaling."
      },
      "phone/keyboard": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/keyboard.png",
        "simplicity_verdict": "pass",
        "simplicity": "The focused query has an adjacent close action.",
        "visual_verdict": "pass",
        "visual": "The focused field stays visible inside the available height."
      },
      "phone/landscape": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Navigation remains accessible in a short file panel.",
        "visual_verdict": "pass",
        "visual": "The bar fits across the bottom without covering the page."
      },
      "phone/fine-pointer": {
        "capture": ".tmp/pdf-viewer/publish/captures/phone/fine-pointer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The compact bar keeps page actions available.",
        "visual_verdict": "pass",
        "visual": "The field and icons fit below the 768 px breakpoint."
      },
      "tablet/coarse": {
        "capture": ".tmp/pdf-viewer/publish/captures/tablet/coarse.png",
        "simplicity_verdict": "pass",
        "simplicity": "Page controls remain available in tablet chat.",
        "visual_verdict": "pass",
        "visual": "In the 121 px card, the 44 px controls wrap to three rows and stay reachable."
      }
    }
  }
]
```
