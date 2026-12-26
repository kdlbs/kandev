---
id: "02-sprites-destroy"
specification_version: 1
title: "Bind Sprites destroy credentials to the resource"
status: done
wave: 2
depends_on:
  - "01-files-panel"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.6
  - AC-EXECUTORS-SPRITE-RUNTIME-001.7
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 02: Bind Sprites destroy credentials to the resource

## Summary

Keep the sandbox's token secret reference with the task environment so it
survives deletion of a non-resumable session's running row. Use resource-bound
metadata before the current profile fallback. Keep failed destroy attempts
retryable, isolate profiles with empty execution IDs, and accept a specific
provider not-found response as absence only when destroy used resource-bound
metadata.

## In scope

- `SpritesExecutor.StopInstance` direct destroy token selection and cache
  lifecycle.
- Persisting the sandbox's launch-time token secret reference on the task
  environment, without persisting a literal token or exposing the reference
  through the task environment API.
- `sandboxDestroyTarget` metadata precedence for task reset and task deletion.
- Narrow not-found matching for Sprites destroy.
- Task-environment schema, repository mapping and migration for
  `sprites_token_secret_id`, including table-rebuild preservation.
- Unit and service tests against a fake Sprites HTTP server.
- Public reset documentation that names launch metadata as the first token
  source and the profile as fallback.

## Out of scope

- Live Sprites provider tests or changes to launch credential selection.
- Cleanup behavior for other executor types.

## Acceptance

- Resource token metadata wins over a changed profile token. A failed 401
  evicts the stale cache, supplied resource metadata wins over any cached token,
  and a retry resolves the corrected referenced secret.
- The task environment retains the launch-time secret reference when the
  session's running row is removed. A resource with no secret reference does
  not persist its literal token, and the task environment API does not expose
  the secret reference.
- Destroy with an empty execution ID does not cache or share credentials across
  profiles. Task reset passes resource metadata ahead of profile fallback.
- Only a typed 404 or exact `sprite not found` from a resource-bound token
  counts as already destroyed. A 404 from current-profile fallback is
  ambiguous, returns a cleanup error and retains the environment row.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_reuse.go",
    "apps/backend/internal/orchestrator/executor/executor_environment_test.go",
    "apps/backend/internal/orchestrator/executor/executor_execute.go",
    "apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json",
    "apps/backend/internal/sprites/errors.go",
    "apps/backend/internal/sprites/errors_test.go",
    "apps/backend/internal/task/models/models.go",
    "apps/backend/internal/task/models/models_test.go",
    "apps/backend/internal/task/models/task_environment_model_test.go",
    "apps/backend/internal/task/repository/sqlite/base_migrations.go",
    "apps/backend/internal/task/repository/sqlite/base_schema.go",
    "apps/backend/internal/task/repository/sqlite/environment_dedup_preservation.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/task_environment.go",
    "apps/backend/internal/task/repository/sqlite/task_environment_inherited_transition.go",
    "apps/backend/internal/task/repository/sqlite/task_environment_test.go",
    "apps/backend/internal/task/repository/sqlite/worktree_ownership_migration.go",
    "apps/backend/internal/task/repository/sqlite/worktree_ownership_migration_test.go",
    "apps/backend/internal/task/repository/sqlite/worktree_ownership_normalize.go",
    "apps/backend/internal/task/repository/sqlite/worktree_ownership_targets.go",
    "apps/backend/internal/task/service/service_task_environment_sandbox_test.go",
    "apps/backend/internal/task/service/service_task_environments.go",
    "apps/backend/internal/task/service/service_task_environments_test.go",
    "docs/decisions/2026-12-23-sprites-destroy-token-provenance.md",
    "docs/public/executors.md",
    "docs/specs/executors/requirements/sprite-runtime.md",
    "docs/specs/executors/system-design/sprite-runtime.md"
  ],
  "scenarios": [
    {
      "id": "resource-bound-sprites-destroy",
      "ac": [
        "AC-EXECUTORS-SPRITE-RUNTIME-001.6",
        "AC-EXECUTORS-SPRITE-RUNTIME-001.7"
      ],
      "owner": "02-sprites-destroy",
      "risk": "high",
      "cadence": "early",
      "verification_kind": "simulated",
      "setup": "Use SQLite persistence and fake Sprites endpoints. Verify that the secret-store reference survives removal of the running row and schema replay or table rebuild, and that TaskEnvironment.ToAPI omits it. Separately create a sandbox with a literal launch token, remove its running row, change the profile to another account, and return a typed 404 for the profile-fallback destroy. Also include two profiles with empty execution IDs and a sandbox whose destroy first returns 401.",
      "action": "Read the saved secret reference from the environment after removing the running row. For the literal-token case, attempt destroy using the changed profile and record the 404 outcome. Separately destroy, change a referenced secret, retry, and destroy a second profile's sandbox with an empty execution ID.",
      "expected": "The task environment retains the resource-bound secret reference after the running row is removed and through schema replay or table rebuild, and its API omits the reference. The literal-token case has no persisted token; the wrong-account profile-fallback 404 returns a cleanup error and retains the environment row. Each independent resource uses its own credential; a retry resolves corrected secret material; only exact or typed provider 404 with resource-bound metadata clears the row.",
      "check": "Run SQLite persistence, lifecycle, model, task-service, Sprites error-classifier and executor environment-persistence tests. Run lifecycle, task-service, Sprites and SQLite tests with the race detector; model and executor environment persistence tests run without it. The task repository test exercises PostgreSQL when KANDEV_TEST_POSTGRES_DSN is set.",
      "surfaces": []
    }
  ]
}
```

## Verification

- `AC-EXECUTORS-SPRITE-RUNTIME-001.6`, `.7`: fake-server tests cover 401 then corrected-token retry, two profiles with empty execution IDs, persisted environment-secret precedence after the running row disappears, and the required literal-token/profile-fallback typed-404 case that keeps the row. They also cover resource-bound typed 404, exact provider error and unrelated `not found` text.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/task/service -run '^(TestDestroySandboxWithMetadata.*|TestSpritesTaskDeletedStop.*|TestResetTaskEnvironmentPassesSpritesTokenSecretFromProfileAfterRestart|TestResetTaskEnvironmentUsesRunningRowExecutionAndSecretMetadata|TestResetTaskEnvironmentUsesEnvironmentSpritesTokenSecretWithoutRunningRow|TestResetTaskEnvironmentKeepsRowOnProfileFallbackNotFoundWithoutRunningRow|TestResetTaskEnvironmentUsesLiteralProfileToken|TestResetTaskEnvironmentMissingSandboxTokenPreservesRow)$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/task/repository/sqlite -run '^(TestTaskEnvironmentSpritesTokenSecretReferencePersists|TestTaskEnvironmentSpritesTokenSecretReferencePostgres|TestTaskEnvironmentsAgentExecutionIDMigrationPreservesSpritesTokenSecretID)$' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/models -run '^TestTaskEnvironmentToAPIExcludesSpritesTokenSecretID$' -count=1)
(cd apps/backend && go test -trimpath ./internal/orchestrator/executor -run '^(TestPersistTaskEnvironment_SpritesTokenReferenceBecomesEnvironmentHandle|TestPersistTaskEnvironment_DoesNotStoreLiteralSpritesToken)$' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/sprites -run '^TestWrapNotFoundWraps404Errors$' -count=1)
(cd apps/backend && go run ./cmd/sqlguard ./internal)
(cd apps/backend && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
bash scripts/lint-go-changed \
  apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go \
  apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go \
  apps/backend/internal/orchestrator/executor/executor_execute.go \
  apps/backend/internal/task/models/models.go \
  apps/backend/internal/task/models/task_environment_model_test.go \
  apps/backend/internal/task/repository/sqlite/base_schema.go \
  apps/backend/internal/task/repository/sqlite/base_migrations.go \
  apps/backend/internal/task/repository/sqlite/base_migrations_steps_test.go \
  apps/backend/internal/task/repository/sqlite/task_environment.go \
  apps/backend/internal/task/repository/sqlite/task_environment_test.go \
  apps/backend/internal/task/service/service_task_environments.go \
  apps/backend/internal/task/service/service_task_environments_test.go
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go`
- `apps/backend/internal/sprites/errors.go`
- `apps/backend/internal/sprites/errors_test.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_reuse.go`
- `apps/backend/internal/orchestrator/executor/executor_environment_test.go`
- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/task/service/service_task_environments_test.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/task/repository/sqlite/worktree_ownership_migration.go`
- `apps/backend/internal/task/repository/sqlite/worktree_ownership_normalize.go`
- `apps/backend/internal/task/repository/sqlite/worktree_ownership_targets.go`
- `apps/backend/internal/task/repository/sqlite/task_environment_inherited_transition.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/environment_dedup_preservation.go`
- `apps/backend/internal/task/models/models.go`
- `apps/backend/internal/task/models/models_test.go`
- `apps/backend/internal/task/models/task_environment_model_test.go`
- `apps/backend/internal/task/repository/sqlite/base_schema.go`
- `apps/backend/internal/task/repository/sqlite/base_migrations.go`
- `apps/backend/internal/task/repository/sqlite/task_environment.go`
- `apps/backend/internal/task/repository/sqlite/task_environment_test.go`
- `apps/backend/internal/persistence/storeconformance/testdata/upgrades/v0.93.0/manifest.json`
- `docs/public/executors.md`
- `docs/public/operations.md`

## Dependencies

Task 01.

## Risks

- These tests prove request credential selection, wrong-account 404 row retention and response handling against a fake server only. They do not prove account, billing or resource semantics on live Sprites.

## Parallelism

`sequential`

## Inputs

- `docs/specs/executors/requirements/sprite-runtime.md`, `AC-EXECUTORS-SPRITE-RUNTIME-001.6` and `.7`.
- `docs/specs/executors/system-design/sprite-runtime.md`, Sprite destruction.
- `docs/decisions/2026-12-23-sprites-destroy-token-provenance.md`.
- Existing Sprite destroy lifecycle and task-environment reset tests.

## Results

- Resource-bound secret persistence and destroy behavior passed the focused
  fake-server, SQLite, model, executor, Sprites classifier and store-conformance
  checks under the race detector where specified. Coverage includes a changed
  secret after a 401, independent empty execution IDs, task-environment token
  precedence after the running row disappears, and the wrong-account profile
  fallback 404 retaining the environment row.
- `go run ./cmd/sqlguard ./internal` passed. No live Sprites provider or
  PostgreSQL instance was used; the destroy outcomes are proven against the
  fake HTTP server and persistence checks are local SQLite.
- The changed-package Go lint command timed out at five minutes after reporting
  unrelated diagnostics elsewhere in the broad changed package set. It did not
  report a finding in the Sprites destroy token files; this is recorded as an
  incomplete lint check, not a clean lint result.

```json
[
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "512438d55e0c687e20d67cce90833179455931a287ac442c97fccd369c1a2c70",
    "observed": "The focused lifecycle, service, SQLite, model, executor, Sprites classifier, SQL guard and store-conformance checks passed. Fake-server cases prove corrected-secret retry after 401, independent credentials for empty execution IDs, resource token precedence and retaining the environment row when a profile-fallback 404 is ambiguous. The five-minute changed-package lint command timed out with diagnostics elsewhere in the broad changed package set; no Sprites destroy token file was named.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-lifecycle-service-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sqlite-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-model-executor.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sprites-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sqlguard.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-storeconformance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-go-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-go-lint.log": "6b9bcc1658a12073f0571ba9af80b286d230ff3c315095090bda2cc95f2f5ddc",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-lifecycle-service-race.log": "2f7d8e7d8d3c4218aa716018debbb131e278c0286291f45d0eff7b2d15049cd4",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-model-executor.log": "2d83e5b83b9ebea0334443192f02a805084ef6a9dbaf03381d2495718b9e2d35",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sprites-race.log": "a93da0ce86244912f69f5a91f8cde639ec037eacb2339d72279a8b648c82d16b",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sqlguard.log": "ffe7372261aec9512c0d3bed24478865f498060295ea50abf38015fa80f79405",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-sqlite-race.log": "d4e9231bd8bfbf5b719a8f30168ce3d15e297872f09b74d29ce6a340f58fa826",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/f2-storeconformance-race.log": "3f970ac8bb0fa022c52b06eb8cbea9776e1f8113132bc30143201789420ad67f"
    }
  },
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 2,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "13b35148b882c8969d1a1eb6c83372076243ec397ec8377b91ba79592288cb89",
    "observed": "The fake Sprites provider tests passed for unavailable recorded secrets, same-execution cache fallback, profile fallback 404 retention, corrected-token retry after 401, and independent tokens for empty execution IDs. Task reset keeps the environment row when the only credential is a profile fallback that receives 404.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e"
    },
    "resolution": "Reran the resource and profile credential fallback regressions after adding persistent resource secret references and current-profile fallback metadata."
  },
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 3,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "13c57999cc0e3106aa300f99238330e7e3368f1950ceb00f040c56df4ea3d8c2",
    "observed": "Race tests passed for resource-bound Sprites token selection, corrected-secret retry, per-execution token isolation and safe 404 handling. The provider was a fake server only.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks."
  },
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 4,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "807f79ba6fc9f288411ee74071aedc1cfa73125da3cec65b88a460594df79f68",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/task04-backend-race.log": "147a9b85f7ea520afcaf58d0bc4b4f9e8b51274d3808c77256fc43661962a722"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 5,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "7438700a3083e6d0e572679d717ed237eb4ce7d25449a2b3dae2bb2e28225243",
    "observed": "The fake-server lifecycle and task reset cases, SQLite secret-reference tests, model and executor persistence checks, Sprites error classification, sqlguard, and store conformance all passed. Full changed-file Go lint reported 0 issues after the standard five-minute package-loading timeout was extended to 15 minutes. Provider destroy behavior is tested with a fake server.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint-5m-timeout.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log": "ff167b8b6699f243567f7ed294773f9670e96b1f476200ffb6d1e47e3e313a29",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint-5m-timeout.log": "81ff2de3b9f14a98b26c0230721d14a4c3016dbffaa361f3ef077b13a9aae4b2",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Revalidated the full Sprites credential and persistence scenario against the rebased tree; the complete changed-Go set finished with no lint issues."
  },
  {
    "id": "resource-bound-sprites-destroy",
    "attempt": 6,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "6819413c200e166ef8177e09df6e9a2e3a4744657043644ea7e7328b598999ad",
    "observed": "Fake-provider destroy and task-reset regressions passed, including unavailable/deleted resource-secret fallback, corrected-secret retry, isolated empty-execution token keys, resource-token 404 success, and profile-fallback 404 row retention. Changed-Go lint reported 0 issues.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/sprites-destroy-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log": "ff167b8b6699f243567f7ed294773f9670e96b1f476200ffb6d1e47e3e313a29",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/sprites-destroy-race.log": "02fff924315b3976f264a227581abf509095f5fb5430d34c8cb6227b3a6284a6",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/go-changed-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Rebound the fake-server lifecycle and persistence proof to the finalized package inputs; no live provider was used."
  }
]
```
