---
status: draft
system: integrations
created: 2026-12-04
owners:
  - kandev
---

# External agent access requirements

## Overview

A user can give an agent outside Kandev a skill, an HTTPS URL, and a token. The
agent can discover work and submit tasks through ordinary HTTP requests.
Integrations owns this client contract. Auth owns user identity and workspace
access. Tasks owns task creation and execution.

An **external agent token** delegates a subset of a user's permissions to one
workspace. The access levels are Read only, Submit tasks, and Submit tasks and
request launch. Each level includes the actions in the preceding levels.

## Requirements

### REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001: Workspace delegation

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.1:** A signed-in user can issue a
  named token for one accessible workspace and select an access level they hold.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.2:** Kandev shows the token once.
  Tokens default to 30 days after issuance. The account can list each token's
  granted access, expiration, and workspace availability and revoke any token.
  The user can issue a replacement before the current token expires.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.3:** The external API accepts only
  an active external agent token. It requires enabled Kandev authentication
  and completed account setup. Before then, the external routes return 404.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.4:** Revoked or expired tokens and
  tokens from disabled accounts fail on the next request. Workspace removal
  and permission changes take effect on the next request.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.5:** The token grants access
  only to the external API. Browser, regular HTTP, WebSocket, MCP, Office
  runtime, and token management routes reject it as a credential.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.6:** A user can select the
  workspace and access level, create and copy a token, and revoke it on
  desktop and phone. Closing the creation flow clears the displayed secret.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.7:** With authentication disabled,
  a direct visit to API Tokens shows how to enable authentication. During
  setup, the same visit opens the account setup wizard.

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-001.8:** Both single-workspace and
  extended grants shall support the [account expiration choices](../../auth/requirements/auth.md#requirements).
  Omission retains 30 days. Only explicit selection may remove automatic
  expiration. Invalid durations shall issue no token. No expiration shall
  leave revocation and live permission checks in force.

### REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002: Discovery and task status

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.1:** Workspace discovery
  returns the selected workspace while it is accessible. An inaccessible or
  deleted workspace returns an empty list.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.2:** An agent can read
  workspace task options, including the agents and profiles, workflows, and
  repositories it can select. It can discover the projects for Office task creation.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-002.3:** An agent can page through
  active tasks in a deterministic order for a given set of tasks. It can read
  a task's current status by ID. An absent task and a task outside the selected
  workspace produce the same result.

### REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003: Task submission

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.1:** An agent with create access
  can submit a task to a Kanban workflow or Office project in its workspace.
  Kandev applies the destination's normal task creation rules.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.2:** Task submission can trigger
  the destination's configured workflow or Office automation with either
  submission access level. An explicit Kanban launch at creation requires the
  higher access level, current permission to start a session, and an eligible
  profile. The token form explains that submitted tasks can trigger automation.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.3:** A retry with the same
  external ID and current submission access returns the existing task and its
  creation outcome, even when other fields are omitted or differ. Concurrent
  requests with that ID create at most one task. A replay neither changes it
  nor adds another launch request.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.4:** Kandev rejects a write that
  exceeds the token's access or the user's current permissions before task
  creation or launch. References to another workspace reveal no resource data.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-003.5:** After token revocation or
  expiry, a retry returns 401. Loss of submission permission returns 403 when
  the workspace remains visible. Loss of workspace access returns 404.

### REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004: Portable onboarding

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.1:** A downloadable skill
  describes discovery, task creation, status checks, and safe retries. An agent
  with HTTP access can follow it with a standard HTTP client and a bearer token.
  The operator can obtain a bundle that matches the installed Stable release
  or get the matching skill files for an npm Nightly.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.2:** All supported agent routes
  share one versioned prefix. A self-hosted operator can publish just that
  prefix over HTTPS and protect it with a machine policy at the proxy.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-004.3:** Each release has a downloadable
  OpenAPI document from the same source revision as its API. The document
  describes the operations, bearer authentication, request fields, responses,
  and errors of that release.

### REQ-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005: Remote command-line client

- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.1:** The shipped `kandev remote`
  command uses an explicit HTTPS URL and external agent token. It sends its
  requests to that instance without starting a local Kandev process.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.2:** A caller can use the CLI to
  discover workspaces, agents, profiles, and task choices. It can list, read,
  and create tasks with the same permissions as the HTTP API.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.3:** A successful HTTP command
  returns one JSON result. A failure returns a nonzero exit code and a
  diagnostic on stderr that excludes credentials.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.4:** The CLI can print its
  release's OpenAPI file offline. The result matches the published file.
- **AC-INTEGRATIONS-EXTERNAL-AGENT-ACCESS-005.5:** A caller can provide
  Cloudflare Access service credentials alongside its Kandev token when
  the target hostname requires them.

## Scope limits

The original single-workspace access levels cover task discovery, creation,
and status. [External management](external-management.md) defines additional
workspace choices and separately granted task, session, and configuration
operations. Terminal and file access and credential management use their
existing surfaces.

## Implementation plan

[External agent access](../../../plans/external-agent-access/plan.md)
