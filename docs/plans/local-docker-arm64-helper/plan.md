---
created: 2026-12-27
status: implemented
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-004
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Match the Local Docker helper to the image

## Overview

[Issue #6312](https://github.com/kdlbs/kandev/issues/6312): Local Docker mounts
the `linux/amd64` `agentctl` helper into every container, so an ARM64 image
needs CPU emulation. One work order selects the helper by image architecture
and keeps development builds and the E2E harness working on ARM64 hosts.

## Root cause

`NewContainerManager` binds `resolveAgentctlBinary` to
`AgentctlResolver.ResolveLinuxBinaryContext`, which always requests
`linux/amd64`. The image name never reaches the resolver. The release already
publishes the `linux/arm64` helper, and `ResolveRemoteBinaryContext` can
resolve it.

## Evidence

The patch in the issue applies cleanly to `8999931fd7`. In a disposable clone
its new test and the existing container configuration tests pass. With the
ARM64 selection disabled, the new test fails because the amd64 helper is
mounted.

A temporary probe ran the patched manager against a Docker 29.2.1 ARM64 daemon
with the containerd image store:

| Image | Reported architecture | Result |
| --- | --- | --- |
| `alpine:latest`, arm64 | `arm64` | `linux/arm64` helper |
| `golang:1.26-bookworm`, only the amd64 variant present | empty | `linux/amd64` helper; Docker also creates an amd64 container |
| absent image | none | `No such image` error that names the image |

The static `linux/arm64` helper starts in the ARM64 Alpine container. No full
Kandev task was launched.

## Scope

### In scope

- Helper selection for new Local Docker containers.
- The `linux/arm64` helper in development builds on ARM64 hosts.
- A fixed platform for the Docker E2E image.
- The public Docker and executor documentation.

### Out of scope

- Remote Docker, SSH, Sprites and Kubernetes helper selection.
- Pulling images, a platform setting and new helper architectures.
- An ARM64 mock agent or an ARM64 E2E CI job.

Publication is deferred to the assigned PR step.

## Technical approach

Reuse the issue's patch and credit its author, `n0vedad`, in the commit and PR:

- Add `Client.ImageArchitecture` in `internal/agent/docker/client.go`.
- Pass the image name through `buildContainerMounts` to
  `resolveAgentctlBinary`, and map the architecture to a platform there.

The patch needs these additions:

- **Development builds.** `build-agentctl-dev` builds only the `linux/amd64`
  helper on an ARM64 Mac. With the patch alone, `make dev` could no longer
  start an ARM64 image that works today through emulation. Add
  `build-agentctl-linux-arm64` to `DEV_AGENTCTL_TARGETS` on ARM64 hosts.
- **E2E harness.** `prepareCompactRuntimeFixture` seeds only the
  `linux/amd64` helper, but `docker build` creates an ARM64 image on an ARM64
  host. Build that image with `--platform linux/amd64`, as
  `kubernetes-worker-images.ts` does. CI already uses amd64.
- **Empty architecture.** Add this case to the unit test.
- **Dead code.** Remove the `resolveAgentctlBinary` field of
  `localContainerHostFiles`, which the patch leaves unset.

This is the simplest sufficient solution: it adds one daemon request and reuses
the existing resolver. It adds no setting and no second resolver.

## Tests

| Criterion | Evidence |
| --- | --- |
| 004.1 | `TestLocalContainerHelperMatchesImage`, development build check, live ARM64 launch |
| 004.2 | `TestLocalContainerHelperMatchesImage`, `docker-launch.spec.ts` |
| 004.3 | `TestLocalContainerHelperMatchesImage` with an absent image |
| 004.4 | `TestLocalContainerHelperMatchesImage` with an unusable ARM64 override |

Test path: `apps/backend/internal/agent/runtime/lifecycle/container_helper_platform_test.go`.

## E2E tests

`apps/web/e2e/tests/docker/docker-launch.spec.ts` in the `containers` project
covers the amd64 path. CI has no ARM64 Docker job, so the work order includes
one live launch on an ARM64 daemon.

## Work orders

- [x] [Task 01: Select the helper by image architecture](task-01-select-image-helper.md)

## Verification results

- The Go, Vitest and dry-run `make` checks failed on the unchanged code and pass
  with the change.
- `docker-launch.spec.ts` on an ARM64 Mac: 12 passed, 1 skipped. The container
  mounted the cached `linux/amd64` helper.
- One native ARM64 launch completed a turn. The container reported `aarch64`,
  and `agentctl` was an AArch64 ELF file running without an emulator.
- Earlier launch runs failed because of the local Docker VM setup, not the
  change. [Task 01](task-01-select-image-helper.md#results) records them.
- A review follow-up added Rosetta detection to the development targets and an
  override upgrade note. The `make` dry runs were repeated. The launch evidence
  predates that edit, which does not touch the launch path.
- CI still owns Go lint, the full lifecycle package and the other container
  specs, including Remote Docker.

## Risks

- `KANDEV_AGENTCTL_LINUX_AMD64_BINARY` or `KANDEV_AGENTCTL_LINUX_BINARY`
  pointing to an ARM64 helper no longer affects ARM64 images. Those users need
  `KANDEV_AGENTCTL_LINUX_ARM64_BINARY`.
- A standard bundle downloads the ARM64 helper on first use. An offline ARM64
  host that has only the amd64 helper cached fails until it can download.
- The amd64 E2E image runs with emulation on ARM64 hosts. The user-namespace
  spec is the most likely to behave differently there.
- [PR #6308](https://github.com/kdlbs/kandev/pull/6308) also edits
  `client.go` and `executors.md`. Expect a small merge conflict.
