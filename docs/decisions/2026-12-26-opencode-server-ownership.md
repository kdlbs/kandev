# ADR-2026-12-26-opencode-server-ownership: Pin the private OpenCode server during Linux teardown

**Status:** accepted
**Date:** 2026-12-26
**Area:** backend

## Context

OpenCode 2.3.2 starts a private server in a separate OS session. If file
watcher creation fails during startup, the server can hang even after the
ACP launcher dies. Once reparented, the server resembles other users' and
other tasks' OpenCode processes. Stopping those would interrupt unrelated work.

## Decision

The Linux agentctl process manager may retain authority over a private
OpenCode server across launcher exit only if it verified the direct parent,
executable and private server invocation against the live managed ACP
generation before teardown. Target that individual process through a Linux
process file descriptor. This authority ends at verified exit and cannot be
transferred to a new generation or reconstructed from a PID after restart.

## Consequences

An unconfirmed stop can retain the instance for retry. A missing parent
relationship cannot be recovered by scanning for orphans. If the launcher
exits before capture, termination can be confirmed for the managed group
even though an unverified server survives. A temporary handle acquisition
failure permits a retry only for a server verified before launcher exit.
After opening the new handle, recheck the original birth identity before
signaling. The
[original-owner proof](2026-11-02-agent-process-group-termination-proof.md)
for durable delivery continues to describe the original group only.

## Alternatives Considered

- Repeating a group kill cannot reach a server that called `setsid`.
- Killing every descendant or every matching command risks user terminals,
  shared servers and independent sessions.
- Changing watcher limits or idle defaults affects resource usage but leaves
  the shutdown failure possible.
