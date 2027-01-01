---
id: "01-select-image-helper"
specification_version: 1
title: "Select the helper by image architecture"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-004
acceptance_criteria:
  - AC-EXECUTORS-LOCAL-DOCKER-004.1
  - AC-EXECUTORS-LOCAL-DOCKER-004.2
  - AC-EXECUTORS-LOCAL-DOCKER-004.3
  - AC-EXECUTORS-LOCAL-DOCKER-004.4
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
---

# Task 01: Select the helper by image architecture

## Summary

Mount the `linux/arm64` helper into Local Docker containers that use an ARM64
image and keep `linux/amd64` for every other image. Keep development builds and
the Docker E2E project usable on ARM64 hosts.

## In scope

- Write the failing Go regression first, then adapt the patch from
  [issue #6312](https://github.com/kdlbs/kandev/issues/6312).
- Add the additions listed in the [plan](plan.md#technical-approach).
- Update `docs/public/docker.md` and `docs/public/executors.md`.

## Out of scope

Remote Docker, SSH, Sprites, Kubernetes, image pulls, new settings, an ARM64
mock agent and CI workflow changes.

## Acceptance

- The mounted helper follows the image architecture. A missing image or an
  unusable helper fails the launch without a fallback.
- `build-agentctl-dev` builds both Linux helpers on ARM64 hosts and is unchanged
  on amd64 hosts.
- The Docker E2E image is `linux/amd64` on every host.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/AGENTS.md",
    "apps/backend/Makefile",
    "apps/backend/internal/agent/docker/client.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_helper_platform_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_host_files.go",
    "apps/backend/internal/agent/runtime/lifecycle/container_host_files_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go",
    "apps/web/e2e/fixtures/docker-probe.ts",
    "apps/web/e2e/scripts/fixture-command.test.ts",
    "apps/web/e2e/tests/docker/docker-launch.spec.ts",
    "docs/public/docker.md",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "helper-selection",
      "ac": [
        "AC-EXECUTORS-LOCAL-DOCKER-004.1",
        "AC-EXECUTORS-LOCAL-DOCKER-004.2",
        "AC-EXECUTORS-LOCAL-DOCKER-004.3",
        "AC-EXECUTORS-LOCAL-DOCKER-004.4"
      ],
      "owner": "01-select-image-helper",
      "setup": "Fake daemon with arm64, amd64, 386 and empty architectures, plus an absent image",
      "action": "Build the container configuration for each image, then for arm64 with an unusable arm64 override",
      "expected": "Only arm64 mounts the arm64 helper; the absent image and the unusable helper return errors that identify them",
      "check": "TestLocalContainerHelperMatchesImage",
      "surfaces": []
    },
    {
      "id": "dev-helper-build",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-004.1"],
      "owner": "01-select-image-helper",
      "setup": "Development helper target with overridden host values",
      "action": "Dry-run build-agentctl-dev for darwin/arm64, linux/arm64 and linux/amd64",
      "expected": "Both arm64 hosts build agentctl-linux-arm64 and agentctl-linux-amd64; linux/amd64 builds only the native helper",
      "check": "make -n build-agentctl-dev",
      "surfaces": []
    },
    {
      "id": "e2e-image-platform",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-004.2"],
      "owner": "01-select-image-helper",
      "setup": "Fake docker executable that records its arguments",
      "action": "Build the E2E image",
      "expected": "The build requests linux/amd64",
      "check": "Vitest, fixture-command.test.ts",
      "surfaces": []
    },
    {
      "id": "amd64-launch",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-004.2"],
      "owner": "01-select-image-helper",
      "setup": "amd64 E2E image and a cache with only the linux/amd64 helper",
      "action": "Launch Local Docker tasks",
      "expected": "Tasks complete and the backend log names the cached amd64 helper",
      "check": "Playwright containers project, docker-launch.spec.ts",
      "surfaces": []
    },
    {
      "id": "native-arm64-launch",
      "ac": ["AC-EXECUTORS-LOCAL-DOCKER-004.1"],
      "owner": "01-select-image-helper",
      "setup": "Disposable Kandev on an arm64 Docker host, an arm64 agent image and an arm64 mock agent build",
      "action": "Launch one Local Docker task and send one prompt",
      "expected": "The turn completes, uname -m prints aarch64 and the mounted agentctl is an AArch64 ELF file",
      "check": "Live launch with docker exec inspection",
      "surfaces": []
    }
  ]
}
```

## Verification

The most consequential failure is an ARM64 image that worked through emulation
and no longer starts because its helper is missing. `dev-helper-build` and
`native-arm64-launch` expose it.

Run from the repository root on an ARM64 host with Docker.

```bash
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle -run '^(TestLocalContainerHelperMatchesImage|TestBuildContainerConfig.*|TestLocalMountSet.*|TestRemoteContainerMountsNothing)$' -count=1)
make -C apps/backend -n build-agentctl-dev DEV_HOST_GOOS=darwin DEV_HOST_GOARCH=arm64
make -C apps/backend -n build-agentctl-dev DEV_HOST_GOOS=linux DEV_HOST_GOARCH=arm64
make -C apps/backend -n build-agentctl-dev DEV_HOST_GOOS=linux DEV_HOST_GOARCH=amd64
make -C apps/backend check-make-shells
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run e2e/scripts/fixture-command.test.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --shards 1 --project containers tests/docker/docker-launch.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

For `native-arm64-launch`:

1. Build the mock agent from `apps/backend` with
   `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o <dir>/mock-agent ./cmd/mock-agent`.
2. Start a disposable instance through the `control-kandev` skill with
   `KANDEV_MOCK_AGENT_LINUX_BINARY` set to that file.
3. Use an ARM64 image that contains `git`. Launch the task and send a prompt.
4. Run `uname -m` in the container and read bytes 18 and 19 of
   `/usr/local/bin/agentctl`. AArch64 is `b7 00`.

Keep the helpers and the Kandev home in a directory that the Docker VM shares.
On the planning host `/private/tmp` was not shared and mounted as an empty
directory.

CI owns Go lint, the full lifecycle package and the other container specs.

## Files likely touched

- `apps/backend/AGENTS.md`
- `apps/backend/Makefile`
- `apps/backend/internal/agent/docker/client.go`
- `apps/backend/internal/agent/runtime/lifecycle/container.go`
- `apps/backend/internal/agent/runtime/lifecycle/container_helper_platform_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/container_host_files.go`
- `apps/backend/internal/agent/runtime/lifecycle/container_host_files_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go`
- `apps/web/e2e/fixtures/docker-probe.ts`
- `apps/web/e2e/scripts/fixture-command.test.ts`
- `docs/public/docker.md`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

`buildImage` in `docker-probe.ts` also serves the Remote Docker specs. The
static remote helper still runs on the host's CPU there, but check those specs
in CI. See the [plan](plan.md#risks) for compatibility risks.

## Parallelism

`sequential`

## Inputs

- [Requirement 004](../../specs/executors/requirements/local-docker-lifecycle.md)
  and the [helper architecture design](../../specs/executors/system-design/local-docker-lifecycle.md).
- `AgentctlResolver.ResolveRemoteBinaryContext` and `SSHRemotePlatform`.
- `apps/web/e2e/fixtures/kubernetes-worker-images.ts` for the platform option.

## Results

```json
[
  {
    "id": "helper-selection",
    "attempt": 1,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "The new test failed on the unchanged code because the amd64 helper was mounted for an arm64 image. With the change it passes for every architecture, the absent image and the unusable override, together with the existing container configuration tests.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/go-red.txt",
      "~/.cache/kdev-control/runs/6312/go-green.txt",
      "~/.cache/kdev-control/runs/6312/go-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/go-red.txt": "ed1d7a1f67e278eff490941b6efbb13fe3864db80a0f1ebc99efb15864da8950",
      "~/.cache/kdev-control/runs/6312/go-green.txt": "79cbbf681b04be402de883b448cf14ef48e81677e24327332f96cf0cc49833a6",
      "~/.cache/kdev-control/runs/6312/go-final.txt": "e72bf58b6a44452a44a3e2a4422c9529f309b6be1c9d793fda6980b88cd7a129"
    }
  },
  {
    "id": "dev-helper-build",
    "attempt": 1,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "Before the change the arm64 hosts built only the amd64 Linux helper. Now darwin/arm64 and linux/arm64 build both Linux helpers and linux/amd64 builds only the native helper.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/dev-red.txt",
      "~/.cache/kdev-control/runs/6312/dev-green.txt",
      "~/.cache/kdev-control/runs/6312/make-shells.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/dev-red.txt": "ae4911b5c25e0c66d27038ebe6cc832b3f2bc72362af85bdc534903609aacd01",
      "~/.cache/kdev-control/runs/6312/dev-green.txt": "ecd8f263217700f28e1305e6f0fa30ec631c4a1de0eb03039f4ba8b07bd82dcd",
      "~/.cache/kdev-control/runs/6312/make-shells.txt": "2d370b9670165a2d4223ba80e94144495db7a9e0ed1446349fa324ff78d28d8c"
    }
  },
  {
    "id": "e2e-image-platform",
    "attempt": 1,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "The new assertion failed without the platform option. The build now requests linux/amd64 and all 4 tests pass.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/vitest-red.txt",
      "~/.cache/kdev-control/runs/6312/vitest-final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/vitest-red.txt": "3eaf910ed2200531aed9993a5b79790e5b9e65820e65b97d41e1b61fa6d4441e",
      "~/.cache/kdev-control/runs/6312/vitest-final.txt": "479578db44b0a2eef65f4fa319ce6c317cbad4cd9330d23cf5c6f95337004185"
    }
  },
  {
    "id": "amd64-launch",
    "attempt": 1,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "11 tests failed on a Colima host. The backend used the absent default Docker socket, and the VM did not share the default temporary directory.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/e2e-amd64-attempt1-host-env.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/e2e-amd64-attempt1-host-env.txt": "757acd4e4c74a855bec6154fa712a5d28625ba4b6880cf5170076d572ba961a1"
    }
  },
  {
    "id": "amd64-launch",
    "attempt": 2,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "8 passed and 4 failed with 30 second timeouts. The git fixture address set for this host was reachable from containers but timed out from the Mac. Three of the four tests timed out the same way with a backend built from the base commit; the fourth hit a backend startup error there.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/e2e-amd64-attempt2-shim-address.txt",
      "~/.cache/kdev-control/runs/6312/e2e-base-control.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/e2e-amd64-attempt2-shim-address.txt": "4b2fed86656433d05c4bfab375d5d5122a7c7774f839fb2804a524e5336e8449",
      "~/.cache/kdev-control/runs/6312/e2e-base-control.txt": "d993aa52bec0a8a655a7482f55d1b05e31360d1a9e9c11fd30cdcad7b48c26ee"
    },
    "resolution": "Set DOCKER_HOST, KANDEV_DOCKER_HOST and a shared TMPDIR for the host. No repository change."
  },
  {
    "id": "amd64-launch",
    "attempt": 3,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "12 passed and 1 skipped. A separate run of the container_id test passed, and docker inspect showed the mounted agentctl came from the linux-amd64 helper cache. The mount was checked instead of the backend log.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/e2e-amd64.txt",
      "~/.cache/kdev-control/runs/6312/e2e-amd64-helper.txt",
      "~/.cache/kdev-control/runs/6312/amd64-mounts.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/e2e-amd64.txt": "ab63ce4baa0d2e89f45088484107b26856177e256b7a1959e61dcf04f7f4ad2c",
      "~/.cache/kdev-control/runs/6312/e2e-amd64-helper.txt": "b110a8c5c5915be7d33f7c2f98035e2d856817542901c5ee183739a8a70a9b91",
      "~/.cache/kdev-control/runs/6312/amd64-mounts.txt": "cf0f9e294b90468f35589651fa5029ae178defb8899dbaeb8197b242189ba866"
    },
    "resolution": "Used a git fixture address that both the Mac and the containers can reach. No repository change."
  },
  {
    "id": "native-arm64-launch",
    "attempt": 1,
    "revision": "8999931fd7 + working tree",
    "digest": "b13a3890de616eca55ce48cbef3149b32f38520a7ca3961ac6129f3f6e743473",
    "observed": "A temporary Playwright spec launched one task from an arm64 Alpine image with an arm64 mock agent. The turn completed, uname -m printed aarch64, bytes 18 and 19 of agentctl were b7 00, and both processes ran without an emulator. The spec was deleted afterwards.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/6312/e2e-native.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/6312/e2e-native.txt": "6831cfeb96076fb36436b976265074ff0b69a130e68ea555038ed84631f47c94"
    }
  }
]
```
