---
id: "04-shell-output"
specification_version: 1
title: "Stream detached Bash launch output"
status: done
wave: 4
depends_on: ["03-monitor-followup"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.10
system_design:
  - ../../specs/agents/system-design/claude-background-shell-output.md
---

# Task 04: Stream detached Bash launch output

## Summary

[Issue #6066](https://github.com/kdlbs/kandev/issues/6066) reproduced in adapter replay.
The completed frame lacks rawOutput when the bridge sends the path via terminal_output.

## In scope

Retain only the validated path from the matching terminal launch frame until completion in convertToolCallResultUpdateForGeneration. Prefer rawOutput and reuse claudeShellOutputPath and the existing follower. Preserve launch and exit ordering.

## Out of scope

No provider negotiation, persistence, viewer or other agent changes.

## Acceptance

AC-AGENTS-BACKGROUND-WORK-010.10 — The job advertises stream and emits file bytes after launch. The rawOutput control still works. Foreign terminal IDs, cross-session paths and malformed paths never enable streaming.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/provider_workloads_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status_progressive_test.go",
    ".changelog/pr-6078.json",
    "apps/backend/internal/agentctl/types/streams/tool_payload.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go"
  ],
  "scenarios": [
    {
      "id": "shell-output",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-010.10"
      ],
      "owner": "04-shell-output",
      "setup": "Create a session tasks file and start a detached Bash tool on 0.109.0 and 0.118.1",
      "action": "Send the launch banner as terminal_output then completed without rawOutput and replay the terminal exit",
      "expected": "The job advertises stream and emits file bytes after launch. The rawOutput control still works. Foreign terminal IDs, cross-session paths and malformed paths never enable streaming.",
      "check": "cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeShellTerminalLaunch$' ./internal/agentctl/server/adapter/transport/acp",
      "surfaces": []
    }
  ]
}
```

## Verification

Add `TestClaudeShellTerminalLaunch` first. Create a session tasks file and start a detached Bash tool on 0.109.0 and 0.118.1. Send the launch banner as terminal_output then completed without rawOutput and replay the terminal exit.
Record the failing observation and passing rerun for AC-AGENTS-BACKGROUND-WORK-010.10. The job advertises stream and emits file bytes after launch. The rawOutput control still works. Foreign terminal IDs, cross-session paths and malformed paths never enable streaming.

```bash
cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeShellTerminalLaunch$' ./internal/agentctl/server/adapter/transport/acp
```

## Files likely touched
- `apps/backend/internal/agentctl/server/process/provider_workloads_test.go` for the process-fixture synchronization
- `apps/backend/internal/agentctl/server/process/workspace_git_status_progressive_test.go` for the CI fixture repair
- `apps/backend/internal/agentctl/types/streams/tool_payload.go`

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_shell_output_test.go`

## Dependencies

["03-monitor-followup"]

## Risks

A sibling terminal could supply a path. Interleave two tools and verify only the owner receives its bytes.

## Parallelism

sequential

## Inputs

Use the linked design and adjacent adapter test helpers. Keep synthetic replay records separate from captured fixtures.

## Results

```json
[
  {
    "id": "shell-output",
    "attempt": 1,
    "revision": "9cc105459b + working tree",
    "digest": "8a802454c5f2d8a8349507786b80443a6f03f2c460b4390252708109eed65b97",
    "observed": "Both terminal launch replays originally returned none. Each now streams live and final file bytes, while foreign and malformed launches stay unavailable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeShellTerminalLaunch.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeShellTerminalLaunch.txt": "95a5cb637b0374d1afa21de0c9130867dde66898dbc893801537f93258ebc996"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Repeated alongside the refreshed runtime qualification check.",
    "id": "shell-output",
    "attempt": 2,
    "revision": "9cc105459b + working tree",
    "digest": "8a802454c5f2d8a8349507786b80443a6f03f2c460b4390252708109eed65b97",
    "observed": "Both terminal launch replays originally returned none. Each now streams live and final file bytes, while foreign and malformed launches stay unavailable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeShellTerminalLaunch.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeShellTerminalLaunch.txt": "079dcce532a3a57e969d797f7ef05eacac48c180cdbc0a8d5cb4c7654f1bf498"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Verified the PR release highlight and repeated the shell replay on the publication commit.",
    "id": "shell-output",
    "attempt": 3,
    "revision": "5375f108ea + work order update",
    "digest": "3490f83f050f285391430c3efd153b678df445ebe73dc74231fe9d5b49c1ed01",
    "observed": "Both terminal launch replays originally returned none. Each now streams live and final file bytes, while foreign and malformed launches stay unavailable.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931934/TestClaudeShellTerminalLaunch.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931934/TestClaudeShellTerminalLaunch.txt": "087e3989cdaed5ad3046bec8b14a5728ca179da6fe57ec8df29d2754d9f00fdb"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Refreshed after review fixes and test relocation.",
    "id": "shell-output",
    "attempt": 4,
    "revision": "5a2becfacd + review fixes",
    "digest": "19a31b374856bec47737a9cf3ab0f4a5fd585b485c2887a39aa325635f727663",
    "observed": "The terminal-output replay still streams live and final bytes after the adapter emission changes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch.txt": "1666aa79965bb22ababdf9649f439e0357178d2dadab70f2046e151b70390020"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Repeated after the CI fixture fix.",
    "id": "shell-output",
    "attempt": 5,
    "revision": "c9a73169cf + CI fixture fix",
    "digest": "1745cefc509677ad9550fe7eb3b457e95f6bec12f6d50a282878c1c16aa7cd7e",
    "observed": "The terminal-output replay still streams live and final bytes after the adapter emission changes. The Git-status fixture passed ten runs under the race detector.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch-refresh.txt",
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/ambient-fixture-race.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch-refresh.txt": "f42d82d370e75b4f9fc39749453a8359acef1a72fc80878f89c459d37e0ac1b6",
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/ambient-fixture-race.txt": "990ee0a79bb50eb2435ba543f31736b4a4c4b9c27b3cf8d0270db03a1150f1bb"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Repeated after the CI fixture fix.",
    "id": "shell-output",
    "attempt": 6,
    "revision": "f01098dffc + provider fixture fix",
    "digest": "b9cb70b1061405064baf226cabff2b99b416bbf0a3ebf3164da2e56c0ddaf6ab",
    "observed": "The terminal-output replay still streams live and final bytes after the adapter emission changes. Both process fixtures passed eight runs under the race detector.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch-provider.txt",
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/provider-fixtures-race.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeShellTerminalLaunch-provider.txt": "eb0f7ec9c26dd60aee4ea25e333637194968383be02fdf95608527062afdc78a",
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/provider-fixtures-race.txt": "b4150e685aba5c9c1836918f187b42bc81728dd7080949028dfc8b59931d51a6"
    },
    "verdict": "pass"
  }
]
```
