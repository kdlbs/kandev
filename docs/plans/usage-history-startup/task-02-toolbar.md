---
id: "02-toolbar"
specification_version: 1
title: "Keep estimates and saved usage distinct"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-USAGE-STARTUP-003
  - REQ-COSTS-USAGE-STARTUP-001
system_design:
  - ../../specs/costs/system-design/usage-history-startup.md
acceptance_criteria:
  - AC-COSTS-USAGE-STARTUP-003.1
  - AC-COSTS-USAGE-STARTUP-003.2
  - AC-COSTS-USAGE-STARTUP-001.2
---

# Task 02: Keep estimates and saved usage distinct

## Summary

Implement the response and rendering in the attached plugin checkout only. Retain the current authenticated action contract.

## In scope

Keep pending, eligibility failure and unavailable distinct and bound automatic work.

## Out of scope

No live data, real provider homes, workflow analytics, release, merge or unrelated refactoring.

## Acceptance

- Keep pending, eligibility failure and unavailable distinct and bound automatic work.
- Pass server and bundle regressions and verify a local host package.

## ASCII UI preview

UI-01, composer cost details, desktop and phone. Covers AC-COSTS-USAGE-STARTUP-003.1 and AC-COSTS-USAGE-STARTUP-003.2 in toolbar and restart scenarios.

```text
Before   Saved usage is preparing.      [Refreshing...]
After    Live estimate   $0.12          Saved usage is preparing
         Last saved      $0.10          Updating
         Amount unavailable             Checking eligibility
         Last saved      $0.10          Update timed out [Retry]
         Saved usage unavailable        Could not load   [Retry]
         Saved           $0.15          [Refresh]
Off      Live estimate   $0.12          [Refresh]

Phone    Live estimate   $0.12
         Saved usage is preparing
         ------------------------
         [Retry]  (after timeout)
```

Rows are alternative states. Require basis before amount, then status and one action.
Keep the existing panel and pin control. Wrap on phone within a single scrolling
body, keep the action reachable by touch and keyboard. Copy and amounts are illustrative.
Keep attribution rejection explicit. Never show a placeholder zero.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/plugins/live_usage_action.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_source.go",
    "apps/backend/internal/analytics/service/usage_history.go",
    "docs/public/usage-history.md"
  ],
  "scenarios": [
    {
      "id": "toolbar",
      "ac": [
        "AC-COSTS-USAGE-STARTUP-003.1",
        "AC-COSTS-USAGE-STARTUP-003.2",
        "AC-COSTS-USAGE-STARTUP-001.2"
      ],
      "setup": "Synthetic action contexts and canonical pages with and without a readable generation, fake clock and instrumented reader.",
      "action": "Open, refresh, let polls expire, retry, switch identity and revoke permission. Repeat off and with collection both ways.",
      "expected": "Estimate only for proven membership. Saved wins. No broad reader, write, stale disclosure, fake ready or stuck busy state.",
      "check": "canonical_cursor_test.go and bundle.test.mjs verify page errors, denial, unsupported source, timeout, request counts, abort and late responses. Save test output and file access trace.",
      "surfaces": [],
      "cadence": "early",
      "risk": "high",
      "owner": "02-toolbar"
    }
  ]
}
```

## Verification

Use create-kandev-plugin and the pinned SDK. Extend TestUsageHistoryCanonicalCursorRPCPreparingRefreshDoesNotStartTokscale and bundle timer cases. Trace unrelated decoy files on cold and warm opens. Reject broad fallback even for Refresh. Check desktop and phone rendering in order 03. Bind every attempt to sibling HEAD, complete diff and untracked source hashes plus package SHA-256 in a private receipt. Recheck before integration and independent review because plan.py only hashes core paths. Run in isolated HOME with synthetic sources and preconfigured tool caches.

```bash
set -eu
(cd ../kdlbs-kandev-plugin-session-cost && make check-format test vet && make verify-package-host KANDEV_PACK_ROOT=../kandev && git diff --check)
```

## Files likely touched

Sibling plugin server/{plugin,canonical_usage,live_usage_action,source_reader,canonical_cursor_test}.go, ui/bundle.js, test/{bundle,responsive-bundle}.test.mjs and README.md.

## Dependencies

None.

## Risks

The existing coordinator can request a global report. If target-scoped reads cannot be bounded, keep the gate open and revisit the reader design.

## Parallelism

parallel-safe

## Inputs

[Activation and recovery](../../specs/costs/system-design/usage-history-startup.md), scenario files and [shared isolation rules](plan.md#tests).

## Results

```json
[
  {
    "id": "toolbar",
    "attempt": 1,
    "revision": "plugin 5a575f8 + implement checkout; core 3907ce20af09 (source hashes in revision.txt)",
    "observed": "Plugin make test passed: 12 Rust tests, Go server tests, 93 Node bundle/responsive tests and package/release negative verifiers; check-format, go vet, bundle syntax and git diff --check clean. Local verification used a temporary modfile replacing sibling core/pluginsdk because checked-in pluginsdk v0.9.0 lacks already-required ownership symbols and the pinned sdk-check requires network; package source and go.mod are unchanged. Candidate host package SHA-256 f1736afe74836bf6e3edbf84419b66c0f6607b8d7e92ed9f2d13c25084d71ab7 verified manifest, plugin binary and UI. Regressions cover single bounded target read, cache/in-flight, cancel/epoch invalidation, permissions, saved-over-estimate, timeout/retry accessibility, phone single scroll body and host-sheet pointer containment. Unchanged 5a575f8 package baseline also passed desktop and phone compatibility.",
    "digest": "138f3229f2f2f511bd330a1a37725b0e1f7263d3afcf8afa7970754c14b3a99b",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-checks.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "c6dd849c64d08c7e218c7ea01d15dabcaa979ff61c8fa1260339c1299ad8fcb8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-checks.txt": "a77f31b70f9951c09df47263cf19f298e7c25483b630e418c542b0c0c69345ef",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "a7be305131536a748e320d771774897be2b1c202c46b3ed2f0fc841e7f71c003",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "5f0cfff59319bf51413d0edbb67e80d62b4ae8d1c68e04a6e7f2f19a3db494de",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "d9bd699e15440bb0a84c981be684f3c26b04d22d2e5d65dfbee2d2dbc7ff57e5",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "91efba5155524800a5d0f9501d5f301fc65a9c7dfea735a8f3bd827766660304",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "ffc6a165b84811a7a11d56820d5d33611f952d7897d140a16bc1e23957c2e9a1"
    }
  }
]
```
