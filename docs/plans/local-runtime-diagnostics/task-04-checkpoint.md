---
id: "04-checkpoint"
specification_version: 1
title: "Reduce turn checkpoint stalls"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-LOCAL-RUNTIME-001
acceptance_criteria:
  - AC-TASKS-LOCAL-RUNTIME-001.4
system_design:
  - ../../specs/tasks/system-design/local-runtime-diagnostics.md
---

# Task 04: Reduce turn checkpoint stalls

## Summary

The slow fixture shows lower median capture time across ten matched runs with identical tree contents. A deadline still records unavailable history and dispatches once.

## In scope

Time lock wait, index construction and Git subprocesses in CaptureTurnCheckpoint. Remove measured redundant work within a single capture. Preserve the admission budget, private index, reachability refs and pre-dispatch boundary. Never reuse snapshots across turns. Check index and worktree contents after cancellation.

## Out of scope

Live instance mutations, global timeout increases and unrelated refactors.

## Acceptance

- AC-TASKS-LOCAL-RUNTIME-001.4 must hold under the scenario below.
- Preserve the negative control and record the before and after results.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/changes/coordinator.go",
    "apps/backend/internal/task/changes/coordinator_start_capture.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/agent/runtime/lifecycle/turn_checkpoint_latency_test.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_capture.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_latency_test.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_repository_format_test.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_lock.go",
    "apps/backend/internal/agentctl/server/process/turn_checkpoint_timing.go",
    "apps/backend/internal/task/changes/coordinator_start_budget_test.go"
  ],
  "scenarios": [
    {
      "id": "checkpoint",
      "ac": [
        "AC-TASKS-LOCAL-RUNTIME-001.4"
      ],
      "owner": "04-checkpoint",
      "setup": "Use identical clean, dirty and large untracked Git fixtures with a contended checkout and a forced deadline",
      "action": "Admit repeated prompts and compare start trees, dispatch order and elapsed time against the baseline",
      "expected": "The slow fixture shows lower median capture time across ten matched runs with identical tree contents. A deadline still records unavailable history and dispatches once.",
      "check": "(cd apps/backend && KANDEV_TURN_CHECKPOINT_BENCHMARK=1 go test -trimpath -tags fts5 -count=1 -run 'TestTurnCheckpointLatency|TestTurnCheckpointUnknownObjectFormat' ./internal/task/changes ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process)",
      "surfaces": []
    }
  ]
}
```

## Verification

Use identical clean, dirty and large untracked Git fixtures with a contended checkout and a forced deadline. Admit repeated prompts and compare start trees, dispatch order and elapsed time against the baseline. The slow fixture shows lower median capture time across ten matched runs with identical tree contents. A deadline still records unavailable history and dispatches once.

```bash
(cd apps/backend && KANDEV_TURN_CHECKPOINT_BENCHMARK=1 go test -trimpath -tags fts5 -count=1 -run 'TestTurnCheckpointLatency|TestTurnCheckpointUnknownObjectFormat' ./internal/task/changes ./internal/agent/runtime/lifecycle ./internal/agentctl/server/process)
```

Save the failing baseline and passing assertions. Verify at the service boundary. No rendered surface changes. Confirm the named tests execute. Record any new inputs before collecting final evidence.

## Files likely touched

- `apps/backend/internal/task/changes/coordinator.go`
- `apps/backend/internal/task/changes/coordinator_start_capture.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/agentctl/server/process/turn_checkpoint_capture.go`
- `apps/backend/internal/agentctl/server/process/turn_checkpoint_latency_test.go`

## Dependencies

None.

## Risks

Attributing later changes to an earlier turn. Exercise the paired failure case before accepting the change.

## Parallelism

Independent. Run managed browser projects sequentially.

## Inputs

[REQ-TASKS-LOCAL-RUNTIME-001](../../specs/tasks/requirements/local-runtime-diagnostics.md) and [control flow](../../specs/tasks/system-design/local-runtime-diagnostics.md).

## Results

```json
[
  {
    "id": "checkpoint",
    "attempt": 1,
    "revision": "3044a5a369 + working tree",
    "digest": "dec4780701e3b0bc7e88a2045e0b33e282c296646bb0a3988c17418b371e00f8",
    "observed": "The ten-run large-untracked fixture retained the identical tree 5d1785cc940c1660b9d9f0c5c42c4ff1845dad51, reduced Git rev-parse calls from 12 to 8 per contended capture pair, and lowered median capture time from 3.0819285s to 3.076828521s. The tracked-first --renormalize -u experiment failed when a tracked deletion was present, so production keeps git add -A before renormalization. Deadline tests still record unavailable history and dispatch once; sparse, missing-index and changed-history coverage passed.",
    "evidence": [
      ".local-proof/04/checkpoint-revparse-red.log",
      ".local-proof/04/checkpoint-tracked-first-red.log",
      ".local-proof/04/checkpoint-final-focused.log",
      ".local-proof/04/checkpoint-matched-final.log",
      ".local-proof/04/checkpoint-lint-final-2.log"
    ],
    "sha256": {
      ".local-proof/04/checkpoint-revparse-red.log": "f80c6ae3d286a8d8f35ade3736500902d76173b946e72300e25837286c75bf21",
      ".local-proof/04/checkpoint-tracked-first-red.log": "c29ae8aa0206b5858694aa29fb10617921a21ceb20bbb3f860dcc7d75f94f141",
      ".local-proof/04/checkpoint-final-focused.log": "355a9d0f78be001e3e10ee3447a527b07708493914e8f1dfaae539b8142b10b4",
      ".local-proof/04/checkpoint-matched-final.log": "fd3d3e3922e7a0eabe6381a535ecfd42add5d95d52c3eb9f7eb3a8767cb56b5b",
      ".local-proof/04/checkpoint-lint-final-2.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Combined repository metadata and reused the already validated HEAD state to remove four rev-parse subprocesses per capture pair. Retained the existing deletion-safe staging order after the tracked-first experiment failed."
  },
  {
    "id": "checkpoint",
    "attempt": 2,
    "revision": "3044a5a369 + working tree",
    "digest": "47b9bb43602694d03b738c172d6969714364b8f39d042facbb06f13bc9f81b8a",
    "observed": "The final focused checkpoint and service-boundary tests passed. The opt-in 20,000-file ten-run benchmark preserved tree 5d1785cc940c1660b9d9f0c5c42c4ff1845dad51, reduced Git rev-parse subprocesses from 12 to 8 per pair, and measured 3.076828521s median versus the 3.0819285s baseline. The scoped Go lint run reported zero issues.",
    "evidence": [
      ".local-proof/04/checkpoint-final-focused.log",
      ".local-proof/04/checkpoint-matched-final.log",
      ".local-proof/04/checkpoint-lint-final-2.log"
    ],
    "sha256": {
      ".local-proof/04/checkpoint-final-focused.log": "355a9d0f78be001e3e10ee3447a527b07708493914e8f1dfaae539b8142b10b4",
      ".local-proof/04/checkpoint-matched-final.log": "fd3d3e3922e7a0eabe6381a535ecfd42add5d95d52c3eb9f7eb3a8767cb56b5b",
      ".local-proof/04/checkpoint-lint-final-2.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Final matched verification confirms the capture changes preserve the tree and improve the measured median while reducing subprocess count."
  },
  {
    "id": "checkpoint",
    "attempt": 3,
    "revision": "6b7d24416e517aa8f067a2af304a576becd210ef",
    "digest": "1dae2e664ee60364d5bdc9837ddb90f10aa48b7f80ade7e210b794b85f44b012",
    "observed": "Checkpoint and object format checks passed with the original staging order, preserving tree contents.",
    "evidence": [
      ".local-proof/final/04.log"
    ],
    "sha256": {
      ".local-proof/final/04.log": "99de32f3aa3802cc0ef2489e26d9da74f7b8d25a6ff2d09198390692f0f8722f"
    },
    "verdict": "pass",
    "resolution": "Rechecked after integrating main and addressing PR review findings."
  }
]
```
