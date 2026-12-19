---
id: 09-settings
specification_version: 1
title: Show coverage and reconciliation controls
status: done
wave: 5
depends_on:
  - 08-reconcile
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-IMPORT-003
  - REQ-COSTS-USAGE-IMPORT-006
acceptance_criteria:
  - AC-COSTS-USAGE-IMPORT-006.7
  - AC-COSTS-USAGE-IMPORT-003.5
system_design:
  - ../../specs/costs/system-design/usage-history-import.md
---

# Task 09. Show coverage and reconciliation controls

## Summary

Explain optional import and make manual maintenance safe on desktop and phone.

## In scope

Extend UI-02 with localized English and Portuguese status, partial coverage and sync times. Expose manual reconciliation and a separate confirmed rebuild. Disable conflicting actions. Preserve authorized workspace selection and accessible updates.

## Out of scope

Changing core attribution, production imports, automatic historical rebuilds and release publication.

## Acceptance

- Collection start and last sync shown, no automatic backfill, import remains available.
- Correct gaps and last success, no stale status, only confirmed rebuild rereads existing scope.

## ASCII UI preview

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-USAGE-IMPORT-006.7, AC-COSTS-USAGE-IMPORT-003.5

UI-04 Collection and backfill. These are separate states of the same workspace card.
```text
Desktop  Collecting since Dec 15     Last sync 10:05
         Earlier history not imported      [Import history]
         Imported Jul 11 to Dec 14 · 2 days missing
         Last checked today 03:15          [Reconcile now] [Rebuild history]
Phone    Collecting since Dec 15
         Last sync 10:05
         Earlier history not imported
         [Import history]
         Imported Jul 11 to Dec 14
         2 days missing
         Last checked today 03:15
         [Reconcile now]
         [Rebuild history]
```
Keep Reconcile now available for collected coverage before import. Rebuild confirmation shows the selected workspace and covered periods. Preserve cancel and resume in UI-02.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/helpers/usage-history.ts"
  ],
  "scenarios": [
    {
      "id": "optional",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-006.7",
        "AC-COSTS-USAGE-IMPORT-003.5"
      ],
      "owner": "09-settings",
      "setup": "Enabled collection with active usage but no import",
      "action": "Open settings, reconcile, then import later",
      "expected": "Collection start and last sync shown, no automatic backfill, import remains available",
      "check": "Installed browser checks plus API coverage before and after the action",
      "surfaces": [
        "desktop/optional",
        "phone/optional"
      ]
    },
    {
      "id": "partial",
      "ac": [
        "AC-COSTS-USAGE-IMPORT-006.7",
        "AC-COSTS-USAGE-IMPORT-003.5"
      ],
      "owner": "09-settings",
      "setup": "Partial history, two authorized workspaces and a failed check",
      "action": "Switch workspace during refresh, retry, cancel rebuild confirmation then confirm",
      "expected": "Correct gaps and last success, no stale status, only confirmed rebuild rereads existing scope",
      "check": "Installed browser checks in both locales, keyboard focus and invocation counts",
      "surfaces": [
        "desktop/partial",
        "phone/partial"
      ]
    }
  ]
}
```

## Verification

Use the [isolated setup](plan.md#verification). Exercise every scenario with the plugin files below. Record the plugin SHA, diff and source version alongside the core contract digest.

```bash
export KANDEV_HOST_ROOT="$PWD"
(cd "$PLUGIN_ROOT" && make sdk-check test vet && make verify-package-host KANDEV_PACK_ROOT="$KANDEV_HOST_ROOT")
export SESSION_COST_PACKAGE_PATH="$PLUGIN_ROOT/$(make -s -C "$PLUGIN_ROOT" package-file)"
(cd apps/web && NODE_OPTIONS=--import=tsx TSX_TSCONFIG_PATH="$PWD/tsconfig.json" KANDEV_SERVER_HOST=127.0.0.1 SESSION_COST_EXPECT_ACTION=1 pnpm exec playwright test --config "$PLUGIN_ROOT/test/host-action-smoke.playwright.config.mjs" historical-import-smoke --workers=1 --retries=0)
```

## Files likely touched

In the Session Cost checkout, including new test fixtures where needed

- `server/import.go`
- `ui/bundle.js`
- `test/bundle.test.mjs`
- `test/historical-import-smoke-helper.mjs`
- `README.md`

## Dependencies

08-reconcile

## Risks

Separate the last attempted check from the last successful one. Never present gaps as complete coverage.

## Parallelism

sequential

## Inputs

Use the linked design, the Host contract in Scenarios and the separate plugin paths above. Record exact external files and test results in Results.

## Results

```json
[
  {
    "id": "optional",
    "attempt": 1,
    "observed": "The installed browser shows collection start and latest sync before any historical import. Reconciliation is available while import remains optional, and the report becomes available after explicit import. The actual reader fixture shows 1,620 known tokens with pricing.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; combined delta sha256 a66130e1d7c8b0e8d19d0ca010d9697f128e12e6b0ffba3e37e22c3cf3ac61d5; package sha256 ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core a238eeaed126cea5fa21d28a21683375e23d9893; contract sha256 29911ad0d7bcae1e50cb8fb5b6c262478051905e519facd75e410524dd4af9f2",
    "digest": "e19d2819557f7b6b1a4b25094be8da81468e5b5ffea1475459e9d8b48d37ff1e",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-optional.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-optional.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/installed-browser.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-checks.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-diff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-optional.png": "d62a792a69f0212f95e63a3de7639c8c04530ac6d57000e1f196bb9abc807d67",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-optional.png": "4af6c7cb65a6705537a0bcaf933d5f1df10790b069c5b05050080d15fcef2ba7",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/installed-browser.txt": "317bfc490cbdb8c1ec674d6ce9e5b7529daae0de13b3eb94bda5ab639e1bcb58",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-checks.txt": "61a50f5f4ea54fb9dab4648c76fd5821000cf74e12fb78f2b57fd60fcf91d25e",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-diff.txt": "5de382c60949eaac3363a5f152889f4d33530198b0ed03b9351bde7a3b5db6f2"
    },
    "review": {
      "desktop/optional": {
        "revision": "plugin package ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632",
        "viewport": "1280x800, desktop Chromium",
        "state": "Collection enabled, no historical import yet",
        "steps": "Open plugin settings and inspect the workspace, collection dates, and available actions before importing.",
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-optional.png",
        "simplicity": "One card keeps workspace selection, status, and three related actions together. The explicit earlier-history message explains what Import history will do.",
        "simplicity_verdict": "pass",
        "visual": "Status lines are grouped above the actions with consistent spacing; all actions fit within the desktop card without clipping.",
        "visual_verdict": "pass"
      },
      "phone/optional": {
        "revision": "plugin package ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632",
        "viewport": "393x851 CSS pixels, phone touch emulation, device scale factor 3",
        "state": "Collection enabled, no historical import yet",
        "steps": "Open plugin settings and review the stacked status and actions before importing.",
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-optional.png",
        "simplicity": "The workspace and collection state remain readable above full-width actions; the user can choose import or maintenance without losing context.",
        "simplicity_verdict": "pass",
        "visual": "The card uses a single column and touch-sized controls. All three actions remain visible within the captured card, with the next settings section below it.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "partial",
    "attempt": 1,
    "observed": "Two authorized workspaces remain isolated while the selected workspace refreshes. A failed check displays the missing source date and last attempt; retry displays last successful check. Keyboard focus reaches Import history after the workspace picker. Canceling rebuild sends no request; confirming sends one 202 request for the shown workspace and covered period.",
    "revision": "plugin base 4bf08d03a51747f8eb71138a65a249f24d8dc110; combined delta sha256 a66130e1d7c8b0e8d19d0ca010d9697f128e12e6b0ffba3e37e22c3cf3ac61d5; package sha256 ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632; Tokscale 4.23.0 source 5569a0397b52c6c445e346814747a772fc3c0a11; core a238eeaed126cea5fa21d28a21683375e23d9893; contract sha256 29911ad0d7bcae1e50cb8fb5b6c262478051905e519facd75e410524dd4af9f2",
    "digest": "e19d2819557f7b6b1a4b25094be8da81468e5b5ffea1475459e9d8b48d37ff1e",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-partial.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-partial.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-rebuild-confirmation.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-rebuild-confirmation.png",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/installed-browser.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-checks.txt",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-diff.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-partial.png": "42cc8746a93bde7df31c5d3dd21db2239f94a8e203451d47165cd8f7ac39b9bd",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-partial.png": "6b15b3606277918a26dde31d331f3cb4e90d1ebffcd49cfe2f873b5533907141",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-rebuild-confirmation.png": "0424362d091848b76e8f0b52593fd02f9d055d191439cde4e112aaa282783189",
      "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-rebuild-confirmation.png": "58ddf19b4d5d9ebd9b19ee14a80866e383d6f51831682bc1cc87ae84d95b418a",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/installed-browser.txt": "317bfc490cbdb8c1ec674d6ce9e5b7529daae0de13b3eb94bda5ab639e1bcb58",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-checks.txt": "61a50f5f4ea54fb9dab4648c76fd5821000cf74e12fb78f2b57fd60fcf91d25e",
      "~/.cache/kdev-control/runs/ownership-3ff2/raw-checks/usage-import-reporting/evidence/09-settings/plugin-diff.txt": "5de382c60949eaac3363a5f152889f4d33530198b0ed03b9351bde7a3b5db6f2"
    },
    "review": {
      "desktop/partial": {
        "revision": "plugin package ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632",
        "viewport": "1280x800, desktop Chromium",
        "state": "Failed reconciliation with an explicit one-day coverage gap",
        "steps": "Trigger a source-unavailable reconciliation and inspect the attempt, gap, and retry actions.",
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/desktop-partial.png",
        "simplicity": "The failure message, missing date, and last-check time explain the state while keeping import and retry controls available.",
        "simplicity_verdict": "pass",
        "visual": "The added status fits in the existing card and remains visually grouped with collection dates and actions.",
        "visual_verdict": "pass"
      },
      "phone/partial": {
        "revision": "plugin package ae05eff370d17c9c28b29556499a7d88e764dd6248463a55334800f971bf8632",
        "viewport": "393x851 CSS pixels, phone touch emulation, device scale factor 3",
        "state": "Failed reconciliation with an explicit one-day coverage gap",
        "steps": "Trigger a source-unavailable reconciliation, read the gap, then open the Portuguese rebuild confirmation.",
        "capture": "~/.cache/kdev-control/runs/ownership-3ff2/implementation-captures/09-settings/phone-partial.png",
        "simplicity": "The missing date and last check follow the failure message; controls remain reachable by normal page scrolling, with the workspace context preserved.",
        "simplicity_verdict": "pass",
        "visual": "Long status content wraps into one column without horizontal overflow. The companion confirmation capture shows the selected workspace and period, with both cancel and confirm controls visible.",
        "visual_verdict": "pass"
      }
    }
  }
]
```
