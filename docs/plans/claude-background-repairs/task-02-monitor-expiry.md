---
id: "02-monitor-expiry"
specification_version: 1
title: "End only the expired watch"
status: done
wave: 2
depends_on: ["01-monitor-versions"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.7
system_design:
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
---

# Task 02: End only the expired watch

## Summary

[Issue #6068](https://github.com/kdlbs/kandev/issues/6068) reproduced in adapter replay.
The parser and settlement guard both require a tool ID. Expiry has neither that ID nor a status.

## In scope

Parse the entire provider notice in parseClaudeMonitorCompletionRecord. Resolve its task ID under lock against the active session before validClaudeMonitorCompletion and paired settlement. Keep status evidence strict.

## Out of scope

No provider negotiation, persistence, viewer or other agent changes.

## Acceptance

AC-AGENTS-BACKGROUND-WORK-010.7 — Only the target emits one ended workload and terminal card update. Its sibling remains active. Ordinary events, unknown IDs, stale generations and conflicting fields do nothing.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "monitor-expiry",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-010.7"
      ],
      "owner": "02-monitor-expiry",
      "setup": "Register two watches on an accepted runtime with distinct task and tool IDs",
      "action": "Replay the exact one-minute three-event expiry from #6068 twice as attachment and user records",
      "expected": "Only the target emits one ended workload and terminal card update. Its sibling remains active. Ordinary events, unknown IDs, stale generations and conflicting fields do nothing.",
      "check": "cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitorExpiry$' ./internal/agentctl/server/adapter/transport/acp",
      "surfaces": []
    }
  ]
}
```

## Verification

Add `TestClaudeMonitorExpiry` first. Register two watches on an accepted runtime with distinct task and tool IDs. Replay the exact one-minute three-event expiry from #6068 twice as attachment and user records.
Record the failing observation and passing rerun for AC-AGENTS-BACKGROUND-WORK-010.7. Only the target emits one ended workload and terminal card update. Its sibling remains active. Ordinary events, unknown IDs, stale generations and conflicting fields do nothing.

```bash
cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitorExpiry$' ./internal/agentctl/server/adapter/transport/acp
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go`

## Dependencies

["01-monitor-versions"]

## Risks

A loose substring match could retire a watch on ordinary output. Include embedded expiry text and duplicate envelopes.

## Parallelism

sequential

## Inputs

Use the linked design and adjacent adapter test helpers. Keep synthetic replay records separate from captured fixtures.

## Results

```json
[
  {
    "id": "monitor-expiry",
    "attempt": 1,
    "revision": "9cc105459b + working tree",
    "digest": "e132afa350d680848cd4eedc19e1e0b4f78a8faa04e5cf4d2056753f72c09b29",
    "observed": "The parser originally dropped expiry. Duplicate records now emit one ended workload and one terminal card. Its sibling remains active.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorExpiry.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorExpiry.txt": "d6792862accc1a69da5d573cbb8fb2d7a5d04b9effcab37ff9c3845fd6fb8baf"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Repeated alongside the refreshed runtime qualification check.",
    "id": "monitor-expiry",
    "attempt": 2,
    "revision": "9cc105459b + working tree",
    "digest": "e132afa350d680848cd4eedc19e1e0b4f78a8faa04e5cf4d2056753f72c09b29",
    "observed": "The parser originally dropped expiry. Duplicate records now emit one ended workload and one terminal card. Its sibling remains active.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorExpiry.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorExpiry.txt": "54d6a82f74ba9c3005151cb55a4a49805f704ea85779509ae26a8b7b979c066e"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Refreshed after review fixes and test relocation.",
    "id": "monitor-expiry",
    "attempt": 3,
    "revision": "5a2becfacd + review fixes",
    "digest": "5cfa677c2fe85f333643490af5b01a9e3a4ed99de5de786ca62a7fc0d0b6414f",
    "observed": "Expiry replay passes from the dedicated recovery test file and settles only the matching watch.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitorExpiry.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitorExpiry.txt": "f41229cc131c5250d4327c4b86541a014065cf60002cdb22139f919403414cf6"
    },
    "verdict": "pass"
  }
]
```
