---
id: "01-reap-server"
specification_version: 1
title: "Reap the private OpenCode server"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENTCTL-INSTANCE-STOP-001
acceptance_criteria:
  - AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11
  - AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12
system_design:
  - ../../specs/platform/system-design/agentctl-instance-stop.md
---

# Task 01: Reap the private OpenCode server

## Summary

Reproduce the detached server leak at the Linux process-manager boundary.
Make stop success depend on confirmed exit of each verified private server.

## In scope

- Use a test helper in a temporary directory with an ACP parent and a direct
  child running the same binary as `serve --stdio --port 0`. Use Setsid,
  readiness sockets and independent exit observation. The child should ignore
  EOF and TERM and keep stderr open. Register cleanup before assertions.
- In `stopAgentProcessLocked`, pin the server before closing the adapter,
  using the existing manager lock, generation and live agent identity.
  Follow the [private server design](../../specs/platform/system-design/agentctl-instance-stop.md#private-opencode-servers).
  Join bounded child cleanup with the existing group result. Close rejected
  and completed descriptors, including on partial failures.
- Retry in `finishStoppedProvider`. Guard `ProviderTerminationConfirmed`,
  start admission and prepared runtime release until pending ownership clears.
  Preserve normal group handling and provider-only workspace resources.
  Update the scoped cleanup guide to describe the Linux exception.

## Out of scope

No live task operations, host quota changes, new idle policy, generic
descendant killing, provider protocol changes or cross-restart discovery.
No user interface changes. This work runs entirely inside agentctl.

## Acceptance

1. A successful stop after stalled startup leaves neither the launcher nor
   its verified private server live. Normal child exit remains successful.
2. A concurrent session, a nonmatching helper and a reused identity receive
   no signal. Every captured target must resolve independently.
3. Failed or cancelled cleanup preserves the original pending target and
   blocks replacement. Retry completes once and a duplicate stop is harmless.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/provider_replacement.go",
    "apps/backend/internal/agentctl/server/process/managed_startup_evidence.go",
    "apps/backend/internal/agentctl/server/process/provider_stop.go",
    "apps/backend/internal/agentctl/server/process/provider_start.go",
    "apps/backend/internal/agentctl/server/process/acp_preview.go",
    "apps/backend/internal/agentctl/server/process/acp_preview_test.go",
    "apps/backend/internal/agentctl/server/process/manager_workspace_restart_test.go",
    "apps/backend/internal/agentctl/server/process/provider_replacement_test.go",
    "apps/backend/internal/agentctl/server/process/testmain_test.go",
    "apps/backend/internal/agentctl/server/process/agent_process_identity.go",
    "apps/backend/internal/agentctl/server/process/turn_process_group_inventory.go",
    "apps/backend/internal/agentctl/server/process/procattr_linux.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_linux.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_other.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_linux_test.go",
    "apps/backend/internal/agentctl/server/process/manager_killgroup_test.go",
    "apps/backend/internal/agentctl/server/process/provider_protocol_test.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go",
    "apps/backend/internal/common/processidentity/processidentity_linux.go",
    "apps/backend/internal/agent/agents/opencode_acp.go",
    "apps/backend/internal/agentctl/PROCESS-CLEANUP.md",
    "docs/decisions/2026-12-26-opencode-server-ownership.md"
  ],
  "scenarios": [
    {
      "id": "isolate-owner", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "risk": "high", "cadence": "early",
      "setup": "Run two independent launchers with identical server arguments and an unrelated detached child. Supply stale birth, ambiguous parent, wrong provider and missing pidfd cases.",
      "action": "Stop only the selected generation and check each signal destination.",
      "expected": "Only the proven server can be signaled. Controls remain responsive and unavailable identity never permits numeric kill.",
      "check": "Linux TestOpenCodeServerOwnership with independent child liveness and signal records.",
      "surfaces": []
    },
    {
      "id": "retry-stop", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "setup": "Pin a server and force a signal failure or cancellation after the main group exits.",
      "action": "Check release and replacement guards, retry stop with a fresh context, then repeat.",
      "expected": "The first stop reports incomplete cleanup. Only the original target is retried. Confirmed exit releases handles once and permits replacement.",
      "check": "Linux TestOpenCodeServerRetry and existing instance port retention regression.",
      "surfaces": []
    },
    {
      "id": "stop-detached-server", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11", "AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "cadence": "focused",
      "setup": "Start a ready detached helper that stalls before session creation. Include a naturally exiting control and an independent workspace process.",
      "action": "Exercise StopForTeardown after failed startup and StopAgentProcess in separate cases. Check retirement during ACP fallback.",
      "expected": "On success both managed identities have exited and provider-only stop leaves workspace resources alive. No server remains across repeated cycles.",
      "check": "Linux TestOpenCodeServerStop using process exit evidence independent of manager state.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run on Linux with procfs and pidfds. Use a deterministic Go helper without
provider credentials or a system-wide limit change. Start with the first
command and retain the failing live-child assertion. Check isolation early
before integrating stop. The highest risk is signaling a second task with
the same binary and arguments. Require a live response from that control
after cleanup. Keep bounded output showing the observed exit, survivor,
pending and retry outcomes in the private run directory.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestOpenCodeServerStop$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestOpenCodeServerOwnership$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestOpenCodeServer(Stop|Ownership|Retry)|TestLegacyRestart|TestLegacyRestartReplacesLaunchScopedPluginLease|TestSessionShutdownPendingCleanup|TestProviderTerminationRequiresCompletedReaping|TestWaitForProcessExit_ReapsProcessGroupAfterLeaderExit|TestStopInstanceRetainsPortAfterProcessTeardownFailure)$' ./internal/agentctl/server/process ./internal/agentctl/server/instance)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run '^(TestOpenCodeServer(Stop|Ownership|Retry)|TestMCPProviderReplacementConcurrentWorkspaceStart)$' ./internal/agentctl/server/process)
make -C apps/backend build-agentctl
git diff --check
```

Record the lifecycle results against the three scenarios above. Provider
replacement and replay of stop use retry-stop. Concurrent ownership uses
isolate-owner. Both stop entry points use stop-detached-server. Pause,
message delivery and fresh-service recovery have no new durable state or
entry point here. Broader race and lint coverage lives in backend-tests.yml.
All required scenario evidence is local.

## Files likely touched

Under `apps/backend/internal/agentctl/server/process/` change `manager.go`,
`provider_stop.go`, `provider_start.go` and `acp_preview.go`.
Add `opencode_server_linux.go`,
`opencode_server_other.go` and `opencode_server_linux_test.go`.
Update `apps/backend/internal/agentctl/PROCESS-CLEANUP.md`.

## Dependencies

None.

## Risks

PID reuse, parent exit during inspection, a stale retry after replacement,
descriptor leaks, and multiplying the stop timeout by the number of children.
Verify the whole operation stays bounded and never wait for a worker that
requires the held manager lock.

## Parallelism

sequential

## Inputs

- [Instance stop requirement](../../specs/platform/requirements/agentctl-instance-stop.md)
  and [ownership decision](../../decisions/2026-12-26-opencode-server-ownership.md).
- Reuse the process fixtures in `manager_killgroup_test.go` and the pidfd
  validation pattern in `internal/common/processidentity/processidentity_linux.go`.

## Results

The Linux verification commands above passed on the unstaged candidate.
Before the fix, the first command left a live detached server after both
ordinary teardown and provider-only stop. The combined fixture also showed
that cancellation returned success. The preview retirement case reproduced
the leak independently before that stop path was changed. The same cases
passed after the fix, including the concurrent workspace start race check.

The isolated binary check used a private Go test overlay and a temporary
home. Injecting EMFILE into inotify_init1 with strace produced a live
server at the session deadline. The manager stopped it without a prompt.
No user task, workspace policy or host resource limit changed.

```json
[
  {
    "id": "isolate-owner",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "The matching detached server exited. An identical server under another launcher and a different port under the same launcher answered pings. Stale parent identity, missing pidfd and a different provider preserved the controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/ownership.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/ownership.log": "7d446bfbc8e0e02762d247e1005d2687b067ffdbe30455a1e83fca3cc971e864",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9"
    },
    "verdict": "pass"
  },
  {
    "id": "retry-stop",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "Cancelled stop reported incomplete cleanup after launcher exit. The server still answered and replacement and release were blocked. A fresh stop removed the server, a duplicate succeeded, and the instance retention regression passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log": "1885c38f33931ecf7d10f7dd9b6bb4bf83ae68327082d2bed95876b35ae9b145",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-detached-server",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "Full teardown, provider-only stop and ACP fallback retirement left no live private server. A workspace terminal survived provider-only stop. Isolated OpenCode 2.3.2 hung at session creation under injected EMFILE and its detached server exited after StopForTeardown.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/stop.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/build.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/diff.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-final.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-syscalls.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-full.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-preview.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/stop.log": "2b798a310c311116e60bef110553207bdfb8d5affce2755b1194cf5fb93a04ba",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log": "1885c38f33931ecf7d10f7dd9b6bb4bf83ae68327082d2bed95876b35ae9b145",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/build.log": "aa85af1b1b52b0f7bc09cf08b280dd5c441ee1a848a3148241f5a4acdcd95a68",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/diff.log": "d01365ca96778761ef88ce996c1625320c928aeba2873d2f9f35759bb0532a77",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-final.log": "adb6093238f56b13cc3c83ca8998cb32478f85c940fc9f84245dda11cd51d647",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-syscalls.log": "fef4b975775889d8abc60173fe35a0bc43a030201ef47221ec94e573917321a6",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red.log": "5cf18ca8f22881bf6107baf139484ede80e8952665e5328f599eab392c1c2e3a",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-full.log": "263ea8a7f0de996559540d0e021e461c18bc69adca8c185f5e92721494592db5",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-preview.log": "4c449a3bbf888e6c85cc721a95f0af9d76eecc81f26ddb362f73d5966adae3c2"
    },
    "verdict": "pass"
  }
]
```
