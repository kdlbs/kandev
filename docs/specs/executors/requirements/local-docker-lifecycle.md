---
status: active
system: executors
created: 2026-12-13
owners:
  - kandev
---

# Local Docker container lifecycle

## Overview

A Local Docker container can hold the only copy of unpushed work. Multiple
sessions can use the same container. The executor owns container lifetime
even when a task or session requests cleanup.

## Requirements

### REQ-EXECUTORS-LOCAL-DOCKER-001: Failed launch isolation

- **AC-EXECUTORS-LOCAL-DOCKER-001.1:** When a launch attaches to an existing
  container and then fails, the container shall remain running with its files,
  workspace binding and recovery information intact. Every other live session
  using it shall continue uninterrupted. This includes a first launch into
  an inherited workspace, a resume and a failed concurrent attachment.
- **AC-EXECUTORS-LOCAL-DOCKER-001.2:** A failed attempt shall release only
  resources it owns. An unconfirmed agent stop shall remain retryable without
  shutting down the attached container or discarding another session's claims.
- **AC-EXECUTORS-LOCAL-DOCKER-001.3:** A launch that created a new container
  and fails before handing it off shall still reclaim its allocation. Authorized
  terminal cleanup of an owned container shall remain available.
- **AC-EXECUTORS-LOCAL-DOCKER-001.4:** After a launch hands a new container to
  the task environment and requests the agent start, a failed or cancelled
  start shall leave that container and its files in place. A later retry in
  the same session shall attach to the same container.

### REQ-EXECUTORS-LOCAL-DOCKER-002: Stale execution cleanup

- **AC-EXECUTORS-LOCAL-DOCKER-002.1:** When the configured daemon confirms the
  exact stale container is absent, failure to contact its project MCP helper
  shall no longer block retirement of that execution. Cleanup shall preserve
  unrelated sessions, successor executions and durable workspace data.
- **AC-EXECUTORS-LOCAL-DOCKER-002.2:** If helper cleanup fails and the container
  exists, its identity is uncertain or the daemon cannot confirm absence,
  cleanup shall report a retryable failure and retain tracking. A disconnected
  helper alone shall never establish container loss.

### REQ-EXECUTORS-LOCAL-DOCKER-003: Task removal after an unclean backend exit

- **AC-EXECUTORS-LOCAL-DOCKER-003.1:** When the backend ended without its
  shutdown path, deleting or archiving a task shall still remove the container
  that only this task uses, without the user opening the task first. A failed
  removal shall stay retryable and keep its recovery information.
- **AC-EXECUTORS-LOCAL-DOCKER-003.2:** When another task owns the environment,
  at least one active session of another task uses it, or either cannot be
  determined, removing the task shall leave the container and its files intact and shall
  not report the runtime as stopped.
- **AC-EXECUTORS-LOCAL-DOCKER-003.3:** A stop that does not remove the whole
  task shall not report an untracked active execution as stopped.

### REQ-EXECUTORS-LOCAL-DOCKER-004: Container helper architecture

- **AC-EXECUTORS-LOCAL-DOCKER-004.1:** When a new container uses an ARM64 agent
  image on an ARM64 daemon, the task shall start with the Linux/arm64 helper
  and without CPU emulation. This includes a Kandev development build on an
  ARM64 host.
- **AC-EXECUTORS-LOCAL-DOCKER-004.2:** When the image reports another
  architecture or none, the container shall use the Linux/amd64 helper. The
  daemon's own architecture shall not change this choice.
- **AC-EXECUTORS-LOCAL-DOCKER-004.3:** When the image is not present on the
  daemon, the launch shall fail with an error that names the missing image. It
  shall neither create a container nor download a helper.
- **AC-EXECUTORS-LOCAL-DOCKER-004.4:** When the selected helper is unavailable,
  the launch shall fail with an error that identifies its platform. It shall
  not substitute a helper for another architecture.

### REQ-EXECUTORS-LOCAL-DOCKER-005: Orphaned processes

- **AC-EXECUTORS-LOCAL-DOCKER-005.1:** When a process in a new Local Docker or
  Remote Docker container ends after its parent has exited, it shall be reaped.
  It shall not count against the container's process limit any longer.

## Out of scope

[Workspace selection](../../tasks/requirements/mcp-workspace-mode.md),
[attachment eligibility](../../tasks/requirements/additional-session-workspace-reuse.md),
restoring deleted files, and creating a replacement for a missing environment.
Retiring a stale execution does not guarantee that its workspace can resume.
