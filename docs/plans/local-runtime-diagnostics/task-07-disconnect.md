---
id: "07-disconnect"
specification_version: 1
title: "Make late stream disconnects idempotent"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-PLATFORM-LOCAL-RUNTIME-001.7
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
---

# Task 07: Make late stream disconnects idempotent

## Summary

The retired execution produces no duplicate failure notification or warning. The successor remains live and the database failure remains visible.

## In scope

Fence handleStreamDisconnect by execution and startup generation. Classify only confirmed removal as benign. Retain recovery and failure publication for live owners and surface unknown persistence failures.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-PLATFORM-LOCAL-RUNTIME-001.7 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_disconnect_late_test.go"
  ],
  "scenarios": [
    {
      "id": "disconnect",
      "ac": [
        "AC-PLATFORM-LOCAL-RUNTIME-001.7"
      ],
      "owner": "07-disconnect",
      "setup": "Remove an execution, register a successor and inject a separate database failure",
      "action": "Deliver duplicate disconnects for the old execution and a real failure for the live one",
      "expected": "The retired execution produces no duplicate failure notification or warning. The successor remains live and the database failure remains visible.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestLateStreamDisconnect' ./internal/agent/runtime/lifecycle)",
      "surfaces": []
    }
  ]
}
```

## Verification

Remove an execution, register a successor and inject a separate database failure. Deliver duplicate disconnects for the old execution and a real failure for the live one. The retired execution produces no duplicate failure notification or warning. The successor remains live and the database failure remains visible.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestLateStreamDisconnect' ./internal/agent/runtime/lifecycle)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_disconnect_late_test.go`

## Dependencies

None.

## Risks

Marking a replacement execution failed. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-PLATFORM-LOCAL-RUNTIME-001](../../specs/platform/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/platform/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "disconnect",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "Compilation could not start because the test imported zapcore from the wrong package path.",
    "evidence": [
      ".local-proof/07/attempt-01-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-01-red.log": "bbb99a861ce18ac773de2ada7b2eb24db560a12cfb8b9355bbb252d5692e103e"
    },
    "verdict": "blocked",
    "resolution": "Changed the import to go.uber.org/zap/zapcore."
  },
  {
    "id": "disconnect",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "Compilation exposed an unavailable observer FilterLevel method.",
    "evidence": [
      ".local-proof/07/attempt-02-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-02-red.log": "008e40991502c99dea99247ebcfc5b0c1ad08f2557778391c0ece6d527ab0f34"
    },
    "verdict": "blocked",
    "resolution": "Counted warning entries from observer records directly."
  },
  {
    "id": "disconnect",
    "attempt": 3,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The revised warning counter was not yet connected to the assertion and obsolete FilterLevel calls remained.",
    "evidence": [
      ".local-proof/07/attempt-03-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-03-red.log": "c09ed97110e085165d33d754de6b86dc825dffaebe95c1a3f7621c5d319be0b5"
    },
    "verdict": "blocked",
    "resolution": "Completed the test observer assertions."
  },
  {
    "id": "disconnect",
    "attempt": 4,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The live disconnect control remained READY because the fixture session had not been marked initialized.",
    "evidence": [
      ".local-proof/07/attempt-04-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-04-red.log": "34e481c9d3e9b38f7a76c92f29b94c93ea29bbc55915226aa242d6bf536d90ea"
    },
    "verdict": "fail",
    "resolution": "Initialized both executions so the test exercises the live disconnect path."
  },
  {
    "id": "disconnect",
    "attempt": 5,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The retired execution published two duplicate agentctl.error events.",
    "evidence": [
      ".local-proof/07/attempt-05-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-05-red.log": "8e34e878ddbb501d647a68539e7479512b03aeaa3970d0eb9f60aa4c9f283ff5"
    },
    "verdict": "fail",
    "resolution": "Fenced disconnect handling against the current execution and startup generation."
  },
  {
    "id": "disconnect",
    "attempt": 6,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The test panicked while asserting an error field because the observer stored it as a string.",
    "evidence": [
      ".local-proof/07/attempt-06-green.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-06-green.log": "4a98444799a9ef50ba87f849216563e7591cb768d22f03e928791da75537203f"
    },
    "verdict": "blocked",
    "resolution": "Compared the structured field using its actual string type."
  },
  {
    "id": "disconnect",
    "attempt": 7,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The test passed an integer to require.Len, which expects a collection.",
    "evidence": [
      ".local-proof/07/attempt-07-green.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-07-green.log": "7d8caf85aa1affec0fa0b0b7538b52cf88a5390b3bcd1b5ef0cd1ac1188de2b2"
    },
    "verdict": "blocked",
    "resolution": "Changed the warning count assertion to an integer equality assertion."
  },
  {
    "id": "disconnect",
    "attempt": 8,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The focused disconnect test passed: late retired disconnects produced no duplicate event or warning, while the live successor became failed and exposed the persistence error.",
    "evidence": [
      ".local-proof/07/attempt-08-green.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-08-green.log": "7a78cbfcb00c965d16e201dcaf69c7930a6a6f0e21d49f991d9dfe3d4a1dcdb2"
    },
    "verdict": "pass",
    "resolution": "Confirmed the live owner retains failure publication and logging."
  },
  {
    "id": "disconnect",
    "attempt": 9,
    "revision": "3044a5a369 + working tree",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368",
    "observed": "The final required command passed after the lifecycle package received the remaining work-order changes.",
    "evidence": [
      ".local-proof/07/attempt-09-green.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-09-green.log": "b7702a99e405e7cdcd529a45609760ae3adc506369d8490b512ea1379dc7641f"
    },
    "verdict": "pass",
    "resolution": "Final rerun passed."
  },
  {
    "id": "disconnect",
    "attempt": 10,
    "revision": "3044a5a369 + working tree",
    "observed": "Calling the disconnect handler with a nil execution panicked while logging the removed-execution identity.",
    "evidence": [
      ".local-proof/07/attempt-10-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-10-red.log": "44c208facc9d03ccf406e93d07a288bb5fee43b3bbdac1cca580f5a84b277aa6"
    },
    "verdict": "fail",
    "resolution": "Added a nil guard that logs without dereferencing execution fields.",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368"
  },
  {
    "id": "disconnect",
    "attempt": 11,
    "revision": "3044a5a369 + working tree",
    "observed": "The attempt-path nil guard was safe, but the startup-generation entry point still dereferenced a nil execution.",
    "evidence": [
      ".local-proof/07/attempt-11-partial-red.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-11-partial-red.log": "6253510107fc4c8ced65ea9a5e06547679b0f9d73fd1c996a2f9ff6589b0b7ec"
    },
    "verdict": "fail",
    "resolution": "Added the same safe nil guard to the startup-generation entry point and removed the duplicate attempt-path guard.",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368"
  },
  {
    "id": "disconnect",
    "attempt": 12,
    "revision": "3044a5a369 + working tree",
    "observed": "Late disconnect handling passed for nil inputs, removed executions, and the live successor database-failure control.",
    "evidence": [
      ".local-proof/07/attempt-12-green.log"
    ],
    "sha256": {
      ".local-proof/07/attempt-12-green.log": "361c831d31a7d830d51356a135cd499e2115bb59655d2a6a3d6a18abc9869251"
    },
    "verdict": "pass",
    "resolution": "Both disconnect entry points now emit a bounded nil-safe debug record.",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368"
  },
  {
    "id": "disconnect",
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
    "resolution": "Confirmed lifecycle ownership and event handling under race instrumentation.",
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368"
  },
  {
    "id": "disconnect",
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
    "digest": "1418e9cea15c3d78cc091e89f7452445d9ffa3e6303722eccc48f0b0a26a1368"
  },
  {
    "id": "disconnect",
    "attempt": 15,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "887a3f4b56020ced35b79f5352a5c02473f6334b74c0210dfabac7a9da5f5e85",
    "observed": "Late disconnects left replacement execution ownership intact.",
    "evidence": [
      ".local-proof/final/07.log"
    ],
    "sha256": {
      ".local-proof/final/07.log": "f4a1f52eab4ab64b39127223fbcd25aee13da4f0dcc3b62d1edda2ac6fc1966b"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  }
]
```
