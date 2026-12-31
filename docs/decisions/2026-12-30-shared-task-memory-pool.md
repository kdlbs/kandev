# ADR-2026-12-30-shared-task-memory-pool: Limit task memory with one shared systemd slice

**Status:** proposed
**Date:** 2026-12-30
**Area:** backend, infra

## Context

A single uncapped lint run used about 15 GB of memory and pushed a 22 GB host
into swap, which slowed every task. Instructions and per-tool wrappers did not
hold, because agents bypassed them. The user rejected a job queue and CPU caps:
idle CPU should be used and tasks should not wait. A benchmark must be able to
use an otherwise idle machine.

## Decision

All local task processes share one memory limit on the systemd user slice
`kandev-tasks.slice`. Each agentctl joins it at startup through systemd's private
user socket, in a scope with `Delegate=true`. SSH helpers do the same on their
own host when a separate remote setting is on. Environments with a provider limit keep it. Both settings are off by
default, and a host that cannot enforce it runs tasks without a limit.

## Consequences

- A lone task can use the whole pool. Under contention the kernel normally stops
  the largest task process, which can belong to any task.
- Several helpers on one host cannot add up separate limits.
- Linux needs systemd, cgroup v2 and lingering. macOS and Windows are unavailable.
- Two Kandev installations run by one user share the slice; the last limit wins.
- Containers started through a local daemon are outside the pool.

## Alternatives considered

- **Per-task limits:** block a lone benchmark, or still overcommit the machine
  when several tasks run.
- **Job queue or fewer threads:** adds waiting and leaves CPU idle.
- **agentctl manages its own cgroup:** a login session gives it no write access,
  and separate SSH helpers cannot share one limit.
- **Restart through `systemd-run`:** a failed restart would stop agentctl from
  starting. Joining in place returns an ordinary error.
- **Repository scripts or an agent command prefix:** agents can bypass scripts,
  and a prefix misses terminals and editors.
