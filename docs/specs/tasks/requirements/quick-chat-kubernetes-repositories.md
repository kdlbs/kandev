---
status: draft
system: tasks
created: 2026-12-15
owners:
  - kandev
---

# Kubernetes repository context for Quick Chat

## Overview

Proposed amendment to [repository context](quick-chat-repository-context.md),
owned by tasks because creation identity and executor bindings must survive recovery.
This draft does not describe shipped behavior. On implementation, replace the
Worktree-only criterion AC-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002.4 and its
migrated isolation prose with the accepted behavior here, linking this extension.
Keep the existing repository ordering, branch selection, and opening-composer contracts.

## Requirements

### REQ-TASKS-QUICK-CHAT-KUBERNETES-001: Repository-backed Quick Chat on Kubernetes

**Intent:** Allow repository questions in a Kubernetes-only workspace without
changing source checkouts or moving an accepted conversation to another executor.

#### Acceptance criteria

- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.1:** For a new repository-backed ordinary Quick Chat, an explicit
  Kubernetes executor shall take precedence over the workspace default; without
  an explicit executor, a Kubernetes workspace default shall be honored.
  Existing Local, Worktree, and unset host selections shall retain isolated
  Worktree behavior. Other executor kinds shall retain existing new-chat behavior.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.2:** Without a profile choice, Kubernetes selection shall bind the sole profile usable by the
  requesting user before allocation. No usable profile or multiple usable
  profiles shall reject a new creation clearly without allocating a task/session
  or falling back to host execution. A missing or inaccessible selected
  executor shall reject the request before allocation. Other lookup failures
  shall remain retryable errors.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.3:** Same-creation retry and session resume shall retain the recorded
  executor/profile despite changed request fields, defaults, or profile inventory.
  A missing profile on an incomplete Kubernetes task without a session may be
  resolved once and saved before allocation. Unavailable or unauthorized recorded
  bindings shall fail safely without substituting another binding. Existing host
  conversations shall not migrate automatically.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.4:** One or multiple repository selections shall expose committed
  selected-branch content in the Kubernetes workspace through ordinary task
  preparation. A host source checkout and its dirty files shall remain unchanged.
  Remote preparation shall require cloneable repository identity and configured
  credentials; a local-only repository shall fail clearly without host fallback.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.5:** Creation acceptance, lost-response recovery, startup failure,
  restart/resume, and deletion shall retain the ordinary Quick Chat identity,
  payload delivery, permission, and resource lifecycle contracts. Repeated POST
  shall not allocate duplicate conversations or replay an opening message.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.6:** Before repository selection, desktop
  and phone shall explain that only committed branch content is included.
  Rejection shall keep the editable message, attachments and repository choices.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.7:** A host-only workspace shall need no
  destination control. Show the name of a single remote destination. When more
  than one destination is usable, offer a compact desktop menu and a phone
  bottom sheet. Show the selected destination and distinguish profiles by name.
  Prefer a compatible workspace default. Require a choice for ambiguous profiles.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.8:** When adding a repository would move
  execution from SSH, Sprites or another remote to the host, identify the
  change before Send. Offer to remove repository context. When host execution
  is disabled, prohibit the host choice and offer compatible destinations.
  With no destination, disable Send and offer removal or New Task. Preserve
  the draft. Removing the last repository restores ordinary chat behavior.
- **AC-TASKS-QUICK-CHAT-KUBERNETES-001.9:** Accept an explicit accessible profile
  belonging to the chosen Kubernetes executor even if several profiles exist.
  Reject stale, inaccessible or mismatched choices before allocation. Do not
  silently substitute a different destination after a choice or on replay.
  Existing clients that omit the profile retain the selection rules in .2.

## Exclusions

[Quick Chat setup and environment](quick-chat-setup-environment.md) replaces
the destination presentation in criteria .6 through .8.


Repository-free Quick Chat changes, configuration sessions, generalized remote
executor support, schema changes, credentials
provisioning, cluster deployment, and changes to shared-dev policy or settings.

## Implementation Plans

- [Focused package](../../../plans/quick-chat-kubernetes-repositories/plan.md)
