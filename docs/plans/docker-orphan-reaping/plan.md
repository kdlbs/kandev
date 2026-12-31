---
created: 2026-12-31
status: done
requirements:
  - REQ-EXECUTORS-LOCAL-DOCKER-005
system_design:
  - ../../specs/executors/system-design/local-docker-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Reap orphaned processes in Docker task containers

## Overview

[Issue #6529](https://github.com/kdlbs/kandev/issues/6529): finished processes
whose parent has exited stay as zombies in Local Docker and Remote Docker
containers until the process limit is reached. One work order starts these
containers with the daemon's init process.

## Root cause

The bootstrap script in `buildContainerEntrypoint` ends with
`exec /usr/local/bin/agentctl`, so `agentctl` is the container's first process
and inherits every orphan. It only waits for processes it started.
`buildHostConfig` does not set `HostConfig.Init`, so nothing reaps the rest.

## Evidence

A temporary probe ran the real `agentctl` with Docker 26.1.5 on linux/amd64. It
created five orphans in each `kandev-agent:e2e` container:

| Container | First process | Zombies | `docker stop` |
| --- | --- | --- | --- |
| Without init | `agentctl` | 5 | about 120 ms, exit 0 |
| With `--init` | `docker-init` | 0 | about 120 ms, exit 0 |

On an Alpine image the init started and returned the exit status of its child.
The dynamically linked development `agentctl` cannot run there, so orphan
reaping on Alpine was not measured. The probe containers were removed.

The issue's author reports the same result through the Podman 5.4.2 Docker API:
20 of 20 orphans remain without an init and 0 with one.

Source review found no code that needs `agentctl` to be the first process:

- The workload probe excludes all ancestors of the agent and finds reparented
  workloads by session ID.
- `CleanupOrphanedCodeServers` treats a parent PID of 1 as orphaned. With an
  init, live children of `agentctl` no longer match that condition.

## Scope

### In scope

- An init process for every container that `buildHostConfig` configures.
- Unit and container E2E regressions, and the public executor documentation.

### Out of scope

- Kubernetes, SSH, Sprites and plugin executors.
- Changing existing containers, a profile setting and a fallback without init.
- A reaping loop in `agentctl`.

Publication is deferred to the assigned PR step.

## Technical approach

Reuse the issue's patch and credit its author, `n0vedad`, in the commit and PR.
Set `Init` to true in `buildHostConfig` in
`apps/backend/internal/agent/docker/client.go`. `CreateContainer` and
`CreateContainerInteractive` both use it, and Local Docker and Remote Docker
share the client.

This is the simplest sufficient solution: one field, no new dependency and no
setting. The patch applies cleanly to this branch. Its specification changes are
already in this package, so apply only the code, test and public doc changes.

## Tests

| Criterion | Evidence |
| --- | --- |
| 005.1 | `TestBuildHostConfig_RunsAnInit` in `apps/backend/internal/agent/docker/client_test.go` |

## E2E tests

| Criterion | Evidence |
| --- | --- |
| 005.1 | `reaps processes whose parent has exited` in `apps/web/e2e/tests/docker/docker-launch.spec.ts`, `containers` project |

CI runs the rest of the `containers` project, including Remote Docker.

## Work orders

- [x] [Task 01: Start Docker containers with an init](task-01-container-init.md)

## Verification results

- `host-config-init`: the targeted regression failed before the production change because `Init` was nil. The full Docker package test passed after the change, and `gofmt -l` printed no files.
- `orphans-reaped`: `pnpm e2e:run --project containers tests/docker/docker-launch.spec.ts` exited 0 with 13 passed and one skipped. The new orphan reaping test passed; the skipped existing case is `recovers from an externally removed container by launching a fresh one`.
- After review, the orphan test now proves adoption by the first process before release. The same file passed again: 13 passed, one skipped. Its script leaves 5 of 5 orphans in a container without an init.
- `remote-docker-task.spec.ts` in the `containers` project: 4 passed. It has no orphan check.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py --all`, and `git diff --check` all passed.
- After the rebase onto `main` 7bf0bb7c590f, `pnpm install --frozen-lockfile`, the full Docker package test and all of `docker-launch.spec.ts` with a full build passed again: 13 passed, one skipped.
- After the review corrections to the public documentation, both passed again with the same counts. An earlier `--no-build` run failed because its binaries were built before the last commit.
- After the rebase onto `main` 7b18c55be1e4, both passed again with the same counts. The first browser run had two port clashes with a Kandev instance on the same machine; the rerun used another port offset.

## Risks

- A daemon host without an init program can no longer start new task containers.
  Docker Engine normally includes `docker-init`; Podman needs `catatonit`. The
  public documentation names both. This failure was not tested.
- Existing containers keep their original init setting. Those created without an
  init keep collecting zombies until the environment is reset.
- Remote Docker has no separate orphan test. It shares `buildHostConfig`.
