---
status: active
system: workspaces
created: 2026-12-14
owners:
  - kandev
---

# Task Environment Panel Requirements

## Overview

The Environment panel explains what Kandev configures for a task and which changes still need a fresh agent environment. Workspaces owns secret visibility and repository binding scope. The [repository secrets lifecycle](repository-secrets.md#runtime-lifecycle) and [Shared secret rules](shared-secrets.md) remain authoritative.

This revision supersedes REQ-WORKSPACES-TASK-ENV-MANAGER-001 through REQ-WORKSPACES-TASK-ENV-MANAGER-007 from the original contributor proposal. Those identifiers are retired. The [delivery plan](../../../plans/task-environment-focus/plan.md) tracks the change. The [slot freshness follow-up](../../../plans/workspace-slot-freshness/plan.md) covers effective workspace credentials.

## Terminology

- A binding connects a repository key to a stored secret.
- Configured means selected for provisioning. It does not prove that an application reads that key.
- Current means the compared settings match the session’s recorded launch inputs. It does not verify credential validity or inspect process memory.

## Requirements

### REQ-WORKSPACES-TASK-ENV-MANAGER-008: Task inventory

**Intent:** A user can trace a credential to the source that configures it.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-008.1:** On desktop and phone, opening Environment shall show only the active session’s attached repository bindings and selected executor and agent profile sources. Identify each key, its source, its authorized secret name when available, and conflicting or overridden definitions. Exclude unrelated catalogue entries. Switching sessions shall clear the previous inventory before loading the next.
- **AC-WORKSPACES-TASK-ENV-MANAGER-008.2:** The panel shall mask values, distinguish an empty list, a missing reference and a failed read, and offer retry without hiding available groups. It shall omit unauthorized metadata and restrict profile and Global administration to Settings.
- **AC-WORKSPACES-TASK-ENV-MANAGER-008.3:** Opening the panel shall neither read nor change repository files. Kandev shall expose no dedicated env file discovery, editing or promotion operation. The existing Files experience shall remain unchanged.
- **AC-WORKSPACES-TASK-ENV-MANAGER-008.4:** On phones, Views shall open the same inventory and actions as the desktop dock. Key names and state text shall remain accessible at narrow widths. Editors shall support keyboard dismissal, focus return and reachable actions with the keyboard open.
- **AC-WORKSPACES-TASK-ENV-MANAGER-008.5:** Each Settings destination offered by the panel shall be identifiable from its visible label without hovering. Two destinations shall never share an identical unlabeled control.

### REQ-WORKSPACES-TASK-ENV-MANAGER-009: Scoped additions and binding changes

**Intent:** A user can supply a missing credential without changing unrelated tasks by mistake.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-009.1:** An authorized user shall be able to bind an eligible secret to an attached repository or create a Workspace secret and then bind it. Before submission, show the workspace, repository, owner, key and effect on other tasks. Restrict changes to permitted scopes. Cancel before submission shall write nothing.
- **AC-WORKSPACES-TASK-ENV-MANAGER-009.2:** On edit, rename or removal, the panel shall preserve unrelated updates and reject a changed, removed or newly occupied target. Show the conflict and let the user reload the latest bindings before retrying.
- **AC-WORKSPACES-TASK-ENV-MANAGER-009.3:** If secret creation succeeds but binding fails or its result is uncertain, the panel shall report each confirmed result, retain the secret, and allow retry with the existing secret after a fresh read. Repeated submission shall not create a second secret.
- **AC-WORKSPACES-TASK-ENV-MANAGER-009.4:** The conflict preview shall agree with launch selection for the same inputs, including provider exclusions and conflicting secrets. A failed preview shall show that checking is unavailable and allow retry before saving.

### REQ-WORKSPACES-TASK-ENV-MANAGER-010: Session freshness

**Intent:** A user can tell whether a running agent has the latest configured credentials.

#### Acceptance criteria

- **AC-WORKSPACES-TASK-ENV-MANAGER-010.1:** For a session with a reliable provisioning record, show added, removed and changed keys. Distinguish a changed definition from a rotated secret. For an effective workspace slot, changing its target changes the definition even when the values match. Writing a value to the same target counts as rotation. Ignore unrelated secrets, unchanged bindings and inactive definitions. The comparison shall survive page reload and warm resume. When a resume replaces the agent process, or a stopped session's workspace is reopened, a difference shall still show, but a match shall not be reported as current. A resume into a newly provisioned environment shall compare against what that environment received.
- **AC-WORKSPACES-TASK-ENV-MANAGER-010.2:** When a change is pending, the panel and active task chat shall warn that the agent needs a freshly provisioned environment. Chat shall link to the panel without exposing key names or values. Saving, reopening chat or resuming a warm session shall not clear a verified difference. Never offer an unverified reload or trigger a reset.
- **AC-WORKSPACES-TASK-ENV-MANAGER-010.3:** The panel shall distinguish no environment, checking, unknown and verified current. Missing, stale, invalid or failed records and failed checks shall never imply current. A still-declared unbound slot, an unverifiable target or incomplete launch evidence shall yield unknown. A missing record, or one in a format this version cannot read, is not a usable provisioning record and yields the untracked state below. A failed check shall offer retry. A successful comparison with matching settings shall clear the warning, including after fresh provisioning.
- **AC-WORKSPACES-TASK-ENV-MANAGER-010.4:** An authorized change to a binding (including workspace slot edits and unbinding), referenced secret or selected profile shall refresh the active session’s status even with the panel closed. On reconnect or return to the task, recover missed changes. Ignore late responses from another session or older request. Personal secret changes shall remain private.
- **AC-WORKSPACES-TASK-ENV-MANAGER-010.5:** When the check succeeds but the session's environment has no usable provisioning record, the panel shall state in one line that change tracking is off and shall offer to start a new session. On request it shall explain that the session cannot be compared with current settings and that a new session starts tracking. Where the executor offers Reset environment, the explanation shall add that a reset also starts tracking and may discard uncommitted work. The first session that resumes after a completed reset shall be tracked again, also when the reset keeps the workspace volume. A reset that fails before it replaces the environment shall leave tracking unchanged. The panel shall not offer a retry that cannot change the answer, and it shall not reset anything itself. Chat shall drop an earlier verified warning when this answer arrives, such as after the user undoes a change following a resume. A failed check remains unknown with retry.
- **AC-WORKSPACES-TASK-ENV-MANAGER-010.6:** After the user saves an environment change and no verified comparison is available, chat shall say that settings changed after the agent started and the agent may lack them until the environment is replaced. The user can dismiss this notice for the current environment. Dismissal shall never hide a verified difference.

## Out of scope

Task-only secret storage, full secret administration, application file loading, changing terminal or agent environments in place, new ACP restart controls and changes to destructive reset behavior are excluded.
