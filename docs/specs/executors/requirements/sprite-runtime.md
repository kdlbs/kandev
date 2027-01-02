---
status: active
system: executors
created: 2026-12-17
owners:
  - kandev
---

# Sprite runtime compatibility

## Overview

Executors owns the provider connection, helper installation and environment inherited by remote commands. [Remote continuity](../../platform/requirements/remote-executor-continuity.md) governs when work can resume.

## Requirements

### REQ-EXECUTORS-SPRITE-RUNTIME-001: Launch and connect across generations

**Intent:** A user can run a task on the generation chosen by the provider and reopen an older task without migrating its disk.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RUNTIME-001.1:** A newly allocated Sprite 2 shall accept the complete managed helper, credentials and selected files with their intended modes. Interrupted or corrupt transfers shall leave no partial executable or readable secrets. A failed transfer shall not start an agent.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.2:** Kandev shall deliver a prompt, stream its response, reconnect and complete a distinct follow-up through a private connection on a real Sprite 2. A retained Sprite 1 shall reconnect on its original backend without replacement. Both shall preserve modified and untracked files.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.3:** A token that can list a Sprite but cannot execute on it, or a required policy that cannot be applied, shall produce actionable failure without disclosing credentials, weakening the policy or treating the VM as deleted.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.4:** On either Sprite generation, a transient helper transfer failure shall retry within the launch budget after verified cleanup. A slow but progressing transfer shall use the available upload budget without an earlier general API deadline. Permanent failures, cancellation and uncertain cleanup shall stop transfer. If installation fails, desktop and phone users shall see the failed operation and safe reason after reload, without a misleading empty reply or unchecked history warning for a first launch with no prior delivery. Preserve genuine recovery warnings. Never expose provider output or secrets.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.5:** A fresh Sprite 1 shall accept the managed controller even when the provider assigns the uploaded file to the guest user. Before startup the installed executable shall match the supplied bytes and requested mode and belong to root. Failed verification shall preserve any previous executable and prevent startup.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.6:** When a Sprite launch uses a
  secret-store reference for its encrypted token, Kandev shall retain that
  reference on the task environment for the lifetime of its sandbox, even after
  the session's running row is removed. At destroy, resource-bound token
  metadata shall take precedence over cached tokens and the current executor
  profile token. If its recorded secret can no longer be resolved, Kandev shall
  try a cached token only for the same non-empty execution identity, then the
  current profile token marked as a fallback. The task environment shall not
  store a literal token or expose the secret reference through its API
  representation. A failed destroy shall discard any cached token, and an
  empty execution identity shall not share cached credentials with another
  resource.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.7:** Kandev shall treat a Sprite destroy as
  already complete only for a typed provider 404 or the exact provider error
  `sprite not found` received while using resource-bound token metadata. The
  same responses received while using the current profile fallback are
  ambiguous and shall preserve the environment record as a cleanup error,
  including when a recorded secret was unavailable and the profile token was
  used. Other errors, including generic text containing `not found`, shall
  also preserve the environment record.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.8:** Kandev shall not pass the account token
  of a Sprites profile to any process that it starts inside a sandbox. This
  covers scripts, the controller, agents, terminals and resumed sessions.
  Backend operations that need the token shall continue to work.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.9:** Requests to the provider shall not carry
  environment values, script text or file content in a URL or a command
  argument, on either Sprite generation.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.10:** When a first launch fails after the
  provider created or possibly created the sandbox, Kandev shall delete it. When
  deletion cannot be confirmed, the failed launch shall name the sandbox that
  remains. A failed reconnect shall keep the existing sandbox.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.11:** When a credential setup script fails,
  the agent shall start, and the credentials step shall show a warning that names
  the provider and contains no credential value.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.12:** An agent in a Sprite shall be able to
  read the instruction files that Kandev uploads for it. This includes a sandbox
  that an earlier Kandev version created.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.13:** In a Sprite, an npm-distributed agent
  shall start with the Node.js that the sandbox provides outside the workspace.
  An untrusted, invalid or incompatible toolchain configuration in the repository
  shall not prevent the start. Kandev shall not trust that configuration. When
  Kandev cannot find that Node.js or a Node.js executable in the package, the
  agent starts with its unchanged command and startup diagnostics apply. A retained
  sandbox gets this behavior only after its agent controller is upgraded.
- **AC-EXECUTORS-SPRITE-RUNTIME-001.14:** Starting an agent this way shall not
  change which tools its commands find. Commands that the agent runs shall get the
  same `PATH` as the agent environment that Kandev composed, so a version that the
  repository selects still applies to them. Agents without a pinned package version
  are excepted.

### REQ-EXECUTORS-SPRITE-RUNTIME-002: Bound Go build resource use

**Intent:** Maintainers can choose conservative defaults for Go builds without relying on agent instructions or shell startup files.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RUNTIME-002.1:** A Sprite profile configured for Kandev Go builds shall pass the selected defaults to setup, initial agents, sibling sessions and resumed agents, including Go processes launched through package scripts and Make without login shells. Explicit overrides shall win. Unselected profiles and other executors shall keep their environments.

### REQ-EXECUTORS-SPRITE-RUNTIME-003: Manage sandboxes safely

**Intent:** A user can see and remove Kandev sandboxes without losing work by accident.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RUNTIME-003.1:** The profile shall list every Kandev
  sandbox of the selected token, whatever their number. Each shall show whether a
  task in this Kandev installation uses it, without showing which task.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.2:** Destroying one or all sandboxes shall ask
  for confirmation first. The confirmation shall state how many are used by a
  task and that files without a pushed commit are lost.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.3:** Destroy shall remove only the sandboxes
  that the user confirmed. Kandev shall refuse a name that is not a Kandev
  sandbox name.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.4:** When some sandboxes cannot be destroyed,
  they shall stay in the list, each with a safe reason, and the user shall be able
  to try again.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.5:** Testing a token shall check that it can
  list, create, run a command in and delete a sandbox. The result shall show each
  step. If the temporary sandbox cannot be deleted, the result shall name it.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.6:** The list shall state that stopping an
  agent keeps its sandbox, and that archiving or deleting the task removes it.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.7:** Desktop and phone users shall have the
  same information and actions, without page-level horizontal overflow and with
  phone touch targets of at least 44 pixels.
- **AC-EXECUTORS-SPRITE-RUNTIME-003.8:** When the list cannot be loaded, the
  profile shall say so, keep the token state it knows, and let the user try again
  without reloading the app.

## Out of scope

Changing the organization's backend selection, moving disks, adding swap, requiring larger VMs or promising a hard process memory cap.

## Implementation plans

- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
- [Sprites hardening](../../../plans/sprites-hardening/plan.md)
- [Sprites agent Node.js](../../../plans/sprites-agent-node/plan.md)
