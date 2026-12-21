---
id: "02-csv-pages"
specification_version: 1
title: "Read CSV pages on demand"
status: done
wave: 2
depends_on: ["01-host-ranges"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CSV-VIEWER-001
  - REQ-PLUGINS-FILE-VIEWERS-002
acceptance_criteria:
  - AC-PLUGINS-CSV-VIEWER-001.1
  - AC-PLUGINS-CSV-VIEWER-001.2
  - AC-PLUGINS-CSV-VIEWER-001.3
  - AC-PLUGINS-CSV-VIEWER-001.4
  - AC-PLUGINS-CSV-VIEWER-001.5
  - AC-PLUGINS-CSV-VIEWER-001.6
  - AC-PLUGINS-CSV-VIEWER-001.7
  - AC-PLUGINS-CSV-VIEWER-001.8
  - AC-PLUGINS-CSV-VIEWER-001.9
  - AC-PLUGINS-FILE-VIEWERS-002.6
  - AC-PLUGINS-FILE-VIEWERS-002.7
  - AC-PLUGINS-FILE-VIEWERS-002.8
system_design:
  - ../../specs/plugins/system-design/csv-file-viewer.md
  - ../../specs/plugins/system-design/file-viewers.md
---

# Read CSV pages on demand

## Summary

Use the attached viewer repository on a new branch from its updated
`origin/main`. Replace the eager parser with the
[incremental worker](../../specs/plugins/system-design/csv-file-viewer.md#parsing).
Exercise the installed archive with the Task 01 host.

## In scope

Request ranges through the host reader. Extend the existing scanner, worker,
page controls, localized errors, tests, README and release safeguards.
Pin the development packager to the pushed range-capable host revision.
Retain the capability-free runtime. Document required host support without
assigning a fictional released SDK or minimum version.

## Out of scope

Automatic full scans, persistent indexes, spreadsheet features, production
plugin source in the monorepo, marketplace submission and release.

## Acceptance

- Show the first page from a bounded prefix. Do not fetch while idle.
- Preserve record values across arbitrary boundaries, jumps and header changes.
- Reject stale reads. Verify the archive on desktop and phone and retain
  whole-file fixture coverage.

## ASCII UI preview

[UI-01](plan.md#ui-01-first-page-and-navigation) and
[UI-02](plan.md#ui-02-progress-totals-and-recovery) cover .7 to .9.

```text
Desktop
Rows 1-25     Page [1] [Go]    [Previous] [Next]

Phone
Rows 1-25
Page [1] [Go]
[Previous]     [Next]

Both
Loading page 440
Rows 10,976-11,000 of 11,000
Preview unavailable. [Retry preview]
```

Keep a single scrollable table and a fixed footer. Preserve the last
complete page on an invalid jump. Disable Next only on the last page
or while loading. Check phone safe areas and keyboard focus.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".github/scripts/e2e-tests-workflow-contract_test.py",
    "apps/web/e2e/scripts/kubernetes-pins.test.ts",
    "apps/backend/internal/system/database/stats_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/shell_snapshot_storage_test.go",
    "apps/web/hooks/use-file-rename-promotion.test.tsx",
    "apps/web/components/task/tablet-file-admission.test.tsx",
    "apps/web/lib/plugins/host.ts",
    "docs/plans/csv-file-viewer/plan.md",
    "docs/plans/csv-file-viewer/task-01-open-large-source-files.md",
    "docs/plans/csv-file-viewer/task-02-build-csv-viewer.md",
    "apps/backend/internal/plugins/manifest/manifest.go",
    "apps/backend/internal/plugins/manifest/file_viewers.go",
    "apps/backend/internal/plugins/manifest/file_viewers_test.go",
    "apps/backend/internal/plugins/handlers.go",
    "apps/backend/internal/plugins/service.go",
    "apps/backend/internal/plugins/file_preview_handlers.go",
    "apps/backend/internal/plugins/file_preview_handlers_test.go",
    "apps/backend/internal/plugins/file_preview_grants.go",
    "apps/backend/internal/plugins/file_preview_grants_test.go",
    "apps/backend/internal/plugins/file_preview_source.go",
    "apps/backend/internal/plugins/file_preview_policy.go",
    "apps/backend/internal/plugins/file_preview_security_test.go",
    "apps/backend/internal/backendapp/plugin_file_preview.go",
    "apps/backend/internal/backendapp/plugin_file_preview_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/webapp/payload.go",
    "apps/backend/internal/webapp/payload_test.go",
    "apps/backend/internal/agent/runtime/agentctl/client_file_preview.go",
    "apps/backend/internal/agent/runtime/agentctl/client_file_preview_test.go",
    "apps/backend/internal/agentctl/types/file_preview.go",
    "apps/backend/internal/agentctl/server/api/server.go",
    "apps/backend/internal/agentctl/server/api/file_preview.go",
    "apps/backend/internal/agentctl/server/api/file_preview_test.go",
    "apps/backend/internal/agentctl/server/process/file_preview.go",
    "apps/backend/internal/agentctl/server/process/file_preview_test.go",
    "apps/backend/internal/agentctl/server/process/file_preview_pool.go",
    "apps/backend/internal/agentctl/server/process/file_preview_pool_test.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
    "apps/web/lib/plugins/file-preview-client.ts",
    "apps/web/lib/plugins/file-preview-client.test.ts",
    "apps/web/lib/types/plugins.ts",
    "apps/web/lib/plugins/types.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/registry-file-viewers.test.ts",
    "apps/web/lib/plugins/active-plugin.ts",
    "apps/web/lib/plugins/active-plugin.test.ts",
    "apps/web/lib/plugins/file-viewer-selection.ts",
    "apps/web/lib/plugins/file-viewer-selection.test.ts",
    "apps/web/hooks/use-plugin-file-preview.ts",
    "apps/web/hooks/use-plugin-file-preview.test.tsx",
    "apps/web/components/task/plugin-file-preview.tsx",
    "apps/web/components/task/plugin-file-preview.test.tsx",
    "apps/web/components/task/file-browser-actions.test.ts",
    "apps/web/components/task/task-center-panel-restoration.test.ts",
    "apps/web/hooks/use-file-editors.open-action.test.tsx",
    "apps/web/src/boot-payload.ts",
    "apps/web/src/boot-payload.test.ts",
    "apps/web/src/locales/en/plugins.json",
    "apps/web/src/locales/fr/plugins.json",
    "apps/web/src/locales/ja/plugins.json",
    "apps/web/src/locales/ko/plugins.json",
    "apps/web/src/locales/pseudo/plugins.json",
    "apps/web/src/locales/pt-pt/plugins.json",
    "apps/web/src/locales/zh-cn/plugins.json",
    "apps/web/src/locales/zh-hk/plugins.json",
    "apps/web/src/locales/zh-tw/plugins.json",
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/packages/plugin-sdk/test/packed-consumer.node.mjs",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "docs/decisions/2026-12-20-file-viewer-range-reads.md",
    ".changelog/pr-6002.json",
    "docs/public/plugins-authoring.md",
    "docs/public/plugins-manifest.md",
    "docs/public/plugins.md",
    "docs/plans/plugins/PLUGIN-API.md",
    "apps/backend/cmd/plugin-fixture/fixture-package/manifest.yaml",
    "apps/web/e2e/fixtures/plugins/prompt-history-plugin/bundle.js",
    "apps/web/e2e/tests/plugins/file-viewer-flow.ts",
    "apps/web/e2e/tests/plugins/file-viewer.spec.ts",
    "apps/web/e2e/tests/plugins/mobile-file-viewer.spec.ts",
    "apps/web/components/task/mobile/mobile-file-viewer-panel.tsx",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/task-center-panel-restoration.ts",
    "apps/web/hooks/file-editor-state.ts",
    "apps/web/hooks/use-file-editors.ts",
    "apps/web/hooks/use-task-center-file-open.ts"
  ],
  "scenarios": [
    {
      "owner": "02-csv-pages",
      "surfaces": [],
      "id": "records",
      "ac": [
        "AC-PLUGINS-CSV-VIEWER-001.2",
        "AC-PLUGINS-CSV-VIEWER-001.3",
        "AC-PLUGINS-CSV-VIEWER-001.4",
        "AC-PLUGINS-CSV-VIEWER-001.5",
        "AC-PLUGINS-CSV-VIEWER-001.8",
        "AC-PLUGINS-CSV-VIEWER-001.9"
      ],
      "setup": "Use in-memory range readers that split CSV records and a delayed reader.",
      "action": "Read pages with both header modes, jump past EOF, backtrack and interrupt pending work.",
      "expected": "Complete literal values and exact totals at EOF. No speculative scan, unbounded cache or stale rows.",
      "check": "Run plugin tests/csv.test.js and tests/preview.test.js via make test. Inspect byte ranges and index size."
    },
    {
      "owner": "02-csv-pages",
      "id": "paging",
      "cadence": "integrated",
      "ac": [
        "AC-PLUGINS-CSV-VIEWER-001.1",
        "AC-PLUGINS-CSV-VIEWER-001.2",
        "AC-PLUGINS-CSV-VIEWER-001.3",
        "AC-PLUGINS-CSV-VIEWER-001.4",
        "AC-PLUGINS-CSV-VIEWER-001.6",
        "AC-PLUGINS-CSV-VIEWER-001.7",
        "AC-PLUGINS-CSV-VIEWER-001.8",
        "AC-PLUGINS-FILE-VIEWERS-002.6"
      ],
      "setup": "Install the built plugin. Use small, 13.2 MiB and greater than 64 MiB fixtures.",
      "action": "Open from Files, hold subsequent reads, page by keyboard and touch, jump forward and backward and restore.",
      "expected": "At most 64 KiB for the first short page. No idle fetch. Correct values, totals and disabled controls at EOF. Text edits survive.",
      "check": "Run both named Playwright projects and test:package-smoke. Compare traffic with the baseline and inspect UI-01 and UI-02 screenshots.",
      "surfaces": [
        "desktop/first",
        "phone/first",
        "desktop/last",
        "phone/last",
        "narrow/controls"
      ]
    },
    {
      "owner": "02-csv-pages",
      "id": "recovery",
      "cadence": "integrated",
      "ac": [
        "AC-PLUGINS-CSV-VIEWER-001.4",
        "AC-PLUGINS-CSV-VIEWER-001.5",
        "AC-PLUGINS-CSV-VIEWER-001.9",
        "AC-PLUGINS-FILE-VIEWERS-002.7",
        "AC-PLUGINS-FILE-VIEWERS-002.8"
      ],
      "setup": "Use an external CSV, delayed requests, an oversized file and a malformed later record.",
      "action": "Dismiss, approve and replace the target. Retry, switch files and disable during a jump. Open invalid files.",
      "expected": "No data before consent or across revisions. Retry requires fresh admission. Errors and limits remain legible on both layouts.",
      "check": "Inspect request counts, aborts, table values and UI-02 in both installed plugin tests. Verify legacy fixture recovery.",
      "surfaces": [
        "desktop/retry",
        "phone/retry",
        "desktop/limit",
        "phone/limit",
        "desktop/invalid",
        "phone/invalid"
      ]
    }
  ]
}
```

## Verification

Run from the host root on the same host and plugin revisions. Use the
local Playwright libraries on Nix. The runner must restore its temporary
test entries and stop all disposable processes on success or failure.

```bash
set -eu
export KANDEV_HOST_SOURCE="$PWD"
export KANDEV_SERVER_HOST=127.0.0.1
plugin="$PWD/../kandev-plugin-csv-viewer-main"
if [ -d /nix/store ]; then
  for lib in /nix/store/*-kandev-builtin-playwright-libs/lib; do
    if [ -d "$lib" ]; then export LD_LIBRARY_PATH="$lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"; fi
  done
fi
(cd "$plugin" && npm ci && make sdk-check check-format test vet audit && make verify-package KANDEV_TOOLING="$KANDEV_HOST_SOURCE/apps/backend")
python3 .github/scripts/e2e-tests-workflow-contract_test.py
(cd apps && pnpm --filter @kandev/web exec vitest run --retry=0 e2e/scripts/kubernetes- e2e/scripts/run-e2e.test.ts)
make build-backend build-web-e2e build-e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps && pnpm --filter @kandev/web e2e:run --host --no-build --shards 1 --project chromium tests/plugins/file-viewer.spec.ts)
(cd apps && pnpm --filter @kandev/web e2e:run --host --no-build --shards 1 --project mobile-chrome tests/plugins/mobile-file-viewer.spec.ts)
(cd "$plugin" && npm run test:package-smoke && git diff --check && git rev-parse HEAD && sha256sum "$(make -s package-file)")
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

For the first-page test, compare the same 13.2 MiB fixture with the previous
version. Assert offsets, request lengths and actual response sizes excluding
the completion marker. Block a second range until explicit navigation.
The first page must render and idle without it. Fail on any whole-file call.
Also use a valid source over 64 MiB. Verify page one, Next and a backward
jump without fetching the tail. Reach page 440 of the original fixture,
verify the final cell and exact totals, then try page 441. Split UTF-8,
escaped quotes, CRLF and quoted newlines at every possible byte in small
parser fixtures. Cover empty, header-only, 25-row, ragged, oversized and
malformed records. Exercise an unseen malformed suffix only on navigation.

For recovery, cancel an external prompt, approve once, cross a range
boundary and replace the file before the next request. Verify no mixed
rows. Retry with fresh consent. Switch files during a delayed jump and
disable the plugin. Verify cancellation and no late update. Check that
restored selections admit again. Inspect screenshots at desktop, phone
and narrow fine-pointer widths. Record keyboard and touch usability,
layout simplicity and visual quality separately.

## Files likely touched

In the plugin repository, edit `manifest.yaml`, `.kandev-tooling-ref`,
`Makefile`, `src/{bundle,csv,preview,worker,translations}.js`, `src/viewer.css`,
`tests/{csv,preview}.test.js`, `e2e/csv-viewer.case.ts`, `README.md` and
the screenshots. Check `scripts/test-host.mjs` and CI packaging paths.
Keep the plugin diff in its own PR.

## Dependencies

Task 01 provides the typed contract, development packager and test host.
Record the plugin base, exact commit, clean status and archive hash with
every integrated attempt. The host manifest tracks host-relative files only.
Recheck the installed package if either repository changes.

## Risks

A distant jump can transfer the intervening records. A short response
can appear to end a valid row. Validate framing and never infer EOF from
a short read. Do not accumulate a full-file index per row.

## Parallelism

Sequential.

## Inputs

Use both designs, the existing worker tests and the package smoke runner.
Preserve the old proof separately from the range checks.

## Results

```json
[
  {
    "id": "records",
    "attempt": 1,
    "revision": "5b046dcd3aba921ea2742c7613ebf406b481262a",
    "digest": "2055a8338c51b38ee3537da59768d06a82effc4899b0184a125a65d5b0df0475",
    "observed": "The old parser lacked openCsv. Split UTF-8, escaped quotes, malformed suffixes, EOF, backtracking and disposal passed. CSV plugin af90457753b17d7582110d1ddef2d65db24b6fc6 from 20c793c08117b2b3161e08c0855336b756cce03e. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/plugred.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/packfinal.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rroundtrip.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/plugred.txt": "11b1e802e3f2ffcdedaa1d862878377caf1259b2e5671e3c2106044426c28f57",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/packfinal.txt": "f936964de012d184ee6d4c3a2c65ac9a5cf0e5dcaff2a47765585b7541792131",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rroundtrip.txt": "4eebd92d349df3dc51c7c291d19204e3c6ca984f99ec08ff8eeee0476583ba3d"
    },
    "verdict": "pass"
  },
  {
    "id": "paging",
    "attempt": 1,
    "revision": "5b046dcd3aba921ea2742c7613ebf406b481262a",
    "digest": "2055a8338c51b38ee3537da59768d06a82effc4899b0184a125a65d5b0df0475",
    "observed": "Desktop and mobile loaded the first 25 rows using 65536 payload bytes and one completion byte. Both reached page 440 and navigated a source above 64 MiB. CSV plugin af90457753b17d7582110d1ddef2d65db24b6fc6 from 20c793c08117b2b3161e08c0855336b756cce03e. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rsmoke.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rlegacy.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rsmoke.txt": "c1749a583980b101efb6f78397586f0abeaf00608c79245f89b5af4e843bb235",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rlegacy.txt": "03e94e609073dfbf343a587f581b3c5de77372784b7f8aae7ad7ff231a5114b4",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-first.png": "9160e13ca4c19d07c1e04386a2fbe8a4eb43633d8bc4b430d9194bc619860073",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-first.png": "f831d624e97c235f5aeaf90576b2ba5340e2b28486fad3939981eec4d17202f7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/narrow-controls.png": "8ab0cb8f892a3325ae145387babbf977228fcfc20d31d2f08a6139543fda232a"
    },
    "verdict": "pass",
    "review": {
      "desktop/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "phone/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "desktop/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "phone/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "narrow/controls": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/narrow-controls.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The page input and Go stay together above the Previous and Next buttons.",
        "visual": "At 390 pixels wide the footer wraps without clipping labels. The controls retain touch height."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "5b046dcd3aba921ea2742c7613ebf406b481262a",
    "digest": "2055a8338c51b38ee3537da59768d06a82effc4899b0184a125a65d5b0df0475",
    "observed": "Consent cancellation sent no reads. Changing the file required a retry and new approval. Invalid input and record limits produced errors. Unloading the viewer interrupted the pending jump. CSV plugin af90457753b17d7582110d1ddef2d65db24b6fc6 from 20c793c08117b2b3161e08c0855336b756cce03e. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rsmoke.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rlegacy.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rsmoke.txt": "c1749a583980b101efb6f78397586f0abeaf00608c79245f89b5af4e843bb235",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/rlegacy.txt": "03e94e609073dfbf343a587f581b3c5de77372784b7f8aae7ad7ff231a5114b4",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-retry.png": "2d8927dad9aa0e24f6c42fb086325283b0e94afdccf95a35b73f121545267962",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-limit.png": "7334677408292dd1f8bbc533667ab79b1382856d39d738fb61b81ecfb69608f0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-invalid.png": "7e780dcb37cdd1b59e7931cee3fb6eb1e4efec9f1e5a5e520e5304d1152e3641",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-retry.png": "da67c04fec222f34f387df09ebf7dee98cea139879cf2d7d6601b7fe680cc244",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-limit.png": "8680508dca0b6e3e91f84240f7d40ed1ffe3ce0fdeb5849b4e6e61aed62f021a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-invalid.png": "a019f87394a2cf848e93c45a6ad096448f6cb44799ca2bc08e885be4d972a3d3"
    },
    "verdict": "pass",
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "desktop/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "phone/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/phone-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      }
    }
  },
  {
    "id": "records",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9612017679108b0818e9a4263f6bc2e5c9b7cc2217005a58ca398f7582ac863d",
    "observed": "All seven plugin tests passed, including split UTF-8, escaped quotes, malformed data, backward paging and disposal. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/plugin.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards."
  },
  {
    "id": "paging",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9612017679108b0818e9a4263f6bc2e5c9b7cc2217005a58ca398f7582ac863d",
    "observed": "Desktop and phone opened the first page with one 64 KiB window, reached page 440 and navigated beyond 64 MiB. Both legacy viewer tests passed. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt": "277787d891e6b5646de961c668180a6ec29dd5f3c8e5920b762694522e826bf7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt": "7c72cb0631cd3d1cfd343203c02a4562b02dec149bcd26aedd0a4e9f8f5f38b3",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-first.png": "9160e13ca4c19d07c1e04386a2fbe8a4eb43633d8bc4b430d9194bc619860073",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-first.png": "f831d624e97c235f5aeaf90576b2ba5340e2b28486fad3939981eec4d17202f7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/narrow-controls.png": "ed078c40326adfec5cc2b98e8c4a0553d196076cad2ec1b808483b05ce7902b3"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards.",
    "review": {
      "desktop/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "phone/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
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
      },
      "narrow/controls": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/narrow-controls.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The page input and Go stay together above the Previous and Next buttons.",
        "visual": "At 390 pixels wide the footer wraps without clipping labels. The controls retain touch height."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 2,
    "revision": "b59314c23997e4f3a07c7f46ce9ffb3084d19f4e",
    "digest": "9612017679108b0818e9a4263f6bc2e5c9b7cc2217005a58ca398f7582ac863d",
    "observed": "The browser tests verified cancellation before the first read, retry after a file change, invalid input, limits and interruption during a jump. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/smoke2.txt": "277787d891e6b5646de961c668180a6ec29dd5f3c8e5920b762694522e826bf7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/legacy2.txt": "7c72cb0631cd3d1cfd343203c02a4562b02dec149bcd26aedd0a4e9f8f5f38b3",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-retry.png": "2d8927dad9aa0e24f6c42fb086325283b0e94afdccf95a35b73f121545267962",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-retry.png": "da67c04fec222f34f387df09ebf7dee98cea139879cf2d7d6601b7fe680cc244",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-limit.png": "7334677408292dd1f8bbc533667ab79b1382856d39d738fb61b81ecfb69608f0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-limit.png": "8680508dca0b6e3e91f84240f7d40ed1ffe3ce0fdeb5849b4e6e61aed62f021a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-invalid.png": "7e780dcb37cdd1b59e7931cee3fb6eb1e4efec9f1e5a5e520e5304d1152e3641",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-invalid.png": "a019f87394a2cf848e93c45a6ad096448f6cb44799ca2bc08e885be4d972a3d3"
    },
    "verdict": "pass",
    "resolution": "Updated main and repeated verification with delayed viewer startup and stale restoration guards.",
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "desktop/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "phone/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/finish/phone-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      }
    }
  },
  {
    "id": "records",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "9b907eaced4ab9b46d6b9c9c78947f7457dcc729ae283f5ab7f6fa244e70ce40",
    "observed": "All seven plugin tests passed, including split UTF-8, escaped quotes, malformed data, backward paging and disposal. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/plugin.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests."
  },
  {
    "id": "paging",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "9b907eaced4ab9b46d6b9c9c78947f7457dcc729ae283f5ab7f6fa244e70ce40",
    "observed": "Desktop and phone opened the first page with one 64 KiB window, reached page 440 and navigated beyond 64 MiB. Both legacy viewer tests passed. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt": "ab92689a2e69fde12bba7eaf827b372160a08297fa3e0998a9656d25e73638bf",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt": "9a0fc6224878eb23ff887d413621a94024a249c67be887199c611d58f796da6d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-first.png": "9160e13ca4c19d07c1e04386a2fbe8a4eb43633d8bc4b430d9194bc619860073",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-first.png": "f831d624e97c235f5aeaf90576b2ba5340e2b28486fad3939981eec4d17202f7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/narrow-controls.png": "b28772eef64c444317896b74fc8d39d4a53cca6aea87174a74d4703cf5113411"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests.",
    "review": {
      "desktop/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "phone/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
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
      },
      "narrow/controls": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/narrow-controls.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The page input and Go stay together above the Previous and Next buttons.",
        "visual": "At 390 pixels wide the footer wraps without clipping labels. The controls retain touch height."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 3,
    "revision": "891ea85295710dd0baa68b8e58bb420762d4c131",
    "digest": "9b907eaced4ab9b46d6b9c9c78947f7457dcc729ae283f5ab7f6fa244e70ce40",
    "observed": "The browser tests verified cancellation before the first read, retry after a file change, invalid input, limits and interruption during a jump. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/smoke3.txt": "ab92689a2e69fde12bba7eaf827b372160a08297fa3e0998a9656d25e73638bf",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/legacy3.txt": "9a0fc6224878eb23ff887d413621a94024a249c67be887199c611d58f796da6d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-retry.png": "2d8927dad9aa0e24f6c42fb086325283b0e94afdccf95a35b73f121545267962",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-retry.png": "da67c04fec222f34f387df09ebf7dee98cea139879cf2d7d6601b7fe680cc244",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-limit.png": "7334677408292dd1f8bbc533667ab79b1382856d39d738fb61b81ecfb69608f0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-limit.png": "8680508dca0b6e3e91f84240f7d40ed1ffe3ce0fdeb5849b4e6e61aed62f021a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-invalid.png": "7e780dcb37cdd1b59e7931cee3fb6eb1e4efec9f1e5a5e520e5304d1152e3641",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-invalid.png": "a019f87394a2cf848e93c45a6ad096448f6cb44799ca2bc08e885be4d972a3d3"
    },
    "verdict": "pass",
    "resolution": "Verified the editor instance and clean placeholder before publishing a read. Repeated the affected host and installed viewer tests.",
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "desktop/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "phone/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ownership/phone-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      }
    }
  },
  {
    "id": "records",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "b8ba475248111c836f2d280f54c83deb23f83b2722259aa946820cb240f71eae",
    "observed": "All seven plugin tests passed, including split UTF-8, escaped quotes, malformed data, backward paging and disposal. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/plugin.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer."
  },
  {
    "id": "paging",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "b8ba475248111c836f2d280f54c83deb23f83b2722259aa946820cb240f71eae",
    "observed": "Desktop and phone opened the first page with one 64 KiB window, reached page 440 and navigated beyond 64 MiB. Both legacy viewer tests passed. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/smoke4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/legacy4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/smoke4.txt": "090cd9679061163a6f3b95c2451dbd41553252490b4f57b0a3844fd70b2a7241",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/legacy4.txt": "bdd2a59f3bc974d06eec11b2f008fcdc8ee4ccb62e401e8e4536c40a21194b25",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-first.png": "9160e13ca4c19d07c1e04386a2fbe8a4eb43633d8bc4b430d9194bc619860073",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-first.png": "f831d624e97c235f5aeaf90576b2ba5340e2b28486fad3939981eec4d17202f7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/narrow-controls.png": "80ab0562d28671846199200c50e64e88346e8cbac8de87b674ecdf49e742d7d6"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer.",
    "review": {
      "desktop/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "phone/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "desktop/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "phone/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "narrow/controls": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/narrow-controls.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The page input and Go stay together above the Previous and Next buttons.",
        "visual": "At 390 pixels wide the footer wraps without clipping labels. The controls retain touch height."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 4,
    "revision": "b14081d03d5ba96e04794db162adc681e0e63060",
    "digest": "b8ba475248111c836f2d280f54c83deb23f83b2722259aa946820cb240f71eae",
    "observed": "The browser tests verified cancellation before the first read, retry after a file change, invalid input, limits and interruption during a jump. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/smoke4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/legacy4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/smoke4.txt": "090cd9679061163a6f3b95c2451dbd41553252490b4f57b0a3844fd70b2a7241",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/legacy4.txt": "bdd2a59f3bc974d06eec11b2f008fcdc8ee4ccb62e401e8e4536c40a21194b25",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-retry.png": "2d8927dad9aa0e24f6c42fb086325283b0e94afdccf95a35b73f121545267962",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-retry.png": "da67c04fec222f34f387df09ebf7dee98cea139879cf2d7d6601b7fe680cc244",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-limit.png": "7334677408292dd1f8bbc533667ab79b1382856d39d738fb61b81ecfb69608f0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-limit.png": "8680508dca0b6e3e91f84240f7d40ed1ffe3ce0fdeb5849b4e6e61aed62f021a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-invalid.png": "7e780dcb37cdd1b59e7931cee3fb6eb1e4efec9f1e5a5e520e5304d1152e3641",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-invalid.png": "a019f87394a2cf848e93c45a6ad096448f6cb44799ca2bc08e885be4d972a3d3"
    },
    "verdict": "pass",
    "resolution": "Retained the upstream database and shell snapshot test fixes. Rechecked the merged host and installed viewer.",
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "desktop/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "phone/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/base-update/phone-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      }
    }
  },
  {
    "id": "records",
    "attempt": 5,
    "revision": "fb24ceda286aa7d2be2adc3dc044eed1b5fa29f3",
    "digest": "3833aa3a4a420dd7df5baa4140a067f468b77c1e9401ae4583475f53ba8b89a0",
    "observed": "All seven plugin tests passed, including split UTF-8, escaped quotes, malformed data, backward paging and disposal. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/plugin.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/plugin.txt": "ebdc14a23331f66809b1610c4e08a0e8ddd1afa6dbbef177a2015464ddfbbeea"
    },
    "verdict": "pass",
    "resolution": "Moved the E2E version assertion to the existing test that runs the backend build step. The viewer, package and rendered inputs are unchanged."
  },
  {
    "id": "paging",
    "attempt": 5,
    "revision": "fb24ceda286aa7d2be2adc3dc044eed1b5fa29f3",
    "digest": "3833aa3a4a420dd7df5baa4140a067f468b77c1e9401ae4583475f53ba8b89a0",
    "observed": "Desktop and phone opened the first page with one 64 KiB window, reached page 440 and navigated beyond 64 MiB. Both legacy viewer tests passed. All 28 workflow tests and 68 web tests passed. The build received the expected version. The test rejected an incorrect version. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/smoke4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/legacy4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/kube-red.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/version-green.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/version-negative.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/pin-command.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/smoke4.txt": "090cd9679061163a6f3b95c2451dbd41553252490b4f57b0a3844fd70b2a7241",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/legacy4.txt": "bdd2a59f3bc974d06eec11b2f008fcdc8ee4ccb62e401e8e4536c40a21194b25",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/kube-red.txt": "bd952b82ad92ef08f76f6185abd2a2dc9518a6c753f04762ae2ac9e0fcdcc41c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/version-green.txt": "826ac7eb6ef3497da45f6e99fce041f3517fe90908cc1f6ca6b8e1ce9331bf49",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/version-negative.txt": "938585a8b8c51f31a33bf988daad3b7c7b38d35be0d8330a48d7d06ec26b51f1",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/pin-command.txt": "425d43ed13fe89c610365abb3252be75b00449e810afbf2c0d93d877ae4f85b7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-first.png": "9160e13ca4c19d07c1e04386a2fbe8a4eb43633d8bc4b430d9194bc619860073",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-first.png": "f831d624e97c235f5aeaf90576b2ba5340e2b28486fad3939981eec4d17202f7",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-last.png": "597189ecec6dc69c7a3a200be765170c151e2e62fdf0aed1f6d72bb5df8a474d",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-last.png": "60d257e1e0656790423be345edab1aec0a152acc3206ec8eae6951b04ce7d13c",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/narrow-controls.png": "80ab0562d28671846199200c50e64e88346e8cbac8de87b674ecdf49e742d7d6"
    },
    "verdict": "pass",
    "resolution": "Moved the E2E version assertion to the existing test that runs the backend build step. The viewer, package and rendered inputs are unchanged.",
    "review": {
      "desktop/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "phone/first": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-first.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows 25 rows without asking for an initial page or an exact count.",
        "visual": "The row range is distinct from the jump field. Horizontal scrolling stays inside the table."
      },
      "desktop/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "phone/last": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-last.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Shows exact totals beside the page input and disables Next.",
        "visual": "The last row range and total remain legible alongside the page controls."
      },
      "narrow/controls": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/narrow-controls.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The page input and Go stay together above the Previous and Next buttons.",
        "visual": "At 390 pixels wide the footer wraps without clipping labels. The controls retain touch height."
      }
    }
  },
  {
    "id": "recovery",
    "attempt": 5,
    "revision": "fb24ceda286aa7d2be2adc3dc044eed1b5fa29f3",
    "digest": "3833aa3a4a420dd7df5baa4140a067f468b77c1e9401ae4583475f53ba8b89a0",
    "observed": "The browser tests verified cancellation before the first read, retry after a file change, invalid input, limits and interruption during a jump. Plugin commit af90457753b17d7582110d1ddef2d65db24b6fc6. Archive SHA-256 2eb361169106512d03c7fe768299cbfc6c2c1afb9f5d4b7d20264ec53826e0b8.",
    "evidence": [
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/smoke4.txt",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/legacy4.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/smoke4.txt": "090cd9679061163a6f3b95c2451dbd41553252490b4f57b0a3844fd70b2a7241",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/legacy4.txt": "bdd2a59f3bc974d06eec11b2f008fcdc8ee4ccb62e401e8e4536c40a21194b25",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-retry.png": "2d8927dad9aa0e24f6c42fb086325283b0e94afdccf95a35b73f121545267962",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-retry.png": "da67c04fec222f34f387df09ebf7dee98cea139879cf2d7d6601b7fe680cc244",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-limit.png": "7334677408292dd1f8bbc533667ab79b1382856d39d738fb61b81ecfb69608f0",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-limit.png": "8680508dca0b6e3e91f84240f7d40ed1ffe3ce0fdeb5849b4e6e61aed62f021a",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-invalid.png": "7e780dcb37cdd1b59e7931cee3fb6eb1e4efec9f1e5a5e520e5304d1152e3641",
      "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-invalid.png": "a019f87394a2cf848e93c45a6ad096448f6cb44799ca2bc08e885be4d972a3d3"
    },
    "verdict": "pass",
    "resolution": "Moved the E2E version assertion to the existing test that runs the backend build step. The viewer, package and rendered inputs are unchanged.",
    "review": {
      "desktop/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "phone/retry": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-retry.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Retry preview offers one way to select the changed file again.",
        "visual": "The alert and retry action are visible together within the file panel."
      },
      "desktop/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "phone/limit": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-limit.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The message names the record size limit.",
        "visual": "The 64 KiB limit is readable without horizontal scrolling."
      },
      "desktop/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/desktop-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      },
      "phone/invalid": {
        "capture": "~/.cache/kdev-control/runs/csv-range-26ef52d0/ci-pins/phone-invalid.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "A single message identifies the malformed record.",
        "visual": "The error fits the panel with clear space below the toolbar."
      }
    }
  }
]
```
