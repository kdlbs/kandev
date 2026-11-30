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
Today each secret belongs to one account, so a colleague must supply a personal secret,
or the owner must approve each automation with a [Workspace grant](automation-credentials.md).

A Shared secret belongs to a workspace. The workspace owner manages it.
A separate use policy decides which workspace roles can use it at runtime.
The workspace system owns this contract because it owns secret scope, workspace roles, and credential authority.
The [repository secrets](repository-secrets.md) contract continues to own bindings and environment merge.
The [decision record](../../../decisions/2026-11-30-workspace-shared-secrets.md) explains the ownership choice.

## Terminology

- **Shared secret** means a Workspace-scope secret that belongs to its workspace instead of an account.
- **Personal secret** means a Global or Workspace secret that belongs to one account. Existing secrets are personal.
- **Manager** means an account with permission to manage secrets on the workspace. Today this is the workspace owner.
- **Use policy** means the rule that decides who can use a Shared secret at runtime:
  **Workspace owner only** or **Owner and collaborators**.
- **Use** means resolving the value into a task environment. Use never reveals the value in settings or APIs.
- **Eligible account** means an account that the current use policy and its current workspace role permit.

### REQ-WORKSPACES-SHARED-SECRETS-001: Shared secret management

**Intent:** Let a manager keep one team credential that survives changes to individual accounts.

**User story:** As a workspace owner, I want to store a team credential in the workspace, so that I do not have to share my personal secrets.

#### Acceptance criteria

- **AC-WORKSPACES-SHARED-SECRETS-001.1:** When a manager creates a Workspace secret, Kandev shall offer **Personal** and **Shared** ownership.
  Personal shall be the default. Other workspace members shall create only personal secrets.
- **AC-WORKSPACES-SHARED-SECRETS-001.2:** When a manager creates a Shared secret, its use policy shall default to **Workspace owner only**.
- **AC-WORKSPACES-SHARED-SECRETS-001.3:** Only a current manager shall be able to rename, change the value of, reveal, change the use policy of, or delete a Shared secret.
  Kandev shall reject other accounts' requests without changing the secret.
- **AC-WORKSPACES-SHARED-SECRETS-001.4:** When workspace ownership transfers, the new owner shall manage existing Shared secrets.
  The previous owner shall lose management and owner-only use of them.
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
- **AC-WORKSPACES-SHARED-SECRETS-003.3:** A current manager can grant a Shared secret with the **Workspace owner only** policy to one automation.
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

## Out of scope

- Organization or installation-level Shared secrets. The stored ownership kind shall permit them later.
- Converting a personal secret into a Shared secret, and copy or move of Shared secrets.
- Shared secrets in agent-profile, executor-profile, or MCP fields. Shared secrets bind through repositories.
- Delegating secret management to roles other than the workspace owner.
- Removing a value from a process that already received it.
- Restricting transcript visibility for tasks that used a Shared secret.
