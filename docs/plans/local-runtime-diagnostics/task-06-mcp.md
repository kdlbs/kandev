---
id: "06-mcp"
specification_version: 1
title: "Avoid duplicate native tool discovery"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-PLATFORM-LOCAL-RUNTIME-001.6
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
---

# Task 06: Avoid duplicate native tool discovery

## Summary

Only the current preparation verifies the server. Superseded inventory returns without waiting for a newer native command. Recovery and distinct credentials run independently. A bounded diagnostic names the operation, stage and exit status without exposing the secret.

## In scope

Check the workspace generation after inventory discovery and again under the mutation lock. Serialize approval and verification for the unique server map. Avoid sharing authorization, results or failures across preparations. Preserve cancellation and explicit recovery.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-PLATFORM-LOCAL-RUNTIME-001.6 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_plugin_mcp.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_diagnostic.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_discovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_diagnostic_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "mcp",
      "ac": [
        "AC-PLATFORM-LOCAL-RUNTIME-001.6"
      ],
      "owner": "06-mcp",
      "setup": "Hold the first Cursor inventory read and start another preparation for the same workspace",
      "action": "Block the current list-tools command, release stale inventory and check cancellation and explicit recovery separately",
      "expected": "Only the current preparation verifies the server. Superseded inventory returns without waiting for a newer native command. Recovery and distinct credentials run independently. A bounded diagnostic names the operation, stage and exit status without exposing the secret.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestCursorMCPDiscoveryOverlap|TestCursorMCPDiagnostic|TestCursorMCPPreparationFences|TestRetryCursorMCP' ./internal/agent/runtime/lifecycle)",
      "surfaces": []
    }
  ]
}
```

## Verification

Hold the first Cursor inventory read and start another preparation for the same workspace. Block the current list-tools command, release stale inventory and check cancellation and explicit recovery separately. Only the current preparation verifies the server. Superseded inventory returns without waiting for a newer native command. Recovery and distinct credentials run independently. A bounded diagnostic names the operation, stage and exit status without exposing the secret.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestCursorMCPDiscoveryOverlap|TestCursorMCPDiagnostic|TestCursorMCPPreparationFences|TestRetryCursorMCP' ./internal/agent/runtime/lifecycle)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_plugin_mcp.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_diagnostic.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_discovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/cursor_mcp_diagnostic_test.go`

## Dependencies

None.

## Risks

Sharing results across permission boundaries. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-PLATFORM-LOCAL-RUNTIME-001](../../specs/platform/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/platform/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "mcp",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The new overlap test did not compile because the manager discovery boundary had not yet been implemented.",
    "evidence": [
      ".local-proof/06/attempt-01-red.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-01-red.log": "e16957458f21c4ed1db006520cea77e64eacdf6977beba2aa6138cfc76f4d44b"
    },
    "verdict": "fail",
    "resolution": "Added a manager-scoped flight group and wired only standard Cursor native verification through it."
  },
  {
    "id": "mcp",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The implementation draft did not compile because canonical identity fingerprinting returns an error as well as a digest.",
    "evidence": [
      ".local-proof/06/attempt-02-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-02-green.log": "48d06eddd658b7e1e984c7ff7d8e8a47185fa2421779db2c7400350998898f88"
    },
    "verdict": "fail",
    "resolution": "Handled fingerprint failure by bypassing sharing."
  },
  {
    "id": "mcp",
    "attempt": 3,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The test reached the result but compared the observer exit-code field as int instead of int64.",
    "evidence": [
      ".local-proof/06/attempt-03-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-03-green.log": "c631b64d160fc1e7b798fa12fad28c3231e01f3ac2318fa6f352fd662de5cc43"
    },
    "verdict": "fail",
    "resolution": "Matched the observer field type and reran the service-boundary test."
  },
  {
    "id": "mcp",
    "attempt": 4,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The local Cursor command failure was shared across overlapping verification callers; cancellation of one waiter did not cancel the other.",
    "evidence": [
      ".local-proof/06/attempt-04-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-04-green.log": "2656dcb9e2866a34418a7e5bdd46f48cea046af937f016e7b1c069f0b762ed7c"
    },
    "verdict": "pass",
    "resolution": "Added bounded detached execution, per-waiter cancellation, completion cleanup, and sanitized command diagnostics."
  },
  {
    "id": "mcp",
    "attempt": 5,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "Equivalent waiters coalesced, and a changed environment configuration retried successfully after the first failure.",
    "evidence": [
      ".local-proof/06/attempt-05-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-05-green.log": "879b3e02b228341dfbacfc25394319276e7d1893ee2a69fe5e4f60c8483d325e"
    },
    "verdict": "pass",
    "resolution": "Included effective environment identity in the flight key."
  },
  {
    "id": "mcp",
    "attempt": 6,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The test confirmed the second identical caller joined the in-flight call before cancellation; distinct credentials and retries remained independent.",
    "evidence": [
      ".local-proof/06/attempt-06-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-06-green.log": "3441949053b3aeee9a0957defcab94ced9ad7a4ad755c777e0870bbaf7b799ab"
    },
    "verdict": "pass",
    "resolution": "Finalized the deterministic waiter-count assertion and retry controls."
  },
  {
    "id": "mcp",
    "attempt": 7,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The required Cursor MCP test passed after the final cancellation, credential-isolation, no-failure-cache, and changed-config retry assertions.",
    "evidence": [
      ".local-proof/06/attempt-07-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-07-green.log": "4460863be0d0145c091c868e89a4fbb2f62d43cd19e49da24c1ea15c5dc40406"
    },
    "verdict": "pass",
    "resolution": "Final required-command rerun passed."
  },
  {
    "id": "mcp",
    "attempt": 8,
    "revision": "3044a5a369 + working tree",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d",
    "observed": "The required Cursor MCP test passed after the runner identity change used to satisfy scoped lint.",
    "evidence": [
      ".local-proof/06/attempt-08-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-08-green.log": "63ca9fb311b17d7e7ca89debcf38a9def67d6537873d68a48a18863789453d7b"
    },
    "verdict": "pass",
    "resolution": "Final required-command rerun passed with the lint adjustment included."
  },
  {
    "id": "mcp",
    "attempt": 9,
    "revision": "3044a5a369 + working tree",
    "observed": "The first custom-runner regression draft used invalid escaped tool output and closed its release channel twice, so it failed in the test fixture.",
    "evidence": [
      ".local-proof/06/attempt-09-fixture-red.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-09-fixture-red.log": "80231f0a38bad2077b378ea66dae0919651fae7a67b616ef1d1dea85935c72a3"
    },
    "verdict": "blocked",
    "resolution": "Corrected the fake tool output and made runner release cleanup idempotent.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 10,
    "revision": "3044a5a369 + working tree",
    "observed": "The closure-based custom-runner test passed before the correction, so it did not reproduce a collision on this build.",
    "evidence": [
      ".local-proof/06/attempt-10-green-nonreproducing.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-10-green-nonreproducing.log": "9782d5ce8fee21b37d1433cf54c7bfd5f9f7fb9c9dad53838a6c09cd8f8338d4"
    },
    "verdict": "blocked",
    "resolution": "Changed the case to reuse the same custom runner value across overlapping calls, which reliably exposed unsafe custom-runner sharing.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 11,
    "revision": "3044a5a369 + working tree",
    "observed": "The second caller did not launch its custom runner while the first call was blocked, confirming that the in-flight key incorrectly shared custom runners.",
    "evidence": [
      ".local-proof/06/attempt-11-red.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-11-red.log": "071c96956a66d86e2d09f05bf656fdccb17d1ebf32dac7dd19fae929da3feba1"
    },
    "verdict": "fail",
    "resolution": "Limited sharing to nil and default ExecNativeMCPCommandRunner values; custom runners bypass the flight group.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 12,
    "revision": "3044a5a369 + working tree",
    "observed": "The required overlap test passed with the default runner coalescing and the custom runner bypass case launching independently.",
    "evidence": [
      ".local-proof/06/attempt-12-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-12-green.log": "94c7a517d95e803cc1241aadb4a8bf1e4450e509734d73aa735f6cfb1d982a53"
    },
    "verdict": "pass",
    "resolution": "Removed reflection and custom-runner formatting from the discovery key.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 13,
    "revision": "3044a5a369 + working tree",
    "observed": "The MCP overlap and late-disconnect lifecycle tests passed under the race detector.",
    "evidence": [
      ".local-proof/06/attempt-13-race-green.log"
    ],
    "sha256": {
      ".local-proof/06/attempt-13-race-green.log": "61a58e038de6fd907e3a1e36a559a6320775f468fd9862f2ded694ca80c5f5f8"
    },
    "verdict": "pass",
    "resolution": "Confirmed the manager-scoped flight and custom-runner bypass under race instrumentation.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 14,
    "revision": "3044a5a369 + working tree",
    "observed": "Scoped Go lint passed for the lifecycle, process, and API files in these corrections.",
    "evidence": [
      ".local-proof/lint/attempt-04.log"
    ],
    "sha256": {
      ".local-proof/lint/attempt-04.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The scoped linter reported zero issues.",
    "digest": "216caeb492f89fbc216a86c452c4c7bfc2795e1f2ec13b24a4a314ad3a70d93d"
  },
  {
    "id": "mcp",
    "attempt": 15,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "2a1e121ce4807f461961703e29da28bc111babb5a41db0961fc647cdf81eb289",
    "observed": "A superseded preparation returned while the newer command remained blocked. The runner saw one verification. Cancellation, explicit retry and log redaction passed separately.",
    "evidence": [
      ".local-proof/final/06.log"
    ],
    "sha256": {
      ".local-proof/final/06.log": "0bc624a089300d8e24bf11390e66e1d1f45a1c294f397bfcc47a57ba7fb59942"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  }
]
```
