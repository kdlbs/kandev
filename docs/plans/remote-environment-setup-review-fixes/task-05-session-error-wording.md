---
id: "05-session-error-wording"
specification_version: 1
title: "Name the requested session state in errors"
status: done
wave: 5
depends_on:
  - "04-setup-cleanup-retry"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-SESSION-STOP-SETTLEMENT-001
acceptance_criteria:
  - AC-TASKS-SESSION-STOP-SETTLEMENT-001.4
system_design:
  - ../../specs/tasks/system-design/session-stop-settlement.md
---

# Task 05: Name the requested session state in errors

## Summary

Choose the session transition failure prefix from the requested final state so
cancel errors do not claim that Kandev was completing a session.

## In scope

- Error wrapping around `transitionSessionState` in `StopSessionDetailed`.
- A focused test for cancellation and completion target wording.

## Out of scope

- Error classification, provider teardown behavior or user-facing copy outside
  this transition error.

## Acceptance

- Failed cancellation says the session could not be cancelled.
- Failed completion says the session could not be completed.
- The original transition error remains wrapped for callers.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/executor/executor_complete_session_test.go","apps/backend/internal/orchestrator/executor/executor_interaction.go","apps/backend/internal/orchestrator/executor/executor_interaction_error_wording_test.go","apps/backend/internal/orchestrator/executor/executor_interaction_test.go","docs/specs/tasks/requirements/session-stop-settlement.md","docs/specs/tasks/system-design/session-stop-settlement.md"],"scenarios":[{"id":"session-target-state-error","ac":["AC-TASKS-SESSION-STOP-SETTLEMENT-001.4"],"owner":"05-session-error-wording","setup":"Make a persisted session-state transition return an error for each supported target state.","action":"Call the stop path with cancellation and completion targets.","expected":"Each error names its requested state and wraps the original transition error.","check":"Run the targeted orchestrator/executor unit test.","surfaces":[]}]}
```

## Verification

- `AC-TASKS-SESSION-STOP-SETTLEMENT-001.4`: test both final-state targets and error wrapping.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator/executor -run '^TestSessionStopErrorDescribesRequestedFinalState$' -count=1)
bash scripts/lint-go-changed apps/backend/internal/orchestrator/executor/executor_interaction.go apps/backend/internal/orchestrator/executor/executor_interaction_error_wording_test.go
```

## Files likely touched

- `apps/backend/internal/orchestrator/executor/executor_interaction.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction_test.go`
- `apps/backend/internal/orchestrator/executor/executor_interaction_error_wording_test.go`

## Dependencies

Task 04.

## Risks

None.

## Parallelism

`sequential`

## Inputs

- `docs/specs/tasks/requirements/session-stop-settlement.md`, `AC-TASKS-SESSION-STOP-SETTLEMENT-001.4`.
- `docs/specs/tasks/system-design/session-stop-settlement.md`, state-transition error mapping.
- Existing `StopSessionDetailed` implementation and transition-error tests.

## Results

- The targeted race test passed for cancellation and completion errors, including
  wrapping the original persisted transition error. Wording now follows the
  requested final state.
- The changed-package Go lint command found no issue in the wording code or new
  focused test. It failed on the existing 1,243-line
  `executor_interaction_test.go`, above the repository's 800-line limit; the
  F7 regression test remains in a separate file.

```json
[
  {
    "id": "session-target-state-error",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "cb6c8a2cc1aa999627a63c8a22dc365e8681c3c49c0e7fda92b17d1452b57f5e",
    "observed": "The target-state error test passed under the race detector and verifies both cancellation and completion wording plus error wrapping. Changed-package lint reported one file-length-limit issue in the existing executor_interaction_test.go; it did not report the state-specific wording or the new focused test file.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f7-go-lint-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f7-go-lint-final.log": "e54a011a4cbb364f6031adbc6834a3b27ba059d9421f93dc9a781a79398d2b6f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log": "2c193182a3bd234d7f1e96ac189edb27b530200df2a2af294e6d683064fb462f"
    }
  },
  {
    "id": "session-target-state-error",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "cd8a4a9201a6a5eb205b95b8c98994254471e0c316bfe408d2cbd88c1b1bf1c4",
    "observed": "The targeted session transition test passed for both cancellation and completion errors; each message names the requested final state and wraps the transition failure.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e"
    },
    "resolution": "Reran the existing state-specific wording regression alongside completed-session cleanup tests."
  },
  {
    "id": "session-target-state-error",
    "attempt": 3,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "8d4862344601278dcd6a0f3af5528d57170c2bb7b00650b1db3fd1f09c8b130e",
    "observed": "The focused orchestrator executor suite passed for session stop and completion error wording.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log": "2c193182a3bd234d7f1e96ac189edb27b530200df2a2af294e6d683064fb462f"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks."
  },
  {
    "id": "session-target-state-error",
    "attempt": 4,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "c599e4add917285557972acca01ee8bddaa65c289f313ff4e8b8e603b873b83d",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task05-backend-race.log": "2c193182a3bd234d7f1e96ac189edb27b530200df2a2af294e6d683064fb462f"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "session-target-state-error",
    "attempt": 5,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "4c47040e5a22cce4be5e9fb7a08b15bbf0788e381d751a416fa10f3db65af975",
    "observed": "The race test passed for cancellation and completion targets, verifying state-specific wording and preservation of the original transition error. Changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task05-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task05-backend-race.log": "316172806c13edfa6f131a9d0b1527b54d6308669376090c5e264381871e0f23",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Rebound the target-state wording result to the finalized package inputs."
  }
]
```
