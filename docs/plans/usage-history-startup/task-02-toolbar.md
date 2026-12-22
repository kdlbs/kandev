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

Use create-kandev-plugin and the pinned SDK. The recorded pass used the pinned preview SDK at `.kandev-preview-ref` (`646780c2ebfc1aee72c57e29e9b9678f1246d198`) materialized under `.build/preview-646780c2ebfc1aee72c57e29e9b9678f1246d198/pluginsdk` with a temporary `go.mod` replace to the sibling `kandev/pluginsdk`, then ran `make check-format preview-check` and the package assembly commands recorded in the evidence. Extend TestUsageHistoryCanonicalCursorRPCPreparingRefreshDoesNotStartTokscale and bundle timer cases. Trace unrelated decoy files on cold and warm opens. Reject broad fallback even for Refresh. Check desktop and phone rendering in order 03. Bind every attempt to sibling HEAD, complete diff and untracked source hashes plus package SHA-256 in a private receipt. Recheck before integration and independent review because plan.py only hashes core paths. Run in isolated HOME with synthetic sources and preconfigured tool caches.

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
    "revision": "core fdbb46d93be3 + plugin f14379fb0d (source hashes in revision.txt)",
    "observed": "Plugin preview-check passed with pinned preview SDK 646780c: 15 Rust tests, Go server tests, 99 Node tests, package/release negative verifiers and vet; check-format, go vet, bundle syntax and git diff --check clean. Candidate host package SHA-256 610073c80b4fabe2952ca170977da9d454807bbced74b8101fe7fd4d20d6f121 verified manifest, plugin binary and UI. Correction batch moves directory budget to an explicit 200k toolbar-only discovery limit and fails closed before parsing or publishing partial matches; preserves price coverage through Rust aggregate, Go server/cache and UI so unpriced and mixed rows keep tokens with cost_known=false and no fake dollar total or per-model zero while genuine zero remains known; removes the configured-command guard for scoped estimates, preserves non-Codex live-only CLI fallback, and returns specific unsupported-source guidance for ambiguous/incomplete sources; labels tooltip content so Radix's hidden accessibility mirror does not duplicate interactive refresh controls; reconciles the host smoke fixture with synthetic Codex rollouts and asserts the configured command is not invoked. Reviewer probes passed: custom configured command live=true scoped_reads=1; unknown model live=true known=false cost=0 tokens=15; duplicate discovery including 200001 decoy files returned unsupported with empty aggregate. Host action live smoke passed on desktop and mobile with synthetic Codex rollout, configured command not invoked, cached read, refresh after appended usage, and touch overflow menu; unchanged 5a575f8 package baseline remains compatible.",
    "digest": "f8803d948a5d74d6e8789e5dfbd5d2dda7bc90e37924dcb8d007f97d7717cd4f",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/reviewer-tests.txt",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/host-action-live.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "f9797c7e85b5c84ae6c88b15dfb3cd6314ff2804c146a7dd9d5ee155b3d877ce",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-checks.txt": "7d320901fe7661f42b1dce87970bf69b955a06519d5e6421422ddcafaedb471d",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "7d3502652cfde49288a80f8b76143f30a21609a021e09eb135388558f4682b8b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "916fa8f96d7b4533d37160f18b6cdb8030f32d79fc6813d54a0496272af9477c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "f061f3cdfb09de6accee8775fce2e630e882f63b6eae823b2418451aa2e4909d",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "3f9c05198c7318a981870be7c37fff94b07d27fe008647f4956becb1e06aaf0b",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f946bdd0c99f5d3ce82ca4ebeaded801d54c61fd58841331abf28f1d2f506653",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/reviewer-tests.txt": "cd01aab440adf02afd24a11071f1d1aa6dc2d290b85127d1ae2f42df8319cc21",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/host-action-live.txt": "b1a8005d5d5b51c2efb1fb44c4216e405e0b1fb3de6cf481afa7e1f15ce5ae44"
    }
  }
]
```
