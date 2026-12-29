---
id: "02-recovered-execution-workspace"
specification_version: 1
title: "Restore the directory of surviving agents"
status: done
wave: 2
depends_on:
  - "01-resume-recorded-workspace"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SURVIVAL-002
acceptance_criteria:
  - AC-EXECUTORS-SURVIVAL-002.3
system_design:
  - ../../specs/executors/system-design/agent-survival-across-restart-03.md
---

# Task 02: Restore the directory of surviving agents

## Summary

`buildRecoveredInstances` uses `executors_running.worktree_path` as the working
directory. A multi-repository launch stores its first worktree there, not the
task root. A later context reset passes that path to the harness and creates
the new conversation in the wrong directory. Use the recorded directory instead.

## In scope

- Mark on `WorkspaceInfo` that Task 01's resolver selected the path.
- Prefer that path in `hydrateRecoveredTaskEnvironmentID`.

## Out of scope

- The meaning of `executors_running.worktree_path`.
- Reading the directory from the adopted instance, which
  AC-EXECUTORS-SURVIVAL-002.14 excludes for this value.

## Acceptance

- When Task 01's resolver selects a directory, a re-adopted execution uses it as
  its working directory. That is the task root or the first worktree.
- Without a selection, including for non-Worktree executors, recovery keeps its
  current path source.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/native_workspace_recovery_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go","apps/backend/internal/agent/runtime/lifecycle/manager_interaction_test.go","apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go","apps/backend/internal/agent/runtime/lifecycle/recovered_native_workspace_test.go","apps/backend/internal/agent/runtime/lifecycle/types.go","apps/backend/internal/task/models/native_workspace.go","apps/backend/internal/task/service/service_turns.go","apps/backend/internal/task/service/workspace_info_native_workspace_test.go"],"scenarios":[{"id":"readopted-directory","ac":["AC-EXECUTORS-SURVIVAL-002.3"],"owner":"02-recovered-execution-workspace","setup":"surviving instance whose record names the first worktree and whose generation names the task root","action":"recover the execution, then reset its context","expected":"the execution and the reset request both use the recorded task root","check":"go test lifecycle","surfaces":[]},{"id":"readopted-first-worktree","ac":["AC-EXECUTORS-SURVIVAL-002.3"],"owner":"02-recovered-execution-workspace","setup":"surviving instance whose generation names the first worktree of a promoted environment","action":"recover the execution","expected":"the execution uses the first worktree","check":"go test lifecycle","surfaces":[]},{"id":"recovery-fallback","ac":["AC-EXECUTORS-SURVIVAL-002.3"],"owner":"02-recovered-execution-workspace","setup":"records with no generation or an unsupported recorded directory, and a container execution","action":"recover each execution","expected":"each keeps the path source it uses today","check":"go test lifecycle","surfaces":[]}]}
```

## Verification

The most likely mistake is correcting the stored path but not the reset
request, so the scenario checks both. Run from the repository root:

```bash
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/agent/runtime/lifecycle -run 'TestRecoveredExecutionUsesRecordedNativeWorkspace|TestHydrateRecovered|TestStandaloneExecutorRecoverInstances' -count=1)
(cd apps/backend && go test -trimpath -race -tags fts5 ./internal/task/service -run 'WorkspaceInfo' -count=1)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/types.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/recovered_native_workspace_test.go` (new)
- `apps/backend/internal/task/service/service_turns.go`
- `apps/backend/internal/task/service/workspace_info_native_workspace_test.go`

## Dependencies

Task 01 supplies the resolver and the workspace projection.

## Risks

- Remote recovery shares the hydration function. The selection must stay empty
  for non-Worktree environments.

## Parallelism

`sequential`

## Inputs

- Design: Data contracts, workspace path row.
- `manager_recovery_task_environment_test.go`.

## Results

The focused race checks passed after the adopted sibling correction. Earlier verification remains recorded below.

```json
[
  {
    "id": "readopted-directory",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "171f7cb74106982555a8d2f00e9926623beaae49edff0b43bb816dbecf22d3b2",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "171f7cb74106982555a8d2f00e9926623beaae49edff0b43bb816dbecf22d3b2",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "recovery-fallback",
    "attempt": 1,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "171f7cb74106982555a8d2f00e9926623beaae49edff0b43bb816dbecf22d3b2",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification.jsonl": "3f65e585595f55972ef5d8999229e4b36843df184908b382c963fa504627fce3"
    },
    "verdict": "pass"
  },
  {
    "id": "readopted-directory",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "929385db92b39ee74282f5141dc5f7a1ccc10edc06c7e2d19b3b4d427b0e83e7",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "929385db92b39ee74282f5141dc5f7a1ccc10edc06c7e2d19b3b4d427b0e83e7",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "recovery-fallback",
    "attempt": 2,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "929385db92b39ee74282f5141dc5f7a1ccc10edc06c7e2d19b3b4d427b0e83e7",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/review-final.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/review-final.jsonl": "a21514422a34bdf6b98bbb2e22494819a300f426b6ed5277fbea9da712480a54"
    },
    "verdict": "pass",
    "resolution": "Repeated the scenario after the review corrections and recorded the passing result for the updated package."
  },
  {
    "id": "readopted-directory",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "4b96bb33574bd12edefb242c0687f96e3b5c791a040ee6697ffb7feb3a402a60",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "4b96bb33574bd12edefb242c0687f96e3b5c791a040ee6697ffb7feb3a402a60",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "recovery-fallback",
    "attempt": 3,
    "revision": "2da00cb156c77ab5abffc22e331c8e9a2ebe61d9",
    "digest": "4b96bb33574bd12edefb242c0687f96e3b5c791a040ee6697ffb7feb3a402a60",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/adopted-sibling-verification.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/adopted-sibling-verification.jsonl": "dba8d7a4935c976222e88916f2f0aac7b4cfebb1611bcedb6c84d58e2ee1d58f"
    },
    "verdict": "pass",
    "resolution": "Reran the scenario after the adopted sibling correction."
  },
  {
    "id": "readopted-directory",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "recovery-fallback",
    "attempt": 4,
    "revision": "00a95579824358e593d585da2c08590c939f5931",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/verification-pr.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-pr.jsonl": "9ae65bf6fa70ebf58f473095efe01702f1f2ab92034b72aafec0d894d24743b9"
    },
    "verdict": "pass",
    "resolution": "Re-run after splitting the resolver for lint limits and rebasing onto main."
  },
  {
    "id": "readopted-directory",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "recovery-fallback",
    "attempt": 5,
    "revision": "4f9c9bf3f1b4f447c7eaf14ee20acdc85815177e",
    "digest": "32a84908e2c057f12fc65a34f5ef719c664f7ee4d9fcba9b38b2d236d213eed4",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "readopted-directory",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "8dbca8e17f144152c306f7455bba8c538cf0afd7566a83fa292ff96118f7e27c",
    "observed": "The reconstructed execution and the ACP context reset request used the recorded task root.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "readopted-first-worktree",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "8dbca8e17f144152c306f7455bba8c538cf0afd7566a83fa292ff96118f7e27c",
    "observed": "Recovery used the recorded first worktree.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  },
  {
    "id": "recovery-fallback",
    "attempt": 6,
    "revision": "5bb6b76413e596cc31e27fed154b27d7e74e2d86",
    "digest": "8dbca8e17f144152c306f7455bba8c538cf0afd7566a83fa292ff96118f7e27c",
    "observed": "Recovery preserved the prior path source when no workspace was selected.",
    "evidence": [
      ".kandev/native-workspace/verification-fixup.jsonl"
    ],
    "sha256": {
      ".kandev/native-workspace/verification-fixup.jsonl": "ea83174f73a5eb9e3e1ad16d670025f1592e1cf58dfda32e2b2d200384d61dfb"
    },
    "verdict": "pass",
    "resolution": "Re-run after keeping the recorded workspace through worktree recovery."
  }
]
```
