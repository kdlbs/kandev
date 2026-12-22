---
id: "01-monitor-versions"
specification_version: 1
title: "Qualify updated Claude runtimes"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-010
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-010.7
system_design:
  - ../../specs/agents/system-design/claude-monitor-lifecycle.md
---

# Task 01: Qualify updated Claude runtimes

## Summary

[Issue #6067](https://github.com/kdlbs/kandev/issues/6067) reproduced in adapter replay.
The bridge allowlist blocks reader admission and the native allowlist drops valid records.

## In scope

Use stable release comparisons at 0.107.0 and 2.1.323. Reuse existing version parsing and keep Monitor qualification separate from the shell exception for 0.97.0.

## Out of scope

No provider negotiation, persistence, viewer or other agent changes.

## Acceptance

AC-AGENTS-BACKGROUND-WORK-010.7 — Both new pairs pass. Preserve the managed pin check and reject older, malformed, prerelease, foreign and explicit version mismatches.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/decisions/2026-12-22-claude-monitor-compatibility.md",
    "docs/specs/agents/system-design/claude-background-shell-terminal-evidence.md",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go"
  ],
  "scenarios": [
    {
      "id": "monitor-versions",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-010.7"
      ],
      "owner": "01-monitor-versions",
      "setup": "Replay the 0.109.0 and 2.1.328 fixture with each version changed independently",
      "action": "Exercise verifiedClaudeMonitorEvidenceBridge and isQualifiedClaudeNativeVersion with 0.118.1 / 2.1.347 and 0.119.0 / 2.1.354",
      "expected": "Both new pairs pass. Preserve the managed pin check and reject older, malformed, prerelease, foreign and explicit version mismatches.",
      "check": "cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitorRuntimeVersions$' ./internal/agentctl/server/adapter/transport/acp",
      "surfaces": []
    }
  ]
}
```

## Verification

Add `TestClaudeMonitorRuntimeVersions` first. Replay the 0.109.0 and 2.1.328 fixture with each version changed independently. Exercise verifiedClaudeMonitorEvidenceBridge and isQualifiedClaudeNativeVersion with 0.118.1 / 2.1.347 and 0.119.0 / 2.1.354.
Record the failing observation and passing rerun for AC-AGENTS-BACKGROUND-WORK-010.7. Both new pairs pass. Preserve the managed pin check and reject older, malformed, prerelease, foreign and explicit version mismatches.

```bash
cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestClaudeMonitorRuntimeVersions$' ./internal/agentctl/server/adapter/transport/acp
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_completion_reader.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/claude_monitor_recovery_test.go`

## Dependencies

None

## Risks

An updated runtime could emit a different schema. Keep negative origin and identity cases.

## Parallelism

sequential

## Inputs

Use the linked design and adjacent adapter test helpers. Keep synthetic replay records separate from captured fixtures.

## Results

```json
[
  {
    "id": "monitor-versions",
    "attempt": 1,
    "revision": "9cc105459b + working tree",
    "digest": "555f16a0e705bac87c20a64574ebd351b3a7f37024d779bef9e76f00299ce6cb",
    "observed": "Updated bridge and native versions failed admission before the fix. Both updated pairs now pass, while obsolete, malformed and prerelease versions fail.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorRuntimeVersions.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931681/TestClaudeMonitorRuntimeVersions.txt": "f7295872ddf5938c73683f778caf4ace783a929fdda104213588f4eeb1b1a7b3"
    },
    "verdict": "pass"
  },
  {
    "id": "monitor-versions",
    "attempt": 2,
    "resolution": "Reran after adding the compatibility decision and related design to the declared inputs.",
    "revision": "9cc105459b + working tree",
    "digest": "635ea15bab13e467ac5feb7907ad1344f18bbb924535d7b00d5bc4de42d7dbff",
    "observed": "Updated bridge and native versions failed admission before the fix. Both updated pairs now pass, while obsolete, malformed and prerelease versions fail.",
    "evidence": [
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorRuntimeVersions.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/n0-background-1797931757/TestClaudeMonitorRuntimeVersions.txt": "4c80d2ead09794f1f8c8f03c6233ab9732ccd8b29eb22bf563f474bb4ce355c8"
    },
    "verdict": "pass"
  },
  {
    "resolution": "Refreshed after review fixes and test relocation.",
    "id": "monitor-versions",
    "attempt": 3,
    "revision": "5a2becfacd + review fixes",
    "digest": "45d896c55759b40674150fdf04b2489d356b2d29e93327a44adeee29186c8fc2",
    "observed": "Both updated runtime pairs pass from the dedicated recovery test file.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitorRuntimeVersions.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6078-fixup-1797933621/TestClaudeMonitorRuntimeVersions.txt": "a38bb1892675185d0aba59e8486ba75367397cafa48c4eec5c1021ecbe16efff"
    },
    "verdict": "pass"
  }
]
```
