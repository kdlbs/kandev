# ADR-2026-12-23-sprites-host-login: Explicit host login for trusted Sprites

**Status:** accepted
**Date:** 2026-12-23
**Area:** backend

## Context

A personal installation can have several host CLI accounts. A legacy profile
flag identifies neither an account nor current consent. Shared servers cannot
infer authority over the OS user's login from workspace membership.

## Decision

Treat an explicitly named github.com account as an opt-in executor profile
credential under [task Git policy](2026-07-27-task-git-credential-policy.md).
Limit it to verified single-user installations and trusted, isolated Sprites.
Check authority at configuration and execution. Preserve
[private compute admission](2026-10-15-private-executor-admission.md).
Never infer consent from legacy flags, an active login or workspace automation.

## Consequences

The agent and code it runs can exercise the entire token grant, including
access outside the current repository. A fresh process can pick up rotation.
Disabling the setting cannot recall a disclosed credential. Operators must
trust all code in the Sprite and revoke compromised tokens at GitHub.

## Alternatives Considered

A dedicated secret limits permissions but requires separate maintenance.
The managed broker remains suitable for workspace credentials. Changing its
identity to follow the host would affect unrelated tasks. Automatic migration
could silently select a different person.
