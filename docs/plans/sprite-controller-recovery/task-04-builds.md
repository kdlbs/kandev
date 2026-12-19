---
id: "04-builds"
specification_version: 1
title: "Constrain Go builds"
status: done
wave: 4
depends_on: ["03-fixtures"]
finishes_after: ["01-controller"]
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-002
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-002.1
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 04: Constrain Go builds

## Summary

Document and verify an opt-in Kandev Go profile using existing environment entries. Fix propagation only where readback proves a gap.

## In scope

Set GOMEMLIMIT=4GiB, GOMAXPROCS=2 and GOGC=50 before setup and in the agent launch request. Inspect only these keys in actual subprocesses. Include controller replacement and explicit overrides. Use a disposable checkout and the same compiler, package and cache state for each comparison.

## Out of scope

Mutating a user's saved profile, depending on .bashrc or setting universal limits.

## Acceptance

1. The three values reach child processes. The required orchestrator fixture finishes without dropped status requests.
2. Overrides remain intact and unrelated launches receive no new defaults.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_explicit_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_sprite_config_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go","apps/backend/internal/agent/runtime/lifecycle/manager_launch.go","apps/backend/internal/agent/runtime/lifecycle/default_scripts.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_controller.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_docker.go","apps/backend/internal/agent/runtime/lifecycle/selected_checkout.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_build_local_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_build_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_harness_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_idle_resume_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go","docs/public/executors.md"],"scenarios":[
{"id":"go-inheritance","ac":["AC-EXECUTORS-SPRITE-RUNTIME-002.1"],"owner":"04-builds","setup":"Select Go settings on a disposable Sprite 2 profile with a non-login agent.","action":"Run the tagged Make/Go compiler fixture through the real agentctl process API and sample cgroup, OOM counters, backend RSS/HWM and task status during compilation; sample PSI when readable.","expected":"GOMEMLIMIT=4GiB, GOMAXPROCS=2 and GOGC=50 reach Make, the compiler and Go runtime. The build fixture finishes without dropped status requests.","check":"The live ExplicitResume scenario reads only the compiler environment record, Go runtime readback, cgroup memory.current/peak and OOM delta, controller RSS/HWM and maximum status-probe latency. PSI some.avg10 is recorded when available; missing PSI remains unknown. A local Make fixture verifies the generated Makefile and compiler observer.","surfaces":[]},
{"id":"go-overrides","ac":["AC-EXECUTORS-SPRITE-RUNTIME-002.1"],"owner":"04-builds","setup":"Set one explicit value and leave a second profile unconfigured.","action":"Launch both and compare a non-Sprite request.","expected":"Overrides remain intact and unrelated launches receive no new defaults.","check":"TestSpritesBuildEnvironment compares prepare and instance maps, sibling isolation and stripped secrets.","surfaces":[]}
]}
```

## Verification

Start with the failing go-inheritance case. A shell may report limits that the compiler never sees. Inspect the compiler itself and sample status through the host throughout a required fixture build. Save the before and after results and the independent observations named in each scenario. Require executed assertions and record any skipped prerequisite as a gap.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^Test(RemoteContinuitySprites|Sprites)' -count=1 -timeout=10m)
(cd apps/backend && go test -trimpath -race -tags remote_continuity_e2e -run '^Test(RemoteContinuityGoBuildObservationSamplesAndCleansUp|RemoteContinuityGoBuildObservationPreservesFailuresAndCleansUp|RemoteContinuityGoBuildReadbackAndControllerMemory|RemoteContinuityGoBuildFixtureRunsMakeAndCompilerReadbackLocally)$' -count=1 -timeout=5m ./internal/agent/runtime/lifecycle)
make -C apps/backend build-kandev build-agentctl-linux build-mock-agent-linux
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^(ExplicitResume|IdleOwnerDuplicateResumeLateResponse)$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/default_scripts.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go`
- `docs/public/executors.md`

## Dependencies

Start after 03-fixtures. Verify setup, launch, sibling and resume environments with local subprocess readback. Reserve the real compiler measurements for the disposable Sprite. Finish only after 01-controller is done and all original checks pass.

## Risks

A shell may report limits that the compiler never sees. Inspect the compiler itself and sample status through the host throughout a required fixture build.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/executors/requirements/sprite-runtime.md), [system design](../../specs/executors/system-design/sprite-runtime.md), [provider preflight](preflight.md) and the existing fixtures listed above. Include any additional touched sources and tests in the scenario inputs before recording evidence.

## Results

The opt-in Go build settings are covered at the local subprocess boundary and documented as inherited profile entries. The production environment path already preserves explicit values through setup, launch, sibling, controller-recovery and fork-PR agent contexts, so this order adds no defaults or propagation workaround. Docker and unconfigured Sprite controls receive no Sprite defaults.

Current local verification:

- `TestSpritesBuildEnvironment` passes. It reads `GOMEMLIMIT`, `GOMAXPROCS` and `GOGC` in a child shell and verifies setup/launch/controller envs, explicit overrides, sibling isolation, Docker isolation and secret stripping.
- The targeted race suite covering controller recovery and the Go environment profile passes. The work order's full lifecycle race command remains blocked by the preserved red Task 05 `matching_running_idle_owner` regression; rerun it after Task 05.
- The Linux agentctl and mock-agent helper build, changed-Go lifecycle lint, public-doc validator tests (63 passed) and public-doc validation (61 pages) pass.
- The disposable Sprite compiler run and status/memory sampling were not run. The same fresh scoped `fm2_` credential and disposable-org marker required by Task 02 are absent, so the end-to-end Make fixture, compiler readback, peak memory/OOM deltas and dropped-status observation remain unverified. No provider request was made.

Current-input local refresh:

- The broad lifecycle race run includes and passes TestSpritesBuildEnvironment. It verifies all three configured Go values, overrides, setup/launch/controller propagation, sibling and Docker isolation, and secret stripping.
- Linux helper builds, changed-Go lint, public documentation tests (63 passed) and validation (61 pages) pass.
- The disposable Sprite compiler and Make observations remain blocked by the Task 02 credential gate; no provider request was made.

Current final refresh on 2026-12-18: the actual Make/compiler observer and failure/cleanup cases pass locally under race detection; the broad lifecycle suite passes build-profile inheritance and explicit overrides. Real Sprite compiler readback, cgroup/host samples and status latency remain blocked by the Task 02 credential gate.

```json
[
  {
    "id": "go-overrides",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "678c1c6667827e1adab0f4cc1fc63147ca3344e8c27739ff8b7743e22b0a5e98",
    "observed": "The local subprocess regression and targeted race suite prove explicit Go settings propagate while overrides remain intact, sibling and Docker launches get no new defaults, and broker credentials remain stripped. Public docs validation and changed-Go lifecycle lint pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt": "b2be31f900136682aec004578ca808ae6f4d79f7c93df57cabddca4e14e943c9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-targeted-race-final.txt": "477f322068c48cc75fdcf4da82530885bc0679ff3dc4154b5b48e08b3a307679",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-go-lint-current.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests.txt": "bdaa1f737656712bd19595fe815eeb9fb2e81ca5f7e9e48e74579bdc0d19dca9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4"
    },
    "verdict": "pass"
  },
  {
    "id": "go-inheritance",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "678c1c6667827e1adab0f4cc1fc63147ca3344e8c27739ff8b7743e22b0a5e98",
    "observed": "Local child-process inheritance is proven. The required compiler readback and status/pressure sampling during the disposable Sprite Make build could not run because the isolated provider credential and disposable-org marker are unavailable. The exact live gate stopped before any provider request.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-race-after-policy.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt": "b2be31f900136682aec004578ca808ae6f4d79f7c93df57cabddca4e14e943c9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-race-after-policy.txt": "a2b15ac527223fdcef39316ce8733c3fa976a29012a8b019f56972d652ed6d29"
    },
    "verdict": "blocked",
    "resolution": "Run the live compiler/Make fixture with a fresh scoped fm2_ credential and disposable organization after Task 02 has passed its transport gate. Rerun the exact broad race command after Task 05 fixes the preserved red case. Keep this order in progress until Task 01 also passes its live completion dependency."
  },
  {
    "id": "go-overrides",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "The current-input lifecycle race suite passed the TestSpritesBuildEnvironment subprocess assertions for profile values, explicit overrides, sibling/Docker isolation and stripped credentials. Linux helpers, changed-Go lint, public-doc validator tests and published-doc validation also passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-builds-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/go-lint-post-reconcile-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-post-reconcile.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt": "11ce64358fceee27e9c052ea00f0006dbc03a450f0571c048cacbd4134506667",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-builds-post-reconcile.txt": "d60a4c031c874cbb4f5544ff497c0ee96711f5b0d1a30b676d42673ed4c067c9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/go-lint-post-reconcile-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-post-reconcile.txt": "3c287ddee216dfb50500cc5a46e6096445679225e3e0c1aeea6d26966d9638dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-post-reconcile.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4"
    },
    "verdict": "pass",
    "resolution": "Refreshed local profile and documentation checks against current shared scenario inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "Local environment propagation and override assertions pass. The required disposable Sprite Make build, compiler environment readback, peak memory/OOM sampling and no-dropped-status observation remain blocked because the isolated provider credential and disposable-org marker are unavailable. The live gate stopped before any provider request.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-local-final.txt": "b2be31f900136682aec004578ca808ae6f4d79f7c93df57cabddca4e14e943c9",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-post-reconcile.txt": "11ce64358fceee27e9c052ea00f0006dbc03a450f0571c048cacbd4134506667",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Local inheritance is proven. Complete the compiler/Make fixture only with the fresh isolated provider credential; Task 01 remains a finish dependency until its live proof passes."
  },
  {
    "id": "go-overrides",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "The current broad lifecycle race suite passes TestSpritesBuildEnvironment, including all configured values, explicit overrides, sibling and Docker isolation, and secret stripping. Linux helper builds and changed-Go lint pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-post-reconcile.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-post-reconcile.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt": "06f6518403f68c07198d1a5f6e0d8a3456a03730b7f000bd6a2c92050e0a1cb6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt": "5fe4f61871dba4386bd62dc6437d6e5cf1868d67cbd9856888212d752be40f98",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-1.txt": "cdfb1b991d58a28c40fd8d1a55ba502053fdc6e0c29199ca7b17dc4c4c2163ca",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-post-reconcile.txt": "3c287ddee216dfb50500cc5a46e6096445679225e3e0c1aeea6d26966d9638dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-post-reconcile.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4"
    },
    "verdict": "pass",
    "resolution": "Refreshed the local environment and helper-build evidence against the current work-order inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "Local child-process inheritance and environment isolation pass. The disposable Sprite Make/compiler run, in-VM value readback, peak memory/OOM sampling and status latency remain blocked because the isolated provider credential and disposable-organization marker are unavailable. No provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-controller-race-resume-iteration-1.txt": "06f6518403f68c07198d1a5f6e0d8a3456a03730b7f000bd6a2c92050e0a1cb6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-helper-build-resume-iteration-1.txt": "5fe4f61871dba4386bd62dc6437d6e5cf1868d67cbd9856888212d752be40f98",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Complete the real compiler and Make fixture only after the isolated provider credential and disposable organization are supplied; Task 01 remains a finish dependency."
  },
  {
    "id": "go-overrides",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "The targeted race-detected TestSpritesBuildEnvironment passes, covering child-process values, explicit overrides, controller launch, sibling/Docker isolation and stripped credentials.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-4.txt": "b1bcda95fdc2e8be98d5fe52f1e255cd8d76220a61870c6a9202829d72dcd9d5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt": "b206f45a533b94367b6981cb34021323310925890daf79f07de96073546acc41",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Refreshed local build-profile propagation and isolation evidence against current inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "Local child-process inheritance and override assertions pass. The disposable Sprite Make/compiler run, in-VM compiler readback, peak memory/OOM sampling and status latency remain blocked because the isolated provider credential and disposable-organization marker are unavailable. No provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-4.txt": "b1bcda95fdc2e8be98d5fe52f1e255cd8d76220a61870c6a9202829d72dcd9d5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-6.txt": "94262229af5fc7671120eabd94a8523b3217b22785adad74b1fb0b3e10609aab",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-6.txt": "b206f45a533b94367b6981cb34021323310925890daf79f07de96073546acc41",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-04-05-go-lint-resume-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Run the real compiler and Make fixture only after the isolated provider credential and disposable organization are supplied. Task 01 remains an explicit finish dependency."
  },
  {
    "id": "go-overrides",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "The current race-detected TestSpritesBuildEnvironment passes child-process values, setup/launch/controller propagation, explicit overrides, sibling and Docker isolation, and secret stripping. Current-input helper builds also pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-5.txt": "ef06e31f95de50aad94f1732a944fa2af5676e94a880121008d63ab893b837f4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt": "c49640dcbd6e7cf0f9ac5247f8e8068c1fb85b18cb963c3b43554a05b08111e5"
    },
    "verdict": "pass",
    "resolution": "The local environment fixture preserves profile scope, explicit overrides, and credential filtering."
  },
  {
    "id": "go-inheritance",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d3e1dfeae8231deb0568d788fd4faf4e0fd7c3eb48f85dea3930ad3d36f7d15f",
    "observed": "Local child-process inheritance and isolation pass. The real disposable Sprite Make build, compiler environment readback, peak memory/OOM sampling and status latency remain blocked by the missing fresh scoped credential and disposable-organization marker. No provider request was made.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-5.txt": "ef06e31f95de50aad94f1732a944fa2af5676e94a880121008d63ab893b837f4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-7.txt": "c49640dcbd6e7cf0f9ac5247f8e8068c1fb85b18cb963c3b43554a05b08111e5",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "Resume compiler readback and status/pressure sampling only through the required isolated provider credentials. Keep this order in_progress until the live scenario and Task 01 finish dependency pass."
  },
  {
    "id": "go-overrides",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "7df15a7a02c1be523865a17f29569671bd590f4714a37d83a2bf6493766ca99b",
    "observed": "The focused race-detected TestSpritesBuildEnvironment and broad lifecycle race suite pass profile propagation, overrides, sibling/Docker isolation and secret stripping. Linux helper builds and changed-Go lint pass. Public documentation tests pass 71/71 and validation covers 61 published pages.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-resume-iteration-6.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-6.txt": "4834c8642246f0b6eee51017e72417b1087edb6326b3d8d6ced3e9d8a762a46a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt": "b84e5964f74b75dfb5aa12319b9413efcad9b99a386a0ae27538e8910683c493",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-resume-iteration-6.txt": "d3bd5242c2d9cbf82354ce6c4eed1bff2a65f3e85a1152a1dee6ce4710c8b4a6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-resume-iteration-6.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4"
    },
    "verdict": "pass",
    "resolution": "Local Go environment and public-documentation checks pass on the current inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "7df15a7a02c1be523865a17f29569671bd590f4714a37d83a2bf6493766ca99b",
    "observed": "Local child-process inheritance, controller launch propagation, overrides, isolation, helper builds, changed-Go lint, public-doc tests and validation pass. The real disposable Sprite Make/compiler run, in-VM environment readback, peak memory/OOM sampling and status latency remain blocked by the required isolated provider credential and disposable-organization marker.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-resume-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/plan-next-after-doc-fix.json"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-resume-iteration-6.txt": "4834c8642246f0b6eee51017e72417b1087edb6326b3d8d6ced3e9d8a762a46a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-lifecycle-race-resume-iteration-8.txt": "7be3edf159673ee807f1248495d3d040275264662de6ea31f517097e9e3ce4fb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-helpers-build-resume-iteration-8.txt": "b84e5964f74b75dfb5aa12319b9413efcad9b99a386a0ae27538e8910683c493",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-go-lint-current-inputs-iteration-8.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-tests-resume-iteration-6.txt": "d3bd5242c2d9cbf82354ce6c4eed1bff2a65f3e85a1152a1dee6ce4710c8b4a6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-builds-public-doc-validate-resume-iteration-6.txt": "ad94bca633a67dfb0523c9f471165c53bf87867a1f927a2e2047381a6341c8e4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/plan-next-after-doc-fix.json": "07eaacfc26efe20ff94647063e5d34f4c7d376b27a3b33c538b92d0941a1f83b"
    },
    "verdict": "blocked",
    "resolution": "Complete the provider Make/compiler and host measurement scenario only through the fresh isolated credential and disposable-organization marker. Task 01 remains an explicit finish dependency."
  },
  {
    "id": "go-inheritance",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "505760800dedc272d0d02864af422fb5c125fd27225aab31e02b55b73b3f0efc",
    "observed": "Race-detected local child-process inheritance, controller launch propagation, overrides, sibling/Docker isolation and secret stripping pass on current inputs. The backend and helper binaries rebuild. No disposable Sprite Go compiler/Make run, compiler-environment readback, memory/OOM sampling or host status-latency measurement ran because the live command is blocked at the missing isolated credential gate.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-after-harness-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-build-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-after-harness-iteration-7.txt": "989ef4446eb303db042f37722a2bcc099bb512e9dc9b1a353f67c699676aade3",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-build-refresh-iteration-3.txt": "65e51077bfff97fd3e74519a41d92828a6e93b949318da6cd9708d6539872b29",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt": "2b7cfa8b1af46d7e00161d8d652a9704e4b829a2cb177eb4858bd35b6aa00424"
    },
    "verdict": "blocked",
    "resolution": "Run the planned Go compiler and Make fixture inside the disposable Sprite, inspect only GOMEMLIMIT/GOMAXPROCS/GOGC in the compiler, and record pressure/status observations."
  },
  {
    "id": "go-overrides",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "505760800dedc272d0d02864af422fb5c125fd27225aab31e02b55b73b3f0efc",
    "observed": "The focused race-detected TestSpritesBuildEnvironment passes current-input child-process values, setup/launch/controller propagation, explicit overrides, sibling/Docker isolation and credential stripping.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-after-harness-iteration-7.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-refresh-iteration-3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/04-build-profile-local-race-after-harness-iteration-7.txt": "989ef4446eb303db042f37722a2bcc099bb512e9dc9b1a353f67c699676aade3",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-refresh-iteration-3.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "Current-input local profile and isolation assertions pass under race detection."
  },
  {
    "id": "go-overrides",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "505760800dedc272d0d02864af422fb5c125fd27225aab31e02b55b73b3f0efc",
    "observed": "The refreshed race-detected lifecycle suite includes TestSpritesBuildEnvironment and passes local child-shell values, setup/launch/controller propagation, explicit overrides, sibling and Docker isolation, and secret stripping. Current backend/helper builds and scoped changed-Go lint pass.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt": "6f60250b4d0721b3da758f7dbd2f1fc5f5f4e776501caf2f6819c7ea9724087c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt": "acb30cae882108e3d854d720ff7f15459dce07137b63003680d10576b4236410",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The local environment propagation and isolation checks pass on the current scenario inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "505760800dedc272d0d02864af422fb5c125fd27225aab31e02b55b73b3f0efc",
    "observed": "Local Go profile child-process inheritance passes in the current lifecycle race suite. The live ExplicitResume command exits before provider access because the isolated token and disposable-org marker are absent. The current Sprite profile does not set the three Go values, and the live scenario does not run the compiler/Make fixture or capture host status, memory and OOM measurements.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt": "6f60250b4d0721b3da758f7dbd2f1fc5f5f4e776501caf2f6819c7ea9724087c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt": "acb30cae882108e3d854d720ff7f15459dce07137b63003680d10576b4236410",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt": "90091d8901a2a2af3aa736d7e5bd2fd03f01f1ca352d2b5e58016f46b2491b02",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md": "d85f4fa375795e26382a0fae891dd4ae20be17309415c29972e8c3ba2de1fcc2"
    },
    "verdict": "blocked",
    "resolution": "Add a disposable Sprite compiler/Make fixture that reads only GOMEMLIMIT, GOMAXPROCS and GOGC in the actual compiler while the host samples status, elapsed time, memory high-water and OOM deltas; then run after provider setup and Task 01."
  },
  {
    "id": "go-inheritance",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b5ea60bb1bab2c6225779ac4b6a198010da231ff6f4653bd4704dc859b2622da",
    "observed": "Local child inheritance and the actual Make/Go compiler observer pass under race detection, including required cgroup/OOM parsing, optional unknown PSI, host-sample failure handling and cleanup. The tagged live fixture compiles, but the provider credential gate prevents a Sprite compiler run and real host RSS/HWM/status measurements.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt": "4cdb843f90ec67e6cfaa37c5c8d0b2a0113fcfb74702e1bb25039b6fde8bbe7d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt": "09d24a7fea91e440a48756c6925f315305444a87c15bb526a738f86fd619f2de",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md": "7f6e7c9b1912cf77ee387f02e5da7dc7cfc201d3d1ea7128ee03946fc0feefd9"
    },
    "verdict": "blocked",
    "resolution": "Run the Make/compiler fixture in the isolated Sprite and capture guest environment, cgroup/OOM, host RSS/HWM and status observations after Task 01 provider verification."
  },
  {
    "id": "go-overrides",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "b5ea60bb1bab2c6225779ac4b6a198010da231ff6f4653bd4704dc859b2622da",
    "observed": "The current race-detected lifecycle suite passes configured GOMEMLIMIT/GOMAXPROCS/GOGC readback, explicit overrides, controller launch propagation, sibling/Docker isolation and Sprite-token stripping.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt": "4cdb843f90ec67e6cfaa37c5c8d0b2a0113fcfb74702e1bb25039b6fde8bbe7d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-go-lint-changed-current-iteration-2.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass",
    "resolution": "The current local subprocess boundary and race suite pass; real compiler readback remains tracked by go-inheritance."
  },
  {
    "id": "go-inheritance",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6a470e77cc12f02348ae57bddba4d33d097bc685d9ace13ce54f1a9902518de3",
    "observed": "The local Make/compiler readback, cgroup/OOM handling, optional PSI behavior and cleanup pass in the focused race harness. Tagged compilation succeeds. A real Sprite compiler run and host measurements remain blocked before provider access by the absent primary credential.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md"
    ],
    "verdict": "blocked",
    "resolution": "Run the real Sprite Make/compiler fixture with the complete full-run prerequisites.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt": "4aa2e46718f47be7cbda4032f88585e5d7528cdc71271a77be0664896626944e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md": "ae0b9f0c5ee3226fad119cacef190223a974f76f500a566af013536b261c36b7"
    }
  },
  {
    "id": "go-overrides",
    "attempt": 10,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6a470e77cc12f02348ae57bddba4d33d097bc685d9ace13ce54f1a9902518de3",
    "observed": "Current focused local harness and existing lifecycle race evidence pass Go environment inheritance, explicit overrides and secret isolation. The new selector-scoping fix changes only which tagged live scenarios load extra fixtures.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-scenario-config-fix-iteration-1.txt"
    ],
    "verdict": "pass",
    "resolution": "Local build-profile behavior is unchanged and remains passing.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-scenario-config-fix-iteration-1.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "go-inheritance",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "5236d154c9f35ff5862cec82acfeae5ceac25228335cf7a9cf3ade391d323782",
    "observed": "The small managed Go fixture observed 4GiB/2/50 in Make, compiler and runtime with successful status samples.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "go-overrides",
    "attempt": 11,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "5236d154c9f35ff5862cec82acfeae5ceac25228335cf7a9cf3ade391d323782",
    "observed": "TestSpritesBuildEnvironment verified explicitly overridden values and unrelated launch isolation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "go-inheritance",
    "attempt": 12,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6236fd83682769ab822524c08c0b877d277fe2a22b08ba51817cc1fdcdef2564",
    "observed": "The small managed Go fixture observed 4GiB/2/50 in Make, compiler and runtime with successful status samples.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "go-overrides",
    "attempt": 12,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "6236fd83682769ab822524c08c0b877d277fe2a22b08ba51817cc1fdcdef2564",
    "observed": "TestSpritesBuildEnvironment verified explicitly overridden values and unrelated launch isolation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "go-overrides",
    "attempt": 13,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "0d6a2757cc476912aec93ae8291d5892ca18ead5bd1c43265090a5c505f7ba85",
    "observed": "Race tests passed for overrides and unconfigured profiles.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "go-inheritance",
    "attempt": 13,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "0d6a2757cc476912aec93ae8291d5892ca18ead5bd1c43265090a5c505f7ba85",
    "observed": "Live Make, Go compiler and runtime reported 4GiB/2/50. Status probes succeeded during the small build without a recorded OOM kill.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  }
]
```

Current-session refresh: the broad lifecycle race suite passes `TestSpritesBuildEnvironment` for child-process inheritance, explicit overrides, controller launch, sibling/Docker isolation and stripped credentials. Linux helpers and changed-Go lint pass. The disposable Sprite Make/compiler and host-side pressure measurements remain blocked before provider access.

Current-session verification refresh: the targeted race-detected build-profile test and broad lifecycle race suite pass, along with helper builds and changed-Go lint. Compiler readback and memory/status measurements inside a disposable Sprite remain gated before provider access.

Current-input refresh on 2026-12-18: `TestSpritesBuildEnvironment` passes under race detection; the broad lifecycle race suite, Linux helper builds and changed-Go lint are green. Public-doc tests pass 71/71 and validation covers 61 pages after correcting the network-policy paragraph. The real Sprite Make/compiler run, in-VM readback and host status/memory sampling remain gated by the isolated provider prerequisites.

Current-input documentation review: the public executor guide's earlier network-policy description said policy ran after credential upload and that provider failures were skipped. The implementation and Task 02's mandatory-policy scope apply it before credential upload and preparation, and abort a fresh launch on malformed or rejected policy. The paragraph now matches that behavior; runtime behavior was not changed.

Current-input refresh on 2026-12-18: focused race-detected profile inheritance and the broad lifecycle race suite pass; local child-process propagation, overrides, sibling/Docker isolation, secret stripping, helper builds, and scoped lint pass. The live compiler/Make and host pressure observations remain blocked before provider access.

Current-input refresh on 2026-12-18: the lifecycle race suite includes the local build-profile child checks; current backend/helper builds and scoped changed-Go lint pass. The live entrypoint still lacks the compiler/Make and host-measurement scenario and is blocked at the provider credential gate.

Live verification on 2026-12-19. Managed and local builds verified Go profile inheritance and overrides. Finish depends on 01-controller.

The final refactor passed the focused race suite, tagged lint, the Linux backend build and both live Sprite 2 scenarios on 2026-12-19.

The integrated Go environment and status checks passed on 2026-12-19.
