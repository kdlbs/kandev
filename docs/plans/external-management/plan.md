---
created: 2026-12-06
status: implemented
requirements:
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-001
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-002
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-003
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-004
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-005
  - REQ-INTEGRATIONS-EXTERNAL-MANAGEMENT-006
system_design:
  - ../../specs/integrations/system-design/external-management.md
legacy_specs: []
---

# External management implementation plan

## Overview

Extend the external HTTP API so an application can manage Kandev with one
credential. Deliver delegation and discovery first. Add the operation
families on that boundary, then complete onboarding, CLI coverage, and
release documentation. Read the
[requirements](../../specs/integrations/requirements/external-management.md),
[system design](../../specs/integrations/system-design/external-management.md),
and [delegation ADR](../../decisions/2026-12-06-external-management-delegation.md).

Start implementation from a revision that contains the
[original external access package](../external-agent-access/plan.md) and its
release tooling. Its work orders record the prior implementation. This
package carries its own verification and delivery status.

## Scope

### In scope

- Single, selected, and all-accessible workspace reach with independently
  selected task, session, workspace, and profile grants. Execution settings
  and permanent deletion use explicit additional opt-ins.
- Task edit, move, transfer, archive, restore, inspection, and deletion.
- Session discovery and control, follow-up, and question discovery and
  resolution across the caller's reachable workspaces.
- Workspace, workflow, step, and agent profile management through the
  owning services for Kanban and Office.
- Token settings on desktop and phone, the generated contract and client,
  remote CLI commands, and the release-matched skill and public guide.

### Out of scope

- New product-specific client integrations or credential transports.
- Browser credential administration, terminal and file access, and
  new authority over provider approval or autopilot parent questions.
- New task, workflow, session, or agent lifecycle engines.

## Technical approach

- Extend `auth.Service.MintExternalAgentToken`,
  `ResolveExternalAgentToken`, and `authn.ExternalAgentBinding` with
  an extended grant. Persist it alongside the opaque token digest in
  a transaction. Use current workspace and organization authorization
  before discovery and operation admission.
- Expand the generated `apiv1` contract one domain at a time. Mount the
  existing bearer gate once. Reuse task lifecycle and preflight, external
  follow-up admission, the clarification resolver, workflow services, and
  agent settings. Retain the current auth context in cleanup and dispatch.
- Reuse Account > API Tokens for issuance. Keep the existing npm launcher
  shim alongside `kandev remote`. Use the release packager to distribute
  the updated schema and skill together.

| Consumer | Transport and identity | Expected result and evidence |
| --- | --- | --- |
| Standard HTTP client | HTTPS and existing external bearer | Discovery and mutations pass with the same grant regardless of client name or user-agent. The production route fixture tests two clients. |
| Native or npm CLI | Generated HTTPS client and the same bearer | Documented commands map to the same routes. The CLI fixture covers requests, JSON, conflicts, and redaction. |
| Older external client | Original one-workspace token | Existing operations retain their wire shape and permissions. Compatibility fixtures replay the original calls. |
| Reverse proxy | Existing external prefix, optional Cloudflare headers | The transport preserves the bearer and applies the same checks. Local HTTPS fixture and published guide cover the route. |

## ASCII UI preview

**UI-01. Issue a management token.** From Account > API Tokens, choose New
token and External agent. These drawings show an explicit switch to all
workspaces and management. The initial selector values are one workspace
and Read only.

Desktop dialog

```text
+----------------------------------------------------+
| Create API token                                   |
| Type                [ External agent             v ]|
| Name                [ Release assistant          ] |
| Workspace access    [ All workspaces I can access v]|
| Includes workspaces you gain access to later.      |
| Access              [ Manage Kandev              v ]|
| [x] Tasks              [x] Sessions and questions |
| [x] Workspaces and workflows   [x] Agent profiles  |
| [ ] Configure agent execution                     |
| [ ] Permanent deletion                            |
| Submitting tasks can trigger automation.           |
| Expires in 30 days                                 |
|                                [Cancel] [Create]   |
+----------------------------------------------------+
```

Phone inset drawer

```text
 +--------------------------------+
 | Create API token               |
 | Type [ External agent       v ]|
 | Name [ Release assistant     ] |
 | Workspace access              |
 | [ All workspaces I can access ]|
 | Includes future access.        |
 | Access [ Manage Kandev      v ]|
 | [x] Tasks                      |
 | [x] Sessions and questions     |
 | [x] Workspaces and workflows    |
 | [x] Agent profiles             |
 | [ ] Configure agent execution |
 | [ ] Permanent deletion        |
 | Submitting can run automation. |
 | Expires in 30 days             |
 |--------------------------------|
 | [Cancel]              [Create] |
 +--------------------------------+
```

Use the current inset token drawer and mobile picker. The header and
safe-area action footer surround one scrolling form. In the selected-set
state, replace the all-workspace description with the multi-select and
selection count. Show the empty selection and scope error next to the
workspace choice. Identify installation-wide profile authority beside the
agent profile grant when it applies. Below the opt-ins, show their scope
and consequences. Explain that configured agents can run commands on the
Kandev host with a local executor. Explain which resources the token can
permanently delete. Keep the draft after errors. The boxes show hierarchy
and state, with copy and spacing illustrative.

**UI-02. Copy and manage an issued token.** The one-time result replaces
the form on desktop and phone. Copy and Done stay in reach. After Done,
the Account list shows the label, workspace scope, management actions,
validity, and Revoke. Show Read-only access if all mutation permissions
were lost and read access remains. For an unavailable workspace, show a
generic unavailable count and keep the action available.

```text
 Token created
 Shown once
 [ token value              ] [Copy]
                              [Done]

 Release assistant
 All workspaces I can access
 Manage Kandev | Expires <date>             [Revoke]
```

On phone, metadata wraps above Revoke. Check keyboard focus, a 44 px
phone and coarse-pointer target, narrow fine-pointer layout, and secret
clearance on close. The disabled and setup paths retain their existing
enablement message and wizard. UI-01 and UI-02 cover AC-001.1, AC-001.2,
AC-001.4, and AC-001.5 in the requirement mapping below.

## Tests

Test names below identify the evidence to add or extend. Record exact
results in the work orders.

| Acceptance criteria | Evidence |
| --- | --- |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1` to `.4` | `internal/backendapp/external_management_api_test.go`, `TestExternalManagementGrants`, `TestExternalManagementAuthorization`, and `TestExternalManagementPermissionLoss`. `internal/auth/store/external_agent_grants_test.go`, `TestExternalAgentGrantStore`, with the explicit-tag upgrade matrix. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.5` | `api-tokens-external.test.tsx`, management grant creation, validation, and list cases. UI-01 and UI-02 in desktop and phone E2E below. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.6` | `TestExternalManagementAudit` and route-fixture assertions that admission logs omit sensitive values. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.1` and `.2` | `internal/backendapp/external_management_tasks_test.go`, `TestExternalManagementTaskLifecycle` and `TestExternalManagementTaskDelete`. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-003.1` to `.3` | `internal/backendapp/external_management_sessions_test.go`, `TestExternalManagementSessions` and `TestExternalManagementQuestions`. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.1` to `.3` | `internal/backendapp/external_management_workspaces_test.go`, `TestExternalManagementWorkspaces` and `TestExternalManagementWorkflows`. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-005.1` and `.2` | `internal/backendapp/external_management_profiles_test.go`, `TestExternalManagementProfiles`. |
| `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-006.1` to `.3` | Production route and OpenAPI conformance fixtures, `internal/launcher/remote/remote_test.go` cases under `TestRemoteCLIManagement*`, document validation, and the release asset fixture. |

## E2E tests

| Recorded scenario | Spec and project | Acceptance evidence |
| --- | --- | --- |
| Issue an all-workspace token, discover two workspaces over HTTPS, and archive and restore a task with both opt-ins off. Revoke the token. | `tests/auth/external-management.spec.ts`, `auth` | `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1` to `.5`, `002.1`, `006.1` |
| Issue a selected-workspace grant from the phone drawer, copy it once, check reach, and revoke it. Check both opt-ins, the host execution copy, and footer sizing in the same phone flow. | `tests/auth/mobile-external-management.spec.ts`, `mobile-chrome` | `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-001.1` to `.5` |
| Resolve a seeded pending question and inspect task deletion from a remote client. | Production-route integration harness with real services and recorded launch/cleanup boundaries | `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-002.2`, `003.1` to `.3` |
| Create a profile, configure it on a workflow step, and check both privilege gates and the resulting native configuration. | Production-route profile fixture composed with the workflow routes | `AC-INTEGRATIONS-EXTERNAL-MANAGEMENT-004.2`, `005.1`, `005.2` |

## Work orders

The API work orders share the schema and generated Go package. Merge
their OpenAPI changes in order from 01 through 05. Work order 06 uses
the mint/list contract from 01 and the task routes from 02 for its E2E.
It can run alongside 03–05. Work order 07 starts after the API and settings
changes are available. Regenerate the shared client after the backend
branches merge and before checking the CLI.

- [x] [Task 01. Grant issuance and discovery](task-01-grants-and-discovery.md)
- [x] [Task 02. Task management](task-02-task-management.md)
- [x] [Task 03. Sessions and questions](task-03-sessions-and-questions.md)
- [x] [Task 04. Workspaces and workflows](task-04-workspaces-and-workflows.md)
- [x] [Task 05. Agent profiles](task-05-agent-profiles.md)
- [x] [Task 06. Account token settings](task-06-token-settings.md)
- [x] [Task 07. Remote CLI and portable onboarding](task-07-remote-clients.md)

## Verification results

- The Go build and focused external route, native-service, and CLI tests
  passed. The review verified exact transfer replay, workspace checks during
  a task cascade, profile assignment with the execution opt-in, and audit
  records for accepted mutations.
- Store conformance passed with the race detector. The previous-stable
  upgrade matrix passed on SQLite and PostgreSQL 18. SQLGuard passed.
- Web type checks, lint, localization, and 18 account token tests passed.
  The work orders record the desktop and phone browser flows.
- OpenAPI generation, release asset verification, and the documentation
  catalog, specification, and public guide checks passed. The skill ZIP
  and offline CLI export carry the same OpenAPI bytes as the source.
- A hosted client connecting through a deployed reverse proxy remains a
  deployment check.

## Risks

- A route can authorize the path workspace while acting on a resource
  that moved. Verify canonical ownership, expected versions, and both
  sides of transfers at the native admission boundary.
- A new token table needs both engine upgrade coverage and failure tests
  for partially written grants. Test old row decoding and token revocation.
- Retrying a delete, follow-up, or question response can repeat a side
  effect if it skips the owner service. Exercise lost responses, native
  preview/receipt behavior, and races across surfaces.
- Profile and workflow configuration can affect later runs, including
  local host execution. Verify explicit grant checks, preserved execution
  fields, in-use validation, and sanitized responses before publication.
