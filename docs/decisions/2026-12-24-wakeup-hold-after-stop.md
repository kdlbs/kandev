# ADR-2026-12-24-wakeup-hold-after-stop: Hold every agent after Stop

**Status:** proposed
**Date:** 2026-12-24
**Area:** backend

## Context

Stop ends a turn but not the commands that the turn started. When one finishes,
the agent can start again. In one Copilot session a stopped turn left a pull
request poller running. Its exit restarted the agent 36 minutes later, and a second
Stop had no effect.

Pause wakeups solves this for OpenCode only, through a private plugin, and only
after the user selects it. ACP defines neither background work nor a way to refuse
a wakeup. Kandev cannot rely on detecting the work.

## Decision

A user's Stop holds the session by default for every managed agent, until a new
prompt or Allow wakeups. The hold belongs to the session and is enforced where all
agent events enter the lifecycle manager.

If a held agent starts a turn, Kandev stops its process and resumes the native
conversation on the next prompt. Provider-native blocking is an optional addition,
not a condition for the hold.

Kandev can also end a command that survived Stop. This amends the rule in
[provider-neutral background work](2026-09-27-provider-neutral-background-work.md)
against process control outside a provider operation. The exception covers only a
separate process group that the owning agentctl identified in the agent's process
tree and verified again before the signal. Provider-supplied identifiers still never
address a host process.

## Consequences

The behavior is the same for current and custom agents. The first call of a wakeup
can start before Kandev sees it, and stopping the process can end remaining jobs.
The next prompt after a blocked wakeup pays the cost of a native resume. An agent
without native resume starts a new conversation.

Users who relied on a job to continue after Stop must select Allow wakeups.

## Alternatives Considered

- **Stop the agent process on every Stop.** Simple and certain, but it can end
  useful jobs and slows every following prompt, even when nothing would wake.
- **Hold only when background work is detected.** Fails for every undetected job,
  which is the reported problem.
- **Keep the hold opt-in.** The user must predict a wakeup at the time of Stop.
- **Ignore wakeup output.** The agent would continue to run tools and spend tokens
  out of sight.
- **Cancel each wakeup over ACP.** Copilot ignores cancellation of a turn that it
  started, and other agents give no confirmation.
- **End all commands on Stop.** Destroys development servers and long builds that
  the user wants to keep.
