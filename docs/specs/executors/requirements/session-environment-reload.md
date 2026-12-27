---
status: active
system: executors
created: 2026-12-19
owners:
  - kandev
---

# Session environment reload requirements

## Overview

Repository, executor-profile, and agent-profile environment definitions reach a task session when
Kandev provisions its environment or freshly launches its agent. A definition added, removed, or
changed while the session runs, or a bound secret whose value changes, does not reach that
session. Operators usually add a credential because the running agent asked for it, so the task
that needs the value is the one task that cannot receive it. The task Environment panel and chat
already report that the agent needs a fresh environment, but the only way to get one discards
the worktree.

This capability lets an operator apply current environment configuration to a running Local or
Worktree session with the least possible disruption. Kandev restarts only the agent process inside
the session's existing runtime and restores the same provider conversation. Worktree, terminals,
workspace processes, and workflow state stay in place.

The executor system owns this capability because it owns environment construction and the agent
process lifetime. Session freshness and the Environment panel remain owned by the
[task Environment panel](../../workspaces/requirements/task-environment-focus.md). Secret storage
and repository bindings remain owned by
[repository and workspace secrets](../../workspaces/requirements/repository-secrets.md).

## Terminology

- **Applied environment:** The environment definitions that Kandev resolved for the session's
  current agent process, as stored in the session's launch record.
- **Current environment:** The definitions that launch selection would choose for the session
  now, under the same provider policy.
- **Verified pending change:** A difference between the applied and current environment that the
  shared freshness check confirmed from a trustworthy launch record.
- **Reload:** Restart the session's agent process with the current environment and restore the same
  provider conversation. Nothing else in the session runtime is restarted.
- **Settled:** No active turn, prompt dispatch, pending question, pending permission request,
  queued message, known agent background work, start, resume, or context reset for the session.
- **Eligible session:** A task session on a Local or Worktree executor whose running,
  non-passthrough ACP agent can restore its conversation and has no MCP package changes applied in
  place.

## Requirements

### REQ-EXECUTORS-SESSION-ENV-RELOAD-001: Reload a running session's environment

**Intent:** Apply current environment configuration to a running session without losing its work.

#### Acceptance criteria

- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.1:** After a successful reload, the agent process, its
  child processes, and newly opened terminals shall see the current value of every definition that
  launch selection chooses for the session. A key that the session's previous launch or reload set
  and that launch selection no longer chooses shall be absent from them, including when the host
  environment has a variable of the same name. Definitions that the provider policy excludes or
  that another source shadows shall not change the outcome.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.2:** A successful reload shall preserve the task, the
  session identity, the provider conversation, the worktree, the branch, untracked and modified
  files, unpushed commits, and the workflow step. It shall not stop open terminals, workspace
  processes such as dev servers and previews, or editor services. It shall not cancel the session,
  complete a workflow step, trigger a workflow transition, or report an agent failure.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.3:** Kandev shall report success only after the restarted
  agent restored the original provider conversation. When the agent stops but the provider cannot
  restore that conversation, Kandev shall not start a new conversation. It shall keep the
  conversation's resume identity, report that the restore failed and the session's actual state,
  and offer the existing session recovery action and a retry. It shall not delete or replace the
  workspace.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.4:** Kandev shall stop nothing when the session is not
  eligible or not settled, when a Reset environment of the task or another reload of the session is
  in progress, or when the session has no verified pending change. It shall reject the request
  with a localized reason. Kandev shall recheck authorization, eligibility, and settled state
  immediately before it stops the agent. Repeated requests from one or several browser tabs shall
  start at most one reload, and a request made from an outdated view of the session shall stop
  nothing.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.5:** Before it stops the agent, Kandev shall resolve the
  current environment under launch rules and the existing launch authority. A conflicting,
  missing, or unauthorized definition shall leave the agent running on its applied environment and
  end the reload with the same sanitized error that launch reports, naming the key.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.6:** After a successful reload, the session's launch record
  shall describe the reloaded environment, so the chat and Environment panel report the session
  current after a page reload, a reconnection, or a backend restart. After a failed reload, the
  previous record shall remain. A change saved after Kandev read the definitions for the reload
  shall remain pending. Kandev shall never derive the record from settings read after the agent
  restarted.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.7:** A reload shall change only the requested session's
  agent process and launch record. Sibling sessions of the same task shall keep their agents,
  records, and freshness. A reload and a Reset environment of the same task shall never run at the
  same time.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.8:** Only a caller who may stop and resume the session
  shall request a reload. Kandev shall derive the environment, execution, and credentials on the
  server and shall not accept environment values from the client.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-001.9:** Reload requests, results, events, errors, logs,
  traces, and UI shall not contain secret values or secret IDs. They can name environment keys.

### REQ-EXECUTORS-SESSION-ENV-RELOAD-002: Reload from the freshness warning

**Intent:** Offer reload where the operator learns that the agent needs a fresh environment.

#### Acceptance criteria

- **AC-EXECUTORS-SESSION-ENV-RELOAD-002.1:** When the shared freshness check reports a verified
  pending change for an eligible session, the task chat warning and the Environment panel's apply
  notice shall offer **Reload environment**. The chat warning shall first state why it appears:
  environment settings changed after the agent started, and the agent still uses the old values.
  It shall then state that reload restarts the agent and keeps the conversation. Kandev shall not offer reload while the freshness
  check is loading, unknown, current, or without an environment.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-002.2:** When a verified pending change exists for a session
  that is not eligible, the chat warning and the Environment panel's apply notice shall state the
  localized reason as a warning, after the chat warning's statement of why it appears: unsupported runtime, provider cannot restore the conversation,
  passthrough agent, MCP changes applied to the running agent, or agent not running. Each surface
  shall offer the action that applies the new values: **Restart agent** when MCP changes were
  applied, stating that it keeps the conversation and files; **Reset environment…**, opening the
  existing reset confirmation, for an unsupported runtime, a provider that cannot restore, or a
  passthrough agent; that warning shall state that a new session is started after the reset,
  because a reset environment cannot be resumed by the session that used it. When the session runs in
  another task's environment and the fix would be a reset, both surfaces shall say to reset it from
  that task instead of offering a reset that acts on a different environment. When the agent is not running, the existing start or resume action applies
  the new values. After a restart, neither surface shall keep the warning from the previous agent.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-002.3:** While a reload runs, both surfaces shall show it in
  progress and disable the action. After success, Kandev shall state that terminals that were
  already open keep their previous environment and that new terminals use the reloaded values.
  After a failure, both surfaces shall show the localized failure and allow a retry when the
  session is still eligible. Neither surface shall treat an accepted request as success; the
  warning clears only when a refreshed freshness check verifies the session current.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-002.4:** Desktop and phone shall offer the same action,
  progress, result, and errors. Phone controls shall have touch targets of at least 44px without
  horizontal overflow. All copy shall be localized in every supported locale.

### REQ-EXECUTORS-SESSION-ENV-RELOAD-003: Reset from the reload warning

**Intent:** When reload is unavailable and the operator resets the environment instead, keep their
work safe and show plainly that the session cannot continue.

These criteria apply to every **Reset environment**, because the warning's fix opens the shared
reset confirmation.

#### Acceptance criteria

- **AC-EXECUTORS-SESSION-ENV-RELOAD-003.1:** Before a reset tears down the environment, Kandev
  shall stop every idle agent that runs in it, including agents of other tasks that inherited it,
  and wait for them to exit, so no agent keeps running in a deleted workspace. It shall not stop an
  agent that runs in another environment. It shall refuse the reset while any agent in the
  environment is starting or processing a turn. A stopped session shall keep its idle state. When an
  agent does not stop, the reset shall fail and keep the environment.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-003.2:** When the session's git status is known, the reset
  confirmation shall state how many uncommitted files the reset deletes and suggest committing
  them first or asking the agent to, and shall omit the general loss warning when there are none.
  It shall offer to push the branch only when the branch has commits its upstream lacks, or has
  commits and was never pushed. While git status is unknown, it shall keep the general warning and
  the push option. A requested push shall cover every repository of the environment whose branch has
  commits to push. When any requested push fails, nothing shall be reset, and the user shall be told
  that the push failed and the environment is unchanged.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-003.3:** A session whose environment was deleted by a reset
  shall replace its message box with a notice that the environment was reset and the session
  cannot continue, and a **Start new session** action that opens the new-session dialog. Opening
  that session shall not try to resume the agent or restore the workspace.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-003.4:** Desktop and phone shall show the same confirmation
  and notice. The phone action shall be full width with a touch target of at least 44px. All copy
  shall be localized in every supported locale.

### REQ-EXECUTORS-SESSION-ENV-RELOAD-004: Keep the old values

**Intent:** Let the operator decide that the running agent may keep its old environment, without
a warning that stays expanded for the rest of the session.

#### Acceptance criteria

- **AC-EXECUTORS-SESSION-ENV-RELOAD-004.1:** The chat warning for a verified pending change shall
  offer **Keep old values**. Choosing it shall replace the warning with a warning icon in the chat
  toolbar above the message box and leave the agent running with its old values.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-004.2:** Kandev shall store the choice on the server for the
  session's current launch and the current set of pending changes, so every device shows the same
  state. A later change to the environment settings, a reload, a restart, or a reset shall bring
  back the full warning when a change is pending again.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-004.3:** Selecting the toolbar icon shall clear the choice and
  bring back the full warning on every device. The icon shall have an accessible name that states
  the agent uses old environment values, and the Environment panel shall keep showing the pending
  change.
- **AC-EXECUTORS-SESSION-ENV-RELOAD-004.4:** Desktop and phone shall offer the same choice and
  icon. The phone icon shall have a touch target of at least 44px. All copy shall be localized in
  every supported locale.

## Exclusions

- Reload on Docker, Remote Docker, SSH, Sprites, Kubernetes, and remote-plugin executors. Each needs
  its own provider-policy and key-removal proof before it is enabled.
- Reload with a new provider conversation for agents that cannot restore one.
- Telling the agent that the operator kept the old values. A read-only agent tool for the
  environment status is a follow-up.
- Agent-requested reload through an MCP tool. [Temporary task-scoped secrets](https://github.com/kdlbs/kandev/issues/6028)
  can use the manual action later.
- Automatic reload when configuration changes.
- Waiting for a busy session to settle. A busy session rejects the request.
- Reload of a session without a trustworthy launch record. The freshness check reports such a
  session unknown and offers no reload.
- Changes to workspace slot target tracking. Slot tracking improvements reach reload through the
  shared freshness comparison.
- Changing the environment of a running process or an open terminal, including typing commands
  into open shells.
- A per-terminal marker for terminals opened before a reload.
- Continuing the same session after a reset. Its next message would need resume to create a new
  environment; [kdlbs/kandev#6102](https://github.com/kdlbs/kandev/issues/6102) tracks it.
- Detecting a repository without a remote. Git status cannot tell, so a branch with unpushed
  commits keeps the push option there.

## References

- [Session environment reload design](../system-design/session-environment-reload.md)
- [Task Environment panel requirements](../../workspaces/requirements/task-environment-focus.md)
- [ADR: reload a running session's environment in place](../../../decisions/2026-12-19-reload-session-environment-in-place.md)
- [Implementation plan](../../../plans/session-environment-reload/plan.md)
- [Issue #5890](https://github.com/kdlbs/kandev/issues/5890)
