---
id: "06-settings"
specification_version: 1
title: "Connect settings and Stats"
status: in_progress
wave: 6
depends_on: ["01-import", "02-providers", "03-freshness", "04-popover", "05-progress"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
acceptance_criteria:
  - AC-COSTS-SESSION-RECOVERY-001.6
---

# Task 06: Connect settings and Stats

## Summary

The settings page shall explain that tracking saves new usage and optional import adds prior eligible usage to the Kandev database for Stats. After saving collection changes users shall immediately see correct import availability without reloading. The selected workspace and permission scope shall be respected.

## In scope

Enable collection, fail then succeed saving, switch workspace during a stale response and start import. Open Stats and verify scoped totals. Return on phone, interrupt, resume, complete and disable tracking. Confirm clear prerequisites, independent chat usage and no accidental rebuild.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.6 with the named regression and record the result.
- Verify both viewport states through the installed host.

## ASCII UI preview

UI-02. Settings, desktop and phone

```text
Desktop   Session Cost                             [Open Stats]
          Automatically track usage          Every 10 min [On]
          Import past usage                          [Default]
          Save token counts and costs from local sessions
          in the Kandev database. See trends by day and model in Stats.
          Retrying local read                Attempt 2 of 3
          Last read timed out. Elapsed 6m. ETA unavailable.
          [Activity details]                 [Cancel import]
          > Cost alerts                      > Advanced

Phone     Session Cost            [Stats]
          Track usage                [On]
          Import past usage
          Workspace             [Default]
          Reading local sessions
          [Activity details]
          [Cancel import]
          > Alerts   > Advanced
```

Keep explanation on phone with wrapping. Before save show Save changes. After save offer Import past usage. While running show recent operation, retry and progress. Failed shows Resume. Complete shows final coverage, View Stats and Check for new usage. Gate rebuild under Advanced with confirmation.

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-SESSION-RECOVERY-001.6.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/plugins/live_usage_action.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "apps/backend/internal/analytics/service/usage_history_worker.go",
    "apps/web/components/settings/plugins/plugin-detail.tsx",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/web/components/settings/plugins/use-plugin-config-form.ts",
    "apps/web/components/settings/plugins/use-plugin-config-form.test.ts",
    "apps/web/src/spa-routes.tsx",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "settings-unit",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.6"
      ],
      "owner": "06-settings",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Resolve saves and workspace changes out of order in the settings harness.",
      "expected": "The settings page shall explain that tracking saves new usage and optional import adds prior eligible usage to the Kandev database for Stats. After saving collection changes users shall immediately see correct import availability without reloading. The selected workspace and permission scope shall be respected.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.6 \u00b7 server/settings_recovery_test.go \u00b7 TestSettingsRefresh. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "settings",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.6"
      ],
      "owner": "06-settings",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Enable collection, fail then succeed saving, switch workspace during a stale response and start import. Open Stats and verify scoped totals. Return on phone, interrupt, resume, complete and disable tracking. Confirm clear prerequisites, independent chat usage and no accidental rebuild.",
      "expected": "The settings page shall explain that tracking saves new usage and optional import adds prior eligible usage to the Kandev database for Stats. After saving collection changes users shall immediately see correct import availability without reloading. The selected workspace and permission scope shall be respected.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.6 \u00b7 server/settings_recovery_test.go \u00b7 TestSettingsRefresh. Save red and green output and sanitized traces. Capture screenshots and keyboard and touch evidence on both projects.",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "cadence": "integrated",
      "risk": "standard"
    }
  ]
}
```

## Verification

Run the settings scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestSettingsRefresh$' -v)
(cd "$PLUGIN" && node --test test/bundle.test.mjs)
KANDEV_HOST_ROOT="$PWD"
export KANDEV_HOST_ROOT
cd "$PLUGIN"
make verify-package-host
export SESSION_COST_PACKAGE_PATH="$PLUGIN/$(make -s package-file)"
cd "$KANDEV_HOST_ROOT/apps/web"
export NODE_OPTIONS=--import=tsx TSX_TSCONFIG_PATH="$PWD/tsconfig.json"
export KANDEV_SERVER_HOST=127.0.0.1 SESSION_COST_EXPECT_ACTION=1 SESSION_COST_EXPECT_LIVE_SOURCE=1 E2E_PORT_OFFSET=23
pnpm exec playwright test --workers=1 --retries=0 --config "$PLUGIN/test/host-action-smoke.playwright.config.mjs" --project chromium --project mobile-chrome
```

## Files likely touched

- Plugin · manifest.yaml, ui/bundle.js, test/bundle.test.mjs, server/settings_recovery_test.go
- Core integration · apps/web/components/settings/plugins/plugin-detail.tsx

## Dependencies

01-import, 02-providers, 03-freshness, 04-popover and 05-progress.

## Risks

Refresh can reset workspace or enable import before save succeeds.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.6 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "settings-unit",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "6b98290a064d532cc50abc5276eae59d20b10210163b619b749a6e9546468668",
    "observed": "The panel kept the previous collection setting.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/uired.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "settings-unit",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "6b98290a064d532cc50abc5276eae59d20b10210163b619b749a6e9546468668",
    "observed": "The settings harness reloaded collection state on a new successful save revision. The form suite passed 15 checks. Repeated host reads saw disabled, enabled and disabled without starting a job.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/vit.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/vit.log": "48214cb9abb84f2592dc819a428f695d815929355bc8d701461dac3089210d2f",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log": "5c0ab64286f94a867f6565d355d313f8338f996ec79588f9d9bcc49d91956936"
    },
    "resolution": "Invalidate the old response and fetch status after save."
  },
  {
    "id": "settings",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "6b98290a064d532cc50abc5276eae59d20b10210163b619b749a6e9546468668",
    "observed": "The original smoke read an accessible label and missed More actions on phone.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/e2e2.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "settings",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "6b98290a064d532cc50abc5276eae59d20b10210163b619b749a6e9546468668",
    "observed": "Desktop and phone enabled import immediately after Save. Workspace switching, restart, repeat import, advanced rebuild and disabling collection passed. Opening Stats from the selected workspace showed 1,620 tokens.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/links.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/vit.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/desktop-settings.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary import action and Stats link sit beside the database explanation.",
        "visual_verdict": "pass",
        "visual": "The workspace and action remain readable. The phone button fills the card width."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/phone-settings.png",
        "simplicity_verdict": "pass",
        "simplicity": "The primary import action and Stats link sit beside the database explanation.",
        "visual_verdict": "pass",
        "visual": "The workspace and action remain readable. The phone button fills the card width."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/links.log": "e8a6a39dbad129f9e145dc2c59b07b91c16ad27491cf50e3ecad99254714ccae",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log": "d618bf017db83a4aa664036b9efa60990fc32a6dcddefbf80dc0672b514b6613",
      "~/.cache/kdev-control/runs/session-recovery-20261222/vit.log": "48214cb9abb84f2592dc819a428f695d815929355bc8d701461dac3089210d2f",
      "~/.cache/kdev-control/runs/session-recovery-20261222/desktop-settings.png": "616a859c9cb8498f29f7e92c57863a589895c8d169a752a551b51f8928ec88a0",
      "~/.cache/kdev-control/runs/session-recovery-20261222/phone-settings.png": "bb2733ed5598841cc304a66c11fe144ec590b429a10fc64dac27acb9e90f5d8a"
    },
    "resolution": "Read the visible tooltip and open the phone menu."
  }
]
```
