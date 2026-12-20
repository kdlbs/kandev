---
id: "02-csv-pages"
specification_version: 1
title: "Read CSV pages on demand"
status: pending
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
plugin="$PWD/../kandev-plugin-csv-viewer-main"
if [ -d /nix/store ]; then
  for lib in /nix/store/*-kandev-builtin-playwright-libs/lib; do
    if [ -d "$lib" ]; then export LD_LIBRARY_PATH="$lib${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"; fi
  done
fi
(cd "$plugin" && npm ci && make sdk-check check-format test vet audit && make verify-package KANDEV_TOOLING="$KANDEV_HOST_SOURCE/apps/backend")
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

Pending.
