---
created: 2026-12-22
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
system_design:
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
  - ../../specs/agents/system-design/claude-background-shell-output.md
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
legacy_specs: []
---

# Implementation Plan: Restore Claude background work

## Overview

Deliver #6066 through #6069 in one PR. Restore runtime admission first because it masks both Monitor failures. Verify expiry before exercising it across follow-up launches. Finish with Bash output in the shared adapter.

## Scope

### In scope

Restore matched Monitor settlement and detached Bash output under the [existing requirements](../../specs/agents/requirements/background-work.md).

### Out of scope

No runtime pin, UI layout, protocol negotiation, storage or historical repair changes.

## Technical approach

Keep evidence handling in `apps/backend/internal/agentctl/server/adapter/transport/acp`. Reuse the current reader, paired settlement and file follower. See the [compatibility decision](../../decisions/2026-12-22-claude-monitor-compatibility.md).

| Provider and transport | Evidence | Expected result and fallback | Check |
| --- | --- | --- | --- |
| Claude ACP v1 | Official stable bridge and exact-session native records | Qualify by floors and schema. Ignore unsupported evidence. | 01 |
| Claude ACP v1 | Expiry with one active task binding | Resolve launch ID or leave open | 02 |
| Claude ACP v1 | Monitor call after prompt cleanup | Capture cursor at launch or preserve existing reader | 03 |
| Claude ACP v1 | Detached Bash launch with matching terminal | Stream validated file or leave unavailable | 04 |
| Other adapters | Similar metadata | Preserve existing handling | Foreign provider controls |

## Tests

- #6067 · AC-AGENTS-BACKGROUND-WORK-010.7 · `claude_monitor_recovery_test.go` · `TestClaudeMonitorRuntimeVersions`
- #6068 · AC-AGENTS-BACKGROUND-WORK-010.7 · `claude_monitor_recovery_test.go` · `TestClaudeMonitorExpiry`
- #6069 · AC-AGENTS-BACKGROUND-WORK-010.7 · `claude_monitor_recovery_test.go` · `TestClaudeMonitorFollowup`
- #6066 · AC-AGENTS-BACKGROUND-WORK-010.10 · `claude_shell_output_test.go` · `TestClaudeShellTerminalLaunch`

Run each work order red then green. Record observed states and output bytes. After integration run the focused group once.

```bash
cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestClaude(Monitor|BackgroundShell|Shell|BackgroundTerminal)' ./internal/agentctl/server/adapter/transport/acp
```

## E2E tests

The adapter changes are nonvisual. Existing projection coverage under `apps/web/e2e/tests/task/` includes `claude-monitor-lifecycle.spec.ts` (chromium) and `mobile-claude-monitor-lifecycle.spec.ts` (mobile-chrome) for 010.7 and `claude-background-shell-output.spec.ts` (chromium) for 010.10. Preserve sibling counts, terminal history and bounded output after completion. These browser fixtures cannot prove native reader admission or frame parsing. Use the Go replays for those boundaries.

## Work orders

- [x] [Task 01: Qualify updated Claude runtimes](task-01-monitor-versions.md)
- [x] [Task 02: End only the expired watch](task-02-monitor-expiry.md)
- [x] [Task 03: Watch launches after prompt cleanup](task-03-monitor-followup.md)
- [x] [Task 04: Stream detached Bash launch output](task-04-shell-output.md)

## Verification results

Temporary adapter replays at 9cc105459b reproduced all four failures. The same Bash banner streamed through rawOutput only. A direct prompt settled while a follow-up had no reader. The accepted version pair parsed normal completion but rejected expiry. All four focused regressions and the combined Claude adapter checks passed.

The ambient integration environment CI job exposed a fixture callback that can run more than once. The test now signals its first invocation once, captures that enrichment job before unblocking it, and stops its tracker before repository cleanup. Verify with `go test -trimpath -race -count=10 -run "^TestWorkspaceTrackerEnrichmentValidationUsesBoundedBackgroundAdmission$" ./internal/agentctl/server/process` from `apps/backend` with the CI GitLab host variables.

A second ambient CI run showed that one process-table snapshot can miss a newly spawned provider fixture. The test waits for the observable live result within a deadline. Verify both process fixtures with `go test -trimpath -race -count=8 -run "^Test(ProviderReplacementWorkloadIdentityExcludesWorkspaceProcesses|WorkspaceTrackerEnrichmentValidationUsesBoundedBackgroundAdmission)$" ./internal/agentctl/server/process` under the CI GitLab host variables.

## Risks

Incorrect attribution can close another watch or expose another job’s output. Require mixed-session and sibling controls before publishing.
