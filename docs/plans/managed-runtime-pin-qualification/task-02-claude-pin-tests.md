---
id: "02-claude-pin-tests"
specification_version: 1
title: "Decouple Claude tests from the pinned version"
status: done
wave: 2
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.6
  - AC-AGENTS-BACKGROUND-WORK-010.7
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
---

# Task 02: Decouple Claude tests from the pinned version

## Summary

Stop Claude tests from failing whenever the pin moves. Production already accepts every stable bridge from the 0.107.0 floor.

## In scope

- Replay one recorded detached Bash exit from a fixed file with the managed version as the bridge identity.
- Delete the duplicate Bash recording. The 0.107.0 and 0.109.0 files are byte-identical.
- Keep `TestClaudeMonitorCompletionManagedDefaultBridge` with its catalogue lookup, reader admission and generation assertions. Remove only its equality check and its fixed 0.107.0 rows, after adding the 0.107.0 boundary to `TestClaudeMonitorRuntimeVersions`.
- Delete the 2.1.328 Monitor recording and its block. It differs from 2.1.323 only in version and timestamp.
- Drop the two redundant managed-version rows from `TestClaudeBackgroundTerminalPromptCleanupScope`.
- Remove `verifiedClaudeTerminalBridgeCurrentVersion`. Name recorded versions in the tests that use them.

## Out of scope

- Changing the version floor.
- Relabeling old recordings as 0.120.1.

## Acceptance

- Moving the pin to any stable release above the floor needs no test or fixture edit, and the selected default is still tested for reader admission.
- Malformed or mismatched terminal evidence is still rejected.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_background_terminal_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/claude-0.107.0-detached-bash.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go"
 ],
 "scenarios": [
  {
   "id": "claude-pin-independent",
   "ac": [
    "AC-AGENTS-BACKGROUND-WORK-010.6",
    "AC-AGENTS-BACKGROUND-WORK-010.7"
   ],
   "setup": "Recorded frames and the managed bridge version",
   "action": "Replay a detached Bash exit and admit Monitor evidence",
   "expected": "Only the matching workload settles",
   "check": "Go tests in transport/acp",
   "surfaces": [],
   "owner": "02-claude-pin-tests"
  }
 ],
 "deleted": [
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/claude-0.109.0-detached-bash.jsonl",
  "apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/claude-0.109.0-2.1.328-monitor-completion.jsonl"
 ]
}
```

## Verification

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agentctl/server/adapter/transport/acp)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/testdata/claude-0.107.0-detached-bash.jsonl`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_claude_terminal.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_background_terminal_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go`

## Dependencies

None.

## Risks

- These tests no longer signal that a new bridge changed its output. Kandev would leave the job shown as running.

## Parallelism

`sequential`

## Results

```json
[
 {
  "id": "claude-pin-independent",
  "attempt": 1,
  "revision": "893ffb5907",
  "digest": "3bda98a769814860022449c64375acd014fc6ba502aff5324589a5132d0e2f07",
  "observed": "transport/acp tests pass with the version-independent fixtures",
  "evidence": [
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/claude.log"
  ],
  "sha256": {
   "/home/worker/.cache/kdev-control/runs/runtime-pin-repair/claude.log": "075d6dc22032c7ceff46e8148e12cf7b56a1ea8551810b509ffbaf4be9a4d3f0"
  },
  "verdict": "pass"
 }
]
```
