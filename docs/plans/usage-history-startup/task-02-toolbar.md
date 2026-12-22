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
    "docs/public/usage-history.md",
    "docs/specs/costs/system-design/usage-history-import.md"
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
    "revision": "core 619387deb6db + plugin b23d2f76adf6 (source hashes in revision.txt)",
    "observed": "Plugin preview-check passed with pinned preview SDK 646780c: 15 Rust tests, Go server tests, 99 Node tests, package/release negative verifiers and vet; check-format, go vet, bundle syntax and git diff --check clean. Candidate host package SHA-256 3597499cdbf7f20c2ac04af61e24330ec843e02596b0415f1b3d8c0677cb805b verified manifest, plugin binary and UI. Correction batch removes every live/responsive/manual toolbar fallback to full toolbar/CLI scans: missing, non-Codex, unsupported or failed sources use only matching cached results or verified target-scoped reader requests with revalidation, returning specific localized source_missing/source_unsupported/source_read_failed guidance with aligned README/design docs; cold/refresh regressions with the packaged reader prove no broad command starts. Prior fixes remain: bounded fail-closed discovery, incomplete price coverage propagated without fake zero, configured-command scoped Codex estimates, duplicate/cap safety, unique visible refresh controls and tooltip accessibility. Reviewer probes passed: custom command live=true scoped_reads=1; unpriced live=true known=false cost=0 tokens=15; missing/non-Codex packaged probes return source_missing/source_unsupported with no report; limited.py duplicate/across-cap unsupported; age/failure/off/mixed probes passed. Host action live smoke passed on desktop chromium and mobile-chrome with synthetic Codex rollouts, configured command not invoked, cached read, refresh after appended usage and touch overflow menu; unchanged 5a575f8 baseline remains compatible.",
    "digest": "8dae0508e9217095e78651375ab73079062e08e34ede8109589ff9eca2007739",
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
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-make-test.txt": "76fc8b671ea92428d49bff0a20f716f948f44230ab55f9efcc376424eba9f972",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-checks.txt": "7d320901fe7661f42b1dce87970bf69b955a06519d5e6421422ddcafaedb471d",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/plugin-package.txt": "4f906a06a6d2c5924561a98090d74073aff2df816b4dc13e614147e550f39bbe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/features-contract.txt": "916fa8f96d7b4533d37160f18b6cdb8030f32d79fc6813d54a0496272af9477c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/baseline-plugin.txt": "ec9102040b950e59737815c702e7ce5d9446aafdda9eb5f2298f244d72cfdbe8",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-desktop.txt": "170a2a2a5a0c583af76ced7a74eb9a8a39429e50f5f1b60a4b6667dc99b5b51f",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/e2e-mobile.txt": "472cce9a8e052b54d8306502fab049d8d6a84eb154a14cb3365fa38a960c1dd3",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/revision.txt": "f64bc9e35799520a70e511053214267871532dcaa5b20a5c883293637d9047fe",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/reviewer-tests.txt": "2d75d1b5e15cf95e88a0ba40054d6b792acd7c7f0b77bbb5ddcad28a0daeb27c",
      "~/.cache/kdev-control/runs/usage-history-startup-20261221/evidence/host-action-live.txt": "d95945eafd0c1eaabfa1442852cdf32e4ea28e17d51be821cb7323f59126aa15"
    }
  }
]
```
