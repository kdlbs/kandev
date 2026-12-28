---
id: "02-scans"
specification_version: 1
title: "Share workspace scans and back off under load"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-RUNTIME-EFFICIENCY-001
acceptance_criteria:
  - AC-PLATFORM-RUNTIME-EFFICIENCY-001.2
system_design:
  - ../../specs/platform/system-design/runtime-efficiency.md
---

# Task 02: Share workspace scans and back off under load

## Summary

Join overlapping untracked enumeration within a tracker generation. Use existing file signals, timer fallback and class admission. Account for admission and execution separately. Apply bounded slow-mode backoff on overruns and retain a trailing refresh.

## In scope

Cancel the first reader, edit a dirty file twice, stage a rename, add an untracked path, drop a notification, force a timeout, then release capacity and stop the tracker.

## Out of scope

Live instance mutations, log suppression and changes to other work orders' contracts.

## Acceptance

- One shared enumeration per overlapping generation, follower completes, checkpoint and final refresh progress, and a later scan exposes the correct paths and mtimes only in the changed repository. No worker survives stop.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/workspace_monitor.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_poll.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_untracked.go",
    "apps/backend/internal/agentctl/server/process/workspace_tracker.go",
    "apps/backend/internal/agentctl/server/process/workspace_poll_mode.go",
    "apps/backend/internal/agentctl/server/process/workspace_poll_backoff_test.go",
    "apps/backend/internal/common/subproc/admission.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_poll_admission_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_status_concurrency_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_git_index_test.go"
  ],
  "scenarios": [
    {
      "id": "scans-under-load",
      "ac": [
        "AC-PLATFORM-RUNTIME-EFFICIENCY-001.2"
      ],
      "owner": "02-scans",
      "setup": "Two independent repositories with equal relative paths, a blocked Git slot, two readers and one checkpoint.",
      "action": "Cancel the first reader, edit a dirty file twice, stage a rename, add an untracked path, drop a notification, force a timeout, then release capacity and stop the tracker.",
      "expected": "One shared enumeration per overlapping generation, follower completes, checkpoint and final refresh progress, and a later scan exposes the correct paths and mtimes only in the changed repository. No worker survives stop.",
      "check": "TestWorkspaceScanPressure via Verification commands. A stale completion can hide edits. Capture process starts, admission order, backoff ceiling, reset and fresh readback after failed scans.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

For AC-PLATFORM-RUNTIME-EFFICIENCY-001.2, use the scenario above. A stale completion can hide edits. Capture process starts, admission order, backoff ceiling, reset and fresh readback after failed scans. Run the new regression against the unoptimized path first. Confirm the named test actually runs in each affected package and retain failing and passing evidence.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'TestWorkspaceScanPressure|SlowPoll|PollMode|GitPoll|TurnCheckpoint' ./internal/agentctl/server/process)
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/workspace_monitor.go`
- `apps/backend/internal/agentctl/server/process/workspace_git_poll.go`
- `apps/backend/internal/agentctl/server/process/workspace_git_status.go`
- `apps/backend/internal/agentctl/server/process/workspace_git_untracked.go`
- `apps/backend/internal/agentctl/server/process/workspace_tracker.go`
- `apps/backend/internal/agentctl/server/process/workspace_poll_mode.go`
- `apps/backend/internal/agentctl/server/process/workspace_poll_backoff_test.go`
- `apps/backend/internal/common/subproc/admission.go`

## Dependencies

None.

## Risks

A stale completion can hide edits. Capture process starts, admission order, backoff ceiling, reset and fresh readback after failed scans.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/platform/requirements/runtime-efficiency.md) and [design](../../specs/platform/system-design/runtime-efficiency.md). Use the manifest's baseline and expand scenario inputs for any additional changed dependencies.

## Results

Focused checks from Verification ran in combined package groups with verbose output. Earlier red runs and fixture corrections are included in the evidence.

```json
[
  {
    "id": "scans-under-load",
    "attempt": 1,
    "revision": "8999931fd77f + working tree",
    "digest": "27af8eaa56bca68104858339bdc01b832bf278378d7ccc54040abbfa572cb6b2",
    "observed": "The blocked Git slot regression originally lost the queued read on caller cancellation. Tracker shutdown now releases it. Backoff, checkpoint, index snapshot, untracked and status concurrency cases passed. Live monitor and pinned reads use separate enumeration when the index differs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g124",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red24",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g2"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g124": "7857acea29fc99d1f58c7d223eec040bc8e4e27460a2a7182450b7fec53bc1cb",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/red24": "43555363eb6ca90dbb21dc27e685c9eecc07b38a2e7fea8121b00f482e891190",
      "/root/.cache/kdev-control/runs/runtime-efficiency-0372/g2": "9b012882cad9f0bd07f62fb2184e6be87aeea64cba41f4634480f7d86fc74a91"
    },
    "verdict": "pass"
  }
]
```
