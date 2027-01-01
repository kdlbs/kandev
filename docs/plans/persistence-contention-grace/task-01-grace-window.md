---
id: "01-grace-window"
specification_version: 1
title: "Add the contention grace window"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007
acceptance_criteria:
  - AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007.9
system_design:
  - ../../specs/platform/system-design/postgres-domain-store-parity.md
---

# Task 01: Add the contention grace window

## Summary

Keep healthy SQLite persistence healthy while only deadline failures occur for less than 60 seconds.

## In scope

- The grace window in the periodic health loop and its warning.
- Removing the three second confirmation and `SetConfirmationDelay`.
- Marking the November decision as superseded when this ships.

## Out of scope

- Probe interval, probe deadline, startup, PostgreSQL and maintenance rules.
- Finding the cause of slow writes.

## Acceptance

- Deadline failures shorter than 60 seconds never change health.
- A lasting delay and every real error still make persistence unhealthy, and it recovers without a restart.

## UI mocks

No visual change in this work order.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6574.json",
    "apps/backend/internal/backendapp/persistence_middleware.go",
    "apps/backend/internal/backendapp/persistence_middleware_test.go",
    "apps/backend/internal/persistence/requiredstores/health.go",
    "apps/backend/internal/persistence/requiredstores/health_confirmation_test.go",
    "apps/backend/internal/persistence/requiredstores/health_test.go",
    "docs/decisions/2026-11-25-confirm-contention-health-failures.md",
    "docs/decisions/2026-12-31-persistence-contention-grace.md"
  ],
  "scenarios": [
    {
      "id": "short-delay-stays-healthy",
      "ac": [
        "AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007.9"
      ],
      "owner": "01-grace-window",
      "surfaces": [],
      "setup": "A healthy SQLite pool, an injected clock and a held writer.",
      "action": "Run periodic checks for less than 60 seconds, then release the writer.",
      "expected": "Health does not change, stateful requests are admitted, and each failed check logs one sanitized warning. A success closes the window.",
      "check": "Run the required store and persistence middleware tests."
    },
    {
      "id": "lasting-delay-is-recorded",
      "ac": [
        "AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007.9"
      ],
      "owner": "01-grace-window",
      "surfaces": [],
      "setup": "Deadline failures that continue past 60 seconds.",
      "action": "Run the check at the end of the window, then a successful check.",
      "expected": "Persistence becomes unhealthy once and then recovers.",
      "check": "Run the required store tests.",
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "other-results-unchanged",
      "ac": [
        "AC-PLATFORM-POSTGRES-DOMAIN-STORE-PARITY-007.9"
      ],
      "owner": "01-grace-window",
      "surfaces": [],
      "setup": "An open window, then a missing table, a driver error, mixed failures, cancellation, a maintenance deferral, an unhealthy store, startup and PostgreSQL.",
      "action": "Run one check for each case.",
      "expected": "Real errors are recorded at once. A deferral closes the window without a record. Startup and PostgreSQL behave as before.",
      "check": "Run the required store tests with the race detector."
    }
  ]
}
```

## Verification

Run from the repository root. Browser tests need the prerequisites in the
[E2E quick start](../../../apps/web/e2e/README.md).

```bash
(cd apps/backend && go test -race ./internal/persistence/requiredstores)
(cd apps/backend && go test ./internal/backendapp -run Persistence)
```

## Files likely touched

- The files in the scenario inputs.

## Dependencies

None.

## Risks

- A database that hangs without an error is reported up to about 60 seconds later. Requests can wait during that time.
- The tests need an injected clock, not real waits.

## Parallelism

`parallel-safe with the storage plan`

## Inputs

- [Requirement 007](../../specs/platform/requirements/postgres-domain-store-parity.md) and [contention confirmation](../../specs/platform/system-design/postgres-domain-store-parity.md#sqlite-contention-confirmation).
- [ADR: contention grace](../../decisions/2026-12-31-persistence-contention-grace.md).
- `runProbeCycle`, `shouldConfirm` and `MarkUnavailable` in `health.go`.

## Results

```json
[
  {
    "id": "short-delay-stays-healthy",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8bd66f1a1720f89459d74b42861be9303db659382c5a2f22984dadd423d8d551",
    "observed": "The required-store race tests pass the injected-clock short-delay cases: deadline-only contention stays healthy, stateful requests remain admitted, a sanitized warning is emitted per failed check and success closes the window.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/backendapp-persistence.txt": "1b59933aa45af8e3bf5161d8003bb41994ca410eddb5fa23fa55a3389e8ad91b"
    },
    "verdict": "pass"
  },
  {
    "id": "lasting-delay-is-recorded",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8bd66f1a1720f89459d74b42861be9303db659382c5a2f22984dadd423d8d551",
    "observed": "The required-store race suite passes the 60 second boundary: sustained deadline-only contention marks persistence unavailable once, and a successful probe restores health.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb"
    },
    "verdict": "pass"
  },
  {
    "id": "other-results-unchanged",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d",
    "digest": "8bd66f1a1720f89459d74b42861be9303db659382c5a2f22984dadd423d8d551",
    "observed": "The required-store race and backendapp persistence suites pass immediate recording for real errors and mixed failures, deferral behavior, unhealthy-store behavior, startup and PostgreSQL controls.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-resume/backendapp-persistence.txt": "1b59933aa45af8e3bf5161d8003bb41994ca410eddb5fa23fa55a3389e8ad91b"
    },
    "verdict": "pass"
  },
  {
    "id": "short-delay-stays-healthy",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf",
    "digest": "165b50d6afef64e930e4264652914cb96d81a2bac8be0597b57d0adbe2650836",
    "observed": "The isolated required-store race suite passes the injected-clock short-delay cases: deadline-only contention stays healthy, stateful requests remain admitted, a sanitized warning is emitted per failed check and success closes the window.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt": "54eca15eac08589d27ea78751155a4a3467ea854f5498ba24fd15e7b94041d60"
    },
    "verdict": "pass",
    "resolution": "Reran in the isolated origin/main worktree with storage changes absent."
  },
  {
    "id": "lasting-delay-is-recorded",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf",
    "digest": "165b50d6afef64e930e4264652914cb96d81a2bac8be0597b57d0adbe2650836",
    "observed": "The isolated required-store race suite passes the 60 second boundary: sustained deadline-only contention marks persistence unavailable once, and a successful probe restores health.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb"
    },
    "verdict": "pass",
    "resolution": "Reran in the isolated origin/main worktree with storage changes absent."
  },
  {
    "id": "other-results-unchanged",
    "attempt": 2,
    "revision": "dfd513564072af83630cb2f52ac0b41eb83f7faf",
    "digest": "165b50d6afef64e930e4264652914cb96d81a2bac8be0597b57d0adbe2650836",
    "observed": "The isolated required-store race and backendapp persistence suites pass immediate recording for real errors and mixed failures, deferral behavior, unhealthy-store behavior, startup and PostgreSQL controls.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt": "54eca15eac08589d27ea78751155a4a3467ea854f5498ba24fd15e7b94041d60"
    },
    "verdict": "pass",
    "resolution": "Reran in the isolated origin/main worktree with storage changes absent."
  },
  {
    "id": "short-delay-stays-healthy",
    "attempt": 3,
    "revision": "00a079d3ea399b8dd18f58a8b88e511f028b4add",
    "digest": "d83bc86cb802117acf153dea9c67e5e9170cf7d90d6105297c267ae1edb1b623",
    "observed": "The isolated required-store race suite passes the injected-clock short-delay cases: deadline-only contention stays healthy, stateful requests remain admitted, a sanitized warning is emitted per failed check and success closes the window.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt": "54eca15eac08589d27ea78751155a4a3467ea854f5498ba24fd15e7b94041d60"
    },
    "verdict": "pass",
    "resolution": "The current PR highlight was added as a declared input; isolated code and test evidence remains current."
  },
  {
    "id": "lasting-delay-is-recorded",
    "attempt": 3,
    "revision": "00a079d3ea399b8dd18f58a8b88e511f028b4add",
    "digest": "d83bc86cb802117acf153dea9c67e5e9170cf7d90d6105297c267ae1edb1b623",
    "observed": "The isolated required-store race suite passes the 60 second boundary: sustained deadline-only contention marks persistence unavailable once, and a successful probe restores health.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb"
    },
    "verdict": "pass",
    "resolution": "The current PR highlight was added as a declared input; isolated code and test evidence remains current."
  },
  {
    "id": "other-results-unchanged",
    "attempt": 3,
    "revision": "00a079d3ea399b8dd18f58a8b88e511f028b4add",
    "digest": "d83bc86cb802117acf153dea9c67e5e9170cf7d90d6105297c267ae1edb1b623",
    "observed": "The isolated required-store race and backendapp persistence suites pass immediate recording for real errors and mixed failures, deferral behavior, unhealthy-store behavior, startup and PostgreSQL controls.",
    "evidence": [
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt"
    ],
    "sha256": {
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/requiredstores-race.txt": "e27b4c582fba80426dab1858f875d20fa7d6174215e2c829e93802e927a677bb",
      "/home/worker/.kandev/tasks/we-need-to-improve-t_nvf30l42/.kandev-artifacts/runs/persistence-contention-grace/implement-isolated/backendapp-persistence.txt": "54eca15eac08589d27ea78751155a4a3467ea854f5498ba24fd15e7b94041d60"
    },
    "verdict": "pass",
    "resolution": "The current PR highlight was added as a declared input; isolated code and test evidence remains current."
  }
]
```
