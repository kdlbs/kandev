---
id: "01-remove-untracked-container"
specification_version: 1
title: "Remove untracked Local Docker containers on task removal"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-003
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-003.1
  - AC-EXECUTORS-LOCAL-DOCKER-003.2
  - AC-EXECUTORS-LOCAL-DOCKER-003.3
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
---

# Task 01: Remove untracked Local Docker containers on task removal

## Summary

Let task delete and archive remove a Local Docker container whose execution
was lost in an unclean backend exit. Keep the container when another task
still uses its environment.

## In scope

- Write the failing Go regression first, then add
  `stopPersistedDockerExecution` and call it from `StopAgentWithReason`.
- Check for borrowers before any provider call, as the system design states.
- Add both crash journeys to the Docker runtime-boundary spec.

## Out of scope

Session-only deletion, plain stops, Remote Docker, startup recovery and the
stop path for tracked executions.

## Acceptance

- Task delete and archive remove the exclusively used container. A provider
  error is returned and stays retryable.
- A borrowed or undetermined environment and every other stop reason return
  `ErrExecutionAbsenceUnconfirmed` with zero provider calls.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/manager_docker_restart_cleanup.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_docker_restart_cleanup_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/web/e2e/tests/docker/runtime-boundary.spec.ts"
  ],
  "scenarios": [
    {
      "id": "persisted-row-stop",
      "ac": [
        "AC-EXECUTORS-LOCAL-DOCKER-003.1",
        "AC-EXECUTORS-LOCAL-DOCKER-003.2",
        "AC-EXECUTORS-LOCAL-DOCKER-003.3"
      ],
      "owner": "01-remove-untracked-container",
      "setup": "One active persisted Docker row and no tracked execution",
      "action": "Stop with removing and preserving reasons, with and without a borrower",
      "expected": "Only an exclusive task removal reaches the provider; all other cases stay unconfirmed",
      "check": "TestStopAgentWithReasonForPersistedDockerRow",
      "surfaces": []
    },
    {
      "id": "crash-delete",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-003.1"],
      "owner": "01-remove-untracked-container",
      "setup": "Finished turn in a real container, then SIGKILL and backend restart",
      "action": "Delete the task without opening it",
      "expected": "The Docker daemon no longer lists the container",
      "check": "Playwright containers project, runtime-boundary.spec.ts",
      "surfaces": []
    },
    {
      "id": "crash-delete-shared",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-003.2"],
      "owner": "01-remove-untracked-container",
      "setup": "Parent and inherit_parent subtask confirmed on one container, then SIGKILL and restart",
      "action": "Delete the subtask and wait for a cleanup attempt",
      "expected": "The parent's container runs and its sentinel file is unchanged",
      "check": "Playwright containers project, runtime-boundary.spec.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

The most consequential failure is removing a container that another task uses.
`crash-delete-shared` must first prove that both tasks report the same
container ID. Before asserting survival it must observe the subtask's failed
cleanup attempt in the backend log, so that a slow job cannot pass the test.

Run from the repository root on a host with Docker.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestStopAgentWithReason' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/docker/runtime-boundary.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

CI owns Go lint, the full lifecycle package and the other container specs.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_docker_restart_cleanup.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/manager_docker_restart_cleanup_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/web/e2e/tests/docker/runtime-boundary.spec.ts`

## Dependencies

None.

## Risks

`StopAgentWithReason` is shared by every runtime. The new call must fall
through for rows of any other runtime.

## Parallelism

`sequential`

## Inputs

- [Requirement 003](../../specs/executors/requirements/local-docker-lifecycle.md)
  and the [untracked execution design](../../specs/executors/system-design/local-docker-lifecycle.md).
- The patch in [issue #6292](https://github.com/kdlbs/kandev/issues/6292), with
  the borrower correction from the [plan](plan.md#technical-approach).
- `manager_standalone_restart_cleanup.go`, `restartSSHInventoryStore` in
  `manager_ssh_restart_cleanup_test.go`, and the `workspace_mode` option in
  `apps/web/e2e/helpers/api-client.ts`.

## Results

The regression failed on unchanged code and passes with the fix. The container
specs ran on a separate Linux host with Docker.

The full lifecycle package has 41 failing setup-script and SSH reclaim git
cases on that host; clean `main` fails the same way. Three cases in
`apps/web/lib/http-git-server.test.ts` failed there and pass on the
development host. No web source changed. Web typecheck and lint, Go build,
vet and changed-file lint, and the specification checks pass.

```json
[
 {
  "id": "persisted-row-stop",
  "attempt": 1,
  "revision": "2d278ae43b33 plus uncommitted change",
  "digest": "3ab95333cf11e0d9380c1601806aa60be8352e81a20f9305d7c284f152c9b441",
  "observed": "All table cases pass; the removal cases failed before the fix",
  "evidence": [
   "/root/.cache/kdev-control/runs/6292/go-test.txt"
  ],
  "sha256": {
   "/root/.cache/kdev-control/runs/6292/go-test.txt": "accdeb16e048ca380c90094452ce5079bed86f12fe74565f949300e452133598"
  },
  "verdict": "pass"
 },
 {
  "id": "crash-delete",
  "attempt": 1,
  "revision": "2d278ae43b33 plus uncommitted change",
  "digest": "3ab95333cf11e0d9380c1601806aa60be8352e81a20f9305d7c284f152c9b441",
  "observed": "Container removed after SIGKILL, restart and delete; the same test on main left it running",
  "evidence": [
   "/root/.cache/kdev-control/runs/6292/e2e-green.txt",
   "/root/.cache/kdev-control/runs/6292/e2e-red.txt"
  ],
  "sha256": {
   "/root/.cache/kdev-control/runs/6292/e2e-green.txt": "d8a07fbb96a44a9493a4b066e972a33ef1ab79d186952f6b6b521259037fc6e5",
   "/root/.cache/kdev-control/runs/6292/e2e-red.txt": "ebe0ba14e2c936056fabd7ed0b35169d74f6b414537cad3aecfb731457d062a1"
  },
  "verdict": "pass"
 },
 {
  "id": "crash-delete-shared",
  "attempt": 1,
  "revision": "2d278ae43b33 plus uncommitted change",
  "digest": "3ab95333cf11e0d9380c1601806aa60be8352e81a20f9305d7c284f152c9b441",
  "observed": "Parent container and sentinel file survived deleting the subtask after a crash",
  "evidence": [
   "/root/.cache/kdev-control/runs/6292/e2e-green.txt"
  ],
  "sha256": {
   "/root/.cache/kdev-control/runs/6292/e2e-green.txt": "d8a07fbb96a44a9493a4b066e972a33ef1ab79d186952f6b6b521259037fc6e5"
  },
  "verdict": "pass"
 }
]
```
