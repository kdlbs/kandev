---
status: draft
system: workspaces
created: 2026-12-09
owners:
  - kandev
---

# Workspace-provided profile credentials

## Outcome and authority

Step 3 of [issue #5728](https://github.com/kdlbs/kandev/issues/5728) lets Search and Data share an Agent/Executor profile while selecting different credentials in Workspace Settings. Repository-free interactive tasks and automations use those selections as their actual actor or creator.

The [maintainer's reply](https://github.com/kdlbs/kandev/issues/5728#issuecomment-7418025064) supersedes the issue body's proposed administration boundary: org administrators control org values and eligibility; workspace managers with `secret.manage` bind eligible org or local Shared secrets. MCP bindings remain direct, as delivered in #5773/#5781. Slot bindings grant neither secret eligibility nor profile, compute, workspace, or task access.

This draft recommends native Agent environment inputs, Agent OpenAI-compatible provider API keys, and Executor environment inputs as the supported input set. Generic executor configuration, provisioning credentials, remote-auth/proxy-binding formats, and plugin vault fields retain their current contracts. Agent API keys supplied through existing env fields are covered.

## Terminology

- **Slot:** an explicitly workspace-provided credential input on a concrete profile.
- **Binding:** one workspace's choice of an eligible secret for a slot.
- **Workspace manager:** an account authorized by existing `secret.manage` policy in that workspace.
- **Direct reference:** an existing profile secret reference, retaining step-2 behavior.

### REQ-WORKSPACES-PROFILE-SLOTS-001: Explicit sources and workspace binding

**Intent:** Separate shared profile configuration from each workspace's credential choice.

#### Acceptance criteria

- **AC-WORKSPACES-PROFILE-SLOTS-001.1:** A profile manager shall explicitly mark a supported input workspace-provided. An input shall select one source: existing literal/direct reference or a workspace slot. Existing payloads and stored profiles shall retain their meaning without conversion. Removing an existing slot source shall require explicit conversion/removal intent; a legacy client omitting its marker shall not silently clear it.
- **AC-WORKSPACES-PROFILE-SLOTS-001.2:** A workspace manager shall select or remove an eligible org or local workspace-owned Shared secret for a declared slot. Personal secrets, foreign workspace Shared secrets, and ineligible org secrets shall be rejected. Other collaborators shall have no binding mutation or settings reveal capability.
- **AC-WORKSPACES-PROFILE-SLOTS-001.3:** Concurrent binding removal/replacement shall make a revision-stale save fail atomically without restoring the binding or committing accompanying changes. A save for a known-stale slot shall fail. If a cross-store slot replacement races the binding commit, only an inert old-slot binding may remain; it shall never bind the replacement input. Unrelated profile labels and same-ID secret rotation shall preserve bindings. Removing/recreating a slot or copying a profile shall require new bindings.
- **AC-WORKSPACES-PROFILE-SLOTS-001.4:** A binding shall preserve its identity across ordinary edits to its declared input. Changing its concrete Agent/Executor recipient, env key, or provider kind/base URL shall require rebinding. This does not restrict executable configuration changes already entrusted to profile managers.

### REQ-WORKSPACES-PROFILE-SLOTS-002: Effective runtime inputs

**Intent:** Deliver only selected credentials through existing supported execution paths.

#### Acceptance criteria

- **AC-WORKSPACES-PROFILE-SLOTS-002.1:** Two workspaces shall use the same concrete Agent/Executor profiles with different bound credentials in repository-free tasks. Supported Executor env delivery shall reach actual task commands on Kubernetes, without broadening transport forwarding or script lifecycle.
- **AC-WORKSPACES-PROFILE-SLOTS-002.2:** Start, retry, resume, backend recovery, terminal/shell, and supported reconfiguration shall use the actual execution's profile and current authorized consuming workspace. Dynamic logical profiles shall resolve the selected concrete execution profile. Missing/deleted/unbound/unauthorized required slots and input conflicts shall block the affected operation without falling back to personal, direct, host, cached, or vendor credentials.
- **AC-WORKSPACES-PROFILE-SLOTS-002.3:** Workspace-less execution requiring a slot shall report the unavailable workspace input; optional discovery shall skip its probe with a safe status. Genuinely taskless execution with an authorized workspace shall remain taskless. Profiles without slots shall retain workspace-less behavior.
- **AC-WORKSPACES-PROFILE-SLOTS-002.4:** Preflight shall return no executable secret and write no delivery record. Actual task-controlled delivery shall use existing Shared/Org exposure recording and subsequent task admission. Recording failure shall prevent release; later preparation failure shall preserve conservative exposure history.
- **AC-WORKSPACES-PROFILE-SLOTS-002.5:** Rebinding or rotation shall affect the next supported fresh resolution. Existing processes shall not be claimed refreshed. Historical exposure shall remain subject to its secret's existing policy after rebind, restart, or task transfer. Binding removal blocks new resolution and does not itself revoke already-delivered credentials. Already-admitted work may finish; read/stop permissions remain independent.
- **AC-WORKSPACES-PROFILE-SLOTS-002.6:** Credential rejection before dispatch shall retain known-unsent state and existing correlated initial-failure handling. Restoring authority shall allow the next explicit supported request; no automatic retry, recovery dispatch, or synthetic provider acceptance is introduced.

### REQ-WORKSPACES-PROFILE-SLOTS-003: Automation authority and compatibility

**Intent:** Use workspace credentials without silently overriding a creator's saved choice.

#### Acceptance criteria

- **AC-WORKSPACES-PROFILE-SLOTS-003.1:** Automation save/enable, launch, retry, continuation, and recovery shall evaluate effective inputs under the active saved creator. New tasks use creation selections; reused tasks use actual persisted task/session selections. Slot-backed runs shall require no new grants or private credential-choice records.
- **AC-WORKSPACES-PROFILE-SLOTS-003.2:** When an existing personal automation choice targets an input now workspace-provided, execution shall report the incompatible choice until the creator explicitly removes it. Neither source shall silently win. Direct-reference overrides, their source-ID fences, protected runs, and transcript restrictions shall retain their contracts.
- **AC-WORKSPACES-PROFILE-SLOTS-003.3:** Validation shall inspect only effective inputs. Existing environment conflict, precedence, Git indexed-config, MCP selection, provider URL, executor permission, tenant, and auth-mode rules shall remain applicable. Source, structural, and selection conflicts shall fail before credential release. Value-dependent checks shall complete before dispatch; a later validation failure may retain conservative exposure records for already-resolved selected values.

### REQ-WORKSPACES-PROFILE-SLOTS-004: Settings and persistence

**Intent:** Make setup and failure actionable without exposing credentials.

#### Acceptance criteria

- **AC-WORKSPACES-PROFILE-SLOTS-004.1:** Profile Settings shall offer the explicit workspace source. Workspace Settings shall group declared inputs by concrete profile and show bound, missing, unavailable, loading, or denied states. Non-managers shall have no mutation controls. Failed or stale saves shall preserve the user's draft and identify the input safely.
- **AC-WORKSPACES-PROFILE-SLOTS-004.2:** Desktop and phone shall support the same outcomes with localized labeled controls, keyboard focus/return, contained long names, and reachable save/remove actions. Phone selectors shall use the existing compact drawer/picker pattern and touch targets of at least 44px.
- **AC-WORKSPACES-PROFILE-SLOTS-004.3:** Bindings shall survive restart and supported upgrades with values external to their metadata. Workspace/profile deletion shall remove owned binding configuration without erasing task exposure history. Existing personal/Shared/Org records and timestamps shall remain unchanged by migration. Auth-disabled installations shall retain their existing authority model.
- **AC-WORKSPACES-PROFILE-SLOTS-004.4:** Portable clone/import/export shall not transfer workspace authority or values. Copied profiles receive new slots; destination workspaces explicitly rebind. Imports validate sources and cannot silently drop slot markers into empty or direct inputs. Downgrades reading slot configuration are unsupported and shall be documented.

## Exclusions and proposed decisions

No new secret policy, grants, MCP assignments, environment bundles, schedules, live settings changes, deployment, executor transport, credential recall, or automatic refresh. The supported-input set and immutable slot identity are design recommendations for this draft, not additional maintainer decisions. Existing step-1/2 requirements remain authoritative for unchanged behavior.

## Implementation plans

- [Workspace profile slots](../../../plans/workspace-profile-slots/plan.md)
