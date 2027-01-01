---
status: active
system: workspaces
created: 2026-12-08
owners:
  - kandev
---

# Org-owned secrets

## Overview

Org-owned secrets let administrators rotate one credential used by shared profiles, workspace MCPs, and repositories. Workspace managers bind eligible secrets; task callers and automation creators retain their own identities. This is step 2 of [issue #5728](https://github.com/kdlbs/kandev/issues/5728), following the [maintainer's phased direction](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064) and MCP Shared-secret support in [#5773](https://github.com/kdlbs/kandev/pull/5773).

The workspace system owns this contract because it already owns secret ownership, scope, delivery authority, and subsequent task admission. [Shared secrets](shared-secrets.md), [repository secrets](repository-secrets.md), and [automation credentials](automation-credentials.md) remain authoritative for their existing behavior. New ownership adds a contract; it does not convert existing credentials.

## Terms and settled decisions

- **Org secret:** a centrally managed credential owned by the authenticated account's organization, or the implicit single organization when Organizations is off.
- **Administrator:** a real authenticated account with `org.config.manage` in that organization. This authority grants no workspace reach.
- **Workspace manager:** an account with `secret.manage` in the consuming workspace.
- **Use:** delivery to a selected task input or authorized backend provider operation. Use through an agent or shell can expose the value; use never grants settings/API reveal or management.
- **Direct default:** an existing profile field referencing an org secret. It is distinct from a workspace-provided profile slot, which is deferred to step 3.

The requesting contributor accepted the following defaults on December 8, 2026. These clarify the maintainer's policy names; they are not represented as additional upstream maintainer decisions.

| Access policy | Actor eligibility | Additional requirement when a workspace is present |
| --- | --- | --- |
| `admins_only` (default) | Current org administrator | Existing permission for the requested task operation |
| `org` | Current org member or administrator; excludes guests | Existing permission for the requested task operation |
| `selected_workspaces` | Current owner, maintainer, or collaborator of an explicitly allowed workspace, including an explicitly admitted guest | Authorized consuming workspace is mandatory; viewers and unreachable accounts are denied |

All rows require the same tenant and an active authenticated actor. No policy grants compute, tool, task, or workspace access.

### REQ-WORKSPACES-ORG-SECRETS-001: Central ownership and eligibility

**Intent:** Keep one centrally rotated value while separating administration, workspace binding, and runtime use.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-001.1:** Only an administrator shall create, rename, rotate, reveal through settings/API, change access policy, or delete an org secret. New org secrets shall default to `admins_only`; unknown policies shall be rejected.
- **AC-WORKSPACES-ORG-SECRETS-001.2:** Runtime use shall follow the policy matrix and current actor/tenant authority. Knowing a secret ID, being its creator, owning a workspace, or holding a legacy automation grant shall not substitute for org policy.
- **AC-WORKSPACES-ORG-SECRETS-001.3:** An administrator shall only add or explicitly remove selected workspaces they currently reach. Inaccessible workspace names, IDs, task titles, and other private metadata shall not be disclosed by eligibility, usage, reference, or error responses. Editing visible selections shall preserve inaccessible selections. An explicit policy change can revoke use organization-wide.
- **AC-WORKSPACES-ORG-SECRETS-001.4:** A rejected management request shall preserve the value, policy, eligibility, and version. Validation failure while updating a value and eligibility together shall commit neither change.
- **AC-WORKSPACES-ORG-SECRETS-001.5:** With one available PostgreSQL connection
  and no competing work, org-secret management, reference checks, delivery and
  subsequent task admission shall complete using current authority. A change
  committed while the request waits for the secret shall count toward that
  decision. Revoked authority shall still prevent disclosure or mutation.

### REQ-WORKSPACES-ORG-SECRETS-002: Direct bindings and central rotation

**Intent:** Let eligible colleagues use shared configuration without personal credential copies.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-002.1:** Authorized profile managers shall be able to reference an org secret directly from supported agent/executor profile environment fields, provider API-key fields, and existing supported credential-selection fields. Profile configuration shall not require a per-workspace assignment.
- **AC-WORKSPACES-ORG-SECRETS-002.2:** A workspace manager shall be able to bind an eligible org secret directly to a supported MCP header/environment input or repository environment input. The server shall reject newly selected ineligible references without revealing values or recording runtime use. Profile save shall validate org ownership and management authority; runtime shall additionally evaluate the consuming workspace.
- **AC-WORKSPACES-ORG-SECRETS-002.3:** Two workspaces shall be able to use the same org secret through their existing selections. An eligible collaborator shall run an interactive task with an org-backed profile and selected MCP without personal credentials or an attached repository.
- **AC-WORKSPACES-ORG-SECRETS-002.4:** Rotation shall retain the secret ID and affect the next supported credential resolution. Processes and connections that already hold a value shall not be claimed refreshed. Unrelated edits shall preserve an unchanged unavailable binding so its manager can diagnose, remove, or replace it.

### REQ-WORKSPACES-ORG-SECRETS-003: Delivery, revocation, and recovery

**Intent:** Enforce current authority before credentials cross a runtime boundary and before further control of exposed environments.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-003.1:** Start, resume, retry, recovery, reset, and supported reconfiguration shall resolve selected required inputs as the admitted interactive actor or saved automation creator. Missing actor, missing credential, denied policy, conflicting input, or failed required use recording shall prevent the affected runtime/provider operation without identity, credential, or partial-configuration fallback.
- **AC-WORKSPACES-ORG-SECRETS-003.2:** Each org-secret release into a task-controlled environment or MCP setup shall durably record its consuming workspace, task, session when present, actor, input, run when present, ownership kind, and time before returning the value. Validation and filtered-out inputs shall create no delivery record. A record is conservative exposure evidence and shall remain if later preparation fails.
- **AC-WORKSPACES-ORG-SECRETS-003.3:** After delivery, further prompts, shell operations, and supported attachments shall check current eligibility even after bindings/selections are removed, services restart, or supported task transfer changes the consuming workspace. Eligibility shall use the current authorized consuming workspace; historical delivery attribution shall remain unchanged. Revocation shall deny accounts that no longer qualify. Deletion shall deny all accounts through this admission rule, with no workspace-owner, administrator, or grant exception. An operation already admitted before an eligibility or placement change may finish; this contract does not recall delivered credentials or cancel admitted operations at a later network handoff. Revocation takes effect at the next operation admission. Existing independent read and stop permissions shall remain available.
- **AC-WORKSPACES-ORG-SECRETS-003.4:** Restoring current eligibility shall allow the next explicit supported request when its remaining prerequisites hold. Failed preparation before sending shall remain known-unsent and shall not create an unknown-outcome block. Failed live configuration shall preserve the last accepted setup. Recovery alone shall neither dispatch a prompt nor claim provider acceptance.
- **AC-WORKSPACES-ORG-SECRETS-003.5:** Without workspace context, authenticated `admins_only` and `org` references shall work when actor and tenant policy permit. A `selected_workspaces` reference shall fail without workspace context, including for an administrator. Optional discovery may skip the probe with a safe diagnostic; executable inference shall report the unavailable input. Supported taskless executions shall not require fabricated task/session records.
- **AC-WORKSPACES-ORG-SECRETS-003.6:** When Kandev continues a task without a request identity, including automatic workflow prompts and queued messages, exposed-task admission shall check the account last admitted to run the session. If the session has none, it shall check the account recorded as the task's creator. An eligible recorded account shall allow the operation and its prompt shall appear in the chat. A missing, inactive, or ineligible recorded account shall be denied, with no workspace-owner or administrator fallback. A request that carries an identity shall always be checked as that identity.
- **AC-WORKSPACES-ORG-SECRETS-003.7:** An account with `workspace.read` shall be able to load an exposed task's commits and cumulative diff from its running workspace, regardless of org-secret eligibility. This shall not permit workspace file reads, shell operations, or starting stopped compute.

### REQ-WORKSPACES-ORG-SECRETS-004: Automation compatibility

**Intent:** Reuse shared credentials under the creator's current authority without changing existing personal-choice contracts.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-004.1:** Enabled-save, enablement, launch, retry, and recovery shall validate effective org references as the fixed creator. Eligible direct references shall need no per-automation grant. Denied launches shall follow existing failed-run recording and cadence; validation shall release no org value and write no runtime use.
- **AC-WORKSPACES-ORG-SECRETS-004.2:** Credential checks shall reflect the actual target: new tasks use creation selections; reused normal tasks use their task/session selections. A changed creation template or stale continuation pointer shall not validate credentials absent from the actual target.
- **AC-WORKSPACES-ORG-SECRETS-004.3:** Changing a profile field's source secret ID shall invalidate a saved personal choice until its creator repairs or removes it. Rotating the same source ID shall not invalidate that choice. Deliberately repaired personal overrides shall remain supported for existing override-capable environment fields with direct org defaults; provider API-key override support shall not expand.
- **AC-WORKSPACES-ORG-SECRETS-004.4:** A personal override shall affect only its existing profile field and retain protected-run/transcript restrictions. It shall not replace an MCP/repository input with the same name. Legacy grants shall not bypass org policy, and portable copies shall omit existing private choices and grants.

### REQ-WORKSPACES-ORG-SECRETS-005: Settings and safe diagnostics

**Intent:** Make ownership and sharing consequences clear on desktop and phone.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-005.1:** Existing secrets settings shall offer Org ownership to administrators with policy and reachable-workspace selection. Existing profile, MCP, and repository pickers shall label eligible org references and their policy. Non-administrators shall have no org value/policy management actions; eligible workspace managers shall retain binding actions.
- **AC-WORKSPACES-ORG-SECRETS-005.2:** Desktop and phone shall support the same management/binding outcomes with labeled controls, keyboard navigation, visible focus, accessible errors, contained long names, and reachable save/remove actions. Policy changes expanding use shall explain that task execution can expose the value and require explicit confirmation.
- **AC-WORKSPACES-ORG-SECRETS-005.3:** Missing references and denied inputs shall remain visible using safe resource/input context and localized messages. A new credential failure shall remain visible even if another Tools attention condition is already active. Failed saves shall preserve the draft; loading or denied states shall not appear as a successful empty selection.
- **AC-WORKSPACES-ORG-SECRETS-005.4:** Administrators shall be able to inspect the latest 50 uses, newest first, with private workspace/task metadata redacted. Normal deletion shall report references without private metadata; forced deletion shall preserve historical task admission restrictions.

### REQ-WORKSPACES-ORG-SECRETS-006: Tenant and upgrade compatibility

**Intent:** Add org ownership without changing existing personal or workspace-owned credentials.

#### Acceptance criteria

- **AC-WORKSPACES-ORG-SECRETS-006.1:** With Organizations enabled, org-secret operations shall be confined to the authenticated account's tenant. A foreign, absent, or incomplete tenant identity shall fail closed. Instance-operator status shall grant no implicit org-secret access. Shared profiles pointing to a foreign tenant's secret shall fail safely.
- **AC-WORKSPACES-ORG-SECRETS-006.2:** With Organizations off, org ownership shall work for authenticated accounts in the implicit single organization. Enabling Organizations shall assign only previously unassigned org-owned credentials to the default organization idempotently. Repeated initialization shall preserve assigned tenants, values, IDs, policies, allowlists, and timestamps. Disabling the feature shall not clear tenant assignments or make foreign assigned credentials global.
- **AC-WORKSPACES-ORG-SECRETS-006.3:** Existing personal/Shared values, IDs, ownership, repository delivery, authentication modes, private-executor permissions, and automation choices/grants shall keep their contracts. Authentication-disabled installations shall retain existing behavior and shall not create new org-owned secrets. Org-secret copy/move or ownership conversion shall be rejected.
- **AC-WORKSPACES-ORG-SECRETS-006.4:** Workspace deletion shall remove that workspace's eligibility and preserve org values used elsewhere. Historical exposure rows shall survive source-workspace deletion so transferred tasks retain admission restrictions; current private task metadata shall remain redacted. Secret deletion shall remove the value and eligibility while retaining task-use restrictions. Exports shall contain no values or private eligibility policy and shall require target-side reference review before executable imports are enabled. Older-binary downgrade limitations shall be documented; backward readability of new ownership is not promised.

## Out of scope

Workspace-provided profile slots, different keys per workspace on one profile, new personal override kinds, org-unit secret policies, per-MCP grants, a second assignment system, new executor transports, recall of delivered values, broader tenant isolation/encryption redesign, deployment, and live configuration changes.
