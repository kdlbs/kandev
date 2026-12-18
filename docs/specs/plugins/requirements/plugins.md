---
status: draft
system: plugins
created: 2026-04-26
owners:
  - cfl
---
# Plugin System Requirements

## Overview

Kandev keeps growing external integrations and surface-specific behavior directly in the core codebase: source-control sync, issue-tracker browsing, notification providers, and planned channel types (Slack, Discord, Telegram, email). Each one adds platform-specific logic — API clients, webhook handlers, payload formatting, OAuth flows, secret management, and bespoke UI — to the Go backend and the SPA. This creates three problems:

## Requirements

### REQ-PLUGINS-PLUGINS-001: Plugin System

**Intent:** Kandev keeps growing external integrations and surface-specific behavior directly in the core codebase: source-control sync, issue-tracker browsing, notification providers, and planned channel types (Slack, Discord, Telegram, email). Each one adds platform-specific logic — API clients, webhook handlers, payload formatting, OAuth flows, secret management, and bespoke UI — to the Go backend and the SPA. This creates three problems:

#### Acceptance criteria

- **AC-PLUGINS-PLUGINS-001.1:** Plugin **backends** are **Go binaries** distributed inside a release tarball (per-platform executables) that kandev **spawns and supervises as subprocesses** via `hashicorp/go-plugin`, speaking a strict typed **gRPC protocol** (`kandev.plugin.v1`) over a unix domain socket (macOS/Linux) or loopback TCP with AutoMTLS (Windows). No in-process backend loading, no separately-managed operator process, no HTTP transport for the backend contract.
- **AC-PLUGINS-PLUGINS-001.2:** A plugin MAY additionally ship a **native frontend bundle** (`ui.bundle`) that kandev loads into the SPA to register native routes/nav/components (see "Frontend plugin runtime"). This is the one in-process surface; the backend stays out-of-process (but is now kandev-managed, not operator-managed).
- **AC-PLUGINS-PLUGINS-001.3:** A plugin manifest declares identity, runtime executables (per OS/arch), capabilities, declared webhooks and authenticated actions, repository-provider and reference-source ownership, config schema, and optional UI bundle.
- **AC-PLUGINS-PLUGINS-001.4:** Plugins SHALL receive events, expose proxied external webhook endpoints, and read/write a plugin-scoped KV state — all over gRPC.
- **AC-PLUGINS-PLUGINS-001.5:** Plugins are distributed as a checksum-verified release **tarball** (see [Plugin Package Integrity Requirements](package-integrity.md)) and installed either by **URL** (kandev downloads it) or by **manual upload** (multipart file). There is no manifest-paste registration step.
- **AC-PLUGINS-PLUGINS-001.6:** The Settings > Plugins install dialog SHALL show the primary Install action as busy while an install is in flight, including an animated loading indicator and an installing label, while keeping the action disabled until the pipeline settles.
- **AC-PLUGINS-PLUGINS-001.7:** Capability-based access control: a plugin can only call Host RPCs it declared in its manifest; undeclared capabilities are rejected with a gRPC `PermissionDenied` status.
- **AC-PLUGINS-PLUGINS-001.8:** **Kandev owns the plugin process lifecycle**: it extracts the package, spawns the binary, performs the go-plugin handshake, health-checks it (`Ping`), and restarts it on crash or health-check failure. Operators no longer run or manage plugin processes themselves. The remote/self-hosted tier (`base_url` registration of an operator-run process kandev never spawns) is removed; see "Out of scope".
- **AC-PLUGINS-PLUGINS-001.9:** For a capability that needs workspace approval, Kandev shall authorize the request only when the manifest declaration, the current installation/workspace approval, and immutable Human-reserved policy all allow it. The Host shall enforce this intersection. A missing or revoked approval shall fail closed.
- **AC-PLUGINS-PLUGINS-001.10:** Each Host writer shall define and atomically revalidate the target versions and domain preconditions that apply to its command. A changed precondition shall return a typed conflict without a partial side effect.
- **AC-PLUGINS-PLUGINS-001.11:** A plugin shall access Kandev domain data and commands only through documented capability-gated Host contracts. Global MCP, private REST, direct database access, shell access, and prompt or comment text shall not confer plugin authority.
- **AC-PLUGINS-PLUGINS-001.12:** When a required Host capability or result state is unknown or unsupported, the plugin shall receive a typed unsupported result and shall not fall back to a broader integration path.
- **AC-PLUGINS-PLUGINS-001.13:** Kandev shall provide a connection-bound way for a plugin to discover supported capability families and approved workspace scope. The context shall describe authority but shall not grant authority. A missing, stale, or revoked context shall not grant authority. The Host shall enforce current approval on every request.
- **AC-PLUGINS-PLUGINS-001.14:** When a package declares a stable
  `min_kandev_version`, installation on a stamped Stable or published npm Nightly
  host shall reject a minimum above the host's version without leaving an
  installed package version, persisted installation record, registry entry, or
  activated plugin. A Nightly is a prerelease below the Stable release with the
  same numeric core; it shall satisfy earlier Stable minimums. Manifest minimums
  shall retain their existing stable numeric grammar. Empty, development,
  git-describe, and unknown or malformed development host versions shall retain
  their compatibility-comparison exemption; independent manifest validation
  shall still apply.
- **AC-PLUGINS-PLUGINS-001.15:** When a plugin creates a task with launch
  profiles (`launch.agent_profile_id`, `launch.executor_profile_id`), Kandev
  shall reject a profile that does not exist with `InvalidArgument` before it
  creates a new task, whether or not the plugin asks to start an agent. An exact
  create retry shall resolve an existing task by external ID before it checks
  profile availability, so removal of a profile after task creation does not
  prevent recovery of the committed task. A task created without starting an
  agent shall keep those profiles for a later start. On a workflow start, a
  matching task-specific fixed-step profile, step profile, or workflow default
  takes precedence over the saved agent profile. Kandev shall use the saved
  agent profile when workflow policy selects no profile.
- **AC-PLUGINS-PLUGINS-001.16:** When Kandev serves a plugin's frontend bundle
  or UI asset, the response shall require the browser to revalidate before it
  reuses a cached copy, and an unchanged file shall revalidate without a body.
  A reinstall of the same plugin version shall therefore load the new files on
  the next page load.
- **AC-PLUGINS-PLUGINS-001.17:** When an authorized plugin creates a task with
  `project_id` through `CreateTask` or `CreateTaskExact`, Kandev shall persist
  the selected Office project and return its ID in the task. A plugin shall be
  able to create a root task in the project.
- **AC-PLUGINS-PLUGINS-001.18:** A create that specifies a project shall
  follow the authorization of its create method. Both methods require the
  manifest task-write capability. Exact create also requires the current
  task-write approval in the task workspace.
- **AC-PLUGINS-PLUGINS-001.19:** A new create shall reject a supplied empty
  project ID. Missing projects and projects in a different workspace shall
  return the same invalid-project result. Rejected project selection shall
  leave no task row, creation event, or launch.
- **AC-PLUGINS-PLUGINS-001.20:** When a plugin omits `project_id`, the existing
  create permissions, placement defaults, and parent project inheritance shall
  apply.
- **AC-PLUGINS-PLUGINS-001.21:** Exact creates shall include an explicit project
  in the request identity. Reuse of an idempotency key with a different project
  selection shall return a conflict. Retries shall recover the prior outcome,
  including requests without a project that predate this field. A committed
  task recovered by external identity shall retain its stored project.
- **AC-PLUGINS-PLUGINS-001.22:** For an authorized URL install, Kandev shall
  return the final result to the waiting client. This includes downloads that
  complete within their time limit and take longer than the server write
  timeout. If Kandev installs the package and activation fails, the result
  shall include the installed plugin record and an activation warning.
- **AC-PLUGINS-PLUGINS-001.23:** On desktop and mobile, Kandev shall supply
  `workspaceId: string` in `visible(context)` and the task panel component props.
  The value shall identify the displayed task's workspace even when a different
  workspace is active. Kandev shall defer both calls until it knows the workspace.
- **AC-PLUGINS-PLUGINS-001.24:** After Kandev reconciles a workspace transfer for
  an open task, it shall re-evaluate task panel visibility with the destination
  workspace ID without a page reload. A panel that stays visible shall receive
  the destination ID in its component props.
- **AC-PLUGINS-PLUGINS-001.25:** Existing plugin bundles shall keep their panel
  registrations, prior context and props fields, and saved panel identities.
  Plugins can continue to omit `visible`.

## System design

The migrated technical source is split into [part 1](../system-design/plugins-01.md), [part 2](../system-design/plugins-02.md), [part 3](../system-design/plugins-03.md), [part 4](../system-design/plugins-04.md).
