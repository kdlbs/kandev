---
status: active
system: executors
created: 2026-11-24
owners:
  - kandev
---

# Restrict control-plane execution

## Overview

Operators who deploy worker executors need to keep agent programs and interactive shells out of the backend process environment. The executor system owns placement admission. [Deployment request](https://github.com/kdlbs/kandev/issues/5478)

## Requirements

### REQ-EXECUTORS-HOST-001: Enforce worker-only execution

**Intent:** Protect backend credentials and state from agent processes on the backend host.

**User story:** As a deployment operator, I want to run tasks on configured workers while blocking local execution across all workspaces.

#### Acceptance criteria

- **AC-EXECUTORS-HOST-001.1:** With both lists empty, all previously available types remain available. The instance-wide disabled set includes every type disabled by deployment or by a saved administrator choice.
- **AC-EXECUTORS-HOST-001.2:** For every disabled executor type, manual and automatic starts, retries and resumes reject its placement before workspace preparation or process creation, through every entry point.
- **AC-EXECUTORS-HOST-001.3:** When Local is disabled, Worktree also becomes unavailable and startup probes, model discovery, helper agents, host shells and login terminals cannot execute locally, including background and recovery paths.
- **AC-EXECUTORS-HOST-001.4:** A configured worker can start and resume a task with its own agent and credentials when the backend has neither.
- **AC-EXECUTORS-HOST-001.5:** Activation stops Kandev-owned execution on newly disabled types, including host agents and shells when Local is disabled, and confirms termination before reporting active. Restart preserves profiles, workspace contents and task history.
- **AC-EXECUTORS-HOST-001.6:** Users can distinguish a deployment restriction from a missing installation or failed worker on desktop, phone and API clients.

- **AC-EXECUTORS-HOST-001.7:** An authorized administrator can preview, save and reverse instance restrictions on desktop and phone. Deployment locks and dependent restrictions show their source. Changes take effect without a restart and survive a restart. With authentication off, the single-user administrator can make the same changes. The editor appears under Settings > Executors > Executor policy and uses the executor type icons.
- **AC-EXECUTORS-HOST-001.8:** With authentication enabled, workspace roles, organization administrators in multi-tenant mode, task credentials and automation tokens cannot change either policy source. Concurrent edits cannot silently overwrite a newer revision.
- **AC-EXECUTORS-HOST-001.9:** Disabling Worktree alone leaves Local and host tools available. Disabling one worker type affects only that type. The full-width editor lists installed plugin providers individually. A provider restriction covers every profile owned by that provider, including after reinstall. The plugin-wide restriction applies to providers installed later. Re-enabling permits future starts without restarting stopped tasks.

## Out of scope

Remote replacements for host-only utilities, sandboxing workers, and restricting unrelated operating-system processes.
