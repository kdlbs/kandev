---
id: "05-progress"
specification_version: 1
title: "Report real progress and bounded diagnostics"
status: in_progress
wave: 5
depends_on: ["01-import", "02-providers", "03-freshness", "04-popover"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-SESSION-RECOVERY-001
system_design:
  - ../../specs/costs/system-design/session-cost-recovery.md
acceptance_criteria:
  - AC-COSTS-SESSION-RECOVERY-001.5
  - AC-COSTS-SESSION-RECOVERY-001.1
---

# Task 05: Report real progress and bounded diagnostics

## Summary

During import the user shall see the current operation, elapsed time, latest activity, progress in measured units, retries and a defensible ETA or an explanation. Diagnostics shall omit paths, identifiers, arguments and transcript contents.

## In scope

Inject slow reads, a deadline, a retry, an idle worker and successful publication. Inspect status and rendered details for accurate counts, stale signal and redaction. Restart mid-run. Require no fabricated day count or ETA.

## Out of scope

Live installations, paid calls, unrelated schema changes and releases.

## Acceptance

- Prove AC-COSTS-SESSION-RECOVERY-001.5 with the named regression and record the result.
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

[Combined preview](plan.md#ascii-ui-preview) for AC-COSTS-SESSION-RECOVERY-001.5.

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
    "apps/backend/internal/plugins/host_data_mappers.go",
    "apps/backend/internal/plugins/host_data_test.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_history_native_turns_repair_test.go",
    "apps/backend/internal/analytics/repository/sqlite/usage_test.go"
  ],
  "scenarios": [
    {
      "id": "progress-unit",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.5",
        "AC-COSTS-SESSION-RECOVERY-001.1"
      ],
      "owner": "05-progress",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Simulate retries with an injected clock and verify activity redaction.",
      "expected": "During import the user shall see the current operation, elapsed time, latest activity, progress in measured units, retries and a defensible ETA or an explanation. Diagnostics shall omit paths, identifiers, arguments and transcript contents.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.5 \u00b7 server/progress_recovery_test.go \u00b7 TestImportProgress. Save red and green output and sanitized traces.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "progress",
      "ac": [
        "AC-COSTS-SESSION-RECOVERY-001.5",
        "AC-COSTS-SESSION-RECOVERY-001.1"
      ],
      "owner": "05-progress",
      "setup": "Disposable workspace with synthetic authorized and denied sessions, fake clock and isolated state.",
      "action": "Inject slow reads, a deadline, a retry, an idle worker and successful publication. Inspect status and rendered details for accurate counts, stale signal and redaction. Restart mid-run. Require no fabricated day count or ETA.",
      "expected": "During import the user shall see the current operation, elapsed time, latest activity, progress in measured units, retries and a defensible ETA or an explanation. Diagnostics shall omit paths, identifiers, arguments and transcript contents.",
      "check": "AC-COSTS-SESSION-RECOVERY-001.5 \u00b7 server/progress_recovery_test.go \u00b7 TestImportProgress. Save red and green output and sanitized traces. Capture screenshots and keyboard and touch evidence on both projects.",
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

Run the progress scenario above from core with PLUGIN set as described in the plan. Extend existing suites where suitable. Confirm the named test actually ran.

```bash
(cd "$PLUGIN" && go test -count=1 ./server -run '^TestImportProgress$' -v)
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

- Plugin · server/import.go, server/source_reader.go, ui/bundle.js, test/bundle.test.mjs, server/progress_recovery_test.go
- Core integration · apps/backend/internal/analytics/service/usage_history_worker.go

## Dependencies

01-import, 02-providers, 03-freshness and 04-popover.

## Risks

Stale poll responses can mask failure and leak details after workspace transfer.

## Parallelism

sequential

## Inputs

AC-COSTS-SESSION-RECOVERY-001.5 and the [system design](../../specs/costs/system-design/session-cost-recovery.md). Use the pinned plugin SDK.

## Results

```json
[
  {
    "id": "progress-unit",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "990bab48b5e2c0e7bf687d3b31e2dfe79f5b775f4ef2a6408f5eafbb499b9587",
    "observed": "The view still showed day zero while the reader worked.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/uired.log"
    ],
    "verdict": "fail"
  },
  {
    "id": "progress-unit",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "990bab48b5e2c0e7bf687d3b31e2dfe79f5b775f4ef2a6408f5eafbb499b9587",
    "observed": "Retry status suppressed ETA and internal generation identity. The injected clock separated active batches from an idle timeout.",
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
    "resolution": "Render reader progress before daily coverage."
  },
  {
    "id": "progress",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc",
    "digest": "990bab48b5e2c0e7bf687d3b31e2dfe79f5b775f4ef2a6408f5eafbb499b9587",
    "observed": "A controlled status response rendered 812 of 3248 sources, elapsed and remaining time, attempts, last progress and a sanitized command. Timeout offered Resume. A separate real import survived a host restart. The screenshot records simulated timing.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log"
    ],
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/desktop-progress.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current operation is visible before expanding details.",
        "visual_verdict": "pass",
        "visual": "Elapsed time, source count and ETA are separated. The command wraps on phone."
      },
      "phone": {
        "capture": "~/.cache/kdev-control/runs/session-recovery-20261222/phone-progress.png",
        "simplicity_verdict": "pass",
        "simplicity": "The current operation is visible before expanding details.",
        "visual_verdict": "pass",
        "visual": "Elapsed time, source count and ETA are separated. The command wraps on phone."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-recovery-20261222/unitproof.log": "dde93bb67a15fcd54adf3c05301bea7695d3e9574647a5186ebd3ddd813dc55a",
      "~/.cache/kdev-control/runs/session-recovery-20261222/plugin.json": "9dd6ca81747c87cb0f098b7f6d9f74bded9380d9d59a0a5de46dcc5674ed30fe",
      "~/.cache/kdev-control/runs/session-recovery-20261222/final.log": "d618bf017db83a4aa664036b9efa60990fc32a6dcddefbf80dc0672b514b6613",
      "~/.cache/kdev-control/runs/session-recovery-20261222/desktop-progress.png": "623335d4d32303909cd27f524e712b72923e0ea2d0fd723af066c5857747a6d6",
      "~/.cache/kdev-control/runs/session-recovery-20261222/phone-progress.png": "645668c76f499693e4ceea7b35a4956033c269b719a330bab4af35fc587efba3"
    }
  }
]
```
