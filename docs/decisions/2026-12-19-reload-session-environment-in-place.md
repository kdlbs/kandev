# ADR-2026-12-19-reload-session-environment-in-place: Reload a running session's environment by restarting only its agent process

**Status:** proposed
**Date:** 2026-12-19
**Area:** backend, frontend, security, protocol

## Context

[ADR-2026-08-03](2026-08-03-scope-and-merge-repository-secrets.md) resolves repository, executor
profile, and agent profile definitions when Kandev provisions or freshly launches a session. A
running process keeps that snapshot. Operators often add a credential because a running agent
asked for it, and that task cannot receive it without Reset environment, which discards the
worktree. The task Environment panel already records each launch's environment and tells the
operator when the agent needs a fresh one.

A process's environment cannot be changed from outside, so some restart is unavoidable. A session
runtime has layers: the agentctl instance, workspace processes such as dev servers and previews,
terminals, the agent process, and the provider conversation. Idle suspension re-resolves the
environment on resume, but it deletes the standalone instance and ends terminals and workspace
processes. The in-place `restartAgentProcess` keeps the instance, but reuses the old snapshot and
starts a new conversation.

## Decision

A running session applies current environment configuration only through an explicit reload. The
reload restarts only the agent process inside the existing agentctl instance.

- Reload resolves the environment under launch rules before stopping anything. A failure leaves
  the agent running on its applied environment.
- The restarted agent restores the same conversation. Kandev never substitutes a new
  conversation, and reports success only after the restore.
- Reload runs only when the session is settled. A busy session rejects the request.
- agentctl configure accepts keys to remove, so keys that selection no longer chooses are absent
  from the restarted agent and new terminals.
- Reload writes the session's launch record for the same execution after success. That record
  stays the only freshness source for chat and the Environment panel.
- The first release covers Local and Worktree executors and agents that can restore their
  conversation.
- Open terminals and other running processes are never changed.

This amends ADR-2026-08-03's runtime propagation: an explicit reload also resolves current
definitions. The snapshot rule for processes and terminals that are not restarted is unchanged.

## Consequences

- An operator can apply a newly bound credential without losing unpushed work, running dev
  servers, terminals, or the conversation.
- The agent process restarts, so its in-memory state and its own child processes end. The settled
  check refuses while Kandev knows of agent background work.
- Agents that cannot restore a conversation, and sessions on other executors, still need Reset
  environment or a new session until a later change extends reload.
- Removing a key requires an agentctl that supports unsetting keys. An older agentctl refuses a
  removal reload rather than keep a stale key.

## Alternatives Considered

1. **Change the running process environment.** Rejected because an operating system cannot change
   another process's environment.
2. **Type `export` commands into open shells.** Rejected because secret values would land in
   terminal scrollback and shell history.
3. **Read secrets at use time through an agentctl endpoint or command.** Rejected because it adds
   a new secret-read path with its own authorization and helps only commands launched through it.
4. **Suspend and resume the session as idle suspension does.** Rejected because it deletes the
   standalone instance and ends workspace processes and terminals that an in-place restart keeps.
5. **Keep a separate in-memory applied fingerprint.** Rejected because two freshness sources can
   disagree and an in-memory one is lost on backend restart.
6. **Start a new conversation when the provider cannot restore.** Deferred. It loses the agent's
   memory and needs its own confirmation flow.
7. **Reload automatically, or when the agent asks.** Deferred until the manual path is proven.
