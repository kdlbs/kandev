---
id: "07-sprites-token-fallback"
specification_version: 1
title: "Fall back after an unavailable Sprites token secret"
status: done
wave: 7
depends_on:
  - "06-integrated-regression"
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

# Task 07: Fall back after an unavailable Sprites token secret

## Summary

If the resource's recorded secret can no longer be revealed, retry token
selection with a cached token for that non-empty execution ID, then an
explicitly marked current profile token. Preserve the ambiguous 404 behavior
when destroy uses the profile fallback.

## In scope

- Passing resource-bound and profile-fallback credential metadata together.
- Runtime token selection and 404 source classification.
- Fake-provider and task-reset tests for successful and 404 fallback paths.

## Out of scope

- Changing the token identity saved when a Sprite is created.
- Live Sprites provider validation.

## Acceptance

- An unavailable recorded secret falls back to a same-execution cached token, then a profile token.
- Destroy with a profile fallback 404 returns an error and preserves the task environment row.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go","apps/backend/internal/agent/runtime/lifecycle/state_layout.go","apps/backend/internal/task/service/service_task_environments.go","apps/backend/internal/task/service/service_task_environment_sprites_fallback_test.go","docs/decisions/2026-12-23-sprites-destroy-token-provenance.md","docs/public/executors.md","docs/specs/executors/requirements/sprite-runtime.md","docs/specs/executors/system-design/sprite-runtime.md"],"scenarios":[{"id":"sprites-missing-secret-fallback","ac":["AC-EXECUTORS-SPRITE-RUNTIME-001.6","AC-EXECUTORS-SPRITE-RUNTIME-001.7"],"owner":"07-sprites-token-fallback","risk":"high","cadence":"early","setup":"Create a task environment with a deleted resource secret and a rotated profile secret; configure the fake Sprites provider to succeed or return typed 404.","action":"Reset the task environment, including with a same-execution cached token in a direct destroy case.","expected":"Successful fallback deletes the task environment; a profile-fallback 404 returns an error and keeps the row; the cached token wins before profile fallback only for its execution ID.","check":"Run lifecycle fake-server and task service tests under the race detector.","surfaces":[]}]}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle ./internal/task/service -run '^(TestDestroySandboxWithMetadataUsesProfileFallback(Secret)?WhenRecordedSecretIsUnavailable|TestDestroySandboxWithMetadataUsesCachedTokenBeforeProfileFallback|TestDestroySandboxWithMetadataKeepsProfileFallbackNotFoundAsError|TestDestroySandboxWithMetadataRetryUsesCorrectedSecretAfterFailure|TestDestroySandboxWithMetadataEmptyExecutionIDDoesNotShareTokens|TestResetTaskEnvironmentUsesProfileFallbackWhenRecordedSecretIsUnavailable|TestResetTaskEnvironmentKeepsRowOnProfileFallbackNotFoundWithRecordedSecret)$' -count=1)
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_destroy_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/state_layout.go`
- `apps/backend/internal/task/service/service_task_environments.go`
- `apps/backend/internal/task/service/service_task_environment_sprites_fallback_test.go`
- `docs/decisions/2026-12-23-sprites-destroy-token-provenance.md`
- `docs/public/executors.md`
- `docs/specs/executors/requirements/sprite-runtime.md`
- `docs/specs/executors/system-design/sprite-runtime.md`

## Dependencies

Task 06.

## Risks

- Only a same-execution cached token is accepted between recorded metadata and the current profile fallback. Provider tests use a fake HTTP server.

## Parallelism

`sequential`

## Inputs

- `AC-EXECUTORS-SPRITE-RUNTIME-001.6` and `.7`.
- Existing resource-bound token selection and profile-fallback 404 tests.

## Results

Focused fake-provider and task-reset regressions passed. Live Sprites behavior was not tested.

```json
[
  {
    "id": "sprites-missing-secret-fallback",
    "attempt": 1,
    "revision": "9a08c8c6cb0a371fbc999072ef6e9e227af297dc-dirty",
    "digest": "a5267aa468b8b794f0b0461da045247399dfc3c9714a27f0dd02b65a90995735",
    "observed": "Fake-provider lifecycle and task-reset tests passed: an unavailable recorded secret uses a cached token for that execution, then a profile fallback; fallback 404 returns an error and preserves the task environment row.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/round5-backend-race.log": "d87256271e7a9765dddb12d44ba4a412647e687961c71aba012d01b58e13c21e"
    }
  },
  {
    "id": "sprites-missing-secret-fallback",
    "attempt": 2,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "58398002e24991745439786417c636eae885767e1590de213ec21cce0f68e2bd",
    "observed": "Fake-server race tests passed for deleted secret fallback and ambiguous 404 row retention. No live Sprites environment was used.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f"
    },
    "resolution": "Refreshed against the final post-merge review-fix tree and validated with current package and browser checks."
  },
  {
    "id": "sprites-missing-secret-fallback",
    "attempt": 3,
    "revision": "36e6aafec314607f698a66ed86e0ced053790135-dirty",
    "digest": "42ef6c39678680ab079fee6e23323d437d7911d8fc0571c7d99a53ae8684387b",
    "observed": "Fake-server race tests passed for deleted secret fallback and ambiguous 404 row retention. No live Sprites environment was used.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d"
    },
    "resolution": "Refreshed after correcting plan formatting; receipt binds the current Sprites fallback inputs and fake-server checks."
  },
  {
    "id": "sprites-missing-secret-fallback",
    "attempt": 4,
    "revision": "c04518769ecdb00226c3f710435930a68259e453-dirty",
    "digest": "aa69ffddb318f4209b245c252de4a5a79f73154f5b916f83f88d8f88800c5768",
    "observed": "Prior scenario-specific checks and captures remain valid for this behavior. The final environment-setup race suite and changed Go lint passed; current setup UI tests, fast type-check, lint and Prettier passed where relevant.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/verification-summary.md": "d271ee7203c8dc288424cbe1c40d0d7619c4e087240bbce015cbbd5e8e0a034f",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/runtime-facade-follow-up.md": "ba34a0622806a34e058889c31f7119dc4bb0169354a1f2c2c324b431d3a00b54",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/focused-backend-race.log": "2c4c19d8309235867f53a71df6771457fa260b854a7d116489de9441b79f0074",
      "/root/.cache/kdev-control/runs/remote-environment-setup-postmerge-72af4671/resource-provenance-race.log": "9cae3f45801522da3b30c8b7478719be170ed3a2d7e17b8454b9b8f400bab48d"
    },
    "resolution": "Refreshed against the current package inputs. Preserved prior focused evidence and captures; added current regression checks for any affected setup worker or UI behavior."
  },
  {
    "id": "sprites-missing-secret-fallback",
    "attempt": 5,
    "revision": "58a45fe3249d6a3df7b7c9753f8a83db4fd8705d",
    "digest": "06ed961b299c55e836ab937e4505b2c0a113132c64133a6b9369b69f86e3fd8c",
    "observed": "Lifecycle and task-service race tests passed for a deleted recorded secret, same-execution cache precedence, profile fallback, a resource-token 404, and a fallback 404 that preserves the environment row. Provider requests used a fake HTTP server.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task07-backend-race.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/sprites-destroy-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task07-backend-race.log": "e651d5e7a9fe255712ae99700cf07889002059e843d7db8954831cd065189383",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/task02-backend.log": "ff167b8b6699f243567f7ed294773f9670e96b1f476200ffb6d1e47e3e313a29",
      "/root/.cache/kdev-control/runs/remote-environment-setup-review-fixes-72af4671/final-plan-refresh/sprites-destroy-race.log": "02fff924315b3976f264a227581abf509095f5fb5430d34c8cb6227b3a6284a6"
    },
    "resolution": "Rebound the resource-token and fallback-error cases to the finalized package inputs; live Sprites behavior remains untested."
  }
]
```
