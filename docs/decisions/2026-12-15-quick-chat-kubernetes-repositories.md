# ADR-2026-12-15-quick-chat-kubernetes-repositories: Kubernetes repository Quick Chat

**Status:** accepted
**Date:** 2026-12-15
**Area:** backend, frontend

Partly superseded by [ADR 2026-12-16](2026-12-16-quick-chat-task-sources-and-executors.md) (executor gate and destination UI).

## Context

[ADR0038](0038-quick-chat-repository-isolation.md) forced repository Quick Chat onto
host Worktree to protect the user's source checkout. That safety constraint still
applies. Kubernetes already prepares isolated remote task workspaces through the
ordinary cloning and lifecycle pipeline, but unconditional Worktree selection
prevents repository chats on Kubernetes, including installations that disable
host execution. Repository-free Quick Chat already resolves executor profiles.

## Decision

This decision supersedes ADR0038's unconditional host executor rule while retaining
its source-checkout isolation and committed-state guarantees.

For a new repository Quick Chat, resolve an explicit executor first, otherwise the
workspace default. Retain that executor when its native type is Kubernetes; retain
the historical Worktree fallback for all other new repository selections. An
explicit host choice therefore uses Worktree even with a Kubernetes default.
Without an explicit profile, Kubernetes requires exactly one visible profile before allocation.
Zero or multiple profiles then use the existing missing/ambiguous setup errors and
Executors settings or New Task guidance. Native admission checks remain authoritative.

Reuse ordinary remote task cloning, branch preparation, credentials, persistence,
failure recovery, and cleanup. Repositories must have cloneable remotes; do not
copy host checkout contents or create a second Quick Chat clone subsystem. All
repository context comes from committed selected branches. No host fallback is
permitted when Kubernetes preparation or admission fails.

Retry and resume preserve recorded task/session executor/profile bindings.
Defaults and newly visible profiles do not migrate existing chats. For an incomplete
task with a recorded Kubernetes executor but no profile, persist a sole visible
profile before preparation. Legacy repository rows lacking both executor and profile retain historical
Worktree recovery. Unavailable recorded bindings block through ordinary access or
policy checks instead of selecting replacements.

Repository setup can select a visible Kubernetes profile. Pair the optional `executor_profile_id` with its explicit executor, validate both before allocation and retain both in the pending request. Repository-free
Quick Chat and configuration chat retain their existing behavior. Other executor
kinds do not gain new repository Quick Chat support through this decision.

## Consequences

Kubernetes repository chats can run without enabled Local or Worktree execution.
Host workflows retain their existing defaults and source-checkout isolation.
Remote preparation failures retain the ordinary conversation recovery contract;
a successful creation response does not prove clone completion or agent readiness.

The composer must identify remote choices and warn about host fallback. The picker explains excluded
uncommitted changes before selection on desktop and phone. Requirements and the
opening-composer design own observable selection and retry behavior. Real pod
preparation and restart/resume require isolated acceptance evidence; this decision
alone does not establish deployed support or successful Kubernetes acceptance.

## Alternatives Considered

- **Keep Worktree mandatory.** Preserves the old implementation but prevents
  repository context where host execution is disabled.
- **Honor every executor unchanged.** Broadens support beyond Kubernetes and risks
  direct Local preparation mutating the user's source checkout.
- **Require New Task for multiple profiles.** Forces users to leave their draft even when a compatible destination is available.
- **Clone under a Quick Chat directory.** Duplicates remote preparation, credential,
  ownership, and cleanup machinery already maintained by ordinary tasks.
- **Re-resolve defaults on retry or resume.** Could move an accepted conversation
  to another executor or profile and lose its original repository context.

## Related specifications

- [Quick Chat repository requirements](../specs/tasks/requirements/quick-chat-repository-context.md),
  especially `REQ-TASKS-QUICK-CHAT-REPOSITORY-CONTEXT-002`.
- [Opening-composer executor selection](../specs/tasks/system-design/quick-chat-opening-composer.md#executor-selection-for-ordinary-quick-chat).
