---
id: "08-dead-process-check"
specification_version: 1
title: "Count a dead process as ended in the stop tests"
status: done
wave: 8
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENTCTL-INSTANCE-STOP-001
acceptance_criteria:
  - AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11
system_design:
  - ../../specs/platform/system-design/agentctl-instance-stop.md
---





# Task 08: Count a dead process as ended in the stop tests

## Summary

`TestOpenCodeServerOwnership/mixed` sometimes fails after a correct stop. Its helper reads Linux state `X` (dead) as alive ([#6601](https://github.com/kdlbs/kandev/issues/6601)).

## In scope

In `processAlive`, treat state `X` as ended, as it already treats `Z`. Update its comment.
This matches `processidentity` and the Git lifecycle test helper in the same package.

## Out of scope

Product code, which already handles both states, and similar helpers in other packages.

## Acceptance

- The stop tests accept a process that Linux reports as dead or a zombie.
- A process that still runs, sleeps, or is stopped counts as alive.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/manager_killgroup_test.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_linux_test.go"
  ],
  "scenarios": [
    {
      "id": "S1",
      "ac": [
        "AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11"
      ],
      "owner": "agentctl process tests on Linux",
      "setup": "The mixed ownership fixture with a verified private server",
      "action": "Stop the agent process 200 times",
      "expected": "Every run passes, and unrelated servers still respond",
      "check": "(cd apps/backend && go test ./internal/agentctl/server/process -run '^TestOpenCodeServerOwnership$/^mixed$' -count=200)",
      "surfaces": []
    },
    {
      "id": "S2",
      "ac": [
        "AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11"
      ],
      "owner": "agentctl process tests",
      "setup": "The complete process package",
      "action": "Run it once",
      "expected": "Checks that expect a live process still pass",
      "check": "(cd apps/backend && go test ./internal/agentctl/server/process -count=1)",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
(cd apps/backend && go test ./internal/agentctl/server/process -run '^TestOpenCodeServerOwnership$/^mixed$' -count=200)
(cd apps/backend && go test ./internal/agentctl/server/process -count=1)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/manager_killgroup_test.go`

## Dependencies

None.

## Risks

The failure is a race that occurs in about 2% of runs on the reporting host. A passing run alone does not prove the fix. The state rule and the reported 450 clean runs are the main evidence.

## Parallelism

Independent of the other orders. Run Go test builds one at a time on a memory-limited host.

## Inputs

The trace and patch in the issue. A local run on `1d68a0afc3` completed 173 iterations without reproducing the failure.

## Results


```json
[
  {
    "id": "S1",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "57d55d36d4d08009a0831f353c7836c32bbab5a041ce103441ef1886ac0153f1",
    "observed": "The mixed ownership case passed 200 consecutive runs while unrelated servers stayed available.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-08-dead-process-check.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-08-dead-process-check.log": "ef39ff3def1c8079b63dca089157daae8e5580d874f90ca4c871e525b6444372"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 1,
    "revision": "Current implementation checkout at 55625c3 with the work order changes present.",
    "digest": "57d55d36d4d08009a0831f353c7836c32bbab5a041ce103441ef1886ac0153f1",
    "observed": "The full agentctl process package passed once, including live-process expectations.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/task-08-dead-process-check.log"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/task-08-dead-process-check.log": "ef39ff3def1c8079b63dca089157daae8e5580d874f90ca4c871e525b6444372"
    },
    "verdict": "pass"
  },
  {
    "id": "S1",
    "attempt": 2,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/agentctl/server/process -run '^TestOpenCodeServerOwnership$/^mixed$' -count=200)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "624df7ca5578979402508e25041ac2b30686e2e15b4c97a55fce74e7810bed10",
    "observed": "OpenCode mixed ownership case passed 200 repetitions.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  },
  {
    "id": "S2",
    "attempt": 2,
    "resolution": "Refreshed the receipt against the updated work-order and linked design inputs; reran the focused scenario checks on the current working tree.",
    "command": "(cd apps/backend && go test ./internal/agentctl/server/process -count=1)",
    "revision": "baacaca6ed9ccae7145abd553680ce9f2eab43e0 plus tested working tree",
    "digest": "624df7ca5578979402508e25041ac2b30686e2e15b4c97a55fce74e7810bed10",
    "observed": "Full process package test passed.",
    "evidence": [
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md"
    ],
    "sha256": {
      "docs/plans/open-bug-batch/evidence/final-implementation-run.md": "41a8d1887d92dc3ef07e3e7bebadb36161419fe4ec62b605a0c9350e0624f254"
    },
    "verdict": "pass"
  }
]
```
