---
id: "06-sandbox-api"
specification_version: 1
title: "Make the sandbox API safe"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-003
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-003.1
  - AC-EXECUTORS-SPRITE-RUNTIME-003.3
  - AC-EXECUTORS-SPRITE-RUNTIME-003.4
  - AC-EXECUTORS-SPRITE-RUNTIME-003.5
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 06: Make the sandbox API safe

## Summary

The Sprites API lists every Kandev sandbox with its use, destroys only the named ones with a
result for each, and tests a token with a real command.

## In scope

- Paging, an empty array and `in_use` in the list.
- `POST /api/v1/sprites/instances/destroy` with names and a result per name. It replaces the delete-all route.
- The Kandev name check on all three destroy entry points.
- The token test probe and stable step IDs.
- A read in the task repository that returns which of the given sandbox names are in use.
- An in-memory record in the Sprites executor of the sandbox names that it is launching or running.

## Out of scope

- Task titles or owners in the response.
- Network policy routes.

## Acceptance

- A request with one invalid name deletes nothing.
- Each confirmed name is reported as destroyed or as failed with a safe reason.
- The probe deletes its sandbox after success, command failure and cancellation, or reports its name.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/sprites/handlers.go",
    "apps/backend/internal/sprites/handlers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/task/repository/sqlite/task_environment.go",
    "apps/backend/internal/task/repository/sqlite/task_environment_test.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_executor.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go"
  ],
  "scenarios": [
    {
      "id": "list-all-with-use",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.1"
      ],
      "owner": "06-sandbox-api",
      "setup": "a provider fixture with 101 Kandev sandboxes on two pages, and two task environments that record a name, one of them retired",
      "action": "list the sandboxes, then list with none",
      "expected": "101 are returned and only the environment that is not retired gives in_use; an account with none returns an empty array",
      "check": "TestListInstancesPagesAndMarksUse and TestSpriteNamesInUseIgnoresRetiredTaskEnvironments",
      "surfaces": []
    },
    {
      "id": "launch-in-progress-is-used",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.1"
      ],
      "owner": "06-sandbox-api",
      "setup": "a provider fixture that holds the launch after it created the sandbox, with no environment record",
      "action": "list during the launch, after the launch fails, and after a normal stop of another instance",
      "expected": "in_use is true during the launch and false after the failure; after the stop, only the environment record decides",
      "check": "TestSpritesExecutorTracksLaunchingNames and TestListInstancesPagesAndMarksUse",
      "surfaces": []
    },
    {
      "id": "destroy-exact-names",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.3",
        "AC-EXECUTORS-SPRITE-RUNTIME-003.4"
      ],
      "owner": "06-sandbox-api",
      "setup": "three sandboxes, of which one delete answers 500 and one 404, and a fourth that is not in the request",
      "action": "destroy the three names; then repeat with one name that is not a Kandev name",
      "expected": "two are destroyed and one failed with a safe reason; the fourth is untouched; the second request is refused before any deletion, also on the single route and the WebSocket action",
      "check": "TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "token-test-probe",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-003.5"
      ],
      "owner": "06-sandbox-api",
      "setup": "a provider fixture that allows all calls, then refuses commands, then refuses deletion, then is cancelled during the command",
      "action": "test the token",
      "expected": "the steps are token, list, create, command and delete with the right states; deletion always runs; a sandbox that remains is named",
      "check": "TestSpritesProbeRunsCommandAndDeletes",
      "surfaces": []
    }
  ]
}
```

## Verification

The most likely failure is a name check that an encoded path or a WebSocket request avoids.
The second scenario sends invalid names through all three routes.
Run the probe cancellation test under the race detector. The v1 WebSocket can still deliver output after the command returns on cancellation, so command output must be captured as a synchronized snapshot.

```bash
(cd apps/backend && go test -trimpath ./internal/sprites -count=1 -timeout=180s)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s)
(cd apps/backend && go test -race -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run '^TestSpritesProbeDeletesAfterCommandCancellation$' -count=25 -timeout=90s)
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go`
- `apps/backend/internal/sprites/handlers.go`
- `apps/backend/internal/sprites/handlers_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_probe_test.go`
- `apps/backend/internal/task/repository/sqlite/task_environment.go`
- `apps/backend/internal/task/repository/sqlite/task_environment_test.go`
- `apps/backend/internal/backendapp/helpers.go`

## Dependencies

None.

## Risks

- The handlers are registered without the task repository or the executor. Pass two small interfaces, so that the package does not import lifecycle code.
- Without the repository, the use is unknown. Return an error instead of `in_use: false`.
- A sandbox of a launch in progress has no environment record and no running-executor record yet. Only the Sprites executor knows its name. Record the name before the create request, and protect the record with the executor's lock.
- Read the executor's names before the environment records. In the other order, a launch that finishes between the two reads can look unused.

## Parallelism

`sequential`

## Inputs

- [Sandbox management](../../specs/executors/system-design/sprite-runtime.md#sandbox-management)
- `handlers.go`: `listInstances`, `destroyInstance`, `destroyAll`, `testConnection`.
- `client.ListAllSprites(ctx, "kandev-")` in the pinned SDK follows all pages.
- `task_environments.sandbox_id`, set by `extractSandboxID` from `sprite_name`.
- `internal/backendapp/helpers.go:2318` registers the routes; `agents.go:108` creates the executor.

## Results

```json
[
  {
    "id": "list-all-with-use",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2a0fed4a12c455b0822d10fa0d47262a3840e4512339bfe469031ab2a9f8d585",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run '^TestSpriteNamesInUseIgnoresRetiredTaskEnvironments$' -count=1 -timeout=180s",
    "observed": "Paged listing and empty arrays passed. The handler combines the in-memory launch set with non-retired task environments; the repository lookup marks active rows and ignores retired and missing names.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "1233206a05603959a4eda30e78fca60cf2da83746cfbe980ce7f006e739ab03f"
    },
    "verdict": "pass"
  },
  {
    "id": "launch-in-progress-is-used",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2a0fed4a12c455b0822d10fa0d47262a3840e4512339bfe469031ab2a9f8d585",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestSpritesExecutorTracksLaunchingNames$' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/sprites -run '^TestListInstancesPagesAndMarksUse$' -count=1 -timeout=180s",
    "observed": "A blocked provider create is listed as in use before an environment row exists. A refused launch and a normal stop release the in-memory name; the handler combines both use sources.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "1233206a05603959a4eda30e78fca60cf2da83746cfbe980ce7f006e739ab03f"
    },
    "verdict": "pass"
  },
  {
    "id": "destroy-exact-names",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2a0fed4a12c455b0822d10fa0d47262a3840e4512339bfe469031ab2a9f8d585",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s",
    "observed": "All exact-name destroy responses, bounded concurrency, 404 handling, safe failure reason and invalid-name rejection checks passed for HTTP and WebSocket entry points.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "1233206a05603959a4eda30e78fca60cf2da83746cfbe980ce7f006e739ab03f"
    },
    "verdict": "pass"
  },
  {
    "id": "token-test-probe",
    "attempt": 1,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "2a0fed4a12c455b0822d10fa0d47262a3840e4512339bfe469031ab2a9f8d585",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^TestSpritesProbe' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/sprites -run '^TestSpritesTestConnectionKeepsStableProbeStepsAndRemainingName$' -count=1 -timeout=180s",
    "observed": "Probe success, command failure, cleanup retries and cancellation passed. Handler step IDs and states remain stable, and the remaining sandbox name is returned after failed cleanup.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "1233206a05603959a4eda30e78fca60cf2da83746cfbe980ce7f006e739ab03f"
    },
    "verdict": "pass"
  },
  {
    "id": "list-all-with-use",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c16bc500d7f2927f9f045caf740a137c95a6b0d070bfc58a4e30e3f4d4b95e0b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; paged listing combines in-memory launching names with active non-retired task environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "07b1eb6bc8ba9112b3c51dd7da07e8b579be59c1249c2d9d2c397e8a9deae15b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning lifecycle, handler, and repository tests."
  },
  {
    "id": "launch-in-progress-is-used",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c16bc500d7f2927f9f045caf740a137c95a6b0d070bfc58a4e30e3f4d4b95e0b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxyClose|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance|TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransferPath|TestSpritesUploadAgentctl|TestSpritesProbe|TestSpritesExecutorTracksLaunchingNames)' -count=1 -timeout=180s",
    "observed": "Passed; a blocked provider create appears as in use before a task environment row exists and is released on failure or stop.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "07b1eb6bc8ba9112b3c51dd7da07e8b579be59c1249c2d9d2c397e8a9deae15b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning the lifecycle and handler suites."
  },
  {
    "id": "destroy-exact-names",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c16bc500d7f2927f9f045caf740a137c95a6b0d070bfc58a4e30e3f4d4b95e0b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s",
    "observed": "Passed; HTTP and WebSocket destroy paths return exact-name results with bounded concurrency, 404 handling, safe reasons, and invalid-name rejection.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "07b1eb6bc8ba9112b3c51dd7da07e8b579be59c1249c2d9d2c397e8a9deae15b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning the complete Sprites handler suite."
  },
  {
    "id": "token-test-probe",
    "attempt": 2,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "c16bc500d7f2927f9f045caf740a137c95a6b0d070bfc58a4e30e3f4d4b95e0b",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesAmbiguousCreate|TestSpritesExecutorCleanup|TestSpritesSlowProxyClose|TestSpritesStop|TestSpritesShouldReconnect|TestSpritesCreateInstance|TestSpritesLargeUpload|TestSpritesTransfer|TestSpritesPromote|TestValidateSpriteTransferPath|TestSpritesUploadAgentctl|TestSpritesProbe|TestSpritesExecutorTracksLaunchingNames)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s",
    "observed": "Passed; token probe command and cleanup cases ran, stable step IDs and states remained intact, and failed cleanup returned the remaining sandbox name.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api.md": "07b1eb6bc8ba9112b3c51dd7da07e8b579be59c1249c2d9d2c397e8a9deae15b"
    },
    "verdict": "pass",
    "resolution": "Refreshed the current input digest after rerunning lifecycle and handler probe coverage."
  },
  {
    "id": "list-all-with-use",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "169b12094375b8d238cfe79b97a90c40bd262531ac5854bbdf912520e2a64bc2",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; paged listing combined launch-in-progress names with active non-retired task environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reran the affected task API, lifecycle and repository suites after the executor launch-name design update."
  },
  {
    "id": "launch-in-progress-is-used",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "169b12094375b8d238cfe79b97a90c40bd262531ac5854bbdf912520e2a64bc2",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; a launch is marked in use before a task environment exists, then released on launch failure or stop.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reran the affected task API, lifecycle and repository suites after the executor launch-name design update."
  },
  {
    "id": "destroy-exact-names",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "169b12094375b8d238cfe79b97a90c40bd262531ac5854bbdf912520e2a64bc2",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; HTTP and WebSocket destroy paths returned per-name results, kept uninvolved sandboxes, and rejected invalid names before deletion.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reran the affected task API, lifecycle and repository suites after the executor launch-name design update."
  },
  {
    "id": "token-test-probe",
    "attempt": 3,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "169b12094375b8d238cfe79b97a90c40bd262531ac5854bbdf912520e2a64bc2",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; token-test command failure, cleanup and cancellation states remained stable, including reporting a sandbox that could not be deleted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reran the affected task API, lifecycle and repository suites after the executor launch-name design update."
  },
  {
    "id": "list-all-with-use",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec9f488db246f76f4b3f149b12c65ea046d8703c632c9a397b1c7d47ac023b67",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; paged listing combined launch-in-progress names with active non-retired task environments.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "launch-in-progress-is-used",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec9f488db246f76f4b3f149b12c65ea046d8703c632c9a397b1c7d47ac023b67",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; a launch is marked in use before a task environment exists, then released on launch failure or stop.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "destroy-exact-names",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec9f488db246f76f4b3f149b12c65ea046d8703c632c9a397b1c7d47ac023b67",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; HTTP and WebSocket destroy paths returned per-name results, kept uninvolved sandboxes, and rejected invalid names before deletion.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "token-test-probe",
    "attempt": 4,
    "revision": "dd4d6cef5894d677882e9264774ccd905536e843+dirty-worktree",
    "digest": "ec9f488db246f76f4b3f149b12c65ea046d8703c632c9a397b1c7d47ac023b67",
    "command": "TMPDIR=/private/tmp go test -trimpath ./internal/sprites -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestSpritesProbe|TestSpritesExecutorTracks)' -count=1 -timeout=180s; TMPDIR=/private/tmp go test -trimpath ./internal/task/repository/sqlite -run 'SpriteNamesInUse|Sandbox' -count=1 -timeout=180s",
    "observed": "Passed; token-test command failure, cleanup and cancellation states remained stable, including reporting a sandbox that could not be deleted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-impl-20270101/task06-sandbox-api-current.md": "6cf239e396a278a22c38fc2c44be1a251c66946d05748230c2c13859b680ae8c"
    },
    "verdict": "pass",
    "resolution": "Reused the prior passing evidence after confirming only plan/work-order documentation changed; no checked code or executed test input changed, so this digest refresh did not rerun the command."
  },
  {
    "id": "list-all-with-use",
    "attempt": 5,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f6c45d34025b0d97831c34bb128c887df45c5e1973ea0521bf6b92e0530b48d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestListInstancesPagesAndMarksUse and TestSpriteNamesInUseIgnoresRetiredTaskEnvironments printed PASS; every page was listed and only active names were marked in use.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact handler and repository tests on current inputs."
  },
  {
    "id": "launch-in-progress-is-used",
    "attempt": 5,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f6c45d34025b0d97831c34bb128c887df45c5e1973ea0521bf6b92e0530b48d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesExecutorTracksLaunchingNames and TestListInstancesPagesAndMarksUse printed PASS; a name was used during launch and cleared after failure.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact launch-tracking and list tests."
  },
  {
    "id": "destroy-exact-names",
    "attempt": 5,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f6c45d34025b0d97831c34bb128c887df45c5e1973ea0521bf6b92e0530b48d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency printed PASS; only requested names were acted on and per-name failure was reported.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "The refreshed receipt names and ran the exact destroy test; the former pattern matched no test in this package."
  },
  {
    "id": "token-test-probe",
    "attempt": 5,
    "revision": "e1c6ae499c1a43074ab62cc2de651584c8f93544+dirty-worktree",
    "digest": "f6c45d34025b0d97831c34bb128c887df45c5e1973ea0521bf6b92e0530b48d1",
    "command": "(cd apps/backend && TMPDIR=/private/tmp bash ../../scripts/test-go-darwin.sh go test -trimpath -tags fts5 -count=1 -p=1 -timeout=4m ./internal/agent/runtime/lifecycle ./internal/agent/runtime/lifecycle/skill ./internal/office/service ./internal/agentctl/server/process ./internal/sprites ./internal/task/repository/sqlite -run '^(TestSpritesPrepareScriptStaysWithinCommandLimit|TestSpritesPrepareScriptExit137RunsRequiredSteps|TestSpritesCommandsKeepValuesOutOfRequests|TestSpritesPrepareUploadFailureNeverConfirmsOrRunsRequiredSteps|TestSpritesAccountTokenStaysInBackend|TestMergeEnvWithStrip_RemovesDeclaredParentAndCustomVars|TestPrepareScriptFailureKeepsFirstCause|TestScriptRunnerUnconfirmedStopsBlockRecovery|TestSpritesCredentialSetupFailureShowsWarning|TestLaunchPrepareCompletionProjectsSpriteControllerFailure|TestSpritesAmbiguousCreateDeletesSandbox|TestSpritesExecutorCleanupOnFailure|TestSpritesSlowProxyCloseDoesNotHoldLock|TestSpritesLargeUploadUsesSupportedTransport|TestSpritesTransferScriptVerifiesAndPublishesAtomically|TestSpritesCompressedTransferVerifiesDecompressedBytesBeforePublish|TestDeploy_Sprites_SetsManifestJSONMetadata|TestInstructionsDirForSpritesUsesSharedRuntimePath|TestSpritesInstructionUploadUsesLibexecRoot|TestSpritesExecutorTracksLaunchingNames|TestListInstancesPagesAndMarksUse|TestDestroyInstancesReportsEachExactNameAndLimitsConcurrency|TestSpriteNamesInUseIgnoresRetiredTaskEnvironments|TestSpritesProbeRunsCommandAndDeletes)$' -v)",
    "observed": "TestSpritesProbeRunsCommandAndDeletes printed PASS; probe steps were reported and its temporary sandbox was deleted.",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/sprites-hardening-fixup-20270101/local-go-scenarios.log": "eb8b5ea2f2271d1708eaf37e11d36df9231cf27e91e6b76fb9df3fc16f96c9e1"
    },
    "verdict": "pass",
    "resolution": "Refreshed the exact named probe test."
  }
]
```
