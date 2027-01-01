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

### REQ-EXECUTORS-SPRITE-RUNTIME-002: Bound Go build resource use

**Intent:** Maintainers can choose conservative defaults for Go builds without relying on agent instructions or shell startup files.

#### Acceptance criteria

- **AC-EXECUTORS-SPRITE-RUNTIME-002.1:** A Sprite profile configured for Kandev Go builds shall pass the selected defaults to setup, initial agents, sibling sessions and resumed agents, including Go processes launched through package scripts and Make without login shells. Explicit overrides shall win. Unselected profiles and other executors shall keep their environments.

## Out of scope

Changing the organization's backend selection, moving disks, adding swap, requiring larger VMs or promising a hard process memory cap.

## Implementation plans

- [Remote environment setup review fixes](../../../plans/remote-environment-setup-review-fixes/plan.md)
