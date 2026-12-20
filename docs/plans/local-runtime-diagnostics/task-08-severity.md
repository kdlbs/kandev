---
id: "08-severity"
specification_version: 1
title: "Separate expected inactivity from operational failures"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-PLATFORM-LOCAL-RUNTIME-001.8
system_design:
  - ../../specs/platform/system-design/local-runtime-diagnostics.md
---

# Task 08: Separate expected inactivity from operational failures

## Summary

Expected cases emit at most debug records. Each genuine failure remains visible at warning or higher with bounded context.

## In scope

Branch on established repository identity, caller cancellation and the provider sentinel at the emitting sites. Preserve transport status, notification retry behavior and child log forwarding. Never filter arbitrary log text.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-PLATFORM-LOCAL-RUNTIME-001.8 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/workspace_git_poll.go",
    "apps/backend/internal/agentctl/server/process/workspace_monitor.go",
    "apps/backend/internal/agentctl/server/process/manager_submodules.go",
    "apps/backend/internal/agentctl/server/process/manager_submodule_test.go",
    "apps/backend/internal/agentctl/server/api/git.go",
    "apps/backend/internal/notifications/service/runtime_updates.go",
    "apps/backend/internal/agentctl/server/process/runtime_severity_test.go",
    "apps/backend/internal/agentctl/server/api/runtime_severity_test.go",
    "apps/backend/internal/notifications/service/runtime_severity_test.go"
  ],
  "scenarios": [
    {
      "id": "severity",
      "ac": [
        "AC-PLATFORM-LOCAL-RUNTIME-001.8"
      ],
      "owner": "08-severity",
      "setup": "Pair a non-repository, cancelled Git request and absent subscriber with a broken repository, live timeout and failing provider",
      "action": "Run polling, status inspection and update delivery for each pair",
      "expected": "Expected cases emit at most debug records. Each genuine failure remains visible at warning or higher with bounded context.",
      "check": "(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestRuntimeSeverity' ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/notifications/service)",
      "surfaces": []
    }
  ]
}
```

## Verification

Pair a non-repository, cancelled Git request and absent subscriber with a broken repository, live timeout and failing provider. Run polling, status inspection and update delivery for each pair. Expected cases emit at most debug records. Each genuine failure remains visible at warning or higher with bounded context.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestRuntimeSeverity' ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/notifications/service)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_git_poll.go`
- `apps/backend/internal/agentctl/server/process/workspace_monitor.go`
- `apps/backend/internal/agentctl/server/process/manager_submodules.go`
- `apps/backend/internal/agentctl/server/process/manager_submodule_test.go`
- `apps/backend/internal/agentctl/server/api/git.go`
- `apps/backend/internal/notifications/service/runtime_updates.go`
- `apps/backend/internal/agentctl/server/process/runtime_severity_test.go`
- `apps/backend/internal/agentctl/server/api/runtime_severity_test.go`
- `apps/backend/internal/notifications/service/runtime_severity_test.go`

## Dependencies

None.

## Risks

Silencing actionable failures. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-PLATFORM-LOCAL-RUNTIME-001](../../specs/platform/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/platform/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "severity",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b",
    "observed": "The first test draft had API fixture imports that did not compile; process and notification checks already showed the expected warning-level failures.",
    "evidence": [
      ".local-proof/08/attempt-01-red.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-01-red.log": "320e6ad9fc5af8d4ee03b669796c4492817774434560b830dd21b20fec513f82"
    },
    "verdict": "blocked",
    "resolution": "Corrected the API test fixture and logger setup before capturing a clean behavioral baseline."
  },
  {
    "id": "severity",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b",
    "observed": "Non-repository polling, canceled status inspection, and no-subscriber delivery were still logged above debug before the severity changes.",
    "evidence": [
      ".local-proof/08/attempt-02-red.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-02-red.log": "3f81f667234d221d9afc27822cb60d919fcdd3a6d66dc4fc70befdb8f05045a5"
    },
    "verdict": "fail",
    "resolution": "Used repository identity, context cancellation, and the provider sentinel to select expected-inactivity severity."
  },
  {
    "id": "severity",
    "attempt": 3,
    "revision": "3044a5a369 + working tree",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b",
    "observed": "All three runtime severity test packages passed with the expected debug and warning/error controls.",
    "evidence": [
      ".local-proof/08/attempt-03-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-03-green.log": "7c27248a46ffc852f5354b0559284f6e74084d8506f72d43e11a3263963b0ecb"
    },
    "verdict": "pass",
    "resolution": "Added debug handling for non-repository polling, canceled Git work, and absent local subscribers."
  },
  {
    "id": "severity",
    "attempt": 4,
    "revision": "3044a5a369 + working tree",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b",
    "observed": "The request timeout was exercised while a fake Git command was running; timeout and broken-repository controls remained warning or higher.",
    "evidence": [
      ".local-proof/08/attempt-04-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-04-green.log": "6dfb786f2215404740b70764553fca2021a22bc54dfdc6a379c003ef89fea281"
    },
    "verdict": "pass",
    "resolution": "Verified the timeout branch preserves the existing HTTP status and error code."
  },
  {
    "id": "severity",
    "attempt": 5,
    "revision": "3044a5a369 + working tree",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b",
    "observed": "The final required command passed process, API, and notification severity tests after the final cancellation guard.",
    "evidence": [
      ".local-proof/08/attempt-05-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-05-green.log": "c7ab6448a6d8ee0d19d77e58dd6a101bdb018d0b417badf5fab8c3c537939e25"
    },
    "verdict": "pass",
    "resolution": "Final rerun passed with failed provider delivery still warning-level and retry claims released."
  },
  {
    "id": "severity",
    "attempt": 6,
    "revision": "3044a5a369 + working tree",
    "observed": "A wrapped canceled Git error exposed its raw token-bearing message in the API log fields.",
    "evidence": [
      ".local-proof/08/attempt-06-red.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-06-red.log": "0c3d800dcce70ac197706268c5d25714b5ff09dbd14e0e70e6abb8602bed62ee"
    },
    "verdict": "fail",
    "resolution": "Removed the raw error field from caller-cancellation logs while retaining operation, class, and safe identity fields.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 7,
    "revision": "3044a5a369 + working tree",
    "observed": "An expired Git discovery deadline was logged at debug and returned without a warning-level failure.",
    "evidence": [
      ".local-proof/08/attempt-07-red.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-07-red.log": "ed72a13ff43d1a50ff097e6c080d6fbe6af732d2c5d13bd2d0b4238177628538"
    },
    "verdict": "fail",
    "resolution": "Only caller cancellation is benign; an expired deadline proceeds to Git and keeps its warning-level failure.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 8,
    "revision": "3044a5a369 + working tree",
    "observed": "A repository with a broken .git pointer was skipped as an ordinary non-repository tracker.",
    "evidence": [
      ".local-proof/08/attempt-08-red.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-08-red.log": "312d431a376b15eb7ac37f24b70d92f2a480466522dcd61136108e85b4ce35fb"
    },
    "verdict": "fail",
    "resolution": "Only a genuinely absent .git entry is skipped; an existing marker is sent through Git and reports the failure.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 9,
    "revision": "3044a5a369 + working tree",
    "observed": "The API status request test passed with cancellation diagnostics excluding raw wrapped error data.",
    "evidence": [
      ".local-proof/08/attempt-09-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-09-green.log": "b9039c74c77c79293403d7a0712fb0fa1f330c3cb416115b34839b97ed87aefb"
    },
    "verdict": "pass",
    "resolution": "Canceled requests retain the expected status code and bounded debug classification.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 10,
    "revision": "3044a5a369 + working tree",
    "observed": "The adjacent submodule diagnostic observer test still expected a warning for a plain non-repository directory.",
    "evidence": [
      ".local-proof/08/attempt-10-red-existing-submodule-expectation.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-10-red-existing-submodule-expectation.log": "1663b0af1f7db9a7abd84edd8ad52817023087a96dc8a5956315a7d212de0a3a"
    },
    "verdict": "blocked",
    "resolution": "Changed that observer fixture to use a broken repository marker so it continues to assert warning-level repository failures.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 11,
    "revision": "3044a5a369 + working tree",
    "observed": "The existing submodule diagnostic observer test passed with a broken Git directory marker and retained bounded classification.",
    "evidence": [
      ".local-proof/08/attempt-11-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-11-green.log": "ac72d4d152aa10da9669986b841312d79541baa6f82393cf878ebefeb767f9e5"
    },
    "verdict": "pass",
    "resolution": "The test now covers an operationally broken repository, not expected non-repository inactivity.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 12,
    "revision": "3044a5a369 + working tree",
    "observed": "Runtime severity cases and existing manager submodule discovery tests passed together.",
    "evidence": [
      ".local-proof/08/attempt-12-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-12-green.log": "620727da2d9ea176ab342b79f6da14b4e66cc5a9cb2fc31c475670ecf25dc79d"
    },
    "verdict": "pass",
    "resolution": "Confirmed non-repositories stay debug while deadlines and broken repository metadata remain actionable.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 13,
    "revision": "3044a5a369 + working tree",
    "observed": "The required process, API, and notification severity test command passed after all review corrections.",
    "evidence": [
      ".local-proof/08/attempt-13-green.log"
    ],
    "sha256": {
      ".local-proof/08/attempt-13-green.log": "1e8f88052d9a7615bf423c7bfb63c2d62bb6cd86171020db0f9767bf961951de"
    },
    "verdict": "pass",
    "resolution": "All three service-boundary packages passed the work-order check.",
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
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
    "digest": "41f84e5a3d88e7095334d93afbb06c75953b2eae7b2496253baa24df081d9d4b"
  },
  {
    "id": "severity",
    "attempt": 15,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "37760af09b0f0015cef1acf6c5dd19ca0a201c2ab91842c5b726e9d3f1bfadd5",
    "observed": "Cancellation and non-repository cases stayed quiet. Broken Git pointers and incomplete repositories remained visible.",
    "evidence": [
      ".local-proof/final/08b.log"
    ],
    "sha256": {
      ".local-proof/final/08b.log": "a1438df61e4b5a3f9cdb62a1f93bbfb191e306029863a14f636bbcfa103086bd"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  }
]
```
