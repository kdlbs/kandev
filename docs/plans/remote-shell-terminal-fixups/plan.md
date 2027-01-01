---
created: 2026-12-06
status: done
requirements:
  - REQ-TASKS-TERMINAL-TARGET-002
  - REQ-TASKS-TERMINAL-TARGET-003
system_design:
  - ../../specs/tasks/system-design/terminal-target-lifecycle.md
legacy_specs: []
---

# Implementation Plan: Shared remote terminal lifecycle

## Overview

Complete the shared remote terminal path used by plugin executors. Preserve the
terminal's initial command and working directory, report the shell state from
agentctl, and stop the shell when its terminal or owning task is cleaned up.
Keep task and environment ownership checks. Extend the internal agentctl
terminal contract for all remote executors.

## Scope

### In scope

- Deliver a script terminal's initial command only when agentctl creates its
  shell for that terminal ID.
- Preserve the saved directory under the execution's configured workspace
  and source roots. Keep the existing default-directory fallback.
- Confirm initial command delivery for Cursor MCP authentication and handle
  retained agentctl versions before relying on extended start settings.
- Read remote shell status for ordinary, script, and fixed terminals without
  starting an execution.
- Stop remote shells on explicit destroy and before task or environment
  teardown releases the shell's owner.
- Remove the redundant plugin executor type branch and test the stored runtime
  name fallback in both routing predicates.
- Resolve the test-file placement thread, which the current branch already
  satisfies with `manager_interaction_plugin_remote_test.go`.

### Out of scope

- New plugin APIs, provider-specific state, or database fields.
- Changes to terminal layout, controls, touch behavior, or navigation.
- Starting or restoring an execution for terminal status, stop, or cleanup.
- Liveness for host-local shells beyond the existing host runner behavior.

## Technical approach

1. Extend shell start and negotiate support before sending the new settings.
   Agentctl reports initial command delivery and uses its live workspace
   roots to resolve a saved directory.
2. Share a scoped remote adapter across list and stop. Batch status by
   execution. Use verified live clients for explicit destroy and task cleanup.
   Stop shells before a detach that leaves the instance running.
3. Use the existing generic executor-type predicate. This cleanup is
   independent of the shared remote lifecycle changes and can land first.

## Tests

| Requirement | Regression evidence |
| --- | --- |
| AC-TASKS-TERMINAL-TARGET-003.1 | Start tests cover one command write, a lost response and retry, and stream reconnect. |
| AC-TASKS-TERMINAL-TARGET-003.2 | Agentctl tests cover workspace and source-root directories, missing paths, and symlink escapes. |
| AC-TASKS-TERMINAL-TARGET-003.3 | List tests cover batched remote liveness, unavailable status, and ordinary and environment scopes. |
| AC-TASKS-TERMINAL-TARGET-003.4–003.6 | Integration tests cover explicit stop, cleanup before detach, sibling isolation, and no stop on park or disconnect. |
| AC-TASKS-TERMINAL-TARGET-003.7–003.8 | Compatibility and recovery tests cover an older agentctl, one-shot delivery confirmation, and login terminal reuse. |
| AC-TASKS-TERMINAL-TARGET-002.1–002.2 | Lifecycle tests cover the in-memory runtime and the stored runtime-name-only fallback. |

## E2E tests

The terminal persistence E2E uses the default local executor. It checks the
`running` state after parking an open terminal and reloading. Backend integration
tests with an agentctl test server prove remote status and stop behavior.
The E2E harness can also launch a real SSH target in its separate
`containers` project. The local persistence case does not use that fixture.

## Work orders

- [x] Wave 1, independent. [Task 03: Simplify plugin terminal routing](task-03-plugin-terminal-routing.md)
- [x] Wave 1. [Task 01: Preserve remote shell start settings](task-01-remote-shell-start.md)
- [x] Wave 2, after Task 01. [Task 02: Stop and report remote terminal shells](task-02-remote-shell-lifecycle.md)

## Verification results

- Focused backend race tests passed for terminal start, status, stop, task
  cleanup, authorization boundaries, and plugin runtime routing.
- The browser reconnect suite passed all 36 tests. The Chromium park and
  reload E2E passed with the local executor.
- Changed-package Go lint and both specification checks passed.

## Risks

- Start requests are retried after transient transport failures. Initial
  command delivery must remain idempotent when agentctl has already created the
  shell.
- Path checks must reject symlink escapes as well as `..` traversal.
- Status and stop lookups must preserve the terminal's task owner in a shared
  environment and must not restore an execution as a side effect.
- A retained runtime can ignore new JSON fields. Capability negotiation must
  occur before claiming a one-shot command or relying on a saved directory.
- A cleanup event can arrive after the execution client is gone. Verify the
  stop before detach on the synchronous path and distinguish confirmed full
  teardown from loss of the connection.
