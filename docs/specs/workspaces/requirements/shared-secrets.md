---
status: draft
system: workspaces
created: 2026-11-30
owners:
  - kandev
---

# Shared secrets

## Overview

A team wants to configure a credential once and let colleagues use it in their own tasks and automations.
Personal secrets belong to individual accounts. Shared secrets let eligible colleagues use one workspace credential without supplying a personal copy.

A Shared secret belongs to a workspace. The owner manages protected secrets; the owner and all maintainers manage team-managed secrets.
A separate use policy decides which workspace roles can use it at runtime.
The workspace system owns this contract because it owns secret scope, workspace roles, and credential authority.
The [repository secrets](repository-secrets.md) contract continues to own bindings and environment merge.
The [decision record](../../../decisions/2026-11-30-workspace-shared-secrets.md) explains the ownership choice.

## Terminology

- **Shared secret** means a Workspace-scope secret that belongs to its workspace instead of an account.
- **Personal secret** means a Global or Workspace secret that belongs to one account. Existing secrets are personal.
- **Manager** means an account with permission to manage secrets on the workspace. The workspace owner manages protected resources; all maintainers can manage team-managed resources.
- **Use policy** means the rule that decides who can use a Shared secret at runtime:
  **Workspace owner only** or **Owner and collaborators** (including maintainers).
- **Use** means delivering the value into a task environment or its selected MCP configuration. Runtime use does not grant settings/API reveal permission.
- **Eligible account** means an account that the current use policy and its current workspace role permit.

### REQ-WORKSPACES-SHARED-SECRETS-001: Shared secret management

**Intent:** Let a manager keep one team credential that survives changes to individual accounts.

**User story:** As a workspace owner, I want to store a team credential in the workspace, so that I do not have to share my personal secrets.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-001.1:** When the owner creates a Workspace secret, Kandev shall offer **Personal** and **Shared** ownership, defaulting to Personal. Maintainers shall also be able to create Shared team-managed secrets. Other workspace members retain the intended ability to create personal Workspace secrets. The existing API still requires `secret.manage` for personal Workspace creation; that pre-existing permission gap is separate from this role change and remains unresolved.
- **AC-WORKSPACES-SHARED-SECRETS-001.2:** When a manager creates a Shared secret, its use policy shall default to **Workspace owner only**.
- **AC-WORKSPACES-SHARED-SECRETS-001.3:** Only a current manager shall be able to rename, change the value of, reveal, change the use policy of, or delete a Shared secret.
  Kandev shall reject other accounts' requests without changing the secret.
- **AC-WORKSPACES-SHARED-SECRETS-001.4:** When workspace ownership transfers, the new owner shall manage existing Shared secrets.
  The previous owner shall lose owner-only management and use. Any independently retained maintainer role shall still manage team-managed secrets.
- **AC-WORKSPACES-SHARED-SECRETS-001.5:** When a member with workspace read access opens workspace secrets, Kandev shall list every Shared secret with its name, Shared label, and use policy.
  Kandev shall show management actions only to a manager.
- **AC-WORKSPACES-SHARED-SECRETS-001.6:** When a manager selects **Owner and collaborators**, Kandev shall state that anyone who can use the secret can read it through an agent.
  The manager shall confirm the change before Kandev saves it.
- **AC-WORKSPACES-SHARED-SECRETS-001.7:** When a person requests a copy or move of a Shared secret, Kandev shall reject the request.
  Kandev shall not convert a personal secret into a Shared secret.
- **AC-WORKSPACES-SHARED-SECRETS-001.8:** When authentication is off, existing secret behavior shall remain unchanged and Kandev shall not offer Shared ownership.

### REQ-WORKSPACES-SHARED-SECRETS-002: Runtime use by workspace role

**Intent:** Let eligible colleagues run tasks with a Shared secret, and stop ineligible accounts from obtaining it.

**User story:** As a collaborator, I want my tasks to use the team credential bound to a repository, so that I do not need my own copy.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-002.1:** When an eligible account starts or resumes a task whose repository binds a Shared secret, Kandev shall resolve the value into the task environment.
- **AC-WORKSPACES-SHARED-SECRETS-002.2:** When an account that is not eligible starts or resumes such a task, Kandev shall stop before executor provisioning.
  The error shall name the environment key and state that the Shared secret is not available to that account.
- **AC-WORKSPACES-SHARED-SECRETS-002.3:** Kandev shall check the current use policy and the account's current workspace role at each resolution.
  A changed role, removed membership, or changed policy shall apply to the next start, resume, and retry.
- **AC-WORKSPACES-SHARED-SECRETS-002.4:** When a task environment has received a Shared secret, Kandev shall admit a prompt or shell request only from an account that is currently eligible for that secret.
  Kandev shall reject other requests with a permission error. The account can still read the task where workspace access permits.
- **AC-WORKSPACES-SHARED-SECRETS-002.5:** When a Shared secret is deleted or its policy narrows, a running process shall retain the value it received until it stops.
  Kandev shall apply the change to later admissions.
- **AC-WORKSPACES-SHARED-SECRETS-002.6:** A viewer shall never be eligible, under any use policy.

### REQ-WORKSPACES-SHARED-SECRETS-003: Automations with Shared secrets

**Intent:** Let colleagues create automations that use a team credential without approval for each automation.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-003.1:** When an automation creator is eligible for a repository's Shared secret, the automation shall resolve it without a Workspace grant.
  Enabled-save, enablement, and launch checks shall accept it.
  A normal-task automation shall remain manually runnable in this state.
- **AC-WORKSPACES-SHARED-SECRETS-003.2:** When an automation creator is not eligible, the checks shall report the affected repository and key as unavailable.
  A launch in this state shall record one failed run, under the existing [credential validation](automation-credentials.md) rules.
- **AC-WORKSPACES-SHARED-SECRETS-003.3:** An account with owner-only `secret.manage` authority can grant a Shared secret with the **Workspace owner only** policy to one automation. Team-resource management alone does not grant this authority.
  The grant shall follow the existing Workspace grant contract, except that the secret's workspace owns it instead of the grantor.
- **AC-WORKSPACES-SHARED-SECRETS-003.4:** When a repository field binds a Shared secret that the creator can already use, the automation editor shall show that it is available through the use policy.
  It shall not offer an approval action for that field.

### REQ-WORKSPACES-SHARED-SECRETS-004: Shared secret usage record

**Intent:** Let a manager see who released a Shared secret into which task.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-004.1:** When Kandev resolves a Shared secret into a task environment, it shall record the secret, account, task, environment key, automation run when present, and time.
  When Kandev cannot store the record, it shall stop the launch before agent start.
- **AC-WORKSPACES-SHARED-SECRETS-004.2:** A manager can open the latest 50 uses of a Shared secret, newest first, on desktop and phone.
  Each entry shall show the account, task title with a link, and time. It shall show no secret value.
- **AC-WORKSPACES-SHARED-SECRETS-004.3:** When a workspace is deleted, Kandev shall delete its usage records.
  Deleting a Shared secret keeps its records so admission stays restricted for tasks that received it.

### REQ-WORKSPACES-SHARED-SECRETS-005: Shared secrets in MCP inputs

**Intent:** Let a manager configure MCP authentication once so eligible colleagues can use it in interactive tasks and automations without personal credentials or an attached repository.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-005.1:** A manager who is eligible under the secret’s current use policy shall be able to bind a same-workspace Shared secret directly to a remote MCP header or a supported local MCP environment input. Another workspace's secret shall be rejected without revealing its metadata or value.
- **AC-WORKSPACES-SHARED-SECRETS-005.2:** An eligible caller shall be able to start a task with that MCP, including a task with no attached repositories. MCP selection and executor permissions shall still apply independently of secret eligibility.
- **AC-WORKSPACES-SHARED-SECRETS-005.3:** Each credential delivery shall use the admitted interactive actor or saved automation creator's current authority. Authenticated execution without an attributable actor shall fail without assuming the configuring manager's identity.
- **AC-WORKSPACES-SHARED-SECRETS-005.4:** A disabled, excluded, unselected, or transport-disallowed MCP shall not cause its bound credentials to be delivered or recorded as used.
- **AC-WORKSPACES-SHARED-SECRETS-005.5:** When an effective, transport-permitted MCP's bound credential is missing, unauthorized, conflicting, or cannot be recorded as used, initial execution shall stop before runtime creation. Resume, retry, recovery, and supported reconfiguration shall stop before the affected provider operation. Errors shall identify the MCP and input safely, without substituting another credential or starting with a partial MCP set.
- **AC-WORKSPACES-SHARED-SECRETS-005.6:** Shared MCP delivery shall record the actual actor, task, session, MCP input, automation run when present, and time before releasing the value. Subsequent prompt and shell admission shall apply the existing Shared-secret task restrictions, including after selections change or the backend restarts. Task read access shall retain its existing contract.
- **AC-WORKSPACES-SHARED-SECRETS-005.7:** Automation enabled-save, enablement, and launch shall check selected MCP credentials as the current saved creator without delivering values or recording runtime uses. An ineligible creator shall receive an actionable validation failure. A failed attempted launch shall retain the existing failed-run contract.
- **AC-WORKSPACES-SHARED-SECRETS-005.8:** A saved personal profile credential choice shall not replace an MCP binding with the same input name. Existing repository grants shall retain their existing scope; they shall not implicitly authorize an MCP binding.
- **AC-WORKSPACES-SHARED-SECRETS-005.9:** The MCP editor shall identify Shared secrets and their current use policies on desktop and phone. Non-managers shall have a read-only definition view while retaining independently permitted selection actions. Missing references and permission failures shall remain visible and localized.
- **AC-WORKSPACES-SHARED-SECRETS-005.10:** Secret reference and deletion checks shall include MCP bindings. Normal deletion of a referenced secret shall require removing or replacing its binding. Existing forced deletion shall preserve historical task-use restrictions.
- **AC-WORKSPACES-SHARED-SECRETS-005.11:** Resolution without a workspace shall not use a Shared MCP credential or fall back to another identity or scope. Existing personal reference meanings and IDs shall remain unchanged. Authentication-disabled installations shall retain existing secret ownership behavior.
- **AC-WORKSPACES-SHARED-SECRETS-005.12:** If a failed MCP operation becomes eligible again, the next supported explicit start, retry, resume, or reconfiguration request shall recheck current authority and proceed when its other preconditions hold. A failed reconfiguration shall preserve the previously accepted setup; recovering access alone shall not claim that a provider accepted new configuration.

MCP definition management and failure behavior are defined by [workspace MCP configuration](../../agents/requirements/workspace-mcp-configuration.md). This extension does not change the existing Shared-secret policy, deleted-secret owner exception, or inability to recall delivered credentials.

## Out of scope

- Organization or installation-level Shared secrets. The stored ownership kind shall permit them later.
- Converting a personal secret into a Shared secret, and copy or move of Shared secrets.
- Shared secrets in agent-profile or executor-profile inputs. MCP inputs and existing repository bindings are covered; profile inputs remain separate work.
- Org-owned credentials, central rotation across workspaces, workspace-provided profile slots, and per-MCP automation grants.
- Custom roles or arbitrary delegation beyond the fixed owner and maintainer resource-management contract.
- Removing a value from a process that already received it.
- Restricting transcript visibility for tasks that used a Shared secret.
