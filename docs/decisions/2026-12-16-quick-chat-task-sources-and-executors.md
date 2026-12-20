# ADR-2026-12-16-quick-chat-task-sources-and-executors: Quick Chat uses New Task sources and executors

**Status:** accepted
**Date:** 2026-12-16
**Area:** backend, frontend

## Context

[ADR 2026-12-15](2026-12-15-quick-chat-kubernetes-repositories.md) limited
repository Quick Chat to host Worktree or Kubernetes. It also kept a separate
repository picker, inline destination row, and fallback warnings. Users found
the setup unclear: they could not see or change the executor, attach folders,
sets, or remote repositories, or reuse their last setup. When a chat ran
somewhere unexpected, a chat-created task inherited that environment silently.
New Task already provides workspace sources, executor compatibility rules,
remote cloning, and backend-owned last-used preferences.

## Decision

This decision supersedes the Kubernetes-only executor gate and the separate
destination UI from ADR 2026-12-15. It keeps that ADR's binding-retention,
retry, and no-host-fallback rules, and the source-checkout isolation default.

Quick Chat accepts New Task `workspace_sources` and honors an explicit
executor/profile pair for every executor kind that New Task supports. Server
validation, policy, and profile access are unchanged. Without an explicit
choice, repository sources keep the isolated Worktree default for host
executors. Local execution of a repository happens only when the user
explicitly chooses Local. Folders are live sources with New Task's rules and
helper text.

The last successful ordinary Quick Chat setup is stored per user and workspace
in backend user settings, separate from New Task's record. Fallback precedence:
last-used, then workspace defaults, then existing fallbacks.

## Consequences

Quick Chat and New Task share one source and executor model, with no second
picker to maintain. Remote executors other than Kubernetes now run repository
chats through ordinary task preparation, so they need acceptance evidence. An
explicit Local choice can modify the user's checkout, which the helper text
must make clear. Remembered setup crosses devices; prompt drafts do not.

## Alternatives Considered

- **Keep the separate picker and add folders to it.** This duplicates New
  Task's eligibility and helper rules.
- **Always isolate, including folders.** Folders have no branch to isolate
  from, and copying folders conflicts with New Task's live-folder contract.
- **Store the setup in browser storage.** This is lost on new tabs and
  devices, and contradicts ADR 0041 for portable user settings.
- **Reuse New Task's last-used record.** Quick Chat and tracked tasks are
  often set up differently, so a shared record would keep overwriting each
  other's choices.

## Related specifications

- [Quick Chat setup and environment](../specs/tasks/requirements/quick-chat-setup-environment.md)
- [Design](../specs/tasks/system-design/quick-chat-setup-environment.md)
