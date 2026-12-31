---
id: "01-container-init"
specification_version: 1
title: "Start Docker containers with an init"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-005
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-005.1
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
---

# Task 01: Start Docker containers with an init

## Summary

Create Local Docker and Remote Docker containers with the daemon's init process
so that it reaps orphaned processes.

## In scope

- Add both regressions first and observe them fail, then set the field. Adapt
  the patch from [issue #6529](https://github.com/kdlbs/kandev/issues/6529).
- Update `docs/public/executors.md`.

## Out of scope

Kubernetes, SSH, Sprites, plugin executors, existing containers, new settings
and a reaping loop in `agentctl`.

## Acceptance

- Every container configuration from `buildHostConfig` requests an init.
- Orphans in a new Docker task container are gone after they end.
- The public documentation names the init requirement and the effect on existing
  containers.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6534.json",
    "apps/backend/internal/agent/docker/client.go",
    "apps/backend/internal/agent/docker/client_test.go",
    "apps/web/e2e/helpers/docker.ts",
    "apps/web/e2e/tests/docker/docker-launch.spec.ts",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "host-config-init",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-005.1"],
      "owner": "01-container-init",
      "setup": "An empty container configuration",
      "action": "Build the host configuration",
      "expected": "Init is set to true",
      "check": "TestBuildHostConfig_RunsAnInit",
      "surfaces": []
    },
    {
      "id": "orphans-reaped",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-005.1"],
      "owner": "01-container-init",
      "setup": "A Local Docker task with a completed session",
      "action": "Create five orphans in its container and wait for them to end",
      "expected": "All five were created and none remains in /proc",
      "check": "Playwright containers project, docker-launch.spec.ts",
      "surfaces": []
    }
  ]
}
```

## Verification

The most consequential failure is a task container that no longer starts, stops
or reconnects. The complete `docker-launch.spec.ts` file covers these paths, so
run all of it after the change. Run from the repository root with Docker.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/docker -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/docker/client.go`
- `apps/backend/internal/agent/docker/client_test.go`
- `apps/web/e2e/tests/docker/docker-launch.spec.ts`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

- A daemon host without an init program rejects new containers.

## Parallelism

`sequential`

## Inputs

- [Requirement 005](../../specs/executors/requirements/local-docker-lifecycle.md#req-executors-local-docker-005-orphaned-processes)
- [Orphaned processes design](../../specs/executors/system-design/local-docker-lifecycle.md#orphaned-processes-req-executors-local-docker-005)
- `apps/backend/internal/agent/docker/client.go`: `buildHostConfig`, the only
  place that needs the field.
- `apps/backend/internal/agent/docker/client_test.go`:
  `TestBuildHostConfig_SecurityOptNilWhenEmpty`, the pattern to follow.
- `apps/web/e2e/tests/docker/docker-launch.spec.ts`: `launches a session in a
  real container and exposes container_id`, the setup to reuse.

## Results

```json
[
  {
    "id": "host-config-init",
    "attempt": 1,
    "revision": "610ae81ad26d with regression tests added before the client change",
    "digest": "Test-first run; final input fingerprint was not yet computed",
    "command": "go test -trimpath ./internal/agent/docker -run '^TestBuildHostConfig' -count=1",
    "observed": "TestBuildHostConfig_RunsAnInit failed because Init was nil, as expected before the production change.",
    "verdict": "fail",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/host-config-red.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/host-config-red.txt": "0fdb5a93ea822e0e4aedebf7b5595601565903aa4b1eb908d9d08e8509a2eb98"
    }
  },
  {
    "id": "host-config-init",
    "attempt": 2,
    "revision": "610ae81ad26d with dirty implementation, spec and plan inputs",
    "digest": "4a39e3e2c0ea3083d62ba09d7e74d03189ebe6264e91d69879c2c076c884ce11",
    "command": "go test -trimpath ./internal/agent/docker -count=1",
    "observed": "The complete Docker package test passed. gofmt -l printed no files.",
    "resolution": "Set HostConfig.Init to true in buildHostConfig.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/host-config-pass.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/host-config-pass.txt": "5298aa14946fe76cdd39f31c57decb0eedac7b8ace4a23d16756e575f89d0aa1"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 1,
    "revision": "610ae81ad26d with dirty implementation, spec and plan inputs",
    "digest": "4a39e3e2c0ea3083d62ba09d7e74d03189ebe6264e91d69879c2c076c884ce11",
    "command": "pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts",
    "observed": "Playwright exited 0 with 13 passed and 1 skipped. The orphan reaping test passed.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e.txt": "990cb756d908c7463a7c4b2e00d14c008d4c71f64abdef9ff6b71fae605a4897"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 2,
    "revision": "610ae81ad26d with dirty implementation, spec and plan inputs",
    "digest": "3414f101e3f8cccea13031fa10829c9d4daac2dafbe52e114c380147c7e36fb3",
    "command": "pnpm e2e:run --no-build --project containers tests/docker/docker-launch.spec.ts",
    "observed": "13 passed and 1 skipped (existing fixme). Five live children had parent PID 1 before release and none remained afterwards.",
    "resolution": "Repeated after the review corrections to the orphan test and public documentation.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e-adoption.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e-adoption.txt": "c4351f8bae7887a3da81782e71d7d5c079f3b90782ca20a85238cadf2118b2aa"
    }
  },
  {
    "id": "host-config-init",
    "attempt": 3,
    "revision": "610ae81ad26d with dirty implementation, spec and plan inputs",
    "digest": "3414f101e3f8cccea13031fa10829c9d4daac2dafbe52e114c380147c7e36fb3",
    "command": "go test -trimpath ./internal/agent/docker -count=1",
    "observed": "The complete Docker package test passed again after the test and documentation corrections.",
    "resolution": "Repeated after the review corrections to the orphan test and public documentation.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/host-config-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/host-config-recheck.txt": "72c9654fe8a24cf3352b1515d13ae2dfeb101aa1b99eda0b4232cb51fe35b855"
    }
  },
  {
    "id": "host-config-init",
    "attempt": 4,
    "revision": "695031b9acda rebased onto main 7bf0bb7c590f",
    "digest": "ef4e59110c44c356602eba12b48256a66663633214e4b5a1f1b5c8e986a31e21",
    "command": "go test -trimpath ./internal/agent/docker -count=1",
    "observed": "The complete Docker package test passed on the new base.",
    "resolution": "Repeated after the rebase onto main.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/host-config-rebased.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/host-config-rebased.txt": "221dc0d5ed31070b39552af28c794fbd5b63af3e3fe83f7294e884d42064ab0d"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 3,
    "revision": "695031b9acda rebased onto main 7bf0bb7c590f",
    "digest": "ef4e59110c44c356602eba12b48256a66663633214e4b5a1f1b5c8e986a31e21",
    "command": "pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts",
    "observed": "13 passed and 1 skipped (existing fixme) with a full build. The orphan reaping test passed.",
    "resolution": "Repeated after the rebase onto main.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e-rebased.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/docker-launch-e2e-rebased.txt": "056b37985715206fd007202b02fe590a8c55c78f91ff8aea7be0bf9b059a2d00"
    }
  },
  {
    "id": "host-config-init",
    "attempt": 5,
    "revision": "3a96a2254b23 with the public documentation correction",
    "digest": "61fac6fefc9dad11b50b439731ab388d7d654a203e6e4de0f6f5f34f899769b0",
    "command": "go test -trimpath ./internal/agent/docker -count=1",
    "observed": "The complete Docker package test passed.",
    "resolution": "Repeated after the review corrections to the public documentation.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt": "e93f69c67418bcf8b430d54f609f8220e76bd5ec48e4eefac580b3c8c46e4f0c"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 4,
    "revision": "3a96a2254b23 with the public documentation correction",
    "digest": "61fac6fefc9dad11b50b439731ab388d7d654a203e6e4de0f6f5f34f899769b0",
    "command": "pnpm e2e:run --no-build --project containers tests/docker/docker-launch.spec.ts",
    "observed": "13 failed and 1 skipped. The reused binaries carried an older commit than HEAD, so no container was started.",
    "verdict": "fail",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt": "e93f69c67418bcf8b430d54f609f8220e76bd5ec48e4eefac580b3c8c46e4f0c"
    },
    "resolution": "Ran the test again without a rebuild after the review corrections to the public documentation."
  },
  {
    "id": "orphans-reaped",
    "attempt": 5,
    "revision": "3a96a2254b23 with the public documentation correction",
    "digest": "61fac6fefc9dad11b50b439731ab388d7d654a203e6e4de0f6f5f34f899769b0",
    "command": "pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts --max-failures=2",
    "observed": "13 passed and 1 skipped (existing fixme).",
    "resolution": "Rebuilt the binaries at the current commit.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/review-docs-recheck.txt": "e93f69c67418bcf8b430d54f609f8220e76bd5ec48e4eefac580b3c8c46e4f0c"
    }
  },
  {
    "id": "host-config-init",
    "attempt": 6,
    "revision": "e1875f6d5b05 rebased onto main 7b18c55be1e4",
    "digest": "f2ebb59e4dfdaae51051206ec94b6eb83e86c73830b7a14d9420fb5e4fddf8e8",
    "command": "go test -trimpath ./internal/agent/docker -count=1",
    "observed": "The complete Docker package test passed.",
    "resolution": "Repeated after the rebase onto main.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt": "96ffbdfc4a67f8b496daa2238c490f180897bb0b84646cb07fe508d3605ff5e7"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 6,
    "revision": "e1875f6d5b05 rebased onto main 7b18c55be1e4",
    "digest": "f2ebb59e4dfdaae51051206ec94b6eb83e86c73830b7a14d9420fb5e4fddf8e8",
    "command": "pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts --max-failures=2",
    "observed": "9 passed, 2 failed and 3 did not run. Both failures were host port clashes with another Kandev instance.",
    "resolution": "Repeated after the rebase onto main.",
    "verdict": "fail",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt": "96ffbdfc4a67f8b496daa2238c490f180897bb0b84646cb07fe508d3605ff5e7"
    }
  },
  {
    "id": "orphans-reaped",
    "attempt": 7,
    "revision": "e1875f6d5b05 rebased onto main 7b18c55be1e4",
    "digest": "f2ebb59e4dfdaae51051206ec94b6eb83e86c73830b7a14d9420fb5e4fddf8e8",
    "command": "E2E_PORT_OFFSET=5 pnpm e2e:run --no-build --project containers tests/docker/docker-launch.spec.ts --max-failures=2",
    "observed": "13 passed and 1 skipped (existing fixme).",
    "resolution": "Used a port range that was free.",
    "verdict": "pass",
    "evidence": [
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt"
    ],
    "sha256": {
      "docs/plans/docker-orphan-reaping/evidence/rebase-recheck.txt": "96ffbdfc4a67f8b496daa2238c490f180897bb0b84646cb07fe508d3605ff5e7"
    }
  }
]
```
