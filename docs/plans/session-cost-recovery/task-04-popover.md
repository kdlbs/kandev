---
id: "04-popover"
specification_version: 1
title: "Show partial costs in the compact composer"
status: in_progress
wave: 4
depends_on: ["01-import", "02-providers", "03-freshness"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
acceptance_criteria:
  - AC-COSTS-SESSION-RECOVERY-001.4
  - AC-COSTS-SESSION-RECOVERY-001.2
  - AC-COSTS-SESSION-RECOVERY-001.3
---

# Task 04: Show partial costs in the compact composer

## Summary

The header shall show the known subtotal and its price quality, including partial models. Estimated, reported, partial, fully unavailable and genuine zero shall be distinct. The composer shall hide optional zero rows and retain accessible cost details.

## In scope

Use 53 priced records totaling $136.289 including $44.7259 for Astra and one unpriced Astra record. Verify rounded subtotal and Astra row, unknown count and live versus saved labels. Exercise zero, unknown, threshold colors, keyboard pin, touch and long translations.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.4 with the named regression and record the result.
- Verify both viewport states through the installed host.

## ASCII UI preview

UI-01. Session cost, desktop and phone

```text
Desktop   SESSION COST      ≈ $136.29+   [Pin]
          Saved Dec 16   1 unpriced event
          Input                  15M
          Astra               ≈ $44.73+
          [Pricing details]    [Refresh]

Phone     SESSION COST   ≈ $136.29+
          Saved Dec 16     [Pin]
          1 unpriced event
          Astra           ≈ $44.73+
          [Details]     [Refresh]
```

Replace the old separate label row. Keep the amount inline. Details explain saved, temporary, estimated and partial. Empty or denied reads show provider-appropriate guidance. Preserve zero and separate unknown.

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-SESSION-RECOVERY-001.4.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/analytics/repository/sqlite/usage_history_ownership_publish.go",
    "apps/backend/internal/plugins/live_usage_action.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "popover-unit",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.4",
        "AC-COSTS-SESSION-RECOVERY-001.2",
        "AC-COSTS-SESSION-RECOVERY-001.3"
      ],
      "owner": "04-popover",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Aggregate mixed and unknown costs and render with the bundle harness.",
      "expected": "The header shall show the known subtotal and its price quality, including partial models. Estimated, reported, partial, fully unavailable and genuine zero shall be distinct. The composer shall hide optional zero rows and retain accessible cost details.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.4 \u00b7 server/popover_recovery_test.go \u00b7 TestPartialSessionCost. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "popover",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.4",
        "AC-COSTS-SESSION-RECOVERY-001.2",
        "AC-COSTS-SESSION-RECOVERY-001.3"
      ],
      "owner": "04-popover",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Use 53 priced records totaling $136.289 including $44.7259 for Astra and one unpriced Astra record. Verify rounded subtotal and Astra row, unknown count and live versus saved labels. Exercise zero, unknown, threshold colors, keyboard pin, touch and long translations.",
      "expected": "The header shall show the known subtotal and its price quality, including partial models. Estimated, reported, partial, fully unavailable and genuine zero shall be distinct. The composer shall hide optional zero rows and retain accessible cost details.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.4 \u00b7 server/popover_recovery_test.go \u00b7 TestPartialSessionCost. Save red and green output and sanitized traces. Capture screenshots and keyboard and touch evidence on both projects.",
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

Run the popover scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestPartialSessionCost$' -v)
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

- Plugin · server/usage_display.go, server/plugin.go, ui/bundle.js, test/bundle.test.mjs, server/popover_recovery_test.go
- Core integration · apps/backend/internal/analytics/service/usage_history.go

## Dependencies

01-import, 02-providers and 03-freshness.

## Risks

Partial sums may round differently when computed from rendered strings.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.4 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "popover-unit",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "2968075b51499f580d6855f19227680949719cdaf95dc76022d32e3e559a3969",
    "observed": "Mixed usage hid the priced subtotal.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/uired.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "popover-unit",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "2968075b51499f580d6855f19227680949719cdaf95dc76022d32e3e559a3969",
    "observed": "The 54-record fixture retained $136.289 from 53 priced records including $44.7259 for Astra. One missing amount remains unknown. Bundle tests cover rounding, zero, localization and mixed totals.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log": "5c0ab64286f94a867f6565d355d313f8338f996ec79588f9d9bcc49d91956936"
    },
    "resolution": "Include the known subtotal with an unknown count."
  },
  {
    "id": "popover",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "2968075b51499f580d6855f19227680949719cdaf95dc76022d32e3e559a3969",
    "observed": "A real unpriced rollout entry preserved the estimated $0.05 subtotal with a plus sign in the action and header, and the unknown model stayed unavailable. The synthetic 54-record case ran separately in the Go and bundle suites.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/session-cost-desktop-task-composer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The subtotal and unavailable model are distinguishable without calculating a sum.",
        "visual_verdict": "pass",
        "visual": "The amount fits beside the title and the model rows remain visible."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/session-cost-phone-task-composer.png",
        "simplicity_verdict": "pass",
        "simplicity": "The subtotal and unavailable model are distinguishable without calculating a sum.",
        "visual_verdict": "pass",
        "visual": "The amount fits beside the title and the model rows remain visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log": "d618bf017db83a4aa664036b9efa60990fc32a6dcddefbf80dc0672b514b6613",
      "~/.cache/kdev-control/runs/session-recovery-20261222/makefinal2.log": "5c0ab64286f94a867f6565d355d313f8338f996ec79588f9d9bcc49d91956936",
      "~/.cache/kdev-control/runs/session-recovery-20261222/session-cost-desktop-task-composer.png": "ae67243b38e0273cf5bb14031a8bb3c6f3aff419ce603703023bc870330a552e",
      "~/.cache/kdev-control/runs/session-recovery-20261222/session-cost-phone-task-composer.png": "51657e8ca13f1294904f02b38fc34e88f6a65f6b8318ad40cd8393350dc41be4"
    }
  }
]
```
