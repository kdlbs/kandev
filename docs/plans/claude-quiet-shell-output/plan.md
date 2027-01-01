---
created: 2026-12-22
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
system_design:
  - ../../specs/agents/system-design/claude-background-shell-output.md
legacy_specs: []
---

# Preserve Claude background output after silence

## Overview

[Issue #6082](https://github.com/kdlbs/kandev/issues/6082) violates
[AC-AGENTS-BACKGROUND-WORK-010.10](../../specs/agents/requirements/background-work.md#req-agents-background-work-010-claude-background-workload-state).
Agents owns the provider file cursor and the ordering of output and exit.
The existing viewer already renders retained chunks.

## Scope

Restore live and final output for activated Claude ACP jobs. Keep launch
validation, terminal attribution, retention, storage, other providers and
both viewer layouts unchanged. Publication is deferred to the assigned PR step.

## Technical approach

In `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output.go`,
an unchanged poll at 30 minutes calls `remove` in `observeOutputSize`.
The next `finish` finds no job. A lazily created file can lose its job
through the separate missing-file timeout in `openOutputFile`.

Use the existing ticker and injected clock. Give each activated quiet job a
one-minute interval between file checks. Keep its stream position, restore
two-second checks on growth and let exit read immediately. Retain the current
expiry for launches that never activate. Unsupported bridges and invalid
launch paths still advertise no stream.

## Tests

For AC-AGENTS-BACKGROUND-WORK-010.10, first extend
`TestClaudeBackgroundShellOutputStreamsFromLaunchFile` in the sibling
`claude_shell_output_test.go` to expose the lost final event. Cover live
recovery and cleanup in the follower tests before changing the reader.

## E2E tests

For the same criterion, run the existing Chromium
`apps/web/e2e/tests/task/claude-background-shell-output.spec.ts` for live
and retained output. The injected Go clock supplies the long pause.
No rendered structure, controls or phone-specific behavior change.

## Work orders

- [x] [Task 01 – Preserve the output cursor through silence](task-01-quiet-output.md)

## Verification results

The focused adapter regression failed before the change and passed after it.
The targeted race suite, agentctl build, frozen dependency installation and
diff check passed. Chromium passed one live and retained output test.
See [Task 01](task-01-quiet-output.md#results) for the commands and evidence.

PR review added file-replacement coverage. The follower rejects a different
regular file at the same path during polling and the final read.

## Risks

A missed exit may occupy a slot until session cleanup. At 20 tracked jobs
a new launch still gets no stream. A quiet job may take about a minute to
show new bytes while running. The existing 200 KiB window applies to bursts.
