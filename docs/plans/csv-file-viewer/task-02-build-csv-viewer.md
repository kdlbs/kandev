---
id: "02-build-csv-viewer"
title: "Build and verify the CSV viewer package"
specification_version: 1
status: done
wave: 2
depends_on:
  - "01-open-large-source-files"
plan: "plan.md"
requirements:
  - REQ-PLUGINS-CSV-VIEWER-001
acceptance_criteria:
  - AC-PLUGINS-CSV-VIEWER-001.1
  - AC-PLUGINS-CSV-VIEWER-001.2
  - AC-PLUGINS-CSV-VIEWER-001.3
  - AC-PLUGINS-CSV-VIEWER-001.4
  - AC-PLUGINS-CSV-VIEWER-001.5
  - AC-PLUGINS-CSV-VIEWER-001.6
system_design:
  - ../../specs/plugins/system-design/csv-file-viewer.md
---

# Build and verify the CSV viewer package

## Summary

Package a read-only CSV table that users can select in a Kandev file tab or the
phone file viewer. Use the [plan](plan.md) for repository and host revisions.

## Scope

1. Attach the dedicated template-based repository. Read its agent instructions.
   Replace the starter behavior with the CSV manifest and minimal server.
   Preserve package validation and the release safeguards.
2. Add a CSV indexing worker, preview component, scoped translations, and
   styles. Use sparse record offsets and decode only the requested page.
3. Build the host-platform archive and exercise it in two disposable browser
   projects. Document how to install the archive and which CSV variants it reads.

The plugin owns `manifest.yaml`, `server/`, the source and build files for the
UI bundle and worker, the parser tests, the package smoke runner, and `README.md`.
Keep the Go module, selected SDK, manifest, Makefile, and lockfiles consistent.
Reuse the template's file viewer lifecycle recipe and the STL plugin's
package smoke runner pattern. The host test fixture uses STL-specific filenames,
so write a CSV flow that reuses its package upload and task fixture helpers.
Keep any transient host test entry points out of the committed host tree.

## Exclusions

Host and SDK changes, rich chat CSV rendering, live plugin publication,
marketplace registration, and spreadsheet editing are outside this work order.

## Acceptance

1. The validated archive installs and offers **CSV viewer** for CSV only.
   Text opens first on desktop and phone. Returning to text preserves edits.
2. CSV cells retain row order and literal values. Users can change the header
   setting, move between pages, jump to a page, and read every column.
   The installed package can preview CSV files up to 64 MiB with the host
   fallback and the stated record and column limits.
3. Errors and limits show a specific message. External-file admission remains
   host-owned. Rapid switching and disable stop work and prevent stale results.

## ASCII UI preview

### UI-01 CSV table

See the [combined desktop and phone views](plan.md#ui-01-csv-table).
The phone opens Files, opens the file, then enters the CSV viewer from
**Open with**. The table owns the scroll area. The controls remain visible.

```text
| < Files    orders.csv      |
| [Open as text]             |
| [x] First row is header    |
| Item         | Quantity    | ...
| Paper clips  |       24    |
| Rows 1-25 of 82            |
| Page [1] of 4  [Go]        |
| [Previous]          [Next] |
```

### UI-02 Preview status

See the [status preview](plan.md#ui-02-preview-status). Replace the table with
the status message. Keep the host text action. Keep the header setting when
it can reveal a header-only record as data.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/use-file-rename-promotion.test.tsx",
    "apps/web/components/task/tablet-file-admission.test.tsx",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/lib/plugins/file-viewer-selection.test.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-actions.test.ts",
    "apps/web/components/task/task-center-panel-restoration.ts",
    "apps/web/components/task/task-center-panel-restoration.test.ts",
    "apps/web/hooks/file-editor-state.ts",
    "apps/web/hooks/use-file-editors.ts",
    "apps/web/hooks/use-file-editors.open-action.test.tsx",
    "apps/web/hooks/use-task-center-file-open.ts",
    "apps/web/e2e/tests/plugins/file-viewer-flow.ts",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "docs/public/plugins.md"
  ],
  "scenarios": [
    {
      "owner": "02-build-csv-viewer",
      "id": "package",
      "ac": [
        "AC-PLUGINS-CSV-VIEWER-001.1",
        "AC-PLUGINS-CSV-VIEWER-001.2",
        "AC-PLUGINS-CSV-VIEWER-001.3",
        "AC-PLUGINS-CSV-VIEWER-001.4",
        "AC-PLUGINS-CSV-VIEWER-001.5",
        "AC-PLUGINS-CSV-VIEWER-001.6"
      ],
      "surfaces": [
        "desktop/last",
        "phone/last"
      ],
      "cadence": "integrated",
      "setup": "Install the CSV archive on the development host in both Chromium projects.",
      "action": "Open text, select the viewer, navigate quoted records and jump to the last page of a large file. Cancel external access and disable the plugin.",
      "expected": "Keep text edits, literal values and page boundaries. Show input errors, contain horizontal scrolling and stop pending work on disposal.",
      "check": "Run the plugin unit tests, package verification and browser smoke tests. Inspect both last pages."
    }
  ]
}
```

## Verification

Start with failing tests for quoted multiline records, literal values, ragged
records, invalid encoding and quoting, and the size and shape limits. Add page
boundary checks with quoted multiline records and both header settings.
Exercise the last page of a valid 64 MiB fixture in worker tests. Assert that
the index stays within its budget and only one decoded page reaches the UI.
Cover superseded page requests and preview disposal. Reuse the template's
existing abort tests for behavior they already cover.

Run from the plugin root after setting `KANDEV_HOST_SOURCE` to the absolute path
of the pinned Kandev checkout with Task 01 applied. Keep the template package
checksum verifier.

```sh
npm ci
make check-format test vet
make verify-package-host KANDEV_TOOLING="$KANDEV_HOST_SOURCE/apps/backend"
npm run test:package-smoke
```

The smoke script runs focused Playwright cases in `chromium` and
`mobile-chrome` against the real archive and a disposable Kandev instance.
Build or validate the pinned host artifacts before the script runs.

- **Desktop:** Verify text opens first. Enter CSV preview from **Open with**,
  check quoted and literal cells, change the header setting, page forward,
  and return to the unsaved text. Verify malformed and over-limit messages.
  Open a CSV above 10 MiB and jump directly to its last page.
- **Phone:** Enter through Files and **Open with**. Check the same rows,
  reach the last column inside the scroll area, and page forward. Open the
  large CSV and jump directly to its last page. Verify
  no page-wide horizontal overflow and measure actionable touch targets.
  Check containment at a narrow fine-pointer width.
- **Lifecycle:** Use an external CSV through the existing Ask flow. Verify
  that dismissing consent keeps the plugin byte read from starting. Verify
  that preview disposal prevents a stale result from appearing in a new file.
  Run a disable and re-enable cycle against the installed package.

## Risks and dependencies

The worker must load from the installed bundle under the host's content
security policy. Check this in the archive smoke test. The published npm SDK
declares the hook. Large-file verification requires the host fallback patch.

## Initial verification

The Linux x86-64 archive passed inventory and checksum validation. The six
plugin tests passed. They include a direct jump to the last page of a 64 MiB
CSV and disposal of pending reads and page requests. Formatting, Go vet,
package verifier tests, and dependency audit passed.

Desktop and mobile Chromium installed the archive on the patched Kandev
checkout. Both opened a 13.2 MiB CSV and jumped to page 440. The tests covered
quote handling, malformed and oversized records, external-file consent,
browser unload, and re-enable. The phone test reached the last column and
measured the touch controls. The desktop test confirmed unsaved text recovery
and measured controls in a narrow panel with a fine pointer. Both screenshots
were inspected. The smoke command used the Nix Playwright libraries through
`LD_LIBRARY_PATH`.

The archive targets a development host with Task 01 applied. Public release
qualification remains outside this work order.

On December 18, the plugin pinned the now-published frontend SDK to 0.4.0,
matching the Go SDK. `make verify-package` validated all five binaries and
the UI assets. Kandev 0.109.0 still needs the host fallback for CSV files above
10 MiB.

## Results

```json
[
  {
    "id": "package",
    "attempt": 1,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "cdc2075870146c540e15a6b792d5d395690c4030d398ebc4595951c0bef9c3f4",
    "observed": "Seven plugin tests passed. The archive passed checksum checks on all five targets. Desktop and phone opened the large CSV and reached page 440. Consent cancellation and viewer disposal stopped work. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/plugin.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt": "277787d891e6b5646de961c668180a6ec29dd5f3c8e5920b762694522e826bf7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c"
    },
    "verdict": "pass",
    "review": {
      "desktop/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "phone/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      }
    }
  },
  {
    "id": "package",
    "attempt": 2,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "3a6984d7077d3949f50317f3f7e85b0a8812c7e2bf8b1f6c0d75a53ee8e3473a",
    "observed": "Seven plugin tests passed. The archive passed checksum checks on all five targets. Desktop and phone opened the large CSV and reached page 440. Consent cancellation and viewer disposal stopped work. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/plugin.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt": "ab92689a2e69fde12bba7eaf827b372160a08297fa3e0998a9656d25e73638bf",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests.",
    "review": {
      "desktop/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "phone/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      }
    }
  }
]
```
