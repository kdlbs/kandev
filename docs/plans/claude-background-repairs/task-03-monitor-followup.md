---
id: "03-monitor-followup"
specification_version: 1
title: "Watch launches after prompt cleanup"
status: done
wave: 3
depends_on: ["02-monitor-expiry"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.7
system_design:
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
---

# Task 03: Watch launches after prompt cleanup

## Summary

[Issue #6069](https://github.com/kdlbs/kandev/issues/6069) reproduced in adapter replay.
Prompt cleanup drops the cursor. startClaudeMonitorCompletionReader returns early without it.

## In scope

Share cursor admission with beginClaudeMonitorPrompt without creating a prompt. Capture the append position on launch, start after registration is queued and preserve generation and lifecycle guards. Repeat with expiry after registration.

## Out of scope

No provider negotiation, persistence, viewer or other agent changes.

## Acceptance

AC-AGENTS-BACKGROUND-WORK-010.7 — The new record settles exactly once and history is ignored. A sibling keeps its reader until it ends. Failed launches and locally cancelled launches release idle state. On an idle reader, registration is queued before completion can be emitted.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "monitor-followup",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-010.7"
      ],
      "owner": "03-monitor-followup",
      "setup": "Finish a prompt on 0.109.0 with no watches and seed an old transcript record",
      "action": "Launch Monitor via convertToolCallUpdate without another prompt, append completion before registration, then register",
      "expected": "The new record settles exactly once and history is ignored. A sibling keeps its reader until it ends. Failed launches and locally cancelled launches release idle state. On an idle reader, registration is queued before completion can be emitted.",
      "check": "cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitor(Followup|CancelledLaunchReleasesReader)$' ./internal/agentctl/server/adapter/transport/acp",
      "surfaces": []
    }
  ]
}
```

## Verification

Add `TestClaudeMonitorFollowup` first. Finish a prompt on 0.109.0 with no watches and seed an old transcript record. Launch Monitor via convertToolCallUpdate without another prompt, append completion before registration, then register.
Record the failing observation and passing rerun for AC-AGENTS-BACKGROUND-WORK-010.7. The new record settles exactly once and history is ignored. A sibling keeps its reader until it ends. Failed launches and locally cancelled launches release idle state. On an idle reader, registration is queued before completion can be emitted.

```bash
cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitor(Followup|CancelledLaunchReleasesReader)$' ./internal/agentctl/server/adapter/transport/acp
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go`

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`

- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go`

## Dependencies

["02-monitor-expiry"]

## Risks

A late cursor can skip a fast exit. Exercise overlapping launches, disabled background work and a direct prompt control.

## Parallelism

sequential

## Inputs

Use the linked design and adjacent adapter test helpers. Keep synthetic replay records separate from captured fixtures.

## Results

```json
[
  {
    "id": "monitor-followup",
    "attempt": 1,
    "revision": "9cc105459b + working tree",
    "digest": "02afcfac8a17edc0253eff2e7ed744dc30e5f066dac7c73f3cc95de48670b97a",
    "observed": "The follow-up originally timed out. A fast exit now completes and the overlapping watch expires independently. The reader closes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorFollowup.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorFollowup.txt": "0e47222b762d9ef7b9d28e91787347895d50f5fb1c165aee38e4c2e473696854"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Repeated alongside the refreshed runtime qualification check.",
    "id": "monitor-followup",
    "attempt": 2,
    "revision": "9cc105459b + working tree",
    "digest": "02afcfac8a17edc0253eff2e7ed744dc30e5f066dac7c73f3cc95de48670b97a",
    "observed": "The follow-up originally timed out. A fast exit now completes and the overlapping watch expires independently. The reader closes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorFollowup.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorFollowup.txt": "8230d07d2e7fe0063d3d4c05c56b4fbe98efbb20988fe26ea505a62229896edc"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Refreshed after review fixes and test relocation.",
    "id": "monitor-followup",
    "attempt": 3,
    "revision": "5a2becfacd + review fixes",
    "digest": "4252f6c3cbb307bbf59e2eaef6adcc31200fe4196ef379a7bfa2de3f0eaef5f3",
    "observed": "Local cancellation releases the pending reader. An idle reader starts after the registration is queued, and the final follow-up expiry releases it.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitor(Followup|CancelledLaunchReleasesReader).txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitor(Followup|CancelledLaunchReleasesReader).txt": "01ccb0e5fecf437c97fe6c2e4ed4e04e3ea4531ba709841a160f6869dbbfcca2"
    },
    "verdict": "pass"
  }
]
```
