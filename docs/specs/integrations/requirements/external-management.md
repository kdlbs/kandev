---
status: active
system: integrations
created: 2026-12-06
owners:
  - kandev
---

# External management requirements

## Overview

A user can delegate Kandev management to an application outside Kandev.
One credential can cover the workspaces and actions the user selects.
Integrations owns this delegation and the public client contract. Auth owns
account and workspace authorization. Each managed resource retains its
owning system's operation and lifecycle.

The [external agent access requirements](external-agent-access.md) define
the original single-workspace discovery and submission levels. This
capability adds broader workspace selection and management actions to the
same external API.

## Requirements

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001: Delegated access

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1:** A signed-in user can name a
  token and choose one workspace, a set of workspaces, or **All workspaces I
  can access**. The all-workspaces choice follows the account's current
  access, including workspaces created or shared after issuance.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.2:** The user chooses workspace
  reach and access independently. The existing read and submit levels remain
  available. **Manage Kandev** offers grants for tasks, sessions and
  questions, workspace configuration and workflows, and agent profiles.
  The user can choose the management grants the client needs. **Configure
  agent execution** and **Permanent deletion** require separate opt-ins
  alongside the applicable management grants. Both are off in the preset.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.3:** Discovery lists only
  workspaces the token can reach and describes the actions available to the
  caller there. A mutation requires the issued grant and the account's
  current permissions on every affected resource. Losing membership or an
  applicable role changes access on the next request. When every granted
  management write becomes unavailable, discovery reports an empty write
  set and the account list shows read-only access if reads remain. An
  inaccessible resource has the same response as a missing one.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.4:** Authentication, issuance,
  expiry, and revocation follow the existing external token lifecycle. To
  rotate a token, issue a replacement, verify it in the client, and revoke
  the old token. An existing single-workspace token retains its access.
  A previous release can use its existing personal tokens after a
  rollback with the upgraded database.
  A management grant applies only to the external HTTP API. Instance
  operators need a current tenant membership to issue and use it. Their
  permissions come from that membership and the relevant workspace scopes.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.5:** In Account > API Tokens, a
  user can issue, copy, inspect, and revoke the token on desktop and phone.
  The form selects available base actions for the chosen reach, explains
  unavailable actions, and identifies
  installation-wide profile authority. It explains that execution settings
  can allow commands to run on the Kandev host when a local executor is
  used. It also names the resources covered by permanent deletion. The list
  shows scope, grants, expiry, and current access without revealing
  inaccessible workspace names. Keep the form open while creation is
  pending. Show a failed revoke on its row. Closing the result clears the one-time
  secret.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6:** The retained backend logs
  let an operator attribute an accepted external mutation to its token,
  issuing account, operation, and resource IDs. Diagnostics exclude
  credentials and request content.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-002: Task management

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.1:** A task manager can list
  active and archived tasks, edit them, move them between workflow steps,
  transfer them between eligible workspaces, and archive or restore them.
  Transfers require access to both workspaces. Each change applies the
  configured Kanban or Office task rules.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.2:** A task manager with the
  permanent deletion grant can inspect and delete a task or an allowed
  task tree. Deletion requires the current cleanup preview and honors
  the existing protections for task hierarchy and workspace changes.
  A stale preview fails before deletion. A client can tell whether a
  delete committed or still has pending cleanup.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-003: Sessions and questions

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.1:** A session manager can list
  task sessions, request a supported start or resume, send a follow-up to
  a session, and stop it. A response distinguishes accepted or queued work
  from observed execution. A retry of an accepted follow-up does not add
  another message.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.2:** A session manager can list
  pending agent questions across accessible workspaces or within one of
  them. Each result identifies the workspace, task, session, and question
  bundle and includes the information needed to answer.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.3:** A session manager can answer
  or reject an accessible active clarification bundle. If another caller
  resolves it first, the caller receives the recorded outcome. Kandev
  delivers the winning answer and resumes work through the existing
  clarification lifecycle.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-004: Workspace and workflow configuration

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.1:** A workspace manager can
  read and edit workspaces it can manage. A token with all-workspace reach
  can create a workspace under the account's ordinary creation rules and
  discover it afterward. A token with the permanent deletion grant can
  delete a workspace within its selected set or all-workspaces reach when
  the account can manage it. The workspace name confirmation and cleanup
  behavior apply.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.2:** A workspace manager can
  list, create, and edit workflows and steps. Changes to execution
  defaults, step order, agent selection, or workflow automation require
  the execution configuration grant. Removing workflows and steps
  requires the permanent deletion grant. Existing restrictions on
  system-managed workflows and step references apply.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.3:** When a workspace or workflow
  PATCH supplies an observed update timestamp, a stale timestamp returns
  the native version conflict. Step edits and reorders use the normal
  workflow settings behavior, where the last accepted write determines
  the value. The caller can re-read the configuration before retrying.
  A step edit requires a complete view of the existing task targets.
  A missing or inaccessible target blocks the edit and preserves the
  stored step.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005: Agent profiles

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.1:** An agent profile manager
  can discover agents, list profiles, and create or edit profiles using
  native configuration rules. Permanent deletion requires its own grant.
  Installation-wide profiles require the account's organization
  configuration authority. Office profiles require reach to their
  workspace and its native configuration authority.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.2:** Profile operations validate
  the supported provider, model, tools, and references and honor in-use
  deletion checks. Execution-affecting profile settings require the
  execution configuration grant. Basic profile creation uses the
  configured defaults and basic profile edits preserve those settings.
  Responses expose usable configuration and references with credential
  values redacted.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006: External clients

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.1:** Any application with HTTPS
  access can use the same bearer token and operations. A client can
  discover its permissions with no provider account or integration
  registration. The token name is a user-chosen label.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.2:** The release's
  `kandev remote` commands can perform the management operations with the
  existing origin and token settings. Output uses the established JSON and
  error contracts. The CLI honors the existing credential redaction and
  redirect behavior.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.3:** The portable skill, public
  guide, and release OpenAPI file describe the same management operations,
  grants, permission failures, and retry outcomes. The public guide
  describes proxy rate limits for writes on the existing external HTTPS
  prefix.

### REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-007: Reconcile shared execution settings

- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.1:** An authorized token can
  create, inspect and edit a global profile with nonsecret environment
  literals, secret references or workspace inputs, and a supported provider
  key reference or workspace input. Reads identify saved sources and
  server-issued slots. Editing the same input preserves its identity.
  Changing its recipient follows native replacement rules.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.2:** A workspace manager can
  list, create, read and edit MCP definitions including connection settings,
  enabled state and secret bindings, and read and replace the workspace's
  direct profile selections. Updates retain resource IDs. Stale revisions
  or selection snapshots fail without overwriting newer changes.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.3:** A client can compare saved
  nonsecret settings and authorized references without writing. Denied or
  unavailable configuration is distinguishable from an empty collection.
  No response or diagnostic discloses credential values.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.4:** Changes require the relevant
  management and execution grants, current account authority and native
  resource, executor and secret checks. A known ID confers no authority.
  Saving settings neither starts work nor activates schedules.
- **AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-007.5:** Two workspaces can bind
  different provider keys to one Codex ACP profile and select separate
  MCP definitions referencing one permitted Org-owned secret. A member
  without a personal key or repository can explicitly run a task in each
  on the shared Kubernetes executor using only that workspace's bindings.

[Shared execution settings plan](../../../plans/external-execution-settings/plan.md)

## Scope boundary

This package covers application management of tasks, sessions, ordinary
agent clarifications, workspaces, workflows, agent profiles and workspace MCP configuration. Browser
credential administration, provider-native human approvals, autopilot
parent-only answers, and direct terminal or file access use their existing
authority and product surfaces. Additional settings operations can enter
the external API through explicit contracts for their owning systems.

[Implementation plan](../../../plans/external-management/plan.md)
