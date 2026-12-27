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

## Out of scope

[Workspace selection](../../tasks/requirements/mcp-workspace-mode.md),
[attachment eligibility](../../tasks/requirements/additional-session-workspace-reuse.md),
restoring deleted files, and creating a replacement for a missing environment.
Retiring a stale execution does not guarantee that its workspace can resume.
